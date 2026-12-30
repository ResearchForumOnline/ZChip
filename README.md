# ZChip

**ZChip Auto can recover a damaged AI download without downloading it again.**
Windows Auto prepares recovery data for supported models while the PC is idle.
It saves a verified copy and keeps your original intact. It also checks all
5,623,808 weights in its built-in guide, ZChip Mind.
The monitor, guide and CPU benchmarks work offline without an account.

**[Create verified ZIPs on Windows x64](zchip-auto/ARCHIVES.md).** Right-click the ZChip tray icon, choose **Create verified ZIPs**, and select up to eight local files. Version 0.3.9 adds an optional command-line mode for reusing memory. The default keeps the previous allocation policy. Automatic can test six workers during a long job and retains six only after a measured gain over four. Every ZIP is read back before saving, and the originals stay in place.

[Windows x64 setup](https://github.com/ResearchForumOnline/ZChip/releases/download/v0.3.9/ZChip-Auto-Setup-x64.exe) ·
[Portable ZIP with native verification](https://github.com/ResearchForumOnline/ZChip/releases/download/v0.3.9/ZChip-Auto-Portable-x64.zip) ·
[Single Windows x64 executable](https://github.com/ResearchForumOnline/ZChip/releases/download/v0.3.9/zchip-auto-windows-amd64.exe) ·
[Linux x64](https://github.com/ResearchForumOnline/ZChip/releases/download/v0.3.9/zchip-auto-linux-amd64) ·
[Windows developer ZIP](https://github.com/ResearchForumOnline/ZChip/releases/download/v0.2.1/ZChip-Developer-Windows-x64.zip)

[Release notes](release/notes/v0.3.9.md) ·
[SHA-256 checksums](release/manifests/v0.3.9-sha256.txt) ·
[Website](https://researchforumonline.github.io/ZChip/) ·
[Paper on Academia.edu](https://www.academia.edu/184886102/ZChip_and_One_Trillion_Simulated_Shots) ·
[Monitor screenshot](docs/monitor.png) ·
[Watch the film](https://www.youtube.com/watch?v=8Olt3gI9McQ)

[Auto 0.3.4](release/notes/v0.3.4.md) checks CPU intervals and battery readings in ZMath Code on Windows and Linux. If an operating system reading fails, Auto waits for a fresh interval before running automatic work.

[Auto 0.3.3](release/notes/v0.3.3.md) checks CPU load before starting model checks. A busy PC gets two readings at or below 70% before work resumes. Since [0.3.1](release/notes/v0.3.1.md), Auto also supports portable TalkToAi Code profiles on Windows. Use `talk-models` to compare model file sizes without starting the monitor or reading large downloads.

### Inside [Auto 0.3.6](release/notes/v0.3.6.md)

Open **Ask ZChip Mind → Exact counts** to inspect ten readings with a keyboard or mouse. The monitor reports in-memory corrections separately from file restorations. During a Windows automatic model check, Auto pauses when you return to the computer or the CPU becomes busy. The current check resumes when conditions allow. Background work can take longer.

### Measurements from the 0.3.5 development build

* **Keep the foreground responsive.** On Windows, scheduled model discovery now waits for idle time before probing files. With an active-user signal, a repeatable test saw 135 attempted opens fall to zero. [Check the conditions](zchip-code/results/foreground.md).
* **Answer guide questions with less computation.** ZMath Code simulates four rotating arms to lay out learned vectors in four lanes. The guide reuses each input across four scores. In two 18-round tests on one PC, median time per complete answer fell by about 30%. [Read the comparisons](zchip-code/results/guide-four-lane.md).
* **Reuse verified work.** Repeated checks allocate less memory. Small GGUF repairs can skip reconstructing a second time. A fresh copy must still pass full SHA-256 readback. [See what improved and what varied](zchip-code/results/model-io.md).

### Recovery and research

**[ZChip Mind software decoder](zchip-code/mind-zmath/)**. This opt-in diagnostic runs the bundled Mind model in software. The monitor keeps its topic-based guide. The diagnostic is separate from normal background checks.

**[ZChip Mind guide loading](zchip-code/results/mind-decode.md)**. The new ZMath-generated decoder checks all 77 model tensors. Auto expands only the guide's token values. Two paired runs on a Windows PC each measured 416,128 fewer bytes allocated per in-memory guide load.

**[Faster GGUF verification](zchip-code/results/gguf-overlap.md)**. Checking every byte of a 5.63 GB Qwen3.5 9B file took a median 21.54 seconds, down from 37.78 seconds on one Windows PC. All eight full-file hashes matched. The measurement covers offline file integrity checks.

**[Try a repair in your browser](https://researchforumonline.github.io/ZChip/recovery.html)**. Change a disposable 32 MiB sample, inspect its SHA-256 and test a fault that ZChip must refuse. No personal files are opened.

**[Read the working paper on offline GGUF recovery](paper/gguf-recovery/)**. A 250.38 MB recovery file restored 36 deliberately damaged blocks in a 30.13 GB copy of Fit 3. The paper documents successful repairs, failure cases and the extra processing cost of double parity.

* [Automatic recovery on Windows](zchip-code/GGUF.md) covers 16 Fit 3 and Muse Q downloads and two specific Qwen3.5 files in Ollama. After a complete file passes its SHA-256 check, Auto creates a private `.zcr` record. The monitor shows checks, delays and the path of any verified recovery. Keep independent backups.
* [Auto startup](zchip-code/results/monitor-startup.md) now retains 25.25 MiB less decoded data for the built-in guide. The [V14 scanner](zchip-code/results/scan-plan.md) compares serial and parallel work locally before using extra cores on large, uniform files.
* [Signed V14 interchange](zmath/SIGNED.md) explains the two signed conventions. Explicit conversion preserved all 17,330 tested row scores on ZChip Mind.

The Server and Code changes require a source build. ZChip works on
the files and operations it handles. Installing it does not accelerate
unrelated applications or change your system performance settings.

## Quick start

The Windows downloads are unsigned. Quit any running copy from the tray before updating. Compare your download with the checksum manifest. For Windows setup, use
`Get-FileHash .\ZChip-Auto-Setup-x64.exe` in PowerShell. On Linux, use
`sha256sum zchip-auto-linux-amd64`.

- **Windows setup** installs for your account. Choose **Install** and **Finish**.
  Auto opens the monitor and registers startup at sign-in unless a startup
  entry already exists. No administrator access or separate runtime is required.
- **Portable Windows** opens the monitor when you double-click the executable.
  Startup at sign-in is optional.
- **Linux** users can run `chmod +x zchip-auto-linux-amd64`, then
  `./zchip-auto-linux-amd64 run`. Open <http://127.0.0.1:38114/> on that computer.

On Windows, closing the tab leaves Auto in the tray. **Off** stops background
checks and routing while keeping the vault readable. Choose **Quit ZChip** to
exit. Removing the installed app through **Settings → Apps → Installed apps**
keeps local data and repair backups. See [privacy and local storage](docs/privacy.html).

### In the monitor

- **Check now** compares the entire managed file with the embedded original,
  including its header and scales. Repairs keep the previous file as a backup.
  Custom model overrides stay separate.
- **Ask ZChip Mind** explains the current session. Choose an exact count, one of eight topics or
  ask a short question. The local matcher uses the bundled model’s token
  embeddings to select a prepared explanation and fills in current readings.
  It often declines unfamiliar wording. The topic buttons work independently.
  Questions cannot change settings, and Auto sends no telemetry.
- **Run benchmarks** compares clean and damaged V14 scans, a file scan and
  a dot product against their baselines. Auto shows both medians from 11 runs
  per method after warm-up. A file hash and a V14 scan do different work.

On the [held-out question set](zchip-auto/testdata/ask-audit.txt), the topic classifier alone
matched 15 of 48 supported questions correctly, declined 33 and declined all
30 unsupported questions. A word-overlap baseline matched 20 of 48 and declined
29 of 30 unsupported questions. This test excludes direct count requests. Use a topic or count button
when precision matters. The guide has no general chat capability.

### Command line

Substitute the path to your executable for `zchip-auto`.

| Command | Purpose |
|---|---|
| `zchip-auto self-test` | Run the built-in checks. |
| `zchip-auto status` | Inspect the switch and live status. |
| `zchip-auto ask "What does V14 check?"` | Ask the running guide about this session. |
| `zchip-auto autostart status` | Check sign-in registration. Use `enable` or `disable` to change it. |
| `zchip-auto vault scan FILE WORDS` | Inspect a raw packed V14 stream without changing it. |
| `zchip-auto vault scrub FILE WORDS` | Attempt to repair the stream. **This can rewrite the file.** |

Both vault commands need a complete, LSB-first 14-bit stream with zero
padding and the exact word count. Scrub skips the rewrite if any word is
rejected and keeps a sibling `.bak-*` file on successful repair. Recovery
assumes at most two flips per word. A different valid word can pass a scan,
so use a trusted reference to check the complete file. Keep GGUF files,
ZCMIND14 containers and ordinary documents out of these commands.

## Developer editions

Extract the [Windows x64 developer ZIP](https://github.com/ResearchForumOnline/ZChip/releases/download/v0.2.1/ZChip-Developer-Windows-x64.zip)
in full. Open `Open-ZChip-Code.cmd` and try these commands.

```bat
.\zchip-code.exe check zmath\vault.zm
.\zchip-code.exe run zmath\vault.zm
.\zchip-code.exe run zmath\phase.zq
```

After reviewing the [examples](zmath/), open `Run-ZM-Tests.cmd` to verify the
packaged files, check syntax and run the four `.zm` tests locally.

- [ZChip Code](zchip-code/) detects the verified ZMath Code 0.1.8 runtime in
  the Windows kit. Standalone builds can use a separate
  [ZMath installation](https://github.com/ResearchForumOnline/ZMath-Code).
  The offline `phase` planner and `sweep` log auditor work without the engine.
  Only use the optional `ai ask` command if you want to send a prompt to a
  configured external provider.
- [ZChip Server](zchip-server/) runs scheduled vault checks and exposes status,
  metrics and routing decisions on loopback. A route needs a valid certificate,
  an exact workload and machine match, and a matching local calibration win.

### How ZMath feeds the shipped applications

[codebooks.zm](zmath/codebooks.zm) generates both lookup tables used by the
packed scanners in [Auto](zchip-auto/packed_scan.go) and [Server](zchip-server/packed_scan.go).
The build tool runs the ZMath audit, calls `emit` and packs the V14 and F′-524
states into 32,768 bytes. Both binaries embed the tables. Routine scans work
without a separate engine. See the [independent checks](zmath/VERIFICATION.md).

With Go and ZMath Code 0.1.8 on PATH, run `go run ./release/maketables/main.go`
from the repository root to check both tracked tables. Each edition is a
separate Go module. Run `go test ./...` and `go build .` inside its directory.
See [Windows builds](release/windows/), [kit packaging](release/developer/)
or [all releases](https://github.com/ResearchForumOnline/ZChip/releases).

## Research results

The project studies V14 storage and the classical simulation of a small
quantum processor. The measurements establish neither a system-wide speed
increase nor a quantum hardware advantage.

### Windows file checks and repair

[P23](zchip-code/results/P23.md) timed `vault scrub` on one Windows x64 PC
with a warm file cache. Each run included process launch, file I/O and exit.
The stream contained 5,623,808 packed words from ZChip Mind, excluding the
header and scales. Each condition used 15 alternating pairs.

| Median time | 0.1.0-dev | 0.2.0 | Faster runs for 0.2.0 |
|---|---:|---:|---:|
| Clean input | 87.0283 ms | 54.9118 ms | 14 of 15 |
| Sparse repair | 128.5517 ms | 135.7528 ms | 7 of 15 |

**Repair was slower at the median.** All 15 repairs in 0.2.0 retained verified
backups. The earlier build retained none. [P22](zchip-code/results/P22.md)
measured a different task on 596,049,920 synthetic words. The direct clean
scan took 0.3801 s versus 3.9892 s for unpacking and checking, entirely in
memory.

### Storage and simulation records

| Result | The numbers | Record |
|---|---|---|
| Single-rotation readout (P20) | At 8,192 shots per axis, combining adjacent angles cut expected RMSE from 0.018934 to 0.007818 across 64 simulated targets. It required twice as many circuit executions. | [P20.md](zchip-code/results/P20.md) |
| Two-flip fault recovery (P2) | V14 recovered **2,912 / 2,912** damaged words exactly, **0 silently wrong**, at 14 bits/value. Triple redundancy: 85.71% recovered, **480 silently wrong**, at 15 bits/value. | [P2.md](zchip-code/results/P2.md) |
| A complete model, stored and recovered (P3) | ZBA-Mobile-0.6B — **596,049,920 quantised values** — round-tripped through V14 storage **byte-identical**, 0 undetected damaged weights. | [P3.md](zchip-code/results/P3.md) |
| The scale-table hole, found and closed (P3b) | Fault injection found the one unprotected component: **320,000 / 320,000** single-bit faults in the per-row scale table changed outputs silently. The scales are now V14-coded too: **0 silently wrong** across 980,000 one-flip and 47,530,000 two-flip cases, at **+0.392%** total model size. | [P3b.md](zchip-code/results/P3b.md) |
| Per-role codebooks — R3 (P15) | For six flips, direct substitutions into a different valid word fell from 672 to 598.017 (−11.01%). **Wrong outputs across the full decoder rose from 34,720 to 35,237.879 (+1.49%).** These are weighted experimental counts. R3 remains the stock configuration. | [P15.md](zchip-code/results/P15.md) |
| Simulator speed (P1) | The ZMath simulator beat Qiskit Aer on **132 / 132** workloads (1.64×–492×). A cached NumPy sampler beat ZMath on all 132 — that is the headline this project prints for sampling speed. | [P1.md](zchip-code/results/P1.md) |
| The classical counter wins (P4) | A direct classical counter beat the quantum counter on wall time by roughly three orders of magnitude — as prespecified, and printed. | [P4.md](zchip-code/results/P4.md) |

### Five research certificates

These measurements use uniform V14 storage for **ZBA-Mobile-0.6B**, a separate
research model. R3 requires its own measurements. Auto’s local CPU benchmarks
and routing decisions are separate from these results. See the
[certificate records](certs/certificates.json) for hardware, controls and verification notes.

| Kernel | Workload | Factor | Control | Machine class |
|---|---|---|---|---|
| cold-load | Cold load of the V14-stored 0.6B model to fully dequantised tensors | **3.32×** | gguf-py reader + full dequantise | ZChip reference VM (1.5 shared CPUs / 6 GiB) |
| funnel-decode | Funnel decode of the full 0.6B model file | **1.92×** | NumPy reimplementation of the same transform | ZChip reference VM |
| funnel-encode | Funnel encode of the full 0.6B model file | **1.77×** | NumPy reimplementation of the same transform | ZChip reference VM |
| gpu-cold-load | Cold load into GPU memory, 9.944 s vs 20.433 s | **2.05×** | gguf-py full dequantisation and transfer | Kaggle, one of two Tesla T4 GPUs |
| gpu-scrub | Scan of GPU-resident weights, 2.922 s vs 6.706 s | **2.30×** | Host LUT scrub (NumPy) | Kaggle, one of two Tesla T4 GPUs |

The [P11 V4 confirmation run](zchip-code/results/P11.md) used an amended cold-load
acceptance test. The load comparisons excluded lazy memory mapping. The resident
scan excluded initial transfer. **NumPy won GPU delivery** in 2.121 s versus 5.172 s.
NumPy started from extracted words, while ZMath read the `.z14` container.
See [GPU-resident V14 storage, cold load and integrity scrubbing of a 0.6B model on commodity accelerators](https://www.academia.edu/184881755/GPU_resident_V14_storage_cold_load_and_integrity_scrubbing_of_a_0_6B_model_on_commodity_accelerators).

## Papers and reproducibility

Two new working papers test ZChip in local language models.
[SpectraMind-Q ZChip Fit 3](paper/spectramind-q-fit-3/) improved from 142 to 152
correct answers out of 200. The experimental [Muse Q ZChip Glimmer 1.5 30B](paper/muse-q-glimmer-1-5/)
fell from 144 to 139. The [paper index](paper/) links both PDFs, DOIs and model downloads.

Hussain, S. B. (2026). [*ZChip and One Trillion Simulated Shots*](docs/zchip-trillion.pdf).
[Zenodo DOI 10.5281/zenodo.25643449](https://doi.org/10.5281/zenodo.25643449).
The [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) grant applies
only to that PDF. The software, source code, data and other project materials
retain their existing terms.

The [P7 analysis](zchip-code/results/P7-convergence.md) compares 96 simulated
circuits with reference probabilities from the same simulator. Of the 49
circuits with variable outcomes, 48 finished closer to the reference than
they started. The raw logs are private. The repository includes
[derived results](zchip-code/results/P7-convergence.json) and the
[analysis script](zchip-code/research/p7_convergence.py). Replaying the
full audit requires the original logs.

The separate paper on the simulated processor and verified model storage
remains in preparation. Its Tuna-9 hardware and embedded-agent sections
are still pending. See the [paper record](paper/).

[Protocols and results](zchip-code/results/) describe the controls, hardware
and inputs for the other experiments. [Section 1 of the licence](LICENSE.md)
permits reproducing, checking and publishing checks of the benchmarks.
[The changelog](CHANGELOG.md) records certificate revocations.

## Licence

ZChip has three licence tiers. Read the [ZChip Licence 1.0](LICENSE.md) and
[plain-language summary](LICENSING.md).

- **Tier 1 — noncommercial use is free, forever.**
- **Tier 2 — a business with annual profit under US$1,000,000** gets a
  **free 12-month commercial trial** from first commercial deployment.
- **Tier 3 — at annual profit of US$1,000,000 or more, or after the trial,**
  continued commercial use requires a written **US$1,000,000 licence per
  organisation**. It covers every version and upgrade forever.

The underlying engine, **ZMath Code, is Apache 2.0** and is unaffected
by this licence.

Shafaet Brady Hussain · [ORCID 0009-0003-3420-7544](https://orcid.org/0009-0003-3420-7544)
