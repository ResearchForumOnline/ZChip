"""Local ZChip Mind CPU decoder. No downloads, server, account or GPU."""
import argparse
from units import dispatch, LAYOUTS
import ctypes as ct
from hashlib import sha256
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
MODEL = HERE.parents[1] / 'zchip-auto' / 'zchip-mind.v14'
MODEL_SHA = 'dff41a443769826f5158cd3b20fd8e3b4a0b2ef673b521a5badb703f8ddda09e'
PORTS = 'input_at:f32,w:f32,b:f32,byte_at:u8,put:f32,scratch:f64,write_scratch:f64'


def build(folder):
    """Build only this checkout's ZMath source and host in a fresh directory."""
    compiler = os.environ.get('ZMATH') or shutil.which('zmath')
    if not compiler:
        raise RuntimeError('Set ZMATH to a trusted ZMath Code 0.1.14 compiler.')
    folder = Path(folder).resolve()
    header = folder / 'engine.h'
    library = folder / ('mind.dll' if os.name == 'nt' else 'mind.dylib' if sys.platform == 'darwin' else 'mind.so')
    if library.exists() or header.exists():
        raise FileExistsError('Use an empty build folder')
    spec = json.loads(subprocess.check_output([compiler, 'spec'], cwd=folder))
    packed = spec.get('native_host', {}).get('v14le') is True
    ports = PORTS + (',packed:v14le' if packed else '')
    subprocess.run([compiler, 'emit-host', HERE / 'engine.zm', '-o', header, '--bind', ports],
                   cwd=folder, check=True)
    cc = [shutil.which('zig'), 'cc'] if shutil.which('zig') else ['cc']
    kind = ['-dynamiclib'] if sys.platform == 'darwin' else ['-shared']
    if packed:
        kind.append('-DZCHIP_PACKED_V14=1')
    if os.name != 'nt':
        kind.append('-fPIC')
    subprocess.run([*cc, '-std=c17', '-O3', '-fno-fast-math', '-ffp-contract=off', *kind,
                    '-I', folder, HERE / 'host.c', '-o', library, '-lm'], cwd=folder, check=True)
    return library


def weights(path=MODEL):
    # This is one specific architecture and checkpoint, not a generic model loader.
    if sys.byteorder != 'little' or ct.sizeof(ct.c_float) != 4:
        raise RuntimeError('Little-endian IEEE-754 float32 required')
    with Path(path).open('rb') as stream:
        data = stream.read(9_957_712)
    if len(data) != 9_957_711 or sha256(data).hexdigest() != MODEL_SHA:
        raise ValueError('Use the unmodified ZChip Mind checkpoint from zchip-auto')
    start = 12 + int.from_bytes(data[8:12], 'little')
    header = json.loads(data[12:start])
    return header, memoryview(data)[start:]


def floats(n):
    return (ct.c_float * n)()


class Decoder:
    def __init__(self, library, path=MODEL):
        self.header, body = weights(path)
        self._lib = ct.CDLL(str(Path(library).resolve(strict=True)))
        self._call = self._lib.zchip_run
        self._call.argtypes = [ct.c_int] * 3 + [ct.c_void_p, ct.c_size_t] * 5
        self._call.restype = ct.c_int
        self.tensors = {}
        start = 0
        for spec in self.header['tensors']:
            rows, count = spec['rows'], spec['count']
            scales = (ct.c_float * rows).from_buffer_copy(body, start)
            start += rows * 4
            length = (count * 14 + 7) // 8
            packed = (ct.c_uint8 * length).from_buffer_copy(body, start)
            start += length
            out = floats(count)
            self.run(0, w=scales, y=out, raw=packed)
            self.tensors[spec['name']] = out
        if start != len(body):
            raise ValueError('Unexpected weight layout')
        self.zeros = floats(1600)
        pairs = self.header['tokenizer']['merges']
        self.merges = {tuple(pair): i+258 for i, pair in enumerate(pairs)}
        self.vocab = [b'', b''] + [bytes([i]) for i in range(256)]
        for left, right in pairs:
            self.vocab.append(self.vocab[left] + self.vocab[right])

    def encode(self, text):
        raw = text.encode('utf8')
        if len(raw) > 4096:
            raise ValueError('Prompt exceeds 4096 bytes')
        ids = [v+2 for v in raw]
        while len(ids) > 1:
            rank, pos = min((self.merges.get(pair, 1600), i)
                            for i, pair in enumerate(zip(ids, ids[1:])))
            if rank == 1600:
                break
            ids[pos:pos+2] = [rank]
        return ids

    def run(self, op, x=None, w=None, b=None, y=None, raw=None, p=0, q=0):
        args = []
        for i, arr in enumerate((x, w, b, y, raw)):
            if arr is not None and (not isinstance(arr, ct.Array) or
                                    arr._type_ != (ct.c_uint8 if i == 4 else ct.c_float)):
                raise TypeError('Only typed engine buffers are accepted')
            args.extend((arr, len(arr) if arr is not None else 0))
        result = self._call(op, p, q, *args)
        if result < 0:
            raise ValueError(f'ZMath operation {op} failed with code {-result}')
        return result

    def session(self, tiled=True, *, pair=None, interference=False):
        if interference and not tiled:
            raise ValueError('Select one projection mode')
        return Session(self, 10 if interference else 6 if tiled else 5, pair)


