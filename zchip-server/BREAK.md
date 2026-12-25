# ZChip Server — break-it pass

**Date:** 25 December 2026. **Build:** zchip-server 0.1.0-dev
(linux/amd64 + windows/amd64, Go 1.23.4, stdlib only).
**Method:** `zchip-server break-test` (automated, re-runnable)
plus checks run by hand against the live dist binary (B8-live,
B13, and the issuance drill). Verdicts: **HELD** — the design
absorbed the attack; **FIXED** — it broke, the fix is in this
build, and the check is now its regression test; **BROKE** —
still broken, printed here, nothing hidden. Final tally of the
automated pass: **14 held, 5 fixed, 0 broke.**

## The checks

### B1 — Corrupt agent file (valid magic, garbage after it)
- **Expected:** rule fallback with a stated reason; never a crash.
- **Observed:** HELD. Reason returned: "header length runs past
  end of file". The agent degrades honestly (AGENT.md §4).

### B2 — Truncated agent file (half / inside the header / magic only)
- **Expected:** clean rejection at each cut.
- **Observed:** HELD ×3. Reasons: header-length overrun (×2),
  "bad magic" for the 8-byte file. (Inherited wording nit: the
  8-byte file's reason says "bad magic" when the precise fault is
  "file shorter than the header preamble". Cosmetic; logged.)

### B3 — Malformed certificates.json at startup
- **Expected:** the service refuses to start, naming the file. A
  corrupt certificate file silently becoming "no certificates"
  would hide an operator or attacker error behind normal-looking
  behaviour.
- **Observed:** HELD. `loading certificates: parsing …/certs-bad.json:
  unexpected end of JSON input`, exit before binding.
- **Asymmetry, deliberate:** if the file goes bad *mid-run* (a
  scrub-cycle reload), the previous store keeps serving and the
  failure is logged and shown on the status snapshot. Startup is
  fail-closed; a running service is fail-visible. Both behaviours
  are stated here so nobody has to guess which one they get.

### B4 — Certificates claiming what was never certified
- **B4a, ratio inflated past its own medians** (stated 9.99×,
  medians imply 1.45×). **FIXED.** The auto edition's `Valid()`
  checked only `ratio > 1`; this edition cross-checks the stated
  ratio against the certificate's own medians (5% tolerance) —
  an internally inconsistent certificate never authorises a
  route. **Backport candidate:** the same check belongs in
  zchip-auto's certs.go; logged here and in PACKAGING.md, not
  silently divergent forever.
- **B4b, forged certificate for an uncertified kernel**
  ("teleport", self-consistent numbers). **HELD, by the second
  lock:** the router also requires a local calibration win on
  this host, and there is none — decision: fell back. Honest
  limit, stated plainly: the certificates file is
  operator-supplied, so a forged entry *plus* a forged
  calibration file on the same host would route. That is the
  same trust boundary as the operator's own config; the defence
  for shipped product is the signed update channel
  (ARCHITECTURE.md §3.6), which is not built yet.
- **B4c, a certificate recording a loss** (ratio 0.9). **HELD:**
  never validates.

### B5 — Hostile tensor dimensions in the agent header ⭐
- **Attack:** a ZCMIND14 header declaring `rows=-1, count=-5`.
- **What the pre-fix code did (found by inspection in this
  pass):** negative dimensions flowed into slice arithmetic —
  `body[off : off-7]` and `make([]float32, -1)` — and the
  process **panicked**. A malformed weights file could kill the
  always-on service (and, via the shared loader, the tray
  edition too — the loader code is common to both).
- **Fix:** `validateMindHeader` (agent.go) rejects negative
  dimensions, word counts with no scale rows, and declared
  totals over 2³¹, before any size arithmetic; both the loader
  and `ScrubAgentWeights` call it. **FIXED**, regression-tested
  by this check and by the self-test.
- **B5b, header declaring 2³¹−1 words:** HELD — rejected by the
  per-tensor body checks before any allocation is sized by the
  header. Allocations in the loader are bounded by bytes
  actually present in the file, never by numbers the file
  merely declares. This is also the server's answer to the
  engine's known allocation ceiling (2²⁰ cells, EVOLUTION.md
  §4.6): the caps bind the kernels the router routes *to*; the
  server itself never forwards an unbounded declared size into
  an allocation. The 32-parameter cap binds kernel authoring in
  ZChip Code; the server executes no kernel programs and has no
  surface where it can be reached.

