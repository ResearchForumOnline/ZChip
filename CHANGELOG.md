# Changelog

Certificate revocations are recorded here, with the losing numbers, in
the same ink as the wins.

## ZChip Auto 0.3.9

Windows x64 ZIP queues can opt into reusing compressor and verification
memory with `archive -reuse`. The default allocation policy is unchanged. Each archive still has an independent checksum and full readback.
The ZMath controller disables reuse under low memory. See the
[measurements and limits](release/notes/v0.3.9.md).

## ZChip Auto 0.3.8

ZMath chooses the read-back path from entry size and compression ratio.
Setup can roll back failed file replacements. This version also handles
Windows short names, protects startup settings and avoids unnecessary
model allocations on server refresh. See the [release notes](release/notes/v0.3.8.md).

## ZChip Auto 0.3.7

- Add a Windows x64 ZIP window in the tray and a foreground `zchip-auto archive` command. Verify each new ZIP before a no-replace commit.
- Let Automatic compare four, six and four workers on eligible longer jobs. Use measured headroom, throughput, latency and CPU cost to decide when to return to fewer workers.
- Include pinned native verification in setup and the portable kit. Keep the complete Go read-back path for low memory and standalone use without the DLL.
- Preserve monitor startup, model checks, guide and GGUF drops. Linux x64 keeps the monitor and CLI.

## ZChip Auto 0.3.6

- Read ten exact local values with buttons or a keyboard in **Ask ZChip Mind**. Separate recovered words from file restorations. Keep estimates out of unavailable readings.
- Reuse guide calculations within a session. Shut down the Windows tray and monitor together on a console stop.
- On Windows, wait for idle time before automatic model discovery and pause a running automatic check when the PC becomes busy. A queued manual check has priority over a queued automatic check.
- Include the recovery and validation changes from the 0.3.5 development build. The optional decoder example supports two independent prompts and reusing matching token prefixes in a private session.

[Release notes](release/notes/v0.3.6.md)

## ZChip Auto 0.3.5 development build

- Check the full managed guide file against the verified original on every pass. Reuse the previous full V14 validation only for a byte-for-byte match.
- Use ZMath Code to balance GGUF recovery groups and budget verified corrections. When at most 16 blocks need repair, copy and patch after verification. Keep the original streamed repair for larger cases.
- Keep existing recovery files compatible. Require complete SHA-256 readback of the new file and recheck both input files before publishing it.

[Release notes](release/notes/v0.3.5.md)

## ZChip Auto 0.3.4

- Restart CPU sampling after a missing or inconsistent Windows or Linux reading.
- Ignore impossible battery percentages and retain the lowest valid percentage on systems with multiple batteries.
- Use ZMath Code in Server source builds to assess parallel file scan trials. Retain the serial count if readings disagree.

[Release notes](release/notes/v0.3.4.md)

## ZChip Auto 0.3.3

- Wait for reliable CPU samples and two readings at or below 70% after a busy period.
- Keep scheduled model checks in place when a manual check has to wait.
- Check recovery data, sizes and ages before reusing a saved model result. Exercise the bundled ZMath scheduler in `self-test`.

[Release notes](release/notes/v0.3.3.md)

## ZChip Auto 0.3.2

- Validate all 5,623,808 ZChip Mind weights while expanding the guide's token table in bounded blocks.
- Resume grouped decoding after a correctable error. Auto and Server source builds share the same ZMath-generated V14 table.
- Keep the existing model format, signed values, recovery records and backup behavior.

[Release notes](release/notes/v0.3.2.md) · [Paired measurements](zchip-code/results/mind-decode.md)

## ZChip Auto 0.3.1

- On Windows, include an explicitly configured portable TalkToAi Code profile in regular model checks. The existing local storage, disk, power and load checks still apply.
- Run `talk-models` or `talk-models --json` for a read-only comparison of filenames and byte counts in that profile. The report omits folder paths and settings.
- The monitor shows how many bytes a short download lacks and flags files larger than a supported release. It can still recover a small missing tail with an existing recovery record.

