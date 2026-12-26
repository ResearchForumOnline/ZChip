# ZChip — Product Architecture

**Status:** Architecture document. Written 25 December 2026, before any ZChip results exist.
**Author of record:** Shafaet Brady Hussain (TalkToAI). Architecture lane: Muse, at Brady's direct commission.
**Companions:** [DESIGN.md](DESIGN.md) — the frozen P1–P6 test protocol (unchanged by this document; this document may not override it). [SHOTLIST.md](SHOTLIST.md) — execution order. [RESEARCH-SCAN.md](RESEARCH-SCAN.md) — adopted external ideas, each credited to its authors.

> **Product decisions — Brady, 25 Dec 2026.** Brady has settled the product shape, and this document is amended to match:
>
> 1. **Names.** The editions are renamed, mirroring his TalkToAi Code naming. The auto-install consumer programme is **ZChip** (formerly "ZChip Runtime"). The coding edition is **ZChip Code** (formerly "ZChip Lab").
> 2. **ZChip (auto edition).** Install once; it auto-starts with the computer, closes to the system tray, and runs unattended, automatically speeding up the machine using the quantum-simulated AI chip running on ZMath Code. All conservative always-on rules in §5.4 (idle caps, pause on battery/load, off switch, certified workloads only) stand unchanged.
> 3. **ZChip Code (coding edition).** For people who code with ZChip, or who ask their AI to code with it. Its AI integration layer is provider-pluggable — OpenAI's AI, Meta AI, and other providers — with **Claude (Anthropic) explicitly excluded by the product owner** (§3.7).
> 4. **Licensing.** ZChip is open source but **not free for commercial use**: source-available under noncommercial terms; commercial use requires a paid licence from Brady. See §10, including the licence boundary with the underlying Apache-2.0 ZMath Code.

> **Brady's product goal, verbatim:** *"i want zchip to run on computers all over the world and it auto speeds up their system using quantum simulated ai chip but you need to design that first… that is the real goal sir not theatre real advancements."*
>
> This document is the design. It is deliberately written so that every sentence about speed traces back to a measurement the frozen protocol can produce — and so that anything the protocol cannot certify is listed, in §8, as a claim we will not make.

---

## 1. Two editions, one engine

ZChip ships as two editions of the same engine, for two different people.

