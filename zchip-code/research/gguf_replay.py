"""Replay deterministic ZCGGUF01 faults through a trusted local ZChip Code CLI.

    python research/gguf_replay.py --cli ./zchip-code --scratch ./scratch
    python research/gguf_replay.py --cli ./zchip-code --scratch ./scratch \
        --model MODEL.gguf --sha256 HEX [--profile fit3|qwen35|projector|muse]

The default fixture has one synthetic F32 tensor and no trained weights. For a
real model use a private local scratch volume with room for two model copies
and the recovery file. Large profiles need several full passes. The original
is opened read-only by Python and is never passed to the CLI. All injections
and CLI writes use disposable, uniquely created scratch directories. Only a
path-free JSON receipt goes to stdout. This is a correctness check, not a timer.
"""
import argparse
from collections import Counter
from dataclasses import dataclass
from hashlib import sha256
import json
import os
from pathlib import Path
import re
import shutil
import stat
import struct
import subprocess
import tempfile


BLOCK = 65536
CHUNK = 4 << 20
FIXTURE_PIN = "f03697776310eb9a5920aac955153bd9675f86911a2df5d3edf57897c0e90994"
PROFILES = {
    "muse": (12039198688, "b97f234ddcb26df4d55b446e3e8d1f4898379d1c277b5615861c01811486b5c5"),
    "projector": (921704832, "f836f08f921193f4d6b6a6952dba0a6fb116759d26a757bcb395d570d73976ca"),
    "fit3": (30130932032, "75bba0741abaccc7b28513815943cce13413792bbaf8ab43ef89161b577075bb"),
    "qwen35": (5629109120, "02d45dc1cf451ba2475ac33b301c2dd8f985abe4c182ce04a1f2f5bf0260278d"),
}
SCALE_START = 357719360
SCALE_HASH = "1be26a65b54373475cadd00028fe6560dfa83428e7f5ca6c72068682e4bb3d11"


def require(condition, message):
    if not condition:
        raise ValueError(message)


def digest(path):
    h = sha256()
    with path.open("rb") as f:
        for data in iter(lambda: f.read(CHUNK), b""):
            h.update(data)
    return h.hexdigest()


def stamp(path):
    s = path.lstat()
    require(stat.S_ISREG(s.st_mode), "expected a regular file")
    return s.st_dev, s.st_ino, s.st_size, s.st_mtime_ns


