# ZChip — Design Document

**Status:** Design + prespecified protocol. Written before any results exist.
**Date:** 25 December 2026.
**Author of record:** Shafaet Brady Hussain (TalkToAI). Design lane: Muse, at Brady's direct commission (this commission overrides the standing no-Claude notice in the source repos for this project only).

> **Mission update (25 Dec 2026, Brady):** ZChip's headline is **practical speed**, in three measurable forms:
> 1. **LLM angle** — a small real model whose weights are stored in V14-coded form and run through ZMath kernels, demonstrating lossless recovery, fault detection, and kernel speed vs a naive baseline.
> 2. **Simulator speed** — ZMath's simulator vs Qiskit Aer on a prespecified circuit set: an independent replication/extension of the timing result in the *Quantumfied* paper (Academia.edu 184853971), with Muse's own numbers, on Muse's own runs.
> 3. **Fault recovery** — V14 vs triple redundancy on a full weight file, exhaustive where feasible.
> The quantum-processor design (counter/reset core, Tuna-9 validation) remains the second half of the project. Prespecification discipline and classical controls apply to every comparison. Losses are published beside wins.

---

## 1. What ZChip is

ZChip is a **small simulated quantum processor designed in ZMath Code**, in two layers:

- **Quantum layer (the "chip"):** a register of up to 9 qubits (Tuna-9 width) whose circuits are written in ZMath's `.zq` circuit language, simulated exactly by ZMath's CPU state-vector simulator, exported to cQASM 3.0 via `zmath emit-cqasm`, and validated on Quantum Inspire's Tuna-9 hardware.
- **Control layer (the "ZMath core"):** the counting, reset, labelling and readout logic implemented *in ZMath Code itself*, with control state held in V14-coded words (z5 typed values, 14-bit stored form). This is the layer where the practical-speed claims live: V14-coded weight storage, V14 kernels, and the ZMath sampler.

The design builds directly on Brady's published findings:

| Source result | Design consequence |
|---|---|
| *Quantum counters* (17 Dec 2026, DOI 10.5281/zenodo.25341807): exact records of counts {0, a, b} need 3 modes only when the counts are distinct mod 3, else **4 modes**; a prime period can force the dimension up (period 7 → 7 modes for {0,1,3}); phase precision is a separate resource from dimension | The counter core uses the paper's **four-mode completion** (phases 0, π, π/t, π+π/t) as its default exact counter. Phase-grid error is budgeted explicitly (per-step phase error η perturbs moments by ≤ b·η) — this matters on Tuna-9, whose rotations round to multiples of π/36. |
| *When a Second Reset Changes the Verdict* (12 Dec 2026): a reset that is idempotent and mirror-commuting can still merge checked/rejected verdicts after a phase step; only validators whose h₁ and h₂ rows are both the identity preserve the first verdict under every word | The chip's reset protocol is **anchored**: boundary verdicts are fixed, and verdict stability under reset–rotate–reset is a prespecified test (P6 below), not an assumption. |
| *Changing wall / Three tests on Tuna-9* (17–20 Dec 2026): Direct beat Pair beat Fixed on hardware (72.29% vs 56.89% vs 42.51%; replication: Direct 93.55%, Compressed 79.58%, Fixed 34.34%); the prespecified rule in the first study **failed and was published as failed**; Q7 carries a provider-flagged two-level-system defect (Q7 MAE 0.9389 vs 0.0245–0.0463 for the other wires in the Six Labels run; Q3 also flagged in Three Tests) | The wall circuits are in the hardware batch as a replication arm. **Q7 is excluded from every hardware comparison.** Q3 results are reported separately, never silently dropped. |
| *Six labels suffice* (23 Dec 2026, DOI 10.5281/zenodo.25567741): exactly six messages are necessary and sufficient for zero-error direction-score recovery from V14 differences; Brady's mirror pairing is the unique alphabet-minimising pairing of the 15 | The readout/labelling layer uses the six-label scheme as designed there; the 36 ordered direction comparisons form hardware test H1. |
| *Quantum Seal I–VI* (20–21 Dec 2026): two-basis agreement gate with an 85% floor (an empirical calibration, **not** a security bound), dual-approval release, EA-RAC substance | The agreement gate is reused as a *readout acceptance test* for hardware batches (a batch is accepted for analysis only if the control circuits clear the prespecified floor), with the same honest naming. |
| *Quantumfied* (25 Dec 2026, Academia.edu 184853971): V14 recovered 2,821/2,821 two-flip cases vs triple redundancy's 85.71%; a 5,139,200-weight file recovered byte-identical after per-word two-flip damage; ZMath sampler beat Qiskit Aer in 6/6 timed cases (7.5×–234.0×) while a cached NumPy sampler beat both; a direct classical counter **won** the counting task | ZChip's P1–P3 are independent replications/extensions of exactly these three results, with the NumPy sampler and the classical counter kept in as controls — because the original paper printed them, and so will this one. |

