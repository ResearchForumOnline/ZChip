# ZChip

**ZChip — a simulated quantum processor in [ZMath Code](https://github.com/ResearchForumOnline/ZMath-Code), and verified storage for a complete language model.**

ZChip comes in two separated editions — one for everyone, one for
developers — each with its own page.

## ZChip Auto (for everyone)

**<https://researchforumonline.github.io/ZChip/>**

- **ZChip Auto** — install it and it runs itself. It stores local AI
  models in V14-coded form — a self-checking format that detects and
  repairs bit damage at the moment of use — and accelerates **only**
  the workloads that have been measured and certified, each one named
  in [`certs/certificates.json`](certs/certificates.json). Tray-resident,
  auto-starting, no telemetry, one visible off switch; everything is
  monitored from inside the app.

## For developers: ZChip Code + ZChip Server

**<https://researchforumonline.github.io/ZChip/code.html>**

- **ZChip Code** — the workbench. It designs and simulates a small
  quantum processor in ZMath Code, and it is where every published
  number is made: prespecified protocols, frozen pass criteria,
  classical controls, and losses printed beside wins.
- **ZChip Server** — the headless edition of the same verified layer,
  for model-serving hosts and always-on machines: config by file,
  scheduled vault scrub, router and agent as a service, loopback-only
  status and metrics.

## What it is / what it is not

- A new binary encoding, format and instruction set on ordinary
  processors — **not** a replacement for binary arithmetic, and not a
  new physical bit.
- An exact classical simulation of a small quantum processor — **not** a
  quantum processor, and no quantum computational advantage is claimed.
- Verified storage for classical data — **not** quantum error correction.
- Certified acceleration of named workloads on named machines — **not** a
  whole-computer speedup. A workload is routed only where a certificate
  exists, and only after a calibration run on your machine confirms the
  win there.

## The receipts

Every comparison below was prespecified in writing, with its pass
criterion and its classical control fixed before any run. Full protocol
and results files live in [`zchip-code/results/`](zchip-code/results/).

| Result | The numbers | Record |
|---|---|---|
| Two-flip fault recovery (P2) | V14 recovered **2,912 / 2,912** damaged words exactly, **0 silently wrong**, at 14 bits/value. Triple redundancy: 85.71% recovered, **480 silently wrong**, at 15 bits/value. | [P2.md](zchip-code/results/P2.md) |
| A complete model, stored and recovered (P3) | ZBA-Mobile-0.6B — **596,049,920 quantised values** — round-tripped through V14 storage **byte-identical**, 0 undetected damaged weights. | [P3.md](zchip-code/results/P3.md) |
| The scale-table hole, found and closed (P3b) | Fault injection found the one unprotected component: **320,000 / 320,000** single-bit faults in the per-row scale table changed outputs silently. The scales are now V14-coded too: **0 silently wrong** across 980,000 one-flip and 47,530,000 two-flip cases, at **+0.392%** total model size. | [P3b.md](zchip-code/results/P3b.md) |
| Per-role codebooks — R3 (P15) | Assigning codebooks per row-sensitivity class cut six-flip silent errors from **672 → 598.017 (−11.01%)** with every guarantee intact. R3 is the stock stored-form configuration. | [P15.md](zchip-code/results/P15.md) |
| Simulator speed (P1) | The ZMath simulator beat Qiskit Aer on **132 / 132** workloads (1.64×–492×). A cached NumPy sampler beat ZMath on all 132 — that is the headline this project prints for sampling speed. | [P1.md](zchip-code/results/P1.md) |
| The classical counter wins (P4) | A direct classical counter beat the quantum counter on wall time by roughly three orders of magnitude — as prespecified, and printed. | [P4.md](zchip-code/results/P4.md) |

### Certified workloads (issued certificates)

A workload appears in ZChip Auto's router only if a certificate exists.
The full store — kernel, workload, control, machine, protocol item,
verification notes — is [`certs/certificates.json`](certs/certificates.json).

| Kernel | Workload | Factor | Control | Machine class |
|---|---|---|---|---|
| cold-load | Cold load of the V14-stored 0.6B model to fully dequantised tensors | **3.32×** | gguf-py reader + full dequantise | ZChip reference VM (1.5 shared CPUs / 6 GiB) |
| funnel-decode | Funnel decode of the full 0.6B model file | **1.92×** | NumPy reimplementation of the same transform | ZChip reference VM |
| funnel-encode | Funnel encode of the full 0.6B model file | **1.77×** | NumPy reimplementation of the same transform | ZChip reference VM |
| gpu-cold-load | Cold load of the V14-stored 0.6B model into GPU memory | **2.05×** | gguf-py full-dequantise load path | Kaggle 2× Tesla T4 |
| gpu-scrub | Integrity scrub of GPU-resident V14-stored weights | **2.30×** | Host LUT scrub (NumPy) | Kaggle 2× Tesla T4 — measured on the uniform stored form; R3-form re-verification pending |

The three P8 certificates were also measured on the uniform stored form;
their R3-form re-measurement is recorded as pending in the certificate
notes. GPU funnel decode (P11 G2) was measured and **NumPy was faster** —
no certificate, and the loss is printed in
[P11's record](zchip-code/results/P11.md).

## Quick start

ZChip runs on top of **ZMath Code 0.1.8** (Apache 2.0), which is a
separate project and is **not** vendored into this repository:
<https://github.com/ResearchForumOnline/ZMath-Code>

- **Downloads — ZChip Auto (for everyone):** prebuilt Windows and
  Linux binaries are attached to
  [GitHub Releases](https://github.com/ResearchForumOnline/ZChip/releases),
  with a SHA-256 manifest in [`release/manifests/`](release/manifests/).
  First run: it starts once, sits in the system tray, and does nothing
  to any file you have not pointed it at. Conversion of a model is
  always your explicit choice; your originals are never touched. One
  visible off switch stops it entirely. No telemetry by default.
- **Downloads — for developers (ZChip Code + ZChip Server):**
  prebuilt Windows and Linux binaries for both editions are attached
  to the same
  [GitHub Releases](https://github.com/ResearchForumOnline/ZChip/releases)
  page, under the same SHA-256 manifest.
- **Build from source:** each edition is a self-contained Go module —
  `zchip-auto/`, `zchip-server/`, `zchip-code/` — with a built-in
  self-test (`self-test` subcommand).

## Reproduce the numbers

Every published benchmark re-runs from the protocol and results files in
[`zchip-code/results/`](zchip-code/results/) — each result names its
protocol item, its machine, and its control. Reproducing, checking and
publishing checks of any benchmark in this repository is explicitly
permitted under the licence (see LICENSE.md §1); a refuted certificate
is a contribution, and revocations are published in
[CHANGELOG.md](CHANGELOG.md) with the losing numbers.

## The paper

*ZChip: a simulated quantum processor in ZMath Code, and verified storage
for a complete language model* — working paper in preparation; the
hardware (Tuna-9) and embedded-agent sections are prespecified and
pending, and the paper will be published here and on Zenodo when they
land. See [`paper/`](paper/).

## Licence

ZChip is licensed in three tiers (full draft text in
[LICENSE.md](LICENSE.md); the boundary in plain language in
[LICENSING.md](LICENSING.md)):

- **Tier 1 — noncommercial use is free, forever.**
- **Tier 2 — a business with annual profit under US$1,000,000** gets a
  **free 12-month commercial trial**.
- **Tier 3 — at annual profit of US$1,000,000 or more,** the commercial
  licence is **US$1,000,000 per organisation, perpetual**.

The underlying engine, **ZMath Code, is Apache 2.0** and is unaffected
by this licence.

## Citation

Hussain, S. B. *ZChip: a simulated quantum processor in ZMath Code, and
verified storage for a complete language model.* Working paper, 2026.
DOI: not yet assigned (Zenodo, on publication).

Shafaet Brady Hussain
ORCID · 0009-0003-3420-7544
