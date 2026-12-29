"""Audit the checked-in Windows guide experiment or reproduce it in an isolated Go overlay."""
import argparse
import csv
import json
import math
import os
from pathlib import Path
import re
from statistics import median
import subprocess
import tempfile

from repair_control import controls

HERE = Path(__file__).resolve().parent
DATA = HERE / "guide"
ORDERS = [(0, 1, 2), (2, 1, 0), (1, 2, 0), (0, 2, 1), (2, 0, 1), (1, 0, 2)]


def write_csv(path, rows):
    if not rows:
        raise ValueError(f"No measurements for {path.name}")
    with path.open("x", newline="") as stream:
        writer = csv.DictWriter(stream, fieldnames=list(rows[0]), lineterminator="\n")
        writer.writeheader()
        writer.writerows(rows)


def collect(directory):
    if os.name != "nt":
        raise SystemExit("Repeat this experiment on Windows. CSV verification works on any platform.")
    directory.mkdir()
    with tempfile.TemporaryDirectory() as tmp:
        tmp = Path(tmp)
        source = controls(tmp, with_guide=True)[2] / "zchip-auto"
        files = {str(source / p.stem): str(p) for p in DATA.glob("*_windows_test.go.txt")
                 if p.name != "foreground_probe_windows_test.go.txt"}
        if len(files) != 4 or any(Path(p).exists() for p in files):
            raise ValueError("Unexpected test overlay")
        overlay = tmp / "probe.json"
        overlay.write_text(json.dumps({"Replace": files}), encoding="utf8")
        env = dict(os.environ, CGO_ENABLED="0", GOMAXPROCS="1", GOWORK="off")
        exe = tmp / "guide.exe"
        subprocess.run(["go", "test", "-overlay=" + str(overlay), "-c", "-o", exe, "."],
                       cwd=source, env=env, check=True)
        for label, tests, workers in [
                ("three-way", "GeometryABC|MindGuideExactScores|MindGuidePartialTile|MindReadOnlyAnswers|"
                 "MindTopicAudit|BundledGuideMatchesFullModel", 1),
                ("dual", "SplitGuideIsolation|DualGuideThroughput", 2),
                ("paced", "DualGuidePaced", 2)]:
            env["GOMAXPROCS"] = str(workers)
            result = subprocess.run([exe, f"-test.run=^Test({tests})$", "-test.v", "-test.timeout=300s"],
                                    cwd=source, env=env, capture_output=True, text=True)
            if result.returncode:
                raise RuntimeError(result.stdout + result.stderr)
            for line in result.stdout.splitlines():
                if line.startswith(("validated ", "permuted ", "exact split ")):
                    print(line)
            if label == "paced":
                rows = [dict(work=w, pair=p, single_ns=a, split_ns=b) for w, p, a, b in
                        re.findall(r"^paced (\w+) (\d+) (\d+) (\d+)", result.stdout, re.M)]
            else:
                rows = [json.loads(line[7:]) for line in result.stdout.splitlines() if line.startswith("sample ")]
            write_csv(directory / f"guide-{label}.csv", rows)


def observations(path):
    with path.open(newline="") as stream:
        return list(csv.DictReader(stream))


def report(directory, dual=False):
    suffix = "dual" if dual else "three-way"
    rows = observations(directory / f"guide-{suffix}.csv")
    names = ["one", "split", "independent"] if dual else ["scalar", "linear", "spiral"]
    tasks = ["mixed", "audit", "known", "abstain", "service"]
    tasks += ["two_queries", "eight_queries"] if dual else ["startup"]
    if [*dict.fromkeys(row["Case"] for row in rows)] != tasks:
        raise ValueError("Unexpected workload list")
    for task in tasks:
        group = [row for row in rows if row["Case"] == task]
        rounds = 12 if dual or task == "startup" else 18
        expected = [(i + 1, names[j]) for i in range(rounds) for j in ORDERS[i % 6]]
        if [(int(row["Pair"]), row["Treatment"]) for row in group] != expected:
            raise ValueError("Missing or reordered observations")
        variants = [[row for row in group if row["Treatment"] == name] for name in names]
        if len({row["N"] for row in group}) != 1 or any(
                int(row[k]) <= 0 for row in group for k in ("N", "NS", "Cycles")):
            raise ValueError("Invalid sample")
        by_query = [[int(r["NS"]) / int(r["N"]) / 1000 for r in data] for data in variants]
        times = list(map(median, by_query))
        print(task, " ".join(f"{name}={duration:.3f} us" for name, duration in zip(names, times)))
        for metric in ("Cycles", "Bytes"):
            print(metric, *(round(median(int(r[metric]) / int(r["N"]) for r in data)) for data in variants))
        for a, b in ([(0, 1), (0, 2)] if dual else [(0, 2), (1, 2)]):
            ratios = [y / x for x, y in zip(by_query[a], by_query[b])]
            print(names[b], "vs", names[a], f"{100*(times[b]/times[a]-1):+.1f}% change of medians, "
                  f"{100*(median(ratios)-1):+.1f}% median paired change, "
                  f"faster {sum(r < 1 for r in ratios)}/{rounds}")


def report_paced(directory):
    rows = observations(directory / "guide-paced.csv")
    if len(rows) != 126:
        raise ValueError("Incomplete paced series")
    for task, count in (("audit", 78), ("known", 48)):
        subset = [r for r in rows if r["work"] == task]
        if [int(r["pair"]) for r in subset] != list(range(1, count + 1)):
            raise ValueError("Missing paced pair")
        a, b = ([int(r[key]) / 1000 for r in subset] for key in ("single_ns", "split_ns"))
        if min(a + b) <= 0:
            raise ValueError("Invalid paced interval")
        p, q = [sorted(v)[math.ceil(count * .95) - 1] for v in (a, b)]
        print(task, f"paced us {median(a):.2f} -> {median(b):.2f}, p95 {p:.2f} -> {q:.2f}, "
              f"faster {sum(y < x for x, y in zip(a, b))}/{count}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run", type=Path, help="save new measurements to a fresh directory on Windows")
    args = parser.parse_args()
    if args.run:
        collect(args.run)
    directory = args.run or DATA
    for run in ([directory] if args.run else [DATA, DATA / "repeat"]):
        print("Series", run.name)
        report(run)
        report(run, True)
        report_paced(run)
