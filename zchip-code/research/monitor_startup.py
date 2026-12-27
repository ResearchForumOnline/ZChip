#!/usr/bin/env python3
"""Check the published paired timings, or repeat the experiment with local Go.

The default operation reads CSV files only. --run uses an isolated profile and
an ephemeral loopback port. No installed monitor, network download or UI is used.
"""
import argparse
import csv
import io
import json
import os
from pathlib import Path
import re
from statistics import median
import subprocess
import tempfile


HERE = Path(__file__).resolve().parent
AUTO = HERE.parent.parent / "zchip-auto"
TRIALS = "monitor-startup-trials.csv"
SUMMARY = "monitor-startup-summary.csv"
MODEL_SHA = "dff41a443769826f5158cd3b20fd8e3b4a0b2ef673b521a5badb703f8ddda09e"
RUNS, PAIRS = 2, 20
TASKS = ("startup", "reopen")
MODES = ("full", "managed")
FIELDS = ("run", "task", "pair", "order", "mode", "elapsed_ns", "allocated_bytes",
          "retained_heap_delta_bytes", "tensor_bytes")
METRICS = ("median_ms", "p90_ms", "min_ms", "max_ms", "median_allocated_bytes",
           "median_retained_heap_delta_bytes", "tensor_bytes")


def encode_csv(records):
    out = io.StringIO(newline="")
    writer = csv.DictWriter(out, fieldnames=tuple(records[0]), lineterminator="\n")
    writer.writeheader()
    writer.writerows(records)
    return out.getvalue()


def parse_log(text, run):
    """Whitelist measurements, never copy absolute paths or test logs into CSVs."""
    rows = []
    metadata = [line for line in text.splitlines() if line.startswith("METADATA ")]
    pattern = r"METADATA go[\d.]+ [a-z0-9]+/[a-z0-9]+ threads=\d+ stock=9957711 SHA=" + MODEL_SHA
    if len(metadata) != 1 or not re.fullmatch(pattern, metadata[0]) or "PASS" not in text.splitlines():
        raise ValueError("unexpected Go metadata, model digest or test failure")
    for line in text.splitlines():
        if line.startswith("TRIAL "):
            q = json.loads(line[6:])
            values = [run] + [q[k] for k in ("Task", "Pair", "Order", "Mode", "NS", "AllocBytes",
                                            "RetainedHeapDelta", "RetainedTensorBytes")]
            rows.append(dict(zip(FIELDS, values)))
    return metadata[0], rows


