# VERIFY-P8 — Independent red-team replication of the P8 certificate candidates

**Role:** hostile replication, same standard as `VERIFY.md` (Stage L).
Written *before* any certificate is issued. All re-runs were executed
with my own harness code (`src/verify_p8_gates.py`, `src/verify_p8_s4.py`,
`src/verify_p8_s4b.py`, `src/verify_p8_c.py`, `src/verify_p8_e.py` —
new files, written for this audit), invoking the recorded commands and
artefacts. Raw outputs: `runs/verify_p8_gates.json`,
`runs/verify_p8_s4.json`, `runs/verify_p8_s4b.json`,
`runs/verify_p8_c_state.json`, `runs/verify_p8_e_state.json`.
Brady's repos were not touched; nothing was published.

**Machine conditions (material):** this VM was *more* contended during
verification than during P8. P8's per-section loadavg snapshots ran
0.36–5.96; mine ran 2.6–15.4 (the trillion-shot sweep, tiny-LLM
training, the P12 searches and a package build were all live; loadavg
peaked at 9.12 while §E zmath reps were running and at 15.42 during
the §C numpy-encode arm). Where a number is load-sensitive I say so
and give both sessions' figures. Within-session ratios between arms
run back-to-back are the durable evidence; absolutes are not.

**Independent correctness gates (all passed, none borrowed from P8's
own gate code):**

- **G1** — SHA-256 of `runs/p3_payloads_u8.bin`, computed by me:
  `79b9bd62…cbb848d`, identical to the hash recorded in `p8_c.json`.
- **G2** — the E1 host sum, recomputed by my own chunked int64 sum
  over the payload file: **8,490,565,505** over exactly
  **596,049,920** values. The certificate's exact sum is confirmed
  without trusting any P8 harness.
- **G3** — the S4 generated-stream checksum, recomputed by my own
  NumPy scoring code from the `p8_gen` stream: **8005**, matching the
  gate value all four of P8's implementations agreed on.
- **G4** — the shipped `p8/sc_fast` binary prints **80050** for
  (seed 42, K=10), and a fresh `zmath fast` rebuild of
  `p8/ker_score.zm` by me prints **80050** too. The timed artefact is
  the kernel it claims to be.

---

## Certificate 1 — §E cold load (V14 12.99 s vs GGUF 43.18 s, 3.32×)

**Verdict: REPRODUCED WITH DEVIATIONS.**

Coverage: 7 of 11 fresh-process zmath-load reps and 5 of 11 gguf-load
reps, using the recorded drivers, every rep gate-checked.

- The gate is exact: my independent payload sum is 8,490,565,505
  (G2); all 7 zmath reps printed `values=596049920 sum=8490565505
  scales_bytes=1984452`; all 5 gguf reps printed the recorded
  `values=596049920 sum=143758.0571` — the gguf float sum is
  bit-identical to P8's run, so both load paths do exactly the work
  they claim, on exactly the same model.
- The direction holds: my medians are zmath-load **40.61 s** vs
  gguf-load **79.39 s** — the V14-stored model loads faster in this
  session too.
- **The deviation:** the recorded absolutes and the 3.32× factor did
  *not* reproduce under today's load. My absolutes inflated 3.13×
  (zmath) and 1.84× (gguf) over P8's, and the median ratio compressed
  to **1.95×**. The zmath arm is structurally more load-sensitive —
  72 subprocess spawns plus ~2.3 GB of scratch write/read per rep,
  against gguf's single in-RAM process — and it drew the worst of the
  load (peak loadavg 12.33 during its reps vs 5.96 during gguf's;
  the arms necessarily ran sequentially, so the ratio also carries a
  non-stationary-load bias). This is a load effect, not a fabrication
  signal: P8's own zmath reps cluster tightly at 11.1–13.7 s, and
  nothing in the drivers changed.