| | **ZChip Code** | **ZChip** |
|---|---|---|
| Who it is for | People who code with ZChip, or who ask their AI to code with it: developers, researchers, Brady himself, collaborators, reviewers | Ordinary computer users who will never write a line of ZMath |
| What it is | The coding edition: ZMath Code 0.1.8 with the ZChip circuit set, benchmark harnesses, result archives, and a provider-pluggable AI integration layer (§3.7) | The auto-install edition: install once, auto-starts with the computer, closes to the system tray, and runs unattended as a quiet background service with an auto-router |
| What it does | Authors `.zq` circuits, runs the frozen P1–P6 protocol, produces and publishes benchmarks, certifies workloads; AI assistants connected through §3.7 author and test code through the same engine | Detects certified workloads on the user's machine and runs them through the certified ZMath kernels; everything else runs exactly as before |
| User interaction | Full CLI / Studio / shell — this is a workbench, with AI help on tap | Install once. One tray icon, one status page, one off switch. No quantum knowledge needed, none assumed |
| Publication rule | Results publish only when measured (Brady's standing gate) | A workload enters ZChip's router **only** after ZChip Code has certified it (§6) |

ZChip Code is where truth is made. ZChip is where certified truth is delivered. ZChip can never contain a claim, a kernel route, or a number that ZChip Code did not produce first.

### 1.1 The engine constraint — non-negotiable

**Both editions run on Brady's ZMath Code and his V14 binary systems as the core engine. This is a design principle, not an implementation preference, and it is not open to later revision by convenience.**

Concretely, "built on ZMath Code" means:

| Component | What it is built on |
|---|---|
| **Kernel library** | ZMath Code's own code paths: the funnel layout machinery, the four-lane MAC datapath (`clear/mac/sync/lane`, `pack5`, `zdot`), the native optimising backend that emits C17 (`zmath fast` / `zmath native`), and the `zmath emit-bytes` byte-kernel path. Kernels are `.zm` programs compiled by Brady's compiler — not reimplementations in NumPy, BLAS or any other library. |
| **V14 weight vault** | Brady's V14 codebook itself: the 32-word table, `valid14` / `from14` / `recover14`, the mirror law W(31−r) = W(r) XOR 0x3FFC, z5 typed values, and the funnel split/join file format (`.zbp`). No substitute error-detecting code may be swapped in. |
| **Simulated QPU layer** | ZMath Q: the `.zq` circuit language and its exact CPU state-vector simulator, `qsample`, `orient`/`unorient`, `zry`/`mirror`. No external simulator (Qiskit Aer or any other) is ever in the runtime path — Aer appears only as a *benchmark opponent* in the ZChip Code edition, under P1. |
| **Control layer** | ZMath programs (`.zm`) holding state in V14 words, per DESIGN.md §2.2 — the counter, anchored reset, labels and readout logic are written in Brady's language, on Brady's VM. |
| **Interop surface** | ZMath Code's own surfaces: the JSON bridge (`zmath bridge`), the host bindings (Python / JS / TS), and the MCP server (`zmath mcp`). ZChip talks to host applications through these, not through a new private API. |
| **Updates** | Brady's existing release pattern: versioned archives with SHA-256 checked against a release manifest, per-user install, no administrator privileges — the pattern ZMath Code 0.1.8 already ships (`install.ps1` / `install.sh`, GitHub releases, Microsoft Store). |

**Where external libraries may appear:** only at the edges — OS packaging and signing, the installer shell, the tray/status UI toolkit, TLS for the update channel, and the llama.cpp-class host engine that a user's LLM application already uses (ZChip accelerates *storage and kernel operations around* such engines; it does not replace them, see §5.2). An edge library may never compute a V14 word, simulate a qubit, or decide a route. If a future contributor proposes replacing a core component with a generic library "because it is faster," the answer is no: a faster foreign core would make the product faster and make it not ZChip. Speed work happens *inside* the ZMath engine, where Brady's compiler already specialises data layout and loops (DESIGN.md §2, PERFORMANCE record of ZMath Code 0.1.2).

---

## 2. Product definition

### 2.1 What the user installs

**ZChip Code** is ZMath Code 0.1.8 plus the ZChip pack: the prespecified circuit set (`.zq` sources), the P1–P6 harnesses, the weight-file tooling, the AI integration layer (§3.7), and the `runs/` archive layout from SHOTLIST.md. A ZChip Code user can reproduce every published ZChip number from the shipped artefacts — that reproducibility is the product.

**ZChip** is a single per-user installer (target ≤ 60 MB installed, §7). The user installs it once; from then on it auto-starts with the computer, its window closes to the system tray, and it runs unattended (§5.4). It contains:

1. the ZMath engine (VM + native kernels) — the same binary lineage as the ZChip Code edition;
2. the **kernel library**: only kernels with a current certificate (§6);
3. the **V14 weight vault**: tools and a background service that store supported LLM weight files in V14-coded form;
4. the **auto-router**: a small always-on detector (§4) plus the host bindings it serves;
5. the **update channel** (§5.5), which delivers new kernels *and new certificates* — and can revoke a route.

### 2.2 First run

- **ZChip Code:** identical to ZMath Code today — `zmath version`, `zmath spec`, `zmath learn`, Studio. The ZChip pack adds `zmath zchip bench` entry points that run the SHOTLIST stages and write into `runs/`.
- **ZChip:** the installer finishes, auto-start is registered, the service starts, and it does exactly three things on first run: (i) benchmarks *this machine* against the shipped reference set (a two-minute, cancellable calibration — router decisions are made against local numbers, not lab numbers); (ii) inventories supported LLM weight files *only in folders the user points it at* — no whole-disk scanning, ever; (iii) shows one screen: what it found, what it can accelerate, what it measured, and where the off switch is. Nothing is converted, routed or uploaded on first run. V14 conversion of a weight file is always an explicit user action (with the original kept until the user deletes it), because conversion changes the user's files and that is never a background decision.

### 2.3 What "auto speed up" means, in engineering terms

It means exactly this, and nothing more:

> ZChip watches for a defined set of **workload shapes** — operations whose inputs match a certified kernel's contract (initially: matrix–vector products over V14-storable integer weights for supported local LLM files; direction-score computations; histogram sampling from the exact simulator). When a shape is detected in a cooperating host application (via the bridge/bindings), the operation is executed by the certified ZMath kernel instead of the host's default path, **only if** the certificate for that kernel is valid for this machine class and the first-run calibration confirmed a win on this machine. The result is checked against the kernel's contract (exact integer arithmetic makes the check cheap: the output must be bit-exact, or the V14 words must validate). Any mismatch, any missing certificate, any expired benchmark — the operation falls back to the normal path, silently, and the incident is logged locally.

Three consequences of that definition, stated plainly:

- **ZChip does not speed up "the system."** It speeds up specific, named operations, by measured amounts, inside applications that integrate the bridge. Marketing language that implies a whole-computer speedup is banned (§8).
- **The router is conservative by construction.** It is a whitelist, not a heuristic. An operation not on the certified list is never touched.
- **Every route is reversible per-operation.** Fallback is not an error path; it is the default state that a certified route temporarily and verifiably replaces.

---

## 3. Component architecture

```
┌──────────────────────────────────────────────────────────────┐
│  Host applications (user's LLM tools, scripts, Studio)      │
│        │  bridge / bindings / MCP  (ZMath Code surfaces)     │
├────────▼─────────────────────────────────────────────────────┤
│  AUTO-ROUTER  (ZChip only)                                   │
│   shape detector · certificate store · local calibration     │
│   per-operation fallback · local-only decision log           │
├────────┬──────────────────┬──────────────────┬───────────────┤
│ KERNEL │  V14 WEIGHT      │  SIMULATED QPU   │  CONTROL      │
│ LIBRARY│  VAULT           │  (.zq engine)    │  (.zm/V14)    │
│ zdot · │  encode/decode · │  exact state-    │  counter ·    │
│ funnel │  recover14 ·     │  vector ·        │  anchored     │
│ kernels│  SANAI hybrid ·  │  qsample         │  reset ·      │
│        │  scale armour    │                  │  labels       │
├────────┴──────────────────┴──────────────────┴───────────────┤
│  ZMATH CODE 0.1.8 ENGINE  (VM · native C17 backend · funnel) │
├──────────────────────────────────────────────────────────────┤
│  HARDWARE BRIDGE (Code-led, opt-in)  │   UPDATE CHANNEL      │
│  emit-cqasm → Quantum Inspire Tuna-9 │   signed manifests ·  │
│  validation only, never in the       │   kernel + certificate│
│  user path                           │   delivery & revoke   │
└──────────────────────────────────────────────────────────────┘
```

### 3.1 Kernel library

The certified kernels, each a `.zm` program compiled through Brady's native backend:

- **`zdot` family** — signed dot products over `pack5`-encoded vectors on the four-lane MAC datapath. This is the P3 kernel: the LLM matrix–vector path.
- **Direction scoring** — `zinner` / `phasedot` / `zalign` over V14 words (the six-label geometry of *Six labels suffice*), for the workloads that consume direction scores.
- **Histogram sampling** — the exact simulator's `qsample` path, the P1 subject. In ZChip this serves simulation workloads requested through the bridge; it is never injected into applications that did not ask for simulation.
- **Funnel transforms** — split/join and the moving-funnel frame skipper, for file workloads in the vault's storage path.

A kernel ships as: source `.zm`, compiled native artefact per platform, a **certificate** (§6), and its benchmark archive. No certificate, no route.

### 3.2 V14 weight vault

The vault stores LLM weights in V14-coded form and serves them to kernels and host engines:

- **Encoding:** signed values in −15..15, quantised per row (the *Quantumfied* scheme); each value one V14 word via `pack5`. Per-row **scale tables are stored V14-coded as well** — the FR-FP4 lesson adopted in RESEARCH-SCAN.md: a fault in a shared scale damages every weight in its group, so scales get the strongest protection in the file, not the weakest.
- **Self-checking reads:** every read validates words (`valid14`); damage within distance ≤ 2 is uniquely recovered (`recover14`); anything further is a strict reject — the vault returns an error and ZChip falls back to the user's original file, never a best guess. Detected / recovered / rejected are three separate counters in the vault log, per the FR-FP4 reporting discipline.
- **Selective protection (SANAI hybrid):** full V14 costs 2.8× the bytes of dense 5-bit packing — printed in every table, never hidden. The vault therefore supports the hybrid arm from RESEARCH-SCAN.md: rows ranked by output sensitivity, top rows V14-coded, the rest dense, with the protection-vs-bytes curve measured in ZChip Code before any hybrid layout is offered in ZChip. A hybrid layout is a *different product claim* from full V14 and is certified separately.
- **Row-syndrome complement:** the real-numbered row check from RESEARCH-SCAN.md (Li et al.) may be added as one extra dot product per row group in the `zdot` path, catching multi-word fault patterns that per-word distance-6 checks miss. Complement, credited — not a replacement for the codebook.
- **Originals:** the vault never destroys the source file. Converted storage sits beside the original until the user removes it.

### 3.3 Simulated QPU layer

The `.zq` engine exactly as in DESIGN.md §2.1: ≤ 9-qubit hardware-matched circuits (simulator supports 14), exact state-vector reference, `orient`/`unorient` direction states, `zry`/`mirror` V14 rotations. In **ZChip Code**, this layer runs the P1/P5/P6 science. In **ZChip**, it is present for one reason: applications that request quantum simulation through the bridge get the certified sampler, with its P1 numbers attached. ZChip's QPU layer is a *service the user can call*, never a background behaviour, and it carries the standing disclosure: **this is an exact classical simulation of a small quantum processor; it is not a quantum processor, and its speed results are software results** (DESIGN.md §4).

### 3.4 Auto-router / detector (ZChip only)

- **Detection:** shape-based, at the bridge boundary. The router sees only operations a host application explicitly offers it through the bindings — it does not intercept other processes, hook system calls, or inspect files outside user-designated folders. This is both an engineering boundary and a trust boundary: a sovereign, local-first product does not surveil its own user.
- **Decision inputs, all local:** the kernel's certificate, the machine-class table, and this machine's first-run (and periodic, idle-time) recalibration. If local calibration contradicts the certificate — this machine is slower on the ZMath kernel — the route is disabled on this machine and the fact is shown in the status page. ZChip Code numbers never overrule a user's own hardware.
- **Budgets:** §7's idle limits are enforced by the router's scheduler: routing work is preemptible, capped, and paused on battery / under load (§7.2).
- **Log:** every routing decision, fallback and vault incident is written to a local, user-readable log. No telemetry leaves the machine by default; an opt-in, off-by-default diagnostics share is a Phase 3 question, not a launch feature (Brady's ethos: the user's machine and files are the user's).

### 3.5 Hardware bridge (Quantum Inspire)

Opt-in, ZChip Code-led, and **never in the ZChip user path**:

- Export via `zmath emit-cqasm` (cQASM 3.0); submission through Brady's signed-in Quantum Inspire session; Tuna-9 only; **Q7 excluded from every comparison** (provider-flagged TLS defect); Q3 reported separately; shots set at the provider; batch acceptance by the 85% two-basis agreement gate on control circuits, named as an empirical calibration, never a security bound (DESIGN.md P5).
- Known limits carried into every hardware result: the exporter does not route (circuits must use natively connected pairs; CX expands as H–CZ–H), and Tuna-9 rounds rotations to multiples of π/36, so V14 angles are measured rounded, with the rounding inside the prespecified error budget — batch H1b exists to price exactly that.
- Purpose: *validation* of the simulated chip's circuits on real hardware, and nothing else. ZChip on a user's machine in another country never contacts a QPU, and no user workload ever depends on one.
- No IonQ submissions in this project (standing rule: IonQ wording and submissions go through Vadim Karpusenko).

### 3.6 Update channel

- **What updates:** engine builds, kernel artefacts, **and certificates** — a certificate update can add a route, narrow a machine class, or revoke a route entirely. Revocation is a first-class, tested operation: if a kernel's benchmark is refuted after shipping (a faster classical baseline appears, a bug is found), the next update removes it from every router, and the release notes say why.
- **How:** Brady's existing pattern — versioned archives, SHA-256 verified against a signed release manifest, per-user install, previous version preserved and restorable (the ZMath installer already preserves prior version folders). Channels: GitHub releases first; Microsoft Store for ZChip once it qualifies (following the ZMath Code and TalkToAi Code listings); Hugging Face for model-side artefacts (vault reference files), matching Brady's existing distribution.
- **When:** updates are user-visible and user-approved by default on the ZChip Code edition; in ZChip, security and revocation updates may auto-apply (they only ever *remove* capability or fix defects), while feature/kernel additions wait for the user's periodic review prompt. No silent addition of new routes.

### 3.7 AI integration layer (ZChip Code only)

ZChip Code is built for two kinds of user: people who code with ZChip themselves, and people who ask their AI to code with it. The second group is served by a **provider-pluggable AI integration layer**:

- **Pluggable by design.** Each AI provider is a plug-in behind one common integration interface (provider key, endpoint, model choice, session handling). Adding a provider is adding a plug-in; no provider is compiled into the engine, and the engine's behaviour is identical whichever assistant is connected — or none.
- **Providers named at launch:** **OpenAI's AI** and **Meta AI**, with the interface open to other providers on the same terms.
- **Excluded by the product owner: Claude (Anthropic).** This is Brady's decision, recorded as such. Context: Anthropic's 8 December 2026 cryptographic-attacks restrictions already limited Claude inside his TalkToAi Code, and Brady has chosen not to offer Claude as an integration in ZChip Code. The exclusion is implemented as a missing plug-in — a product decision, not a technical limitation of the interface.
- **One path for humans and AIs alike.** An AI assistant connected through this layer works only through ZMath Code's own surfaces — the bridge, the bindings, and the MCP server (§1.1) — authoring `.zm` / `.zq` code, running the harnesses, and reading results exactly as a human user does. An AI gets no private API, no shortcut around the frozen protocol, and no ability to certify its own output: benchmarks an AI runs still pass or fail under §6 like any other.
- **ZChip (auto edition) has no third-party AI integration.** Its only embedded intelligence is Brady's own tiny agent model (AGENT.md), running locally. Nothing about the auto edition changes when AI providers come or go.

---

## 4. The router contract (summary)

1. Whitelist only; uncertified shapes are never touched.
2. A route requires: a ZChip Code certificate (§6) valid for this machine class **and** a local calibration win on this machine.
3. Every routed result is verified against the kernel contract (bit-exact output or V14 validation); failure → immediate fallback for that operation and a local log entry.
4. Fallback is instant, silent to the host application, and always available — including a global user off switch that disables all routing while leaving the vault readable.
5. The router never uploads anything, never scans outside user-designated folders, and never routes while paused (§7.2).

---

## 5. Platform plan

### 5.1 Targets

| Platform | ZChip Code | ZChip | Packaging |
|---|---|---|---|
| Windows 10/11 x64 | ✅ (existing 0.1.8 package) | ✅ | Microsoft Store + GitHub release archive; per-user, no admin |
| Windows ARM64 | when ZMath Code ships it | follows ZChip Code | — |
| macOS (Apple silicon first, Intel while supported) | ✅ | ✅ | GitHub release archive; Store (Mac App Store) only if sandbox rules permit the background service — otherwise direct archive with the same manifest checks |
| Linux x64 (glibc mainstream distros) | ✅ | ✅ | GitHub release archive + `install.sh`-pattern installer into `~/.local/bin`; a user-level systemd unit for the service, created only with user consent at install |

The pattern is Brady's existing one — Store listing where a store exists, signed-manifest GitHub archives everywhere, per-user installs — because it already works for ZMath Code and TalkToAi Code and Brady's audience already trusts it.

### 5.2 Host-engine coexistence

Local LLM users already run llama.cpp-class engines. ZChip does not compete with them as an engine; it integrates at two seams those engines expose: (i) **storage** — weight files kept in the V14 vault and decoded on load (with the P3 byte-identical guarantee as the contract), and (ii) **kernels** — integer dot-product shapes offered through the bridge where an integration exists. Where no integration exists, ZChip offers the vault only. Claiming engine replacement would be exactly the kind of overclaim §8 bans.

### 5.3 Minimum hardware and size budget

- **Reference floor:** the DESIGN.md dev VM — 1.5 shared CPUs, 6 GB RAM — is the *minimum* target, deliberately. If it runs well there, it runs well on a modest laptop anywhere in the world. All Phase 1–2 benchmarks are produced on this class of machine first.
- **Memory:** ZChip service idle footprint target ≤ 150 MB; vault decode of a 0.6B-class model (the P3 primary subject, ZBA-Mobile-0.6B-GGUF Q4_K_M at 396.7 MB) must fit alongside its host engine inside 6 GB total.
- **Install size:** ZChip installed target ≤ 60 MB excluding user-converted weight files; ZChip Code ≤ the current ZMath Code package plus ≤ 25 MB of ZChip pack.
- **CPU:** no GPU required, none assumed; kernels are CPU code paths from Brady's backend, as they are today.

### 5.4 Always-on behaviour (ZChip)

- **Auto-start:** at install, ZChip registers a per-user auto-start entry (Windows Run key / macOS login item / user-level systemd unit) — no administrator privileges, no separate user action. From the first reboot onward, ZChip starts with the computer and runs unattended.
- **Close to tray:** closing the status window minimises ZChip to the system tray (notification area); the service keeps running. Quitting entirely is a separate, explicit tray-menu action, and the off switch below stops all routing and background work without quitting.
- **Idle limits:** when routing nothing, the service is event-driven and sleeps; background recalibration and vault scrubbing run only in idle windows, capped at 25% of one core and 300 MB RAM, and yield instantly to user load.
- **Pause rules:** routing and background work **pause on battery** (laptops, below 30% or any battery use for background tasks; user-initiated routed operations from a foreground app may still run, since the user asked), **pause under load** (sustained system CPU > 70% over 30 s), and **pause during fullscreen/ presentation** where the OS exposes that state. Resume is automatic and logged.
- **Off switch:** one visible control (tray/status UI + `zmath zchip runtime off`) that stops all routing and background work immediately; the vault remains readable so no user file is ever held hostage by the switch.
- **Transparency:** the status page shows, in plain language: what is routed, what was measured on this machine, what fell back and why, and the pause state. A user who never opens it loses nothing; a user who does can audit everything.

---

## 6. Performance contract

This is the clause that makes "auto speed up" an engineering statement instead of a slogan.

1. **Every accelerated workload ships with its benchmark.** The benchmark follows DESIGN.md discipline: median of 11 runs after 1 warm-up, same machine, versions pinned and printed, correctness checked against an independent reference, and the mandatory classical control in the same table.
2. **Benchmarks are produced on named reference hardware** — at minimum the reference VM class (§5.3) and Brady's PC, each named in the certificate with full specs. A certificate states: kernel, workload shape and size range, the two medians (ZMath kernel vs best classical control), the ratio, the machine, the date, and the protocol item it descends from (P1/P3/…).
3. **Certificates are published in the release notes** of the version that first routes the workload, with the raw runs archived in the ZChip Code repo's `runs/` layout. Anyone can re-run them; that is the point.
4. **A kernel that loses is removed.** If a re-benchmark — on a new engine version, a new machine class, or a stronger classical baseline — shows the kernel no longer beats its control, the route is revoked by certificate update (§3.6) and the removal is announced in the release notes with the new numbers. Losing a benchmark is a normal, publishable event in this project (Brady's standing rule: losses beside wins, same table, same ink). The P1 protocol already contains the sharpest form of this rule: if the cached NumPy sampler beats the ZMath simulator, *that* is the headline.
5. **No extrapolated numbers.** A certificate covers the shapes, sizes and machine classes measured. The router contains no route for an unmeasured size "because it should scale."

---

## 7. Phased roadmap — every phase gated on measured results

Brady's publication rule governs all phases: **nothing publishes until real results exist.** A phase's gate is a measurement, not a date.

### Phase 0 — The frozen tests (now)
DESIGN.md P1–P6 executed per SHOTLIST.md (Stage L local, then Stage H hardware). **Gate:** results documents exist for P1–P6 with controls in the same tables, whatever they say. *Deliverable:* the evidence base. Nothing else in this document proceeds without it.

### Phase 1 — Kernel library + vault, as a library/CLI (ZChip Code edition ships)
The `zdot` family, direction scoring, histogram sampling and funnel transforms packaged as the ZChip pack for ZMath Code; the vault as CLI commands beside `zmath funnel split/join`; certificates issued for whatever passed Phase 0. **Gate:** at least one kernel (expected: `zdot` per P3, fault behaviour per P2) holds a certificate — i.e., beat its naive/classical control under the protocol, with silently-wrong = 0 where the protocol demands it. If nothing certifies, Phase 1 ships as a research release *saying so*, and Phase 2 does not start.

### Phase 2 — The installable ZChip, LLM workloads first
The auto-router, auto-start and close-to-tray behaviour, first-run calibration, vault integration for supported GGUF-class weight files (P3 subjects first: ZBA-Mobile-0.6B, then ZBA-1.7B), pause/off-switch/status machinery, update channel with revocation. **Gate:** on the reference VM and Brady's PC, end-to-end: a supported model loads from the vault byte-identical (P3 contract), routed `zdot` beats the local baseline in calibration, fallback drills pass (corrupted certificate, corrupted weight word, paused state), and the idle/pause budgets of §5.4 are measured, not asserted. Store submission follows this gate, not precedes it.

### Phase 3 — Hardware-bridge validation + wider coverage
Recurring Tuna-9 validation batches (SHOTLIST Stage H pattern) as the circuit set grows; FAST DRAG pulse arm and AWQAE-style chunked counter readout evaluated as ZChip Code work (RESEARCH-SCAN.md); additional workload families considered for certification only through new prespecified protocol items — amendments to DESIGN.md, logged with reasons, original criteria still reported. **Gate (continuous):** every new route arrives with its own frozen test first. There is no phase in which a workload is routed because it seems promising.

---

## 8. Claims we will not make

Binding on all ZChip text — papers, store listings, release notes, README files:

1. **Not "ZChip beats classical computing."** Simulator-speed results are software results about classical programs; counter results are about state dimension. The phrase is banned unless a prespecified comparison against the best classical method wins on its prespecified metric — and then the claim is scoped to that task, that metric, that machine (DESIGN.md §4).
2. **Not quantum error correction.** V14 protects classical stored words against bit flips. It does not correct errors in a quantum state, and the vault is never described as QEC.
3. **Not a replacement for binary arithmetic, and not a new physical bit.** Per Brady's approved boundary (20 Dec 2026): V14 is *a new binary encoding, format and instruction set on ordinary processors*.
4. **Not a whole-system speedup.** ZChip accelerates named operations in cooperating applications by measured amounts. "Speeds up your computer" as an unqualified claim is banned; the qualified form — which operations, which application, which measured ratio, which machine — is required.
5. **No security bound from the 85% agreement gate.** It is an empirical calibration, in ZChip exactly as in Quantum Seal's own papers.
6. **No desk-sized quantum computer conclusion.** ZChip is a simulated processor plus small-circuit hardware validation; cryogenics and control electronics are out of scope.
7. **No silent telemetry, no silent scanning, no silent conversion** — stated here as a claim about ourselves that the code and the status page must make auditable.
8. **No borrowed results.** External ideas adopted from RESEARCH-SCAN.md (FR-FP4's harness discipline, SANAI's selective protection, Li et al.'s row syndromes, FAST DRAG, AWQAE, bits-back symmetry pricing) are credited to their authors wherever used. Brady's claims are the composition, the V14 system, and the measurements — which is enough.

---

## 9. Risks and honest limits

- **BLAS-class dot products will likely beat `zdot` at large sizes.** NumPy/BLAS and llama.cpp's hand-tuned kernels are decades deep. P3's pass bar is deliberately the *naive* baseline, with NumPy printed either way. The defensible ZChip niche is therefore **not raw peak throughput** — it is the combination no BLAS offers: integer-exact kernels *over self-checking storage*, where the same operation that computes also validates, and a corrupted weight is caught at the moment of use rather than after it has poisoned an output. Where a workload is pure speed on healthy data, classical engines win and the router must not route it.
- **The cached NumPy sampler already beat both simulators once** (*Quantumfied*, printed). P1 may refute the sampling-speed claim outright. If it does, the histogram kernel does not ship in ZChip, and the simulated QPU layer is a ZChip Code instrument and an on-request service — a smaller product, and an honest one.
- **V14's 2.8× storage cost is real and permanent.** The SANAI hybrid can shrink it, at the price of protecting only what matters — a genuine engineering trade, publishable either way, but it caps the vault's appeal for users whose constraint is disk rather than integrity.
- **The classical counter is expected to beat the quantum counter** (P4 states this in advance, following *Quantumfied*). The counter's value is the *Quantum counters* dimension/phase results, not speed; ZChip makes no counter-speed claim.
- **Hardware validation is narrow by physics:** ≤ 9 qubits, no routing in the exporter, π/36 angle rounding, one provider's free tier, Q7 excluded. It validates small circuits. It does not validate a "chip" in the fabrication sense, and ZChip text must never blur that line.
- **Distribution risk is real:** a background service is the most trust-sensitive shape of software there is. The conservative defaults in §5.4 (whitelist routing, pause rules, off switch, no telemetry) are not features to be trimmed for growth; they are the product's licence to exist on other people's machines.
- **Single-maintainer risk:** the engine is one researcher's system. The ZChip Code edition's reproducibility (every number re-runnable from shipped artefacts) is the mitigation: the evidence does not depend on taking anyone's word.

### The niche, in one paragraph

ZChip does not out-BLAS BLAS and does not out-quantum a quantum computer. What it can do — if Phase 0's frozen tests say so — is give ordinary machines a **verified layer**: LLM weights stored in a code that detects and repairs damage at the moment of use, integer kernels whose outputs are exact and checkable, and a small exact quantum simulator whose every published number comes with its control arm in the same table. In a software world increasingly full of silent corruption, silent approximation and silent claims, *verified* is the differentiator. That is a real advancement, it is achievable on a modest laptop, and it is the only version of "auto speed up" this project will ever sell.

---

## 10. Licensing

**Brady's decision (25 Dec 2026): ZChip is open source, but not free for commercial use.** Anyone may read, build, study and run the source; making money with it requires paying for the right.

### 10.1 The ZChip products (ZChip and ZChip Code)

- **Source-available under noncommercial terms.** The ZChip repositories ship under a noncommercial source licence in the **PolyForm Noncommercial / Commons Clause family** (the exact instrument is Brady's to pick at first release; the terms below are what it must express). This is *source-available*, not OSI open source — the document and the listings say so plainly, because calling it "open source" without qualification would itself breach §8's honesty rules.
- **Free:** use by individuals, researchers, educators, hobbyists and other noncommercial users — including reproducing every published benchmark, which the noncommercial terms must never restrict (replication is the product's credibility).
- **Paid:** any commercial use — shipping ZChip or ZChip Code inside a product or service, offering it to customers, or using it in a revenue-generating operation — requires a **paid commercial licence from Shafaet Brady Hussain**. Licence enquiries and terms are his to set; no licence is implied by downloading, and none is granted by the Store listing (§10.3).
- **What the licence covers:** the ZChip-specific work — the ZChip pack (circuits, harnesses, certificates), the auto-router, the vault tooling, the AI integration layer, the ZChip and ZChip Code names and branding, and Brady's papers and benchmark archives.

### 10.2 The boundary with ZMath Code (Apache 2.0)

- **ZMath Code itself remains Apache 2.0**, exactly as Brady already published it. Nothing in this section relicenses it, and nothing can: Apache 2.0 grants already given are irrevocable, and the published 0.1.8 code stays free for anyone — including commercial use of the *engine itself* — forever.
- **The boundary, stated carefully:** the noncommercial terms bind the *ZChip products* (§10.1) — Brady's new work built on top of the engine. They do not and cannot bind ZMath Code underneath it. A third party could lawfully take Apache-2.0 ZMath Code and build their own competing layer on it commercially; what they could not do is take the ZChip products, the ZChip names, or Brady's certificates and results archives and sell those. The moat the licence actually defends is therefore the ZChip layer, the brand, and the certified-results record — not the engine. (§10.4 records the decision this leaves open.)
- **Contributions:** outside contributions to the ZChip repositories are accepted only under terms that preserve Brady's right to license the products commercially (a contributor licence arrangement or assignment, decided before the first external contribution is merged — not after).

### 10.3 Microsoft Store listings

- Both editions list on the Microsoft Store as **free downloads**, following Brady's existing ZMath Code and TalkToAi Code listings. The price of the download is not the licence.
- Each listing **carries the licence terms in the listing itself**: noncommercial use free; commercial use requires a paid licence from Shafaet Brady Hussain, with the contact route named. A commercial user who downloads from the Store has been told, in the place they downloaded from, that their use needs a licence.
- Store policy compliance (background-service disclosure, auto-start disclosure) follows §5.4's transparency rules — the listing describes the always-on behaviour in the same plain language as the status page.

### 10.4 Decision — taken by Brady, 25 Dec 2026

The §10.2 boundary has a consequence worth deciding deliberately rather than discovering later: because ZMath Code is Apache 2.0, the engine can never be the paid part. If Brady wants future *engine* work inside the paid perimeter, the lever is prospective only — future ZMath Code versions could ship under different terms for new code — and that would trade away the goodwill and adoption the Apache release already bought. **Brady decided on 25 Dec 2026: the engine stays free — ZMath Code remains Apache 2.0 — and the ZChip layer, brand and certificates are the paid commercial property.** This is settled policy for all ZChip licensing, packaging and Store listings unless Brady reopens it.

---

---

## Amendment — 25 December 2026: stored form v2 — the R3 per-role codebook assignment

**Decision.** Brady has adopted P15's winning configuration **R3** as the
stock configuration for V14-coded model storage (25 Dec 2026). P15 —
prespecified in `zchip/results/P15-spec.md`, scored under the frozen P14
criterion with a prespecified file-exact confirmation — measured: six-flip
silent count $S_6$ **598.017** against uniform-V14 stock's 672 (−11.01%);
full-decoder count $S_{6\mathrm{full}}$ **35,237.879** against 34,720
(+1.49%, inside the 2% tolerance); every guarantee held (M1–M4 = 0;
full-file round trip 596,049,920 values, 0 mismatches). This amendment
defines the stored form that carries R3, as a delta on §3.2. The
uniform-V14 form (v1) remains on disk untouched and remains the measured
basis of P3/P8/P11 and the quiet-window results.

**The assignment.** Rows are ranked by P3's sensitivity proxy (the L2
norm of the row's dequantised values, `src/p3_sanai.py`). **HI50s** —
the smallest set of top-ranked rows carrying at least 50% of the model's
total sensitivity — is stored under **V14**. All remaining rows
(**LO50s**) are stored under **F′-524** (the P10 challenger table:
mirror law only, weights {3,5,7,9,11}). For ZBA-Mobile-0.6B: HI50s =
196,551 rows (39.62% of rows, 47.4328% of values, 50.0002% of
sensitivity); LO50s = 299,562 rows (52.5672% of values). The decoder is
`recover14` + $T_0$, unchanged, applied per row against that row's
assigned table. **Scales are never assigned:** the per-row scale table
stays in the P3b armoured V14 form in every configuration — a scale
fault's blast radius is a whole row, and the scale words were never part
of the population P15 scored.

**Format — stored form v2.** A v2 stored model consists of:

1. the **word stream**: the same LSB-first 14-bit packing as v1, words
   grouped by row in manifest order, each row's words encoded under its
   assigned codebook;
2. the **armoured scale table** (P3b form, V14), unchanged from v1;
3. the **role map**: one bit per row, in manifest order — 0 = V14,
   1 = F′ (496,113 bits = 62,015 bytes for ZBA-Mobile-0.6B — ⌈496113/8⌉;
   the figure 62,016 in the first drafting of this amendment was a
   one-byte arithmetic slip, corrected 25 Dec 2026; the artefact manifest
   pins the true size and hash). The map is
   *data*: it ships with the artefact and its SHA-256 is pinned in the
   manifest. A loader or scrubber must **never re-derive** the
   partition — the sensitivity ranking is an offline computation over
   P3's artefacts, not a load-time operation;
4. the **manifest**, extended: format version 2; both codebook tables
   identified and hash-pinned; the role map's hash; per-role row and
   value counts.

**The wrong-codebook rule.** Validity is per row and per assignment. A
word is validated, recovered or rejected **only against its row's
assigned codebook**. A word that happens to be a codeword of the *other*
codebook but is not a codeword of the assigned one is **not valid for
that row**: it is counted as detected and enters `recover14` against the
assigned table — recovered if it lies within distance ≤ 2 of an assigned
codeword, rejected otherwise. Cross-codebook membership confers nothing.
If a word sits in both tables, it decodes to the assigned table's
payload; the assigned table governs, full stop.

**Scrub counters.** The vault's FR-FP4 counters (valid / detected /
recovered / rejected) are kept in total and **split by assigned
codebook**, so the per-role ledgers P15 measured remain auditable on the
artefact itself.

**Certificates.** The three issued certificates (cold load, funnel
encode, funnel decode) were measured on the uniform form; their entries
in the live store are annotated "re-verification on R3 form pending",
and a certificate covers the R3 form only once its cell has been
re-measured on an R3 artefact. The P11 G3 on-device scrub candidacy
(uniform form, Kaggle T4 machine class) is likewise scoped to the
uniform form unless re-verified on R3.

---

## Amendment — 25 December 2026: commercial licence terms — the three tiers (recorded against §10.4)

**Brady's decision (25 Dec 2026).** §10.1 left the commercial terms as
Brady's to set; he has now set them. For **ZChip Auto and the whole
ZChip family** (the §10.1 perimeter; ZMath Code stays Apache 2.0 per
§10.2 and §10.4, untouched by this amendment):

1. **Noncommercial use is free.** Individuals, researchers, educators,
   hobbyists and other noncommercial users pay nothing — including
   reproducing every published benchmark, which no tier may restrict.
2. **Small-business trial.** A business with **annual profit under
   US$1,000,000** may use ZChip commercially **free for 12 months**.
3. **Commercial licence.** A business with **annual profit of
   US$1,000,000 or more** requires a commercial licence at
   **US$1,000,000 per organisation**, from Shafaet Brady Hussain.

**Drafting mechanics (Muse's drafting — not Brady's words; held for
his confirmation):** annual profit is as reported in the organisation's
filed accounts (or the equivalent where accounts are not filed); the
12-month trial runs from the business's first commercial deployment;
a licence is per legal organisation — subsidiaries count as separate
organisations unless Brady rules otherwise. **Ruling (Brady,
25 Dec 2026, later still — settling the open drafting choice this
amendment originally flagged):** the commercial licence is
**perpetual** — it covers the Software as licensed, all versions and
all upgrades, forever, with no renewal and no expiry. Brady's words:
"forever would be best".

**Instrument.** The earlier open question — PolyForm Noncommercial vs
Commons Clause — is answered in substance: the terms above are
Brady's. What remains is the legal instrument and the final drafting,
to be settled with a solicitor before anything is published. The repo
plan's licence draft and the Store listing copy now carry these
tiers. Nothing in this amendment publishes anything; the publication
gate stands.

## Amendment of 26 December 2026 · ZChip Licence 1.0

The [final licence](../LICENSE.md) supersedes the outstanding drafting
notes in the 25 December amendment. The Licensor confirmed the latest
filed annual profit or equivalent, the first commercial deployment as
the start of the 12-month trial and separate trials and licences per
legal organisation, including subsidiaries unless agreed otherwise in
writing. Commercial users may integrate ZChip into their own products
and services. They may not resell ZChip itself, transfer their licence
or grant commercial sublicences. The perpetual price of US$1,000,000
per organisation includes all versions and upgrades. It applies at or
above US$1,000,000 in annual profit and to continued commercial use
after the trial. Noncommercial use and independent benchmark checks
remain free.

*End of architecture. This document is revised only by dated amendment.
The frozen protocol in DESIGN.md is unchanged.*

Shafaet Brady Hussain
ORCID · 0009-0003-3420-7544
