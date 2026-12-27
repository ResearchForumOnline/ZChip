# Checking a whole GGUF while verifying each block

**A 5.63 GB Qwen3.5 9B check fell from 37.781 to 21.539 seconds at the median on one Windows PC.** The new build was faster in all four alternating pairs. Both builds read all 5,629,109,120 model bytes and matched the same trusted SHA-256. The command also checked every block against an existing 46,788,880-byte recovery file.

This is a follow-up to the [offline recovery paper](../../paper/gguf-recovery/). The original four fault trials predate this optimisation. This measurement covers a healthy file check. It gives no timing for loading a model into a runtime, generating tokens, a cold drive or overall PC performance.

## What changed

[One optional worker](../gguf/whole.go) computes the full SHA-256 in byte order while the calling goroutine checks the blocks and parity. Both use the same sequential input read. The worker uses two 512 KiB buffers. Only one extra worker is allowed per process. If the input is smaller than 32 MiB, the program has fewer than two logical CPUs available or another scan holds the slot, it continues serially. No settings are needed.

The previous and revised versions use the same SHA-256 implementation and the same ZCGGUF01 recovery format. A repair still includes a read-only assessment, a reconstruction pass and a fresh full-file readback before a separate output becomes visible. A failed verification still blocks publication. The work can use more CPU concurrently and more memory. A slow drive, a busy host or hardware with a faster hash implementation can change the outcome.

## Read-only measurements on a real file

We checked the verified Qwen3.5 9B copy from the [planned repeat](gguf-recovery.md). All eight fresh command executions reported a healthy file. File identity, size and modification time stayed unchanged, as did the recovery-file digest. There was no warm-up for this test. Each pair changes which build runs first.

| Pair | First to run | Previous (s) | Revised (s) |
|---:|---|---:|---:|
| 1 | Previous | 41.154 | 21.713 |
| 2 | Revised | 37.743 | 21.365 |
| 3 | Previous | 37.080 | 21.799 |
| 4 | Revised | 37.819 | 21.102 |
| **Median** | | **37.781** | **21.539** |

The change between medians was **42.99% less elapsed time**. These are four pairs on one file and one host. Operating system caches were left alone. Other activity and cache residency may have affected individual readings. [All eight measurements](gguf-qwen-check.json) · [Read-only driver](../research/gguf_checks.py)

## Separate controlled comparisons

Each generated GGUF contained one F32 tensor. Its length was the indicated whole number of MiB plus 32 bytes to exercise a partial final block. The repair cases changed bytes in the first two blocks and removed 13 trailing bytes. Both programs produced identical recovery records and every repair passed a separate SHA-256 readback.

| File | Operation | Previous median (ms) | Revised median (ms) | Time saved | Pairs faster |
|---|---|---:|---:|---:|---:|
| 64 MiB | Protect | 542.93 | 354.68 | 34.67% | 10/10 |
| 64 MiB | Check | 491.59 | 301.04 | 38.76% | 10/10 |
| 64 MiB | Repair | 1,699.94 | 1,315.57 | 22.61% | 10/10 |
| 128 MiB | Protect | 980.41 | 616.46 | 37.12% | 12/12 |
| 128 MiB | Check | 934.80 | 558.62 | 40.24% | 12/12 |
| 128 MiB | Repair | 3,246.93 | 2,486.58 | 23.42% | 12/12 |

The 128 MiB experiment ran first. The 64 MiB repeat used the same executables. Each operation had one untimed warm-up pair. New processes ran in alternating order, one at a time. Elapsed time includes process startup, reading and verification. For writes it includes staging, synchronisation and publication. Fixture creation, the additional independent readback and temporary directory removal fall outside the timer. The synthetic fixtures were reused with the normal file cache.

**Single-CPU control.** With GOMAXPROCS set to 1 on a 32 MiB fixture, both versions used a serial digest. In six pairs per operation, median protection time fell by 0.41%, check time rose by 0.04% and repair time rose by 0.58%. These differences are small and point in both directions.

[128 MiB results](gguf-overlap-128.json) · [64 MiB results](gguf-overlap-64.json) · [Single-CPU control](gguf-single-32.json) · [Fixture and timer](../research/gguf_overlap.py)

## Reproduction

Measured 27 December 2026 on Windows x64, Intel Core i5-6400, four logical CPUs, Go 1.27.5. GOMAXPROCS was 4 except for the single-CPU control. Both programs were built with CGO_ENABLED=0 from the [previous revision](https://github.com/ResearchForumOnline/ZChip/tree/fdb14994e5362ec837a86f91dc0a5431a83dbcf6) and the [revised revision](https://github.com/ResearchForumOnline/ZChip/tree/0819364af063f652c417a122caa1314ff9bbc787). The results include the executable hashes. Build each checkout from its root using a distinct output path.

~~~sh
go -C zchip-code build -trimpath -buildvcs=false -ldflags="-s -w -buildid=" -o /path/to/executable .
~~~

From the revised checkout, use Python 3.11 or later. Choose a private scratch directory and new result paths. Substitute your own executables. For the real-file test, supply a previously verified model, its recovery record and its trusted digest.

~~~sh
python zchip-code/research/gguf_overlap.py --before OLD --after NEW --scratch DIR --output run128.json --mib 128 --pairs 12
python zchip-code/research/gguf_overlap.py --before OLD --after NEW --scratch DIR --output run64.json --mib 64 --pairs 10
python zchip-code/research/gguf_overlap.py --before OLD --after NEW --scratch DIR --output serial.json --mib 32 --pairs 6 --procs 1
python zchip-code/research/gguf_checks.py --before OLD --after NEW --model MODEL --recovery RECORD --sha256 HEX --output checks.json --pairs 4
~~~

The [tests](../gguf/whole_test.go) exercise buffer reuse, single-worker admission, cancellation during check and repair, a partial tail, a fresh output and an unchanged source. The [Linux race detector and Windows tests](https://github.com/ResearchForumOnline/ZChip/actions/runs/52084670000) passed for the timed revision. A replay of the [100 fault cases](gguf-fault-matrix.json) and the [browser fixture](browser-fixture.json) using a Windows build of that revision reproduced both earlier records apart from the executable hashes.
