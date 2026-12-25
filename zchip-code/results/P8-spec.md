# P8 — Prespecification: the classical speed hunt (workload × rival matrix)

**Status:** Written BEFORE any P8 benchmark run, 25 Dec 2026. Frozen once
written; any deviation discovered necessary during the run is recorded in
P8.md as a deviation, never edited into this file.
**Mission (Brady):** adapt and evolve until the simulated quantum AI chip
brings value on classical computers, especially speed. Optimising Brady's
engine is the job; replacing it with a rival's engine is not.
**Context:** Stage L (P3) found `zdot` 2.12× over the naive ZMath loop on
the named workload, NumPy 13.7× over `zdot` there, and the naive loop
matching `zdot` on a real 1024×3072 matrix (the row-copy idiom eats the
gain). P1 found the cached NumPy sampler beating every simulator. P8 hunts
the full matrix for where a ZMath path genuinely wins.

## Machine and timing discipline (all sections)

- This VM: runtime allocation **1.5 shared CPUs / 6 GiB RAM** (host-visible
  4 vCPU / 8 GiB), AMD EPYC 9D25, Linux x86-64.
- Other lanes (tiny-LLM training, P7 simulation sweep) are running on the
  same VM during P8. `loadavg` is snapshotted at the start of every
  section into that section's raw JSON. All arms in a section share the
  same conditions; no arm gets a quieter machine.
- **Every timed cell: 1 warm-up + 11 timed repetitions, median reported.**
  Raw per-repetition times are saved in `runs/p8_*.json`.
- **Correctness gate:** an arm's timings are accepted only if its output
  reproduces the section reference checksum exactly. A mismatched arm is
  reported as FAILED (with its wrong value), never silently dropped.
- **Certificate candidacy:** a workload cell earns candidacy iff a ZMath
  path's median beats **every** rival in that cell by **≥ 10%**. Candidates
  feed the ZChip router. Near-misses (win < 10%, or win over some but not
  all rivals) are reported as near-misses, not candidates.

## Engine facts established by probing (before this spec)

- Three execution modes exist in Brady's ZMath Code 0.1.8: the **VM**
  (bridge / `zmath run`), **`zmath native`** (transpiled Go executable;
  needs Go ≥ 1.24 on PATH — satisfied via `~/workspace/tools/go/bin`),
  and **`zmath fast`** (C17, `-O3`, gcc/clang; kernels in
  `runtime/reduce.h` etc.).
- Probe (n = 100,000, seed 42, generated V14 vectors, `zdot(a,b)`):
  VM, native and fast all returned **56085** — the three modes agree.
- **`zmath fast` cannot compile quantum programs**: `zmath fast` on a
  `qinit/qsample` program fails with `zmath: line 2: qinit requires the
  full native backend`. Section B therefore has no C17 arm; the finding
  is recorded here in advance and will be quoted in P8.md.
- The bridge accepts many `vec` parameters in one request (probe: 5 vec
  params, correct result) — this enables the no-copy layout of §A.
- `qsample` caps at 1,000,000 shots per call (`machine.go: sampleQ`).

## Section A — zdot / direction-score on real ZBA-Mobile-0.6B matrices

**Data:** extracted model values (`runs/p3_values_int8.bin`,
`runs/p3_manifest.json`; P3 pipeline). Shapes are real tensors:

| ID | Tensor | Shape | Operation |
|---|---|---|---|
| S1 | `blk.0.attn_k.weight` | 1024×1024 | matvec y = W·x **and** direction-score |
| S2 | `blk.0.ffn_down.weight` | 1024×3072 | matvec (P3 Arm B continuity) |
| S3 | `blk.0.ffn_gate.weight` | 3072×1024 | matvec |
| S4 | repo digit model (P3 named workload) | 60 prompts × 80 centroids × 64 | direction-score pass |

