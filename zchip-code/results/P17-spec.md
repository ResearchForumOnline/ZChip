# P17-spec — Evolution Round 4, coding-theory lane: spectrum-shaped search

Prespecified 25 Dec 2026, BEFORE any Round-4 search was run. Companion
results file: `P17.md`. Protocol lineage: `P10-spec.md` / `P10.md`
(Round 2), `P12-spec.md` (Round 3 — spec landed, `P12.md` still
pending at prespec time; Round-3 run artefacts in `runs/p12_*` are
inputs to this spec, see §2), `RESEARCH-SCAN-2.md` §(a) / shortlist #2
(Rosin RSDH arXiv:2603.00174; Echols seeded bit-swap tabu
arXiv:2608.13906; Lysenstøen MWIS decomposition arXiv:2607.19550).
Metrics, families and guarantees G1–G3 are exactly as frozen in
P10-spec §1–§4. Brady's repos are read-only throughout; any challenger
lives in `~/workspace/zchip/zchip/` only. Nothing is published.

## 1. The targets (unchanged from P10 §9)

Words are 14-bit ints; φ(w) = w ⊕ 0x3FFC; payload order
W(31−r) = φ(W(r)). S6 = ordered codeword pairs at distance exactly 6
(= 2·x6, of 96,096 six-flip patterns); S6full is the guard metric
(full-decoder six-flip silent count). RM14 holds the crown at
S6 = 224 from outside both mirror families.

- **Family F** (constant weight 7 + mirror law): 16 φ-orbits
  (p, S), p ∈ {0,1} the set low bit, S a 6-subset of the 12 high bits.
  Same-group orbit pairs are forced to |S∩T| = 3; a cross-group pair
  is *bad* iff |S∩T| ≠ 3 (then |S∩T| ∈ {2,4}); at split a/(16−a),
  S6 = 8·[C(a,2) + C(16−a,2)] + 4·badcross. Incumbent: **S6 = 640**
  (split 8/8, badcross 48). Proven floor (P10): badcross ≥ 36,
  S6 ≥ 592. Beating the incumbent at 8/8 needs badcross ≤ 47.
- **Family F′** (mirror law only): 16 φ-orbits (ℓ, S), ℓ ∈ {0,1,2,3}
  the low pattern, S ⊆ [12] of any size. For an orbit pair with
  d_L = d(ℓ,ℓ′) and d_H = |S Δ T|, the four word distances are
  {d_L + d_H (×2), d_L + 12 − d_H (×2)}; feasibility (d_min ≥ 6) is
  d_H ∈ [6−d_L, 6+d_L]. Incumbent: **S6 = 524, x7 = 0**. A crown
  needs x7 ≥ 162 (identity 2·x6 + x7 ≥ 384, P10 §4).

## 2. Round-3 state this round builds on (from `runs/p12_*`)

`P12.md` has not landed; the following is read from Round 3's run
artefacts, not from a Round-3 writeup, and is labelled as such
wherever P17.md cites it.

- **Arm A:** exact B-side completion (min-cost orthonormal clique)
  over all 165 Hadamard A-subsets at split 8/8 (cap: badcross ≤ 47),
  all 385 Hadamard subsets at 7/9 (cap 45), and 200 random A-sets
  (cap 47) found **no winner** (`p12_armA.json`: winners []). The
  verified exhibit `p12_cand_F_v14A48.json` shows V14's own A-group
  completes optimally at badcross 48 (S6 = 640, dual-verified in
  `p12_verify.json` / `p12_harness.json`). The bound run
  (`p12_bound.json`) machine-checked the split-floor table of
  P12-spec Claim A0 — **628 at split 8/8**, 636 at 7/9 — i.e. the
  floor argument of A0 was exercised on the references, but with
  P12.md pending the raised floor is cited in this round as
  *Round-3-claimed*, not as a landed result.
