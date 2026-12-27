"""Compare parity coverage of equal-size GGUF groups for located erasures.

Usage from zchip-code: python research/gguf_paired.py --check
Arithmetic only. This never reads a model, adds parity or predicts fault rates.
"""
from pathlib import Path
from itertools import combinations
from math import comb
from fractions import Fraction
import json
import sys

MODELS = {"projector": 921704832, "qwen35": 5629109120, "fit3": 30130932032}
REPORT = Path(__file__).resolve().parents[1] / "results" / "gguf-paired.json"


def ceil(a,b):
    return (a+b-1)//b


def counts(sizes, order, k):
    # Count sets of 0..k losses using up to order losses per bucket.
    coeff = [1] + [0]*k
    for m in sizes:
        for degree in range(k, 0, -1):
            coeff[degree] += m * coeff[degree-1]
            if order == 2 and degree >= 2:
                coeff[degree] += comb(m, 2) * coeff[degree-2]
    return coeff


def check_small():
    # Four v1 lanes, a short final row, two paired buckets.
    for n in (9,10,11,12):
        widths = [len(range(j, n, 4)) for j in range(4)]
        single = counts(widths, 1, n)
        paired = counts([sum(widths[:2]), sum(widths[2:])], 2, n)
        for degree in range(n+1):
            have, have2 = 0, 0
            for losses in combinations(range(n), degree):
                hist = [0]*4
                for i in losses:
                    hist[i%4] += 1
                one = max(hist) <= 1
                two = max(hist[0]+hist[1], hist[2]+hist[3]) <= 2
                if one and not two:
                    raise ValueError("lost a v1 success")
                have += int(one)
                have2 += int(two)
            if (single[degree], paired[degree]) != (have, have2):
                raise ValueError("small-case enumeration mismatch")


def model(size):
    n = ceil(size, 65536)
    unit = ceil(n,ceil(n,16384))
    widths, buckets, within = [], [], 0
    for start in range(0, n, unit):
        length = min(unit, n-start)
        lanes = ceil(length,128)
        if lanes % 2:
            raise ValueError("this comparison assumes even group widths")
        counts1 = [len(range(j,length,lanes)) for j in range(lanes)]
        widths.extend(counts1)
        buckets.extend(a+b for a,b in zip(counts1[::2],counts1[1::2]))
        within += comb(length,2)
    if sum(widths)!=n or sum(buckets)!=n or max(buckets)>256:
        raise ValueError("invalid width counts")
    v1, dual = counts(widths,1,64), counts(buckets,2,64)
    if any(a>b for a,b in zip(v1,dual)) or dual[2]!=comb(n,2):
        raise ValueError("incorrect pair coverage")
    result=[]
    for k in (2,8,32,64):
        total=comb(n,k)
        result.append(dict(k=k,sets=total,v1_success=v1[k],pq_success=dual[k],
                           v1_percent=round(float(100*Fraction(v1[k],total)),7),
                           pq_percent=round(float(100*Fraction(dual[k],total)),7)))
    return dict(bytes=size,blocks=n,parity_blocks=len(widths),paired_buckets=len(buckets),
                within_group_pairs=within,v1_blocked_pairs=comb(n,2)-v1[2],
                pq_blocked_pairs=comb(n,2)-dual[2],uniform_distinct_losses=result)


if __name__=="__main__":
    check_small()
    results={name:model(size) for name,size in MODELS.items()}
    text=json.dumps(results,indent=2)+"\n"
    if sys.argv[1:]==["--check"]:
        if REPORT.read_text("utf-8")!=text:
            raise ValueError("published table differs")
        print("Paired parity counts confirmed for three geometries.")
    elif sys.argv[1:]:
        raise SystemExit("usage: gguf_paired.py [--check]")
    else:
        print(text,end="")
