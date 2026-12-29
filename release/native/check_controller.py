"""Verify the archive controller and its checked-in software projection tables."""
import json
import math
import re
import subprocess
import sys
import tempfile
from pathlib import Path

root = Path(__file__).resolve().parents[2] / "zchip-auto/internal/archive"
compiler = str(Path(sys.argv[1]).resolve()) if len(sys.argv) > 1 else "zmath"
if not __debug__:
    raise RuntimeError("run with assertions enabled")


def run(*args):
    return subprocess.check_output([compiler, *args], cwd=root).decode().splitlines()


def read(name):
    return (root / name).read_text(encoding="utf8")


with tempfile.TemporaryDirectory() as folder:
    emitted = Path(folder) / "controller_gen.go"
    run("emit-host", "controller.zm", "-o", str(emitted))
    source = emitted.read_text(encoding="utf8").replace("package main", "package archive", 1)
    emitted.write_text("//go:build windows && amd64\n\n" + source, encoding="utf8")
    subprocess.run(["gofmt", "-w", str(emitted)], check=True)
    assert emitted.read_text(encoding="utf8") == read("controller_gen.go")

words = [int(row["raw14"]) for row in json.loads("\n".join(run("spec")))["v14"]["words"]]
phases = [list(map(int, x.split(","))) for x in re.findall(r"\{([\d, ]+)\}", read("phase_gen.go"))]
positions = list(map(int, read("radial_gen.go").split("uint16{")[1].split("}")[0].split(",")))
a, b = run("run", "phase.zm"), run("run", "radial.zm")
assert len(a) == len(b) == len(positions) == len(phases) == 80
for n, (phase, radial) in enumerate(zip(a, b)):
    k, j = divmod(n, 4)
    ii, jj, aa, bb, *probabilities = phase.split()
    x, y = (19-k+8*j) % 32, (k+8*(j+1)) % 32
    assert (int(ii), int(jj)) == (k, j)
    assert (words[x], words[y]) == (int(aa), int(bb))
    cx = math.cos((2*x-31) * math.pi / 32)
    cy = math.cos((2*y-31) * math.pi / 32)
    assert len(probabilities) == 3
    for value, expected in zip(probabilities, (cx, cx*cy, cy)):
        assert abs(float(value)-(0.5+expected*0.5)) < 1e-12
    assert phases[n] == [int(aa), int(bb)] + [round(float(p)*65535) for p in probabilities]
    assert list(map(int, radial.split())) == [k, j, positions[n]]
signals = re.findall(r'"[a-z]+":\s*\{([\d, ]+)\}', read("signal_gen.go"))
assert len(signals) == 7
for series in signals:
    v = list(map(int, series.split(",")))
    assert len(v) == 20 and set(v).issubset(words)
print("Archive host, 80 simulated projections, 240 probabilities and 140 V14 signal words verified.")
