# P22 · Full-size CPU integrity check and recovery

Protocol written on 25 December 2026 UTC before the first timed run. The question is how much time a CPU needs to count and repair errors directly in a packed stream compared with ZChip's previous unpack-and-scrub implementation.

## Workload

Use P11's word count of 596,049,920, with exactly 1,043,087,360 packed bytes. Generate synthetic payloads using Go's `math/rand.New(rand.NewSource(20261225))`, calling `Intn(32)` once per word. Use V14 for all words and pack them LSB first. The comparison shares only P11's word count. There are no model weights, scales, row assignments, device transfers or file reads.

Make one damaged version in place. In zero-based block k of 1,000 words, flip bit k mod 14 of word 1000k + (k mod 4). For odd k also flip bit (k + 7) mod 14. This spans all four alignments and gives exactly 596,050 damaged words split evenly between one and two flips. No rejects are expected.

## Timed work

| Case | Reference | Direct packed |
| --- | --- | --- |
| Clean counters | `UnpackWords` then `ScrubWords` | `ScanPackedV14` |
| Sparse counters | Same on damaged input | Same on damaged input |
| Sparse recovery | `UnpackWords`, `ScrubWords`, then `PackWords` to a new output | Check size, clone the input, then `packedLayout{}.scan` into the clone |

Both counting paths must return identical counters. The reference modifies a temporary word array, which the counting cases discard. Both recovery paths must produce a new packed buffer without changing the caller's input. Include allocations and the packed copy in the clock. Exclude generation, correctness checks, garbage collection forced between calls, logging and output. This isolates the in-memory kernels. The file repair workflow also performs a preliminary scan, revalidation, backup and disk operations, which are outside this test.

## Procedure and gates

Use 64-bit Go, `GOMAXPROCS=2` and one application goroutine for each kernel. Require at least 8 GiB of available memory before starting. The largest live data footprint is 3,278,274,560 bytes for input, decoded words and repacked output. Call `debug.FreeOSMemory` before each arm to avoid retaining previous large allocations. This policy can charge fresh page allocation to arms that allocate memory. Record Go memory statistics after each timed call. Stop if runtime-owned memory less released heap exceeds 4,000,000,000 bytes.

Run cases in table order. For each, warm both arms once, then take 12 paired wall-clock samples. Run reference first in odd pairs, direct first in even pairs. Keep every sample. Report medians, reference median divided by direct median and paired wins. Store raw nanosecond timings with order and runtime metadata. No performance threshold is required to report a result.

For each warm-up and sample check all counters, including the V14 and F′ splits. Require 596,049,920 valid words when clean. With sparse damage require 595,453,870 valid, 596,050 detected, 596,050 recovered and zero rejected. Compare every byte of both recovery outputs to the clean stream outside the timer by reversing the injected flips on the input and reapplying them after comparison. Compare the clean input checksum with the original after each case. Any failure invalidates the timing comparison. No calibration or routing certificate is awarded.

To reproduce, run this command from `zchip-auto` in a shell with `ZCHIP_LARGE_BENCH=1` and `GOMAXPROCS=2`. A normal test run skips this workload.

```sh
go test -run '^TestP22Scale$' -count=1 -timeout=30m -v scale_test.go v14.go vault.go agent.go packed_scan.go config.go bounded_file.go
```
