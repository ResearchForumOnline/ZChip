# P14-spec — The ZChip algorithm, varied: a prespecified variation study

**Status: PRESPECIFIED 25 December 2026, before any P14 run.** Phase 1
(the algorithm and its knobs) is `~/workspace/zchip/ZCHIP-ALGO.md`.
This spec freezes the grid, the evaluation suite and the solid-win
criterion. Adaptations during the run are permitted only as dated
amendments appended to this file, never silently, and the frozen
criterion is scored as written regardless.

**Machine:** this VM (1.5 shared CPUs, 6 GiB RAM, AMD EPYC 9D25) —
shared with other lanes and a running sweep; load averages are
recorded with every timing cell.

## 0. Execution-path constraint (recorded before running)

This lane may not execute Brady's compiled `zmath` binary or the
harness code of his `ZMath-Code` repository (the repository content
failed an execution-risk check in this session; the prohibition is on
running it, and this lane honours it without exception). The grid
therefore runs on a measurement implementation written by this lane,
over this project's own data artefacts only:

- codebook tables: `runs/p10_cand_v14_reference.json`,
  `runs/p10_cand_F_challenger.json`, `runs/p10_cand_Fp_challenger.json`
  (P10's machine-readable copies);
- stored-form data: `runs/p3_payloads_u8.bin`,
  `runs/p3_scales_f32.bin`, `runs/p3b_sample_idx.npy` (P3/P3b outputs).

**Self-validation gate (runs first; failure voids the grid):** the
measurement implementation must reproduce, exactly, the frozen
reference counts before any variation is scored:

| Reference | Source | Required value |
|---|---|---|
| V14 weights / d_min / mirror law / W(3) | P2 | all 7 / 6 / holds / 4461 |
| V14 flips 1/2/3 (rec/rej/sil) | P2, VERIFY | 448/0/0 · 2912/0/0 · 0/11648/0 |
| V14 Quantumfied sub-check (31 signed payloads, 2 flips) | P2 | 2,821 / 2,821 |
| S6: V14 / F / F′ | P10 §1 | 672 / 640 / 524 |
| S6full: V14 / F / F′ | P10 §1 | 34,720 / 34,944 / 35,756 |
| F, F′ flips 1/2/3 | P10 §6 | identical ledgers to V14 |

If any reference disagrees, the grid does not run and the disagreement
is the P14 result. (The kernel-speed subset, §3, is labelled
semantics-level for the same reason: its arms are this lane's
implementations of the three kernel *forms* — scalar loop, vectorised
batch, compiled C — not Brady's binaries; P8's binary-level numbers
stand as the product evidence and are not re-claimed here.)

## 1. The grid

Knobs per ZCHIP-ALGO.md §10. $D$ = `recover14` is **fixed** (forced by
the guarantees, P10 §2 — stated here so the grid's silence about $D$
is a theorem, not an omission).

| Axis | Values |
|---|---|
| $C$ codebook | V14 stock · F-640 · F′-524 |
| $T$ tie policy (d* ≥ 4 only, §2) | $T_0$ reject-all · $T_1$ mirror-consistent |
| $A$ scale armour | on (P3b form) · off (P3 form, known-harm control) |
| $S$ scoring kernel (speed subset) | naive loop · vectorised batch · compiled C |
| $F$ funnel form (speed subset) | serial · par4 — *not re-run*: P8 §C already measured both forms of the identical transform on this machine (35.47/15.51 s serial; 26.20/12.28 s par4); re-running under today's higher load would measure the load, not the form. $F$ enters the verdict through P8's frozen numbers, cited, not re-measured. |

Full configuration count: 3 × 2 × 2 × 3 = **36 configurations**
($F$ carried as cited evidence). Each configuration is scored only on
the metrics its knobs can move (§3); metrics a knob cannot move are
computed once per relevant axis value, not once per cell.

**Stock configuration** (the champion every variation is scored
against): $C$ = V14, $T$ = $T_0$, $A$ = on, $S$ = zdot-form, $F$ = par4.

## 2. The tie policy $T_1$, defined exactly

$T$ may act only at $d^* \ge 4$. (At $d^* = 3$ it must not fire: the
frozen guarantee "0 silently wrong at 3 flips" includes patterns at
distance exactly 3 from the sent word, and accepting a *different*
nearest word there would manufacture silent errors at 3 flips. The
Phase 1 draft band {3,4,5} is corrected here, before any run, for
exactly this reason.)

$T_1$: at $d^*(\hat w) \in \{4, 5\}$, if $\mathcal{N}(\hat w) = \{r\}$
is a singleton, accept $r$ iff the mirror partner stays far:

$$
d_H\bigl(\hat w,\, W(31-r)\bigr) \;\ge\; d^*(\hat w) + 3 .
$$

Otherwise reject, exactly as $T_0$. $T_1$ never fires at $d^* \le 3$,
so guarantees (i) are untouched by construction — the run verifies
this empirically anyway (the ≤3-flip ledgers under $T_1$ must equal
those under $T_0$, count for count).

## 3. Evaluation suite (the frozen benches, as scoped for this grid)

**(a) Recovery suite (axes $C$, $T$).** Exhaustive, all 32 payloads ×
every flip pattern, per codebook: flips 1, 2, 3 (ledgers as in P2)
and flips 6 (all C(14,6) = 3,003 patterns per payload; 96,096 total).
At 6 flips, under each $T$: recovered-correct $R_6$ (decoder emits the
sent payload — identically 0 under $T_0$), silently wrong
$S_{6\mathrm{full}}$ (decoder emits a *different* payload), rejected
(the remainder). $S_6$ (exact landings) is $T$-invariant and computed
once per codebook as a gate value.

**(b) Round-trip integrity (axes $C$, $A$).** Value-level round trip
over the full stored payload file `runs/p3_payloads_u8.bin`
(596,049,920 values): encode each payload byte's low 5 bits through
$C$, decode with `recover14`, count mismatches — required 0 for every
$C$ (a bijection check at file scale; P3's V14 figure is the gate).
Clean-vault scrub counters over the same stream: required
$n_{\text{rej}} = 0$.

**(c) Scale suite (axis $A$).** The P3b sample exactly: the 10,000
rows of `runs/p3b_sample_idx.npy` (seed 42). $A$ = on: 1-flip and
2-flip sweeps over the 98-bit protected form of each sampled scale
(980,000 and 47,530,000 cases; the P3b counts are the gate).
$A$ = off (the known-harm control, measured on the identical sample):
all 32 single-bit flips of each sampled raw float32 scale, counting
how many change the scale's value (P3's protocol; P3 measured
320,000/320,000 on this sample).

**(d) Kernel-speed subset (axis $S$).** The P8 §A S4 shape — the digit
pass: 60 prompts × 80 centroids × 64-length integer vectors, argmax
scoring (P3's fixed suite; checksum 8106 is the correctness gate for
every arm). Arms are semantics-level implementations of the three
kernel forms: **naive** = per-element scalar Python loop;
**zdot-form** = the same scoring computed as vectorised batch
operations over pre-decoded rows (the shape of P8's compiled-arm
structure: weights pre-packed, norms precomputed once);
**C17-form** = the scoring inner loop compiled from C with the
system compiler at -O3, called on identical data. Timing: median of
5 after 1 warm-up (P9's pre-recorded deviation under shared load;
P8's median-of-11 is unobtainable in cells that share this machine
today), loadavg recorded per arm. This subset ranks the *forms* on
today's machine; it does not re-issue P8's certificates.

## 4. Champion metrics and the SOLID-WIN criterion (frozen)

Champion metrics (stock values from the frozen results):

| # | Metric | Stock value | Source |
|---|---|---|---|
| M1 | silently wrong at ≤2 flips (exhaustive) | 0 | P2 |
| M2 | silently wrong at 3 flips (exhaustive) | 0 | P2 |
| M3 | round-trip mismatches, full file | 0 | P3 |
| M4 | scale silently-changed at 1 flip (sample) | 0 (A on) | P3b |
| M5 | $S_6$ exact landings | 672 | P10 |
| M6 | $S_{6\mathrm{full}}$ under $T_0$ | 34,720 | P10 |
| M7 | $R_6$ recovered-correct at 6 flips under $T_0$ | 0 | by construction |
| M8 | S4 digit-pass median (form ranking) | P8: zdot-form family champion | P8 §A |

A variation is a **SOLID WIN** iff, against the stock configuration:

- **(i) Guarantees hold:** M1 = 0, M2 = 0, M3 = 0, M4 = 0 (the
  variation's own counts, exhaustive/sampled as scoped above);
- **(ii) A champion falls by ≥10%:** at least one of — $S_6$ falls
  ≥10% (≤ 604), or $S_{6\mathrm{full}}$ falls ≥10% (≤ 31,248), or
  $R_6$ rises from 0 to ≥ 9,610 (10% of the 96,096 six-flip patterns)
  with $S_{6\mathrm{full}}$ not increased, or the S4 median of the
  variation's kernel form beats the stock form's same-session median
  by ≥10% while also beating the naive form;
- **(iii) No champion metric regresses by >2%:** $S_6$ ≤ 685,
  $S_{6\mathrm{full}}$ ≤ 35,414, $R_6$ not decreased, M1–M4 remain 0,
  and the variation's S4 median is not >2% slower than stock's.

Anything else is printed as **not-a-win, with its numbers**. In
particular the spec records in advance what P10 already implies:
F-640 improves $S_6$ by only 4.8% (< 10%, fails (ii) on that axis)
and F′-524 improves $S_6$ by 22.0% but regresses $S_{6\mathrm{full}}$
by 3.0% (> 2%, fails (iii)) — both are expected to be not-a-wins
unless $T_1$ changes their ledgers, which is the grid's live
question. $A$ = off is expected to fail (i) catastrophically (M4);
it is run as the control that proves the armour knob is load-bearing.

## 5. Adaptation rule

If a cell suggests a follow-up combination (e.g. $T_1$ behaves
differently on one codebook), the follow-up may run **only** as a
dated amendment to this spec, written before the follow-up runs,
stating the new cell and why. The frozen criterion of §4 is never
amended. At most two adaptation amendments in this round.

## 6. Amendments

**Amendment 1 (25 Dec 2026, written after the frozen grid's recovery
suite and before the T2 run — the one follow-up the grid suggests):**
The frozen $T_1$ cells produced a fact and a proof. Fact: on V14 and
F′ the $T_1$ pool (unique nearest codeword at $d^* \in \{4,5\}$) is
**empty**; on F640 it holds 600 patterns and **every** $T_1$
acceptance was wrong ($R_6$ stayed 0; silent rose 34,944 → 35,544).
Proof of why: a six-flip pattern sits at distance exactly 6 from its
sent word, so any word accepted at $d^* \le 5$ is wrong *by
construction* — $R_6 = 0$ for every acceptance policy with band
$\le 5$, on every codebook. The only band where recovery is possible
at all is $d^* = 6$ with a unique nearest. **New cell $T_2$ (all
three codebooks): accept the unique nearest codeword iff
$d^*(\hat w) = 6$ and the nearest is unique; otherwise $D$'s rule
stands.** $T_2$ fires only at $d^* = 6$, so the ≤3-flip ledgers are
untouched by construction (re-verified in the run). *Advance
prediction:* the $d^* = 6$-unique pool is small — the code's covering
density puts most six-flip patterns nearer to some word — and $R_6$
will fall far short of the frozen 9,610 bar; the number to watch is
silent$_{T_2}$ = silent$_{T_0}$ + accepted-wrong at $d^* = 6$. The
frozen §4 criterion scores $T_2$ unchanged.

---

*P14-spec, frozen 25 December 2026 before any P14 run. Results:
`P14.md`. Brady's repos untouched; nothing published.*
