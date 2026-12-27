"""Offline fault injection against a trusted local ZChip Code CLI (Python 3.9+).

    python research/gguf_fault_matrix.py --cli ./zchip-code --scratch ./scratch

One disposable directory, four synthetic GGUF v3 files, no trained weights.
Each file gets a clean control and 25 deterministic faults. The oracle is the
v1 format and one-erasure-per-XOR-lane rule, independent of the CLI. Results
are counts for these chosen cases, not an estimate of real fault frequencies.
"""
import argparse
from collections import Counter
from dataclasses import dataclass
from hashlib import sha256
import json
from pathlib import Path
import random
import struct
import subprocess
import sys
import tempfile


B = 65536
SEED = 20261227
WIDTHS = (2, 3, 4, 5)


def digest(path):
    h = sha256()
    with path.open("rb") as f:
        for data in iter(lambda: f.read(1 << 20), b""):
            h.update(data)
    return h.hexdigest()


def fixture(width):
    """One F32 tensor with a different repeatable tile per block."""
    size = (width-1)*128*B + 2048*width + 64
    header = struct.pack("<4sIQQ", b"GGUF", 3, 1, 0)
    tensor = struct.pack("<Q4sIQIQ", 4, b"test", 1, (size-64)//4, 0, 0)
    data = bytearray((header + tensor).ljust(64, b"\0"))
    rng = random.Random(SEED + width)
    while len(data) < size:
        tile = struct.pack("<64f", *((rng.getrandbits(16)-32768)/32768 for _ in range(64)))
        data.extend((tile * 256)[:size-len(data)])
    return bytes(data)


def reference(data, width):
    """Independent single-group ZCGGUF01 writer, including zero-padded tail."""
    side = bytearray(struct.pack("<8sQ", b"ZCGGUF01", len(data)))
    lanes = [0] * width
    for j, start in enumerate(range(0, len(data), B)):
        block = data[start:start+B]
        side.extend(sha256(block).digest())
        lanes[j % width] ^= int.from_bytes(block, "little")
    for lane in lanes:
        side.extend(lane.to_bytes(B, "little"))
    side.extend(sha256(data).digest())
    side.extend(sha256(side).digest())
    return bytes(side)


@dataclass(frozen=True)
class Case:
    name: str
    spans: tuple = ()  # byte offset, length, XOR mask
    trim: int = 0
    side: tuple = ()
    reason: str = ""
    op: str = "auto"


def cases(n, width, side_size):
    rng = random.Random(SEED * 10 + width)
    total = (n + B - 1) // B
    tail = n % B

    def hits(indices):
        return tuple((i*B + rng.randrange(min(B, n-i*B)), 1, 1 << rng.randrange(8))
                     for i in sorted(indices))

    start = rng.randrange(1, total-width-1) * B
    lane = rng.randrange(width)
    stride = rng.randrange(2, (total-1-lane)//width + 1) * width
    yield Case("healthy")
    yield Case("header", ((rng.randrange(4), 1, 1),))
    yield Case("single", hits([rng.randrange(total)]), op="check")
    yield Case("adjacent", ((start+117, B, 90),))
    yield Case("at_width", ((start, width*B, 165),))
    yield Case("over_width", ((start, (width+1)*B, 51),))
    yield Case("unaligned_width", ((start+1, width*B, 195),), op="check")
    yield Case("one_per_lane", hits([rng.choice(range(j, total, width)) for j in range(width)]))
    yield Case("uniform_pair", hits(rng.sample(range(total), 2)), op="check")
    yield Case("uniform_width", hits(rng.sample(range(total), width)), op="check")
    yield Case("stride", hits([lane, lane+width]))
    yield Case("long_stride", hits([lane, lane+stride]))
    yield Case("triple_collision", hits([lane, lane+width, lane+2*width]))
    yield Case("two_collisions", hits([0, 1, width, width+1]), op="check")
    yield Case("forty_scattered", hits(rng.sample(range(total), 40)))
    yield Case("short_tail", trim=91)
    yield Case("tail_at_width", trim=tail+(width-1)*B)
    yield Case("tail_over_width", trim=tail+(width-1)*B+1)
    yield Case("excess_tail_loss", trim=128*B+1, reason="too many trailing bytes missing")
    yield Case("extra_byte", trim=-1, reason="input is longer")
    yield Case("side_magic", side=((0, 1, 1),), reason="unknown recovery format")
    yield Case("side_block_hash", side=((16+32*lane, 1, 4),), reason="cannot verify reconstructed block")
    yield Case("side_parity", side=((16+32*total+lane*B+3, 1, 2),), reason="parity mismatch")
    yield Case("side_model_hash", side=((side_size-64, 1, 8),), reason="expected model SHA-256")
    yield Case("side_seal_with_data", hits([lane]), side=((side_size-1, 1, 1),),
               reason="recovery file checksum mismatch")
    yield Case("side_truncated", reason="recovery file has the wrong length")


def predict(case, n, width):
    blocks = set()
    for pos, length, _ in case.spans:
        blocks.update(range(pos//B, (pos+length-1)//B+1))
    if case.trim > 0:
        blocks.update(range((n-case.trim)//B, (n-1)//B+1))
    blocked = sum(v > 1 for v in Counter(i % width for i in blocks).values())
    if case.reason:
        status = "rejected"
    elif blocked:
        status = "blocked"
    else:
        status = "recoverable" if blocks else "healthy"
    return status, sorted(blocks), blocked


def inject(path, clean, spans, trim):
    """Compute a virtual damaged digest and apply the changes independently."""
    h, start = sha256(), 0
    with path.open("r+b") as f:
        for pos, length, mask in spans:
            stop = pos + length
            if not start <= pos < stop <= len(clean)-max(trim, 0):
                raise ValueError("invalid test coordinates")
            h.update(memoryview(clean)[start:pos])
            h.update(clean[pos:stop].translate(bytes(i ^ mask for i in range(256))))
            f.seek(pos)
            f.write(bytes(x ^ mask for x in clean[pos:stop]))
            start = stop
        h.update(memoryview(clean)[start:len(clean)-max(trim, 0)])
        if trim > 0:
            f.truncate(len(clean)-trim)
        elif trim < 0:
            f.seek(0, 2)
            f.write(b"!")
            h.update(b"!")
    return h.hexdigest()


def restore(path, clean, spans, trim):
    with path.open("r+b") as f:
        for pos, length, _ in spans:
            f.seek(pos)
            f.write(clean[pos:pos+length])
        if trim > 0:
            f.seek(len(clean)-trim)
            f.write(clean[-trim:])
        elif trim < 0:
            f.truncate(len(clean))


def command(cli, op, model, side, pin):
    args = [str(cli), "gguf", op, "-sha256", pin, "-recovery", str(side), "-json", str(model)]
    return subprocess.run(args, cwd=model.parent, stdin=subprocess.DEVNULL, capture_output=True,
                          timeout=180, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))


def check_case(cli, model, side, data, ref, pin, width, case):
    outcome, blocks, blocked = predict(case, len(data), width)
    side_trim = int(case.name == "side_truncated")
    damaged = inject(model, data, case.spans, case.trim)
    altered = inject(side, ref, case.side, side_trim)
    output = Path(str(model) + ".recovered.gguf")
    repaired = outcome == "recoverable" and case.op == "auto"
    status = {"blocked": "unrecoverable", "rejected": None}.get(outcome, outcome)
    if repaired:
        status = "repaired"
    faults = []
    result = command(cli, case.op, model, side, pin)
    expected_exit = int(status not in ("healthy", "repaired"))
    if result.returncode != expected_exit:
        faults.append("exit")
    try:
        reply = json.loads(result.stdout) if result.stdout else {}
        if not isinstance(reply, dict):
            raise ValueError()
    except ValueError:
        reply = {}
        faults.append("json")
    if case.reason:
        if result.stdout or case.reason.encode() not in result.stderr:
            faults.append("rejection")
    else:
        expected = dict(Status=status, ModelBytes=len(data), InputBytes=len(data)-case.trim,
                        RecoveryBytes=len(ref), Pinned=True, SHA256=pin, ActualSHA256=damaged,
                        DamagedBlocks=len(blocks), BlockedLanes=blocked,
                        Offsets=[i*B for i in blocks[:32]] or None, Output=str(output) if repaired else "")
        faults.extend(k for k, value in expected.items()
                      if k not in reply or type(reply[k]) is not type(value) or reply[k] != value)
    if digest(model) != damaged or digest(side) != altered:
        faults.append("input")
    if set(model.parent.iterdir()) != ({model, side, output} if repaired else {model, side}):
        faults.append("files")
    readback = None
    if output.exists():
        readback = digest(output)
        if output.stat().st_size != len(data) or readback != pin or output.stat().st_nlink != 1:
            faults.append("readback")
        output.unlink()  # only this trial's known output in the private temp directory
    false_recovery = ((readback is not None and (not repaired or readback != pin))
                      or (reply.get("Status") == "repaired" and (not repaired or readback != pin)))
    if "input" in faults:
        raise ValueError(f"{case.name} changed inputs, stopping to preserve trial independence")
    restore(model, data, case.spans, case.trim)
    restore(side, ref, case.side, side_trim)
    return dict(lanes=width, name=case.name, op=case.op, prediction=outcome, status=reply.get("Status"),
                exit=result.returncode, model_sha256=damaged, recovery_sha256=altered,
                output_sha256=readback, false_recovery=false_recovery, faults=faults)


def run(cli, scratch):
    cli_hash = digest(cli)
    fixtures, rows = [], []
    for width in WIDTHS:
        with tempfile.TemporaryDirectory(dir=scratch, prefix="zchip-matrix-") as temp:
            model, side = Path(temp)/"fixture.gguf", Path(temp)/"fixture.zcr"
            data = fixture(width)
            pin = sha256(data).hexdigest()
            ref = reference(data, width)
            model.write_bytes(data)
            init = command(cli, "protect", model, side, pin)
            if (init.returncode or json.loads(init.stdout).get("Status") != "protected"
                    or digest(model) != pin or side.read_bytes() != ref):
                raise ValueError(f"protect failed independent comparison at {width} lanes")
            fixtures.append(dict(lanes=width, bytes=len(data), sha256=pin, recovery_bytes=len(ref),
                                 recovery_sha256=sha256(ref).hexdigest()))
            for case in cases(len(data), width, len(ref)):
                rows.append(check_case(cli, model, side, data, ref, pin, width, case))
            if digest(model) != pin or side.read_bytes() != ref:
                raise ValueError("scratch reset mismatch")
    if digest(cli) != cli_hash or len(rows) != 104:
        raise ValueError("CLI changed or incomplete trial set")
    divergences = [r for r in rows if r["faults"]]
    false = sum(r["false_recovery"] for r in rows)
    predictions = Counter(r["prediction"] for r in rows)
    return dict(schema="zchip-gguf-fault-matrix-v1", seed=SEED, cli_sha256=cli_hash,
                scope="Synthetic single-group GGUF v3 files. Deterministic correctness cases only.",
                fixtures=fixtures, protect_calls=len(fixtures), injections=len(rows)-predictions["healthy"],
                predictions=predictions, commands=Counter(r["op"] for r in rows),
                observed=Counter(r["status"] or "no JSON status" for r in rows),
                verified_outputs=sum(r["output_sha256"] is not None and not r["faults"] for r in rows),
                matrix_columns=["case", "operation"] + [f"{w} lanes" for w in WIDTHS],
                predicted_matrix=[[r["name"], r["op"]] + [s["prediction"] for s in rows if s["name"] == r["name"]]
                                  for r in rows if r["lanes"] == WIDTHS[0]],
                observations_sha256=sha256(json.dumps(rows, sort_keys=True).encode()).hexdigest(),
                divergences=divergences, false_recoveries=false, passed=not divergences and false == 0)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--cli", required=True, type=Path)
    parser.add_argument("--scratch", required=True, type=Path)
    parser.add_argument("--output", type=Path, help="optional new JSON file")
    args = parser.parse_args()
    if args.output and args.output.exists():
        parser.error("choose a new output path")
    args.scratch.mkdir(parents=True, exist_ok=True)
    summary = run(args.cli.resolve(strict=True), args.scratch.resolve())
    encoded = (json.dumps(summary, sort_keys=True, indent=2) + "\n").encode()
    if args.output:
        with args.output.open("xb") as f:
            f.write(encoded)
    sys.stdout.buffer.write(encoded)
    sys.exit(0 if summary["passed"] else 1)
