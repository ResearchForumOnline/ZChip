#!/usr/bin/env python3
"""Reproduce the paired in-memory ZChip Mind decoder comparison on one CPU."""
import argparse
import csv
import json
import os
from pathlib import Path
from statistics import median
import subprocess
import tempfile


HERE = Path(__file__).resolve().parent
AUTO = HERE.parent.parent / "zchip-auto"
BASE = "b0fac2dc307bf099ba4d8b2bc7bccfa0c2985e5d"
FIELDS = "case pair first previous_ns current_ns previous_alloc_bytes current_alloc_bytes".split()


def frozen():
    """Insert only the previous loader and unpacker from the pinned release."""
    def extract(name, start, stop):
        source = subprocess.check_output(
            ["git", "show", f"{BASE}:zchip-auto/{name}.go"], cwd=AUTO, encoding="utf-8")
        return source[source.index("func " + start + "("):source.index(stop)]

    loader = extract("agent", "decodeMindTensors", "// WriteAgentWeights writes")
    unpack = extract("mind_decode", "unpackMind", "func expandRows(")
    return (loader + unpack).replace("decodeMindTensors(", "baselineDecode(").replace(
        "unpackMind(", "baselineUnpack(")


def run(output):
    template = (HERE / "mind_decode_test.go.txt").read_text(encoding="utf-8")
    with tempfile.TemporaryDirectory() as temp:
        source = Path(temp) / "pairs.go"
        source.write_text(template.replace("// INSERT_BASELINE", frozen()), encoding="utf-8")
        overlay = Path(temp) / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(AUTO / "decoder_pairs_test.go"): str(source)}}),
                           encoding="utf-8")
        log = subprocess.check_output(
            ["go", "test", "-p=1", "-overlay", str(overlay), "-vet=off", "-count=1",
             "-run", "^TestMindDecoderPairs$", "-v", "."], cwd=AUTO, encoding="utf-8",
            env=dict(os.environ, GOMAXPROCS="1", CGO_ENABLED="0", GOPROXY="off", GOTOOLCHAIN="local"))
    lines = log.splitlines()
    if "PASS" not in lines:
        raise ValueError("comparison did not complete")
    with output.open("x", newline="", encoding="utf-8") as f:
        writer = csv.writer(f, lineterminator="\n")
        writer.writerow(FIELDS)
        for line in lines:
            if line.startswith("MIND_ROW "):
                writer.writerow(line.split()[1].split(","))
            if line.startswith(("MIND_ENV ", "MIND_FAULTS ")):
                print(line)


def summarize(path):
    with path.open(encoding="utf-8", newline="") as f:
        records = csv.DictReader(f)
        if records.fieldnames != FIELDS:
            raise ValueError("unexpected columns")
        data = list(records)
    if len(data) != 48:
        raise ValueError("need 16 pairs per workload")
    for task in ("guide", "clean", "sparse"):
        pairs = [r for r in data if r["case"] == task]
        if [int(r["pair"]) for r in pairs] != list(range(1, 17)):
            raise ValueError("unexpected pair sequence")
        for i, row in enumerate(pairs, 1):
            if int(row["first"]) != i % 2 or any(int(row[key]) <= 0 for key in FIELDS[3:5]):
                raise ValueError("unexpected order or timing")
        old, new, before, after = [median(int(r[k]) for r in pairs) for k in FIELDS[3:]]
        wins = sum(int(r["current_ns"]) < int(r["previous_ns"]) for r in pairs)
        print(f"{task} {old/1e6:.3f} -> {new/1e6:.3f} ms, {(new/old-1)*100:+.2f}%, "
              f"{wins}/16 faster, median allocation {before:,.0f} -> {after:,.0f} bytes")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run", type=Path, help="run a fresh paired test into a new CSV file")
    args = parser.parse_args()
    if args.run:
        run(args.run)
        summarize(args.run)
    else:
        for name in ("mind-decode-pairs.csv", "mind-decode-pairs-repeat.csv"):
            print(name)
            summarize(HERE / name)
