# Offline GGUF recovery trials

27 December 2026 · Windows x64 · [Exact hashes and injection offsets](gguf-recovery.json) · [Local usage](../GGUF.md)

Each planned test used a disposable copy of an actual model file. The reference SHA-256 came from the release or the model manifest. The tool read a pre-existing private recovery record, detected damage, wrote a separate copy and checked its entire SHA-256 before publication. An independent Python readback then matched the reference in all four completed cases.

| Model file | Original bytes | Recovery bytes | Overhead | Bad 64 KiB blocks | Repair wall time | Independent readback |
|---|---:|---:|---:|---:|---:|---|
| Vision projector | 921,704,832 | 7,659,120 | 0.831% | 8 | 34.86 s | Exact |
| Qwen3.5 9B | 5,629,109,120 | 46,788,880 | 0.831% | 8 | 461.83 s | Exact |
| Muse Q Q2_K | 12,039,198,688 | 100,250,448 | 0.833% | 10 | 300.83 s | Exact |
| Fit 3 IQ3_S | 30,130,932,032 | 250,379,920 | 0.831% | 36 | 1,215.64 s | Exact |

The repair clock includes the first check, reconstruction and full internal readback. It excludes staging, prior enrolment and the extra independent read. The runs used different drives and concurrent workloads on one Windows PC. Each is a single observation. There is no download-speed or cross-file performance comparison.

## How we tested

- Projector and Qwen3.5. Change the first bit, XOR 327,680 bytes from byte 458,869 with 90, and drop 91 trailing bytes. The separate projector control changed bytes in blocks 0 and 110, which share a lane. Code returned 1 and left no output.
- Muse. Start with the original Q2_K filename. The desktop path refused a short file, then created a pinned recovery record on the full file without flags. The server confirmed the clean file. Flip a bit in byte zero, XOR 458,769 bytes from byte 1,245,795 with 83, and remove the final 91 bytes. The server returned 3 with a separate restored file. The damaged input hash and recovery record remained unchanged.
- Fit 3. Change byte zero, the 32,768-byte learned scale region at offset 357,719,360 and an unaligned 2 MiB range, then truncate by 91 bytes. The scale range matched its reference digest before injection. The independent predicted damaged-file SHA-256 matched the input observed by Code. The report includes every block in its count and at most the first 32 offsets.

The checks used development builds. The projector used an earlier Code executable, Qwen and Fit 3 used the control-pipe build, and Muse used Auto and Server builds with the release catalogue and capacity check. Each executable hash is recorded. A second CLI build repeated the same 100-case synthetic matrix after the capacity check was added. Both had the same observation digest.

## Departures from the plan

A previous Qwen3.5 scratch copy showed 1,000 unexpected byte differences in a ninth block. The independent reference block matched the restored block. Windows also logged storage retries. We cannot assign a cause. That run is excluded from planned cases. An initial Fit 3 trial was halted during recovery and excluded. The repeat trials used separate storage and confirmed the predicted damaged hashes. No original model was deliberately changed.

## Reproduction

From `zchip-code`, run `python research/gguf_replay.py --cli /path/to/zchip-code --scratch /private/temp` for the small independent fixture. For a real file also supply `--model /path/to/model --sha256 HEX --profile NAME`, selecting `projector`, `qwen35`, `muse` or `fit3`. The script checks the expected profile, uses disposable copies and additionally tests a collision. It exercises Code with the same fault ranges. It does not reproduce Windows timing or the separate desktop/server launch test.

The [seeded fault matrix](gguf-fault-matrix.json) contains 100 synthetic injections and four healthy controls. Of 33 recoverable cases, 24 wrote byte-verified copies and nine ran in check-only mode. The other 67 faults were 35 blocked lane collisions and 32 rejected inputs. No unexpected restored file appeared. The [simulated coverage comparison](gguf-coverage.md) and [stride experiment](gguf-strides.md) use arithmetic over block positions, distinct from these file operations.
