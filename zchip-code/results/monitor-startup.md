# ZChip Auto startup and monitor reuse

**On one Windows PC, ZChip Auto cut median service startup time by 27% and kept 25.25 MiB less decoded tensor data.** Reopening a running monitor saved a second model load. The local work to find that session took a median 4.19 ms.

| Operation | Full load | Revised path | Change in median time | Pairs faster |
|---|---:|---:|---:|---:|
| Start the service with an existing managed file | 314.64 ms | 228.88 ms | 27.26% less | 31/40 |
| Reopen a running monitor | 265.76 ms | 4.19 ms | 98.42% less | 40/40 |

These timings measure work inside ZChip Auto. They exclude initial model extraction, Windows process creation, opening the browser and drawing the page. They give no estimate of speed changes in other software.

## Independent repeat on the same computer

The [high-resolution repeat](../research/qpc-monitor-startup-trials.csv) used a different session on the same busy Windows computer. Median service time changed from 272.02 to 154.40 ms with 31 of 40 pairs faster. Reopening changed from 147.35 to 1.83 ms, with 40 of 40 faster. The [summary](../research/qpc-monitor-startup-summary.csv) includes the slowest values and both run orders. The load and timer differed, so the two datasets are reported separately. The checker verifies both.

## Where the savings came from

The [local guide](../../zchip-auto/ask.go) uses the token embedding table to match questions with topics. The [managed loader](../../zchip-auto/agent.go) still checks all 77 tensors, their scales and every one of the 5,623,808 packed words. It reuses scratch space and expands just the 409,600 token values. The full decoder stays available for custom models.

The [service](../../zchip-auto/service.go) now reserves its loopback port before opening the model. When the port is occupied, an interactive launch checks the existing service's local profile, version and status. A match lets the caller open that session directly. The full-load control prepared a second service before checking the port.

[Correctness tests](../../zchip-auto/monitor_startup_test.go) compared every token value bit for bit and checked the guide vocabulary, cues and anchors. Damage in unused tensors still triggered the same recovery or rejection. A different profile or version could not be reused.

## How we measured

We ran two sets of 20 pairs for each operation on 27 December 2026 using Windows x64, Go 1.27.5 and GOMAXPROCS set to 4. Each set included one untimed warm-up per path. The first path alternated between pairs. All 160 timed observations are included. The [raw trials](../research/monitor-startup-trials.csv) identify the run, pair and order. The [summary](../research/monitor-startup-summary.csv) gives each set and the pooled results.

Both paths used the same embedded 9,957,711-byte ZChip Mind file. Its SHA-256 was `dff41a443769826f5158cd3b20fd8e3b4a0b2ef673b521a5badb703f8ddda09e`. The probe used a temporary profile and an ephemeral loopback port. It timed configuration loading through service preparation or confirmation of an existing session. It measured the two code paths in the same process, using the same signed mapping and validation logic.

The table reports the percentage decrease between pooled medians. The CSV also reports the median of individual paired ratios and the nearest-rank 90th percentile. Revised startup times ranged from 123.73 to 1,129.73 ms. Nine individual startups were slower. Other work on the PC and filesystem caching can affect the result.

The retained array capacities totalled 28,119,040 bytes for the full load and 1,638,400 bytes for the guide. We measured allocation counters separately and estimated live Go heap growth after garbage collection, outside the timed region. The median heap change at startup fell from 29,434,120 to 2,949,048 bytes. These figures cover Go allocations and exclude file cache and other process memory.

## Verify or repeat

From the repository root, check the stored observations and recompute the summary with Python 3.9 or later.

```sh
python zchip-code/research/monitor_startup.py
```

To run a fresh experiment, install Go 1.23 or later and choose a new output directory.

```sh
python zchip-code/research/monitor_startup.py --run monitor-run
```

The [runner](../research/monitor_startup.py) loads a [temporary Go test](../research/monitor_startup_test.go.txt) through a build overlay. It writes two CSVs and a short environment record to the new directory. The original trials used Go's monotonic elapsed time. Fresh runs use Auto's [high-resolution counter](../../zchip-auto/timer_windows.go) on Windows so brief reopens can be measured within a system clock tick. After the original measurements, the matching probe's interactive deadline was extended to five seconds to handle a second launch during model verification. A ready session still needs one local request.
