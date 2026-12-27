"""Cross-check the browser lab's deterministic GGUF with a local ZChip Code CLI.

    python research/browser_fixture.py --cli ./zchip-code --scratch ./scratch

Generates one synthetic F32 tensor. Model, damage, parity and repaired bytes
stay in a private temporary directory. The JSON contains only test metadata.
"""
import argparse
from array import array
from hashlib import sha256
import json
from pathlib import Path
import struct
import subprocess
import sys
import tempfile


BLOCK, COUNT = 65536, 512
SIZE = BLOCK * COUNT
LANES = 4
MASK = 0x5A
CASES = ((8,), (8, 9, 10, 11), (8, 13, 18), (8, 12))


def require(ok, message):
    if not ok:
        raise ValueError(message)


def digest(path):
    h = sha256()
    with path.open("rb") as f:
        for data in iter(lambda: f.read(1 << 20), b""):
            h.update(data)
    return h.hexdigest()


def generate(path):
    words = (SIZE - 64) // 4
    header = struct.pack("<4sIQQQ4sIQIQ4x", b"GGUF", 3, 1, 0, 4, b"demo", 1, words, 0, 0)
    require(len(header) == 64, "unexpected tensor header")
    with path.open("xb") as f:
        f.write(header)
        for start in range(0, words, 65536):
            # JavaScript Math.imul(i, 2654435761) >>> 9, starting at i = 0.
            values = array("I", (0x3F000000 | (((i * 2654435761) & 0xFFFFFFFF) >> 9)
                                 for i in range(start, min(start + 65536, words))))
            require(values.itemsize == 4, "32-bit unsigned int required")
            if sys.byteorder != "little":
                values.byteswap()
            values.tofile(f)
    require(path.stat().st_size == SIZE, "wrong fixture size")
    return digest(path)


def command(cli, op, model, pin, side, output=None):
    args = [str(cli), "gguf", op, "-json", "-sha256", pin, "-recovery", str(side)]
    if output is not None:
        args += ["-out", str(output)]
    result = subprocess.run(args + [str(model)], cwd=model.parent, capture_output=True,
                            stdin=subprocess.DEVNULL, timeout=300,
                            creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    require(result.stdout, f"{op} returned no report, exit {result.returncode}")
    report = json.loads(result.stdout)
    require(report["SHA256"] == pin and report["Pinned"] is True, "wrong model pin")
    require(report["InputBytes"] == report["ModelBytes"] == SIZE, "model length mismatch")
    require(report["RecoveryBytes"] == side.stat().st_size, "recovery length mismatch")
    return result.returncode, report


def trial(cli, source, side, pin, blocks, folder):
    damaged, output = folder / "damaged.gguf", folder / "repaired.gguf"
    flip = bytes(i ^ MASK for i in range(256))
    with source.open("rb") as src, damaged.open("xb") as dst:
        for j in range(COUNT):
            data = src.read(BLOCK)
            require(len(data) == BLOCK, "short input block")
            dst.write(data.translate(flip) if j in blocks else data)
    before = digest(damaged)
    blocked = len({i % LANES for i in blocks}) != len(blocks)
    exit_code, r = command(cli, "repair", damaged, pin, side, output)
    require(r["ActualSHA256"] == before == digest(damaged) != pin, "damaged input changed")
    require(r["Offsets"] == [i * BLOCK for i in blocks], "wrong block offsets")
    require(r["DamagedBlocks"] == len(blocks) and r["BlockedLanes"] == int(blocked),
            "incorrect fault classification")
    readback = None
    if blocked:
        require(exit_code == 1 and r["Status"] == "unrecoverable", "collision missed")
        require(not r["Output"] and not output.exists(), "unexpected output on collision")
    else:
        require(exit_code == 0 and r["Status"] == "repaired", "failed to recover")
        require(r["Output"] == str(output) and output.stat().st_size == SIZE, "wrong output")
        require(not output.samefile(source) and not output.samefile(damaged), "output alias")
        readback = digest(output)
        require(readback == pin, "independent readback mismatch")
    require(set(folder.iterdir()) == ({damaged} if blocked else {damaged, output}),
            "unexpected staging file")
    return dict(blocks=blocks, damaged_sha256=before, offsets=r["Offsets"], exit=exit_code,
                status=r["Status"], blocked_lanes=r["BlockedLanes"], restored_sha256=readback)


def replay(cli, folder):
    tool_hash = digest(cli)
    source, side = folder / "demo.gguf", folder / "demo.gguf.zcr"
    pin = generate(source)
    code, r = command(cli, "protect", source, pin, side)
    require(code == 0 and r["Status"] == "protected" and r["ActualSHA256"] == pin,
            "protection failed")
    side_bytes = side.stat().st_size
    require(side_bytes == 16 + 32 * COUNT + BLOCK * LANES + 64, "wrong sidecar size")
    side_hash = digest(side)
    print(f"fixture {pin}\nsidecar {side_hash} {side_bytes} bytes", file=sys.stderr, flush=True)
    results = []
    for blocks in CASES:
        with tempfile.TemporaryDirectory(dir=folder) as trial_dir:
            results.append(trial(cli, source, side, pin, blocks, Path(trial_dir)))
        require(digest(side) == side_hash, "recovery file changed")
    require(digest(source) == pin and digest(cli) == tool_hash, "fixture or CLI changed")
    return dict(schema="zchip-browser-fixture-v1", cli_sha256=tool_hash, model_bytes=SIZE,
                model_sha256=pin, sidecar_bytes=side_bytes, sidecar_sha256=side_hash,
                block_bytes=BLOCK, blocks=COUNT, lanes=LANES, xor_mask=MASK,
                scenarios=results, passed=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--cli", required=True, type=Path)
    parser.add_argument("--scratch", required=True, type=Path)
    parser.add_argument("--output", type=Path, help="optional new JSON file")
    args = parser.parse_args()
    if args.output and args.output.exists():
        parser.error("choose a new output file")
    args.scratch.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=args.scratch.resolve(), prefix="zchip-browser-") as tmp:
        result = replay(args.cli.resolve(strict=True), Path(tmp))
    encoded = (json.dumps(result, indent=2) + "\n").encode()
    if args.output:
        with args.output.open("xb") as f:
            f.write(encoded)
    sys.stdout.buffer.write(encoded)
