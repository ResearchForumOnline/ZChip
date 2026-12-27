# Automatic packed V14 scans on Windows x64

On a four-core test PC, the guarded scanner selected parallel work in **four of ten sustained batches** and **three of ten on replay**. The selected batches showed 7.4% to 32.7% lower median file-scan time. The other batches stayed serial. First calls and full command launches were inconsistent, with substantial losses on the first launch of new binaries. Treat this as an optimisation for qualifying repeated file scans. There is no demonstrated general startup gain.

[Initial measurements](scan-plan.json) and [complete replay](scan-plan-replay.json) contain the timed pairs, decisions and verified counter values. The [reproduction script](../research/scan_plan.py) and [Go test overlay](../research/scan_plan_test.go.txt) regenerate the comparison without a network connection. The frozen previous readers use the same current low-level lookup table and decoder.

Measured 27 December 2026 on Windows amd64 with Go 1.27.5, an Intel Core i5-6400 with four logical CPUs and GOMAXPROCS=4. Each module used the same machine. These elapsed times describe specific file operations on this PC. They do not measure model inference, whole-system performance, server request capacity or cold storage.

## Scope and decision

The file path uses the existing lookup decoder and checks the same file and padding rules. It probes only uniform files of at least 7 MiB on eligible spans of at least 262,144 words. The initial serial count contributes directly to the answer. With at most four workers including the caller, the process tries serial then parallel, followed by parallel then serial, on the same 448 KiB prefix. Both pairs must show at least 20% lower parallel time and exact equality of every counter. A lost pair, timer problem, unequal result or measurements totalling over 2 ms ends the trial in serial mode. This limit is checked between measurements and cannot interrupt an in-progress scan. It does not cap time spent waiting for the OS scheduler.

The decision stays in process memory. If its width exceeds the current Go limit, or another scan holds the single nonblocking slot, that read runs serially. Mixed rows, repair writes, verification of repaired bytes and the standalone in-memory API stay serial. No application routing permissions, files on disk or CPU settings are changed by the decision.

## Inputs and method

The comparator links frozen copies of the previous ScanPackedFile and ScrubAgentWeights bodies into an isolated Go test executable. Both arms run the real readers and matching validation. The current arm calls the new production entry points. The per-file timers include open, metadata, allocation, read, validation, counter assembly and close. Windows QueryPerformanceCounter measures the elapsed intervals. Test fixture preparation, verification of returned counters and post-run checksums are outside the timed region. We populated the OS file cache during fixture preparation and did not flush it. The machine was shared with other work and load varied. The 16 pairs alternate previous-first and current-first, starting with previous. The separate first pair, current-first, sets a decision before the 16 reuse pairs. The 16 fresh-plan pairs reset that decision before each pair in test code only. Timing order and unrounded raw results are in the accompanying JSON.

* BundledMind is the complete 9,957,711-byte ZCMIND14 file, SHA-256 dff41a443769826f5158cd3b20fd8e3b4a0b2ef673b521a5badb703f8ddda09e. Each module read this exact checked-in fixture.
* PackedClean concatenates its tensor streams in original order without header or scale tables. All tensor boundaries are whole seven-byte groups. This is 5,623,808 words or 9,841,664 bytes.
* PackedFaults uses the same file layout with 1, 2 or 3 bit flips cyclically every 1,009 words, beginning at the first word. Every scan returned 5,618,234 valid, 5,574 detected, 3,716 recoverable and 1,858 rejected. The benchmark never writes repairs.
* PackedLarge repeats the clean tensor stream four times in one 39,366,656-byte file. It is a throughput fixture derived from actual data.
* SingleBlock is the first 1,048,576 words or 1,835,008 bytes. No calibration is permitted here.

Every timed file reader result must equal the complete expected counter structure, including the two codebook splits and byte and file totals. Each file also matched its exact pre-scan digest after the timed runs. Differences between two serial runs reflect ordinary noise or small control-path differences. Time change is 100 × (current median / previous median − 1), so negative is faster. The medians average the two central values. Faster pairs count strict lower elapsed times. The parallel column counts calls where the decision selected a parallel width.

