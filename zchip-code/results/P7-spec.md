# P7 — Two 1.2M-shot Tuna-9 campaigns, preceded by a trillion-shot simulation phase

**Status: PRESPECIFIED 25 Dec 2026 — written before the simulation
sweep runs and before any hardware submission.** P7 is a new protocol
item added by Brady's expansion order (25 Dec 2026). **P5 is
unchanged**: the frozen P5 batches stand exactly as SHOTLIST.md
specifies (see MANIFEST.md for their shot accounting). Nothing in P7
has been submitted anywhere; submission is by the parent lane through
Brady's signed-in Quantum Inspire session, after this spec and the
manifest are complete.

**Machine (simulation phase):** this VM (1.5 shared CPUs, 6 GiB RAM,
AMD EPYC 9D25). **Engine:** Brady's ZMath Code 0.1.8 throughout — his
simulator is both the sweep instrument and the exact reference
(`prob()`), per DESIGN.md §2.3 (the local simulator is the exact
reference, not a noise prediction).

---

## Part 1 — Simulation phase (runs first)

### Calibration (measured 25 Dec 2026, before the count was set)

Throughput of his simulator on the campaign circuit families, this VM,
`.zm` translations with `qsample`, chunk-accumulated
(`hardware/sim_calibration.json`, `src/p7_calibrate.py`):

| Family | Setting | Measured rate |
|---|---|---|
| Wall (2 q, 4 bins) | 10 × 1,000,000-shot calls / process | 1.005 × 10⁸ shots/s |
| Counter (2 q, 4 bins) | 10 × 1,000,000-shot calls / process | 9.75 × 10⁷ shots/s |
| Directions (8 q, 256 bins) | 16 × 250,000-shot calls / process, 5 consecutive processes | **2.50 × 10⁸ shots/s** |

A constraint found by the calibration, stated for the record: his VM
enforces a per-process execution budget that `qsample` draws against
in proportion to shots × bins. On the 256-bin direction circuits,
4 × 1,000,000-shot calls in one process pass and 8 × 1,000,000 fail
("execution budget exceeded"); on 4-bin circuits 10 × 1,000,000 pass.
The sweep therefore caps each process at **4,000,000 shots
(directions)** and **10,000,000 shots (small registers)** and lets the
driver spawn processes — the budget shapes the batching, not the
total. Counts were verified genuine at these settings (the identity
comparison accumulates exactly its shot count in bin 0).

### The count (set here, before the sweep runs)

Brady's instruction: *"simulate some stuff 1st — a few trillion
simulations if it is fast, if not just do billions."* Every family
measures ≥ 9.75 × 10⁷ shots/s, so the trillions branch is taken.

- **Window chosen: ≈ 2 hours of wall-clock on this VM.** Justification:
  at the calibrated rates, the pure sampling time for the count below
  is ≈ 7,000 s (directions half: 5 × 10¹¹ ÷ 2.5 × 10⁸ = 2,000 s;
  small-register half: 5 × 10¹¹ ÷ 1.0 × 10⁸ = 5,000 s). A 2-hour
  window is the largest that (a) fits those rates with driver overhead
  absorbed by the checkpoint design rather than by cutting the count,
  and (b) returns same-day predictions for the hardware campaigns. The
  sweep is checkpointed round-robin (below), so if overhead stretches
  the wall time, every circuit's prediction is already usable at any
  stop point, with its achieved count printed next to it.
