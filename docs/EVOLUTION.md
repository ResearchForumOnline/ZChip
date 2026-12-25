# ZChip — Evolution Register

Project law and living scoreboard for ZChip (Shafaet Brady Hussain).
Every certified result is recorded here as a champion. Champions exist to be beaten.

---

## 1. The doctrine

**Results are baselines, not trophies.** The moment a result is certified, it stops
being an achievement and becomes the number the next round must beat.

- **Every evolution round prespecifies against the current champion before it runs** —
  the comparison, the metric and the pass bar are written down first, in the round's
  own spec file. No round is scored against a bar invented after the fact.
- **A round that fails to beat the champion prints why, and what changes next.** A loss
  is data. It is published in the same ink as a win, with the diagnosis attached.
- **Both the code and the agent evolve.** A round may change the implementation, the
  method, or the operator's own process — process lessons are recorded in §4 with the
  same standing as numerical results.
- **The loop ends only two ways:** Brady calls a halt, or a physical or mathematical
  limit is *proven* — not merely observed. "We have not beaten it yet" is a state of
  the work, never a conclusion.
- **THE THREE-ATTEMPT RULE** (Brady, 25 Dec 2026: "need to try at least 3 times to
  improve and achieve value or nobody will use zchip auto"). No score, certificate
  candidate, or product value claim may be retired, abandoned, or declared at its
  limit until at least **three genuinely distinct improvement attempts** have been
  made and recorded in the attempts ledger below. A retry of the same approach does
  not count as a distinct attempt. After three distinct attempts, retirement *still*
  requires either a proof of the limit or Brady's word — three failures alone retire
  nothing.

### Attempts ledger (seeded 25 Dec 2026)

| Target | Distinct attempts so far | Status |
|---|---|---|
| Scrub 11% gap (vault scrub vs raw LUT pass) | 1 — P9 optimisation of his decode path (in flight) | Open |
| Sampling crown (cached multinomial) | 2 — P8 bridge arm (1); P9 large-shot push (2, in flight) | Open |
| F′ distance-7 obstruction | 4 — P10 annealing (1); Round 3 constructive search (2); Round 4 spectrum-shaped search (3, P17); Round 5 global exact methods (4, P19 — in progress) | Open — **three distinct attempts reached without the x7 ≥ 162 construction.** Round 4 (P17): shaped tabu + strict RSDH plateaued at exactly 4 violated CSP pairs in all three pools (incl. the extended odd pool {3,5,7,9,11}), residuals concentrated on the need6 exact-distance-6 web. Per the three-attempt rule this target may now be retired only by a proof of the limit or Brady's word: Round 3's Claim B0 (crown impossible in F′ — landed in `P12.md`: x6 ≥ 144 for every F′ code, so S6 ≥ 288 > 224) bounds S6, not the construction's attainability — no proof covers this target yet, and no word has been given. **Fourth attempt commissioned by Brady 25 Dec 2026** ("do 4th attempt go large… max everything"): Round 5 (P19) attacks the pure existence question (x7 = 256) with global methods only — whole-CSP CP-SAT, half-code decomposition, design-theoretic seeds, obstruction mining — over the complete parity pools. **Not retired.** |
| Six-flip composite improvement (F′ adoption under the frozen P14 criterion) | 2 — P10 annealing + P14 uniform grid (1); P15 per-role assignment (2) | **Champion changed; R3 ADOPTED as the stock configuration by Brady's decision (25 Dec 2026)** — P15's R3 composite (V14 on HI50s / F′ on LO50s) is a solid win under the frozen criterion on both scorings (S6 −11.01% file-exact, S6full +1.49% within tolerance). **Integration EXECUTED 25 Dec 2026** (execution lane): the v2 artefact is generated and verified on the artefact itself (round trip 596,049,920 values, 0 mismatches, 0 rejected; P15's ledgers reproduced exactly from the artefact's own histogram; P3b scale control re-run on the artefact's armoured table — 980,000 + 47,530,000 recovered, 0 silent); the apps scrub role-aware with counters split by assigned codebook (self-tests zchip-auto 23/23, zchip-server 37/37; dist binaries rebuilt). The three issued certificates were re-measured on the R3 form under loadavg 10–23: encode 5.22×, decode 8.92×, cold load 6.50× against recorded 1.77× / 1.92× / 3.32× — all beyond the 5% band, so no entry was amended; the "re-verification on R3 form pending" annotations stand and a quiet-window re-measure is the outstanding step. The uniform-form artefacts remain untouched as the measured basis of P8/P11 and the quiet-window results |
| Family-F six-flip optimum gap [628, 640] | 4 — P10 search (1); Round 3 exact methods (2); Round 4 spectrum-shaped search (3, P17); **Round 5 global attack (4, P18) — IN PROGRESS, commissioned by Brady 25 Dec 2026 ("do 4th attempt go large")** | Open — three distinct attempts reached without closing the gap; the fourth is running. Round 4 (P17): RSDH greedy and RSDH+backtracking completed 0 codes (stall at 11–13 of 16 orbits); seeded tabu held badcross 48; the 640 incumbent gained exact certificates — MWIS-optimal completion (cost 48) fixing either group, and no improving group-preserving ≤2-orbit exchange. Round 3 (P12) landed the proven floor at **628** (Claim A0 machine-checked), so the gap is [628, 640]. Round 5 (P18, prespecified in `results/P18-spec.md`) attacks with genuinely global machinery only: ≥3-orbit exchange with exact completion, a mass A-geometry sweep (≥10,000 A-groups exactly completed), a joint two-group CP-SAT formulation (dual bound = floor evidence), and a spectral sharpening of the floor argument. Per the three-attempt rule this target may be retired only by a proof of the limit or Brady's word — after attempt 4 as before. **Not retired.** |
| Large-matrix cells (NumPy) | 3 — P8 matrix (1); P13 envelope mapping (2); P16 Psumbook (3) — CodeGEMM's table-gather adapted to V14 (RESEARCH-SCAN-2 #1): no cell taken. In-engine it beats stock zdot at scoring len 128–256 (3.4×/3.9×) but not NumPy, loses to stock at the len-64 anchor, and is execution-budget-blocked at len ≥512 and matvec ≥1024×3072; on matvec it loses to stock zdot on both routes. Host-side arm cleared the ≥10% bar on contended-day medians at len 64/256 only, below the confirmation standard (P13's quieter NumPy figures beat it). Next distinct attempt would need a fused builtin-level gather, per P16's router conclusion | Open |
| Agent-scale scoring envelope (C17 S4 certificate) | 3 — P8 (1); P13 (2); corrected quiet-window anchor re-run (3) | **CLOSED as measured — suspension resolved, NOT restored.** Attempt 3 landed (Kaggle "ZChip Quiet Window" Version 2, 25 Dec 2026, read from its downloaded output files): NumPy wins the anchor in both sessions on the full-pass construction — session 1: fast-gen 0.0014304679 s vs f32 0.0010253927 s / i64 0.0011774855 s; session 2: fast-gen 0.0014488180 s vs f32 0.0012174780 s / i64 0.0014691065 s; verdict_full_pass "numpy" in both, gate checksums 8005 throughout, `candidacy_restored = false`. S4 was never issued and never listed; no certificate action. The envelope's remaining route is a fused builtin-level gather in the engine — the `zgather` proposal (`~/workspace/zchip/ENGINE-PROPOSAL-psumbook.md`) — a new attempt only if the engine gains the builtin |
| Cold-load / funnel codec crowns (held by ZMath paths) | — | Held — defence attempts are counted when a rival or a regression challenges them |

---

## 2. Champion register

Seeded 25 Dec 2026 from Stage L / P3b (`~/workspace/zchip/zchip/results/`),
all headline claims independently red-team verified in `VERIFY.md`.

| Metric | Champion value | Champion holder | Challenger / note | Date |
|---|---|---|---|---|
| V14 recovery at ≤2 flips (14 bits/value) | **100% recovered, 0 silently wrong** (2,912/2,912) | V14 (Brady's code) | Triple redundancy: 85.71%, 480 silent, at 15 bits — beaten on protection *and* size | 25 Dec 2026 |
| Silent decodes at 6 flips (exact landings, S6) | **224 of 96,096** | **RM14 table** — *sits outside the mirror families* | V14: 672. P10 (Round 2) proved the crown **unreachable inside the strict V14 family F** (constant weight 7 + mirror law); P12 (Round 3) raised the proven family floor to **S6 ≥ 628 for every member of F** (the balanced-B refinement: the Bessel complement is 3-dimensional, not 4), so 224 is mathematically out of reach for any family member — and V14's 672 sits within **7.0% of its family's proven best-possible**. P12 also proved the crown unreachable from the wider family F′ (mirror law only): **S6 ≥ 288 for every F′ code** (counting + Gram-rank bound; the Round-2 "≥162 distance-7 pairs" identity is superseded — the x7 ≥ 162 construction itself remains an open existence question). Best verified challengers (guarantees G1–G3 hold: 2,912/2,912 at ≤2 flips, 0 silent at 3 flips): F variant **640** (family optimum lies in [628, 640], unresolved); F′ variant (mirror law only) **524**. **Guard metric S6full (full-decoder six-flip silent count): V14 34,720; F 34,944; F′ 35,756; RM14 20,832 — both challengers are slightly *worse* than V14 itself, so neither is a drop-in improvement; V14 remains the family's champion on S6full** | 25 Dec 2026 |
| Stored-model configuration, six-flip ledger (P14 criterion, file-exact Scoring B) | **S6 598.0 / S6full 35,237.9** | **Per-role composite R3 (P15)** — V14 on the 196,551 highest-sensitivity rows (50.0002% of model sensitivity), F′-524 on the remaining rows; scales V14-armoured, decoder unchanged | Stock uniform V14: 672.0 / 34,720.0 — beaten under the frozen criterion on both scorings (S6 −11.01%; S6full +1.49% ≤ 2% tolerance). **Adopted as the stock configuration by Brady's decision (25 Dec 2026)**: the stored form now carries the per-role assignment (ARCHITECTURE.md amendment, stored form v2 — hash-pinned role map, wrong-codebook words invalid for their row, scrub counters split by assigned codebook); the uniform-form artefacts are retained untouched as the measured basis of P8/P11 and the quiet-window results. **Integration executed 25 Dec 2026:** the v2 artefact (`zchip/r3/`) is generated and verified on the artefact itself — full round trip 596,049,920 values, 0 mismatches, 0 rejected, decoded SHA-256 equal to the payload hash; the file-exact ledgers reproduced from the artefact's own payload histogram (S6 598.017, S6full 35,237.9 — the exact P15 figures); the P3b scale control re-run on the artefact's armoured scale table (armour round trip bit-exact; 980,000 1-flip and 47,530,000 2-flip patterns recovered, 0 silent). The apps' vault is role-aware (wrong-codebook words invalid for their row; counters split by assigned codebook; self-tests zchip-auto 23/23, zchip-server 37/37; dist binaries rebuilt — hashes in PACKAGING.md). The three issued certificates were re-measured on the R3 form under heavy contention (loadavg 10–23 on the shared reference VM): funnel encode 5.22× and funnel decode 8.92× against the recorded 1.77× / 1.92×, cold load 6.50× against the recorded 3.32× — every gate exact on every rep, but all three ratios beyond the 5% band of the recorded values (the single-process rival/control arms inflated 5–14× over their recorded medians while the 4-process kernel arms inflated 2–6×), so **no certificate entry was amended**: the "re-verification on R3 form pending" annotations stand, and the outstanding step is a quiet-window re-measure (the VERIFY-P8 remedy). Per-codebook standings unchanged (uniform F′ still fails (iii) at +2.98%; R1, F′ on the sensitive rows, failed the file-exact confirmation by 0.757 counts and is printed as not-a-win in P15) | 25 Dec 2026 |
| Scale-fault silently-wrong count at ≤2 flips | **0** (980,000 + 47,530,000 cases; 0 also at 3 flips in 1,520,960,000 patterns) | V14-armoured scales (P3b) | Pre-armour state: 320,000/320,000 silent at 1 flip — see Round 0 | 25 Dec 2026 |
| Whole-model V14 round trip | **596,049,920 values, 0 mismatches** (ZBA-Mobile-0.6B, whole model) | ZMath pipeline (P3) | Verified in full by the red team, plus CLI arm SHA-256 match | 25 Dec 2026 |
| zdot kernel vs naive ZMath loop (named workload) | **2.12×** (25.33 ms vs 53.76 ms) | ZMath path (zdot) | On a real 1024×3072 matrix the naive loop matched zdot — shape-dependent; open target | 25 Dec 2026 |
| zdot vs NumPy (same workload) | **1.85 ms** | **NumPy** | zdot 25.33 ms — **ZMath is the challenger**; primary P8 target | 25 Dec 2026 |
| Simulator sampling speed (132 workloads) | Fastest on **132/132** | **Cached NumPy sampler** | Sub-title: ZMath beat Qiskit Aer on 132/132 (1.64×–492×) — the Quantumfied claim independently replicated; the headline belongs to NumPy by the protocol's own rule | 25 Dec 2026 |
| Sampling (§B, P8) | Fastest on **all cells** | **Cached multinomial** | Sub-title: his bridge arm beat the per-shot NumPy sampler at dir02 large shot counts (2.09 vs 92.8 ms at 262k; 5.16 vs 312.8 ms at 1M) — a simulator-vs-simulator win; the multinomial does not simulate anything, and the cell still belongs to it | 25 Dec 2026 |
| Vault scrub throughput | **54.3M words/s** (raw LUT pass) | **Raw LUT pass** | His cli-decode: 48.5M words/s = **0.89× — the 11% price of the guarantee**; the LUT pass never parses his container. In GB/s over the stored bytes: SHA-256 **0.386 GB/s** vs scrub **0.136 GB/s** — the checksum detects only, the scrub validates every word and recovers the payload. On GPU-resident weights the crown is ours — see the GPU-resident scrub row below (P11 G3) | 25 Dec 2026 |
| Vault scrub, GPU-resident weights (P11 G3) | **203,995,918 words/s** (device LUT, 2.922 s) vs host LUT 88,886,901 words/s (6.706 s) = **2.30×** | **Device LUT scrub** (PyTorch tensor ops, GPU-resident stream) | **Certificate ISSUED 25 Dec 2026** (live store, 5 valid of 5) on the P11 V4 confirmation run (Kaggle notebook "ZChip P11 GPU" Version 4, scriptVersionId 388080634), replicating V3's **2.41×** in band (3.042 s vs 7.341 s). All gates green on both runs: clean stream 596,049,920 valid / 0 recovered / 0 rejected; damage counters and recovered-stream hash match the host arm exactly; the P2 property holds on the device arm. Machine class Kaggle 2× Tesla T4. **Scope: uniform stored form — re-verification on the R3 (stored form v2) artefact is still owed** | 25 Dec 2026 |
| Cold load, V14-stored ZBA-Mobile-0.6B | **12.99 s** vs GGUF full-dequantise load 43.18 s = **3.32×** (P8, contended VM); quiet-window re-measure **5.42 s vs 20.71 s = 3.82×** | **ZMath V14 path** (champion, P8 §E) | **Certificate ISSUED 25 Dec 2026** (live store, 3 valid of 3) on triple evidence: P8 + VERIFY-P8 (direction and exact gate reproduced; factor compressed to 1.95× under loadavg 9–12) + the quiet-window re-measure (4-core Xeon, 33.7 GB RAM, loadavg 1.63/0.59/0.23, 7 fresh-process reps, both gates exact on every rep) — **3.82× is the factor the Store listing may use**; replicated by a second independent quiet measurement (Kaggle "ZChip Quiet Window" Version 2, 25 Dec 2026, same machine class: **4.83 s vs 18.07 s = 3.74×**, 7 reps, both gates exact on every rep). **Caveat, attached to this row permanently: lazy mmap loaders (llama.cpp style) were not measured; the claim covers the full-dequantise load only** | 25 Dec 2026 |
| Funnel decode (full model file) | **12.28 s** (his CLI, par4) vs NumPy reimplementation 23.60 s = **1.92×** | **ZMath CLI codec** (new champion, P8 §C) | Certificate candidate. The NumPy arm writes fewer bytes (1.19 GB uint16 vs 1.67 GB `.z14`) and still loses — the win is in the transform, not the I/O | 25 Dec 2026 |
| Cold load into GPU memory, V14-stored ZBA-Mobile-0.6B (P11 G1) | **9.944 s** vs gguf-py full-dequantise load 20.433 s = **2.05×** | **ZMath V14 path** (champion, P11 G1) | **Certificate ISSUED 25 Dec 2026** (live store, 5 valid of 5) on the P11 V4 confirmation run, judged under P11-spec Amendment 1's gate (prespecified before the run): elementwise equality with the host float32 values on 1,024 seeded rows — 0 mismatches both arms; max normalised error 0.000134 (ZMath) / 3.77×10⁻⁵ (GGUF) vs tolerance 0.000977 — PASS both arms. V3 measured 2.065× behind the frozen row-sum gate, which failed on both arms (3121.76 / 1.81) and stands recorded in P11.md and G1-DIAGNOSIS.md as a gate artefact (superseded; judges nothing). Machine class Kaggle 2× Tesla T4, Xeon @ 2.00GHz. Uniform stored form — R3 re-verification owed. Lazy-mmap caveat applies as in the CPU cold-load row | 25 Dec 2026 |
| Funnel decode delivering tensors to GPU (P11 G2) | **2.121 s** (NumPy LUT delivery) vs ZMath delivery 5.172 s — ratio 0.410 | **NumPy LUT delivery** — *ZChip loses this cell by 2.44×* | Clean loss, replicated: V3 measured ratio 0.434 (2.30×). Gate device_sum_matches_host true on both runs. Not a certificate candidate in either run; printed as a loss. The input-form asymmetry stands as prespecified (his arm reads the `.z14` container; the rival is given the pre-extracted word stream) | 25 Dec 2026 |
| Funnel encode (full model file) | **26.20 s** (his CLI, par4) vs NumPy reimplementation 46.30 s = **1.77×** | **ZMath CLI codec** (new champion, P8 §C) | Certificate candidate; serial arm also qualifies (1.31×) | 25 Dec 2026 |
| Agent-scale direction scoring (C17 lane, ≤128-length vectors) | **1.37 ms/pass** vs NumPy 1.98–2.10 ms (P8) — **not confirmed by P13; quiet anchor re-run lost to NumPy in both sessions** | **CLOSED — candidacy not restored** (never issued) | P13 re-measured the identical anchor workload: best session tied NumPy, other session gave the cell to NumPy; len ≥128 is NumPy's outright. The prescribed quiet-machine anchor re-run (attempt 3) landed 25 Dec 2026 (Kaggle "ZChip Quiet Window" Version 2, read from its output files): session 1 fast-gen 0.0014304679 s vs NumPy f32 0.0010253927 s / i64 0.0011774855 s; session 2 fast-gen 0.0014488180 s vs f32 0.0012174780 s / i64 0.0014691065 s — verdict_full_pass "numpy" in both, `candidacy_restored = false`. The suspension is resolved and the candidacy closed as measured; the S4 entry in certificates-p8.issuable.json must not be issued. The envelope's remaining route is the `zgather` engine proposal (`~/workspace/zchip/ENGINE-PROPOSAL-psumbook.md`) | 25 Dec 2026 |
| Agent latency, single-prompt classification | **1.66 ms median** (p90 2.63 ms, 101 requests) | **Bridge path** (new metric, P8 §E E4) | New row — no rival contested this metric in P8; the resident agent's interaction quantum is not the bottleneck | 25 Dec 2026 |
| Counter task: classical vs quantum | **~2 µs/task** (classical) | **Classical counter** | Quantum counter ≈4–7 ms per circuit execution. Recorded as a physical-expectation result (prespecified, P4): the evolution target is *narrowing*, not pride | 25 Dec 2026 |
| Tuna-9 wire-0 control agreement (H4) | **0.916 idX / 0.963 bitZ** (2,048 shots each) | ZChip on Tuna-9 | Provisional champion — stands until the full 16-job H4 table lands and the analysis pipeline grades every wire | 25 Dec 2026 |

**Where we are not the holder, in one list:** six-flip silent count (RM14 — now
proven unreachable from inside the V14 family; V14 holds the family's S6full
championship, see the row above),
large-matrix dense algebra — every §A S1–S3 cell (NumPy), simulator sampling
(cached NumPy / cached multinomial), vault scrub throughput (raw LUT pass;
SHA-256 on the GB/s reading), counter speed (classical). These are the
register's open fronts — and Round 1 added four crowns of our own beside
them: cold load, funnel encode, funnel decode, agent-scale direction scoring.

---

## 3. Evolution rounds log

### Round 0 — Scale armour (completed 25 Dec 2026)
- **Champion challenged:** unprotected per-row scale table (P3 finding).
- **Change:** scales decomposed into 5-bit payloads, each stored as a V14 word
  (bijective — lossless by construction), prespecified in P3b before running.
- **Result: champion changed.** Single-bit scale faults went from
  **320,000/320,000 silently wrong → 0**; 0 silent at ≤2 flips across 48,510,000
  tested patterns; all 496,113 scales bit-identical; total model size +0.392%.
- **Standing lesson:** the vulnerability was found by testing, not by review —
  exhaustive sweeps over "boring" components (scales, tables, metadata) are
  mandatory, because faults there are silent by design.

### Round 1 — P8 speed hunt (completed 25 Dec 2026)
- **Champions challenged:** NumPy (zdot head-to-head; simulator sampling),
  SHA-256 (vault scrub), the naive loop on real matrix shapes.
- **Method:** prespecified workload × rival matrix (`results/P8-spec.md`), including
  Brady's C17-backend compiled lanes and app-level workloads (cold model load,
  V14-stored inference throughput, vault scrub GB/s). A workload earns a router
  certificate only by beating *every* rival by ≥10%.
- **Result: four champions changed — all to ZMath paths, all certificate
  candidates under the frozen rules.**
  - **Cold load:** V14-stored ZBA-Mobile-0.6B loads in **12.99 s** vs 43.18 s
    for the GGUF full-dequantise load = **3.32×** (lazy mmap loaders not
    measured — the caveat travels with the crown).
  - **Funnel decode:** his CLI (par4) **12.28 s** vs NumPy reimplementation
    23.60 s = **1.92×**. **Funnel encode:** **26.20 s** vs 46.30 s = **1.77×**.
  - **Agent-scale direction scoring (C17, ≤128-length vectors):**
    **1.37 ms/pass** vs NumPy 1.98–2.10 ms.
- **Champions retained by rivals, printed unchanged:** large-matrix dense
  algebra — NumPy holds every §A S1–S3 cell; sampling — cached multinomial
  holds every §B cell (his bridge arm took the dir02 large-shot sub-title
  against the per-shot NumPy sampler); vault scrub — raw LUT pass 54.3M
  words/s vs his cli-decode 48.5M (0.89×, the 11% price of the guarantee),
  SHA-256 0.386 GB/s vs scrub 0.136 GB/s.
- **Standing lesson:** the bridge is the bottleneck, not the kernel — through
  the JSON bridge ~99% of a matvec pass is request parsing; the compiled
  lanes change the game by 30–300×. Where his engine is resident and
  compiled, it wins; where it is reached through per-request parsing, it
  cannot. Product design follows the measurement.

### Round 2 — targets (prespecified from Round 1's losses)
- **The scrub's 11% gap** to the raw LUT pass (54.3M vs 48.5M words/s):
  close the container-parsing overhead in the cli-decode path until the
  guarantee is free, or prove where the floor sits.
- **Large-shot sampling via the bridge arm:** the bridge already beats the
  per-shot NumPy sampler at dir02 ≥262k shots (44×/61×) but loses the cell
  to the cached multinomial. Target: narrow the multinomial gap at large
  shot counts, or characterise exactly where simulation-vs-sampling stops
  being the honest comparison.
- **The nocopy bridge layout regression (9.4×):** a design flaw to fix —
  the bridge recompiles source per request, so many-small-requests loses
  to few-big-requests (S4 nocopy 0.791 s vs copy 0.0841 s). Rule adopted:
  prefer single-request programs; the layout itself is a Round 2 fix
  candidate.
- **Six-flip crown vs RM14** (carried over): V14's 672 silent decodes vs
  RM14's 224 — the axis where V14 is still the challenger. *Run by the
  coding-theory lane as P10 — see the addendum below.*

### Round 2 addendum — coding-theory lane, P10 (completed 25 Dec 2026)
- **Champion challenged:** RM14's six-flip exact-landing count (224).
  **Result: crown not taken — and inside V14's family, proven untakeable.**
- **The limit, proven (doctrine §1, second ending):** in the strict V14
  family F (constant weight 7 + mirror law), a counting bound gives
  S6 ≥ 448 and a stronger projection (Bessel) bound gives **S6 ≥ 592**
  for *every* member of F. RM14 sits outside the mirror families and
  spends its distance budget on distance-7 pairs the family's even
  geometry cannot have. The 672-vs-224 gap is mostly a theorem about
  the family, not a defect of V14's table: V14 is within **13.5%** of
  its family's proven best-possible.
- **Gap narrowed with verified challengers** (both hold G1–G3
  exhaustively — 2,912/2,912 at ≤2 flips, 0 silent at 3 flips, verified
  by two independent implementations): F variant **S6 = 640** (family
  optimum in [592, 640], unresolved); F′ variant (mirror law only)
  **S6 = 524**, no crown — the obstruction is characterised (a crown
  needs ≥162 distance-7 pairs; extensive annealing found only
  all-even-distance codes).
- **Guard metric, printed:** on S6full both challengers are slightly
  worse than V14 (F 34,944; F′ 35,756; V14 34,720; RM14 20,832).
  Neither challenger is a drop-in improvement; V14 remains the family's
  champion on S6full, and both challengers stay challengers in the P10
  tree only — adoption is Brady's call.

### Round 3 addendum — coding-theory lane, P12 (completed 25 Dec 2026)
- **Family-F floor raised again, by proof: 592 → 628.** The P10 Bessel
  argument charged the B-side projections to a 4-dimensional complement;
  the B vectors are balanced, so their projections live in a
  3-dimensional subspace — one dimension tighter, badcross ≥ 45 at the
  8/8 split, hence **S6 ≥ 628 for every member of F** (split floors:
  7/9 → 636, 6/10 → 660). Machine-checked end to end (P12.md). V14's
  672 is now within **7.0%** of its family's proven best-possible, and
  the family optimum lies in **[628, 640]**.
- **No F code below 640 found — with exact scope.** An exact
  min-cost-clique completion solver (validated: it prices V14's own
  A-group at 48, not V14's 56) exhausted every Hadamard-12 A-group
  (165 at 8/8 with cap 47; 385 at 7/9 and 9/7 with cap 45) and 200
  seeded random orthonormal A-groups (cap 47): every A-side tried has
  optimal badcross ≥ 48. Exhibit: V14's own A-group with an optimal
  B-side is a verified F code at S6 = 640 (ties the champion
  challenger; V14's deficit is entirely in its B half). A general
  A-side with badcross ≤ 47 is not ruled out.
- **The F′ crown is now closed by theorem, not by failure to find.**
  Round 2's identity (a crown needs x7 ≥ 162) is superseded: a combined
  counting + Gram-rank bound, enumerated over every orbit-size split
  and parity assignment, proves **x6 ≥ 144 for every F′ code, hence
  S6 ≥ 288 > 224** — no mirror-law-only code can ever take RM14's
  six-flip title. The obstruction is arithmetic, not search luck.
- **The x7 ≥ 162 construction remains open** (it would still be a
  first: a mirror-closed code rich in distance-7 pairs, S6 in
  [288, 640]). Three methods spent, exact scope in P12.md: exact CSP
  (≈22M nodes), min-conflicts (≈826k steps; best residual 4 violated
  pairs of 120 in both parities), MC-seeded exact completion (both
  seeds' fixed halves *provably* incompletable). Two rigidity facts
  now explain the difficulty: an all-balanced x7 construction is
  impossible by the rank-11 bound, and no construction can saturate
  11 Hadamard-row high parts (verified exhaustively for H12).

### Round 2 addendum — adaptation lane, P15 (completed 25 Dec 2026)
- **Champion challenged:** the stock *configuration* (uniform V14), under the
  frozen P14 criterion — the first round to challenge the configuration rather
  than a single number, as P14 §7 prescribed. **Change:** per-role codebook
  assignment — rows split by P3's SANAI sensitivity ranking; F′-524 placed on
  one component, V14 kept on the other; decoder, tie policy and scale armour
  untouched (P14 proved the decoder axis cannot move the six-flip ledger, so
  the assignment was the remaining lever).
- **Result: champion changed.** Two of three assignments are solid wins on
  both the inherited scale and the prespecified file-exact confirmation.
  The selected candidate is **R3 — V14 on the highest-sensitivity rows
  (HI50s: 196,551 rows, 50.0002% of sensitivity), F′ on the rest**: file-exact
  S6 **598.017 (−11.01%)**, S6full **35,237.879 (+1.49%, inside the 2%
  tolerance)**; all guarantees hold (M1–M4 = 0; full-file round trip
  596,049,920 values, 0 mismatches, every arm). R2 (F′ on the top 50% of
  rows) also wins and is named; R1 (F′ on the sensitive rows — the motivating
  arm) passed the idealised scoring and failed the file-exact confirmation
  by 0.757 counts (−9.89% vs the −10% bar), printed as not-a-win.
- **Structural finding:** V14's per-payload six-flip tables are *constant*
  (s6 = 21, s6full = 1,085 for every payload) — its six-flip exposure is
  payload-invariant under any data distribution. F′'s tables vary by payload
  and its aggregate degrades on the real file (524 → 531.575) — the histogram
  interaction is real, measurable, and was the deciding factor between arms.
- **Standing lesson:** when two components' failure modes are uniformly
  opposed, a composite can satisfy a criterion neither uniform configuration
  can — but only a prespecified file-exact confirmation keeps the composite
  honest, because the idealised mixture arithmetic cannot see the data's
  payload histogram. Candidate only: integration is a separate step, and
  adoption of F′ in any form remains Brady's call (as recorded for the P10
  challengers).

### Round 3 — open problems
- **Close the family-F six-flip optimum gap [628, 640]** — the floor
  now needs either a badcross-45 code meeting the Bessel equality
  conditions (8/8 split, tight frame on the 3-dim complement) or a
  stronger bound; the A-side search space beyond Hadamard/random
  orthonormal groups is the unexplored territory.
- **The F′ distance-7 construction** — a mixed-parity mirror-closed
  code with ≥162 distance-7 pairs (the crown itself is proven
  impossible; the construction is now a pure existence question).
- Expected fronts: hardware-informed simulator refinement (P5/P7 data),
  FAST DRAG pulse arm, SANAI hybrid protection curve extension.

---

## 4. Process lessons — the agent evolving its own method

1. **The .zq 64-state print cap.** ZMath's `.zq` CLI print loop caps at 64 states
   ("Additional states omitted"), which made 24 direction circuits look wildly
   wrong in P1 until the histograms were re-run through the `.zq`→`.zm`
   translation with the cap bypassed. *Rule: never grade a distribution from a
   truncated printout; always confirm the output channel is complete before
   scoring.* (P1.md)
2. **The QI editor fill-doesn't-save quirk.** In the Quantum Inspire portal, code
   entered via the editor's fill action was not saved — four jobs failed with
   parsing errors (1942873, 1942894, 1942952, 1942968) before the working method
   was found: type by individual key presses, then save explicitly. Each failed
   job was retried once and succeeded. *Rule: on this portal, entry method is
   part of the protocol; verify the saved source before running.*
3. **Prespecify-before-run is the anti-hype mechanism.** Every ZChip claim traces
   to a criterion written before the run that produced it (DESIGN.md P1–P6,
   P3b, P7-spec, P8-spec). Where a document's figures conflicted (the P5 shot
   envelope vs the SHOTLIST sum), the discrepancy was flagged in the manifest,
   not silently resolved. *Rule: if it wasn't written first, it isn't a result —
   it's an anecdote.*
4. **The red-team rule: no headline ships unverified.** Stage L's headlines were
   independently re-derived by a separate lane (from-scratch decoder, brute
   force, the author's own binary) before entering this register — all
   reproduced exactly (VERIFY.md). The audit also caught its own shortcut
   briefly "contradicting" a correct census, and documented the trap. *Rule:
   verification is itself verified; a discrepancy indicts the checker first.*
5. **Feed the runner verbatim.** Browser-side submission cannot read granted
   files; circuit contents and figures must be supplied as exact text, in
   batches, with no summarised substitutions for anything character-sensitive.
6. **Engine limits discovered in P8 — they shape the product.** Brady's
   ZMath Code 0.1.8 has hard ceilings the kernels must be designed around:
   a **32-parameter cap** per function (the no-copy layout is built to
   exactly fit it); a **2²⁰-cell allocation cap** on total live vector
   space (a resident 1024×1024 matrix is impossible — kernels stream
   rows); an execution budget of **≈3.1M element-passes per process** in
   native/fast (long work splits across processes, as his own bench
   harness does); a **bridge line-length limit** (request lines die above
   ~1.5–3 MB — bridge chunks are capped at 250k words); and **`zmath
   fast` rejects quantum programs** (`qinit requires the full native
   backend`), so the C17 lane has no quantum arm. *Rule: these limits are
   product requirements, not footnotes — any kernel or router design that
   ignores them is wrong on arrival.* (P8.md §A/§B)

---

*Register maintained by Muse. Entries change only on certified results —
a champion falls when a prespecified round beats it, and the fall is recorded,
never erased.*