## 2. Architecture

### 2.1 Quantum layer (`.zq` circuits)

- Written in ZMath Q (`.zq`): gates `h, x, z, s, t, rx, ry, rz, cx, cz, swap`, compound `bell`, `ghz`; V14-native `zry q k` / `mirror q k` rotations by θ(k) = π(2k−31)/32; `orient`/`unorient` for the six direction states (+X, −X, +Y, −Y, +Z, −Z).
- Width: 1–9 qubits for hardware-matched circuits (the `.zq` simulator itself supports 1–14).
- Blocks:
  - **Counter core** — the four-mode exact counter from *Quantum counters*, realised as controlled phase accumulation; counts {0, a, b} for prespecified (a, b) pairs.
  - **Reset block** — anchored reset per §1; verdict stored classically in a V14 word.
  - **Wall block** — the three-site changing-wall circuits (Fixed / Pair / Direct) from the Tuna-9 papers.
  - **Direction block** — `orient`/`unorient` pairs realising the 36 ordered direction comparisons of *Six labels suffice*.

### 2.2 Control layer (`.zm` programs)

- All control state (counter verdicts, labels, weight-file metadata) is held as **z5 typed values / raw V14 words**, using `valid14`, `from14`, and `recover14` (unique recovery within Hamming distance ≤ 2; strict rejection otherwise).
- The four-lane MAC datapath (`clear/mac/sync/lane`, `pack5`, `zdot`) is the kernel under test in P3 — the same datapath pattern as `examples/chip.zm` in the ZMath-Code repo (two-qubit parity feature read by a four-lane classifier).
- Weight storage for the LLM arm: signed values in −15..15 quantised per row (the *Quantumfied* scheme), each stored as one V14 word via `pack5`.

### 2.3 Export path and its known limits (blockers, found in the repos)

From `docs/Q.md` and `docs/SYMBOLS.md` of ZMath-Code 0.1.8 — these constrain the design and are stated here so no later result quietly routes around them:

1. **`emit-cqasm` does not route.** It expands CX as H–CZ–H on the target and emits `b = measure q`. Any circuit whose two-qubit pairs are not native to Tuna-9's connectivity will fail or be rejected at the provider; circuit pairs must be chosen on connected qubits.
2. **Tuna-9 rounds rotations to multiples of π/36.** The axis rotations (`orient`) lie on that grid; **V14 angles θ(k) generally do not** and will be rounded by the device. Hardware V14-angle results therefore measure the *rounded* angles; the rounding error is part of the prespecified error budget (cf. the b·η bound in *Quantum counters*), never corrected post hoc.
3. **Local simulation has no noise model and no intermediate collapse.** Local-vs-hardware differences are device noise by construction; the local simulator is the *exact* reference, not a noise prediction.
4. **`seed`, `probs`, `v14` lines have no hardware effect**; shots are set at the provider, not in the exported file.
5. **`.zq` width cap is 14 qubits**; local shot draws are capped at 1,000,000 per run.
6. V14 storage costs **2.8× the bytes** of dense 5-bit packing (56 vs 20 bytes per 32 values, SYMBOLS.md). Any speed or recovery win is reported next to this cost, always.

## 3. Prespecified test protocol

*Frozen on 25 December 2026, before any ZChip run. Any change after first results are seen must be logged as an amendment with the reason, and the original criteria still reported.*