- **Arm B:** exact CSP backtracking over even sizes {4,6,8} hit its
  node caps unsolved (`p12_armB_even.json`, ~2M nodes per slot-0
  size; a longer run reached 20M nodes, `p12_armB_even2.log`).
  Min-conflicts over the same CSP (16 slots, 4 per pattern;
  same-pattern and cycle pairs at d_H = 6 exactly, diagonal pairs at
  d_H ∈ {4,6,8} — a solution has x7 = 256 by construction) reached
  **best_violations = 4** in both parities (even sizes {4,6,8}: 107
  restarts; odd sizes {5,7}: 93 restarts), incumbents recorded in
  `p12_armB_mc_even.json` / `p12_armB_mc_odd.json`. Not solved.

This round's machinery is genuinely distinct from both previous
rounds: P10 annealed an energy and searched feasibility-preservingly;
Round 3 fixed one side and completed the other *exactly*, and ran
binary-violation min-conflicts on the F′ CSP. Nothing yet has
(i) *greedily shaped the distance histogram* (RSDH), (ii) run a
*warm-started tabu that traverses infeasible states* over both F
groups jointly, or (iii) attacked the F′ CSP with a *spectrum-shaped
(quadratic) energy* warm-started from Round 3's 4-violation
incumbents. Those are this round's three mechanisms.

## 3. Arm A — family F at distance 6

Split is fixed at 8/8 for all Arm-A search (the only split whose
frozen floor, 628, lies below the incumbent; 7/9's floor is 636 and
its completion cap was already exhausted by Round 3).

**A-i. RSDH greedy (Rosin).** Build the code orbit by orbit, groups
grown balanced (place into the currently smaller group; ties random).
Candidate = an unused 6-subset S for the current group g. Feasibility
filter: |S∩T| = 3 against every placed same-group orbit;
|S∩T| ∈ {2,3,4} against every placed cross-group orbit. Score:

  score(S, g) = Σ_{placed cross T} w_{|S∩T|} + Σ_{i ∈ S} ρ_i,

where the histogram weights are **re-drawn per restart**:
w_3 = +u1, w_2 = w_4 = −u2 with u1 ~ U(0.5, 2.5), u2 ~ U(0, 2.5), and
ρ_i ~ U(−0.3, 0.3) per high-bit position i (a random positional
tilt, redrawn per restart). The weight mass sits on cross-intersection
3 — the intersection that produces distance 8 cross pairs and hence
drives badcross, the pair-level driver of S6. Choose the argmax;
ties (within 1e-9) broken uniformly at random. A restart that cannot
place all 16 orbits is recorded as failed with its partial size.
**Budget: 2,000 restarts** (scan prespec floor was ≥200).

**A-ii. Seeded bit-swap tabu (Echols).** Seeds: the P10 F challenger
(640), the Round-3 exhibit (640), V14 (672), and the three best
distinct RSDH codes. State: 16 orbits at split 8/8. Energy
E = badcross + 12·violations, where violations counts orbit pairs
that break feasibility (same-group |∩| ≠ 3, or cross |∩| ∉ {2,3,4});
feasible states have E = badcross. Neighbourhood of a chosen orbit o
(chosen uniformly among orbits involved in a bad or violating pair,
else uniformly at random): (a) all 36 single-element swaps of o's
subset (one element out, one in — mirror-pair-preserving by
construction, since the orbit is the unit); (b) all 8 paired group
flips (o and one opposite-group orbit exchange groups, split
preserved). Move to the best non-tabu neighbour; tabu forbids
re-introducing a swapped-out element into the same orbit for a tenure
τ ~ U(7, 14) steps; aspiration overrides tabu when the move reaches a
new global-best feasible E. Kick: after 20,000 steps without a new
best feasible code, replace 2 uniformly random orbits with uniformly
random subsets (accepted unconditionally). **Budget: 150,000 steps
per seed, wall-clock cap 360 s for the arm.**

**A-iii. MWIS heavy arm (Lysenstøen) — only if A-i + A-ii stall at
640.** Fix one group of the incumbent (8 orbits); enumerate the full
cross-compatible pool for the other group (subsets with |∩| ∈ {2,3,4}
against all 8 fixed orbits; cost = number of fixed orbits met at
|∩| ≠ 3); select 8 pool members, pairwise |∩| = 3, of minimum total
cost, exactly, as an ILP (binary variables; one constraint per
incompatible pool pair; HiGHS via `scipy.optimize.milp`, time limit
240 s per side). Run for both fixed sides of the incumbent. (Round 3
did this exact completion for V14's A-group and for Hadamard/random
A-groups; the incumbent challenger's own groups were not among its
A-sources, so this is not a repeat.) If the ILP optimum for a fixed
side equals 48, that is an exact local-optimality statement about
that side, reported as such.

