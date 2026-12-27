"""Exercise the signed bridge on ZChip Mind using an installed ZMath CLI.

Usage: python check_signed.py PATH_TO_ZMATH [PATH_TO_ZMATH_CODE_CHECKOUT]
Only the repository's pinned model is used. It is never modified.
"""
import argparse
import hashlib
import json
import math
from pathlib import Path
import struct
import subprocess
from tempfile import TemporaryDirectory

ROOT = Path(__file__).resolve().parents[2]
MODEL = ROOT / "zchip-auto" / "zchip-mind.v14"
PIN = "dff41a443769826f5158cd3b20fd8e3b4a0b2ef673b521a5badb703f8ddda09e"


def require(cond, message):
    if not cond:
        raise ValueError(message)


def invoke(cli, *args):
    return subprocess.check_output([str(cli), *map(str, args)], timeout=90,
                                   encoding="utf-8").strip()


def verify_engine(cli, library):
    spec = json.loads(invoke(cli, "spec"))["v14"]["words"]
    words = {item["payload"]: item["raw14"] for item in spec}
    require(set(words) == set(range(32)) and len(set(words.values())) == 32,
            "Unexpected V14 codebook")
    # Evaluate both directions with the real packaged VM in one process.
    # The generated test does not write any files in either repository.
    data = (ROOT / "zmath" / "vault.zm").read_text("utf-8").split("fn main():")[0]
    sources = [data]
    if library:
        sources.append((library / "examples/zchip_signed/lib.zm").read_text("utf-8"))
    lookup = {}
    with TemporaryDirectory() as tmp:
        for source in sources:
            test = Path(tmp) / "probe.zm"
            test.write_text(source + """
fn main():
    for i in range(32):
        let z = pack5(i - 16)
        let a = to_offset16(z)
        let b = from_offset16(v14(i))
        print(i, z, a, b, signed5(b), signed5(v14(i)))
    for w in range(16384):
        if valid14(w) == 0:
            assert(to_offset16(w) == -1)
            assert(from_offset16(w) == -1)
""", encoding="utf-8")
            lines = invoke(cli, "run", test).splitlines()
            require(len(lines) == 32, "Unexpected engine output")
            for i, line in enumerate(lines):
                index, z, a, b, value, raw_value = map(int, line.split())
                require((index, z, a, b, value) ==
                        (i, words[(i-16) & 31], words[i], z, i-16), line)
                require(raw_value != value, "Blind interpretation should disagree")
                lookup[a] = (i-16, value, raw_value)
    return lookup


def check_model(lookup):
    data = MODEL.read_bytes()
    require(hashlib.sha256(data).hexdigest() == PIN and data[:8] == b"ZCMIND14",
            "This experiment requires the pinned format-1 model")
    pos = 12 + int.from_bytes(data[8:12], "little")
    header = json.loads(data[12:pos])
    require(header["format"] == 1, "Unexpected storage format")
    rows = weights = mismatched = 0
    proof = hashlib.sha256()
    for tensor in header["tensors"]:
        count, height = tensor["count"], tensor["rows"]
        width, tail = divmod(count, height)
        require(not tail and width > 0, "Unexpected weight layout")
        scales = struct.unpack_from("<%df" % height, data, pos)
        pos += 4 * height
        end = pos + (count * 14 + 7) // 8
        bits = acc = 0
        for scale in scales:
            a = b = blind = 0
            for col in range(width):
                while bits < 14:
                    acc |= data[pos] << bits
                    bits += 8
                    pos += 1
                x, y, wrong = lookup[acc & 16383]
                acc >>= 14
                bits -= 14
                coeff = ((col * 13 + rows * 5) % 31) - 15
                a += x * coeff
                b += y * coeff
                blind += wrong * coeff
            require(math.isfinite(scale) and a == b and a*scale == b*scale,
                    "Row score mismatch after conversion")
            proof.update(struct.pack("<d", a * scale))
            mismatched += int(a*scale != blind*scale)
            rows += 1
        require(pos == end, "Unexpected tensor boundary")
        weights += count
    require(pos == len(data), "Incomplete model scan")
    return dict(model_sha256=PIN, tensors=len(header["tensors"]), words=weights,
                rows=rows, converted_row_mismatches=0,
                unconverted_row_mismatches=mismatched,
                score_stream_sha256=proof.hexdigest())


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("zmath", type=Path)
    parser.add_argument("library", type=Path, nargs="?")
    args = parser.parse_args()
    engine = args.zmath.resolve(strict=True)
    result = check_model(verify_engine(engine, args.library))
    result.update(engine=invoke(engine, "version"), libraries=1 + bool(args.library))
    print(json.dumps(result, indent=2))
