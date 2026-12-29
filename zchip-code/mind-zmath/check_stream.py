"""Run this test from this directory with a compiled mind library as its argument."""
import sys
import threading
from mind import Decoder, generate
from prompt_stream import prompt_stream


def reject(cls, func, *args):
    try:
        func(*args)
    except cls:
        return
    raise AssertionError('Unexpectedly accepted input')


def check(model):
    if not __debug__:
        raise RuntimeError('Enable assertions')
    ids = [22, 371, 260, 434, 269, 34, 1, 2, 1599, 0, 42, 256]
    for mode in (False, True):
        for units in ('1', '2'):
            with prompt_stream(model, chips=units, interference=mode) as stream:
                rows = stream._session.kv
                for sample, used in [(ids, 0), (ids, 11), (ids[:4], 3),
                                     (ids[1:], 0), (ids, 0), (ids + [77], 12),
                                     (ids + [78], 12), (ids[:1], 0), (ids[:1], 0)]:
                    expected = model.session(interference=mode)
                    reference = bytes(expected.prefill(sample))
                    actual = stream.prefill(sample)
                    assert bytes(actual) == reference and stream.reused == used
                    assert all(bytes(a) == bytes(b) for a, b in zip(rows, expected.kv))
                    actual[0] = 5000.0
                for bad in ([257] * 257, [True], [1.0], [1600], [-1], [], 'text'):
                    reject(ValueError, stream.prefill, bad)
                for prompt in ('ZChip is', 'ZChip and V14', 'ZChip', 'Ζχ', 'ZChip is'):
                    expected = generate(model, [prompt], tokens=3, chips='1', interference=mode)
                    assert stream.generate(prompt, 3) == expected
                failures = []
                def other():
                    try:
                        stream.prefill(ids)
                    except RuntimeError:
                        failures.append(1)
                thread = threading.Thread(target=other)
                thread.start()
                thread.join()
                assert failures == [1]
                stream.reset()
                assert not any(any(bytes(a)) for a in rows)
                stream.prefill(ids)
                assert stream.reused == 0
            reject(RuntimeError, stream.prefill, ids)
            assert not any(any(bytes(a)) for a in rows)

    def broken(session, rest):
        session.step(rest[0])
        raise RuntimeError('Simulated device failure')

    with prompt_stream(model, chips='1', batch=broken, min_batch=5) as stream:
        stream.prefill(ids[:3])
        expected = bytes(model.session().prefill(ids))
        assert bytes(stream.prefill(ids)) == expected
        assert stream.batch_failed and stream.reused == 3 and stream.route == 'cpu'

    def interrupted(session, rest):
        session.step(rest[0])
        raise InterruptedError('cancelled')

    with prompt_stream(model, chips='1', batch=interrupted, min_batch=1) as stream:
        reject(InterruptedError, stream.prefill, ids)
        assert not stream._ids and not stream._session.pos and stream.reused == 0

    tokens = ids * 21 + [33, 1, 0, 1]
    expected = model.session()
    with prompt_stream(model) as stream:
        assert bytes(stream.prefill(tokens)) == bytes(expected.prefill(tokens))
        assert bytes(stream.prefill(tokens)) == bytes(model.session().prefill(tokens))
        assert stream.reused == 255
    print('CPU streams passed. Includes exact logits, contexts, reset, failure, interruption and isolation.')


if __name__ == '__main__':
    check(Decoder(sys.argv[1]))
