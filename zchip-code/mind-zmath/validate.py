"""Compare every weight and full-prefix float64 NumPy inference with the CPU device."""
from pathlib import Path
import argparse
import hashlib
import json
import os
import statistics
import sys
import time

for key in ('OPENBLAS_NUM_THREADS', 'MKL_NUM_THREADS', 'OMP_NUM_THREADS'):
    os.environ[key] = '1'
import numpy as np
from mind import Decoder, HERE, floats, weights


def unpack():
    header, body = weights()
    tags = (HERE.parent / 'mind14/mind.lut').read_bytes()
    if hashlib.sha256(tags).hexdigest() != '4cec6afb224bc05153179dcbe3f0da6b5c75e3ed3b5e4312be0d2a2ed2414253':
        raise ValueError('Wrong reference table')
    tags = np.frombuffer(tags, dtype='u1')
    result = {}
    offset = 0
    for spec in header['tensors']:
        rows, n = spec['rows'], spec['count']
        scale = np.frombuffer(body, dtype='<f4', count=rows, offset=offset)
        offset += rows * 4
        size = (n*14 + 7)//8
        data = np.frombuffer(body, dtype='u1', count=size, offset=offset)
        offset += size
        bits = np.unpackbits(data, bitorder='little')[:14*n].reshape(n, 14)
        ids = tags[bits @ (1 << np.arange(14, dtype=np.int32))]
        if np.any(ids >= 32):
            raise ValueError('Damaged V14 word')
        signed = ids.astype(np.float32) - 16
        result[spec['name']] = (signed.reshape(rows, -1) * scale[:, None]).reshape(spec['shape'])
    return result


def reference(src, ids):
    # Recompute the entire causal prefix independently, without a cache or tiled projections.
    def linear(x, name):
        return x @ src[name+'.weight'].T + src.get(name+'.bias', 0)

    def norm(x, name):
        normalized = (x-x.mean(-1, keepdims=True)) / np.sqrt(x.var(-1, keepdims=True) + 1e-5)
        return normalized * src[name+'.weight'] + src[name+'.bias']

    n = len(ids)
    state = src['tok.weight'][ids].astype(np.float64) + src['pos.weight'][:n]
    for j in range(6):
        prefix = f'blocks.{j}.'
        qkv = linear(norm(state, prefix+'ln1'), prefix+'qkv')
        q,k,v = qkv.reshape(n, 3, 8, 32).transpose(1,2,0,3)
        scores = q @ k.transpose(0,2,1) / np.sqrt(32)
        scores[:,np.triu_indices(n,1)[0],np.triu_indices(n,1)[1]] = -np.inf
        exp = np.exp(scores - scores.max(-1, keepdims=True))
        out = ((exp / exp.sum(-1, keepdims=True)) @ v).transpose(1,0,2).reshape(n,256)
        state = state + linear(out, prefix+'proj')
        z = linear(norm(state, prefix+'ln2'), prefix+'mlp.0')
        activation = .5*z*(1+np.tanh(np.sqrt(2/np.pi)*(z + .044715*z**3)))
        state = state + linear(activation, prefix+'mlp.2')
    return linear(norm(state, 'ln'), 'head')


