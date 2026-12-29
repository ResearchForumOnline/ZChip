# Repeated guide checks and GGUF repair on Windows

A repeated **Check now** read the full 9,957,711-byte guide file on each pass. Median Go allocation fell from 20.43 to 9.98 MB per check. The updated path finished sooner in 14 of 18 pairs. A one-block GGUF repair finished sooner in 15 of 18 pairs. These are workload measurements on one PC. They do not estimate game performance, model inference speed, downloads or overall system performance.

## What changed

- The first managed check validates the V14 words, scales and header. Later checks still read the whole current file and verify the embedded SHA-256. Only an exact match permits reuse of the validation counts. A same-size change with the original time still triggers repair. Installation, repair and custom models have separate paths.
- [ZMath Code](../../zmath/model_io.zm) calculates the group layout and the correction budget. When the damage fits, the first read-only pass keeps up to sixteen independently verified 64 KiB blocks. Copying the input and applying these corrections avoids a second round of block and parity calculations. Both versions reread the entire repaired file and require the expected SHA-256 before making the output available. Larger recoverable cases use the original streamed reconstruction.
- The original clean reader stays in use. An experimental shared-buffer implementation had uneven results during development and was dropped before these measurements.

## Results

Times are medians in milliseconds. The fourth column compares the two medians. The fifth takes the median of each consecutive pair's percentage change. Negative changes mean less time. Go allocation is cumulative bytes per operation in decimal MB, separate from peak memory or disk traffic.

| Task | 0.3.4 ms | 0.3.5 ms | Change of medians | Median paired change | Faster pairs | Allocated MB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Check now | 146.52 | 108.18 | -26.2% | -24.2% | 14/18 | 20.43 → 9.98 |
| Repair 16 MiB | 1,908.14 | 960.75 | -49.7% | -35.8% | 5/6 | 22.18 → 12.21 |
| Repair 64 MiB | 1,713.17 | 1,812.83 | +5.8% | -25.3% | 5/6 | 24.28 → 13.26 |
| Repair 256 MiB | 8,099.52 | 6,318.96 | -22.0% | -34.6% | 5/6 | 24.28 → 13.26 |
| Verify 16 MiB | 722.89 | 776.02 | +7.3% | +66.7% | 2/6 | 10.04 → 10.04 |
| Verify 64 MiB | 914.59 | 831.54 | -9.1% | -9.8% | 4/6 | 11.09 → 11.09 |
| Verify 256 MiB | 2,692.05 | 3,712.54 | +37.9% | +40.6% | 3/6 | 11.09 → 11.09 |
| Protect 16 MiB | 752.88 | 690.38 | -8.3% | +11.2% | 2/6 | 11.62 → 11.62 |
| Protect 64 MiB | 893.08 | 831.70 | -6.9% | -8.7% | 4/6 | 12.69 → 12.69 |
| Protect 256 MiB | 3,236.32 | 3,098.44 | -4.3% | -3.9% | 3/6 | 12.79 → 12.79 |

System load varied sharply during the run. Other builds and activity were running and Windows had reported storage retries earlier. In the 64 MiB repair series, five pairs took less time while the median across all six runs increased. Timings for clean verification and initial protection were mixed. Allocation changes and avoiding duplicate verification work are easier to reproduce than these elapsed times. The [raw CSV](../research/model-io-pairs.csv) includes every pair, in execution order.

## Method and limits

On 29 December 2026, Windows x64, Intel Core i5-6400, Go 1.27.5 with GOMAXPROCS=4. Both builds included the same [benchmark](../../zchip-auto/workload_bench_test.go). The baseline was [dd5e349](https://github.com/ResearchForumOnline/ZChip/commit/dd5e3493599bca6f942e1e999c31773ab126d288) and the second build used the [repair control](../research/repair_control.py) described below.

Each size had six consecutive pairs, alternating which build went first. Each benchmark ran in a fresh process on the same PC. The guide benchmark initialized the local service and completed an untimed full check, then timed ten calls to the method used by manual and idle checks. All 18 pairs used the same guide, with no model generation.

The file benchmark generated a disposable little-endian GGUF v3 header followed by deterministic test bytes. These are synthetic integrity fixtures. They contain no trained tensors. An initial untimed protection pass created the reference record. The timed work included one healthy verification, one fresh protection and one repair of a changed first byte. Each operation ran against the same size in each build. The benchmark compared the expected input and sidecar digests, required the right statuses and damage count, and independently read and hashed the output again outside the timed region. There was no deliberate disk cache flush. Startup, model discovery and waiting for an idle computer were outside timing.

## Historical builds

The repair and guide measurements preceded the final 0.3.6 release. To repeat them offline, use a full Git checkout containing both [the 0.3.4 baseline](https://github.com/ResearchForumOnline/ZChip/commit/dd5e3493599bca6f942e1e999c31773ab126d288) and [the 0.3.6 release](https://github.com/ResearchForumOnline/ZChip/commit/d61ebac2a73a2140d90000e7c8d3e1c6ffea8e98). A source ZIP alone is sufficient to check the archived CSVs.

The [reconstruction helper](../research/repair_control.py) extracts the baseline into a temporary directory. It copies nine files from 0.3.6 and restores the measured version string and verified snapshot field. The guide and foreground repeats also take four guide files from 0.3.6 and apply a [test-only diff](../research/guide/control-to-guide.diff) to three files. This reproduces the scheduler and four-lane guide before later monitor readings and caching changed the service workload.

The helper checks all 116 repair inputs and 120 guide inputs against the historical digests before building. Each digest covers sorted relative paths with forward slashes, a zero byte after each UTF-8 path and the binary SHA-256 of that file. Inputs include source, test fixtures and embedded data. The scripts leave application source and installed copies alone. Timings will vary with load and storage.

## Repeat

Use Python 3, Git and Go with the checkout described above. The first command verifies the CSV layout, order, counts and throughput and recomputes the summary. The second creates an isolated copy of the baseline, builds both test executables and saves fresh observations. Choose a new CSV filename and allow space for temporary files. Both builds run the same historical benchmark file.

~~~sh
python zchip-code/research/model_io.py
python zchip-code/research/model_io.py --run local-pairs.csv
~~~
