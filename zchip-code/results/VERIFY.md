# VERIFY — Independent adversarial verification of Stage L headline claims

**Lane:** independent verification (not the lane that produced P1–P6).
**Machine:** this VM (1.5 shared CPUs, 6 GiB RAM, AMD EPYC 9D25) — same
machine as the original runs.
**Method:** for each claim, (a) re-run the recorded command and diff the
raw output against the recorded output (originals backed up first, tree
restored afterwards); (b) re-derive the result with independently written
code using a different method where one exists; (c) where a full re-run
was impractical, sample and say exactly what was sampled.
**Verification date:** 25 Dec 2026.

## 1. P2 — V14 fault recovery vs triple redundancy

**Claim:** V14 recovers 2,912/2,912 at two flips with 0 silently wrong
(14 bits/value); triple redundancy recovers 85.71% with 480 silently
wrong (15 bits/value); V14 also 0 silently wrong at 1 and 3 flips;
Quantumfied sub-check 2,821/2,821.

**Verdict: REPRODUCED EXACTLY.**

- Independent implementation (pure Python, explicit nearest-codeword
  decode per damaged pattern — no LUT, no shared code): flips 1 →
  448/0/0; flips 2 → **2,912 recovered / 0 rejected / 0 silently wrong**;
  flips 3 → 0 / 11,648 / 0. Triple redundancy flips 2 → **2,880
  recovered / 480 silently wrong (85.71%)**; flips 1 → 480/0; flips 3 →
  8,640/5,920. Dense 5-bit: all patterns silently wrong at every flip
  count. Minimum distance 6 for both V14 and RM14; V14 constant weight 7.
- Six-flip cross-check by a different counting method (ordered codeword
  pairs at distance exactly 6): **V14 672, RM14 224** of 96,096 — matches
  P2.md and SYMBOLS.md.
- Quantumfied 31-payload two-flip subset: **2,821/2,821** recovered.
- Recorded command re-run (`p2_fault_recovery.py exhaustive`):
  `runs/p2_exhaustive.json` **identical** to the recorded original.
- Engine arm re-run (Brady's binary, `p2_v14_sweep.zm`): output
  identical to the recorded log (448 / 2,912 / 11,648 tallies).
- Full-file arm re-run on both recorded samples: the 10,000-word sample
  reproduces P2.md's numbers exactly (V14 910,000/910,000, 0 silent;
  triple 150,000 silent); the 1,000,000-word sample JSON is identical
  (V14 91,000,000/91,000,000, 0 silent; triple 15,000,000 silent).
- CSV spot-check: payload 3 → V14 word 01000101101101 = 4461, as P2.md
  states; his binary's `pack5`/`recover14` agree.

*Bookkeeping deviation (no claim affected):* `runs/p2_file.json` on disk
holds the 1M-sample run, not the 10k run — the script writes a fixed
filename and the later run overwrote the earlier JSON. The 10k numbers
survive in P2.md and reproduce exactly on re-run.

## 2. P3b — Scale-table armour

**Claim:** 0 silently wrong at ≤2 flips over the sampled sweeps
(980,000 one-flip and 47,530,000 two-flip cases); all 496,113 scales
bit-identical after the V14 round trip; CLI arm byte-identical;
3-flip bonus 0 silently wrong in 1,520,960,000 patterns.

**Verdict: REPRODUCED EXACTLY** — with one documentation typo in the
prespecification text (below); every measured number and every pass
criterion reproduces.

- My independently built decode LUT (byte-table popcount, from
  `vocabulary.csv`) is **identical** to the harness's saved
  `lut_v14.npy`; no 14-bit pattern has more than one codeword within
  distance ≤2.
- Full-table round trip, recomputed independently: 496,113 scales →
  3,472,791 words → **0 payload mismatches, 0 scales not bit-identical**.
- Sample integrity: the saved `p3b_sample_idx.npy` equals a fresh
  `np.random.default_rng(42).choice(496113, 10000, replace=False)` —
  the prespecified sample, not a chosen one.
- One- and two-flip sweeps by direct brute force (every damaged scale
  decoded word-by-word; no composition shortcut): **980,000/980,000
  recovered, 0 rejected, 0 silently wrong** at 1 flip;
  **47,530,000/47,530,000 recovered, 0 silently wrong** at 2 flips.
- Three flips: full brute force on the first 200 sampled scales gives
  **29,909,600 / 509,600 / 0** — exactly the recorded figures; a
  non-LUT distance-matrix decoder agreed with the LUT on 3,000 random
  three-flip cases. (The full-sample three-flip total also follows
  arithmetically: per-word outcomes at ≤3 flips are payload-independent
  per §1, and 7 × C(14,3) × 10,000 = 25,480,000 rejections, as recorded.)