## Paired end-to-end file times

| Module | Input | Decision | Previous ms | Current ms | Time change % | Faster pairs | Parallel decisions |
|---|---|---:|---:|---:|---:|---:|---:|
| auto | BundledMind | reuse | 12.571 | 11.967 | -4.8 | 10/16 | 0/16 |
| auto | BundledMind | fresh | 11.796 | 11.102 | -5.9 | 8/16 | 6/16 |
| auto | PackedClean | reuse | 6.541 | 5.525 | -15.5 | 14/16 | 16/16 |
| auto | PackedClean | fresh | 6.301 | 6.120 | -2.9 | 10/16 | 9/16 |
| auto | PackedFaults | reuse | 6.740 | 4.808 | -28.7 | 16/16 | 16/16 |
| auto | PackedFaults | fresh | 11.362 | 10.143 | -10.7 | 7/16 | 0/16 |
| auto | PackedLarge | reuse | 25.562 | 19.386 | -24.2 | 16/16 | 16/16 |
| auto | PackedLarge | fresh | 25.191 | 25.739 | 2.2 | 8/16 | 7/16 |
| auto | SingleBlock | reuse | 1.235 | 1.331 | 7.8 | 6/16 | 0/16 |
| auto | SingleBlock | fresh | 1.213 | 1.221 | 0.7 | 5/16 | 0/16 |
| server | BundledMind | reuse | 11.019 | 12.704 | 15.3 | 8/16 | 0/16 |
| server | BundledMind | fresh | 10.725 | 10.446 | -2.6 | 13/16 | 9/16 |
| server | PackedClean | reuse | 6.765 | 7.092 | 4.8 | 5/16 | 0/16 |
| server | PackedClean | fresh | 7.218 | 7.286 | 0.9 | 6/16 | 4/16 |
| server | PackedFaults | reuse | 8.050 | 6.207 | -22.9 | 15/16 | 16/16 |
| server | PackedFaults | fresh | 7.262 | 6.463 | -11.0 | 14/16 | 11/16 |
| server | PackedLarge | reuse | 26.230 | 27.982 | 6.7 | 3/16 | 0/16 |
| server | PackedLarge | fresh | 25.297 | 20.796 | -17.8 | 13/16 | 10/16 |
| server | SingleBlock | reuse | 1.428 | 1.487 | 4.1 | 7/16 | 0/16 |
| server | SingleBlock | fresh | 1.489 | 1.472 | -1.1 | 10/16 | 0/16 |

Of the ten reuse batches, four selected parallel mode. In these four batches, the current reader won 14, 16, 16 and 15 of 16 pairs and used 15.5% to 28.7% less time at the median. In particular the single Server clean reuse batch did not select parallelism, and the slower serial results above are included. Neither model-container reuse batch selected parallelism, so these runs cannot establish faster managed-agent checks. Fresh-plan results are mixed and are weaker evidence than the qualifying repeated file cases. The observations are descriptive and do not establish a universal speedup.

## First call in each fixture process

Each first pair ran current first. Zero workers means the size guard skipped the probe. One means serial was selected. These individual observations give context for the paired series.

| Module | Input | Previous ms | Current ms | Workers |
|---|---|---:|---:|---:|
| auto | BundledMind | 12.425 | 11.651 | 1 |
| auto | PackedClean | 6.760 | 5.430 | 4 |
| auto | PackedFaults | 6.255 | 5.272 | 4 |
| auto | PackedLarge | 25.284 | 18.917 | 4 |
| auto | SingleBlock | 1.447 | 2.759 | 0 |
| server | BundledMind | 12.015 | 11.195 | 1 |
| server | PackedClean | 7.182 | 7.650 | 1 |
| server | PackedFaults | 7.457 | 6.132 | 4 |
| server | PackedLarge | 54.577 | 35.124 | 1 |
| server | SingleBlock | 4.297 | 4.545 | 0 |

