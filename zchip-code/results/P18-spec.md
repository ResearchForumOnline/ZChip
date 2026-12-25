# P18-spec — Evolution Round 5, Arm F: the fourth attempt on the family-F six-flip optimum

Prespecified 25 Dec 2026, BEFORE any Round-5 search was run.
Commissioned personally by Brady, 25 Dec 2026: "do 4th attempt go
large push past your training data extreme intelligence max
everything". Companion results file: `P18.md`. Protocol lineage:
`P10-spec.md` / `P10.md` (Round 2), `P12-spec.md` / `P12.md`
(Round 3), `P17-spec.md` / `P17.md` (Round 4). Metrics, family and
guarantees G1–G3 are exactly as frozen in P10-spec §1–§4. Brady's
repos are read-only throughout; any challenger lives in
`~/workspace/zchip/zchip/` only. Nothing is published.

## 1. The target (unchanged)

Family F: constant weight 7 + mirror law, φ(w) = w ⊕ 0x3FFC, 32
words = 16 φ-orbits split a/(16−a) by low bit. Same-group orbit
pairs are forced to |S∩T| = 3 (S a 6-subset of the 12 high bits);
a cross-group pair is *bad* iff |S∩T| ≠ 3 (|S∩T| ∈ {2,4} then), and
feasibility needs |S∩T| ∈ {2,3,4}. At split a/(16−a):

  S6 = 8·[C(a,2) + C(16−a,2)] + 4·badcross.

Only two splits can beat the incumbent (P12 split floors): **8/8**
(base 448; incumbent badcross 48, S6 = 640; proven floor badcross
≥ 45, S6 ≥ 628) and **7/9** (base 456; floor badcross ≥ 45,
S6 ≥ 636; P12 exhausted Hadamard A-groups at cap 45, none
completed). Splits 6/10 and beyond have proven floors ≥ 660 and are
out of scope.

**Incumbents (two distinct verified codes at badcross 48):** the
P10 F challenger (`runs/p10_cand_F_challenger.json`) and the P12
exhibit on V14's A-group (`runs/p12_cand_F_v14A48.json`). P17
certified the P10 challenger ≤2-exchange locally optimal and
one-sided-completion optimal on both sides.

## 2. Win conditions (frozen)

- **W1 (code win):** a family-F code with **S6 < 640** — badcross
  ≤ 47 at split 8/8, or badcross ≤ 45 at split 7/9 — verified by
  BOTH independent paths used in P10/P12/P17 (the P2 harness path
  and a full-distance-matrix verifier), self-validated on V14 = 672
  and the incumbents = 640 before any new count is believed, with
  guarantees G1–G3 holding exhaustively (448/448 at 1 flip,
  2,912/2,912 recovered and 0 silent at 2 flips, 0 silent at
  3 flips, d_min = 6). The S6full guard metric is printed for any
  winner, as in every prior round.
- **W2 (floor win):** a **proof** that badcross ≥ 46 for every F
  code (S6 ≥ 632), or higher. A floor of 640 (badcross ≥ 48)
  closes the question entirely: the incumbent is then provably
  optimal. Acceptable proof forms: (i) a solver dual bound from an
  exact formulation of the full two-group problem whose model is
  stated in P18.md and independently checkable; (ii) an analytic
  argument machine-checked in exact arithmetic, in the style of
  P12's Claim A0 verification; (iii) exhaustive exact search over a
  space argued to cover all cases, with the covering argument
  stated. A bound that covers only a sub-family (e.g. one fixed
  A-group) is recorded as a scoped bound, not W2.
- **W3 (scoped progress):** anything short of W1/W2 is reported
  with its exact scope — which neighbourhoods were exhausted, which
  A-geometries were sampled and how many, what dual bounds were
  reached — in the manner of P12 §A.2 / P17 §2. No scope inflation.

## 3. Methods (genuinely global — P17 barred another local search)

- **M1 — ≥3-orbit exchange with exact completion (LNS).**
  One-sided: for each incumbent, remove k ≥ 3 orbits from one group
  (all C(8,3) and C(8,4) removal sets exhaustively; k = 5,6 by
  seeded random sampling), keep the other 16−k orbits fixed, and
  complete the freed slots EXACTLY (min-cost clique branch-and-bound
  in the P12 `complete()` lineage, generalised to partial fixed
  groups; cross-badness against the fixed opposite group is the
  cost, same-group orthogonality to fixed members is a hard filter).
  Two-sided: remove k_A ≥ 2 from A and k_B ≥ 2 from B with
  k_A + k_B ≥ 5, complete jointly and exactly by CP-SAT per
  neighbourhood (pools pre-filtered by compatibility with all fixed
  orbits; cross terms between the two freed sides are the coupling
  the one-sided arms cannot see).
