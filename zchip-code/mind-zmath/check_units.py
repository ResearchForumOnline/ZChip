"""Validate and compare one and two simulated projection devices on the same weights."""
from pathlib import Path
from contextlib import ExitStack
import argparse
import ctypes as ct
import hashlib
import json
import math
import statistics as st
import sys
import threading
import time

from mind import Decoder, floats
from units import Pair, LAYOUTS, assignment, dispatch, choose_units
from unittest.mock import patch


IDS = [371, 34, 269, 34, 99, 34, 60, 12]


def run(model, ids, pair=None, interference=False):
    session = model.session(pair=pair, interference=interference)
    return [bytes(session.step(token)) for token in ids]


def check(model):
    if not __debug__:
        raise RuntimeError('Leave assertions enabled')
    for method in LAYOUTS:
        for n in range(1, 201):
            plan = assignment(method, n)
            assert len(plan) == n and set(plan) <= {1, 2}
            assert abs(plan.count(1)-plan.count(2)) <= 2
        with Pair(method) as pair:
            try:
                pair.execute((int, ('bad',)), (int, ('7',)))
            except ValueError:
                pass
            else:
                raise AssertionError('Lost error on the command queue')
            assert pair.execute((int, ('9',)), (int, ('3',))) == (9, 3)
            for fn, args in [(pair.close, ()), (pair.execute, ((int, (0,)), (int, (1,))))]:
                try:
                    pair.execute((fn,args), (int,(0,)))
                except RuntimeError:
                    pass
                else:
                    raise AssertionError('Worker attempted a recursive join')
            assert run(model, [0, 1599], pair) == run(model, [0, 1599])
        try:
            pair.execute((int, (0,)), (int, (1,)))
        except RuntimeError:
            pass
        else:
            raise AssertionError('Closed device accepted more work')
    # Probe the two measurement branches against explicit unnormalized
    # sum/difference amplitudes and an independent dot product.
    x, w, b = floats(256), floats(1024), floats(4)
    for i in range(256):
        x[i] = math.sin(i+1)
        w[i] = x[i]
        w[256+i] = -x[i]
        w[512+i] = math.cos(i+1)
    y = floats(4)
    model.run(10, x, w, b, y)
    for j in range(4):
        dot = math.fsum(x[i]*w[256*j+i] for i in range(256))
        assert abs(y[j]-dot) < 1e-5
    for owner, raw in [(1, b''), (2, b'\x03'), (0,b'\x01'), (3,b'\x01')]:
        try:
            model.run(10, x, w, b, y, (ct.c_uint8*len(raw)).from_buffer_copy(raw), owner)
        except ValueError:
            continue
        raise AssertionError('Invalid descriptor reached a writer')
    with patch('units.available_cpus', return_value=1), dispatch(model, 'auto', 'spiral', False) as p:
        assert p is None
    with patch('units.available_cpus', return_value=4):
        for wins in [True, False]:
            with patch('units.choose_units', return_value=wins), dispatch(model, 'auto', 'spiral', False) as p:
                assert (p is not None) == wins
        with dispatch(model, '2', 'spiral', False) as pair:
            with patch.object(pair, 'project', return_value=None):
                assert choose_units(model, pair, False) is False
    assert not any(t.name in ('ZChip-1','ZChip-2') for t in threading.enumerate())


def comparison(a, b):
    assert len(a) == len(b)
    peak, decisions, mismatched = 0., 0, 0
    for original, candidate in zip(a,b):
        x, y = memoryview(original).cast('f'), memoryview(candidate).cast('f')
        assert len(x) == len(y) == 1600
        assert all(map(math.isfinite, y))
        peak = max(peak, max(abs(u-v) for u,v in zip(x,y)))
        mismatched += sum(u!=v for u,v in zip(x,y))
        decisions += (max(range(1600),key=x.__getitem__) != max(range(1600),key=y.__getitem__))
    return {'max_error': peak, 'changed_values': mismatched, 'changed_winners': decisions}


def trials(model, reps):
    # Warm units, deterministic balanced cyclic order and its reversal.
    # Worker creation and checkpoint loading are outside the timed interval.
    rows = []
    with ExitStack() as stack:
        devices = {name:stack.enter_context(Pair(name)) for name in LAYOUTS}
        modes = {'one': (None, False), **{k:(v,False) for k,v in devices.items()},
                 'one_h':(None,True), 'spiral_h':(devices['spiral'],True)}
        controls = {h:run(model, IDS, interference=h) for h in [False, True]}
        reference = controls[False]
        delta = comparison(reference, controls[True])
        assert delta['max_error'] < .0002 and not delta['changed_winners']
        keys = list(modes)
        for i in range(-1, reps):
            shift = i % len(keys)
            order = keys[shift:]+keys[:shift]
            if (i // len(keys)) % 2:
                order.reverse()
            row = {}
            for key in order:
                pair, h = modes[key]
                start = time.perf_counter()
                actual = run(model, IDS, pair, h)
                seconds = time.perf_counter()-start
                assert actual == controls[h], key
                row[key] = seconds
            if i >= 0:
                rows.append(row)
                print('Projection trial', i+1, file=sys.stderr, flush=True)
        # Parallel requests have private K/V state. They may only share weights.
        second = list(reversed(IDS))
        golden = (reference, run(model, second))
        pair = devices['spiral']
        independent = []
        for i in range(-1, reps):
            row = {}
            for parallel in ((0,1) if i%2 == 0 else (1,0)):
                start = time.perf_counter()
                if parallel:
                    got = pair.execute((run,(model,IDS)), (run,(model,second)))
                else:
                    got = run(model, IDS), run(model, second)
                row['parallel' if parallel else 'sequential'] = time.perf_counter()-start
                assert got == golden
            if i >= 0:
                independent.append(row)
        def report(data):
            return dict(times=data, median_seconds={k:st.median(row[k] for row in data) for k in data[0]})
        return dict(ids=IDS, scores=hashlib.sha256(b''.join(reference)).hexdigest(),
                    branch_comparison=delta, projection=report(rows), streams=report(independent))


if __name__ == '__main__':
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('library', type=Path, help='Fresh trusted build of the device')
    ap.add_argument('--rounds', type=int, default=0)
    args = ap.parse_args()
    if not 0 <= args.rounds <= 28:
        ap.error('rounds must be between 0 and 28')
    model = Decoder(args.library)
    check(model)
    if args.rounds:
        print(json.dumps(trials(model, args.rounds), indent=2))
    else:
        print('Passed instruction, amplitude, ownership and session checks')