- **Final count: 1,000,000,000,000 shots (one trillion)**, split:
  - **500,000,000,000** to Campaign 1's family — the 36 direction
    circuits (simulation form: 8 active wires; the hardware files keep
    wire 7 declared-but-idle for positional integrity, and wire 7 is
    deterministically |0⟩, so the simulated distribution on the
    active wires is the hardware distribution's active marginal).
  - **500,000,000,000** to Campaign 2's families — 3 wall + 9 counter
    + 48 reset circuits (60 circuits).
  - Within each family, equal per circuit (floor division; the first
    `total mod n` circuits in file order receive one extra shot):
    directions 13,888,888,889 or 13,888,888,888 per circuit; small
    circuits 8,333,333,334 or 8,333,333,333 per circuit.
- **Batching:** directions 4,000,000 shots/process (250,000 × 16
  calls, seeds = circuit index × 10⁶ + batch index); small registers
  10,000,000 shots/process (1,000,000 × 10 calls). Round-robin passes
  across all 96 circuits so partial progress is uniform. Every
  completed process appends one line to `hardware/sim_progress.jsonl`;
  `hardware/sim_status.json` carries target / achieved / rate /
  per-circuit counts. Restarting the driver resumes from the JSONL.

### Purpose of the sweep (what the campaigns are judged against)

For each of the 96 circuits the sweep produces an empirical histogram
at ≥ 8.3 × 10⁹ shots, checked against his simulator's exact `prob()`
distribution for the same circuit. Per-bin binomial σ at the smallest
per-circuit count is ≤ 5.5 × 10⁻⁶ — two to three orders of magnitude
below the hardware campaigns' own shot noise (σ ≈ 0.003–0.016 at
campaign shot counts). Consequences, stated in advance:

1. When a campaign histogram deviates from the prediction, the
   deviation is attributable to the device (readout, drift, gate
   error), not to prediction error. The prediction envelope is printed
   per circuit in `hardware/sim_predictions.json` (exact probs, sweep
   counts, max |Δp|, achieved shots).
2. The sweep is also a sampler self-consistency test at scale: any
   circuit whose sweep histogram deviates from its own exact
   distribution beyond the binomial envelope flags a simulator/sampler
   issue **before** hardware time is spent on it. Any such flag is
   reported, not smoothed over.

---

## Part 2 — Campaign 1: directions / geometry at scale (1,200,000 shots)

**Purpose.** Fit the two things the simulated chip's noise model needs
and DESIGN.md §2.3 item 3 records it lacks — per-wire readout
calibration and drift — at precisions P5/H1 cannot reach: H1 is a
single block per comparison with no time structure and no
contemporaneous controls, so static readout error and drift are
confounded in it. Campaign 1 separates them.

**Circuits.** The 36 H1 files (`hardware/h1_dir*.cq`) — 36 ordered
direction comparisons, wires {0,1,2,3,4,5,6,8} driven, **Q7 declared
for positional integrity, never driven, its readout discarded**.

**Allocation (sums to exactly 1,200,000):**

| Jobs | Shots/job | Subtotal |
|---|---|---|
| 36 comparisons × 4 time-ordered blocks | 8,000 | 1,152,000 |
| Controls: 8 wires × 2 (bit-order-Z, identity-X, H4 templates) interleaved between blocks | 3,000 | 48,000 |
| **Total** | | **1,200,000** |

160 jobs; largest job 8,000 shots (≤ the 32,768 per-job assumption,
Part 4). Per wire per comparison: 32,000 shots across blocks.

**Measurable improvements produced (stated in advance):**
- Per-wire readout MAE against the exact phasedot values with
  standard error ≈ 5 × 10⁻⁴ (36 comparisons × 32,000 shots per wire),
  vs no contemporaneous calibration in H1.
- A per-wire **drift contrast** c = (1,−1,−1,1)/2 across the 4 blocks
  (the Three Tests contrast), standard error ≈ 0.006 per wire —
  a quantity H1 does not estimate at all.
- The fitted per-wire readout + drift parameters are the inputs for a
  noise-model layer on the simulator: the campaign turns "the local
  simulator has no noise model" from a caveat into fitted numbers.

**Judgement reference:** Part 1's predictions; the P5/H1 bar
(calibrated MAE ≤ 0.02) applies to H1 itself — Campaign 1's own
success measure is the precision of the fitted parameters above, not
a second pass/fail on the same bar.

## Part 3 — Campaign 2: counter / wall / reset functional circuits at scale (1,200,000 shots)

**Purpose.** Readout and transfer statistics for the chip's functional
blocks at precisions small runs cannot reach, including an entirely
new hardware family (reset) that P5 does not contain.

**Allocation (sums to exactly 1,200,000):**

