# P9-spec — Evolution Round 2: three prespecified attacks on Round 1's losses

**Frozen before any P9 run, 25 Dec 2026.** Method and doctrine per
`~/workspace/zchip/EVOLUTION.md` §1: every round prespecifies against the
current champion; a round that fails prints why; the loop ends only on a
proven limit. Engine: Brady's ZMath Code 0.1.8 binary and his codebooks
throughout, unmodified; his repos are read-only. All work in
`~/workspace/zchip/zchip/` (`src/`, `p8/`, `runs/`).

**Machine:** this VM — runtime allocation 1.5 shared CPUs / 6 GiB RAM
(host-visible 4 vCPU / 8 GiB), AMD EPYC 9D25, Linux x86-64. The machine
is **shared** for the whole round: a trillion-shot simulation sweep and
other lanes are running. Every timed rep records the load average;
arms inside a section are interleaved round-robin so load drift is
shared, and every verdict is stated against both the P8 recorded
champion and the same-session re-measurement.

**Timing protocol (deviation from P8, recorded in advance):** P8 used
1 warm-up + 11 timed (median of 11). Sections A and C here use
1 warm-up + 5 timed (median of 5) — a bounded-runtime decision on a
shared machine; Section B keeps 1 + 11 because its passes are
sub-second. No other protocol element changes.

**Pre-specification probes (design-stage, not results):** three engine
facts were established while designing the arms and are recorded here
because they shape what can be prespecified:
1. `qsample` rejects any single call above **1,000,000 shots**
   (`zmath: line 39: shots must be 1 through 1000000`).
2. A bridge program looping `qsample(1M, …)` internally succeeds at
   K=4 calls (4M shots per execution) and fails at K=8 with
   `execution budget exceeded` — the per-execution budget for dir02
   (512 bins) sits between 4M and 8M shots.
3. `zmath encode` refuses inputs above **8 MiB**
   (`zmath: input larger than 8388608 bytes`) — the stored model's
   72-chunk layout is forced by his CLI, so re-chunking the container
   into fewer, larger files is **not** an available optimisation of
   his path. The batching axis of §A is closed by the engine, in
   advance, in writing.

---

## §A — The scrub gap (target a)

**Champions (P8 §D):** raw LUT pass **54.3M words/s** (10.97 s over the
full file) — it operates on the payload-side word stream and never
parses his container. His cli-decode (par4) **48.5M words/s**
(12.28 s) = **0.89×** — the 11% price of the guarantee.
**Workload:** the full stored model — 72 `.z14` chunks in `p8/stored/`,
**596,049,920 words** — decoded by his CLI; output is the recovered
payload files. The guarantee: every word validated by his decoder and
the recovered payload byte-identical to the original.

**Gates (before any timing):**
- G1: one serial decode pass; SHA-256 of the concatenated outputs must
  equal P8's recorded payload hash
  `79b9bd62459444ec35b402b09871138a853492d663eb1460b6099db60cbb848d`.
- G2 (negative control): one byte flipped in a scratch copy of
  chunk00.z14 must be caught — nonzero decode exit **or** output hash
  mismatch. If neither, the scrub's detection claim fails before
  timing starts and §A reports that instead.

