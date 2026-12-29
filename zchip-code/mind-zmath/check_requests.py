"""Regression checks for V14 load, two-prompt inference and the caller/worker barrier."""
from pathlib import Path
import ctypes as ct
import threading
from concurrent.futures import ThreadPoolExecutor
from unittest.mock import patch
import argparse
import random

from mind import Decoder, generate, floats
from units import Pair, dispatch, choose_units


def must_fail(kind, fn, *args):
    try:
        fn(*args)
    except kind:
        return
    raise AssertionError('Expected '+kind.__name__)


def barrier():
    with Pair() as pair:
        for bad in (None, (0, ()), (int, 3), (int,), (), 'bad'):
            must_fail(TypeError, pair.execute, (str, (1,)), bad)
        for reverse in (False, True):
            for bad,kind in [((pair.close, ()), RuntimeError),
                             ((pair.execute, ((str, (2,)), (str, (3,)))), RuntimeError),
                             ((int, ('bad',)), ValueError)]:
                done = threading.Event()
                commands = [bad, (done.set, ())]
                if reverse:
                    commands.reverse()
                must_fail(kind, pair.execute, *commands)
                assert done.is_set()
                assert pair.execute((str, (1,)), (str, (2,))) == ('1','2')
        def request(i):
            return pair.execute((int, (i,)), (int, (i+2,)))
        with ThreadPoolExecutor(max_workers=5) as pool:
            assert list(pool.map(request, range(1000))) == [(i,i+2) for i in range(1000)]
    pair.close()
    must_fail(RuntimeError, pair.execute, (str, (1,)), (str, (2,)))


def check_words(model):
    tags = (Path(__file__).resolve().parent.parent/'mind14'/'mind.lut').read_bytes()
    legal = [i for i,rank in enumerate(tags) if rank < 32]
    assert len(legal)==32
    scale = (ct.c_float*1)(0.25)
    for n in (1,2,3,4,5,31,32,63,65,2047,2048,2049):
        words = random.Random(n).choices(legal,k=n)
        bits = sum(v << (14*i) for i,v in enumerate(words))
        length = (n*14+7)//8
        def decode(value, size=length):
            raw = value.to_bytes(length,'little')[:size]
            result = floats(n)
            model.run(0, w=scale, y=result, raw=(ct.c_uint8*len(raw)).from_buffer_copy(raw))
            return list(result)
        assert decode(bits)==[(tags[v]-16)*0.25 for v in words]
        must_fail(ValueError, decode, bits, length-1)
        for i in sorted({0,n//2,n-1}):
            for bit in range(14):
                must_fail(ValueError, decode, bits ^ (1 << (i*14+bit)))


def prompts(model):
    requests = ['ZChip is','The input is 5','π × four arms','V14']
    for bad in ([],[''],['A',0],['A',''],['A','B','C'],'A',['A','z'*4097]):
        must_fail(ValueError, generate, model, bad)
    for bad in (0,65,True):
        must_fail(ValueError, generate, model, ['A'],bad)
    for h in (False,True):
        expected = [generate(model,[q],4,'1',interference=h) for q in requests]
        for schedule,count in [('halves','2'),('stripes','1'),('spiral','auto'),('mirror','2')]:
            for i,j in [(0,1),(1,0),(2,3),(2,2)]:
                assert generate(model,[requests[i],requests[j]],4,count,schedule,h)['results']==[expected[i],expected[j]]
        with Pair() as pair:
            # Suppress one of the two outputs of the startup probe.
            with patch.object(pair, 'execute', return_value=None):
                assert not choose_units(model, pair, h, independent=True)
        with patch('units.available_cpus',return_value=1),dispatch(model,'auto','spiral',h,independent=True) as pair:
            assert pair is None
    # A failed dual dispatch leaves the model usable with the same weights.
    with Pair() as pair:
        must_fail(ValueError,pair.execute,(model.session().step,(-1,)),(model.session().step,(0,)))
        a,b=pair.execute((model.session().step,(1,)),(model.session().step,(1,)))
        assert a is not b and bytes(a)==bytes(b)


if __name__=='__main__':
    if not __debug__:
        raise RuntimeError('Run with assertions enabled')
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument('library',type=Path)
    args=ap.parse_args()
    model=Decoder(args.library)
    barrier()
    check_words(model)
    prompts(model)
    assert not any(t.name.startswith('ZChip-') for t in threading.enumerate())
    print('Word validation, command isolation, fallback and independent requests passed')