**General rules (Brady's standing rules, restated as protocol):**
- **Losses are published beside wins**, in the same table, in the same ink.
- **A direct classical method is a mandatory control** wherever a quantum or V14 method is claimed to be fast or good. If the classical control wins, that is the headline.
- All timings: same machine, median of 11 runs after 1 warm-up, versions pinned and printed. Primary dev machine: this VM (1.5 shared CPUs, 6 GB RAM) — chosen deliberately so results are reproducible on modest hardware; Brady's PC is the fallback for anything that does not fit, and any such move is logged.
- Correctness is always checked against an independent reference (exact state-vector or exact integer arithmetic), never against the system under test itself.

### P1 — Simulator speed: ZMath vs Qiskit Aer (headline replication)

- **Systems:** ZMath 0.1.8 simulator (`.zq`/`qsample`) vs Qiskit Aer (version pinned at first run and printed) vs **cached NumPy sampler** (mandatory control, because it beat both in *Quantumfied*).
- **Circuit set (fixed):** Bell-2; GHZ-5; GHZ-9; the 36 direction comparisons (9 qubits, one comparison circuit each, as in *Six labels*); the three wall circuits (Fixed/Pair/Direct); the four-mode counter at (a,b) ∈ {(1,3), (1,6)}.
- **Workloads:** exact probabilities once per circuit; sampled histograms at 8,192 / 65,536 / 262,144 shots.
- **Metrics:** wall time per workload (median of 11); max |Δp| between each sampler's histogram and the exact distribution; bin-by-bin agreement count.
- **Pass/fail, stated now:** the replication is *supported* if ZMath's median time is below Aer's on a majority of the sampling workloads **and** all histograms agree with the exact distribution within sampling error (every bin within 3σ). It is *refuted* otherwise — including if the NumPy control beats ZMath, in which case the printed headline is the NumPy result.

### P2 — V14 fault recovery vs triple redundancy, full weight file (headline replication)

- **Arms:** (a) V14 (14 bits/value); (b) triple redundancy — each 5-bit value stored three times, majority vote (15 bits/value); (c) dense packed 5-bit (no protection; floor control); (d) RM14 reference table (same minimum distance 6, from SYMBOLS.md; included because it beat V14 on six-flip patterns, 224 vs 672 misses of 96,096 — V14 does not get to hide from its strongest sibling).
- **Damage model:** every value in the file damaged by exactly two bit flips, all C(bits,2) patterns per word where feasible (91 per V14 word — the *Quantumfied* design), else a prespecified seeded sample of 10,000 words × all 91 patterns; plus a separate one-flip and three-flip sweep (three-flip expectation: detection, not recovery).
- **Metrics:** fraction of values recovered exactly; fraction detected-but-unrecoverable; fraction silently wrong (the number that matters most); total file bytes per arm.
- **Pass/fail, stated now:** V14's claim is *supported* if its exact-recovery rate exceeds triple redundancy's at equal-or-fewer bits, with silently-wrong = 0 for V14 at ≤2 flips. Any silently-wrong V14 case at ≤2 flips refutes the recovery claim as stated and gets printed.

### P3 — LLM angle: a small real model in V14-coded weights

- **Model:** one small real model, fixed before encoding: a ≤ ~10M-parameter model whose weights quantise to signed −15..15 per row without destroying its task behaviour. Default candidate: the digit model already in the ZMath-Code repo (`models/digit.zm`, `models/optdigits.v14`) for the kernel tests, plus one small transformer trained or taken as-is for the end-to-end test; the exact checkpoint and its SHA-256 are recorded in the run log before any measurement.
- **Tests:**
  - **Lossless:** encode → decode round trip must be **byte-identical**; model outputs (argmax on a fixed 60-prompt suite, the *Quantumfied* suite size) identical before and after V14 storage.
  - **Fault detection:** inject the P2 damage into the stored file; the decoder must flag or exactly recover every damaged word at ≤2 flips; report how many damaged weights reach the model *undetected* (target: 0).
  - **Kernel speed:** the model's matrix–vector products run as (i) ZMath `zdot` (V14-coded), (ii) naive scalar loop in the same language/runtime, (iii) NumPy int8/float reference (control). Metric: median wall time over the model's full inference pass on the fixed prompt suite, 11 runs after 1 warm-up.
- **Pass/fail, stated now:** the LLM claim is *supported* if round trip is byte-identical, undetected-damaged = 0, and `zdot` beats the naive baseline. Whether it beats NumPy is reported either way; losing to NumPy is a printed result, not a failed project.

### P4 — Classical counter control (mandatory)

- The counting task of the counter core, implemented as a direct classical counter (plain integer arithmetic, no quantum layer, no V14), timed on the same inputs as P1's counter circuits and P3's control flow.
- **Stated expectation, in advance:** based on *Quantumfied*'s printed result, the classical counter is expected to win on wall time. If it does, the paper says so in the abstract. The quantum counter's claim is then about *state dimension and phase structure* (the *Quantum counters* results), not speed.

### P5 — Hardware validation, Quantum Inspire Tuna-9

- **Backend:** Tuna-9 only. **Q7 excluded from all comparisons** (provider-flagged TLS defect). Q3 reported separately. No IonQ submissions in this project (standing rule: IonQ wording/submissions go through Vadim).
- **Batches (details in SHOTLIST.md):** H1 directions (36 comparisons × 9 wires, Q7 omitted → 36 × 8), H2 wall replication (Fixed/Pair/Direct), H3 counter readout, H4 bit-order/identity controls.
- **Shots:** 32,768 per job unless stated; total hardware budget for batch 1: ≤ 400,000 shots (Brady's authorised envelope from the Quantumfied session).
- **Metrics:** per-comparison MAE vs exact values; agreement-gate floor on control circuits (H4 must clear 85% agreement in both bases before H1–H3 numbers are analysed — the Quantum Seal gate reused as a batch-acceptance rule, named as a calibration, not a security bound); drift-cancelling contrast c = (1,−1,−1,1)/2 across repeated blocks, per the Three Tests method.
- **Pass/fail, stated now:** hardware validation is *supported* if calibrated MAE ≤ 0.02 on H1 (the West Burton study achieved 0.00650 calibrated; 0.02 is the prespecified bar, set looser because V14 angles are rounded to the π/36 grid) and Direct ≥ Pair ≥ Fixed ordering is *tested, not assumed*, on H2 — any ordering is publishable.

### P6 — Reset-verdict stability

- Implement the anchored reset of §2.1; enumerate the h₁, h₂ rows for the chip's validator; run reset → phase-rotate → reset sequences over all inputs.
- **Pass/fail, stated now:** *supported* iff both rows are the identity (first verdict preserved for every input and every word), per Proposition 1 of the phase-reset paper. Any verdict merge is printed with its shortest witness word (expected length 3–4 if one exists).

## 4. Claim boundaries

**This project MAY claim, if and only if the prespecified tests support it:**
- V14-coded storage recovered a specified weight file under a specified damage model at a specified rate, at 14 bits/value, next to the 2.8× storage cost.
- ZMath's simulator was faster or slower than Qiskit Aer, by stated ratios, on a stated circuit set, on a stated machine, with the NumPy control's result in the same table.
- A small model's weights survived V14 storage losslessly and its outputs were unchanged on a stated prompt suite.
- On Tuna-9, stated circuits produced stated agreement with exact values, with Q7 excluded and the exclusion disclosed.

**This project may NOT claim:**
- That ZChip "beats classical computing." A simulator-speed result is a *software* result about two classical programs; a counter result is about state dimension. Neither is quantum advantage, and the phrase is banned from ZChip outputs unless a prespecified comparison against the best classical method wins on the metric prespecified for it — and even then the claim is scoped to that task and metric.
- Quantum error correction for V14. V14 protects *classical stored words* against bit flips; it does not correct errors in a quantum state.
- That V14 replaces binary arithmetic. Per Brady's approved boundary (20 Dec 2026): **V14 is a new binary encoding, format and instruction set on ordinary processors** — not a replacement for binary arithmetic, not a new physical bit.
- Any security bound from the 85% agreement floor. It is an empirical calibration (Quantum Seal's own papers state the same).
- Any desk-sized-hardware conclusion. ZChip is a *simulated* processor plus a hardware validation of small circuits; cryogenics and control electronics are out of scope, exactly as Codex's Quantumfied session stated honestly.
- Priority or novelty beyond the evidence: the counter dimension results rest on the Dutkay–Haussermann criterion and Tao's uncertainty principle, cited in the source paper; the composition and the V14 application are Brady's.

## 5. Build order (what can be done today, on this VM)

1. **Today, local, no accounts needed:** P2 fault-recovery harness and P3 lossless/kernel tests (pure ZMath + Python/NumPy controls; sized to fit 6 GB RAM). P1 simulator timings (ZMath binary + a pinned Qiskit Aer install).
2. **Today, local:** P6 reset-stability enumeration (small finite check).
3. **Next, hardware:** P5 batch 1 via Quantum Inspire (requires Brady's signed-in browser session for job submission — flagged to the parent agent; nothing is submitted by this design lane).
4. P4 classical control is built alongside P1, not after it.