`token_embd.weight` (151936×1024) is **excluded, stated in advance**: at
155.6M values the VM arms would take minutes per repetition, and an
embedding table is a lookup in inference, not a matvec. x vectors:
seed-42 integers in −15..15 (P3 convention). Reference checksums: NumPy
int64 on the real data (S1–S3); P3's checksum 8106 (S4).

**Arms (real data, S1–S4 as applicable):**
1. `vm-zdot-copy` — P3's exact method: bridge, 32-row chunks, each row
   copied into a working vector, then `zdot`. Baseline for continuity.
2. `vm-zdot-nocopy` — optimised his-path: rows passed as **separate vec
   parameters** (32 rows + x per request), `zdot(row_i, x)` directly —
   the copy loop is deleted. For S4 additionally: weights passed
   pre-packed (the stored form; no `pack5` inside the timed pass) and
   row norms `zdot(w,w)` computed **once per pass**, not once per
   (prompt × centroid) as P3 did.
3. `vm-naive` — P3's scalar-loop arm (S2 and S4 only; continuity).
4. `numpy` — NumPy int64 on the real data, in-process, data resident.

**Arms (generated data, identical shapes — S1, S2, S3 matvec; S4 score):**
`zmath native` and `zmath fast` take scalar arguments only, so — exactly
as in Brady's own `bench/` methodology — their kernels generate their
inputs internally with his LCG (`seed = seed·48271 mod 2147483647`,
payload `seed mod 32`, word = `v14(payload)`, seed 42, single stream,
matrix row-major then x). Kernel cost per element is data-independent
(fixed table product + accumulate; generated words are all valid, as are
the real stored words). Generation is **inside** the timed region for
all generated-data arms including the NumPy replica, so the comparison
is like-for-like.
5. `native-gen` — `zmath native` executable; the matvec pass repeats
   K times inside `main` (K: S1 = 20, S2 = 7, S3 = 7, S4 = 200, chosen
   to target ~1–3 s per process run); reported time = process wall / K.
6. `fast-gen` — `zmath fast` (C17, −O3) executable, same source, same K.
7. `numpy-gen` — NumPy replica on the identical generated stream,
   produced by a small C data-prep utility (`src/p8_gen.c`, gcc −O3)
   implementing the same LCG + his vocabulary table; the utility is
   data preparation, not a kernel. Its stream checksum must match the
   VM's before use (gate below).

**Cross-mode correctness gate (runs first, small shape):** the generated
matvec kernel at 64×64 is run through VM (bridge), native, fast and the
NumPy replica; all four checksums must agree exactly. The signed-value
mapping of payload 16 (never present in the clipped model data, present
in generated data) is whatever his engine observably does — the replica
is corrected to match the engine, and the observed mapping is recorded
in P8.md.

**Rivals for candidacy in §A:** every other arm in the same cell,
including `numpy` / `numpy-gen`.

## Section B — batched histogram sampling via qsample

**Circuits** (Brady's own, from the P1 set; `.zm` forms as in
`src/p1_fullhist.py`): Bell-2 (4 bins), GHZ-9 (512 bins), one direction
circuit (512 bins), Wall Fixed (256 bins), Counter (1,6).
**Shots:** 8,192 / 262,144 / 1,000,000 (his per-call cap).
**Exact probabilities:** from his own `prob()` over all basis states,
extracted once per circuit via the bridge.

**Arms:**
1. `vm-run` — `zmath run` on the `.zm` circuit (P1 method; includes
   process start).
2. `vm-bridge` — same program through the resident bridge process
   (process start excluded; the optimisation is residency).
3. `native` — `zmath native` executable of the same program
   (args: shots, seed).
4. `fast` — **prespecified as unavailable**: `zmath fast` rejects
   quantum programs (quoted above). Recorded, not run.
5. `numpy-multinomial` — `rng.multinomial(shots, probs)` (the P1
   control; O(bins)).