## Full command activation

The replay also compared two freshly built executables for each edition. One build used the previous reader only for the scan command. Both builds had the same current entry point, parser and output code. Each of 16 pairs launched two **new processes** on PackedClean. We timed the entire `vault scan FILE WORDS` command from process creation through captured output and exit. Every process returned success and all expected counts. We kept the first launches, with previous first, and alternated the order thereafter. No command timing is included in either in-process table. These are source builds without installer resources.

| Edition | Previous first ms | Current first ms | Previous median ms | Current median ms | Faster pairs |
|---|---:|---:|---:|---:|---:|
| Auto | 183.333 | 2,470.227 | 52.562 | 45.839 | 7/16 |
| Server | 194.775 | 695.691 | 45.729 | 45.502 | 10/16 |

The first launches were sharply slower for both new builds. Their cause was not isolated. Each first launch used a separate new executable and the host was shared. The measurements cannot identify how much of this delay came from process startup, the filesystem, or the scanner. The time reported below for a prefix probe is measured inside an existing process and should not be subtracted from the whole-command time. Both JSON files contain the same two command records for convenience. This was one command experiment.

## Separate process launches and probe costs

For each module, 16 alternating pairs launched fresh Go test processes using the same test executable, each to inspect PackedClean once. The wall measurement includes process creation and test harness startup. The scan timer includes only the file operation in that fresh process. This does not establish the startup speed of the packaged desktop app or server service. Scan-only medians in these fresh processes rose by 1.5% and 2.4% even though process-wall medians fell. There is no general first-call speedup claim.

| Module | Timing | Previous ms | Current ms | Time change % | Faster pairs | Parallel decisions |
|---|---|---:|---:|---:|---:|---:|
| auto | process | 43.384 | 41.051 | -5.4 | 7/16 | 4/16 |
| auto | scan only | 7.802 | 7.915 | 1.5 | 9/16 | 4/16 |
| server | process | 47.267 | 43.373 | -8.2 | 13/16 | 6/16 |
| server | scan only | 7.962 | 8.157 | 2.4 | 9/16 | 6/16 |

In a separate 32-decision probe sample per module, extra time is the sum of all measured probe scans after the first serial scan, whose count is reused. This excludes small timing and dispatch overheads. ProbeCost JSON rows are [selected width, serial ns, parallel ns, optional parallel ns, optional serial ns].

| Module | Selected parallel | Median extra ms | Maximum extra ms | Median total ms |
|---|---|---:|---:|---:|
| auto | 20/32 | 0.333 | 0.466 | 0.482 |
| server | 20/32 | 0.334 | 0.422 | 0.483 |

## Second run from the reproduction script

The second run used the same scan implementation and fixtures in a later checkout with the local model command dependencies in place. The Python harness launched the new test processes. The first run used PowerShell to orchestrate those process launches, which can affect wall times. All 16 pairs per batch are retained. The in-process first-call times are in the replay JSON under `initial`.

