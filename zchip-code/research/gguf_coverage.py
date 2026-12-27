"""Count correctable logical block sets for two equal-budget XOR layouts."""
from array import array
from collections import Counter
from itertools import combinations
from math import comb
from pathlib import Path
import random
import sys


BLOCK, DEPTH, MAX_LANES = 65536, 128, 128
FILES = (("Projector", 921704832), ("qwen35", 5629109120), ("Fit 3", 30130932032))
BURSTS = (1, 2, 8, 64, "L", "L+1", 128, 192, 256)
SCATTER = (8, 32)
SEED, TRIALS = 20261227, 4096
REPORT = Path(__file__).resolve().parents[1] / "results" / "gguf-coverage.md"


def ceildiv(a, b):
    return (a + b - 1) // b


def plan(size):
    # ZCGGUF01, gguf/format.go plan() and layout.group().
    blocks = ceildiv(size, BLOCK)
    per_group = ceildiv(blocks, ceildiv(blocks, DEPTH * MAX_LANES))
    sizes = (min(per_group, blocks - first) for first in range(0, blocks, per_group))
    return [(n, ceildiv(n, DEPTH)) for n in sizes]


def layouts(groups):
    """Unique parity ID per lane, with identical lane populations on both sides."""
    v1, adjacent = array("I"), array("I")
    base = 0
    for n, lanes in groups:
        v1.extend(base + i % lanes for i in range(n))
        q, r = divmod(n, lanes)
        for j in range(lanes):
            adjacent.extend([base + j] * (q + (j < r)))
        base += lanes
    if Counter(v1) != Counter(adjacent) or len(v1) != sum(n for n, _ in groups):
        raise AssertionError("unbalanced comparison")
    return v1, adjacent


def burst_counts(ids, limit):
    # For each end position track the longest suffix free of lane collisions.
    # A suffix of length k contributes one window to every length 1 through k.
    last = {}
    hist = [0] * (limit + 1)
    start = 0
    for i, lane in enumerate(ids):
        start = max(start, last.get(lane, -1) + 1)
        last[lane] = i
        hist[min(limit, i - start + 1)] += 1
    for k in range(limit - 1, 0, -1):
        hist[k] += hist[k + 1]
    return hist


def stride_counts(groups, v1, adjacent):
    first = total = a = b = 0
    for n, lanes in groups:
        for i in range(first, first + n - lanes):
            a += v1[i] != v1[i + lanes]
            b += adjacent[i] != adjacent[i + lanes]
            total += 1
        first += n
    return total, a, b


def subset_counts(ids, limit):
    # Coefficients of the product of (1 + population * x) over parity lanes.
    ways = [1] + [0] * limit
    for population in Counter(ids).values():
        for k in range(limit, 0, -1):
            ways[k] += ways[k - 1] * population
    return ways


def paired_scatter(size, k, v1, adjacent):
    rng = random.Random(SEED + size + k)
    both = a = b = 0
    for _ in range(TRIALS):
        sample = rng.sample(range(len(v1)), k)
        ok1 = len({v1[i] for i in sample}) == k
        ok2 = len({adjacent[i] for i in sample}) == k
        both += ok1 and ok2
        a += ok1
        b += ok2
    return a, b, both


def self_check():
    groups = [(7, 3), (5, 2)]
    pair = layouts(groups)
    assert list(pair[0]) == [0, 1, 2, 0, 1, 2, 0, 3, 4, 3, 4, 3]
    assert list(pair[1]) == [0, 0, 0, 1, 1, 2, 2, 3, 3, 3, 4, 4]
    assert stride_counts(groups, *pair) == (7, 0, 6)
    for ids in pair:
        n = len(ids)
        bursts = burst_counts(ids, n)
        ways = subset_counts(ids, n)
        for k in range(1, n + 1):
            assert bursts[k] == sum(len(set(ids[i:i+k])) == k for i in range(n-k+1))
            assert ways[k] == sum(len(set(s)) == k for s in combinations(ids, k))
    assert plan(16384 * BLOCK + 1) == [(8193, 65), (8192, 64)]