**A-iv. Exchange-exclusion fallback — if no verified code beats
640.** For the final incumbent, exhaustively check (exactly, via the
intersection matrix) every group-preserving 1-orbit replacement
(16 slots × 923 alternative subsets) and every group-preserving
2-orbit replacement (120 slot pairs × all subset pairs, feasibility
and badcross recomputed exactly): if no replacement or exchange
improves badcross, the incumbent carries a **≤2-exchange local-
optimality certificate**, printed as the arm's outcome (the
Lysenstøen certification move: the number does not move, its status
does). If an improving exchange is found instead, it is a better
code — verified under §5 and reported as the win.

**Amendment (25 Dec 2026, after A-i was first run, before A-ii):
A-i(b) — RSDH with bounded backtracking.** A-i as specified above
was run first, exactly as written: the pure greedy stalled at
11–13 placed orbits in effectively every restart (194/200 sampled
restarts stalled at exactly 11) — the same-group |∩| = 3 constraint
is rigid enough that score-ordered greedy paints itself into a
corner, the F-analogue of the rigidity P10 found in feasible states.
A-i's stall distribution is recorded in P17.md as A-i's outcome.
To keep the arm's histogram-shaped scoring in play, A-i(b) keeps
the identical per-restart weight draw and candidate scoring, but
places orbits by depth-first search in score order (near-ties
shuffled), backtracking on dead ends with a node cap of 2,000 per
restart and 300 restarts. Win criteria below are unchanged; A-i(b)
codes are labelled as such wherever reported.