| Module | Input | Decision | Previous ms | Current ms | Time change % | Faster pairs | Parallel decisions |
|---|---|---:|---:|---:|---:|---:|---:|
| auto | PackedClean | reuse | 6.268 | 4.221 | -32.7 | 16/16 | 16/16 |
| auto | PackedClean | fresh | 9.338 | 10.662 | 14.2 | 8/16 | 1/16 |
| auto | PackedFaults | reuse | 12.511 | 9.895 | -20.9 | 9/16 | 0/16 |
| auto | PackedFaults | fresh | 7.849 | 7.750 | -1.3 | 9/16 | 8/16 |
| auto | BundledMind | reuse | 10.224 | 10.404 | 1.8 | 8/16 | 0/16 |
| auto | BundledMind | fresh | 10.265 | 9.682 | -5.7 | 11/16 | 11/16 |
| auto | SingleBlock | reuse | 1.297 | 1.292 | -0.4 | 9/16 | 0/16 |
| auto | SingleBlock | fresh | 1.263 | 1.312 | 3.9 | 5/16 | 0/16 |
| auto | PackedLarge | reuse | 26.761 | 26.046 | -2.7 | 8/16 | 0/16 |
| auto | PackedLarge | fresh | 26.358 | 25.425 | -3.5 | 11/16 | 2/16 |
| server | PackedClean | reuse | 7.987 | 9.686 | 21.3 | 7/16 | 0/16 |
| server | PackedClean | fresh | 8.110 | 7.385 | -8.9 | 9/16 | 8/16 |
| server | PackedFaults | reuse | 7.038 | 4.932 | -29.9 | 11/16 | 16/16 |
| server | PackedFaults | fresh | 7.356 | 5.154 | -29.9 | 12/16 | 12/16 |
| server | BundledMind | reuse | 10.231 | 9.470 | -7.4 | 12/16 | 16/16 |
| server | BundledMind | fresh | 11.336 | 11.738 | 3.5 | 10/16 | 6/16 |
| server | SingleBlock | reuse | 1.151 | 1.161 | 0.9 | 6/16 | 0/16 |
| server | SingleBlock | fresh | 1.165 | 1.259 | 8.0 | 7/16 | 0/16 |
| server | PackedLarge | reuse | 48.263 | 53.340 | 10.5 | 7/16 | 0/16 |
| server | PackedLarge | fresh | 33.188 | 35.961 | 8.4 | 10/16 | 2/16 |

This time the process selected parallel scans in three of ten reuse batches. Auto PackedClean and Server PackedFaults again selected parallel work and had lower median times. Server BundledMind also selected parallel work, with a 7.4% lower median. Other batches illustrate the uncertainty. Server PackedClean stayed serial and took 21.3% longer in the reuse batch. Server PackedLarge stayed serial and took 10.5% longer. In the fresh-plan series, Auto PackedClean was 14.2% slower and Server PackedFaults was 29.9% faster.

| Module | Timing | Previous ms | Current ms | Time change % | Faster pairs | Parallel decisions |
|---|---|---:|---:|---:|---:|---:|
| auto | process | 40.684 | 39.363 | -3.2 | 8/16 | 5/16 |
| auto | scan only | 7.873 | 7.935 | 0.8 | 10/16 | 5/16 |
| server | process | 47.058 | 52.276 | 11.1 | 8/16 | 0/16 |
| server | scan only | 8.601 | 9.721 | 13.0 | 7/16 | 0/16 |

| Module | Selected parallel | Median extra ms | Maximum extra ms | Median total ms |
|---|---|---:|---:|---:|
| auto | 23/32 | 0.330 | 0.520 | 0.478 |
| server | 0/32 | 0.158 | 1.494 | 0.315 |

Both runs used one Windows PC. Scheduling varied across trials and ordinary serial baselines also varied. Repeated measurements on this PC describe local variation. Generalisation to other machines requires separate tests. The percentage range for selected batches is conditional on the local decision. It is unsuitable as an unconditional expected gain.

## Rejected pilot

The earlier pilot used four pairs on 196,608 words, rescanned the prefix and lacked the short-file guard. It usually declined parallelism on this busy host and added substantial startup cost. It was superseded. The pilot and normal-priority repeat are kept for transparency. Their numbers do not describe the final guarded path.

