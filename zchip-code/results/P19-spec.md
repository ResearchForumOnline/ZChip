# P19-spec — Evolution Round 5, Arm F′: the fourth attempt on the perfect mirror-law code

Prespecified 25 Dec 2026, BEFORE any Round-5 search was run.
Commissioned personally by Brady (25 Dec 2026: "do 4th attempt go
large push past your training data extreme intelligence max
everything"). Companion results file: `P19.md`. Protocol lineage:
`P10-spec.md` / `P10.md` (Round 2), `P12-spec.md` / `P12.md`
(Round 3), `P17-spec.md` / `P17.md` (Round 4), `EVOLUTION.md`
(attempts ledger: this is distinct attempt **4** on the F′
construction target). Brady's repos are read-only throughout;
everything lives in `~/workspace/zchip/zchip/` only.

## 0. What this round is — and is not

The question is a pure **existence** question. P12 proved (Claim B0,
machine-checked) that every F′ code has x6 ≥ 144, hence S6 ≥ 288 >
224: **no F′ code can ever take RM14's six-flip crown, and nothing
in this round can change that.** The prize here is the object
itself: a *perfect* mirror-law code — 16 φ-orbits whose 120 mutual
orbit-pair relations realise the maximal distance-7 count
x7 = 256. If it exists, it is a design-theoretic object that three
rounds of search failed to find; if it provably does not exist,
that is a theorem. A construction is a theorem; a proof of
non-existence is a theorem; another stall is a scope statement.
All three outcomes are prespecified in §5 and all three are
reportable results. Another local search is **not** a distinct
attempt in spirit (P17 §5) and is excluded by the commission: this
round uses genuinely global methods only (§4).

## 1. The CSP, restated exactly (this file stands alone)

Words are 14-bit integers; the mirror law is φ(w) = w ⊕ 0x3FFC.
An F′ code is 32 words in 16 φ-orbits. An orbit is a pair
(ℓ, S): ℓ ∈ {00, 01, 10, 11} is the low pattern (word bits 0–1,
fixed by φ) and S ⊆ [12] is the high part (word bits 2–13); the
orbit's two words are (ℓ, S) and (ℓ, Sᶜ). The **split is
(4, 4, 4, 4)**: four orbits per pattern. (Other splits can attain
the same pair count arithmetically — x7 = 4·(n₀+n₃)(n₁+n₂) under
uniform parity — and are out of this round's scope; the rounds'
target has always been (4,4,4,4), P12-spec §3 Claim B1.)

For two orbits (ℓ, S), (ℓ′, T) write d_L = popcount(ℓ ⊕ ℓ′) ∈
{0, 1, 2} and d_H = |S △ T|. The four word distances between the
orbits are {d_L + d_H, d_L + d_H, d_L + 12 − d_H, d_L + 12 − d_H}.
Feasibility (d_min ≥ 6 over all 496 word pairs) plus the x7 = 256
target force, relation by relation (P12-spec §3, machine-checked
there and re-derived by every round since):

- **Same pattern (d_L = 0), 24 orbit pairs:** d_H = 6 exactly.
- **Cycle pairs (d_L = 1: 00–01, 00–10, 01–11, 10–11),
  64 orbit pairs:** d_H = 6 exactly.
- **Diagonal pairs (d_L = 2: 00–11, 01–10), 32 orbit pairs:**
  d_H ∈ {4, 6, 8}.

The 88 pairs at d_H = 6 are the **need6 web**; a solution of this
system has x7 = 256 by construction (each cycle pair contributes
4 word pairs at distance exactly 7; same-pattern pairs contribute
4 at distance 6; diagonal pairs contribute 0 to x7).

**Parity.** d_H ≡ |S| + |T| (mod 2). Same-pattern feasibility
forces one size-parity per pattern group. The target forces more:
x7 = 4·(same-parity cycle orbit pairs) + 2·(mixed-parity diagonal
orbit pairs), and enumerating the parity assignments on the
4-cycle of patterns caps x7 at 256 (uniform parity), 192 (two
adjacent patterns flipped), 160 (one flipped) or 0 (checkerboard).
**x7 = 256 therefore requires uniform size-parity across all 16
high parts**, and the construction splits into two independent
cases: **all |S| even**, or **all |S| odd**. (Mixed sizes within
the parity are required in the even case: P12 §B.2 proves the
all-balanced subcase |S| = 6 ∀S impossible by the rank-11 bound,
and proves no construction saturates 11 Hadamard-row high parts.
Both dead routes are excluded from seeding, §4 M3.)

**Pools — complete parity pools (a stated scope extension).**
Rounds 3–4 searched truncated pools (even sizes {4,6,8}; odd
{5,7}, extended in Round 4 to {3,5,7,9,11}). This round searches
the **complete** parity classes: every S ⊆ [12] with |S| even
(2,048 subsets) resp. |S| odd (2,048 subsets). Every constraint
above is invariant under S → Sᶜ, so the CSP is formulated on
**orbits**: one representative per complementary pair, chosen as
the member with |S| ≤ 6 (size-6 ties broken by the smaller mask).
Orbit counts by representative size:

- even: |S| ∈ {0, 2, 4, 6} → {1, 66, 495, 462} orbits (1,024 total);
- odd: |S| ∈ {1, 3, 5} → {12, 220, 792} orbits (1,024 total).

**Sign-vector form.** With v(S) ∈ {±1}¹² the sign vector of S,
d_H = (12 − v·w)/2. Pair classes on orbits (complement-invariant,
hence well-defined): **ORTH** if v·w = 0 (d_H = 6); **MID** if
|v·w| = 4 (d_H ∈ {4, 8}); **FORBIDDEN** otherwise. The CSP is:
assign the 16 slots (4 per pattern) distinct orbits such that
every same-pattern and cycle pair is ORTH and every diagonal pair
is ORTH or MID.

## 2. What three attempts established (inputs, not re-argued)

- Round 2 (P10): annealing collapsed to all-even-distance codes
  (x7 = 0); the identity 2·x6 + x7 ≥ 384 isolated the target.
- Round 3 (P12): Claim B0 proven (crown impossible in F′ — §0).
  Construction attacked by exact CSP (≈22M nodes over slot-0 size
  branches, truncated even pool; space not exhausted), min-conflicts
  (≈826k steps; best residual **4 violated pairs of 120** in both
  parities, residuals extremal: d_H ∈ {0, 12}), and MC-seeded exact
  completion (both seeds' fixed 8-slot halves *provably*
  incompletable; freeing whole pattern groups hit a 20M-node cap).
- Round 4 (P17): spectrum-shaped tabu + strict RSDH plateaued at
  **exactly 4 violations in all three pools** (even {4,6,8}, odd
  {5,7}, odd-extended {3,5,7,9,11}); residuals concentrated on the
  need6 web (even 3/4, odd 4/4, extended 2/2). The 4-violation
  plateau is invariant across three search dynamics and pool
  extension — a property of the plateau, **not** an impossibility
  proof. CSP satisfiability remains open.

## 3. Frozen success criteria

- **C1 — Construction.** A full assignment satisfying §1 exactly,
  verified per §6: existence is settled (positively). Its S6 and
  S6full are printed beside it whatever they are (B0 bounds
  S6 ∈ [288, 640] for any solution).
- **C2 — Non-existence.** The exact methods of §4 jointly exhaust
  both parity cases over the complete pools under the stated
  symmetry breaking (every branch closed UNSAT by a complete
  solver, none merely budget-stopped), or an analytic proof is
  found and machine-checked: existence is settled (negatively).
- **C3 — Honest remainder.** Anything short of C1/C2 is reported
  as searched-not-found with exact scope: branches closed, nodes,
  solver outcomes per branch, budgets consumed. No UNSAT language
  beyond what was actually exhausted.

## 4. Methods (prespecified; global methods only)

- **M1 — Whole-CSP CP-SAT (OR-Tools), exact-cover style.**
  Variables x[o][g] ∈ {0,1} (orbit o in pattern group g), each
  orbit used at most once, each group exactly 4; for every orbit
  pair and every group-pair relation the pair class forbids, the
  corresponding co-assignment is excluded. Symmetry breaking:
  (i) the full S₁₂ coordinate symmetry is broken by fixing the
  first orbit to the canonical representative of its size class,
  branching over size classes (even {0,2,4,6}, odd {1,3,5}) as
  separate solves; (ii) pattern labels are fixed up to the dihedral
  group of the 4-cycle (the fixed first orbit sits in group 00;
  the second orbit's group is restricted to one representative
  per dihedral orbit of group-pairs). Each branch solve is
  checkpointed (solver log + status to `runs/`). Budgets: ≤ 1,800 s
  wall per parity case across its branches, 2 solver workers.
- **M2 — Half-code decomposition (custom exact search).**
  Split the patterns into the two diagonal blocks
  A = {00, 11} and B = {01, 10}. Every A–B orbit pair is a cycle
  pair, hence must be ORTH: a solution is two **half-codes**
  (8 orbits each: two groups of 4, within-group pairs ORTH,
  cross-group pairs ORTH-or-MID) that are **completely
  cross-orthogonal**. Enumerate half-codes by bitset backtracking
  (orbits as Python-int bitsets over the compatibility classes);
  for each half-code compute its common-orthogonal neighbourhood
  and search it for a complementary half-code. Symmetry: the first
  half-code's first orbit is size-class-canonical as in M1.
  Budgets: ≤ 2×10⁸ nodes or 1,800 s per parity case, checkpointed
  counts to `runs/`.
- **M3 — Design-theoretic seeds + exact completion.** Seeds are
  built from structure, around the proven obstructions (never
  all-balanced, never 11-Hadamard-saturated):
  (i) partial Hadamard-row seeds: ≤ 8 slots filled from the 11
  balanced rows of the order-12 Hadamard matrix (and complements),
  spread across groups; (ii) incumbent-derived seeds: the
  non-violated slots of the Round-3/Round-4 4-violation incumbents
  held fixed in varying subsets (Round 3 proved the two specific
  8-slot fixed halves incompletable; this round varies *which*
  slots are fixed, including smaller fixed sets); (iii) Witt-design
  seeds: orbits whose high parts are blocks of the Steiner system
  S(5,6,12) (132 6-subsets) or their derived/residual structures,
  in the even case. Each seed is completed by CP-SAT (M1's model
  with the seed fixed); a seed closed UNSAT is a certified nogood
  for that fixed set and is recorded as such. Budget: ≤ 600 s per
  seed family per parity.
- **M4 — Obstruction mining.** From every 4-violation incumbent on
  disk (P12 even/odd; P17's three pools), extract the involved
  orbit sets and the residual need6 web; test joint extendability
  of small fixed sets (≤ 6 orbits drawn from the residual webs)
  by exact completion under M1/M2 with node caps; look for a
  minimal jointly-unsatisfiable core or a sharable necessary
  condition. Anything analytic is labelled **conjecture** unless
  machine-checked in full; conjectures are reported as direction,
  never as results.

**Stopping rules.** A construction found at any point stops all
search arms immediately and triggers §6 verification and the
write-up. Budgets above are hard caps per arm; every arm reports
branches closed vs budget-stopped separately (the C2/C3 line).

## 5. The three outcomes (frozen)

Exactly one of: **(O1)** a construction exists and is exhibited
(C1); **(O2)** non-existence is proven over the complete pools
(C2); **(O3)** the stated budgets are exhausted with the stated
scope closed and the remainder open (C3). The register
consequence follows the three-attempt rule: the F′ construction
row is retired **only** on O2 (a proof) or Brady's word — O1
closes it as solved, O3 leaves it open at four attempts.

## 6. Verification protocol (mandatory, before any claim)

Identical to P12-spec §4 / P17 §4, executed before any candidate
is believed:

1. Two independent implementations — `src/p17_verify.py` (full
   distance-matrix implementation) and the P2 harness path
   (`build_recovery_lut` / `sweep_codebook` / `six_flip_silent`) —
   must first re-validate on the five references (V14: S6 672,
   S6full 34,720; RM14: 224 / 20,832; F challenger: 640 / 34,944;
   F′ challenger: 524 / 35,756, x7 = 0; R3 exhibit: 640 / 34,944)
   with full agreement on every count.
2. Any claimed construction: structural checks (32 distinct words;
   φ-pairing W(31−r) = φ(W(r)); d_min over all 496 pairs; the full
   distance histogram, x6 and x7 recomputed from the words
   themselves), plus exhaustive 1/2/3-flip sweeps (G1–G3) via both
   paths, agreeing on every count. x7 must read exactly 256.
3. Full word list of any construction is printed in P19.md.

## 7. Discipline

Frozen criteria; amendments dated in this file only, before the
affected arm runs. Brady's repos untouched; nothing published.
Search plumbing (installs, crashes, restarts) is never recorded in
research files — only methods, budgets and verified outcomes are.