| Family | Jobs | Shots/job | Subtotal |
|---|---|---|---|
| Wall (Fixed / Pair / Direct), 8 time-ordered blocks | 3 × 8 = 24 | 12,500 | 300,000 |
| Counter readouts at each promised count — (1,3): counts 1–3; (1,6): counts 1–6 — 10 separated repeats each | 9 × 10 = 90 | 8,000 | 720,000 |
| Reset sandwiches (below), 1 job each | 48 | 3,750 | 180,000 |
| **Total** | **162** | | **1,200,000** |

Wires: wall and counter files sit on physical pair (0,1) — a native
Tuna-9 edge (the transfer paper's EDGES list), Q7 untouched. Reset
circuits are 1-qubit files; jobs rotate across wires
{0,1,2,3,4,5,6,8} by circuit index (wire = that set[index mod 8]),
assigned at submission and recorded in MANIFEST.md.

**The reset family (defined here).** From DESIGN §2.1: the chip's
reset block is anchored, and P6 verified the classical validator
result (h₁ = h₂ = I preserves verdicts). The hardware-testable quantum
layer of that design is the **reset–rotate–reset sandwich**, built
only from Brady's own `.zq` primitives: `orient q A` (set the verdict
state to anchor direction A), a rotation word over the model's
generators — **M := `x q`** (polarity flip), **P := `rz q 2π/3`**
(phase advance; 2π/3 = 24 × π/36 lies exactly on the Tuna-9 grid, so
this family carries no angle-rounding error) — then `unorient q A`
(the reset-to-anchor readout) and measurement. The verdict statistic
is the probability of the anchor outcome. Word set (8): ∅ (control),
P, PP, M, PM, MP, PMP, MPM — the length-≤2 words plus the two
length-3 alternating words, PMP echoing the RPR witness pattern of P6.
Anchors (6): the six direction states. 6 × 8 = **48 circuits**
(`hardware/p7_reset_a{anchor}_w{word}.cq`). Stated boundary: this
family tests the quantum layer's sandwiches; it does not run P6's
18-state classical model on the device, and no verdict claim is made
beyond the measured anchor-outcome probabilities vs the exact
predictions.

**Measurable improvements produced (stated in advance):**
- Counter cross-count leakage (probability mass on records the exact
  model says are orthogonal) measured to ≈ ±0.001: 80,000 shots per
  count-circuit in 10 separated repeats, which also yields a
  repeat-to-repeat scatter (drift) estimate H3's single jobs cannot
  give.
- Wall arrival percentages per arm at 100,000 shots/arm (σ ≈ 0.0016)
  with an 8-block drift contrast — H2's 4 blocks at the same contrast
  have √2 larger per-block noise; the Direct ≥ Pair ≥ Fixed ordering
  is tested again at this resolution, not assumed.
- Reset verdict-corruption rates (1 − anchor-outcome probability)
  per anchor × word at σ ≤ 0.0082 per circuit, and pooled per word
  across anchors at σ ≈ 0.0033 (22,500 shots) — the first hardware
  numbers for the anchored-reset design, against exact predictions
  whose own error envelope (Part 1) is ~10⁻⁵.

## Part 4 — Submission plan (shared with P5, detailed in MANIFEST.md)

- **Per-job shot assumption: ≤ 32,768 shots per portal job**,
  inferred from Brady's existing Quantum Inspire jobs (the QF1 jobs
  on this account ran at 32,768 shots on Tuna-9 and completed,
  25 Dec 2026). Every P7 job is ≤ 12,500 shots; every P5 job is
  ≤ 32,768. If the portal's actual limit differs, job counts scale,
  shot totals do not.
- **Order:** simulation phase completes (or is reported at a stated
  achieved count) before any submission; P5's H4 controls gate P5
  analysis as prespecified there; Campaign 1's controls interleave
  its blocks; Campaign 2 follows.
- **Q7 is excluded everywhere**: never driven in any file; in the
  9-qubit direction files it is declared only so file wire 8 lands on
  physical Q8, and its readout is discarded.
- Totals across P5 + P7 are stated in MANIFEST.md.

---

## Amendment A2 — 25 Dec 2026: the MRC robustness arm (P5/P7)

