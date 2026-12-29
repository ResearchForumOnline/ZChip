"""Measure the work done on one scheduled Auto wake with synthetic activity."""
import argparse
import csv
from itertools import permutations
import json
import os
from pathlib import Path
from statistics import median
import subprocess
import tempfile
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
DATA = HERE / "guide"
BUILDS = {"release": "dd5e3493599bca6f942e1e999c31773ab126d288",
          "core": "af5544719f1a7f3f26c271e20170a5a31adb224f", "candidate": None}
WORK = ["empty_active", "named_active", "named_busy", "manual_active", "named_idle"]
# Count only these direct native calls. No production file is rewritten.
PROBES = {
    "h, err := syscall.CreateFile(ptr, access,": "OpenPath",
    "kind, typeErr := syscall.GetFileType(h)": "GetKind",
    "infoErr := syscall.GetFileInformationByHandle(h, &info)": "FileInfo",
    'ok, _, _ := kernel32w.NewProc("QueryDosDeviceW").Call': "Device",
    'kind, _, _ := kernel32w.NewProc("GetDriveTypeW").Call': "Drive",
    "handle, _, _ := query.Call(0,": "EventQuery",
}


def compile_test(tag, rev, d, env):
    tree = ROOT
    if rev:
        tree = d / tag
        archive = d / (tag + ".zip")
        subprocess.run(["git", "archive", "--format=zip", "-o", archive, rev, "zchip-auto", "zchip-code"],
                       cwd=ROOT, check=True)
        with zipfile.ZipFile(archive) as z:
            z.extractall(tree)
    auto = tree / "zchip-auto"
    src = auto / "model_paths_windows.go"
    data = src.read_text(encoding="utf8")
    for site, counter in PROBES.items():
        if data.count(site) != 1:
            raise ValueError(f"Update the overlay for {site}")
        data = data.replace(site, "calls." + counter + "++\n\t" + site)
    data += ("\ntype nativeCalls struct{\n"
             "    OpenPath, GetKind, FileInfo, Drive, Device, EventQuery int\n}\nvar calls nativeCalls\n")
    generated = d / f"{tag}-paths.go"
    generated.write_text(data, encoding="utf8")
    overlay = d / f"{tag}-overlay.json"
    harness = "foreground_probe_windows_test.go"
    if (auto / harness).exists():
        raise ValueError("Overlay target already exists")
    overlay.write_text(json.dumps({"Replace": {
        str(src): str(generated), str(auto / harness): str(DATA / (harness + ".txt")),
    }}), encoding="utf8")
    subprocess.run(["go", "test", "-overlay=" + str(overlay), "-c", "-o", d / f"{tag}.exe", "."],
                   cwd=auto, env=env, check=True)


def collect(path):
    if os.name != "nt":
        raise SystemExit("Repeat this experiment on Windows. CSV checks work on any platform.")
    rows = []
    env = dict(os.environ, GOMAXPROCS="1", GOWORK="off", CGO_ENABLED="0")
    with tempfile.TemporaryDirectory() as d:
        d = Path(d)
        for tag, rev in BUILDS.items():
            compile_test(tag, rev, d, env)
        for pair, order in enumerate(permutations(BUILDS), 1):
            for name in order:
                run = subprocess.run([d / f"{name}.exe", "-test.run=^TestForegroundProbe$", "-test.v"],
                                     cwd=d, env=env, capture_output=True, text=True, timeout=120)
                if run.returncode:
                    raise RuntimeError(run.stdout + run.stderr)
                samples = [json.loads(line[6:]) for line in run.stdout.splitlines() if line.startswith("probe ")]
                if len(samples) != 5:
                    raise ValueError(run.stdout)
                rows.extend(dict(Pair=pair, Build=name, **r) for r in samples)
    with path.open("x", newline="") as stream:
        out = csv.DictWriter(stream, fieldnames=list(rows[0]), lineterminator="\n")
        out.writeheader()
        out.writerows(rows)


def verify(path):
    with path.open(newline="") as stream:
        rows = list(csv.DictReader(stream))
    expected = [(i, name, work) for i, order in enumerate(permutations(BUILDS), 1)
                for name in order for work in WORK]
    if [(int(r["Pair"]), r["Build"], r["Scenario"]) for r in rows] != expected:
        raise ValueError("Unexpected sample order or count")
    for task in WORK:
        print(task)
        for name in BUILDS:
            items = [r for r in rows if r["Scenario"] == task and r["Build"] == name]
            deferred = name == "candidate" and task in WORK[:3]
            for r in items:
                if (int(r["NS"]) <= 0 or int(r["Discovery"]) != int(not deferred) or
                        int(r["Guards"]) != int(not deferred and task != "empty_active")):
                    raise ValueError(r)
                if deferred and any(int(r[k]) for k in ["Off", "ReadBytes", *PROBES.values()]):
                    raise ValueError("Deferral reached file operations")
                if not deferred and (int(r["OpenPath"]) < 17 or int(r["FileInfo"]) < 17):
                    raise ValueError("Missing native probes")
            ms = median(int(r["NS"]) for r in items) / 1e6
            print(name, f"{ms:.4f} ms", {k: sorted({int(r[k]) for r in items}) for k in
                                         ("OpenPath", "EventQuery", "Other", "Reads", "Writes")})


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run", type=Path, help="save a new run to a fresh CSV on Windows")
    args = parser.parse_args()
    if args.run:
        collect(args.run)
    for data in ([args.run] if args.run else [DATA / "foreground-pairs.csv", DATA / "repeat/foreground-pairs.csv"]):
        verify(data)
