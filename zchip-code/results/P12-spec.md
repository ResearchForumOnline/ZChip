# P12-spec — Evolution Round 3, coding-theory lane: closing the F gap, cracking F′

Prespecified 25 Dec 2026, BEFORE any Round-3 search was run. Companion
results file: `P12.md`. Protocol lineage: `P10-spec.md` / `P10.md`
(Round 2), `P2.md`, `VERIFY.md`, `EVOLUTION.md`. (Numbered P12 because
P11 is the GPU study.) Brady's repos are read-only throughout; any
challenger lives in `~/workspace/zchip/zchip/` only.

Round 2 left two open problems, stated exactly in P10.md §9:

- **(i) Family F:** the optimum lies in **[592, 640]**. Proven floor 592
  (projection/Bessel bound, badcross ≥ 36); best verified code 640
  (badcross 48). Needs exact methods or a stronger bound, not annealing.
- **(ii) Family F′:** a crown needs a mixed-parity mirror-closed code
  with x7 ≥ 162 (identity 2·x6 + x7 ≥ 384 given Σ_pairs d ≤ 3,584);
  annealing collapsed to all-even codes (x7 = 0). Best verified F′
  code: S6 = 524 (x6 = 262, x7 = 0). Needs construction, not annealing.

Metrics, families and guarantees G1–G3 are exactly as frozen in
P10-spec §1–§4 (S6 = ordered distance-6 pairs; S6full the guard;
F = constant weight 7 + mirror law; F′ = mirror law only). Decoder-side
moves remain excluded by P10-spec §3's proof.

## 1. Prespecified analysis for Arm A (stated before searching)

P10's Bessel step bounded B's squared projections onto U_A^⊥ (dim 4 in
R^12) by 4. That step did not use that **every orbit sign vector is
balanced** (a 6-subset of the 12 high bits ⇒ the sign vector is
orthogonal to the all-ones vector 𝟙). All 16 sign vectors therefore lie
in V = 𝟙^⊥, dim 11; U_A ⊂ V has dim 8 (split 8/8), so the complement of
U_A **inside V** has dim **3**, and Bessel over that 3-dimensional
space gives, with badcross as in P10 §3,

  8 = badcross/9 + Σ‖proj_{U_A^⊥∩V} u‖² ≤ badcross/9 + 3,

