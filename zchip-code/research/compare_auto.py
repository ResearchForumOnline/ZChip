"""P23. Run only on trusted, explicitly supplied executables with disposable files."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
from statistics import median
import struct
import subprocess
import tempfile
from time import perf_counter_ns

OLD = "0583243966a7c264eb6a38391b92174dd9ae6596410c7f674177a8db2994545c"
MODEL = "dff41a443769826f5158cd3b20fd8e3b4a0b2ef673b521a5badb703f8ddda09e"
WORDS = 5_623_808


def sha(data):
    return hashlib.sha256(data).hexdigest()


def tensors(path):
    data = path.read_bytes()
    if sha(data) != MODEL:
        raise ValueError("Incorrect ZChip Mind file")
    off = 12 + struct.unpack_from("<I", data, 8)[0]
    entries = json.loads(data[12:off])["tensors"]
    block = bytearray()
    for entry in entries:
        off += entry["rows"] * 4
        assert entry["count"] % 4 == 0
        end = off + entry["count"] * 7 // 4
        block.extend(data[off:end])
        off = end
    assert len(entries) == 77 and len(block) == WORDS * 7 // 4 and off == len(data)
    return bytes(block)


def compare(binaries, clean, folder):
    result = {"words": WORDS, "bytes": len(clean), "input_sha256": sha(clean),
              "executables": {k: sha(v.read_bytes()) for k, v in binaries.items()}}
    if result["executables"]["handover"] != OLD:
        raise ValueError("Unexpected comparison binary")
    env = dict(os.environ, ZCHIP_DATA_DIR=str(folder / "state"),
               LOCALAPPDATA=str(folder / "local"), APPDATA=str(folder / "roaming"))
    damaged = bytearray(clean)
    offsets = range(0, WORDS, 1000)
    for word in offsets:
        damaged[word * 7 // 4] ^= 3
    damaged = bytes(damaged)
    result["damaged_sha256"] = sha(damaged)

    def run(build, data):
        with tempfile.TemporaryDirectory(dir=folder) as tmp:
            path = Path(tmp) / "stream.bin"
            path.write_bytes(data)
            args = [str(binaries[build]), "vault", "scrub", str(path), str(WORDS)]
            t0 = perf_counter_ns()
            p = subprocess.run(args, cwd=tmp, env=env, capture_output=True, timeout=90)
            ms = (perf_counter_ns() - t0) / 1e6
            counts = re.search(rb"valid=(\d+) detected=(\d+) recovered=(\d+) rejected=(\d+)", p.stdout)
            copies = list(Path(tmp).glob("stream.bin.bak*"))
            assert all(c.read_bytes() == data for c in copies)
            return dict(ms=ms, code=p.returncode,
                        counts=list(map(int, counts.groups())) if counts else None,
                        backups=len(copies), exact=path.read_bytes() == clean,
                        unchanged=path.read_bytes() == data)

    for kind, data, errors in (("clean", clean, 0), ("sparse", damaged, len(offsets))):
        series = {k: [] for k in binaries}
        for i in range(-1, 15):
            for build in list(binaries)[::(-1 if i % 2 else 1)]:
                record = run(build, data)
                assert record["code"] == 0 and record["exact"], (kind, build, record)
                assert record["counts"] == [WORDS - errors, errors, errors, 0], record
                if build == "candidate" and errors:
                    assert record["backups"] == 1
                if i >= 0:
                    series[build].append(record)
        med = {k: median(r["ms"] for r in rows) for k, rows in series.items()}
        result[kind] = dict(samples=series, median_ms=med, ratio=med["handover"] / med["candidate"],
                            paired_wins=sum(a["ms"] > b["ms"] for a,b in zip(*series.values())))

    # Pick a valid replacement at distance six directly from the original.
    mixed = bytearray(damaged)
    mixed[7] ^= 7
    first = int.from_bytes(clean[:2], "little") & 16383
    substitute = next(w for i in range(7, len(clean)-1, 7)
                      if (first ^ (w := int.from_bytes(clean[i:i+2], "little") & 16383)).bit_count() == 6)
    silent = (int.from_bytes(clean[:2],"little") ^ first ^ substitute).to_bytes(2,"little") + clean[2:]
    result["controls"] = {}
    for name,data in (("trailing",clean+b"x"), ("truncated",clean[:-1]),
                      ("mixed",bytes(mixed)), ("valid_substitution",silent)):
        rows = {build: run(build, data) for build in binaries}
        for row in rows.values():
            del row["ms"]
        result["controls"][name] = rows
        candidate = rows["candidate"]
        assert candidate["unchanged"] and not candidate["backups"]
        assert (candidate["code"] == 0) == (name == "valid_substitution")
    return result


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("Assertions must be enabled")
    parser = argparse.ArgumentParser(description=__doc__)
    for arg in ("handover", "candidate", "mind", "output"):
        parser.add_argument("--" + arg, type=Path, required=True)
    opt = parser.parse_args()
    with tempfile.TemporaryDirectory(dir=opt.output.resolve().parent) as scratch:
        report = compare({"handover": opt.handover.resolve(), "candidate": opt.candidate.resolve()},
                         tensors(opt.mind), Path(scratch))
    with opt.output.open("x", encoding="utf-8", newline="\n") as out:
        json.dump(report, out, indent=2)
        out.write("\n")
    for key in ("clean", "sparse"):
        print(key, report[key]["median_ms"], report[key]["ratio"], report[key]["paired_wins"])
    print(report["controls"])
