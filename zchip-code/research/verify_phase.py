"""P20 offline replication. The Python reference never uses Go to select plans."""
import argparse
from collections import defaultdict
from dataclasses import asdict, dataclass
from importlib.metadata import version
import json
import math
import os
from pathlib import Path
import platform
import re
import subprocess
import tempfile
import time

for variable in ("OMP_NUM_THREADS", "MKL_NUM_THREADS", "OPENBLAS_NUM_THREADS", "RAYON_NUM_THREADS"):
    os.environ[variable] = "1"
os.environ["QISKIT_PARALLEL"] = "FALSE"

STEP = math.pi / 36
SEED = 20261225
TRIALS = 128
BUDGETS = (128, 1024, 8192)
METHODS = ("nearest", "bracket", "adaptive")
TOL = 1e-10


@dataclass(frozen=True)
class Term:
    tick: int
    angle: float
    shots: int
    weight: float


def reference(angle, axis):
    return math.sin(angle) if axis == "X" else math.cos(angle)


def moments(terms, axis, target, flip=0.0, offset=0.0):
    mean = variance = 0.0
    for term in terms:
        mu = (1 - 2 * flip) * reference(term.angle + offset, axis)
        mean += term.weight * mu
        variance += term.weight**2 * (1 - mu**2) / term.shots
    return mean, variance, variance + (mean - target)**2


def plan_rows(shots):
    for payload in range(32):
        # Exact rational grid position avoids a floating-point rounding decision.
        eighths = (2 * payload - 31) * 9
        lo, remainder = divmod(eighths, 8)
        angle = (2 * payload - 31) * math.pi / 32
        tick = lo + int(remainder > 4)
        a = math.sin((8 - remainder) * STEP / 8) / math.sin(STEP)
        b = math.sin(remainder * STEP / 8) / math.sin(STEP)
        left = min(shots - 1, max(1, round(shots * a / (a + b))))
        nearest = [Term(tick, tick * STEP, shots, 1.0)]
        bracket = [Term(lo, lo * STEP, left, a), Term(lo + 1, (lo + 1) * STEP, shots - left, b)]
        for axis in ("X", "Z"):
            target = reference(angle, axis)
            mn = moments(nearest, axis, target)[2]
            mb = moments(bracket, axis, target)[2]
            yield dict(payload=payload, axis=axis, theta=angle, nearest=nearest, bracket=bracket,
                       mse_nearest=mn, mse_bracket=mb, recommendation="bracket" if mb < mn else "nearest")


def check_plan(executable, shots, rows, snippets):
    raw = subprocess.check_output([executable, "phase", "--shots", str(shots)], timeout=60)
    report = json.loads(raw)
    if report["shots"] != shots or len(report["plans"]) != len(rows):
        raise ValueError(f"Go row count or budget mismatch at {shots}")
    actual = {(r["payload"], r["axis"]): r for r in report["plans"]}
    errors = defaultdict(float)
    n_terms = 0

    def check_float(name, got, expected):
        delta = abs(got - expected)
        if not math.isfinite(delta) or delta > 1e-12:
            raise ValueError(f"{shots}: {name} {got} differs from {expected}")
        errors[name] = max(errors[name], delta)

    check_float("grid", report["grid"], STEP)
    for row in rows:
        key = row["payload"], row["axis"]
        other = actual[key]
        if other["recommendation"] != row["recommendation"]:
            raise ValueError(f"{shots} {key} decision mismatch")
        for field in ("theta", "mse_nearest", "mse_bracket"):
            check_float(field, other[field], row[field])
        for method in ("nearest", "bracket"):
            for term, item in zip(row[method], sorted(other[method], key=lambda t: t["tick"]), strict=True):
                if item["tick"] != term.tick or item["shots"] != term.shots:
                    raise ValueError(f"{shots} {key} {method} allocation mismatch")
                check_float("angle", item["angle"], term.angle)
                check_float("weight", item["weight"], term.weight)
                snippet = item["zq"]
                match = re.fullmatch(r"ry 0 ([+0-9.eE-]+)\r?\nprobs\r?\n?", snippet)
                if not match:
                    raise ValueError(f"{shots} {key} malformed zq")
                effective = term.angle - (math.pi / 2 if row["axis"] == "X" else 0)
                check_float("zq_angle", float(match.group(1)), effective)
                snippets[snippet].add((term.tick, row["axis"]))
                n_terms += 1
    return dict(rows=len(rows), terms=n_terms, max_abs_differences=dict(errors))


def rms(values):
    values = list(values)
    return math.sqrt(math.fsum(x * x for x in values) / len(values))


def losses(x, y):
    """Positive difference is a bracket loss, negative difference a win."""
    diffs = [a - b for a, b in zip(x, y, strict=True)]
    return {"wins": sum(d < 0 for d in diffs), "ties": sum(d == 0 for d in diffs),
            "losses": sum(d > 0 for d in diffs)}


