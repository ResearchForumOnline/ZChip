"""Compare the current ZChip file scanner and the frozen previous reader.

Only build and run this against a trusted local checkout. No network, third-party
packages, desktop launch or service permissions are required. See scan-plan.md.
"""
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

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent.parent
SOURCE = ROOT / "zchip-auto" / "zchip-mind.v14"
OVERLAY = HERE / "scan_plan_test.go.txt"
WORDS = 5_623_808
PAIRS = 16
EDITIONS = ("zchip-auto", "zchip-server")
CASES = ("PackedClean", "PackedFaults", "BundledMind", "SingleBlock", "PackedLarge")
DIGESTS = {
    "BundledMind": "dff41a443769826f5158cd3b20fd8e3b4a0b2ef673b521a5badb703f8ddda09e",
    "PackedClean": "00ebf7529feb721d893be7dce2a6b5ca4c2b208ebd3d75fdbd525687daa54a11",
    "PackedFaults": "a93f2bb85a7ed472ca2460986ef2fcd3bfc2067b909fd1c27bbadbe0bff7248f",
    "PackedLarge": "91d3978510a6647406eba030bd9e83d2dc8af366d8e31ce777ae4a14371a5090",
    "SingleBlock": "7fc7b1a0c60dfa95b796c7f211f06b504f9182306e7eedd397bf4e5ecafc95bd",
}


def require(ok, message):
    if not ok:
        raise ValueError(message)


def sha(data):
    return hashlib.sha256(data).hexdigest()


def packed_input():
    data = SOURCE.read_bytes()
    require(sha(data) == DIGESTS["BundledMind"], "unexpected model")
    pos = 12 + struct.unpack_from("<I", data, 8)[0]
    packed = bytearray()
    for entry in json.loads(data[12:pos])["tensors"]:
        require(entry["count"] % 4 == 0, "unaligned source")
        pos += 4 * entry["rows"]
        end = pos + entry["count"] // 4 * 7
        packed.extend(data[pos:end])
        pos = end
    require(pos == len(data) and sha(packed) == DIGESTS["PackedClean"], "bad packed stream")
    return packed


def execute(args, cwd, env, timeout=120):
    start = perf_counter_ns()
    p = subprocess.run(args, cwd=cwd, env=env, capture_output=True, timeout=timeout)
    ns = perf_counter_ns() - start
    if p.returncode:
        raise RuntimeError((p.stdout + p.stderr).decode(errors="replace"))
    return p.stdout.decode().strip(), ns


def environment(folder, fixture):
    # Keep temporary files local. Leave the caller's configured Go cache intact.
    return dict(os.environ, GOPROXY="off", GOSUMDB="off", GOWORK="off",
                GOTOOLCHAIN="local", CGO_ENABLED="0", GOENV="off", GOFLAGS="",
                GOTELEMETRY="off", TMPDIR=str(folder), TEMP=str(folder), TMP=str(folder),
                GOTMPDIR=str(folder), ZCHIP_DATA_DIR=str(folder / "auto"),
                ZCHIP_SERVER_DATA_DIR=str(folder / "server"),
                PACKED_TEST_DATA=str(fixture), PACKED_TEST_WORDS=str(WORDS))


def overlay(path, original, substitute):
    path.write_text(json.dumps({"Replace": {str(original): str(substitute)}}), encoding="utf-8")
    return str(path)


def command_pairs(module, folder, env):
    # Only replace the reader used by 'vault scan', leaving both commands
    # with the same current argument handling, startup, and output formatting.
    source = module / "scan_file.go"
    current = source.read_text(encoding="utf-8")
    control = OVERLAY.read_text(encoding="utf-8")
    prior = control[control.index("func baselineScanPackedFile("):
                    control.index("func baselineScrubAgentWeights(")]
    start, end = current.index("func ScanPackedFile("), current.index("func cmdScan(")
    baseline = folder / "prior.go"
    baseline.write_text(current[:start] + prior.replace("baselineScanPackedFile", "ScanPackedFile")
                        + current[end:], encoding="utf-8")
    swap = overlay(folder / "prior.json", source, baseline)
    programs = {}
    for arm in ("previous", "automatic"):
        out = folder / (arm + (".exe" if os.name == "nt" else ""))
        options = ["-overlay", swap] if arm == "previous" else []
        execute(["go", "build", "-buildvcs=false", *options, "-o", str(out), "."],
                module, env, 900)
        programs[arm] = out
    expected = f"read-only: bytes={WORDS // 4 * 7} valid={WORDS} detected=0 recoverable=0 rejected=0"
    rows = []
    for index in range(PAIRS):
        pair = {"First": ("previous", "automatic")[index % 2]}
        for arm in list(programs)[::(-1 if index % 2 else 1)]:
            out, ns = execute([str(programs[arm]), "vault", "scan", env["PACKED_TEST_DATA"],
                               str(WORDS)], folder, env)
            require(out == expected, "unexpected CLI scan counters")
            pair[arm.title()] = ns
        rows.append(pair)
    return {"module": module.name, "raw_sha256": DIGESTS["PackedClean"],
            "checked_output": expected, "units": "ns", "pairs": rows}