- **Consequence for the listing:** the claim's direction and its
  load-complete definition are sound, and P8.md already prints the
  lazy-mmap caveat. But the specific "3.3×" figure is a
  quieter-machine number. Re-measure E1 in a quiet window before the
  Store listing locks that factor, or carry the machine/load
  conditions with it (P8.md's wording already names the machine).

## Certificate 2 — §C funnel decode (CLI par4 12.28 s vs NumPy 23.60 s, 1.92×)

**Verdict: REPRODUCED.**

Coverage: 1 warm-up + 3 timed reps per arm, full 72-chunk file every
rep (subset of the recorded 11 timed reps; stated).

- My medians: cli-par4 **12.50 s** vs numpy-lut **26.50 s** → **2.12×**,
  at least as strong as the recorded 1.92×. Per-rep absolutes sit
  inside the recorded runs' own spreads.
- Gates, independently: SHA-256 of my CLI decode concatenation equals
  the payload hash (G1), and SHA-256 of my NumPy round-trip output
  equals it too. Both arms produce byte-identical payload.

## Certificate 3 — §C funnel encode (CLI par4 26.20 s vs NumPy 46.30 s, 1.77×)

**Verdict: REPRODUCED.**

Coverage: 1 warm-up + 3 timed reps per arm, full file every rep.

- My medians: cli-par4 **25.28 s** vs numpy-lut **46.62 s** → **1.84×**,
  against the recorded 1.77× (26.20 / 46.30 — the NumPy median
  reproduced to within 0.7%).
- Gate: my encode output totalled exactly **1,668,946,878 bytes** of
  `.z14` on all four passes, matching the recorded figure byte-for-byte.

## Certificate 4 — §A S4 agent-scale scoring (C17 fast-gen 1.37 ms vs NumPy 1.98–2.10 ms)

**Verdict: REPRODUCED WITH DEVIATIONS — the checksum and the kernel
reproduce; the claimed median margin does not, under current load.**

Coverage: full recorded protocol (1 warm-up + 11 reps) twice — once
sequentially as P8 ran it, once as a 30-round interleaved design where
both arms sample the same load — plus my own rebuilt binary (G4).

- Correctness is beyond dispute: 8005 from my independent NumPy
  scoring (G3); 80050 from the shipped binary and from my rebuild
  (G4); every timed rep in every session was checksum-gated.
- **Deviation (a) — what the recorded rival number measures.** In
  `src/p8_a_compiled.py` the numpy-gen S4 arm precomputes the 60×80
  score matrix *once, outside the timed region*; its 1.98 ms times
  only the Python argmax loop. The ZMath kernel computes the full
  scoring inside its timed region. This biases the cell *in NumPy's
  favour* — it cannot have manufactured ZMath's win — but the
  certificate's "1.98 ms" is an argmax-only figure, not a full
  scoring pass, and should be described as such wherever it travels.
- **Deviation (b) — the margin is load-fragile and did not
  reproduce.** P8's recorded fast-gen times are bimodal: seven reps
  cluster at 1.21–1.39 ms and the rest spike to ~7.5 ms; the 31%
  margin lives in that low-noise cluster. In my interleaved run
  (loadavg ~3.2), medians were fast-gen **8.14 ms** vs argmax-only
  **8.14 ms** — a tie (paired median ratio 0.98; fast-gen won 14 of
  30 rounds). Against the like-for-like full NumPy pass (matmul
  included), fast-gen led by a paired median of **1.25×** (19 of 30
  rounds) — a real lead, but not the margin the certificate states
  against the recorded arm. Least-contended samples (minima) sit at
  the recorded magnitudes in all arms (fast 1.44 ms, argmax 1.38 ms,
  full 1.79 ms), so the recorded absolutes are honest samples of a
  quiet regime; the *separation at the median* is not robust on this
  shared VM.
- **Consequence:** do not issue this certificate on the recorded
  medians alone. The kernel is real, exact, and competitive at agent
  scale; the ≥10%-over-every-rival bar is not demonstrated under
  current machine conditions. Re-run §A S4 in a quiet window (or on
  the target machine class) before it feeds the router or a listing.

---

## Summary

| # | Certificate | Recorded | This audit | Verdict |
|---|---|---|---|---|
| 1 | §E cold load | 12.99 vs 43.18 s (3.32×) | 40.61 vs 79.39 s (1.95×), gate exact | Reproduced with deviations — factor is load-sensitive; re-measure quiet before locking "3.3×" |
| 2 | §C decode | 12.28 vs 23.60 s (1.92×) | 12.50 vs 26.50 s (2.12×), both SHA gates pass | **Reproduced** |
| 3 | §C encode | 26.20 vs 46.30 s (1.77×) | 25.28 vs 46.62 s (1.84×), byte total exact | **Reproduced** |
| 4 | §A S4 scoring | 1.37 vs 1.98 ms (−31%) | checksums exact; median margin not reproduced under load (paired 0.98 vs recorded arm, 1.25 vs full arm) | Reproduced with deviations — do not issue on these medians alone |

Two of the four certificates (both §C codec cells) survive hostile
replication cleanly, on a *busier* machine than the original run.
The flagship cold-load win is real in direction and gate, with a
load-sensitive factor. The S4 win is the weak one: exact kernel,
fragile margin. All four verdicts, the load snapshots behind them,
and the raw per-rep data are in the `verify_p8_*` files cited above.

---

## Correction — 25 Dec 2026: the identity of the G2 sum

Correction (25 Dec 2026): the constant 8,490,565,505 gated in G2 above is the int64 sum of the payload bytes (the uint8 payload indices) of the decoded stream, not the sum of the signed values — the sum of the signed5 values is −4,499,423, and the two obey payload_sum = signed_sum + 32 × (number of negative values = 265,470,779); no number in this record changes, only the label.

G2's heading phrase "the E1 host sum" is to be read as the
payload-byte sum; G2's own text already records that the sum was
taken over the payload file.
