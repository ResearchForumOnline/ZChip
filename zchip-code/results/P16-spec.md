# P16-spec — Psumbook zdot: CodeGEMM's table-gather adapted to V14 storage

**Frozen before any P16 run, 25 Dec 2026.** Any change after this
freeze is recorded as a dated deviation in P16.md; nothing is silent.
**Source of the idea:** RESEARCH-SCAN-2.md entry 9 — CodeGEMM
(Park et al., arXiv:2512.17970): stop dequantising; precompute each
activation segment's inner products with every codebook entry into a
Psumbook, then gather by the stored codes. **This spec is the
adaptation; CodeGEMM's numbers are theirs, and nothing below is a
ZChip result until this round measures it.**
**Machine:** this VM — runtime allocation 1.5 shared CPUs / 6 GiB
RAM (host-visible 4 vCPU / 8 GiB), AMD EPYC 9D25, Linux x86-64,
shared with other lanes and the trillion-shot sweep; `/proc/loadavg`
is snapshotted per cell into the raw JSON. **Engine:** Brady's
ZMath Code 0.1.8 binary and his codebooks throughout, unmodified;
his repos are read-only and untouched. All work in
`~/workspace/zchip/zchip/`.

## The adaptation, stated exactly

In Brady's stack both zdot operands live in V14 storage: every cell
is a raw V14 word naming one of 32 payloads (signed values −16..15
via his `signed5`). The scalar codebook therefore has 32 entries.
For a block ("segment") of v consecutive activation positions, the
Psumbook is the v×32 table

    P[seg][p][i] = signed5(act[seg·v + i]) · signed5(p),   p ∈ 0..31

stored segment-major (one segment's 32·v entries contiguous). A
stored word w at position seg·v+i contributes `P[seg][unv14(w)][i]`
— a gather, not a decode-and-multiply. The table is built once per
activation vector (family V: once per query; family M: once per
process for the single x) and reused across every row dotted
against it — that reuse count (ncent in V, rows in M) is the
mechanism's whole economy, and the cells below span it deliberately
(ncent 80 → 10 in V; rows 128 → 3072 in M).

**Validity rides along, scoped honestly:** the gather index is
`unv14(w)`; a word that is not an exact V14 codeword yields no
index and the kernel flags the pass invalid (sentinel return)
instead of scoring it. This kernel claims **exact-validity
rejection only** — ≤2-flip *recovery* remains the `recover14` /
vault-scrub layer's job, and no recovery is claimed here.

**What v is:** a tiling of the table (cache footprint and loop
structure), not a pattern size. The build cost per activation
vector is len·32 products at any v; v ∈ {4, 8} are the two arms,
both inside the engine's 32-parameter cap (the kernels take ≤6
scalar parameters).

## Implementation route (decided here, before any run)