### B6 — Empty / whitespace-only config file ⭐
- **Attack:** `touch config.json` (0 bytes), and a file of
  spaces.
- **Observed on first run of this pass: BROKE.** Startup failed
  with `parsing …/config.json: unexpected end of JSON input` —
  a confusing hard failure for the most predictable operator
  state there is.
- **Fix:** `LoadConfig` treats empty/whitespace content as "no
  settings" and applies defaults. **FIXED**, regression-tested.

### B7 — Config with a wrong-typed field
- **Expected:** named parse error, never a silent default.
- **Observed:** HELD. `parsing …/cfg-bad.json: json: cannot
  unmarshal string into Go struct field
  Config.scrub_interval_seconds of type int`.

### B8 — Status port already in use
- **Automated:** HELD — clean bind error naming the address, no
  panic, and the first listener unaffected.
- **B8-live (by hand, dist binary):** second instance against a
  running first instance printed `binding status endpoint
  127.0.0.1:38177: listen tcp …: bind: address already in use`
  and exited 1; the first instance kept serving.

### B9 — Half-written certificates.json (interrupted update copy)
- **Observed:** HELD — parse error at load, same family as B3.
  Note for the update channel when it is built: write-to-temp +
  rename is the atomic pattern this check argues for.

### B10 — Agent weights path is a directory
- **Observed:** HELD — rule fallback, reason "weights file
  unreadable: read …: is a directory".

### B11 — Oversized input offered to the router (64 KiB workload string)
- **Observed:** HELD — answered with a fallback decision, no
  wedge. **Known limit, logged:** the decision log records the
  workload string in full, so a hostile or careless caller of
  `/api/route` can grow `decisions.jsonl` with junk strings.
  The endpoint is loopback-only and the log is the operator's
  own audit trail; capping recorded workload strings at, say,
  256 bytes (with the full length noted) is the queued fix —
  recorded here rather than silently applied mid-pass.

### B12 — Revoked certificate
- **Observed:** HELD — not counted as valid, not routed even
  with a matching calibration win. Revocation (§3.6) works at
  the store layer today.

### B13 — SIGTERM against the live binary (by hand)
- **Observed:** HELD. Log line `zchip-server: graceful shutdown
  complete`; the in-flight state (decision log, counters) is on
  disk; exit was clean. SIGINT behaves identically (same
  NotifyContext path).

## Issuance drill (by hand, dist binary)

The four P8 entries from `certificates-p8.issuable.json` were
installed into a live store: `zchip-server certs` reported
**4 valid of 4** (all four pass the B4a cross-check — their
stated ratios match their medians). With a calibration file
recording a win for `direction-score` only: `/api/route` routed
`direction-score` ("certificate P8 valid and local calibration
confirms a win") and fell back on `cold-load` ("certificate
exists but no local calibration win"). The two-lock contract
behaves exactly as ARCHITECTURE.md §4 specifies, with real
certificates, on the real binary.

## Also found and fixed in this pass (suite, not product)

- The self-test's first HTTP check raced the service's listener
  startup and flaked once (`/healthz` connection refused). The
  suite now polls until the listener answers. A flaky suite is
  a defect in the suite; it is recorded here rather than
  re-rolled until green.

## Carried-over known limits (not re-litigated here)

- Format-1 agent files carry raw float32 scale tables (P3b's
  armoured form is a format-2 question) — PACKAGING.md.
- Decision log file has no rotation (the in-memory view is
  capped at 200) — PACKAGING.md; the server edition inherits
  the debt and adds B11's note to it.
- Windows build is compile-verified only; no SCM integration —
  WINDOWS-SERVICE.md.
- The status endpoint's only authentication is the loopback
  bind, enforced at config load. Anything that can reach the
  host's loopback can read status and trigger scrubs; that is
  the designed trust boundary for a local-first product and it
  is stated, not assumed.

Shafaet Brady Hussain
ORCID · 0009-0003-3420-7544
