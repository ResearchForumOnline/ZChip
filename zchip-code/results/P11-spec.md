# P11 — The GPU surface: storage, load and protection on a GPU machine

**Protocol:** P11-spec (this document). **Frozen 25 December 2026, before
any P11 run.** No P11 benchmark number exists at the time of freezing;
the only executions prior to the Kaggle run are harness QA checks on
synthetic data (package validation, recorded in `P11-status.md`),
which produce no benchmark numbers and are not P11 results.
**Lineage:** P11 extends P8's classical speed matrix to GPU machines.
It inherits P8's discipline unchanged: median of 11 runs after 1
warm-up, correctness gates before any timing is accepted, losses
printed beside wins in the same table, deviations recorded — none
silent.
**Engine constraint (ARCHITECTURE.md §1.1, non-negotiable):** every
ZChip arm runs on Brady's ZMath Code 0.1.8 binary and his V14 codebook
(`ZMath-Code/data/vocabulary.csv`). No foreign core computes a V14
word in a ZChip arm. Rivals may use their own standard tools.
**Machine:** a Kaggle free GPU instance (Brady's authorised testbed;
at writing, the free tier offers 2× Tesla T4 16 GB or 1× P100 16 GB —
the run records what it was actually given and uses **one** device).
All arms of a cell run on the same instance in the same session.

## Honest scope — what "GPU" means for ZChip

Brady's ZMath engine is CPU/Go. It has no GPU backend, and this
protocol does not invent one. The GPU surface P11 measures is the
surface ZChip Auto actually has on a GPU machine:

- **storage / load** — V14-stored weights travelling from disk into
  GPU memory, against the standard GGUF load path;
- **codec throughput feeding the GPU** — his funnel codec as the
  delivery stage of a host→device pipeline;
- **protection of GPU-resident weights** — the V14 scrub (validate +
  recover) executed over weights resident in device memory, against
  host-side scrubs.

Anything outside that surface is struck below, in advance, with its
reason. A cell that cannot be run honestly is struck here, not fudged
in the notebook.

## Definitions (P8's, extended to the device)

- **Load-complete (host)** — P8 §E E1, verbatim: all 596,049,920
  values of ZBA-Mobile-0.6B materialised in host RAM (ZMath arm: his
  decode path over the 72 `.z14` chunks, 4 concurrent, plus the P3b
  V14-protected scale table decoded via his CLI; GGUF arm: gguf-py
  reader + full dequantise to float32). The exact integer gate is
  P8's: value count 596,049,920 and int8 value sum **8,490,565,505**
  (ZMath arm).
- **Load-complete (GPU-resident)** — load-complete (host) **and** the
  model's weights dequantised to fp16 (value × per-row scale, P3's
  row structure: 496,113 rows) resident in device memory, with a
  device-side reduction touching every element. Residency is the end
  state an inference engine consumes; a load that stops at host RAM
  has not finished the job on a GPU machine.
- **Delivered-to-device** (G2) — the full payload decoded on the host
  and transferred into device memory, with an exact device-side
  integer sum over every byte. The codec stage and the transfer stage
  are sub-timed and printed separately; the certificate judges the
  end-to-end figure.
- **Scrub** (G3) — validate + recover over the V14 word stream
  (596,049,920 words, uint16 form of his codebook applied to the P3
  payload stream — the same stream P8 §C/§D used). Semantics are his
  `recover14` exactly (machine.go): a word is *valid* if it is a
  codeword, *recovered* if a unique codeword lies within Hamming
  distance ≤ 2 (minimum V14 distance is six, so at most one can),
  *rejected* otherwise; words ≥ 2¹⁴ are rejected, per his guard.
  Counters are reported as detected / recovered / rejected, per the
  FR-FP4 discipline adopted in RESEARCH-SCAN.md.

## Certificate bar (P8's, unchanged)

A cell earns a **certificate candidate** only if a ZChip path beats
**every** rival in that cell by ≥ 10% on medians, with all gates
passed. **No cross-machine certificates:** P8's VM numbers are printed
as context only; every rival is re-run on the Kaggle instance in the
same session, and candidacy is judged solely on Kaggle-local medians.
Cold-load reps are fresh processes (P8 §E pattern). Page-cache state
is recorded as cold-process / warm-cache — Kaggle does not permit
dropping caches, the same limitation P8 E1 recorded on the VM.

## G0 — Machine inventory (no certificate)

GPU model/count/VRAM, driver and CUDA versions, host CPU, host RAM,
torch / numpy / gguf-py versions, `zmath version` output, dataset
manifest verification (SHA-256 of every bundled artefact). Printed at
the head of every results file. If the inventory shows no CUDA
device, the run stops and reports — it does not fall back to CPU
timings and call them GPU results.

