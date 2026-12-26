# ZChip — the family: edition map

**Date:** 25 December 2026. **Author of record:** Shafaet Brady
Hussain (TalkToAI). Companion to ARCHITECTURE.md (the contracts),
AGENT.md (the embedded agent), EVOLUTION.md (the house law:
every edition is tested, broken, evolved and adapted — no
edition ships on another edition's evidence).

> **One engine, one vault, one law — several shapes.** Every
> edition below is the same core wearing a different surface:
> Brady's ZMath Code engine concepts, the V14 vault, the
> certificate-gated router, and the embedded agent in its
> ZCMIND14 file. What differs is who the surface is for and how
> awake it is. A claim made by any edition must trace to a
> measurement made under the frozen protocol (ARCHITECTURE.md
> §6); an edition never inherits another edition's numbers
> without its own run.

---

## The shared core (identical in every edition)

| Component | What it is |
|---|---|
| **ZMath engine lineage** | Kernels are Brady's ZMath Code paths (funnel codec, `zdot` family, direction scoring, C17 compiled lanes). No edition reimplements the engine or swaps in a foreign core (ARCHITECTURE.md §1.1). |
| **V14 vault** | Weights stored as V14 words: validate on read, recover ≤ 2 flips, strict reject beyond — detected / recovered / rejected counted separately, always (P2/P3/P3b evidence). |
| **Certificates** | The router routes only what a certificate covers, only on the machine class it names, only with a local calibration win on the actual host. No certificate → fallback, silently, logged locally. Certificates are issued from measured results (today: the four P8 candidates) and can be revoked. |
| **Embedded agent** | One self-contained `zchip-mind.v14` file (format ZCMIND14), zero configuration, verified on load; on any verification failure the agent drops to rule mode and says so. The agent proposes; the engine computes and verifies (AGENT.md). |
| **Honesty machinery** | Local-only logs, no telemetry, losses printed beside wins, every edition carries a self-test and a break-it record. |

## The editions

### 1. ZChip Auto — Tray edition *(exists; skeleton verified)*
- **For:** ordinary users. Install once; it auto-starts, closes
  to the system tray, and runs unattended.
- **Surface:** one tray icon, one loopback status page, one off
  switch. Nothing else is asked of the user, ever.
- **Build:** `apps/zchip-auto/` — linux/amd64 8.50 MiB,
  windows/amd64 8.63 MiB. Self-test 12/12. Bench mode calibrates
  the host before anything may route.
- **Budgets:** ≤ 60 MB installed (binary + agent file ≈ 18 MB);
  idle service ≤ 150 MB RAM target; background work capped at
  25% of one core / 300 MB, paused on battery, under load, and
  when off (ARCHITECTURE.md §5.4).

### 2. ZChip Auto — Desktop edition *(formalised here; the interactive console)*
- **For:** the user who wants to *look* — a console, not a tray
  whisper. Same binary lineage as the tray edition, used
  interactively instead of forgotten.
- **What it is, precisely:** the interactive surface of the
  ZChip Auto programme, formalised as an edition so its contract
  is testable:
  - **Status console** — the loopback status page as the primary
    screen: switch state, pause state and why, certificate
    count, routing counters, vault counters, agent mode with
    its reason, recent decisions with their reasons.
  - **Benchmark mode** — run the before/after measurement on
    this machine on demand (`bench`), see both arms' medians,
    and see the outcome written to local calibration. A lost
    benchmark is displayed as a loss.
  - **Certificate view** — which certificates are on disk,
    which are valid, what each one claims (kernel, workload,
    both medians, machine, date, protocol item) and what would
    still be needed for it to route here (a local win).
  - **Controls** — the off switch, auto-start registration,
    vault scrub on demand, one-shot route queries (`route K W`)
    that answer with the decision *and its reason*.
- **Status:** the tray binary already implements most of this
  surface as its CLI + status page (`run/status/off/on/bench/
  route/vault/autostart`); the Desktop edition is that surface,
  named and held to its own checklist. Two honest gaps against
  the checklist above: the status page shows the valid
  certificate *count*, not the per-certificate listing (the
  full listing exists today as the server edition's `certs`
  command — the Desktop view is a port, not a new invention),
  and a windowed (GUI) console is future work. Neither is
  claimed here as built.
- **Budgets:** as the tray edition; interactive use is
  foreground work the user asked for, so the idle caps bind
  only its background parts.

### 3. ZChip Auto — Server edition *(built this pass; skeleton verified)*
- **For:** model-serving hosts and always-on machines — the
  edition an operator runs where the models actually live.
- **What it is:** headless service, no tray, no window:
  - **Config by file** — one JSON file; every field defaulted;
    malformed files are named errors, never silent guesses.
  - **Vault scrub as a scheduled service** — the agent's own
    weights and operator-declared packed-stream targets are
    re-verified on the scrub interval; counters accumulate and
    are exported, not just logged.
  - **Router + agent as a service** — `/api/route` answers
    decisions with reasons; the agent file is picked up,
    verified, and re-verified as it changes on disk.
  - **Loopback status/metrics endpoint** — `/api/status`
    (JSON snapshot), `/api/metrics` (Prometheus text),
    `/healthz`, `POST /api/scrub`. Loopback-only is enforced
    at config load; the binary refuses a non-loopback bind.
  - **Operations shape** — file logging (+ stderr), graceful
    shutdown on SIGTERM/SIGINT, a systemd unit, Windows
    run-book notes (WINDOWS-SERVICE.md: console executable,
    Task Scheduler / wrapper — no native SCM claim).
  - **Update channel, file form** — each scrub cycle reloads
    certificates and calibration from disk: issuing and
    revoking routes on a server is a file operation today.
- **Build:** `apps/zchip-server/` — linux/amd64 8.40 MiB,
  windows/amd64 8.51 MiB. **Self-test 31/31.** Break-it pass:
  14 held, 5 fixed, 0 broke (BREAK.md) — including a genuine
  crash found and fixed in the shared agent loader (hostile
  tensor dimensions, B5) and an empty-config startup failure
  (B6).
- **Certificates:** the store ships empty, as everywhere. The
  four P8 candidates ship beside the binary as
  `certificates-p8.issuable.json` — *issuable, not issued*: an
  operator installs them deliberately, and the local-calibration
  lock still applies. The issuance drill was run against the
  live binary: 4/4 valid; routing obeyed both locks.
- **Budgets:** ≤ 60 MB installed for the binary (the vault's
  weight files are the operator's data, as in every edition);
  no idle CPU cap is imposed by the skeleton — a server is
  expected to be working — but the scrub scheduler is one
  cycle at a time, single-flight, and yields to shutdown.

### 4. ZChip Code *(exists; skeleton verified)*
- **For:** people who code with ZChip, or ask their AI to.
  The workbench where truth is made: kernels authored, the
  frozen protocol run, certificates produced.
- **Surface:** CLI driving Brady's `zmath` executable's own
  surfaces; provider-pluggable AI layer (OpenAI plug-in, Meta
  AI stub; **Claude excluded by the product owner**,
  ARCHITECTURE.md §3.7).
- **Build:** `apps/zchip-code/` — linux/amd64 7.77 MiB,
  windows/amd64 7.85 MiB. Self-test 10/10.

### 5. ZChip for iOS *(noted, not designed)*
- iOS has no background-daemon model, so there is no tray or
  server shape to port. The iOS edition, when designed, is an
  **in-app shape**: vault, agent and kernels inside an app,
  with Shortcuts/widgets as its surface. It is recorded here so
  the family's map is complete — and designed nowhere yet, so
  nothing about it is claimed.

## Licensing — identical across the family

Every edition, present and future, ships under the one licence
position (ARCHITECTURE.md §10): **free for noncommercial use**
(individuals, researchers, educators, hobbyists — including
reproducing every published benchmark); **commercial use
requires a paid licence from Shafaet Brady Hussain**. The
underlying ZMath Code engine remains Apache 2.0, as Brady
published it; the licence boundary is the ZChip layer, brand
and certificates (§10.2, §10.4). No edition may be described as
unqualified "open source" (§10.1).

*Dated note — 25 Dec 2026:* Brady has set the commercial terms
(ARCHITECTURE.md, §10.4 amendment of 25 Dec 2026), and they are
the same for every edition: **noncommercial use free**; a
business with **annual profit under US$1,000,000** gets a
**free 12-month commercial trial**; at **US$1,000,000 or
more**, the **commercial licence is US$1,000,000 per
organisation**. The same fee applies to continued commercial use
after the trial. The [final terms](../LICENSE.md) of 26 December
2026 use the latest filed annual profit or equivalent, count the
trial from first commercial deployment and cover every upgrade
under a perpetual licence per legal organisation.

## The house law, applied to editions

EVOLUTION.md's doctrine binds the family: a result is a
baseline, not a trophy; each edition's claims are beaten or
broken by its own next round. Concretely, for editions:

- Every edition carries its own self-test and break-it record;
  a shared-core fix found by one edition's pass (B5 is the
  first) is logged as a backport for the others, not silently
  divergent.
- Certificates name their machine class; an edition running on
  a new class starts from fallback until its own calibration
  says otherwise.
- An edition that cannot yet do something says so in its own
  documents (the server's Windows notes and this map's iOS
  entry are the current examples).

Shafaet Brady Hussain
ORCID · 0009-0003-3420-7544