i.e. **badcross ≥ 45 for split 8/8**. The same computation for a split
a/(16−a) gives badcross ≥ 45 for *every* split (project the larger
group onto the smaller group's span: (16−a) ≤ badcross/9 + (11−a)).
Combined with S6 = 8·[C(a,2) + C(16−a,2)] + 4·badcross (P10 §3,
machine-checked pre-spec on V14: a=8, badcross 56 → 672 ✓; F
challenger: a=8, badcross 48 → 640 ✓):

  **Claim A0 (to be machine-checked in §4): S6 ≥ 628 for every C ∈ F,**
  with equality only possible at split 8/8, badcross = 45, and Bessel
  saturated on all three complement dimensions. Splits 7/9 give
  S6 ≥ 636; 6/10 give S6 ≥ 660.

If Claim A0 verifies, the F gap becomes **[628, 640]** and beating the
Round-2 challenger requires badcross ≤ 47 at split 8/8, or badcross
= 45 at split 7/9 (S6 = 636).

## 2. Arm A search method (prespecified)

The F problem in orbit form (P10 §3): choose 16 complementary pairs of
6-subsets of a 12-set, split a/(16−a) into the two low-bit pattern
groups; within-group pairs must satisfy |S∩T| = 3 exactly; a cross pair
is *bad* iff |S∩T| ≠ 3 (then |S∩T| ∈ {2,4}); S6 is the formula above.

- **Exact B-side completion.** Fix a group A (a pairwise-|∩|=3 set of
  6-subsets, as sign vectors an orthonormal set in V). A B-candidate is
  a 6-subset orbit whose sign vector has inner product in {0, ±4}
  against **every** A vector (feasibility), with cost = number of
  nonzero inner products (its badness). B must be a pairwise-orthogonal
  set of candidates of the required size minimising total cost. This
  is solved **exactly** by branch-and-bound (min-cost orthonormal
  clique), not annealing.
- **A-side sources, in order:** (1) the 11 balanced rows of the Paley
  Hadamard matrix of order 12 — all C(11,8) = 165 choices of A for
  split 8/8, and C(11,7) = 330 choices for split 7/9 (B of size 9);
  (2) the A groups of V14 and of the Round-2 F challenger; (3) random
  pairwise-orthogonal 8-sets drawn by exact backtracking (seeded,
  count prespecified at 200) as a control on Hadamard bias.
- Any candidate code assembled is labelled per P10-spec §4 and put
  through §4 verification in full. **No number from the search itself
  is reported; only §4-verified numbers are.**

## 3. Prespecified analysis for Arm B (stated before searching)

Write a word as (low, high): low = bits {0,1} (fixed by φ), high =
bits 2..13. An F′ code is 16 φ-orbits (ℓ, S), ℓ ∈ {00,01,10,11},
S ⊆ [12]; the orbit mate is (ℓ, S^c). For two orbits, with
d_L = d(ℓ,ℓ′) and d_H = |S Δ T|, the four word distances are
{d_L + d_H, d_L + d_H, d_L + 12 − d_H, d_L + 12 − d_H}. d_min ≥ 6 then
forces, case by case (all machine-checked in §4):

- **Same pattern (d_L = 0):** d_H = 6 exactly; all four word pairs sit
  at distance 6. Each same-pattern orbit pair contributes **4 to x6**.
- **Parity:** d_H ≡ |S| + |T| (mod 2). Same-pattern feasibility (d_H
  even) forces **all high parts within one pattern group to share one
  size-parity**; parities are per-pattern constants p00, p01, p10, p11.
- **Cycle pairs (d_L = 1:** 00–01, 00–10, 01–11, 10–11**):** feasibility
  needs d_H ∈ [5,7]. Same parity ⇒ d_H = 6 forced ⇒ all four word
  pairs at distance 7 (**+4 to x7**, 0 to x6). Mixed parity ⇒ d_H ∈
  {5,7} ⇒ exactly two word pairs at distance 6 (**+2 to x6**, 0 to x7).
- **Diagonal pairs (d_L = 2:** 00–11, 01–10**):** feasibility needs
  d_H ∈ [4,8]. Same parity ⇒ d_H ∈ {4,6,8} (d_H = 6 clean; 4 or 8 ⇒
  +2 to x6). Mixed parity ⇒ d_H ∈ {5,7} ⇒ two word pairs at distance
  7 (+2 to x7, 0 to x6).

**Claim B0 (to be machine-checked in §4): every F′ code has
x6 ≥ 144, i.e. S6 ≥ 288 — the crown is unreachable in F′.**
Proof skeleton (full proof in P12.md): x6 ≥ 4·Σ C(n_ℓ,2) +
2·(mixed cycle orbit pairs). If the four parities are not all equal,
an even number ≥ 2 of cycle edges are mixed; minimising
4·ΣC(n_ℓ,2) + 2·Σ_{mixed edges} n_a·n_b over all splits
(n00,n01,n10,n11) of 16 and all parity assignments is a finite check
(prespecified: exhaustive enumeration, reported in P12.md) and yields
≥ 144. If all parities are equal, every same-pattern and cycle pair
has d_H = 6, i.e. the 16 high sign vectors (±1 vectors on 12 bits) are
pairwise orthogonal except possibly across the diagonal pattern pairs;
their normalised Gram matrix Ĝ (diag 1, off-diag in {0, ±1/3},
nonzeros only on diagonal pairs) is PSD of rank ≤ 12 with trace 16,
so Σλ² ≥ 256/12 while Σλ² = 16 + 2N/9 with N the number of
non-orthogonal diagonal orbit pairs — forcing **N ≥ 24**, hence
x6 ≥ 96 + 2·24 = 144 (and splits with fewer than 24 diagonal orbit
pairs are infeasible outright under uniform parity).

**Claim B1 (the pair-count question, kept separate):** x7 in F′ is
4·(same-parity cycle orbit pairs) + 2·(mixed-parity diagonal orbit
pairs). Under uniform parity with pattern split (4,4,4,4) this allows
x7 up to 256 — the crown's pair count is *not* ruled out by Claim B0;
only the crown itself is (any such code still has x6 ≥ 144). Arm B
therefore also attempts the **construction**: 16 orbits, 4 per
pattern, all high parts of one size-parity (mixed sizes allowed),
same-pattern and cycle pairs at d_H = 6 exactly, diagonal pairs at
d_H ∈ {4,6,8} — by exact backtracking/CSP over even-size (and,
separately, odd-size) subsets of [12], sizes in {4,6,8} (resp.
{3,5,7,9,11} filtered by pairwise compatibility), not annealing. A
success has x7 = 256 by construction and is verified in full (§4),
its S6 printed beside it. A failure is reported with the search's
exact scope; combined with Claim B0 the F′ outcome is then: crown
proven impossible, pair-count construction open-with-scope or solved.

**Amendment (25 Dec 2026, after the §4 bound checks were first run,
before any search):** the mixed-parity step of Claim B0's proof
skeleton above — pure counting — is **insufficient as stated**: the
prespecified enumeration found split (1,5,5,5) with parities
(odd, even, even, even) up to relabelling, where counting alone gives
140 < 144. The completed proof adds the rank constraint in the mixed
case too, with the correct weights: a non-orthogonal orbit pair with
d_H ∈ {4,8} contributes (1/9) to ‖Ĝ‖²_F, but a pair with
d_H ∈ {5,7} contributes only (1/36) (inner products ±4 vs ±2). With
C_m = mixed-parity cycle orbit pairs, D_b = same-parity diagonal orbit
pairs with d_H ≠ 6, M = mixed-parity diagonal orbit pairs, the Gram
constraint reads 4·D_b + C_m + M ≥ 96, and since
x6 = 4·ΣC(n_ℓ,2) + 2·C_m + 2·D_b, an LP step gives
**x6 ≥ 4·ΣC(n_ℓ,2) + max(0, (96 − M)/2)** for every (split, parities),
alongside the counting bound x6 ≥ 4·ΣC(n_ℓ,2) + 2·C_m. Claim B0 then
rests on the finite enumeration of **max(counting, rank-combined)**
over all splits and parity assignments — which is what §4's checker
now runs. The uniform-parity case is subsumed (M = 0 recovers
D_b ≥ 24). No win criterion changes.

## 4. Verification protocol (mandatory, both arms)

Identical in spirit to P10-spec §8, executed by `src/p12_verify.py`:

1. The verifier is an **independent implementation** written for this
   round (explicit per-pattern nearest-codeword decode, no LUT, no
   code shared with the search). It must first validate itself on the
   references: **V14 → S6 672, S6full 34,720; RM14 → S6 224,
   S6full 20,832**, and reproduce both Round-2 challengers' full
   scoreboards (F: 640 / 34,944; F′: 524 / 35,756, x7 = 0).
2. Every named candidate: structural checks (32 distinct words;
   weights; φ-pairing W(31−r) = φ(W(r)); d_min over all 496 pairs),
   exhaustive 1/2/3-flip sweeps (G1–G3) and both six-flip counts via
   the independent implementation **and** via the P2 harness path
   (`build_recovery_lut` / `sweep_codebook` / `six_flip_silent`).
   The two paths must agree on every count.
3. The analysis claims (A0's formula and Bessel step; B0's case table,
   parity constancy, finite enumeration, rank step) are machine-checked
   in `src/p12_bound.py` on V14, both Round-2 challengers and RM14
   (including RM14 ∉ F′), and the enumeration is run exhaustively, not
   sampled.
4. Full word lists of any new challenger are printed in P12.md.

## 5. Frozen win criteria

- **A1 — Floor raised.** Claim A0 (or stronger) verified: the F floor
  stands above 592 in writing, with the proof machine-checked.
- **A2 — Gap narrowed from above.** A §4-verified F code with
  S6 < 640 (badcross ≤ 47 at 8/8, or = 45 at 7/9).
- **A3 — Gap closed.** Verified F code meeting the verified floor
  (e.g. S6 = 628 at badcross 45 if A0 stands): the F optimum is known.
- **B1 — F′ crown settled.** Claim B0 verified: no F′ code can take
  the crown (S6 ≥ 288 for all of F′), proof machine-checked.
- **B2 — Pair count constructed.** A §4-verified F′ code with
  x7 ≥ 162 (x7 = 256 if the §3 construction succeeds), G1–G3 holding,
  S6 and S6full printed beside it whatever they are.
- **B3 — Honest remainder.** Whatever is not achieved is reported with
  its exact search scope (A-side sources × B-completions for Arm A;
  CSP space and node counts for Arm B), as searched-not-found —
  never dressed as impossibility.

Challengers are challengers, not replacements (P10-spec §7): V14
stays as published; Brady's repos untouched.

## 6. What would change my mind

- An F code with badcross ≤ 44 at any split refutes Claim A0's proof;
  the §4 checks recompute badcross from the words themselves, so any
  candidate the search emits stress-tests A0 directly.
- An F′ code with x6 ≤ 143 refutes Claim B0; likewise, B0's structural
  facts are re-derived from the words of every code the round touches
  (both challengers, RM14), so the framework is falsifiable at every
  step.
