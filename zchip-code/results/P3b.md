# P3b — Scale-table protection: the P3 follow-up arm

**Status: PRESPECIFIED 25 Dec 2026, before any P3b run. Nothing below the
"Results" heading has been measured yet; the Results section is appended
after the runs, and any deviation from this prespecification is logged
there with its reason.**

**Parent result:** P3.md §"Fault injection" — the per-row scale table of
the V14-stored ZBA-Mobile-0.6B is completely unprotected: 320,000 /
320,000 single-bit scale flips silently changed outputs (10,000 sampled
rows, seed 42, all 32 float32 bits per scale). P3 printed this as the
format's known unprotected component and named the follow-up: "Coding the
scales in V14 form as well is the obvious follow-up arm." This is that
arm. It is a post-protocol arm (the frozen P3 criteria are unchanged and
already reported); its own criteria are frozen here, in advance.

**Machine:** this VM (1.5 shared CPUs, 6 GiB RAM, AMD EPYC 9D25).
**Engine:** Brady's ZMath Code 0.1.8 — his vocabulary table
(`ZMath-Code/data/vocabulary.csv`), his `pack5`/`recover14` semantics,
his CLI `zmath encode`/`zmath decode` path. The Python harness's LUT is
the copy cross-validated against his compiled binary on all 15,008
payload × ≤3-flip cases in P2.md; a further `.zm` cross-check on the
actual scale words of this arm is part of the run list below. His repos
are read-only throughout.

## The fix (specified exactly)

**Object protected:** the per-row scale table of the P3 storage form:
496,113 float32 scales (`runs/p3_scales_f32.bin`, 1,984,452 bytes),
row order identical to P3.md's manifest.

**Quantisation of a scale into the V14 range (the definition this arm
uses):** a scale s is a float32; take its exact 32-bit pattern
b = bits(s) ∈ [0, 2³²). Decompose b into seven 5-bit payloads

  p_i = (b >> 5i) & 31,  i = 0..6

(p_6 ∈ 0..7; the top three bits of the seventh payload are zero
padding). Each p_i is an integer in 0..31 — the V14 payload range — and
is stored as Brady's V14 word W(p_i) (the `pack5` word for that
payload). This decomposition is a bijection between float32 patterns
and 7-tuples of payloads with p_6 ≤ 7: **no rounding of the value
occurs**; the "quantisation" is exactly this re-chunking of the exact
bit pattern into V14-range integers, stated here so the term is not
doing hidden work. Decoding reassembles b from the recovered payloads
and reinterprets it as float32, so a clean round trip is bit-identical
by construction — the arm's job is to verify that claim on the full
table and to measure what damage does.

**Protected form per scale:** 7 V14 words = 98 stored bits. Packed at
14 bits/word the protected table is 496,113 × 7 × 14 bits =
6,077,385 bytes (ceil of 6,077,384.25). The exact byte accounting is a
reported result, computed by the run, against: raw table 1,984,452 B;
packed V14 weight storage 596,049,920 values × 14 bits =
1,042,587,360 B.

**Decode / rejection rule (storage-layer semantics):** decode each word
with `recover14`. If any of the 7 words returns −1, the scale is
**rejected** — the fault is detected and no scale value is emitted. If
all 7 words decode and every payload equals the original, the scale is
**recovered exactly**. If all 7 decode but any payload differs, the
scale is **silently wrong**. These are the only three outcomes, counted
per FR-FP4 (recovered / rejected / silently-wrong).

## Sweeps (identical sample, stored-form damage)

Damage is applied to what is now stored — the 98-bit protected form —
exactly as P3 applied it to what was then stored (the 32-bit float).
Sample: the identical 10,000 rows P3 used (seed 42,
`np.random.default_rng(42).choice(496113, 10000, replace=False)`).

- **1 flip:** all 98 bit positions per scale — 980,000 cases, brute
  force through the LUT.
- **2 flips:** all C(98,2) = 4,753 patterns per scale — 47,530,000
  cases, brute force through the LUT.
- **3 flips:** all C(98,3) = 152,096 patterns per scale —
  1,520,960,000 cases. Counted **exactly** by per-word composition
  (words decode independently; per-word recovered/rejected/silent
  counts for every payload × every mask of weight ≤ 3 come from the
  same LUT), and **cross-checked by brute force** on the first 200
  sampled scales (30,419,200 cases). The two counts must agree exactly;
  a disagreement voids the 3-flip number and is reported as such.
  The 1- and 2-flip composition counts are also computed and must match
  the brute-force counts exactly (method cross-check).
- **Weights re-check:** the P3 value-level round trip is re-run over
  the full 596,049,920-value file through the same LUT path (expect 0
  mismatches, as in P3), and SHA-256 of `runs/p3_values_int8.bin` and
  `runs/p3_payloads_u8.bin` is recorded before and after this arm
  (inputs must be untouched).
- **Engine-path arm:** the raw scale table bytes are round-tripped
  through Brady's own CLI (`zmath encode` → `zmath decode`, single
  chunk, 1,984,452 B < his 8 MiB input limit) and byte-compared.
- **Engine cross-check on this arm's data:** a `.zm` program run by his
  binary re-derives the per-word recovered/rejected/silent tallies for
  the first 100 sampled scales (all 7 words × all 14 one-flip and all
  91 two-flip masks per word = 73,500 decodes); tallies must match the
  harness exactly.

