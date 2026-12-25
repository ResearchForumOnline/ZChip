# P10-spec — Evolution Round 2, coding-theory lane: the six-flip crown

Prespecified 25 Dec 2026, BEFORE any search was run. Companion results file:
`P10.md` (written after the search, against the criteria frozen here).
Protocol lineage: DESIGN.md P2 (frozen), `results/P2.md`, `results/VERIFY.md`,
`EVOLUTION.md` Round 2 targets. Brady's repos are read-only throughout; any
variant lives in `~/workspace/zchip/zchip/`, never in his tree.

## 1. The crown and the metric

The open crown (EVOLUTION.md §2): at exactly six bit flips, RM14 produces
**224** silently-wrong decodes of 96,096 patterns; Brady's V14 produces
**672**. V14 is perfect at ≤2 flips (100% recovered, 0 silent) and 0-silent
at 3 flips; RM14 ties it on every ≤3-flip metric. The six-flip axis is the
one axis where V14 is the challenger.

**Primary metric (the crown metric — P2's own definition).** For a codebook
C of 32 words in {0,1}^14,

  S6(C) = #{ (w, mask) : w ∈ C, |mask| = 6, w ⊕ mask ∈ C, w ⊕ mask ≠ w }
        = number of **ordered pairs** (w, w′) ∈ C² with d(w, w′) = 6.

This is exactly `six_flip_silent()` in `src/p2_fault_recovery.py`: damage
that lands exactly on another valid word. Total patterns: 32 × C(14,6) =
96,096. Reference values, re-verified by this lane on 25 Dec 2026 from
`ZMath-Code/data/vocabulary.csv` (read-only), by two independent methods
(P2's harness function and direct pair counting — identical results):
**S6(V14) = 672, S6(RM14) = 224.**

**Guard metric (reported, not the crown).** S6full(C) = silently-wrong
count at 6 flips under full `recover14` semantics (unique codeword within
distance ≤ 2 → its payload; else reject), swept exhaustively over all
96,096 patterns. Reference values (this lane, 25 Dec 2026):
**S6full(V14) = 34,720; S6full(RM14) = 20,832.** A candidate that wins the
crown metric while losing the guard metric to the champion it displaces
has gamed the metric, not beaten the code; the guard criteria in §5 exist
for exactly that reason.

## 2. The guarantees that must hold (frozen)

Any candidate codebook C (32 words, 14 bits per value) must satisfy, by
exhaustive verification (not sampling):

- **G1.** 1 flip: 448/448 recovered, 0 rejected, 0 silently wrong.
- **G2.** 2 flips: 2,912/2,912 recovered, 0 rejected, 0 silently wrong.
- **G3.** 3 flips: 0 silently wrong (recovery may be 0, as with V14/RM14).

G1–G3 together are equivalent to minimum Hamming distance ≥ 6 (proof:
G2's 100% recovery forces the radius-2 decoding balls to be disjoint,
d ≥ 5; G3 forces d ≥ 6, since a 3-flip pattern within distance ≤ 2 of a
wrong word exists iff some pair is at distance ≤ 5; d ≥ 6 conversely gives
G1–G3 under the §3 decoder). The search therefore treats **d_min ≥ 6** as
a hard constraint and §6 re-verifies G1–G3 exhaustively anyway.

## 3. Decoder-side improvements are excluded — by proof, not by choice

The decoder is forced by G1–G2. Let D be any decoder satisfying G1–G2.
Take any pattern y within distance ≤ 2 of a codeword w′. If w′ were the
transmitted word, y is a ≤2-flip pattern, so G1–G2 force D(y) = payload(w′).
Hence D must decode every pattern to the unique codeword within distance
≤ 2 when one exists (one always exists uniquely, by d_min ≥ 6) — D is
`recover14`'s rule on every pattern that matters, including every 6-flip
pattern. In particular:

- every exact landing (the crown metric) is silently wrong under **every**
  admissible decoder: the received word *is* a clean codeword;
- S6full is likewise a function of the codebook alone.

**Consequence:** list decoding, soft tie-breaking, and every other
decoder-side idea cannot move either six-flip metric by a single count
while G1–G2 hold. The search space is codebooks, full stop. (A decoder
that also rejects some radius-≤2 patterns would break G2; a decoder with
side information beyond the received word is outside the storage model
P2 froze.)

## 4. The families searched

φ denotes the mirror map φ(w) = w ⊕ 0x3FFC (Brady's mirror law:
W(31−r) = φ(W(r)); the mask fixes bits {0,1} and flips bits 2..13;
d(w, φ(w)) = 12 for every w, so mirror pairs never violate d_min and
never sit at distance 6).

- **Family F — the strict V14 family.** C ⊂ {0,1}^14 with: |C| = 32;
  every word of Hamming weight exactly **7** (constant weight — with the
  mirror law, one of the two features P2 names as V14's distinguishing
  marks, and the property that makes Hamming distance a function of
  intersection size alone, on which the direction-score geometry rests);
  C closed under φ (mirror law, as a set); d_min ≥ 6.
- **Family F′ — the mirror-only family.** As F, but the constant-weight
  condition is dropped: any 32 words, closed under φ, d_min ≥ 6.
  RM14 itself is **not** in F′ (verified: RM14 is not closed under
  XOR 0x3FFC — e.g. φ(0) = 0x3FFC has weight 12 and is not an RM14 word).
  An F′ winner takes the crown only by abandoning constant weight; that
  trade is Brady's call, and any F′ result is reported under that flag.

Payload assignment is **not** part of the search: every metric above is a
property of the word *set* (SYMBOLS.md's own test 2 confirms reassignment
permutes labels, not the distance distribution). A winning set is labelled
afterwards by any bijection payloads → words with payload 31−r assigned
the φ-image of payload r's word, which exists iff C is φ-closed. Scope
note: P10 optimises the fault-recovery axis only. A challenger's
direction-score (zinner/phasedot) geometry would differ from Brady's
published table; a challenger is a candidate for his consideration, not
a drop-in replacement for the geometry stack, and V14 itself is untouched
either way.

## 5. Prespecified structural fact (stated before the search)

For every C ∈ F: **S6(C) ≥ 448.** (Proof in P10.md; the counting identity
it rests on, Σ_pairs |w ∩ w′| = Σ_i C(r_i, 2), was machine-checked on V14
itself before this spec was frozen: V14 gives 1680 = 1680, mirror-pair
intersections all exactly 1, non-mirror histogram {2: 112, 3: 32, 4: 336}.)
Sanity: V14's 672 ≥ 448 ✓. **Corollary: no member of F can take the crown**
(448 > 224). Within F the best possible outcome is a provably optimal
challenger at 448; the search's job in F is to reach the floor or get as
close as the structure allows. No such floor is claimed for F′ in this
spec; F′ is settled by search, and a negative F′ search result is
evidence, not proof — it will be reported as such.

## 6. Search method (as prespecified)

- **F search.** Universe: the 924 φ-orbits of weight-7 words with exactly
  one 1 in bits {0,1} (462 orbits whose two words share integer bit0 = 1,
  bit1 = 0, and 462 whose words share bit0 = 0, bit1 = 1 — φ never touches
  bits {0,1}, so every orbit sits entirely in one of the two patterns).
  A candidate = 16 orbits.
  Objective: minimise the number of unordered word-pairs at intersection
  exactly 4 (= S6/2), with any pair at intersection ≥ 5 (d < 6) a hard
  violation. Method: greedy construction + simulated annealing with
  orbit-swap moves, multiple restarts, in two modes — free (any 16
  orbits) and balanced (8 orbits of each low-bit pattern, the degree
  pattern the §5 floor's equality case requires). Best state kept.
- **F′ search.** Universe: all 8,192 φ-orbits of {0,1}^14 (representative
  = the word with integer bit 0 equal to 0). Candidate = 16 orbits.
  Objective: minimise unordered word-pairs at distance exactly 6; any
  pair at distance ≤ 5 is a hard violation. Same annealing method,
  seeded from the best F solution and from random states.
- All search code is this lane's own (`src/p10_search.py`); pair
  interactions are integer popcounts, no shared code with the verifier.

## 7. Frozen win criteria

- **W1 — Crown taken.** A candidate in F or F′ with **S6 < 224** (S6 is
  always even, so S6 ≤ 222), holding G1–G3 under §8 verification, and
  passing the guard: S6full ≤ 20,832 (RM14's guard value) if the
  candidate is in F′; S6full ≤ 34,720 (V14's) if in F.
- **W2 — Provably optimal F challenger.** A candidate in F with
  **S6 = 448** (the §5 floor), holding G1–G3 under §8 verification.
  Reported as: the crown is unreachable inside the strict V14 family,
  and this is the best the family can ever do.
- **W3 — Gap narrowed.** Best verified candidate in F with
  448 < S6 < 672, or in F′ with 224 ≤ S6 < 672 (F′ at exactly 224 ties
  the crown, does not take it). Reported with the floor (F) or the
  search limits (F′) stated beside it.
- **W4 — Limit only.** If the search finds nothing below 672 in either
  family, the F floor proof stands as the round's result for F, and the
  F′ outcome is reported as a searched-not-found with its parameters.

Any candidate named under W1–W3 is a **challenger, not a replacement**:
V14 stays exactly as published in Brady's repos.

## 8. Verification protocol for any named candidate (mandatory)

1. Structural: 32 distinct words; weights (F: all 7); φ-closure with the
   pairing W(31−r) = φ(W(r)) under the §4 labelling; d_min computed
   exhaustively over all 496 pairs and equal to ≥ 6.
2. Exhaustive sweeps at 1, 2, 3 flips and both six-flip counts via the
   **P2 harness path** (`build_recovery_lut` / `sweep_codebook` /
   `six_flip_silent` from `src/p2_fault_recovery.py` — the path
   cross-validated against Brady's binary on V14 in P2).
3. The same numbers recomputed by an **independent implementation**
   written for this round (explicit nearest-codeword decode per damaged
   pattern; no LUT, no shared code — the VERIFY.md method). Both
   implementations must agree on every count.
4. The candidate's full word list (binary, in payload order under the §4
   labelling) is printed in P10.md so Brady can reproduce every number
   from the file alone.

## 9. What would change my mind

- A counterexample to the §5 floor (a member of F with S6 < 448) would
  refute the proof; the identity check in §5 is repeated on every
  candidate the search produces, so the search itself stress-tests the
  proof 16 orbits at a time.
- An F′ candidate under W1 would show the mirror law alone does not
  protect the crown — only constant weight does. That distinction is
  itself a result worth printing either way.