def validate(decoder):
    if not __debug__:
        raise RuntimeError('Run Python without -O to enable all correctness checks')
    values = unpack()
    for name, truth in values.items():
        np.testing.assert_array_equal(np.ctypeslib.as_array(decoder.tensors[name]), truth.ravel())
    report = dict(weights=sum(x.size for x in values.values()), tables=len(values), max_error=0.0, logits=0)
    prompts = [[0], [1599, 1, 2], decoder.encode('ZChip is'), decoder.encode('What is V14?'),
               list(np.random.default_rng(11).integers(0, 1600, size=17).tolist())]
    for ids in prompts:
        cached = decoder.session()
        serial = decoder.session(tiled=False)
        expected = reference(values, ids)
        for i, word in enumerate(ids):
            logits = cached.step(word)
            assert bytes(logits) == bytes(serial.step(word))
            actual = np.ctypeslib.as_array(logits)
            assert decoder.run(9, x=logits) == expected[i].argmax()
            error = float(np.max(np.abs(expected[i]-actual)))
            assert error < 0.0002, error
            report['max_error'] = max(report['max_error'], error)
            report['logits'] += len(actual)
        replay = decoder.session().prefill(ids)
        assert bytes(replay) == bytes(logits)
    # Last legal attention position and an explicit capacity failure.
    edge = decoder.session()
    edge.pos = 255
    edge.step(2)
    for bad in (0, -1, 1600, 1.0):
        try:
            (edge if bad == 0 else decoder.session()).step(bad)
        except ValueError:
            pass
        else:
            raise AssertionError('invalid input was accepted')
    for op, x, w, n in [(2, 255, 256, 1), (6, 256, 1023, 4), (8, 256, 511, 1)]:
        try:
            decoder.run(op, x=floats(x), w=floats(w), b=floats(256), y=floats(n), p=1)
        except ValueError:
            pass
        else:
            raise AssertionError('short ports were accepted')
    # Interleave unequal prefixes to detect accidental cross-session state.
    a, b = decoder.session(), decoder.session()
    for session, seq in [(a, [1,4]), (b, [7]), (a, [3]), (b, [4,1,3])]:
        session.prefill(seq)
    for session, seq in [(a,[1,4,3,5]),(b,[7,4,1,3,5])]:
        assert bytes(session.step(5)) == bytes(decoder.session().prefill(seq))
    return report


def compare(decoder, pairs):
    # Identical input IDs and logits. Translation, loading and file I/O are excluded.
    ids = [371, 34, 269, 34, 99, 34, 60, 12]
    def run(mode):
        start = time.perf_counter()
        sess = decoder.session(tiled=mode != 'serial')
        outputs = []
        for index, word in enumerate(ids):
            y = decoder.session().prefill(ids[:index+1]) if mode == 'replay' else sess.step(word)
            outputs.append(bytes(y))
        return time.perf_counter()-start, outputs
    times = []
    golden = None
    modes = ('serial', 'tile4', 'replay')
    for pair in range(-1, pairs):
        row = {}
        for mode in (modes if pair % 2 == 0 else modes[::-1]):
            elapsed, actual = run(mode)
            if golden is None:
                golden = actual
            assert actual == golden
            row[mode] = elapsed
        if pair >= 0:
            times.append(row)
            print(pair, row, file=sys.stderr, flush=True)
    return {'tokens': ids, 'seconds': times, 'median_seconds': {
        k:statistics.median(row[k] for row in times) for k in modes}}


def full_context(model):
    from units import dispatch
    ids = np.random.default_rng(602912).integers(0, 1600, size=256).tolist()
    expected = reference(unpack(), ids)
    outputs = {}
    for key in ('one', 'spiral', 'spiral_h'):
        rows = []
        h = key == 'spiral_h'
        with dispatch(model, '1' if key == 'one' else '2', 'spiral', h) as pair:
            session = model.session(pair=pair, interference=h)
            for token in ids:
                rows.append(np.ctypeslib.as_array(session.step(token)).copy())
            assert session.pos == 256
            try:
                session.step(2)
            except ValueError:
                pass
            else:
                raise AssertionError('Exceeded capacity')
        scores = np.array(rows)
        if key == 'one':
            baseline = scores
        if key == 'spiral':
            assert scores.tobytes() == baseline.tobytes()
        error = float(np.abs(scores-expected).max())
        diff = float(np.abs(scores-baseline).max())
        misses = int((scores.argmax(-1) != expected.argmax(-1)).sum())
        outputs[key] = dict(scores=int(scores.size), max_error=error, max_diff=diff,
                            changed=int((scores != baseline).sum()), mismatches=misses,
                            sha=hashlib.sha256(scores.tobytes()).hexdigest())
        assert np.isfinite(scores).all() and error < .0002 and not misses
    return outputs


if __name__ == '__main__':
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('library', type=Path, help='Trusted local library produced by mind.build')
    ap.add_argument('--pairs', type=int, default=0)
    ap.add_argument('--full', action='store_true', help='Also run a continuous 256-token comparison')
    args = ap.parse_args()
    if not 0 <= args.pairs <= 30:
        ap.error('pairs must be between 0 and 30')
    model = Decoder(args.library)
    result = validate(model)
    print(result, file=sys.stderr, flush=True)
    if args.full:
        result['context'] = full_context(model)
    if args.pairs:
        result['benchmark'] = compare(model, args.pairs)
    print(json.dumps(result, indent=2))
