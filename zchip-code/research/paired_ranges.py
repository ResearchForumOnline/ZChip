"""Exploratory paired percentile bootstrap of P22 and P23. Python 3.12."""
import json
from pathlib import Path
import random
from statistics import median

BASE = Path(__file__).resolve().parent.parent / 'results'
RESAMPLES = 20000
SEED = 20261225


def stats(pairs):
    rng = random.Random(SEED)
    def ratio(rows):
        a, b = zip(*rows)
        return median(a) / median(b)
    ratios = sorted(ratio(rng.choices(pairs, k=len(pairs))) for _ in range(RESAMPLES))
    return dict(n=len(pairs), ratio=ratio(pairs),
                q025=ratios[499], q975=ratios[19499],
                wins=sum(a > b for a, b in pairs))


if __name__ == "__main__":
    report = {}
    for case in json.loads((BASE / 'P22.json').read_bytes())['cases']:
        rows = [(p['reference_ns'], p['direct_ns']) for p in case['pairs']]
        report['P22-' + case['case']] = stats(rows)
    for inp in ('P23-first', 'P23-link', 'P23', 'P23-release', 'P23-shipped'):
        obj = json.loads((BASE / (inp+'.json')).read_bytes())
        for condition in ('clean', 'sparse'):
            counts = obj[condition]['samples']
            rows = [(p['ms'], q['ms']) for p, q in
                    zip(counts['handover'], counts['candidate'], strict=True)]
            report[inp+'-'+condition] = stats(rows)
    print(json.dumps(dict(seed=SEED, resamples=RESAMPLES, results=report), indent=2))
