# P15-spec — Per-role codebook assignment: a prespecified adaptation study

**Status: PRESPECIFIED 25 December 2026, before any P15 run.** The
solid-win criterion is inherited **unchanged** from `P14-spec.md` §4.
The role partition (§1) is computed from P3's artefacts before this
spec was frozen — those numbers are *inputs* (the arms' definitions),
exactly as P14's stock values were inputs to its grid. The evaluation
(§3) runs after this file.

**Machine:** this VM (1.5 shared CPUs, 6 GiB RAM, AMD EPYC 9D25) —
shared with other lanes and a running trillion-shot sweep; load
averages recorded per section. All P15 metrics are counts, not
timings; load affects wall-clock only.

## 0. Execution path (inherited from P14-spec §0)

This lane does not execute Brady's compiled `zmath` binary or his
repository's harness code. The study runs on this lane's measurement
implementation over the project's own data artefacts:

- codebook tables: `runs/p10_cand_v14_reference.json`,
  `runs/p10_cand_Fp_challenger.json` (P10's machine-readable copies);
- stored-form data: `runs/p3_payloads_u8.bin` (596,049,920 payload
  bytes), `runs/p3_values_int8.bin`, `runs/p3_scales_f32.bin`,
  `runs/p3_manifest.json` (row structure: 496,113 rows),
  `runs/p3b_sample_idx.npy`, `runs/p3_sanai.json`.

Decoder semantics are P14's, bit for bit: `recover14` = emit the
unique nearest codeword's payload iff its distance $d^* \le 2$, else
reject ($T_0$). P14 closed the decoder and tie-policy axes by proof;
P15 does not reopen them.

**Self-validation gate (runs first; failure voids the study):**

| Reference | Source | Required |
|---|---|---|
| Per-codebook ≤3-flip ledgers, V14 and F′ | P2/P10/P14 | 448/0/0 · 2912/0/0 · 0/11648/0, identical |
| Per-payload six-flip tables sum to $S_6$ / $S_{6\mathrm{full}}$: V14 | P10/P14 | 672 / 34,720 |
| Same, F′ | P10/P14 | 524 / 35,756 |
| Quantumfied sub-check (V14) | P2 | 2,821 / 2,821 |
| SANAI curve reproduction (all 8 published points) | P3 | exact to 4 dp |
| Scale suite control ($A$ on, V14) | P3b via P14 | 980,000 · 47,530,000 recovered, 0 silent |

## 1. The role partition (from P3's sensitivity data)

**Sensitivity** is P3's proxy, verbatim (`src/p3_sanai.py`): the L2
norm of a row's dequantised values (quantised values × the row's
per-row scale). Rows are the 496,113 rows of the P3 stored form, in
manifest order. The partition facts below were measured from the
artefacts while preparing this spec; the harness re-derives them and
gates on the SANAI curve (above) before scoring anything.

| Component | Definition | Rows | Share of rows | Share of values | Share of sensitivity |
|---|---|---|---|---|---|
| **HI50s** | top-ranked rows, smallest set carrying ≥ 50% of total sensitivity | 196,551 | 39.62% | 47.4328% | 50.0002% |
| **LO50s** | the remaining rows | 299,562 | 60.38% | 52.5672% | 49.9998% |
| **TOP50r** | top 50% of rows by count | 248,056 | 50.00% | 56.4512% | 60.1265% |
| **BOT50r** | the remaining rows | 248,057 | 50.00% | 43.5488% | 39.8735% |
| **SCALES** | the P3b-armoured scale words (7 payloads × 496,113 scales) | — | — | 3,472,791 words | — |

Evidence for the split (P3, `runs/p3_sanai.json`): sensitivity is
concentrated but not extremely — the top 1% of rows carries 3.77% of
total sensitivity (3.8× random), the top 25% carries 34.83%, the top
50% of rows 60.13%. A sensitivity-ranked split therefore separates
rows whose silent corruption moves the model's outputs most from
rows where it matters least, at value shares (47.43% / 56.45%) that
sit inside the mixture window §4 derives.

**Scales stay on V14 in every arm.** Three reasons, recorded in
advance: (a) P14 scored $S_6$/$S_{6\mathrm{full}}$ over the weight
payload population only — the scale words were never in that
population, so their assignment cannot move M5/M6 and including them
would change the metric, not the arm; (b) a scale fault's blast
radius is a whole row at once (P3: median 1,024 values, max 3,072,
two NaN/Inf in the unprotected control) — the component whose silent
errors multiply keeps the $S_{6\mathrm{full}}$ champion; (c) the
armour itself (P3b form) is not varied — $A$ = on throughout, and the
scale suite is re-run once as an arm-invariant control (gate table,
§0).

**F-640 is excluded from the assignment arms, by arithmetic.** A
mixture's $S_6$ is the value-weighted mean of its components'
$S_6$; F's uniform $S_6$ gain over V14 is 4.8%, so no F mixture at
any fraction reaches criterion (ii)'s 10% fall on that axis; F's
$S_{6\mathrm{full}}$ (34,944) is *worse* than V14's, so no F mixture
moves that axis toward (ii) either; and $R_6$ is 0 for every
$T_0$ configuration (§3). F remains Round 3's family-search object,
not an assignment candidate.

## 2. The arms

Decoder `recover14` + $T_0$ and armour $A$ = on are fixed in all
arms. Only the per-role codebook assignment varies.

| Arm | HI50s / TOP50r | LO50s / BOT50r | $\alpha$ = value share under F′ |
|---|---|---|---|
| **A0** (control) | V14 | V14 | 0 |
| **A1** (control) | F′ | F′ | 1 |
| **R1** sensitivity-first | F′ on HI50s | V14 on LO50s | 0.474328 |
| **R2** row-median | F′ on TOP50r | V14 on BOT50r | 0.564512 |
| **R3** inverse | V14 on HI50s | F′ on LO50s | 0.525672 |

R1 is the brief's motivating arm: F′'s six-flip exact-landing
strength placed where sensitivity concentrates. R2 tests the
coarser row-count split (it places F′ on *more* sensitivity —
60.13% — at a larger $\alpha$). R3 is the direction control: the
same $\alpha$ class with the assignment inverted, isolating whether
*which* rows carry F′ matters beyond the fraction itself (it cannot
matter under Scoring A; it can under Scoring B, §3).

## 3. Evaluation

**(a) Per-payload six-flip tables.** For each codebook $C \in$
{V14, F′} and each payload $p$: $s_6[p][C]$ = six-flip patterns of
$W_C(p)$ (all $\binom{14}{6} = 3{,}003$) landing exactly on a
different codeword; $s_{6f}[p][C]$ = patterns where `recover14`
emits a different payload. The tables must sum to P14's aggregates
(gate, §0).

**(b) Scoring A — the inherited scale (primary).** Payloads
idealised uniform within each component; components weighted by
value share:
$S_6^{A}(\text{arm}) = \sum_c w_c \, S_6(C_c)$,
$S_{6f}^{A}(\text{arm}) = \sum_c w_c \, S_{6\mathrm{full}}(C_c)$,
$w_c$ = the arm's value shares. P14 §4's literal thresholds apply.

**(c) Scoring B — file-exact (confirmatory).** Over the real stored
file: $S_6^{B}(\text{arm}) = 32 \cdot \frac{1}{N}\sum_{\text{words}}
s_6[p(\text{word})][C(\text{word})]$, $N = 596{,}049{,}920$, and
likewise $S_{6f}^{B}$ — computed exactly from a per-row payload
histogram (496,113 × 32 counts) times the per-payload tables. By
construction $S^{B}$ for a uniform arm under a uniform payload
histogram equals P14's $S$; on the real histogram it is the file's
true ledger. Scored as *relative* tests against the A0 control's
own B values: $S_6^{B}$ fall ≥ 10%, $S_{6f}^{B}$ rise ≤ 2%.

**(d) Round trip (M3), per arm.** Full file, all 596,049,920
values: encode each payload through its row's assigned codebook,
decode with that codebook's `recover14` LUT; mismatches and
rejections must both be 0.

**(e) Guarantees per component (M1, M2, M4).** M1/M2 are
per-codebook properties: the §0 gate's exhaustive ≤3-flip ledgers
for V14 and F′ (identical, 0 silent) cover every component of every
arm by construction, and are re-verified, not assumed. M4: the
scale suite control (§0 gate) — arm-invariant since scales never
change assignment or armour.

**(f) Sensitivity-weighted ledgers (secondary, NOT criterion).**
Per-word weight = (row sensitivity)/(row length), so each row
contributes its sensitivity mass spread over its words:
$S^{sens}(\text{arm}) = 32 \cdot \sum w_i s[p_i][C_i] / \sum w_i$
for both $s_6$ and $s_{6f}$. Printed for every arm as the
damage-weighted view; it decides nothing under §4.

$R_6$ under $T_0$ is 0 for every arm by the distance argument
(P14 §3: a six-flip word sits at distance exactly 6 from its sent
word, outside the decoder's ≤2 acceptance radius) — stated in
advance; the harness confirms it in the per-payload tables
(recovered-correct count at 6 flips = 0 for both codebooks).

## 4. The solid-win criterion (inherited from P14 §4, unchanged)

Champion metrics (stock = A0): M1 = M2 = M3 = M4 = 0; M5 $S_6$ =
672; M6 $S_{6\mathrm{full}}$ = 34,720; M7 $R_6$ = 0.

An assignment arm is a **SOLID WIN** iff:

- **(i)** M1 = 0, M2 = 0, M3 = 0, M4 = 0 for the arm;
- **(ii)** on Scoring A, $S_6^{A} \le 604$ (a ≥10% fall) — the only
  live branch, per §1/§3 ($S_{6\mathrm{full}}$ cannot fall under any
  F′ mixture; $R_6$ cannot rise under $T_0$);
- **(iii)** on Scoring A, $S_{6f}^{A} \le 35{,}414$ (≤ +2%) and
  $S_6^{A} \le 685$;
- **(iv) P15 confirmation clause (prespecified here, before any
  run):** the same arm also passes the relative tests on Scoring B
  ($S_6^{B}$ fall ≥ 10% vs A0's $S_6^{B}$; $S_{6f}^{B}$ rise ≤ 2%
  vs A0's $S_{6f}^{B}$). An arm passing (i)–(iii) but failing (iv)
  is printed as **not a solid win — the file's own ledger does not
  confirm the idealised one**, with both scorings shown.

If several arms are solid wins, all are named; the **candidate
configuration** is the winner with the lowest $S_{6f}^{B}$
(guard-metric-first, the project's standing doctrine), tie-broken
by the lowest $S_6^{B}$. A winning arm is a *candidate*: it does
not replace stock in any shipped artefact until the parent
integrates it.

**Advance predictions (arithmetic from P14's aggregates and §1's
$\alpha$ values, recorded before the run):** on Scoring A —
R1: $S_6$ 601.8, $S_{6f}$ 35,211 (passes (ii) by 2.2 counts,
(iii) by 203); R2: 588.5 / 35,305 (passes by 15.5 / 109);
R3: 594.2 / 35,265 (passes by 9.8 / 149). The study's live question
is therefore exactly clause (iv): whether the file's real payload
histogram — quantised weights concentrate near payload 0, nothing
like uniform — confirms or kills each arm. That is a measurement,
not an assumption, and it is why both scorings were prespecified.

## 5. Adaptation rule (inherited from P14 §5)

Follow-up cells only as dated amendments to this spec, written
before they run, at most two; the §4 criterion is never amended.

## 6. Attempts-ledger classification (for EVOLUTION.md)

P15 is a genuinely distinct attempt on the F′-adoption target: it
changes only the codebook-per-role assignment — a knob P14's grid
did not have (its $C$ axis was uniform) — and P14 §3's proof that
decoder policy cannot move $S_{6\mathrm{full}}$ is exactly why the
assignment axis is the remaining lever. Ledger counting, per the
register: **attempt 1** = P10's annealing + P14's uniform grid;
**attempt 2** = P15. (Round 3's constructive search targets the
distance-7 obstruction — a separate ledger row, untouched by P15.)

---

*P15-spec, frozen 25 December 2026 before any P15 run. Results:
`P15.md`. Brady's repos untouched; nothing published.*