6. `numpy-pershot` — `rng.choice(bins, size=shots, p=probs)`.
7. `naive-loop` — Python per-shot inverse-CDF bisect loop, **only at
   8,192 shots** (prespecified cap), reported as time and per-shot rate;
   larger cells marked "not run — prespecified cap", never extrapolated
   into a fake median.

**Correctness:** every histogram sums to exactly `shots`; for the
`vm-run` arm at 1,000,000 shots, the 3σ-exceedance rate against exact
probs must be at chance level (P1 criterion, ~0.27%).

## Section C — funnel encode/decode throughput, full model file

**File:** `runs/p3_payloads_u8.bin` — 596,049,920 B (the whole
ZBA-Mobile-0.6B payload stream). His codec: `zmath encode` / `zmath
decode`, 72 chunks of ≤ 8 MiB (his CLI input limit; P3 layout), producing
1,668,946,878 B of `.z14` (2.8000×).

**Arms** (encode and decode timed **separately**; full file per rep):
1. `cli-serial` — his CLI, chunks sequential (P3 continuity).
2. `cli-par2` — his CLI, 2 concurrent chunk processes.
3. `cli-par4` — his CLI, 4 concurrent chunk processes.
4. `numpy-lut` — vectorised NumPy value-level codec (payload → word via
   his vocabulary table; word → payload via the P2-cross-validated
   `recover14` LUT). **Labelled honestly:** this arm does not write his
   `.z14` container; it measures the codec transform itself, not his
   file format's I/O.
5. `raw-copy` — `cp` of the payload file. A speed-of-light I/O bound,
   **not** a rival product and not eligible to block candidacy; printed
   for scale.

**Correctness:** CLI arms — SHA-256 of the fully decoded output equals
the payload file's SHA-256. NumPy arm — value-level equality on every
chunk. The `.z14` chunks produced by the timed `cli-serial` encode are
kept as the canonical stored model for §D.

## Section D — vault scrub: validate + recover the full stored model

**Workload:** every stored word of the §C stored model (596,049,920
words): check validity, recover the payload, compare against the
original payload bytes. Expected on the clean file: 0 invalid,
0 mismatches. This is the vault self-check — a workload no rival product
offers; the rivals below are raw implementations of the same table work,
included so the *cost* of the guarantee is measured honestly.

**Arms:**
1. `cli-decode` — his `zmath decode` **is** a scrub (it verifies the
   V14 stream and recovers the bytes). Arms = §C decode `cli-serial`
   and `cli-par4` measurements, reported here as words/sec with the
   SHA-256 compare as the payload check. (One set of runs, two
   readings; stated openly.)
2. `zm-scrub` — a `.zm` program through the bridge: word vectors
   (1,000,000 words per request, from the payload side via his
   vocabulary table — the identical word stream the stored file holds)
   looped through `recover14`, counting invalid (result −1) and
   summing recovered payloads. Checksum gate vs the NumPy arm.
3. `numpy-lut-scrub` — validity mask + LUT recover + byte compare,
   chunked over memmaps.
4. `naive-loop` — Python loop with LUT lookups over the **first
   10,000,000 words only** (prespecified subset), reported as
   words/sec; full-file cells marked "not run — prespecified subset".
5. `fast-scrub` — C17 kernel (his bench `task.zm` pattern): generate
   **100,000,000** V14 words internally (LCG as §A), count invalid via
   `zinvalid` semantics and sum `recover14` over all words. The count
   is at 100M words, not the full 596M — stated, because a generated
   stream is a replica, not the stored file. Cross-check at 1,000,000
   words against the NumPy replica before the big run.

**Rivals for candidacy in §D:** `numpy-lut-scrub` and `fast-scrub` are
both "his format" arms — candidacy here is judged for the *vendor path*
(`cli-decode`, `zm-scrub`) against the fastest alternative arm in the
cell, with the framing stated in P8.md: what ZChip sells is the
guarantee, and this section prices it.