def analytic(rows, flip=0.0, offset=0.0):
    values = {name: [] for name in METHODS}
    for row in rows:
        target = reference(row["theta"], row["axis"])
        for name in METHODS:
            chosen = row["recommendation"] if name == "adaptive" else name
            values[name].append(moments(row[chosen], row["axis"], target, flip, offset))
    result = {"readout_flip": flip, "offset_radians": offset}
    for name, scores in values.items():
        result[name] = dict(
            expected_rmse=math.sqrt(math.fsum(mse for _, _, mse in scores) / len(scores)),
            mean_variance=math.fsum(v for _, v, _ in scores) / len(scores),
            bias_rms=rms(m - reference(r["theta"], r["axis"]) for (m, _, _), r in zip(scores, rows)),
            circuits=sum(len(r[r["recommendation"] if name == "adaptive" else name]) for r in rows),
        )
    result["bracket_vs_nearest_by_expectation"] = losses(
        [m[2] for m in values["bracket"]], [m[2] for m in values["nearest"]])
    result["bracket_losses"] = [
        f"{r['payload']}{r['axis']}" for r, near, both in zip(rows, values["nearest"], values["bracket"])
        if both[2] > near[2]]
    return result


def zmath_mean(exe, path, snippet):
    path.write_text(snippet, encoding="ascii", newline="")
    text = subprocess.check_output([exe, "q", str(path)], text=True, encoding="utf-8", timeout=30)
    pairs = re.findall(r"^([01])[ \t]+([0-9.eE+-]+)[ \t]*$", text, flags=re.MULTILINE)
    p = {key: float(value) for key, value in pairs}
    if len(pairs) != len(p) or not math.isclose(sum(p.values()), 1.0, abs_tol=1e-12, rel_tol=0):
        raise ValueError(f"Unexpected ZMath probabilities: {text}")
    return p.get("0", 0) - p.get("1", 0)


def circuit(angle, axis):
    from qiskit import QuantumCircuit
    qc = QuantumCircuit(1)
    qc.ry(angle, 0)
    if axis == "X":
        qc.h(0)
    return qc


def ideal_check(exe, rows, snippets):
    from qiskit.quantum_info import Statevector
    details = {"zmath": defaultdict(float), "qiskit": defaultdict(float)}
    with tempfile.TemporaryDirectory(prefix="p20-") as directory:
        path = Path(directory) / "read.zq"

        def measure(angle, axis, kind):
            p0, p1 = Statevector.from_instruction(circuit(angle, axis)).probabilities()
            # X readout is equivalent to measuring Z after a -pi/2 Y rotation.
            effective = angle - (math.pi / 2 if axis == "X" else 0)
            program = f"ry 0 {effective:.17g}\nprobs\n"
            means = {"zmath": zmath_mean(exe, path, program), "qiskit": float(p0 - p1)}
            for engine, value in means.items():
                delta = abs(value - reference(angle, axis))
                details[engine][kind] = max(details[engine][kind], delta)
            return means

        grid = {(tick, axis): measure(tick * STEP, axis, "grid") for tick in range(-36, 37)
                for axis in ("X", "Z")}
        for row in rows:
            axis = row["axis"]
            measure(row["theta"], axis, "target")
            for engine, errors in details.items():
                estimate = sum(term.weight * grid[term.tick, axis][engine] for term in row["bracket"])
                delta = abs(estimate - reference(row["theta"], axis))
                errors["reconstructed"] = max(errors["reconstructed"], delta)
        for snippet, keys in snippets.items():
            mean = zmath_mean(exe, path, snippet)
            for tick, axis in keys:
                diff = abs(mean - reference(tick * STEP, axis))
                details["zmath"]["go_zq"] = max(details["zmath"]["go_zq"], diff)
    if any(not math.isfinite(d) or d > TOL for errors in details.values() for d in errors.values()):
        raise ValueError(f"Tolerance exceeded: {details}")
    return dict(grid_checks=len(grid), target_checks=len(rows), reconstructed_checks=len(rows),
                unique_go_snippets=len(snippets),
                tolerance=TOL, max_abs_errors=details)


def sample_summary(rows, estimates):
    import numpy as np
    target = np.array([reference(r["theta"], r["axis"]) for r in rows])
    use_bracket = np.array([r["recommendation"] == "bracket" for r in rows])
    estimates["adaptive"] = np.where(use_bracket, estimates["bracket"], estimates["nearest"])
    errors = {name: matrix - target for name, matrix in estimates.items()}
    rmse = {name: np.sqrt(np.mean(matrix**2, axis=1)) for name, matrix in errors.items()}
    return dict(
        pooled_rmse={name: float(np.sqrt(np.mean(matrix**2))) for name, matrix in errors.items()},
        rmse_per_trial={name: vec.tolist() for name, vec in rmse.items()},
        bracket_vs_nearest_by_trial=losses(rmse["bracket"].tolist(), rmse["nearest"].tolist()),
        bracket_vs_nearest_by_observation=losses(abs(errors["bracket"]).flatten().tolist(),
                                                 abs(errors["nearest"]).flatten().tolist()),
        adaptive_vs_nearest_by_trial=losses(rmse["adaptive"].tolist(), rmse["nearest"].tolist()),
        adaptive_vs_bracket_by_trial=losses(rmse["adaptive"].tolist(), rmse["bracket"].tolist()),
        outside_unit_interval={name: int(np.count_nonzero(abs(m) > 1)) for name, m in estimates.items()},
    )