def file_pairs(module, folder, env):
    swap = overlay(folder / "test.json", module / "scan_evidence_test.go", OVERLAY)
    test = folder / ("scan.test.exe" if os.name == "nt" else "scan.test")
    execute(["go", "test", "-c", "-buildvcs=false", "-overlay", swap,
             "-o", str(test), "."], module, env, 900)

    def run(pattern, arm=""):
        return execute([str(test), "-test.run=" + pattern, "-test.v", "-test.count=1"],
                       module, dict(env, PACKED_TEST_ARM=arm))

    def result(pattern, marker):
        output, _ = run(pattern)
        records = [line.split(marker, 1)[1] for line in output.splitlines() if marker in line]
        require(len(records) == 1, "missing test record")
        return json.loads(records[0])

    records = {case: result("^TestFileEvidence$/^" + case + "$", "FILE_EVIDENCE ")
               for case in CASES}
    records["ProbeCost"] = result("^TestProbeCost$", "PROBE_COST ")
    launches = []
    for j in range(PAIRS):
        for i in (0, 1):
            arm = ("previous", "automatic")[i ^ (j % 2)]
            out, wall = run("^TestNewProcessFile$", arm)
            match = re.search(r"CHILD (\d+) (\d+)", out)
            require(match, "missing child record")
            launches.append(dict(pair=j+1, order=i+1, arm=arm, wall_ns=wall,
                                 scan_ns=int(match[1]), workers=int(match[2])))
    records["ProcessStart"] = dict(module=module.name, raw_sha256=DIGESTS["PackedClean"],
                                   verified=records["PackedClean"]["verified_each"], results=launches)
    return records


def measure(commands_only=False):
    records = {}
    for name in EDITIONS:
        with tempfile.TemporaryDirectory(prefix="zchip-scan-") as tmp:
            folder = Path(tmp).resolve()
            fixture = folder / "weights.raw"
            fixture.write_bytes(packed_input())
            env = environment(folder, fixture)
            if not commands_only:
                for key, value in file_pairs(ROOT / name, folder, env).items():
                    records[name+"-"+key] = value
            records[name+"-Command"] = command_pairs(ROOT / name, folder, env)
            require(sha(fixture.read_bytes()) == DIGESTS["PackedClean"], "input changed")
    return records


def summary(name, rows):
    require(len(rows) == PAIRS, "pair count")
    for i, row in enumerate(rows):
        require(row["First"] == ("previous", "automatic")[i % 2], "pair order")
        require(row["Previous"] > 0 and row["Automatic"] > 0, "invalid time")
    a = median(r["Previous"] for r in rows)
    b = median(r["Automatic"] for r in rows)
    wins = sum(r["Automatic"] < r["Previous"] for r in rows)
    selected = sum(r["Workers"] > 1 for r in rows) if "Workers" in rows[0] else "-"
    print(f"{name:45} {a/1e6:8.3f} {b/1e6:8.3f} {(b/a-1)*100:6.1f} {wins:3} {selected:>3}")


def expected(case):
    words = {"PackedLarge": WORDS*4, "SingleBlock": 1 << 20}.get(case, WORDS)
    faults = (words + 1008) // 1009 if case == "PackedFaults" else 0
    split = dict(valid=words-faults, detected=faults, recovered=faults-faults//3,
                 rejected=faults//3)
    size = 9_957_711 if case == "BundledMind" else words // 4 * 7
    return dict(**split, files_scrubbed=1, bytes_scrubbed=size,
                by_codebook=[split, dict.fromkeys(split, 0)])


def report(records):
    print(f"{'module / fixture / phase':45} {'prev ms':>8} {'auto ms':>8} {'chg %':>6} win par")
    for name in EDITIONS:
        for case in CASES:
            key = name + "-" + case
            row = records[key]
            require(row["source_sha256"] == DIGESTS["BundledMind"]
                    and row["file_sha256"] == DIGESTS[case]
                    and row["verified_each"] == expected(case)
                    and row["all_counters_exact"] and row["input_unchanged"], "input or counters")
            for phase in ("steady", "fresh_plan"):
                for r in row[phase]:
                    require(0 <= r["Workers"] <= min(4, row["gomaxprocs"]), "width")
                    require(case != "SingleBlock" or r["Workers"] == 0, "short input probe")
                    require(phase != "steady" or r["Workers"] == row["initial"]["Workers"],
                            "changed steady decision")
                summary(key + "/" + phase, row[phase])
        probes = records[name+"-ProbeCost"]
        if probes:
            require(len(probes) == 32, "probe count")
            print(name, "median extra probe ms", round(median(sum(p[2:]) for p in probes)/1e6, 4))
        child = records[name+"-ProcessStart"]
        require(child["raw_sha256"] == DIGESTS["PackedClean"]
                and child["verified"] == expected("PackedClean"), "process input")
        launches = child["results"]
        require(len(launches) == PAIRS*2, "process pairs")
        for field in ("scan_ns", "wall_ns"):
            rows = []
            for index in range(PAIRS):
                x, y = launches[2*index:2*index+2]
                require(x["pair"] == y["pair"] == index+1 and x["order"] == 1
                        and y["order"] == 2 and x["arm"] != y["arm"], "process order")
                a, b = (x, y) if x["arm"] == "previous" else (y, x)
                rows.append(dict(Previous=a[field], Automatic=b[field], Workers=b["workers"],
                                 First=x["arm"]))
            summary(name + "/test-process/" + field, rows)
        command = records[name+"-Command"]
        require(command["raw_sha256"] == DIGESTS["PackedClean"], "command input")
        summary(name + "/vault scan", command["pairs"])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--run", type=Path, help="run both local modules and create a new JSON file")
    group.add_argument("--verify", type=Path, help="summarise an existing JSON file")
    args = parser.parse_args()
    if args.run:
        require(not args.run.exists(), "choose an unused output path")
        rows = measure()
        report(rows)
        with args.run.open("x", encoding="utf-8") as f:
            json.dump(rows, f, indent=2)
            f.write("\n")
    else:
        source = args.verify or HERE.parent / "results" / "scan-plan.json"
        report(json.loads(source.read_bytes()))
