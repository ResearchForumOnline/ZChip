"""Compare two trusted ZChip Code builds on the same disposable GGUF.

Uses fresh processes and the operating system's normal file cache. Records
wall time, not CPU time. The reference digest and repair checks are independent
of both executables. No private file or network access is needed.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
from statistics import median
import struct
import subprocess
import tempfile
import time


MIB = 1 << 20
BLOCK = 65536
OPS = ("protect", "check", "repair")


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


def digest(p):
    with p.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def generate(f, size):
    # One synthetic 1-D tensor, 64-byte header, deliberately short final block.
    header = struct.pack("<4sIQQQ4sIQIQ4x", b"GGUF", 3, 1, 0, 4, b"test", 1, (size - 64) // 4, 0, 0)
    floats = bytearray(MIB)
    for i in range(MIB // 4):
        struct.pack_into("<I", floats, i * 4, 0x3f000000 | (i * 214013 & 0x007fffff))
    with f.open("xb") as out:
        out.write(header)
        for i in range(0, size - 64, MIB):
            struct.pack_into("<I", floats, 0, 0x3f000000 | (i // MIB))
            out.write(floats[:min(MIB, size - 64 - i)])
    require(f.stat().st_size == size, "fixture size")


def inject(f, damaged, size):
    # First two blocks and a short tail occupy different lanes at these sizes.
    with f.open("rb") as src, damaged.open("xb") as dst:
        for i in range(0, size, MIB):
            b = bytearray(src.read(MIB))
            if i == 0:
                b[0] ^= 1
                b[BLOCK + 17] ^= 0x5a
            if i + len(b) == size:
                b = b[:-13]
            dst.write(b)
    require(damaged.stat().st_size == size - 13, "damaged size")


def compare(args, folder):
    require(args.mib in (32, 64, 128, 256, 512), "unsupported fixture size")
    require(args.pairs >= 2 and args.pairs % 2 == 0, "use a positive even pair count")
    exes = [args.before.resolve(strict=True), args.after.resolve(strict=True)]
    fingerprints = [digest(e) for e in exes]
    size = args.mib * MIB + 32
    healthy, broken, side = [folder / n for n in ("sample.gguf", "damaged.gguf", "trusted.zcr")]
    generate(healthy, size)
    inject(healthy, broken, size)
    pin, bad = digest(healthy), digest(broken)
    env = dict(os.environ, GOMAXPROCS=str(args.procs))
    trials = {}

    def run(idx, op, target):
        record = target if op == "protect" else side
        cmd = [str(exes[idx]), "gguf", op, "-sha256", pin, "-json", "-recovery", str(record)]
        if op == "repair":
            cmd += ["-out", str(target)]
        damaged = op == "repair"
        cmd.append(str(broken if damaged else healthy))
        start = time.perf_counter_ns()
        proc = subprocess.run(cmd, cwd=folder, env=env, capture_output=True,
                              stdin=subprocess.DEVNULL, timeout=300,
                              creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        elapsed = time.perf_counter_ns() - start
        require(proc.returncode == 0, f"{op} failed ({proc.returncode})")
        r = json.loads(proc.stdout)
        require(r["Pinned"] and r["SHA256"] == pin and r["ModelBytes"] == size, "pin or size")
        require(r["ActualSHA256"] == (bad if damaged else pin), "input digest")
        require(r["Status"] == dict(protect="protected", check="healthy", repair="repaired")[op], "status")
        require(r["DamagedBlocks"] == (3 if damaged else 0) and not r["BlockedLanes"], "damage count")
        require(r["InputBytes"] == size - (13 if damaged else 0), "input length")
        if damaged:
            require(r["Offsets"] == [0, BLOCK, size - 32], "damage positions")
            require(digest(target) == pin, "repair failed independent readback")
        if op == "protect" and target != side:
            require(digest(target) == baseline, "different recovery bytes")
        return elapsed

    run(0, "protect", side)
    baseline = digest(side)
    for j, op in enumerate(OPS):
        rows = []
        for i in range(-1, args.pairs):
            order = (i + j) % 2
            pair = [0, 0]
            for idx in (order, 1 - order):
                with tempfile.TemporaryDirectory(dir=folder) as tmp:
                    pair[idx] = run(idx, op, Path(tmp) / "new")
            if i >= 0:
                rows.append(dict(first=("before", "after")[order], before_ns=pair[0], after_ns=pair[1]))
        b, a = (median(row[key] for row in rows) for key in ("before_ns", "after_ns"))
        wins = sum(row["before_ns"] > row["after_ns"] for row in rows)
        trials[op] = dict(before_ns=b, after_ns=a, reduction_pct=round(100 * (1-a/b), 2),
                          wins=wins, pairs=rows)
        print(f"{op} {b/1e6:.2f} -> {a/1e6:.2f} ms, {wins}/{len(rows)} faster", flush=True)
    require([digest(e) for e in exes] == fingerprints, "an executable changed")
    require((digest(healthy), digest(broken), digest(side)) == (pin, bad, baseline), "input changed")
    return dict(schema="gguf-overlap-v1", system=platform.system(), arch=platform.machine(),
                gomaxprocs=args.procs, before_sha256=fingerprints[0], after_sha256=fingerprints[1],
                size=size, healthy_sha256=pin, damaged_sha256=bad, recovery_sha256=baseline,
                parity_file_bytes=side.stat().st_size, results=trials, passed=True)


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    for key in ("before", "after", "scratch", "output"):
        p.add_argument("--" + key, type=Path, required=True)
    p.add_argument("--mib", type=int, default=128)
    p.add_argument("--pairs", type=int, default=12)
    p.add_argument("--procs", type=int, choices=(1, 2, 3, 4), default=4)
    args = p.parse_args()
    if args.output.exists():
        p.error("choose a new output file")
    args.scratch.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=args.scratch.resolve()) as name:
        data = compare(args, Path(name))
    with args.output.open("x", encoding="utf-8", newline="\n") as out:
        json.dump(data, out, indent=2)
        out.write("\n")