**Arms** (all his `zmath decode`, driven by a P8-identical pass
structure: destination wiped and recreated per rep):
- **A0** — champion configuration re-measured: par4, outputs to disk.
- **A1** — the champion re-measured: numpy LUT scrub (P8's exact code).
- **A2** — par8, outputs to disk (parallelism axis).
- **A3** — par4, outputs to tmpfs `/dev/shm` (sink axis; arm skipped
  with the reason recorded if tmpfs free space < 700 MB at rep time).
- **A4** — par8, outputs to tmpfs (combined).
- **A5** — verification run at the fastest A-arm configuration:
  full decode, all exit codes 0, SHA-256 gate as G1. This is the
  re-verification of **0 invalid / 0 mismatches over all
  596,049,920 words at the new speed**; a fast arm without A5 is a
  number, not a result.

**Verdicts (frozen):**
- **BEATEN** — the best cli-decode arm's median is **< 10.97 s**
  (> 54.3M words/s) **and** A5 passes at that configuration.
- **NARROWED** — not beaten, but the same-session cli/LUT time ratio
  improves over P8's 0.89 (report both ratios and both medians).
- **PLATEAU** — neither: the gap stands at the measured floor; the
  section then prices the remaining gap by axis (parallelism curve,
  sink delta) so the floor is characterised, not asserted.

## §B — The bridge fix (target b)

**Workload:** P8 §A cell S4 — the digit pass (60 prompts × 80
centroids × 64 dims) on the real ZBA-Mobile digit suite, checksum
**8106** (from `digit_suite_ref.npy`, P8's gate value). Every rep of
every arm must return 8106 or the arm is void.
**Champions (P8 §A):** copy idiom **0.0841 s** (1 request/pass);
nocopy layout **0.7909 s** (180 requests/pass) — a **9.4× regression**
caused by the bridge recompiling source per request.
**Scope note (frozen):** the fix is specified on S4, the regressed
workload. The large matvec cells cannot use a single-request layout —
their request lines exceed the bridge's ~1.5–3 MB line limit — and on
those cells the nocopy layout already beats copy; there is no
regression there to fix.

**Arms:**
- **B0** — copy idiom, re-measured: P3's `p3_kernel_zdot.zm` verbatim,
  1 request/pass. (The kernel packs all centroids with `pack5` inside
  every pass and recomputes `zdot(w, w)` for every prompt×centroid
  pair — 4,800 times for 80 distinct values.)
- **B1** — nocopy layout, re-measured: P8's exact construction,
  180 requests/pass.
- **B2 — onepass (the fix):** 1 request/pass. The host pre-packs the
  centroid and image **words** (his `vocabulary` codewords) and
  precomputes the 80 centroid norms once; the single program does no
  `pack5` and no per-pair norm recompute — its inner loop is one row
  extraction plus one `zdot` per pair, score `2·zdot(img, w) − nm[j]`,
  P8's own scoring formula. Design claim being tested: the regression
  was request count, and the copy idiom's remaining cost was redundant
  in-program work; removing both in one layout beats both champions.
- **B3** — per-prompt requests: 60 requests/pass, each running B2's
  inner loop for one prompt over all 80 centroids (returns P8's
  packed `(best + 40000)·16 + ans` encoding). Maps the request-count
  scaling curve 1 → 60 → 180 on identical inner work.

**Verdict (frozen):** **FIXED** if B2's median beats B0's same-session
median **and** P8's recorded 0.0841 s. The regression-removed factor
(B1/B2) is reported either way. If B2 beats B0 in-session but not the
P8 number, the verdict is NARROWED with the load snapshots as the
stated reason — the P8 champion is not rewritten by a loaded machine.

## §C — Large-shot sampling (target c)

**Question:** his bridge-resident `qsample` beat the per-shot NumPy
sampler at dir02's large shot counts in P8 (44×/61×) but lost every
cell to the cached-probability multinomial. Does pushing shot counts
upward produce a crossing anywhere — or is the plateau provable?

**Circuits:** dir02 (512 bins, the representative direction circuit)
and bell2 (4 bins, the flat control). Probabilities from his own
`prob()` exactly as P8 (the multinomial's cached input, per P8's
prespecified rules — the cost of computing the probabilities is
excluded for **both** sides, as in P8, and that rule is restated in
every conclusion drawn).
**Ladder (total shots):** 1M, 4M, 16M, 64M.
**Arms:**
- **C-multi** — bridge-multi: one persistent bridge process;
  total/1M requests of 1M shots each (the engine's per-call cap),
  seeds 42, 43, …; per-rep time is the sum over requests.
- **C-batch** — bridge-batched: one request per 4M shots whose
  program loops K=4 `qsample(1M, seed+t)` calls and accumulates the
  histogram in-program (K=4 = the largest probed value under the
  per-execution budget); requests per rep = total/4M.
- **C-mn** — NumPy multinomial on the cached probabilities
  (`rng.multinomial(total, probs)`, P8's arm).

**Gates:** at 1M, C-multi's checksum must equal P8's recorded bridge
checksum for the circuit (from `runs/p8_b.json`); C-batch with K=1,
seed 42 must equal the same value. Every checksum's high-word guard
(`(total − shots)·2⁴⁰`) must be 0. One untimed C-batch full-histogram
run at 16M (dir02): bins outside 3σ must be at chance level by P8's
test.
**Reps:** 1 warm-up + 5 timed at 1M/4M; 1 + 3 at 16M/64M.

**Analysis (frozen):** least-squares fit of each bridge arm's median
time vs total shots over the four rungs (intercept = fixed cost per
rep, slope = marginal ns/shot). **CROSSING** is declared only if a
bridge arm's median is below C-mn's median at some rung. **PLATEAU
PROVEN** requires all three: (i) no crossing at any rung; (ii) both
bridge arms' fitted intercepts exceed C-mn's **maximum** median
across the ladder (the bridge loses before it samples a single
shot); (iii) C-mn's medians show no upward trend with shots
(max/min ratio reported) while both bridge arms' medians grow with
shots. If (i)–(iii) hold, the conclusion — no crossing exists at any
shot count under the measured model, and the register row stays with
the multinomial — is stated as proven-within-model, with the model
printed. If any condition fails, the section reports the failure and
the gap at 64M instead of the proof.

---

*Spec frozen. Deviations, if any, will be recorded in P9.md, none
silent — the P8 rule.*