- CLI arm re-run by this lane (Brady's binary, encode → decode of the
  raw scale table): `.z14` = **5,556,567 bytes**, decoded file
  **SHA-256 identical** to the original.
- Byte arithmetic audited: protected scale table 6,077,385 B
  (3.0625× raw); total stored model 1,045,071,812 → 1,049,164,745 B
  (**+0.392%**), as reported.

*Documentation deviation:* P3b.md's prespecification section states
packed V14 weight storage as 1,042,587,360 B. The correct figure is
596,049,920 × 14 / 8 = **1,043,087,360 B** — the figure the Results
section, the raw JSON, and the +0.392% increase all use. A typo in the
prespec text only; no criterion or result depends on it.

## 3. P3 — Whole-model round trip (596,049,920 values, 0 mismatches)

**Verdict: REPRODUCED EXACTLY** (verified more strongly than the sampled
fallback this lane was authorised to use).

- Full re-run of the recorded `p3_roundtrip.py` over all
  **596,049,920 values: 0 payload mismatches, 0 signed-value
  mismatches** — identical to the recorded log.
- Independent sampled re-verification with this lane's own LUT:
  16 windows of 1,000,000 consecutive values at evenly spread offsets
  (window *i* starts at *i*·(N−10⁶)/15, covering the file start to end;
  16,000,000 values = 2.68% of the file): **0 payload mismatches,
  0 signed-value mismatches**, and payload = (signed value mod 32)
  held at every sampled position.
- CLI arm, sampled: chunks 0, 14, 29, 43, 58 and 71 (the final partial
  chunk) of the recorded 72-chunk split were re-extracted and run
  through Brady's `zmath encode`/`decode` by this lane: **SHA-256
  match on all six chunks**, and each chunk's `.z14` size equals the
  recorded log exactly (23,488,201 B per full chunk; 1,284,607 B for
  the last). The recorded log's 72 chunk sizes sum to the claimed
  **1,668,946,878 B (2.8000×)**.

## 4. P6 — Synchronizing-word census {16,384 / 32,768 / 16,384}

**Claim:** over all 65,536 anchored validators, shortest synchronizing
word lengths are {none: 16,384; length 3: 32,768; length 4: 16,384},
with the rule "3 iff h₁ constant; else 4 iff h₂ constant; else none".

**Verdict: REPRODUCED EXACTLY.**

- Recorded command re-run (`p6_reset.py`): `runs/p6_results.json`
  **identical** to the recorded original — including Proposition 1
  agreement over all 65,536 validators (4,096 with h₁ = h₂ = I;
  61,440 with a counterexample word; 966 words checked).
- Fully independent census: plain-Python brute-force word search
  (independent code, all words of length ≤ 4) over **all 65,536
  validators** gives **{none: 16,384; length 3: 32,768; length 4:
  16,384}**, and the paper's rule agrees with the brute-force length
  for every single validator (0 mismatches). Class sizes are uniform
  by construction (16 (h₁,h₂) classes × 4,096), so the census also
  follows arithmetically from the rule.
- The "none" class is proven, not just unobserved: every
  predicted-none validator in the check has an **unmergeable state
  pair** (pair-automaton reachability), which proves no synchronizing
  word exists at any length.
- *Method note (a trap this lane fell into and climbed out of):* the
  maximum pair-merging distance is only a **lower bound** on the
  shortest synchronizing word, not an equality — an early pair-BFS
  pass appeared to contradict the census on 124/3,000 sampled
  validators. Direct brute force on the disputed validators (e.g.
  v=5752, rows I/S/C1: shortest synchronizing word RPPR, length 4)
  showed the bound, not the census, was loose. The census survives
  the strongest check this lane could build.

## Summary

| Claim | Verdict |
|---|---|
| P2 — V14 2,912/2,912, 0 silent ≤2 flips; triple 85.71% / 480 silent | **Reproduced exactly** |
| P3b — scale armour: 0 silent ≤2 flips; 496,113 scales bit-identical | **Reproduced exactly** (one prespec byte-figure typo, results unaffected) |
| P3 — 596,049,920 values round trip, 0 mismatches | **Reproduced exactly** |
| P6 — census {16,384 / 32,768 / 16,384} | **Reproduced exactly** |

No genuine numerical error was found in any of the four headline
claims. The two deviations found are documentary only: the overwritten
`p2_file.json` (10k raw JSON replaced by the 1M run; numbers in P2.md
unaffected and reproducible) and the P3b prespec byte-figure typo
(1,042,587,360 for 1,043,087,360; Results and JSON use the correct
figure). Verification scripts were kept outside the project tree;
Brady's repos and the existing results files were not modified (raw
outputs re-generated by the recorded commands are byte-identical to
the originals they replaced).