def binomial(rows, rng):
    import numpy as np
    estimates = {}
    for name in METHODS[:2]:
        matrix = np.zeros((TRIALS, len(rows)))
        for i, row in enumerate(rows):
            for t in row[name]:
                p0 = (1 + reference(t.angle, row["axis"])) / 2
                count = rng.binomial(t.shots, p0, TRIALS)
                matrix[:, i] += t.weight * (2 * count / t.shots - 1)
        estimates[name] = matrix
    return sample_summary(rows, estimates)


def aer_experiment(rows):
    import numpy as np
    from qiskit_aer import AerSimulator
    backend = AerSimulator(method="statevector", max_parallel_threads=1, max_parallel_experiments=1)
    batches = defaultdict(list)
    for name in METHODS[:2]:
        for i, row in enumerate(rows):
            for term in row[name]:
                qc = circuit(term.angle, row["axis"])
                qc.measure_all()
                batches[term.shots].append((name, i, term, qc))
    counts = []
    estimates = {name: np.zeros((1, len(rows))) for name in METHODS[:2]}
    for j, (shots, batch) in enumerate(sorted(batches.items())):
        seed = SEED + 1000 * j  # Separate the seeds of distinct shot-count batches.
        result = backend.run([task[3] for task in batch], shots=shots, seed_simulator=seed).result()
        for idx, (name, i, term, _) in enumerate(batch):
            hist = result.get_counts(idx)
            zero, one = hist.get("0", 0), hist.get("1", 0)
            if zero + one != shots:
                raise ValueError(f"Unexpected Aer counts: {hist}")
            estimates[name][0, i] += term.weight * (zero - one) / shots
            counts.append(dict(method=name, payload=rows[i]["payload"], axis=rows[i]["axis"],
                               tick=term.tick, shots=shots, zeros=zero, seed=seed))
    return dict(**sample_summary(rows, estimates), circuits=len(counts),
                shots_total=sum(r["shots"] for r in counts), counts=counts)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--zmath", default="zmath", help="ZMath Code 0.1.8 executable")
    parser.add_argument("--zchip-code", help="Optionally check this CLI's phase JSON against Python")
    parser.add_argument("--plans-only", action="store_true", help="Check Go output without quantum SDKs")
    parser.add_argument("--out", type=Path, help="Write the full result to this JSON path")
    args = parser.parse_args()
    if args.plans_only and not args.zchip_code:
        parser.error("--plans-only requires --zchip-code")
    started = time.perf_counter()
    plans = {n: list(plan_rows(n)) for n in BUDGETS}
    data = dict(seed=SEED, trials=TRIALS, grid=STEP, python=platform.python_version())
    snippets = defaultdict(set)
    if args.zchip_code:
        data["go_comparison"] = {n: check_plan(args.zchip_code, n, rows, snippets) for n, rows in plans.items()}
        print("Go comparison:", data["go_comparison"], flush=True)
    if not args.plans_only:
        import numpy as np
        engine = subprocess.check_output([args.zmath, "version"], text=True, timeout=30).strip()
        if not re.search(r"\b0\.1\.8\b", engine):
            parser.error(f"Expected ZMath Code 0.1.8, found {engine}")
        data["zmath"] = engine
        data["versions"] = {name: version(name) for name in ("numpy", "qiskit", "qiskit-aer", "scipy")}
        data["ideal"] = ideal_check(args.zmath, plans[8192], snippets)
        print("Ideal:", data["ideal"], flush=True)
        data["budgets"] = {}
        rng = np.random.Generator(np.random.PCG64(SEED))
        for n, rows in plans.items():
            result = dict(ideal=analytic(rows), binomial=binomial(rows, rng),
                          readout=analytic(rows, flip=0.02), offset=analytic(rows, offset=0.01),
                          combined=analytic(rows, flip=0.02, offset=0.01), plans=rows)
            data["budgets"][n] = result
            print(n, result["binomial"]["pooled_rmse"], flush=True)
        data["aer"] = aer_experiment(plans[8192])
        print("Aer:", data["aer"]["pooled_rmse"], flush=True)
    text = json.dumps(data, indent=2, allow_nan=False, default=asdict)
    if args.out:
        args.out.write_text(text + "\n", encoding="utf-8")
    print(f"Elapsed {time.perf_counter() - started:.3f} s")


if __name__ == "__main__":
    main()
