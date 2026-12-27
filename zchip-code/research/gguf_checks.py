"""Time full read-only checks of one already protected local GGUF.

Run only with trusted binaries and your own files. Results include the
model and recovery hashes, without local paths. No file data is exported.
"""
import argparse
import json
import os
from pathlib import Path
import platform
from statistics import median
import subprocess
import time

from gguf_overlap import digest, require


def run(a):
    require(a.pairs >= 2 and a.pairs % 2 == 0, "use a positive even pair count")
    pin = a.sha256.lower()
    require(len(pin) == 64 and len(bytes.fromhex(pin)) == 32, "expected a SHA-256")
    exes = [a.before.resolve(strict=True), a.after.resolve(strict=True)]
    model = a.model.resolve(strict=True)
    record = a.recovery.resolve(strict=True)
    require(model.is_file() and record.is_file() and not model.samefile(record), "bad inputs")
    env = dict(os.environ, GOMAXPROCS=str(a.procs))
    files = [model, record]
    binary_ids = [digest(e) for e in exes]
    record_id = digest(record)
    stats = [p.stat() for p in files]
    rows = []
    for j in range(a.pairs):
        pair = [0, 0]
        for i in (j % 2, 1 - j % 2):
            cmd = [str(exes[i]), "gguf", "check", "-json", "-sha256", pin,
                   "-recovery", str(record), str(model)]
            start = time.perf_counter_ns()
            proc = subprocess.run(cmd, env=env, stdin=subprocess.DEVNULL, capture_output=True,
                                  timeout=600, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
            pair[i] = time.perf_counter_ns() - start
            require(proc.returncode == 0, "check failed")
            r = json.loads(proc.stdout)
            require(r["Pinned"] and r["Status"] == "healthy", "file did not pass")
            require(r["InputBytes"] == r["ModelBytes"] == stats[0].st_size, "model length")
            require(r["RecoveryBytes"] == stats[1].st_size, "recovery length")
            require(r["SHA256"] == r["ActualSHA256"] == pin, "file digest mismatch")
            require(not r["DamagedBlocks"] and not r["BlockedLanes"] and not r["Output"], "unexpected result")
            for p, prev in zip(files, stats):
                cur = p.stat()
                require(os.path.samestat(cur, prev) and cur.st_mtime_ns == prev.st_mtime_ns and
                        cur.st_size == prev.st_size, "file changed during comparison")
            print(f"pair {j+1} {('before', 'after')[i]} {pair[i]/1e9:.3f} s, digest matched", flush=True)
        rows.append(dict(first=("before", "after")[j % 2], before_ns=pair[0], after_ns=pair[1]))
    require(digest(record) == record_id and [digest(e) for e in exes] == binary_ids, "inputs changed")
    b, c = (median(row[field] for row in rows) for field in ("before_ns", "after_ns"))
    return dict(schema="gguf-full-check-v1", system=platform.system(), arch=platform.machine(),
                gomaxprocs=a.procs, before_sha256=binary_ids[0], after_sha256=binary_ids[1],
                size=stats[0].st_size, healthy_sha256=pin, recovery_sha256=record_id,
                parity_file_bytes=stats[1].st_size, pairs=rows, before_ns=b, after_ns=c,
                reduction_pct=round(100 * (1 - c / b), 2),
                wins=sum(r["before_ns"] > r["after_ns"] for r in rows), passed=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ("before", "after", "model", "recovery", "output"):
        parser.add_argument("--"+key, type=Path, required=True)
    parser.add_argument("--sha256", required=True)
    parser.add_argument("--pairs", type=int, default=4)
    parser.add_argument("--procs", type=int, choices=(1, 2, 3, 4), default=4)
    args = parser.parse_args()
    if args.output.exists():
        parser.error("choose a new output file")
    result = run(args)
    with args.output.open("x", encoding="utf-8", newline="\n") as f:
        json.dump(result, f, indent=2)
        f.write("\n")