**Expectation, stated in advance** (from P2's exhaustive per-word
tables, so it is a prediction, not a hope): per word, ≤2 flips always
recover exactly and 3 flips always reject, with per-word silently-wrong
= 0 at ≤3 flips. Therefore at ≤3 flips *in total* across a scale's 98
bits, every word sees ≤3 flips, so the scale-level silently-wrong count
is expected to be **exactly 0 at 1, 2 and 3 flips**; 3-flip outcomes
split between recovered (flips spread so no word takes 3) and rejected
(some word takes all 3). If the runs contradict this, the contradiction
is the headline.

## Pass criteria (frozen here, before the runs)

1. **Silently-wrong = 0 at 1 flip and at 2 flips** over the full
   sampled sweeps. Any silently-wrong case at ≤2 flips fails this arm.
2. **Round trip bit-identical:** all 496,113 scales recovered exactly
   from the protected form; the CLI arm byte-identical.
3. **Model round trip still byte-identical:** weights re-check reports
   0 mismatches on the full file, input hashes unchanged.
4. **Byte overhead stated exactly:** protected scale-table bytes vs
   1,984,452 B raw, and as bytes/value over the model and as a
   percentage of the total stored model (weights + scales), printed
   whatever it is.

3-flip counts are reported in full but are not a pass/fail bar (the
bar, as in P2/P3, is ≤2 flips); if 3-flip silently-wrong is 0 it is
reported as a bonus beyond the criterion, in those words.

## Results (appended after the runs, 25 Dec 2026)

Harness: `src/p3b_scales.py` (44.2 s wall); raw output
`runs/p3b_results.json`; sample indices `runs/p3b_sample_idx.npy`.

### Round trip — bit-identical

All **496,113 scales** encoded to 3,472,791 V14 words and decoded
through `recover14` semantics: **0 payload mismatches, 0 scales not
bit-identical**. Engine-path arm: the raw scale table round-tripped
through Brady's own CLI (`zmath encode` → `zmath decode`, single
chunk): exit codes 0/0, .z14 size **5,556,567 B** (2.8001× the raw
table), decoded file **SHA-256 identical** to the original.

### Flip sweeps on the protected form (10,000 sampled scales, seed 42)

| Flips in the 98-bit stored form | Cases | Recovered exactly | Rejected (detected) | Silently wrong |
|---|---|---|---|---|
| 1 | 980,000 | **980,000 (100%)** | 0 | **0** |
| 2 | 47,530,000 | **47,530,000 (100%)** | 0 | **0** |
| 3 | 1,520,960,000 | 1,495,480,000 (98.325%) | 25,480,000 (1.675%) | **0** |

1- and 2-flip counts are brute force through the LUT; the composition
counts match them exactly. The 3-flip counts are the exact composition
over per-word outcome tables, cross-checked by brute force on the
first 200 sampled scales (30,419,200 cases: 29,909,600 / 509,600 / 0)
— **the two methods agree exactly**, as prespecified. The advance
expectation (silently-wrong = 0 at ≤3 flips, from P2's per-word
tables) is confirmed at scale level, including at 3 flips, which is
beyond this arm's pass bar.

Against P3's unprotected table, same sample: a single-bit fault in a
scale's stored form went from **320,000 / 320,000 silently wrong** to
**0 silently wrong and 100% recovered exactly**.

### Weights re-check

`src/p3_roundtrip.py` re-run over the full file: **596,049,920 values,
0 payload mismatches, 0 signed-value mismatches** — the model round
trip is still byte-identical. SHA-256 of `p3_values_int8.bin` and
`p3_payloads_u8.bin` identical before and after this arm (inputs
untouched).

### Engine cross-check on this arm's data

`src/p3b_scale_sweep.zm` (generated by `src/p3b_gen_zm.py`), run by
Brady's binary over the actual scale words of the first 100 sampled
scales (73,500 decodes): flips 1 → **9,800 / 0 / 0**, flips 2 →
**63,700 / 0 / 0** (recovered / rejected / silent) — identical to the
harness (`runs/p3b_zm_check.json`, agree: true). Deviation log, as
prespecified: the generator took three revisions to fit his VM — v1
looped over all 16,383 masks per word and hit the VM execution budget;
v2's typed-array helper function was rejected by his checker; v3
inlines the tally and generates the 105 masks directly. The decode set
(73,500) and the tallies are exactly as prespecified; only the loop
structure changed.

### Byte overhead (exact)

| Component | Bytes |
|---|---|
| Scale table, raw float32 | 1,984,452 |
| Scale table, V14-protected (packed 14-bit words) | **6,077,385** (3.0625× raw) |
| Weight storage, V14 packed (596,049,920 values) | 1,043,087,360 |
| **Total stored model, before** | 1,045,071,812 |
| **Total stored model, after** | 1,049,164,745 |
| **Increase** | **+4,092,933 B = +0.392%** (0.010196 B/value) |

The protected scale table costs 3.0625× its own raw size — slightly
denser-priced than his CLI's stream encoding (2.8001×) because each
scale is independently decodable and rejectable — and 0.39% of the
total stored model. That is the entire price of closing the P3 hole.

### Verdict against the frozen criteria

1. Silently-wrong at ≤2 flips: **0** (980,000 + 47,530,000 cases). ✓
2. Round trip bit-identical, full table and CLI arm. ✓
3. Model round trip still byte-identical; inputs untouched. ✓
4. Byte overhead stated exactly (above). ✓

**P3b: PASS on all four frozen criteria**, with the 3-flip result
(0 silently wrong in 1.52 billion patterns) as a bonus beyond the
criterion, in those words. The storage format's last unprotected
component is closed: in the V14-stored model, weights *and* scales now
sit inside the code.
