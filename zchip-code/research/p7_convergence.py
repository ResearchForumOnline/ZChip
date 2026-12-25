"""Retrospective P7 prefix analysis. Read three supplied data files, never the driver."""

import argparse
import json
from math import fsum, isfinite
from pathlib import Path
from statistics import median


PREFIXES = (1, 10, 100, 500)
EPS = 1e-12  # Only for support and relative error. TV includes every bin.


def measure(counts, shots, probs):
    residuals = [n / shots - p for n, p in zip(counts, probs)]
    tv = fsum(map(abs, residuals)) / 2
    absolute = max(range(len(probs)), key=lambda i: abs(residuals[i]))
    relative = max((i for i, p in enumerate(probs) if p > EPS),
                   key=lambda i: abs(residuals[i]) / probs[i])

    def detail(i):
        return dict(bin=i, count=counts[i], shots=shots, reference=probs[i],
                    residual=residuals[i], abs_relative=abs(residuals[i]) / probs[i]
                    if probs[i] > EPS else None)

    return tv, detail(absolute), detail(relative)


def summarize(names, circuits, history):
    variable = [k for k in names if circuits[k]["support"] > 1]
    fixed = sorted(set(names) - set(variable))
    rows = []
    increases = {}
    for j, step in enumerate((*PREFIXES, "final")):
        tv = {k: history[k][j][0] for k in names}
        a = max(names, key=lambda k: abs(history[k][j][1]["residual"]))
        r = max(names, key=lambda k: history[k][j][2]["abs_relative"])
        rows.append(dict(batch=step, median_tv=median(tv.values()),
                         variable_median_tv=median(tv[k] for k in variable),
                         max_tv=max(tv.values()), max_tv_circuit=max(tv, key=tv.get),
                         max_abs_bin=dict(circuit=a, **history[a][j][1]),
                         max_relative_bin=dict(circuit=r, **history[r][j][2])))
        if j:
            increases[step] = [k for k in variable if tv[k] > history[k][j - 1][0]]
    return dict(circuits=len(names), shots=sum(circuits[k]["shots"] for k in names),
                bins=sum(circuits[k]["bins"] for k in names), deterministic=fixed,
                max_deterministic_tv=max(max(circuits[k]["tv"]) for k in fixed),
                variable_increases_ending_at=increases, checkpoints=rows)


def analyze(folder):
    pred = json.loads((folder / "sim_predictions.json").read_bytes())
    status = json.loads((folder / "sim_status.json").read_bytes())
    probs = {k: v["exact_probs"] for k, v in pred.items()}
    family = {k: "dir" if k.startswith("dir") else "small" for k in pred}
    counts = {k: [0] * len(p) for k, p in probs.items()}
    shots, batches = dict.fromkeys(pred, 0), dict.fromkeys(pred, 0)
    history = {k: [] for k in pred}
    gaps, previous = [], None
    with (folder / "sim_progress.jsonl").open("rb") as stream:
        for line_no, line in enumerate(stream, 1):
            row = json.loads(line)
            k, ts, n, values = row["circuit"], row["ts"], row["shots"], row["counts"]
            cap = 4_000_000 if family[k] == "dir" else 10_000_000
            if (row["batch"] != batches[k] + 1 or n <= 0 or
                    n != min(cap, pred[k]["target_shots"] - shots[k]) or
                    len(values) != len(probs[k]) or sum(values) != n or
                    any(type(v) is not int or v < 0 for v in values)):
                raise ValueError(f"inconsistent batch at line {line_no}")
            if previous is not None and ts - previous > 60:
                gaps.append(dict(before_line=line_no, unix_start=previous,
                                 unix_end=ts, seconds=ts - previous))
            previous = ts
            counts[k] = [x + y for x, y in zip(counts[k], values)]
            shots[k] += n
            batches[k] += 1
            if batches[k] in PREFIXES:
                history[k].append(measure(counts[k], shots[k], probs[k]))

    circuits = {}
    for k, p in probs.items():
        if (not all(isfinite(v) and v >= 0 for v in p) or abs(fsum(p) - 1) > EPS or
                batches[k] <= PREFIXES[-1] or counts[k] != pred[k]["sweep_counts"] or
                not shots[k] == pred[k]["sweep_shots"] == pred[k]["target_shots"]):
            raise ValueError(f"inconsistent reference or final tally for {k}")
        history[k].append(measure(counts[k], shots[k], p))
        circuits[k] = dict(family=family[k], bins=len(p), support=sum(v > EPS for v in p),
                           batches=batches[k], shots=shots[k], tv=[m[0] for m in history[k]])
    groups = {}
    for group, size in (("dir", 36), ("small", 60)):
        keys = sorted(k for k in pred if family[k] == group)
        if (len(keys) != size or sum(shots[k] for k in keys) != 500_000_000_000 or
                status["per_family"][group]["achieved"] != 500_000_000_000):
            raise ValueError(f"inconsistent {group} totals")
        groups[group] = summarize(keys, circuits, history)
    if status["achieved_total"] != sum(shots.values()) or status["circuits_complete"] != 96:
        raise ValueError("status and batch log disagree")
    bins = [(v, n) for k, p in probs.items() for v, n in zip(p, counts[k])]
    return dict(prefix_order=[*PREFIXES, "final"], support_threshold=EPS,
                batches=sum(batches.values()), shots=sum(shots.values()),
                bins=len(bins), zero_reference_bins=sum(v == 0 for v, _ in bins),
                tiny_reference_bins=sum(0 < v <= EPS for v, _ in bins),
                shots_in_excluded_relative_bins=sum(n for v, n in bins if v <= EPS),
                max_normalization_error=max(abs(fsum(p) - 1) for p in probs.values()),
                gaps_over_60s=gaps, families=groups, circuits=circuits)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path, help="directory containing the three sim_* files")
    args = parser.parse_args()
    print(json.dumps(analyze(args.folder), indent=2, allow_nan=False))