| Pilot | Input | Decision | Previous ms | Current ms | Time change % | Faster pairs | Parallel decisions |
|---|---|---:|---:|---:|---:|---:|---:|
| normal | BundledMind | steady | 32.770 | 32.113 | -2.0 | 8/16 | 0/16 |
| normal | BundledMind | fresh_plan | 29.105 | 35.017 | 20.3 | 8/16 | 0/16 |
| normal | PackedClean | steady | 15.813 | 20.718 | 31.0 | 4/16 | 0/16 |
| normal | PackedClean | fresh_plan | 15.994 | 19.991 | 25.0 | 5/16 | 0/16 |
| normal | PackedFaults | steady | 22.971 | 17.118 | -25.5 | 8/16 | 0/16 |
| normal | PackedFaults | fresh_plan | 27.608 | 27.394 | -0.8 | 8/16 | 0/16 |
| pilot | BundledMind | steady | 18.666 | 21.921 | 17.4 | 9/16 | 0/16 |
| pilot | BundledMind | fresh_plan | 16.270 | 14.382 | -11.6 | 8/16 | 1/16 |
| pilot | PackedClean | steady | 18.572 | 34.549 | 86.0 | 7/16 | 0/16 |
| pilot | PackedClean | fresh_plan | 13.845 | 11.087 | -19.9 | 10/16 | 0/16 |
| pilot | PackedFaults | steady | 12.011 | 9.981 | -16.9 | 9/16 | 0/16 |
| pilot | PackedFaults | fresh_plan | 9.706 | 11.294 | 16.4 | 7/16 | 1/16 |
| pilot | SingleBlock | steady | 1.621 | 1.525 | -5.9 | 7/16 | 0/16 |
| pilot | SingleBlock | fresh_plan | 1.407 | 3.774 | 168.2 | 3/16 | 0/16 |

## Correctness checks

The final Windows x64 run passed 50 top-level Go tests for Auto and 32 for Server. The optional multi-gigabyte Auto scale experiment was explicitly skipped. Both modules passed go vet. Linux amd64 binaries and tests were cross-compiled and vetted from Windows. Linux runtime performance was not measured. Six focused tests ran twice at each Go limit of 1, 2, 3 and 4, for 48 further top-level passes per module. Checks cover exact and rejected words near every worker boundary, all tails, serial comparison against unpacked words, input immutability, contention, mixed-role repair, cross-block validation, partial model errors, clock failures, threshold and disagreement decisions.

The identical scan_plan.go files have SHA-256 2510015799191f236774759514e0b3ff4b08c34d05230387f56edd3f2bdc18d9. The paired files include every elapsed value. Automatic and Previous fields are nanoseconds. A separate ProcessStart record uses explicit wall_ns and scan_ns fields. The replay overlay containing the original reader bodies and the benchmark has SHA-256 345619c36e4bb5ea22d5979a97f231a5cba4cf2eb5682277e6da22718a38637d. This replay version also limits the separate probe-cost microbenchmark to the current Go parallelism limit. The public scans in both runs respect that limit.

## Reproduce and verify

Use a trusted checkout with the bundled ZChip Mind file, Python 3.10 or later and Go 1.23 or later installed. Go 1.27.5 was used here. From the repository root, check the stored records or create a **new** report at an unused path.

```text
python zchip-code/research/scan_plan.py
python zchip-code/research/scan_plan.py --verify zchip-code/results/scan-plan-replay.json
python zchip-code/research/scan_plan.py --run local-scan-results.json
```

The default and `--verify` commands validate the recorded counters, fixture hashes, pair ordering, widths and elapsed values, then recalculate the descriptive tables. They do not reconstruct the experiment from timing logs alone. The `--run` command builds temporary tests and commands using Go overlays, prepares its own files, verifies returned counts and checks for changed inputs. It uses no external packages and never starts the desktop UI or server. It disables module downloads for those builds. It leaves normal Go build caching to the local toolchain and removes its temporary fixtures and executables. The script reports milliseconds and percentage change in elapsed time. The last two columns show faster pairs and selected parallel decisions. Command-line runs expose no internal decision and use a dash.

For focused correctness checks in both modules, run the following from the repository root.

```text
go -C zchip-auto test -cpu 1,2,3,4 -count=2 -run 'Test(FileProbe|UniformChunk|StreamScan|PackedAgentScan|PackedRepairMixed)'
go -C zchip-server test -cpu 1,2,3,4 -count=2 -run 'Test(FileProbe|UniformChunk|StreamScan|PackedAgentScan|PackedRepairMixed)'
```