**Primary route: inside Brady's engine, as ZMath programs**
(`p16/ker_psum_score_v{4,8}.zm`, `p16/ker_psum_matvec_v8.zm`,
generated from templates with v as a literal), compiled through
his `zmath fast` (C17) lane — the same lane that carries stock
zdot's compiled arms. Family M's kernel streams/regenerates W
rows exactly as P8's `ker_matvec.zm` does (the 2²⁰-cell cap
forbids a resident 1024×3072 W; the Psumbook for x at cols=3072
is 98,304 cells, resident, within cap). Per-process execution
budgets follow P13's K sizing (below); a cell the engine refuses
(budget/allocation) is recorded **engine-blocked, not run** — as
P13 recorded its E-M cells — never silently shrunk.
The bridge route is excluded in advance (P8: ~99% of a bridge
matvec pass is request handling). If the in-engine route proves
impossible at gate time (e.g. `unv14` semantics differ from the
gate's requirement), the fallback is a host-side C implementation
**labelled host-side in every table** — a host win would be a
finding about the algorithm, not an engine certificate, and
P16.md must say which route produced each number.

## Workload families (P13's shapes, so numbers are comparable)

All data are his LCG stream (seed 42, `seed·48271 mod 2147483647`,
payload `seed mod 32`, word `v14(payload)`), generated inside the
kernels exactly as in P8/P13; NumPy replicas consume the identical
stream via the gate-verified `src/p8_gen.c`. Kernel cost is
data-independent; checksums gate every cell.

### Family V — direction scoring (P13 family V, verbatim shapes)

Kernel contract per rep, per query: score_j = 2·dot(q, c_j) −
norm_j (norms precomputed once, as in P8/P13), argmax with P8's
exact tie-break (`digit = j mod 10`; replace on `>`, or `==` and
smaller digit); checksum += answer·(p+1). Psumbook arms build the
per-query table inside the rep loop (it is per-query work, as
stock's per-pair zdot is); the table build is therefore **inside**
the timed region.

| Cell | len | ncent | nq | pairs | K | = P8/P13 |
|---|---|---|---|---|---|---|
| V0 | 64 | 80 | 60 | 4,800 | 10 | P8 S4 / P13 V0 anchor |
| V1 | 128 | 80 | 60 | 4,800 | 4 | P13 V1 |
| V2 | 256 | 80 | 60 | 4,800 | 2 | P13 V2 |
| V3 | 512 | 80 | 60 | 4,800 | 1 | P13 V3 |
| V4 | 1024 | 40 | 60 | 2,400 | 1 | P13 V4 |
| V5 | 2048 | 20 | 60 | 1,200 | 1 | P13 V5 |
| V6 | 4096 | 10 | 60 | 600 | 1 | P13 V6 |

### Family M — matvec (P13 family M + P8's S2/S3 shapes)

Kernel contract per rep: y_j = zdot(W_j, x), checksum += y_j·(j+1);
W rows regenerated inside the rep loop (P8's `ker_matvec`
methodology, identical stream order: x first, then rows).
Psumbook arm builds the x table **once, outside the rep loop**
(setup, like family V's norms in P8/P13); a reps=0 wall
(startup + generation + table build) is recorded per cell as
context and is **not** subtracted from anything.

| Cell | rows×cols | K | = P8/P13 |
|---|---|---|---|
| M1 | 128×768 | 11 | P13 M1 |
| M2 | 256×1024 | 10 | P13 M2 |
| M3 | 512×2048 | 2 | P13 M3 |
| M4 | 1024×1024 | 2 | P13 M4 / P8 S1 |
| M5 | 1024×3072 | 1 | P8 S2 |
| M6 | 3072×1024 | 1 | P8 S3 |

## Arms (every cell, unless stated)

1. **psum-v4 / psum-v8** (family V) and **psum-v8** (family M) —
   the Psumbook kernels above, `zmath fast`. **These are the arms
   the certificate judges.**
2. **stock-fast** — his stock zdot kernels, verbatim:
   `p13/ker_score2.zm` (V) and `p8/ker_matvec.zm` (M), `zmath
   fast`. The evolution rival: Psumbook must beat this to change
   the champion, whatever NumPy does.
3. **numpy-f32** — NumPy, float32 matmul/gemv (exact at these
   shapes: |dot| < 2²⁴; gate G5 verifies per cell).
4. **numpy-i64** — NumPy, int64 (P8/P13's construction, identical
   Python argmax loop for family V).

Context arm (anchor only, not judged): **psum-v8 native**
(`zmath native`) at V0, printed beside the C17 figure.

**Timing discipline (P13 session-B design, sequential — the
interleaved design is excluded, per P13's disclosed failure):**
his arms — 1 warm-up process run + 11 timed process runs,
per-pass = wall ÷ K, cell figure = **median of 11**. NumPy arms —
in-process, R consecutive passes per rep with R calibrated per
cell so one rep ≥ ~2 ms (R recorded), median of 11 after 1
warm-up rep. Arms run sequentially within a cell; loadavg is
snapshotted at cell start.

## Correctness gates — all must pass before any timing counts

- **G1 (anchor):** at V0 shape with reps=1 — psum-v4 (VM and
  fast), psum-v8 (fast), stock-fast and the NumPy-i64 replica
  must **all equal 8005**, P8's recorded S4 checksum.
- **G2 (mid-shape):** psum-v4, psum-v8, stock-fast, NumPy-i64
  four-way agreement at (ncent 40, nq 60, len 256, seed 42,
  reps 1) — P13's G2 shape.
- **G3 (per-cell):** at every timed cell, each ZMath arm's return
  must equal the NumPy-i64 replica checksum × K. A disagreeing
  cell is void, printed, and not timed further.
- **G4 (validity):** a toy Psumbook kernel over 4 scalar words
  must (a) reproduce the hand-computed dot on valid words,
  (b) return the invalid sentinel when any one word is replaced
  by a non-codeword at distance ≥3 from every codeword, and
  (c) never silently score it. (Exact-validity rejection only —
  the scope stated above.)
- **G5 (float32):** numpy-f32 checksum == numpy-i64 checksum at
  every cell; a mismatch voids the f32 arm for that cell only.

## Verdict rules (frozen)

Per cell, arms ranked by median per-pass time:

- **Certificate candidacy (Psumbook):** a psum arm's median
  ≤ 0.90 × the median of **each** NumPy arm (the P8/P13 bar).
  Candidacy is recorded as *single-session* evidence: issuance
  would still require the confirmation discipline the register
  applied to S4 (a second, quieter session) — P16 reports
  candidacy, it does not issue.
- **Champion change (evolution):** a psum arm's median <
  stock-fast's median on the same cell — printed with the margin
  either way.
- **Tie zone:** psum within ±10% of the best NumPy arm (and not
  candidacy). **NumPy territory:** everything else.
- The crossover reading is per family, as measured, no smoothing:
  where the table build (len·32 per query, reuse = ncent) eats
  the gather's gain — expected at low ncent if anywhere — that
  shape is printed as the build-cost crossover, a result, not an
  embarrassment (the scan's own words).

**Deliverable:** `results/P16.md` — the full table (every cell,
win/tie/loss), gates, deviations, exact commands, and the
**router-ready conclusion**: the exact envelope wording any
candidacy could carry, no wider than the measured map. Raw data:
`runs/p16_gate.json`, `runs/p16_v.json`, `runs/p16_m.json`.
Harnesses: `src/p16_gate.py`, `src/p16_run.py`. Kernels:
`p16/ker_psum_score_v4.zm`, `p16/ker_psum_score_v8.zm`,
`p16/ker_psum_matvec_v8.zm`, `p16/ker_psum_toy.zm`.
The attempt is logged in EVOLUTION.md's attempts ledger
(large-matrix / scoring envelope — a new distinct attempt).