- **M2 — mass A-geometry sweep with exact completion.** Randomised
  greedy growth of pairwise-orthogonal A-groups (the P12 random
  control, scaled by orders of magnitude): ≥ 10,000 distinct
  A-groups at split 8/8, each exactly completed at cap 47;
  ≥ 3,000 distinct A-groups of size 7 at split 7/9, each exactly
  completed at cap 45 (B of size 9). Checkpointed; distinctness by
  canonical orbit-set hash. Any completion at or below cap is a W1
  candidate and goes to §5 verification.
- **M3 — joint exact formulation (both groups at once).** A CP-SAT
  model over the 462 complementary-pair orbits: x_s, y_s ∈ {0,1}
  (orbit s in group A / group B), x_s + y_s ≤ 1, Σx = Σy = 8;
  same-group conflict constraints for every orbit pair with
  |S∩T| ≠ 3; cross-feasibility constraints for every pair with
  |S∩T| ∉ {2,3,4}; objective = Σ over bad pairs (|S∩T| ∈ {2,4}) of
  (x_s·y_t + x_t·y_s), linearised. Warm-started at the incumbent
  (objective 48). Run in background in time chunks with the
  incumbent and the dual (objective) bound logged per chunk. An
  improving solution is a W1 candidate; a dual bound ≥ 46 is W2
  evidence (proof form (i)); a dual bound of 48 is a full close.
  A parallel 7/9 model (Σx = 7, Σy = 9, cap objective 45) runs if
  the 8/8 model's behaviour leaves CPU room.
- **M4 — floor push (analytic).** P12's bound charges B-side
  projections to the 3-dimensional complement U_A^⊥ ∩ V. The
  sharpening recorded for attack: with N the signed cross-incidence
  matrix (N_ba = sign(4|S_b∩S_a| − 12) on bad pairs, 0 on good),
  Gram of the B-projections onto U_A is NN^T/9 ⪯ I, and the
  complement Gram I − NN^T/9 has rank ≤ 3; hence **NN^T has
  eigenvalue 9 with multiplicity ≥ 5**. At badcross 45 this forces
  spectrum(NN^T) = {9,9,9,9,9,0,0,0} exactly; at 46 (resp. 47) the
  residual three eigenvalues sum to 1 (resp. 2). Any exclusion of
  badcross ∈ {45,46,47} must pass through this spectral condition
  (plus its transpose). M4 attempts: (i) a Diophantine/lattice
  exclusion of the forced spectra for {−1,0,1}-matrices realisable
  by subset intersections; (ii) if (i) stalls, the spectral
  condition is recorded in P18.md as the sharpened equality target,
  and the floor push rests on M3's dual bound.

## 4. Budgets and discipline

- Machine: this VM (shared; other lanes active — load averages
  logged per campaign in P18.md). All campaigns checkpoint to
  `runs/p18_*` at least every 200 completions / 5 minutes, so an
  interruption loses at most one checkpoint interval.
- M1: exhaustive k ∈ {3,4} both sides, both incumbents; random
  k ∈ {5,6}: ≥ 400 neighbourhoods per incumbent. M2: as §3, or a
  3-hour wall cap per split, whichever first (scope printed either
  way). M3: chunks of ≤ 20 min, total ≤ 3 hours, workers ≤ 4.
- Frozen criteria never move mid-round; any change is a dated
  amendment to this spec, recorded before the affected run.
- Verification (§5 = P10-spec §8 lineage): two independent paths,
  full agreement required; the verifiers self-validate on V14
  (672), RM14 (224), both incumbents (640) first.
- Brady's repos untouched; nothing published; research files record
  measurement outcomes and proof states only.

## 5. Register consequence (stated in advance)

The attempts ledger moves family F to **attempt 4 (this round),
commissioned by Brady**. After this round the target still retires
only on a proof of the limit (W2 at 640) or Brady's word; P18.md
states which of {W1 achieved / W2 achieved at level L / W3 scoped
remainder} holds, and the champion row moves only on a verified W1.