**Status: PREPARED, NOT SUBMITTED.** Added by dated amendment after
Parts 1–4 were frozen; **nothing above is altered** — no pass mark,
threshold, estimator, or shot figure in P5/P7 moves. The frozen P5
headline estimator (per-wire readout-confusion inversion from the
H4 pair, DESIGN §3 P5 / ANALYSIS.md) remains the headline estimator
for every P5 verdict. This arm runs **beside** it as a prespecified
robustness check. Origin: RESEARCH-SCAN-2.md entry 15 / shortlist #3
(Muse's research-scan lane #2, 25 Dec 2026). Files in
`hardware/mrc/`, emitted by `zmath emit-cqasm` (ZMath Code 0.1.8)
and parsed after emission (`mrc/mrc_gen_report.json`); sources in
`hardware/src_zq/`; manifest entry: MANIFEST.md Part 5.

### The soft spot this arm addresses

The frozen estimator calibrates each wire **independently**: e0_w
and e1_w come from H4 jobs that drive one wire at a time, and every
H1 marginal is inverted wire-by-wire. Tuna-9's readout is
multiplexed, so the flip probability on a wire during an 8-wire
simultaneous measurement can depend on the other wires' states
(crosstalk / common-mode readout error). No single-wire control can
see that dependence, so if it is present, the frozen inversion is
calibrated on the wrong channel — in a direction no P5 quantity
currently bounds. This arm measures whether the headline number
moves when the independence assumption is dropped.

### Method (Hashim et al., PRX Quantum 6, 010307 (2025))

Measurement randomised compiling (MRC): insert a random Pauli gate
on each measured wire immediately before measurement. Twirling
tailors the readout noise into a **state-independent stochastic
bit-flip channel** — a probability distribution q(t) over flip
patterns t on the driven wires, correlations included — which is
characterised from **one preparation state** (the all-zero state),
with no 2ⁿ-state confusion matrix and no matrix inversion.
Correction is quasi-probabilistic rescaling: with
λ_w = Σ_t q(t)·(−1)^(t_w) = 1 − 2·q_w (q_w the marginal flip rate
on wire w under the twirled channel), each wire's measured parity
is divided by λ_w. The recorded bits are first corrected for the
known twirl (a wire whose twirl is X or Y has its recorded bit
flipped back in post-processing). The method was demonstrated on
an 8-qubit transmon register — Tuna-9's hardware class, and exactly
this register size. Full citation in RESEARCH-SCAN-2.md entry 15;
the machinery is Hashim et al.'s, the adaptation and its numbers
are this project's.

### Design (frozen here, before any MRC data exists)

- **Subset.** 12 of the 36 H1 comparisons get MRC companions: the
  six diagonals **dir00, dir11, dir22, dir33, dir44, dir55**
  (exact P(0) = 1) and the six antipodals **dir01, dir10, dir23,
  dir32, dir45, dir54** (exact P(0) = 0). Rationale, stated in
  advance: at the exact extremes the frozen inversion and its clip
  do the most work, and asymmetric or context-dependent readout
  error produces its largest calibrated residuals; at exact ½,
  symmetric error cancels to first order under both estimators, so
  the ½-valued comparisons are the least able to reveal a
  divergence. Every companion drives the same 8 wires
  {0,1,2,3,4,5,6,8} as H1, so wire coverage is complete by
  construction. Q7 is declared for positional integrity, never
  driven, its readout discarded — as everywhere in P5/P7.
- **Twirls.** Per companion circuit, **8 twirled variants**; per
  variant, one Pauli drawn independently per driven wire, uniform
  over {I, X, Y, Z}, inserted after the circuit's `unorient` block,
  immediately before measurement. Draws are reproducible:
  `random.Random(20261225)`, generation order = calibration jobs
  first (t = 0…7), then the 12 comparisons in the order listed
  above (t = 0…7 each), wires in the order [0,1,2,3,4,5,6,8],
  each draw `rng.choice(['I','X','Y','Z'])`. The drawn strings are
  recorded in `mrc/mrc_index.json` and are part of the job record.
  Brady's `.zq` has no Y gate: Y is emitted as `z` then `x` on the
  wire (Y = iXZ — identical populations for Z-basis readout; only
  the bit-flip component, which the post-processing tracks, is
  material here). X and Z emit as `x` / `z`. Post-emission
  verification checks every companion's gate list equals its H1
  parent's gate list plus exactly the drawn twirl tail.
- **Calibration.** One preparation state for the whole arm, as the
  paper prescribes: |0⟩ on all driven wires (no preparation gates),
  the same twirl distribution, **8 jobs × 2,048 shots = 16,384**.
  After undoing the known twirl flips, any measured 1 is a readout
  flip: the calibration histograms estimate the full pattern
  distribution q(t) (archived in the arm's summary) and the
  marginals q_w → λ_w the correction uses. One calibration set
  serves all 12 comparisons — the twirled channel is a property of
  the measurement, not of the circuit, which is the paper's point.
- **Companion shots.** 8 twirls × 1,024 shots = 8,192 aggregated
  shots per comparison (the Campaign 1 block size). 12 comparisons
  × 8 jobs = 96 jobs, **98,304 shots**.
- **Arm total: 104 jobs, 114,688 shots** — inside the 150,000 cap
  set for this arm, with the headroom deliberate: no contingency
  circuits are prespecified, and a re-run of a failed portal job is
  a re-run of the same circuit at the same shots, never a new
  circuit. Largest job 2,048 shots (≤ the 32,768 per-job
  assumption, Part 4).

### The arm's estimator (frozen)

For comparison c and wire w, aggregate the 8 twirl jobs' counts
after undoing each job's twirl flips; p_meas is the aggregated
P(0). Corrected: p_mrc = clip( (1 + (2·p_meas − 1)/λ_w) / 2, 0, 1 )
— the clip mirrors the frozen estimator's. **MAE_mrc** = mean of
|p_mrc − exact| over the subset's wire-comparisons on **live
wires** (wires not gate-failed by H4 — the frozen gate governs
which wires are live, for both estimators, so the two MAEs are
computed over identical terms; the all-wires figures are printed
alongside). **MAE_headline,subset** = the frozen pipeline's
calibrated per-comparison MAE restricted to the same 12
comparisons and live wires, from the P5 H1 jobs at 32,768 shots.
Both subset MAEs are printed against the unchanged **0.02** bar.

### Frozen interpretation rule

Tolerance **τ = 0.005**, fixed here before any data exists.
Justification from the shot counts: per-wire σ of the corrected
estimate is ≈ 0.0047 for the MRC arm (8,192 aggregated shots,
λ ≈ 0.82, plus λ's own calibration noise from 16,384 shots) and
≈ 0.0033 for the headline estimator (32,768 shots, plus its
2,048-shot control noise); the per-wire σ of their difference is
≈ 0.0057, and the MAE difference over 96 wire-comparisons has
σ ≈ 0.0006 if the terms were independent and ≈ 0.002 under the
most conservative correlation assumption (calibration shared per
wire). τ = 0.005 is ≈ 2.5× that conservative σ and one quarter of
the frozen bar.

- **|MAE_mrc − MAE_headline,subset| ≤ τ → AGREE.** The headline
  stands unqualified, and the paper prints the robustness
  statement: the P5 calibrated MAE does not depend on the
  wire-independence assumption at the 0.005 level, on the subset
  where that assumption is most stressed.
- **|MAE_mrc − MAE_headline,subset| > τ → DIVERGE.** The paper
  reports **both** subset MAEs; the divergence is printed as a
  stated limitation of the P5 analysis (the frozen estimator's
  independence assumption is load-bearing at the measured size),
  with the per-comparison table showing where the estimators
  separate. **The P5 headline verdict is unchanged either way** —
  it is computed by the frozen estimator, and this arm has no
  power to overturn it. Only a future, separately prespecified
  campaign may promote MRC to a primary estimator.
- **Any missing companion or calibration job → the arm reports
  INCOMPLETE** (the H4 completeness precedent): no partial
  substitution, no verdict from the arm.

### Boundaries

Terminal measurements only: every H1 measurement is terminal, so
no mid-circuit-measurement complications (the paper's adaptive
feedback setting) arise. The twirl gates are ordinary `x`/`z`
gates in the emitted cQASM — no pulse access is required or
claimed. The arm's product is a robustness statement about the
frozen estimator, not a new headline number. Submission position:
after the Q-batch, alongside P7 Campaign 1 (MANIFEST.md Part 5).
Nothing in this amendment has been submitted.
