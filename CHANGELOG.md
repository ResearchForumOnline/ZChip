# Changelog

Certificate revocations are recorded here, with the losing numbers, in
the same ink as the wins.

## Unreleased

- Auto and Code separated: two pages (Auto for everyone; Code + Server
  for developers). The project site now opens on ZChip Auto alone —
  install, certificates in plain words, licence, Auto downloads — and
  ZChip Code + ZChip Server live on their own developer page
  (`docs/code.html`), with the results record, hardware, papers and
  the claims & losses register. One cross-link each way, nothing else
  shared. The README presents the two sides separately to match.

## v0.1.0 — 25 December 2026

First public release of the ZChip family.

**Editions.** ZChip Auto (tray application), ZChip Server (headless
service) and ZChip Code (workbench edition), built on ZMath Code 0.1.8
(Apache 2.0, separate project, not vendored).

**Verified storage (prespecified protocols, losses printed).**

- V14 two-flip recovery: 2,912 / 2,912 recovered exactly, 0 silently
  wrong (triple redundancy: 85.71%, 480 silently wrong) — P2.
- Complete ZBA-Mobile-0.6B stored in V14 form: 596,049,920 values
  round-tripped byte-identical — P3.
- Scale-table armour: single-bit scale faults went from 320,000 / 320,000
  silently wrong to 0, at +0.392% total size — P3b.
- R3 per-role codebook assignment adopted as the stock stored form:
  six-flip silent errors 672 → 598.017 (−11.01%), guarantees intact — P15.
- Simulator: ZMath faster than Qiskit Aer on 132 / 132 workloads; a
  cached NumPy sampler faster than both, printed as the sampling
  headline — P1. Classical counter beat the quantum counter, as
  prespecified — P4.

**Certificates issued (5).** cold-load 3.32×, funnel-decode 1.92×,
funnel-encode 1.77× (P8, reference VM); gpu-cold-load 2.05×, gpu-scrub
2.30× (P11, Kaggle 2× Tesla T4). Full store: `certs/certificates.json`.
The P8 certificates and gpu-scrub were measured on the uniform stored
form; re-verification on the R3 form is recorded as pending in the
certificate notes. GPU funnel decode (P11 G2): NumPy faster — no
certificate issued.

**Self-tests.** zchip-auto 23/23, zchip-server 37/37, zchip-code 11/11
on the release builds.

**Hardware.** Tuna-9 validation campaigns prespecified (P5/P7) and in
progress: 262,144 shots run at release time. No hardware result is
claimed in this release.

**Licence.** Three tiers: noncommercial free forever; businesses under
US$1,000,000 annual profit get a free 12-month commercial trial; at or
above, US$1,000,000 per organisation, perpetual. Draft instrument in
LICENSE.md — final drafting with a solicitor before reliance.