## G1 — Cold load into GPU memory (the headline cell)

**Question:** on a GPU machine, does the V14-stored model reach
load-complete (GPU-resident) faster than the standard GGUF path?

- **Arm A (ZChip):** fresh process; his CLI decode (par4) of the 72
  `.z14` chunks + P3b armoured scale table → int8 values → per-row
  dequantise to fp16 → host→device transfer → device reduction.
  Sub-times printed: decode, dequantise+transfer.
- **Arm B (rival):** fresh process; gguf-py full-dequantise load
  (P8's `gguf-load`, unchanged) → cast fp16 → host→device transfer →
  device reduction.
- **Gates (both arms, before timing counts):** device element count
  = 596,049,920; Arm A host int8 sum exact (8,490,565,505); per-arm
  sampled-row gate — 1,024 seeded rows, device row sums vs host
  float64 row sums of the same dequantised values, relative tolerance
  2×10⁻³ (fp16 rounding is the only permitted divergence).
- **Printed caveat (travels with any claim):** gguf-py dequantises
  everything up front; a lazy mmap loader (llama.cpp style) starts
  faster by deferring that work — it is not measured here and this
  cell says nothing about it. (P8 §E's caveat, carried verbatim.)

## G2 — Funnel decode throughput delivering tensors to the GPU

**Question:** as the delivery stage of a host→device pipeline, does
his codec deliver the model faster than the strongest CPU rival?

- **Arm A (ZChip):** his CLI decode (par4) from the stored `.z14`
  files → payload assembled in pinned host memory → async H2D →
  device integer-sum touch. This is the product path: the `.z14`
  files are what a user's machine actually holds.
- **Arm B (rival):** the NumPy LUT decode of P8 §C (his format's
  table, vectorised) from the pre-extracted word stream → pinned →
  H2D → touch. The word stream is the rival's given input, exactly as
  in P8 §C; its one-time extraction is setup, reported as setup. The
  input-form asymmetry (container vs raw stream) is printed in the
  results table, as P8 printed it.
- **Bound (not a rival):** raw H2D of the payload bytes from pinned
  memory — the transfer floor both arms are compared against in
  print, per P8 §C's raw-copy convention.
- **Gate:** device integer sum over the delivered bytes equals the
  host sum of the payload file exactly, both arms; Arm A's assembled
  payload SHA-256 equals the P3 payload hash in the manifest.

## G3 — Scrub of GPU-resident weights

**Premise:** the weights live on the GPU as a V14 word stream (the
residency form a GPU inference pipeline would keep). The scrub's job
is the vault's background self-check, run where the weights are.

- **Arm A (host LUT scrub):** NumPy LUT pass over the word stream on
  the host — P8 §D's fastest arm class (54.3M words/s on the VM;
  re-measured here). The champion to beat.
- **Arm B (device LUT scrub):** the same LUT semantics executed on
  the device with PyTorch tensor ops (LUT gather + counters) over
  the resident stream. Two figures printed: *kernel + readback*
  (words already resident — the cell's premise; this is the judged
  figure) and *one-time residency cost* (the initial H2D of the word
  stream, printed, never hidden). The device implementation is
  PyTorch tensor ops, stated as such; a hand-written CUDA kernel is
  future work and is not implied.
- **Arm C (context, not a rival):** his cli-decode par4 from the
  `.z14` files — the vendor product path (P8 §D). It does strictly
  more (container parse + payload return); printed in the same table
  per P8 §D's convention, excluded from candidacy arithmetic.
- **Gates:** on the clean stream both LUT arms must report
  valid = 596,049,920, recovered = 0, rejected = 0 (P8 §D's observed
  clean-file result). **Damage gate:** a seeded damaged copy
  (1,000,000 positions, seed 1103, flip counts cycling 1,2,3,4 bits
  within the 14-bit word) is scrubbed by both LUT arms — counters
  must match exactly and the recovered streams must hash identically;
  additionally, every damaged word with ≤ 2 flips must recover to its
  original payload (the P2 property, asserted on the device arm).

## Struck cells — decided in advance, with reasons

- **S1 — GPU zdot / matvec.** His kernels are CPU Go/C17; no GPU path
  exists in his engine. A CUDA matvec written for this protocol would
  be a foreign core in the product path (ARCHITECTURE.md §1.1 bans
  it), and P8 §A already shows large dense matvec belongs to
  BLAS-class rivals. **Struck: not a ZChip path at all.**
- **S2 — qsample / simulator on GPU.** No GPU path exists; `zmath
  fast` rejects quantum programs even on CPU (P8 §B). **Struck.**
- **S3 — GPU inference throughput (tokens/s).** Would measure the
  host engine (llama.cpp / PyTorch), not ZChip; ARCHITECTURE.md §5.2
  and §8 ban the implied claim. **Struck.**
- **S4 — Multi-GPU sharding across both free-tier devices.** A 0.6B
  model fits on one 16 GB device with an order of magnitude to
  spare; sharding adds a data-movement confound and no product claim
  (ZChip Auto targets ordinary, typically single-GPU, machines).
  **Struck; the run uses one device and records which.**
- **S5 — Separate device scale-armour cell.** The P3b armoured scale
  table is already CPU-verified (0 silently wrong at ≤ 2 flips); in
  P11 it travels inside G1 (decoded via his CLI, bytes checked
  against the P3 reference table) rather than as its own cell.
  **Folded into G1, not struck for doubt — struck for duplication.**

## Reporting

Results land in `P11.md` with raw per-repetition arrays and medians,
the machine inventory, every gate outcome, and a Store-evidence
section in P8's form: claims worded exactly as far as the evidence
goes, and the claims the evidence does not support, struck in print.
Raw data: `runs/p11_g1.json`, `runs/p11_g2.json`, `runs/p11_g3.json`
in P8's JSON shape. If a cell cannot run on the instance Kaggle
provides (VRAM, missing library, binary incompatibility), the cell is
reported as **not run, with the reason** — never estimated.

## Correction — 25 Dec 2026: the identity of the exact-sum gate

Correction (25 Dec 2026): the constant 8,490,565,505 named in this spec as the "int8 value sum" / "host int8 sum" is the int64 sum of the payload bytes (the uint8 payload indices) of the decoded stream, not the sum of the signed values — the sum of the signed5 values is −4,499,423, and the two obey payload_sum = signed_sum + 32 × (number of negative values = 265,470,779); no number in this spec changes, only the label. The gate itself is unchanged: the ZMath arm's driver sums the decoded payload bytes, and 8,490,565,505 remains the exact figure it must print.

## Amendment 1 — 25 December 2026 (later): the G1 sampled-row gate, corrected

**Prespecified before any V4 run.** The frozen G1 sampled-row gate
(1,024 seeded rows; device row sums vs host float64 row sums;
relative tolerance 2×10⁻³) **failed on both arms** in the Version 3
run, and that failure **stands in `P11.md` as measured** — this
amendment does not revise it, excuse it or re-judge the Version 3
run. The diagnosis (`G1-DIAGNOSIS.md`, a working note) established
that the frozen statistic divides a row-sum error by the row sum
itself, which is unbounded under cancellation: it fails identically
(61/1024 rows on the ZMath arm, 78/1024 on the GGUF arm) when the
fp16 device values are summed in exact float64, i.e. it fails on
fp16 rounding alone — the one divergence the frozen spec explicitly
permits — however correct the load is. No driver bug was found.

The confirmation run (**V4**) judges G1 under the amended gate
below **only**. The amended gate is the literal,
cancellation-immune form of the frozen spec's stated intent —
"fp16 rounding is the only permitted divergence" — as proposed in
the diagnosis:

- **Primary (elementwise, pass/fail):** for each of the same 1,024
  seeded rows, every device element must equal
  `fp16(host float32 dequantised value)` **exactly — bitwise after
  the cast**. Any wrong payload, wrong scale or misaligned row
  fails it elementwise; fp16 rounding passes it by construction.
- **Secondary (pass/fail):** the row-sum error normalised by row
  magnitude — `|ds − hs| / Σ|x| ≤ 2⁻¹⁰`, maximum over the sampled
  rows, where `hs` is the float64 sum of the host float32 row,
  `ds` is the float64 sum of the device fp16 row, and `Σ|x|` is
  the float64 sum of the host row's absolute values.

All other G1 gates (device element count, Arm A payload-byte sum
and signed sum, Arm B host count and sum) and the certificate bar
(≥ 10% on medians, all gates passed) are unchanged. The frozen
gate's statistic continues to be computed and reported in V4's
output, labelled **superseded**, beside the amended gate's outcome.

**G3 in V4.** V4 also re-runs G3 unchanged, as the **verification
measurement** for the candidacy recorded in `P11.md` (device LUT
scrub, 2.413× over the host LUT pass, all gates green). The
candidacy's scope is as measured: the **uniform form**, on the
**Kaggle T4 machine class**. Issuance, if it follows, is scoped to
exactly that form and machine class.

Shafaet Brady Hussain
ORCID · 0009-0003-3420-7544
