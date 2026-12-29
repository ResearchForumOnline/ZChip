"""Reusable local prompt session for ZChip Mind. No file cache or shared history."""
import ctypes as ct
from contextlib import contextmanager
from threading import get_ident

from units import dispatch


class _Prompts:
    def __init__(self, model, pair, interference, batch, min_batch):
        if type(min_batch) is not int or not 1 <= min_batch <= 256:
            raise ValueError('Expected a prompt batch threshold of 1 to 256')
        self._owner = get_ident()
        self._session = model.session(pair=pair, interference=interference)
        self._ids = ()
        self._batch = batch
        self._min_batch = min_batch
        self._busy = False
        self.reused = 0
        self.route = 'empty'
        self.batch_failed = False

    def _check(self):
        if self._session is None or self._owner != get_ident() or self._busy:
            raise RuntimeError('Use one active prompt stream on its owning thread')

    def _clear(self):
        self._ids = ()
        self.reused = 0
        self.route = 'empty'
        self._session.pos = 0
        for cache in self._session.kv:
            ct.memset(cache, 0, ct.sizeof(cache))

    def reset(self):
        """Forget the current prefix. No other requests or sessions are affected."""
        self._check()
        self._clear()

    def _prepare(self, ids):
        session = self._session
        common = 0
        # The last token must produce a new score row, including on exact repeats.
        for a, b in zip(self._ids, ids[:-1]):
            if a != b:
                break
            common += 1
        if common > session.pos:
            raise RuntimeError('Inconsistent session prefix')
        # Only the common prefix is valid. A layer reads no later row than
        # the position it has just written. Erase discarded trailing rows.
        end = session.pos
        if end > len(ids):
            for layer in session.kv:
                start = 512 * len(ids) * ct.sizeof(ct.c_float)
                count = 512 * (end - len(ids)) * ct.sizeof(ct.c_float)
                ct.memset(ct.byref(layer, start), 0, count)
        session.pos = common
        rest = ids[common:]
        self.reused = common
        self.route = 'cpu'
        if self._batch is not None and len(rest) >= self._min_batch:
            try:
                result = self._batch(session, rest)
            except InterruptedError:
                raise
            except (OSError, RuntimeError, ValueError):
                # A failed batch may have written new rows. The backend
                # contract is append-only. Rebuild every such row on the CPU.
                self._batch = None
                self.batch_failed = True
                session.pos = common
            else:
                if session.pos != len(ids):
                    raise RuntimeError('Incomplete prompt batch')
                self.route = 'batch'
                return result
        return session.prefill(rest)

    def _run(self, ids, steps):
        self._check()
        if not isinstance(ids, (tuple, list)):
            raise ValueError('Expected a sequence of tokens')
        ids = tuple(ids)
        if not 1 <= len(ids) <= 256 or any(type(t) is not int or not 0 <= t < 1600 for t in ids):
            raise ValueError('Expected 1 to 256 vocabulary IDs')
        self._busy = True
        try:
            scores = self._prepare(ids)
            self._ids = ids
            if steps == 0:
                return scores
            session = self._session
            model = session.model
            generated = []
            for _ in range(steps):
                token = model.run(9, x=scores)
                if token < 2:
                    break
                generated.append(token)
                if session.pos == 256 or len(generated) == steps:
                    break
                scores = session.step(token)
                self._ids += (token,)
            return {'token_ids': generated, 'continuation': b''.join(
                model.vocab[t] for t in generated).decode('utf8', 'replace')}
        except BaseException:
            self._clear()
            raise
        finally:
            self._busy = False

    def prefill(self, ids):
        """Return a fresh score array for the complete, explicitly supplied prefix."""
        return self._run(ids, 0)

    def generate(self, prompt, tokens=12):
        """Every call supplies its full text. Nothing is implicitly prepended."""
        self._check()
        if not isinstance(prompt, str) or not prompt:
            raise ValueError('Expected nonempty text')
        if type(tokens) is not int or not 1 <= tokens <= 64:
            raise ValueError('Expected 1 to 64 requested tokens')
        return self._run(self._session.model.encode(prompt), tokens)


@contextmanager
def prompt_stream(model, *, chips='auto', layout='spiral', interference=False,
                  batch=None, min_batch=32):
    """Use one immutable model, one owner, one prefix and one arithmetic mode.

    The optional trusted batch function appends to a session with identical
    semantics to Session.prefill. Default execution needs no GPU or NumPy.
    """
    with dispatch(model, chips, layout, interference) as pair:
        stream = _Prompts(model, pair, interference, batch, min_batch)
        try:
            yield stream
        finally:
            stream.reset()
            stream._batch = None
            stream._session = None