def fixture(path):
    size = 128 * BLOCK + 1024
    header = struct.pack("<4sIQQ", b"GGUF", 3, 1, 0)
    tensor = struct.pack("<Q4sIQIQ", 4, b"test", 1, (size - 64) // 4, 0, 0)
    with path.open("xb") as f:
        f.write((header + tensor).ljust(64, b"\0"))
        for i in range(129):
            count = min(BLOCK, size - f.tell()) // 4
            f.write(struct.pack("<f", (i - 64) / 128) * count)
    require(path.stat().st_size == size, "wrong fixture size")


def fixture_recovery_hash(path):
    """Independent v1 reference for the 129-block, two-lane fixture only."""
    h = sha256(struct.pack("<8sQ", b"ZCGGUF01", path.stat().st_size))
    lanes = [0, 0]
    with path.open("rb") as f:
        for j, block in enumerate(iter(lambda: f.read(BLOCK), b"")):
            h.update(sha256(block).digest())
            lanes[j % 2] ^= int.from_bytes(block, "little")
    for parity in lanes:
        h.update(parity.to_bytes(BLOCK, "little"))
    h.update(bytes.fromhex(FIXTURE_PIN))
    h.update(h.digest())
    return h.hexdigest()


def ceildiv(x, y):
    return (x + y - 1) // y


@dataclass(frozen=True)
class Fault:
    name: str
    spans: tuple = ()  # (first byte, byte count, XOR mask)
    remove: int = 0


def plans(size, profile, per_group):
    first_width = ceildiv(per_group, 128)
    yield Fault("clean")
    yield Fault("collision", ((0, 1, 1), (first_width * BLOCK, 1, 2)))
    header = (0, 1, 1)
    if profile == "fit3":
        yield Fault("fit3", (header, (SCALE_START, 32768, 90),
                             (2 * per_group * BLOCK + 57, 2 << 20, 51)), 91)
    elif profile == "muse":
        yield Fault("muse", (header, (19 * BLOCK + 611, 7 * BLOCK + 17, 83)), 91)
    elif profile in ("qwen35", "projector"):
        yield Fault(profile, (header, (7 * BLOCK + 117, 5 * BLOCK, 90)), 91)
    else:
        yield Fault("header", (header,))
        # A one-lane file can recover only a burst inside a single block.
        burst = (BLOCK + 117, BLOCK, 90) if first_width > 1 else (24, 4096, 90)
        yield Fault("burst", (burst,))
        yield Fault("truncation", (), min(91, size % BLOCK or BLOCK))


def diagnosis(size, per_group, case):
    blocks = ceildiv(size, BLOCK)
    touched = set(range((size - case.remove) // BLOCK, blocks)) if case.remove else set()
    for start, length, _ in case.spans:
        require(0 <= start < start + length <= size - case.remove, "fault outside fixture")
        touched.update(range(start // BLOCK, ceildiv(start + length, BLOCK)))
    lanes = Counter()
    for i in touched:
        group, j = divmod(i, per_group)
        width = ceildiv(min(per_group, blocks - group * per_group), 128)
        lanes[group, j % width] += 1
    conflicts = sum(n > 1 for n in lanes.values())
    require(conflicts == int(case.name == "collision"), "unexpected parity collision")
    require(len(touched) == {"fit3": 36, "qwen35": 8, "projector": 8, "muse": 10, "collision": 2}.get(case.name, len(touched)),
            "unexpected fault count")
    return sorted(touched), conflicts


def stage(source, copy, size, pin, case):
    # Predict from clean source bytes, independently of the on-disk edits.
    clean, predicted = sha256(), sha256()
    with source.open("rb") as src, copy.open("xb") as dst:
        for offset in range(0, size, CHUNK):
            buf = bytearray(src.read(min(CHUNK, size - offset)))
            require(len(buf) == min(CHUNK, size - offset), "short source")
            clean.update(buf)
            dst.write(buf)
            for pos, length, mask in case.spans:
                lo, hi = max(0, pos-offset), min(len(buf), pos+length-offset)
                if hi > lo:
                    table = bytes(i ^ mask for i in range(256))
                    buf[lo:hi] = buf[lo:hi].translate(table)
            predicted.update(memoryview(buf)[:max(0, size - case.remove - offset)])
        require(not src.read(1) and clean.hexdigest() == pin, "source SHA-256 mismatch")
    require(not copy.samefile(source) and copy.lstat().st_nlink == 1, "copy aliases another file")
    with copy.open("r+b") as f:
        for pos, length, mask in case.spans:
            f.seek(pos)
            original = f.read(length)
            require(len(original) == length, "short scratch copy")
            if case.name == "fit3" and pos == SCALE_START:
                require(sha256(original).hexdigest() == SCALE_HASH, "Fit 3 scale region mismatch")
            f.seek(pos)
            f.write(bytes(b ^ mask for b in original))
        if case.remove:
            f.truncate(size - case.remove)
        f.flush()
        os.fsync(f.fileno())
    expected = predicted.hexdigest()
    require(copy.stat().st_size == size - case.remove and digest(copy) == expected, "fault mismatch")
    return expected


def verify_recovery(path, size, recovery_bytes, pin):
    require(stamp(path)[2] == recovery_bytes, "recovery length mismatch")
    h = sha256()
    with path.open("rb") as f:
        require(f.read(16) == struct.pack("<8sQ", b"ZCGGUF01", size), "recovery header mismatch")
        f.seek(0)
        for offset in range(0, recovery_bytes - 32, CHUNK):
            h.update(f.read(min(CHUNK, recovery_bytes - 32 - offset)))
        require(h.digest() == f.read(32), "recovery checksum mismatch")
        f.seek(-64, os.SEEK_END)
        require(f.read(32).hex() == pin, "recovery pin mismatch")
    return digest(path)


def invoke(cli, op, target, side, expected, status):
    cmd = [str(cli), "gguf", op, "-json", "-sha256", expected["SHA256"],
           "-recovery", str(side), str(target)]
    result = subprocess.run(cmd, cwd=target.parent, stdin=subprocess.DEVNULL, capture_output=True,
                            creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0), timeout=14400)
    code = int(status in ("recoverable", "unrecoverable"))
    require(result.returncode == code, f"{op} expected exit {code}, got {result.returncode}")
    reply = json.loads(result.stdout)
    output = Path(str(target) + ".recovered.gguf")
    destination = {"protected": side, "repaired": output}.get(status)
    for key, want in dict(expected, Status=status, Output=str(destination or "")).items():
        require(key in reply and type(reply[key]) is type(want) and reply[key] == want,
                f"{op} disagrees on {key}")
    files = {target, output} if status == "repaired" else {target}
    require(set(target.parent.iterdir()) == files, "unexpected or missing output")
    require(not list(side.parent.glob(".zchip-partial-*")), "partial recovery left behind")
    return {"op": op, "exit": code, "status": status, "actual_sha256": reply["ActualSHA256"]}


def replay(args, root):
    cli = args.cli.resolve(strict=True)
    tool_hash = digest(cli)
    profile = args.profile
    if args.model is None:
        require(not args.sha256 and profile == "generic", "external profiles require --model and --sha256")
        source = root / "fixture.gguf"
        fixture(source)
        profile, pin = "synthetic", FIXTURE_PIN
    else:
        source = args.model.absolute()
        pin = (args.sha256 or "").lower()
        require(re.fullmatch("[0-9a-f]{64}", pin), "provide an independent --sha256 HEX")
    original = stamp(source)
    size = original[2]
    require(BLOCK < size <= 4 << 40, "replay needs at least two blocks and at most 4 TiB")
    if profile in PROFILES:
        require((size, pin) == PROFILES[profile], "profile needs the exact pinned model")
    blocks = ceildiv(size, BLOCK)
    per = ceildiv(blocks, ceildiv(blocks, 16384))
    parity = sum(ceildiv(min(per, blocks-first), 128) for first in range(0, blocks, per))
    recovery_bytes = 80 + 32 * blocks + BLOCK * parity
    require(shutil.disk_usage(root).free >= 2*size + recovery_bytes + CHUNK, "insufficient scratch space")
    side = root / "protected.zcr"
    receipt = dict(profile=profile, source_bytes=size, source_sha256=pin, tool_sha256=tool_hash,
                   recovery_bytes=recovery_bytes, cases=[])
    for case in plans(size, profile, per):
        touched, blocked = diagnosis(size, per, case)
        with tempfile.TemporaryDirectory(dir=root) as work:
            target = Path(work) / "test copy.gguf"
            expected = stage(source, target, size, pin, case)
            before = stamp(target)
            fields = dict(SHA256=pin, Pinned=True, ModelBytes=size, RecoveryBytes=recovery_bytes,
                          InputBytes=size-case.remove, ActualSHA256=expected, DamagedBlocks=len(touched),
                          BlockedLanes=blocked, Offsets=[i * BLOCK for i in touched[:32]] or None)
            if not touched:
                actions = [("protect", "protected"), ("auto", "healthy")]
            elif blocked:
                actions = [("auto", "unrecoverable")]
            else:
                actions = [("check", "recoverable"), ("auto", "repaired")]
            replies = []
            for op, status in actions:
                replies.append(invoke(cli, op, target, side, fields, status))
                if op == "protect":
                    side_stamp = stamp(side)
                    receipt["recovery_sha256"] = verify_recovery(side, size, recovery_bytes, pin)
                    if profile == "synthetic":
                        require(receipt["recovery_sha256"] == fixture_recovery_hash(source),
                                "sidecar differs from the independent fixture encoder")
                require(stamp(side) == side_stamp and digest(side) == receipt["recovery_sha256"],
                        "recovery file changed")
                require(stamp(target) == before and digest(target) == expected, "CLI changed its input")
            readback = None
            if touched and not blocked:
                output = Path(str(target) + ".recovered.gguf")
                require(stamp(output)[2] == size and output.lstat().st_nlink == 1
                        and not output.samefile(source), "unexpected repaired file identity or size")
                readback = digest(output)
                require(readback == pin, "independent repaired SHA-256 mismatch")
            receipt["cases"].append(dict(name=case.name, xor=case.spans, tail_removed=case.remove,
                                         predicted_sha256=expected, expected_blocks=touched,
                                         blocked_lanes=blocked, calls=replies, readback_sha256=readback))
            require(stamp(source) == original, "original changed")
    require(digest(source) == pin and stamp(source) == original, "original failed final verification")
    require(digest(cli) == tool_hash, "CLI changed during trial")
    return dict(receipt, passed=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--cli", required=True, type=Path)
    parser.add_argument("--scratch", required=True, type=Path)
    parser.add_argument("--model", type=Path)
    parser.add_argument("--sha256")
    parser.add_argument("--profile", choices=("generic", *PROFILES), default="generic")
    options = parser.parse_args()
    options.scratch.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="gguf-replay-", dir=options.scratch.resolve()) as folder:
        receipt = replay(options, Path(folder))
    print(json.dumps(receipt, indent=2, sort_keys=True))