**Arm-A win criteria (frozen):** a §5-verified F code with
S6 < 640 (gap narrowed from above); or the floor raised above 592
by a machine-checked argument produced in this round (none is
planned — the floor is Round 3's open claim); or, failing both, the
A-iv certificate with the exact search scope of A-i/A-ii/A-iii
printed. S6full is reported for every candidate (guard metric, as
P10 established: winning S6 while losing S6full makes a challenger,
not a champion).

## 4. Arm B — family F′ at distance 7

CSP form (as Round 3): 16 slots, slot i has pattern ℓ = i div 4
(4 slots per pattern). Pair types by d_L: same-pattern (0) and cycle
(1) pairs are **need6** (d_H must equal 6); diagonal pairs (2) are
**midok** (d_H ∈ {4,6,8}). A 0-violation assignment is automatically
a valid F′ code (distinct orbits, d_min ≥ 6) with **x7 = 256** by
construction and x6 = 96 + 2·#{diagonal pairs at d_H ∈ {4,8}}.

**B-i. Spectrum-shaped tabu, warm-started (both parities).**
Energy, shaped by the distance histogram rather than binary
violation counts:

  E = Σ_{need6 pairs} (d_H − 6)²
    + Σ_{diag pairs} pen(d_H)² − 0.05·#{diag pairs at d_H = 6},

pen(d) = 0 for d ∈ {4,6,8}, else the distance from d to [4,8].
The quadratic terms give the search a gradient Round 3's binary
min-conflicts did not have; the small diagonal shaping term (max
total 1.6, below the minimum violation penalty 1 per pair — it can
only break ties among equal-violation states) steers near-feasible
states toward d_H = 6 on diagonal pairs, i.e. toward lower x6 among
solutions. Violation count (binary, Round-3 definition) is tracked
separately; a solution is violations = 0, full stop.
Moves: pick a uniformly random *violated* slot (a slot in ≥1
violated pair); evaluate every pool value for that slot by exact ΔE
(full d_H matrix held in memory, as Round 3); move to a uniformly
random value among the best 3 by ΔE that is not tabu (tabu: the
(slot, value) pair for tenure τ ~ U(8, 15); aspiration: a tabu move
that reaches violations = 0 is always allowed). Kick after 3,000
steps without a new best-violation state: reassign 3 uniformly random
slots uniformly at random. Warm starts: Round 3's recorded
best_assign for each parity (pool indexing reproduced exactly —
pool = ascending masks of the given sizes — and the seed's violation
count must recompute to 4 before the search starts, else the seed
is discarded and the fact printed). Cold restarts interleave while
budget remains. **Pools:** even sizes {4,6,8} (Round-3 scope);
odd sizes {5,7} (Round-3 scope); plus one extension pool, odd sizes
{3,5,7,9,11}, cold-started (a superset of Round 3's odd scope —
labelled an extension wherever reported). **Budgets (wall clock):**
even 240 s, odd {5,7} 240 s, odd-extended 180 s.

**B-ii. RSDH greedy, strict mode.** Slots placed in a uniformly
random order. For each slot, score every pool value by
Σ_{placed slots} W_type(d_H), weights re-drawn per restart:
need6 — W(6) = +u, W(d) = −|d−6|·v for d ≠ 6 (u ~ U(1,3),
v ~ U(0.3,1)); diagonal — W(6) = +u, W(4) = W(8) = +0.5u,
W(d) = −dist(d,[4,8])·v for d outside [4,8]. **Strict:** only
values keeping every placed pair satisfied (need6 at exactly 6,
diagonal in {4,6,8}) are eligible; if none exists the restart
fails at that slot (partial size recorded). Argmax, ties random.
**Budget: 300 restarts per parity pool** (even, odd {5,7},
odd-extended), inside the B-i wall-clock budgets' remainder — if
B-i solves its pool first, B-ii for that pool is skipped and the
fact printed.

**Arm-B win criteria (frozen):** a §5-verified F′ code with
x7 ≥ 162 (full construction: x7 = 256) holding G1–G3 — the
obstruction is cracked as a construction, whatever its S6 (printed
beside it; P12-spec Claim B0, if it stands, bounds its S6 ≥ 288,
and that tension is reported, not smoothed over). Partial credit,
printed as such: a §5-verified F′ code with x7 > 0 and S6 < 524
(beats the incumbent on S6 while holding distance-7 pairs the
incumbent does not have). Failing both: the best violation count
reached per pool with exact scope (restarts, steps, budgets), as
searched-not-found — and the obstruction statement sharpened by
whatever the shaped search's behaviour adds (e.g. whether the
4-violation plateau is spectrum-shaped: which pair types carry the
residual violations).

## 5. Verification standard (mandatory, both arms)

Identical in discipline to P10-spec §8 / P12-spec §4:

1. **Two independent implementations.** (1) `src/p17_verify.py`,
   written fresh for this round: explicit word-level checks —
   32 distinct words, weights, φ-pairing W(31−r) = φ(W(r)) and
   φ-closure, d_min over all 496 pairs, distance histogram, x6/x7,
   exhaustive 1/2/3-flip sweeps and both six-flip counts by direct
   nearest-codeword decode of every flip pattern (no LUT, no code
   shared with the search or with p10/p12 verifiers). (2) The P2
   harness path (`build_recovery_lut` / `sweep_codebook` /
   `six_flip_silent`), the path cross-validated against Brady's
   binary in P2. The two must agree on **every** count before a
   number is reported.
2. **Self-validation first.** Both implementations must reproduce,
   exactly: V14 → S6 672, S6full 34,720; RM14 → S6 224,
   S6full 20,832; F challenger → 640 / 34,944; F′ challenger →
   S6 524, S6full 35,756, x7 = 0; and the Round-3 exhibit →
   640 / 34,944. Any disagreement stops the round until resolved.
3. **No number from a search is reported.** Only §5-verified numbers
   appear in P17.md. Full word lists of any new challenger are
   printed in P17.md and saved as `runs/p17_cand_*.json`.

## 6. Budgets, machine, honesty

This VM is shared (other lanes running). Every search logs the
1-minute load average at start and end; total Round-4 wall clock is
capped at ~45 minutes of search. Loads above ~6 halve the remaining
budgets rather than extend them. Challengers are challengers, not
replacements: V14 stays as published; Brady's repos untouched;
nothing published. Whatever is not achieved is reported with its
exact scope as searched-not-found — never dressed as impossibility,
and never silently dropped.