[Version notes](release/notes/v0.3.1.md)

## 27 December 2026 · ZChip Auto 0.3.0

- Automatic recovery on Windows for 16 Fit 3 and Muse Q releases and two Qwen3.5 files. The monitor shows verification, delays and the path of any recovered copy.
- The faster GGUF verification path checks every byte. Off cancels a running pass. Checks respect activity, power, load, disk retries and free space.
- Windows and Linux also support a single explicit model operation. Existing ZChip Mind backup and repair semantics and the ZChip Licence 1.0 are unchanged.

[Release notes](release/notes/v0.3.0.md) · [Tests and limits](zchip-code/results/auto-030.md)

## 26 December 2026 · ZChip Licence 1.0

Finalised the [software licence](LICENSE.md) and its [summary](LICENSING.md).
The commercial trial starts at first commercial deployment. Perpetual
licences cover every upgrade. The paper and ZMath Code keep their
separate licences. Historical release files retain their original contents.

## v0.2.1

[ZChip Auto release notes](release/notes/v0.2.1.md) · [Checksums](release/manifests/v0.2.1-sha256.txt)

- Keep the self-test decision log separate from a running desktop monitor.
  Check for a matching data directory before using a live monitor from the CLI.
- Time short Windows benchmarks with the performance counter and keep
  existing calibration if a timing fails.
- Release a dedicated console on Windows sign-in while retaining the tray icon.
- Code, Server, the developer bundle and the published measurements are unchanged.

## v0.2.0

[Release notes](release/notes/v0.2.0.md) · [Downloads](https://github.com/ResearchForumOnline/ZChip/releases/tag/v0.2.0) · [Checksums](release/manifests/v0.2.0-sha256.txt)

### Applications

- Windows x64 now has a per-user Auto installer with startup at sign-in.
  Uninstalling keeps local data and backups. Portable Windows and Linux
  executables remain available.
- The [local monitor](docs/monitor.png) shows managed-file checks, repair
  notes, four CPU comparisons and routing decisions. Auto verifies the
  complete bundled model and backs up a damaged copy before restoring it.
- Ask ZChip Mind matches short questions to eight topics and explains
  current readings locally. It declines unfamiliar wording and cannot run
  commands. Topic buttons remain available when model matching is unavailable.
- Auto and Server support read-only `vault scan` for raw packed V14 streams.
  Repairs preserve the previous file and stop if any word is rejected.
  Both applications use loopback endpoints and require matching workload,
  machine, certificate and local calibration evidence for routing.
- The [Windows developer kit](release/developer/) bundles Code, Server,
  ZMath Code 0.1.8 and [local programs and a circuit](zmath/).
  [codebooks.zm](zmath/codebooks.zm) generates the lookup tables embedded in
  Auto and Server. The [build tool](release/maketables/main.go) checks
  the generated output against both tracked copies.
- Code adds offline `phase` planning and `sweep` verification of complete
  P7 simulation records. The [Auto website](docs/index.html) now includes
  an interactive V14 decoder. [Code and Server](docs/code.html) have a
  separate guide to downloads, commands and research.

### Measurements and publication

- In [P23](zchip-code/results/P23.md), the clean Windows file check fell
  from 87.0283 to 54.9118 ms at the median against 0.1.0-dev. **Sparse
  repair was slower**, rising from 128.5517 to 135.7528 ms. The new build
  kept verified backups in all 15 timed repairs. [P22](zchip-code/results/P22.md)
  measured in-memory operations separately.
- [P20](zchip-code/results/P20.md) reports simulated readout accuracy,
  shot budgets and circuit counts. [P7](zchip-code/results/P7-convergence.md)
  reports convergence over one trillion simulated shots. Raw logs remain
  private.
- [*ZChip and One Trillion Simulated Shots*](docs/zchip-trillion.pdf)
  is available through [Zenodo](https://doi.org/10.5281/zenodo.25643449).
  CC BY 4.0 applies only to the new PDF. ZChip’s software terms are unchanged.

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
