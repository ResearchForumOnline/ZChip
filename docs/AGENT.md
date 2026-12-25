# The ZChip Agent — Design Note

**Status:** Design note. Written 25 December 2026, alongside ARCHITECTURE.md and the frozen DESIGN.md protocol.
**Decision:** Brady — *"it makes sense to have a tiny ai and agent running inside both zchip software's programmes."*
**Companions:** [ARCHITECTURE.md](ARCHITECTURE.md) — editions, router contract, budgets. [DESIGN.md](DESIGN.md) — the frozen P1–P6 protocol, which this note does not touch.

> One agent core ships inside both editions. It is built on the pattern Brady already proved in **Quantumfied**: a small (~5M-parameter) fully offline model, its weights stored in V14-coded form, a keyword/rule fallback for when the model abstains, and one hard rule — **ZMath does all the mathematics. The model proposes; the engine computes and verifies.**

---

## 1. One core, two jobs

The agent core is a single component: the Quantumfied-pattern guide model plus its rule fallback, running on the ZMath engine, weights held in the V14 vault. What changes between editions is only the job description bolted onto it.

### In ZChip Lab — the bench assistant

- **Circuit authoring help:** suggests `.zq` constructions from the certified circuit set (directions, wall, counter, labels), fills in boilerplate, and checks a draft circuit against the known hardware constraints (native pairs only, π/36 angle grid, Q7 excluded) *before* a run is spent on it.
- **Benchmark narration:** while a protocol stage runs, it reports what is executing, which arm is on which run, and where the medians stand — from the harness's own counters, read aloud, not estimated.
- **Anomaly flags:** if a run deviates from its control arm beyond the prespecified tolerance, or a histogram drifts outside sampling error, the agent flags it immediately and marks the batch for review. It flags; it does not quietly discard or re-run.
- **Result drafting:** after a stage, it drafts the result summary — **from the measured numbers in the run archive only**. Every figure in a draft traces to a run file; the agent writes no number it did not read from one.

### In ZChip Runtime — the router's brain and the user's explainer

- **Route proposals:** the agent watches the workload shapes arriving at the bridge and *proposes* routes — but a route takes effect only when the ARCHITECTURE.md §4 contract is satisfied (valid certificate for this machine class **and** a local calibration win). The agent proposes; the certificate decides.
- **Plain-language explanation:** the status page's voice. "Your model file was checked and one damaged section was repaired." "This operation ran on the ZChip kernel — measured 1.8× on your machine." Every such sentence is generated from the local decision log, and every number in it is one the engine measured on that machine.
- **Vault self-checks:** the agent schedules and runs the periodic scrub of the V14 vault inside the idle budget (§3 below), validates words, triggers `recover14` within distance ≤ 2, and reports detected / recovered / rejected counts to the status page — the same three counters as the vault itself.
- **Recalibration prompts:** when periodic idle-time recalibration contradicts a certificate on this machine, the agent disables the route and writes the explanation. It never argues with the user's hardware.

---

## 2. Hard limits — not guidelines

1. **Fully offline.** No network calls, no cloud inference, no telemetry. The model is small enough to live entirely on the user's machine because it was designed to.
2. **Tiny footprint.** The agent (model + fallback tables + scheduler) must fit inside the Runtime's existing budgets in ARCHITECTURE.md §5.3–5.4: the service idle target of ≤ 150 MB RAM, background work capped at 25% of one core and 300 MB, install share well inside the ≤ 60 MB Runtime target. If a proposed model revision does not fit the budget, the revision is rejected, not the budget.
3. **It can never override a certificate.** No route without a valid Lab certificate; no route the local calibration refuted; no un-revoking a revoked kernel. The agent has no write path to the certificate store.
4. **It never routes an uncertified workload.** Whitelist only, exactly as the router contract states. A shape the agent has never seen is a shape it leaves alone.
5. **It makes no numerical claim the engine didn't compute.** The model does not do arithmetic, estimate timings, or quote speedups. Any suggestion that touches a number — a route, a repair, a summary figure — is **recomputed by ZMath before anything acts on it**. If the recomputation disagrees with the model's proposal, the proposal is dropped and the disagreement is logged.
6. **It does not amend the protocol.** The agent is not a decision-maker over DESIGN.md. It cannot change a pass criterion, reclassify a result, or decide what publishes. Publication remains Brady's gate.

---

## 3. Dogfooding — the product protects its own brain first

The agent's own weights are stored in the V14 vault, in the same `.zbp` funnel format, under the same self-checking regime as any user model — per-row quantised, scales armoured, `valid14` on every load. The periodic vault scrub (§1) covers the agent's weights *first*, before user files: if ZChip cannot keep its own brain intact, it has no business checking anyone else's.

**If the agent's weights fail verification** — unrecoverable damage, or a reject from the vault — the agent does not limp on with a corrupted model and does not hide the event. It:

1. drops to rule-based mode (§4),
2. says so on the status page in plain language, with the vault counters that caused it, and
3. keeps every non-model function (routing by certificate, vault checks, logging) running — those never depended on the model in the first place.

---

## 4. Fallback behaviour — degraded but honest, never silently dumber

Following the Quantumfied pattern, the keyword/rule mode is a first-class operating mode, not an error state:

- **Triggers:** the model abstains (low confidence / out-of-vocabulary request), the model is unavailable (failed verification, §3), or the model is still loading.
- **What it does:** the deterministic rule set — fixed responses for narration and explanation drawn from the actual log values, fixed heuristics for anomaly flags (tolerance tables from the protocol), fixed templates for result drafts with the measured figures inserted by the engine.
- **What it never does:** improvise. Rule mode produces less fluent text and narrower suggestions, and the interface labels which mode produced any given output. A user can always tell whether they are hearing the model or the rules.

The Quantumfied precedent is the reason this is safe to ship: on the unseen-question suite the rule fallback scored 45/60 against the model's 55/60 — weaker, published, and honest about the gap. ZChip adopts the same posture: the fallback's limits are printed, not concealed.

---

## 5. What the agent is NOT

- **Not a chatbot bolted on.** It has no general conversation product surface; its language exists to serve the bench (Lab) and the status page (Runtime).
- **Not cloud-connected.** No account, no sync, no remote model. (§2.1)
- **Not a decision-maker over the frozen protocol.** It cannot certify, revoke, publish, or reclassify. (§2.6)
- **Not a second engine.** It computes nothing. Every number it utters was computed by ZMath, and any that wasn't is a bug, treated as one.

---

*End of design note. Implementation follows the ARCHITECTURE.md phase gates: the Lab assistant arrives with Phase 1's certified kernels; the Runtime agent ships only inside the Phase 2 gate. Neither publishes ahead of measured results.*

Shafaet Brady Hussain
ORCID · 0009-0003-3420-7544