def report():
    self_check()
    sizes, bursts, scatter, strides = [], [[] for _ in BURSTS], [], []
    for name, size in FILES:
        groups = plan(size)
        v1, adjacent = layouts(groups)
        n = len(v1)
        lanes, = {width for _, width in groups}  # constant within each case here
        parity = sum(width for _, width in groups)
        sidecar = 16 + 2 * 32 + 32 * n + BLOCK * parity
        sizes.append(f"| {name} | {size:,} | {n:,} | {len(groups)} | {lanes} | {parity:,} | {sidecar:,} |")
        counts = [burst_counts(ids, 256) for ids in (v1, adjacent)]
        # Independent boundary counts for these files. Every adjacent run
        # spans at least L blocks, and each group is longer than 256 blocks.
        assert all(m // lanes >= lanes and m > 256 for m, _ in groups)
        assert counts[1][2] == parity - 1 and counts[1][3] == 0
        for k in range(1, 257):
            expected = n-k+1 if k <= lanes else (len(groups)-1) * max(0, 2*lanes-k+1)
            assert counts[0][k] == expected
        for length, row in zip(BURSTS, bursts):
            k = {"L": lanes, "L+1": lanes+1}.get(length, length)
            row.append(f"{counts[0][k]:,} / {counts[1][k]:,}")
        total, a, b = stride_counts(groups, v1, adjacent)
        assert (total, a, b) == (n-parity, 0, len(groups)*lanes*(lanes-1))
        strides.append(f"| {name} | {lanes} | {total:,} | {a:,} | {b:,} |")
        ways = subset_counts(v1, max(SCATTER))
        for k in SCATTER:
            a, b, both = paired_scatter(size, k, v1, adjacent)
            exact = ways[k] / comb(n, k)
            scatter.append(f"| {name} | {k} | {exact:.4%} | {a:,} | {b:,} | {both:,} |")

    def lines(rows):
        return "\n".join(rows)

    table = [f"| {length} | " + " | ".join(row) + " |" for length, row in zip(BURSTS, bursts)]
    return f"""# GGUF recovery coverage at the same storage cost

**Interleaving protects contiguous bursts.** Every run of up to 110 damaged blocks in the projector, 112 in qwen35 and 124 in Fit 3 is recoverable in this simulation. Adjacent parity loses every burst of three or more. Uniform scatter has the same exact success probability under both layouts. Damage spaced one interleave width apart favours adjacent parity.

The simulation uses logical block indices and file lengths only. It assumes an intact recovery file, unchanged offsets and correctly located damaged blocks. A set is recoverable exactly when no parity lane has two damaged data blocks. The results do not measure hardware fault rates, decoder behaviour or repair speed.

## Matched layouts

| Case | File bytes | Blocks N | Groups | Lanes L per group | Parity blocks | Recovery bytes each |
|---|---:|---:|---:|---:|---:|---:|
{lines(sizes)}

Following [v1](../gguf/format.go), round up to 64 KiB blocks, including a short last block. Use G = ceil(N / 16,384) groups of up to ceil(N / G) blocks each. A group of n blocks gets L = ceil(n / 128) XOR lanes. [ZChip](../gguf/recovery.go) puts local block j in lane j mod L. The control fills L consecutive runs, giving each floor(n / L) blocks and one extra to each of the first n mod L runs. Both keep the same lane sizes, one 64 KiB parity block per lane, a 32-byte SHA-256 per data block and 80 bytes of header and final hashes.

## Every contiguous start

Cells show **v1 / adjacent** recoverable windows out of N − length + 1, including group boundaries. L is specific to each column. Beyond L, a burst can still fit if it splits across two groups without exceeding either width.

| Length in blocks | Projector | qwen35 | Fit 3 |
|---|---:|---:|---:|
{lines(table)}

## Uniform scatter

Each row pairs {TRIALS:,} sets of k distinct uniformly sampled blocks. Counts include successes shared by both. For the exact probability, take the coefficient of x^k in the product of (1 + m x) over lane sizes m and divide by C(N, k). The two layouts have identical lane populations, so differences in sampled counts reflect sampling variation.

| Case | k | Exact for either | v1 | Adjacent | Both |
|---|---:|---:|---:|---:|---:|
{lines(scatter)}

## Deliberate stride collisions

Enumerate every pair (j, j + L) within one group. Both blocks always share a v1 lane. Adjacent parity succeeds when the pair crosses a run boundary.

| Case | Stride | Pairs | v1 | Adjacent |
|---|---:|---:|---:|---:|
{lines(strides)}

Reproduce from `zchip-code` with `python research/gguf_coverage.py --check`. Omit `--check` to print the tables. The [script](../research/gguf_coverage.py) checks a small layout by exhaustive enumeration. Scatter uses Python 3.12 `Random({SEED} + file_bytes + k).sample(range(N), k)` in each row.
"""


if __name__ == "__main__":
    text = report()
    if sys.argv[1:] == ["--check"]:
        if text != REPORT.read_text(encoding="utf-8"):
            raise SystemExit("Coverage report differs. Rerun without --check to inspect.")
        print("Coverage checks and report match.")
    elif len(sys.argv) == 1:
        sys.stdout.buffer.write(text.encode("utf-8"))
    else:
        raise SystemExit("usage: gguf_coverage.py [--check]")
