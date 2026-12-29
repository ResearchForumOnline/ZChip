"""Validate checked-in measurements or repeat the paired Auto benchmarks."""
import argparse
import csv
import os
from pathlib import Path
import re
import shutil
from statistics import median
import subprocess
import tempfile
import zipfile


HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
BEFORE = "dd5e3493599bca6f942e1e999c31773ab126d288"
GUIDE = "BenchmarkManagedGuideCheck"
MODEL = "BenchmarkModelIntegrity/"
OPERATIONS = (GUIDE, MODEL + "Verify", MODEL + "Protect", MODEL + "Repair")
MIB = (16, 64, 256)
COLUMNS = "mib pair edition work loops ns_op bytes_op allocs_op mb_s".split()


def schedule():
    for size in MIB:
        for pair in range(1, 7):
            for edition in (("before", "after") if pair % 2 else ("after", "before")):
                yield size, pair, edition


def compile_tests(tmp, env):
    # Use an isolated archive of the fixed baseline. Only the harness is new.
    archive = tmp / "baseline.zip"
    subprocess.run(["git", "archive", "--format=zip", "-o", archive, BEFORE,
                    "zchip-auto", "zchip-code"], cwd=ROOT, check=True)
    before = tmp / "before"
    with zipfile.ZipFile(archive) as z:
        z.extractall(before)
    test = "zchip-auto/workload_bench_test.go"
    shutil.copyfile(ROOT / test, before / test)
    for path, name in ((before, "before"), (ROOT, "after")):
        subprocess.run(["go", "test", "-c", "-o", tmp / (name + ".exe"), "."],
                       cwd=path / "zchip-auto", check=True, env=env)


def collect(destination):
    env = dict(os.environ, GOMAXPROCS="4", CGO_ENABLED="0", GOWORK="off")
    env.pop("ZCHIP_BENCH_MODEL", None)
    with tempfile.TemporaryDirectory() as tmpdir, destination.open("x", newline="") as f:
        tmp = Path(tmpdir)
        compile_tests(tmp, env)
        writer = csv.writer(f, lineterminator="\n")
        writer.writerow(COLUMNS)
        hashes = {}
        for size, pair, edition in schedule():
            env["ZCHIP_BENCH_MIB"] = str(size)
            output = ""
            for target, loops in (("ManagedGuideCheck", 10), ("ModelIntegrity", 1)):
                result = subprocess.run(
                    [tmp / (edition + ".exe"), "-test.run=^$", "-test.bench=" + target,
                     f"-test.benchtime={loops}x", "-test.count=1", "-test.v"],
                    cwd=tmp, env=env, stdout=subprocess.PIPE, text=True)
                if result.returncode:
                    raise RuntimeError(result.stdout)
                output += result.stdout
            data = re.search(r"bytes (\d+) input ([a-f0-9]{64}) sidecar ([a-f0-9]{64})", output)
            if (not data or int(data[1]) != size << 20 or
                    hashes.setdefault(size, data.groups()) != data.groups()):
                raise ValueError("input or recovery record changed between runs")
            times = re.findall(
                r"^(Benchmark[\w/]+)-\d+\s+(\d+)\s+(\d+) ns/op\s+([\d.]+) MB/s\s+"
                r"(\d+) B/op\s+(\d+) allocs/op", output, re.M)
            if tuple(item[0] for item in times) != OPERATIONS:
                raise ValueError(output)
            for name, count, ns, rate, allocated, allocs in times:
                writer.writerow([size, pair, edition, name, count, ns, allocated, allocs, rate])
            f.flush()
            print(size, pair, edition, flush=True)
        for digest in hashes.values():
            print(*digest)


def validate(path):
    rows = {}
    with path.open(newline="") as f:
        reader = csv.DictReader(f)
        if reader.fieldnames != COLUMNS:
            raise ValueError("unexpected columns")
        for size, pair, edition in schedule():
            for task in OPERATIONS:
                row = next(reader)
                key = int(row["mib"]), int(row["pair"]), row["edition"], row["work"]
                if key != (size, pair, edition, task):
                    raise ValueError(f"unexpected row {key}")
                if int(row["loops"]) != (10 if task == GUIDE else 1):
                    raise ValueError("unexpected iteration count")
                elapsed = int(row["ns_op"])
                nbytes = 9957711 if task == GUIDE else size << 20
                if elapsed <= 0 or abs(float(row["mb_s"]) - nbytes * 1000 / elapsed) > 0.01:
                    raise ValueError("inconsistent throughput")
                rows[key] = elapsed, int(row["bytes_op"])
        if next(reader, None) is not None:
            raise ValueError("extra observations")
    for task in OPERATIONS:
        for sizes in ([MIB] if task == GUIDE else [[s] for s in MIB]):
            old, new = ([rows[size, pair, edition, task] for size in sizes for pair in range(1, 7)]
                        for edition in ("before", "after"))
            a, b = [median(item[0] for item in group) / 1e6 for group in (old, new)]
            x, y = [median(item[1] for item in group) for group in (old, new)]
            wins = sum(n[0] < o[0] for o, n in zip(old, new))
            paired = median(n[0] / o[0] for o, n in zip(old, new))
            print(f"{task} {sizes}  {a:.2f} -> {b:.2f} ms  {100*(b/a-1):+.2f}%"
                  f"  median paired change {100*(paired-1):+.2f}%  faster {wins}/{len(new)}"
                  f"  {x:,.0f} -> {y:,.0f} B/op")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run", type=Path, metavar="NEW.csv", help="run both builds and save to a fresh file")
    args = parser.parse_args()
    if args.run:
        collect(args.run)
    validate(args.run or (HERE / "model-io-pairs.csv"))
