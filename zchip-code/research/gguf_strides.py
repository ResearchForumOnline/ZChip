"""Same-budget experiment on every pair of blocks within a parity group.

Run python research/gguf_strides.py --check [--zmath /path/to/zmath].
No model files, recovery data, hardware access or third-party modules.
"""
from collections import Counter
from functools import lru_cache
from itertools import combinations
from pathlib import Path
import argparse
import json
import subprocess

ROOT = Path(__file__).resolve().parents[2]
REPORT = ROOT / "zchip-code/results/gguf-strides.json"
SIZES = {"projector": 921704832, "qwen35": 5629109120, "fit3": 30130932032}


def divup(a, b):
    return (a + b - 1) // b


@lru_cache(None)
def group(n, width, mode, engine):
    lanes = [[] for _ in range(width)]
    offset = 0
    for row, start in enumerate(range(0, n, width)):
        for c in range(min(n - start, width)):
            lanes[(c + offset) % width].append(start + c)
        if mode:
            offset += 1 + ((row * (row + 1) // 2) % 127) % mode
    sizes = list(map(len, lanes))
    if max(sizes) > 128 or max(sizes) - min(sizes) > 1:
        raise ValueError("Unbalanced lanes")
    # Each collision pair is visited once. Every other within-group pair
    # must fall in distinct lanes. Pairs across groups are always distinct.
    lost = Counter(j - i for lane in lanes for i, j in combinations(lane, 2))
    if engine:
        result = subprocess.run([str(engine), "run", str(ROOT / "zmath/gguf_lanes.zm"),
                                 str(n), str(width), str(mode)], capture_output=True,
                                text=True, check=True, timeout=30)
        observed = list(map(int, result.stdout.strip().split()))
        if observed != [min(lost), lost[width], sum(lost.values())]:
            raise ValueError(f"ZMath disagreement {n}, {width}, {mode}, {observed}")
    return lost, sorted(sizes)


def run(size, engine):
    blocks = divup(size, 65536)
    unit = divup(blocks, divup(blocks, 16384))
    lengths = [min(unit, blocks - start) for start in range(0, blocks, unit)]
    widths = {divup(n, 128) for n in lengths}
    if len(widths) != 1:
        raise ValueError("This experiment requires a common width")
    width, = widths
    out = dict(bytes=size, blocks=blocks, width=width, groups=len(lengths),
               pairs_within=sum(n * (n - 1) // 2 for n in lengths))
    previous = None
    for key, mode in (("v1", 0), ("rotation8", 8)):
        hist = Counter()
        populations = []
        for n in lengths:
            lost, sizes = group(n, width, mode, engine)
            hist.update(lost)
            populations.extend(sizes)
        if previous is not None and previous != populations:
            raise ValueError("Lane populations differ")
        previous = populations
        pairs = lambda d: sum(max(0, n - d) for n in lengths)

        def worst(a, b):
            d = max(range(a, b + 1), key=lambda d: hist[d] / pairs(d))
            return dict(distance=d, blocked=hist[d], possible=pairs(d))

        out[key] = dict(guaranteed_burst_blocks=min(hist), total_blocked=sum(hist.values()),
                        width_pairs=pairs(width), width_blocked=hist[width],
                        width_minus_one_blocked=hist[width-1],
                        worst_to_two_widths=worst(1, 2 * width),
                        worst_above_two_to_32_widths=worst(2 * width + 1, 32 * width),
                        near_width=[(d, hist[d], pairs(d)) for d in range(width-8, width+1)])
        if min(hist) < width - mode or (mode == 0 and hist[width] != pairs(width)) or (mode and hist[width]):
            raise ValueError("Spacing or lag invariant failed")
    if out["v1"]["total_blocked"] != out["rotation8"]["total_blocked"]:
        raise ValueError("Collision totals differ")
    return out


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--zmath", type=Path)
    opts = parser.parse_args()
    engine = opts.zmath.resolve(strict=True) if opts.zmath else None
    output = json.dumps({k: run(n, engine) for k, n in SIZES.items()}, indent=2) + "\n"
    if opts.check:
        if REPORT.read_text("utf-8") != output:
            raise ValueError("Results differ")
        print("Matched all three models, both layouts" + (" and ZMath" if engine else ""))
    else:
        print(output, end="")


if __name__ == "__main__":
    main()