class Session:
    """Private KV rows. A failed step does not advance the visible prefix."""
    def __init__(self, model, op, pair):
        self.model, self.op, self.pair = model, op, pair
        self.kv = [floats(256 * 512) for _ in range(6)]
        self.pos = 0

    def step(self, token, logits=True):
        if type(token) is not int or not 0 <= token < 1600 or self.pos >= 256:
            raise ValueError('Expected a vocabulary ID and an available context position')
        run, params = self.model.run, self.model.tensors

        def transform(op, x, length=256, w=None, b=None, p=0, q=0):
            y = floats(length)
            # Keeping the smallest four-lane projection local reduces
            # synchronization overhead without changing its arithmetic.
            if self.pair is not None and (op in (5, 10) or (op == 6 and len(w) >= 131072)):
                self.pair.project(self.model, op, x, w, b, y)
            else:
                run(op, x=x, w=w, b=b, y=y, p=p, q=q)
            return y

        def layer(op, x, name, length=256):
            return transform(op, x, length, params[name+'.weight'],
                             params.get(name+'.bias', self.model.zeros))

        state = transform(1, params['tok.weight'], w=params['pos.weight'], p=token, q=self.pos)
        for index, memory in enumerate(self.kv):
            prefix = f'blocks.{index}.'
            norm = layer(2, state, prefix+'ln1')
            qkv = layer(self.op, norm, prefix+'qkv', 768)
            run(7, x=qkv, y=memory, p=self.pos)
            attended = transform(8, qkv, w=memory, p=self.pos+1)
            state = transform(3, state, w=layer(self.op, attended, prefix+'proj'))
            norm = layer(2, state, prefix+'ln2')
            hidden = transform(4, layer(self.op, norm, prefix+'mlp.0', 1024), 1024)
            state = transform(3, state, w=layer(self.op, hidden, prefix+'mlp.2'))
        output = layer(self.op, layer(2, state, 'ln'), 'head', 1600) if logits else None
        self.pos += 1
        return output

    def prefill(self, tokens):
        if not tokens or self.pos + len(tokens) > 256:
            raise ValueError('Use 1 to 256 tokens including the saved prefix')
        for token in tokens[:-1]:
            self.step(token, logits=False)
        return self.step(tokens[-1])


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('prompt')
    ap.add_argument('--also', metavar='TEXT', help='Decode a second independent prompt on the same weights')
    ap.add_argument('--tokens', type=int, default=12, choices=range(1, 65), metavar='1..64')
    ap.add_argument('--chips', choices=('auto', '1', '2'), default='auto')
    ap.add_argument('--layout', choices=LAYOUTS, default='spiral')
    ap.add_argument('--interference', action='store_true', help='Simulate ideal Hadamard branch energies')
    args = ap.parse_args()
    prompts = (args.prompt,) if args.also is None else (args.prompt, args.also)
    for prompt in prompts:
        if not prompt or len(prompt.encode('utf8')) > 4096:
            ap.error('Enter a nonempty prompt of at most 4096 bytes')
    with tempfile.TemporaryDirectory(prefix='zchip-mind-') as tmp:
        model = Decoder(build(tmp))
        try:
            try:
                result = generate(model, prompts, args.tokens, args.chips, args.layout, args.interference)
            except ValueError as exc:
                ap.error(str(exc))
            # Escape sampled control bytes before printing to a terminal.
            print(json.dumps(result))
        finally:
            if os.name == 'nt':
                # No further calls into the temporary library.
                import _ctypes
                _ctypes.FreeLibrary(model._lib._handle)


def _continuation(model, ids, tokens, pair, interference):
    session = model.session(pair=pair, interference=interference)
    scores = session.prefill(ids)
    generated = []
    for _ in range(tokens):
        choice = model.run(9, x=scores)
        if choice < 2:
            break
        generated.append(choice)
        if session.pos == 256 or len(generated) == tokens:
            break
        scores = session.step(choice)
    return {'token_ids': generated,
            'continuation': b''.join(model.vocab[i] for i in generated).decode('utf8', 'replace')}


def generate(model, prompts, tokens=12, chips='auto', layout='spiral', interference=False):
    """One or two private contexts. The return order matches the prompt order."""
    if not isinstance(prompts, (tuple, list)) or len(prompts) not in (1, 2):
        raise ValueError('Provide one or two prompts')
    if type(tokens) is not int or not 1 <= tokens <= 64:
        raise ValueError('Expected 1 to 64 new tokens')
    if any(not isinstance(p, str) or not p for p in prompts):
        raise ValueError('Expected nonempty text for each prompt')
    inputs = [model.encode(p) for p in prompts]
    if any(len(ids) > 256 for ids in inputs):
        raise ValueError('Each prompt must fit in 256 tokens')
    both = len(inputs) == 2
    with dispatch(model, chips, layout, interference, independent=both) as pair:
        if not both:
            return _continuation(model, inputs[0], tokens, pair, interference)
        commands = [(_continuation, (model, ids, tokens, None, interference)) for ids in inputs]
        if pair is None:
            results = [fn(*args) for fn, args in commands]
        else:
            results = list(pair.execute(*commands))
        return {'results': results}


if __name__ == '__main__':
    main()