## Amendment E — app-level workload family (added 25 Dec 2026, before any §E run)

Brady's product-truth bar for the Microsoft Store app: ZChip must
actually speed up computers or the listing is theatre. §E measures
end-user-visible workloads the way a Store reviewer or user would feel
them. Written before any §E measurement; §E raw data in
`runs/p8_e.json`.

**E1 — Cold load of the model.** Load-complete = every tensor's values
materialised in RAM in usable numeric form, in a fresh process.
- `zmath-load`: his decode path over the §C stored model (72 `.z14`
  chunks, `cli-par4` layout) → payload bytes mapped as the int8 value
  array + the P3b V14-protected scale table decoded. (The payload bytes
  *are* the stored values; no further transform exists in his format.)
- `gguf-load`: the standard loader path available here — gguf-py 0.19.0
  reads `model/ZBA-Mobile-0.6B-Q4_K_M.gguf` and dequantises every
  tensor to float32 (the P3 extraction pipeline, timed whole).
- Discipline deviation, stated in advance: a cold-load measure cannot
  have a warm-up rep. 11 fresh-process reps, median reported, no
  warm-up. Page cache: `sync; echo 3 > /proc/sys/vm/drop_caches` is
  attempted before each rep; if the VM refuses, reps are
  cold-process/warm-cache and the results say so.

**E2 — Inference throughput on the P3 prompt suite.** The only prompt
suite with a ZMath inference path is the repo digit model (60 prompts,
P3's named workload). This cell re-reads the §A S4 medians as
prompts/second (kernel arm = `vm-zdot-copy`, naive arm = `vm-naive`,
plus `vm-nocopy` and NumPy for context). No new runs; the conversion is
arithmetic on §A's frozen measurements and is labelled as such.
Tokens/second is not meaningful for a one-label classifier and is not
reported; prompts/second is the honest unit.

**E3 — Vault scrub vs checksum.** The protection workload's speed
story, in GB/s over the stored bytes (1,668,946,878 B of `.z14`):
- `scrub`: §D's `cli-decode` arms (his decode verifies the V14 stream
  and recovers the bytes = validate + recover + the SHA-256 compare of
  §C's gate), expressed as GB/s from §D/§C medians.
- `sha256`: a plain SHA-256 pass over the identical `.z14` bytes
  (hashlib, 4 MiB streaming blocks, fresh process per rep) — the
  checksum pass a user would run instead. 1 warm-up + 11 timed.
The comparison is printed plainly: a checksum detects that *something*
changed and can say nothing about *what* or recover it; the scrub
validates every word and recovers the payload. §E prices the
difference; it does not hide it.

**E4 — Agent-scale workload.** The Runtime's resident process works at
the Quantumfied digit-model scale. Two readings:
- Throughput: §A S4 generated-data compiled arms (`fast-gen`,
  `native-gen`) re-read as agent passes/second (labelled re-read).
- Responsiveness (new runs): single-prompt latency through the bridge —
  one digit classification (1 prompt × 80 centroids) per request,
  `vm-zdot-copy` program structure restricted to one prompt; 1 warm-up
  + 101 timed requests, median and p90 reported. This is the
  interaction quantum a resident agent feels.

**Store evidence (in P8.md).** A dedicated section lists which cells
from the *entire* matrix (§A–§E) could honestly appear on a Store
listing as a speed claim, each worded exactly as the evidence supports,
and which could not. A losing cell is struck from the listing draft.
That section is the listing's conscience; it is written from the
medians, not from the mission.

## Reporting

Results to `results/P8.md`: the full matrix, every cell win or lose,
medians with raw JSON paths (`runs/p8_a.json`, `p8_b.json`, `p8_c.json`,
`p8_d.json`), exact commands for every arm, the certificate-candidate
list, near-misses, and the honest loss list. Nothing is published
anywhere; Brady's repos are not modified.