def summarize(rows):
    """Reconstruct matched pairs by key. Reject gaps, duplicates and order drift."""
    data = {}
    for raw in rows:
        if tuple(raw) != FIELDS:
            raise ValueError("unexpected raw CSV columns")
        q = {k: v if k in ("task", "mode") else int(v) for k, v in raw.items()}
        key = q["run"], q["task"], q["pair"], q["mode"]
        run, task, pair, mode = key
        if (key in data or not 1 <= run <= RUNS or task not in TASKS
                or not 1 <= pair <= PAIRS or mode not in MODES):
            raise ValueError("duplicate or unexpected trial")
        if q["order"] != (1 if (mode == "full") == (pair % 2 == 1) else 2):
            raise ValueError("trial order changed")
        tensor_bytes = 0 if task == "reopen" else (5623808 * 5 if mode == "full" else 1600 * 256 * 4)
        if q["elapsed_ns"] <= 0:
            raise ValueError(f"timer did not advance for {key}")
        if q["allocated_bytes"] < 0 or q["tensor_bytes"] != tensor_bytes:
            raise ValueError(f"invalid allocation or retained tensor size for {key}")
        data[key] = q
    if len(data) != RUNS * len(TASKS) * PAIRS * len(MODES):
        raise ValueError("incomplete paired experiment")

    output = []
    for run in [*range(1, RUNS + 1), "all"]:
        runs = range(1, RUNS + 1) if run == "all" else [run]
        keys = [(i, pair) for i in runs for pair in range(1, PAIRS + 1)]
        for task in TASKS:
            row = {"run": run, "task": task, "pairs": len(keys)}
            times = {}
            for mode in MODES:
                batch = [data[i, task, p, mode] for i, p in keys]
                t = times[mode] = [q["elapsed_ns"] for q in batch]
                p90 = sorted(t)[(9 * len(t) + 9) // 10 - 1]
                values = [f"{v / 1e6:.6f}" for v in (median(t), p90, min(t), max(t))]
                values.extend(f"{median(q[k] for q in batch):.1f}"
                              for k in ("allocated_bytes", "retained_heap_delta_bytes"))
                values.append(batch[0]["tensor_bytes"])
                row.update(zip((mode + "_" + key for key in METRICS), values))
            full, managed = times["full"], times["managed"]
            row["managed_wins"] = sum(a > b for a, b in zip(full, managed))
            row["median_reduction_pct"] = f"{100 * (1 - median(managed) / median(full)):.4f}"
            row["median_paired_ratio"] = f"{median(a / b for a, b in zip(full, managed)):.6f}"
            output.append(row)
    return output


def reference_function(file, signature, new_signature, call, replacement):
    """Derive the control from the same checkout. Stop if the loader changes."""
    source = (AUTO / file).read_text(encoding="utf-8")
    start = source.index(signature)
    body = source[start:source.index("\n}", start) + 2]
    if body.count(call) != 1:
        raise ValueError("review the startup control against the new loader")
    return body.replace(signature, new_signature, 1).replace(call, replacement, 1)


def rerun(go, destination):
    if destination.exists():
        raise FileExistsError("choose a new output directory to preserve prior trials")
    reference = reference_function("service.go", "func NewService(", "func fullServiceForMeasurement(",
                                   "loadBundledMind(s.agentPath)", "loadFullForMeasurement(s.agentPath)")
    loader = reference_function("agent.go", "func loadBundledMind(", "func loadFullForMeasurement(",
                                "return decodeMindTensors(stockMind, path, true)",
                                "return decodeMind(stockMind, path)")
    probe = (HERE / "monitor_startup_test.go.txt").read_text(encoding="utf-8")
    rows, metadata = [], []
    with tempfile.TemporaryDirectory(prefix="zchip-startup-") as directory:
        work = Path(directory).resolve()
        overlay, test = work / "overlay.json", work / "probe.txt"
        test.write_text(probe + "\n" + reference + "\n\n" + loader + "\n", encoding="utf-8")
        path = AUTO / "monitor_measurement_overlay_test.go"
        if path.exists():
            raise FileExistsError("refusing to hide an existing Go test")
        overlay.write_text(json.dumps({"Replace": {str(path): str(test)}}), encoding="utf-8")
        env = dict(os.environ, GOPROXY="off", GOTOOLCHAIN="local", GOWORK="off",
                   GOFLAGS="-buildvcs=false", ZCHIP_DATA_DIR=str(work / "profile"),
                   TEMP=str(work), TMP=str(work), TMPDIR=str(work), GOTMPDIR=str(work))
        for run in range(1, RUNS + 1):
            args = [go, "test", "-count=1", "-overlay=" + str(overlay),
                    "-run", "^TestMonitorStartupPaired$", "-v", "."]
            proc = subprocess.run(args, cwd=AUTO, env=env, stdout=subprocess.PIPE,
                                  text=True, encoding="utf-8", errors="replace", timeout=600)
            if proc.returncode:
                raise RuntimeError("local startup probe failed\n" + proc.stdout[-1500:])
            info, batch = parse_log(proc.stdout, run)
            metadata.append(info)
            rows.extend(batch)
            print(f"Run {run} completed with {len(batch)} observations", flush=True)
    result = summarize(rows)
    destination.mkdir()
    (destination / TRIALS).write_bytes(encode_csv(rows).encode("ascii"))
    (destination / SUMMARY).write_bytes(encode_csv(result).encode("ascii"))
    (destination / "environment.txt").write_bytes(("\n".join(metadata) + "\n").encode("ascii"))
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run", type=Path, metavar="NEW_DIRECTORY", help="run the local paired probe")
    parser.add_argument("--go", default="go", help="Go executable for --run")
    options = parser.parse_args()
    if options.run:
        summary = rerun(options.go, options.run.resolve())
    else:
        for prefix in ("qpc-", ""):
            with (HERE / (prefix + TRIALS)).open(encoding="ascii", newline="") as fp:
                summary = summarize(csv.DictReader(fp))
            if (HERE / (prefix + SUMMARY)).read_text(encoding="ascii") != encode_csv(summary):
                raise ValueError("published aggregate differs from the raw measurements")
        print("Verified both sets of pairs and both published summaries. Original run:")
    for r in summary:
        if r["run"] == "all":
            print(f"{r['task']}  {r['full_median_ms']} to {r['managed_median_ms']} ms"
                  f"  {r['managed_wins']}/{r['pairs']} faster")


if __name__ == "__main__":
    main()
