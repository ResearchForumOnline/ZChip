# GGUF recovery coverage at the same storage cost

**Interleaving protects contiguous bursts.** Every run of up to 110 damaged blocks in the projector, 112 in qwen35 and 124 in Fit 3 is recoverable in this simulation. Adjacent parity loses every burst of three or more. Uniform scatter has the same exact success probability under both layouts. Damage spaced one interleave width apart favours adjacent parity.

The simulation uses logical block indices and file lengths only. It assumes an intact recovery file, unchanged offsets and correctly located damaged blocks. A set is recoverable exactly when no parity lane has two damaged data blocks. The results do not measure hardware fault rates, decoder behaviour or repair speed.

## Matched layouts

| Case | File bytes | Blocks N | Groups | Lanes L per group | Parity blocks | Recovery bytes each |
|---|---:|---:|---:|---:|---:|---:|
| Projector | 921,704,832 | 14,065 | 1 | 110 | 110 | 7,659,120 |
| qwen35 | 5,629,109,120 | 85,894 | 6 | 112 | 672 | 46,788,880 |
| Fit 3 | 30,130,932,032 | 459,762 | 29 | 124 | 3,596 | 250,379,920 |

Following [v1](../gguf/format.go), round up to 64 KiB blocks, including a short last block. Use G = ceil(N / 16,384) groups of up to ceil(N / G) blocks each. A group of n blocks gets L = ceil(n / 128) XOR lanes. [ZChip](../gguf/recovery.go) puts local block j in lane j mod L. The control fills L consecutive runs, giving each floor(n / L) blocks and one extra to each of the first n mod L runs. Both keep the same lane sizes, one 64 KiB parity block per lane, a 32-byte SHA-256 per data block and 80 bytes of header and final hashes.

## Every contiguous start

Cells show **v1 / adjacent** recoverable windows out of N − length + 1, including group boundaries. L is specific to each column. Beyond L, a burst can still fit if it splits across two groups without exceeding either width.

| Length in blocks | Projector | qwen35 | Fit 3 |
|---|---:|---:|---:|
| 1 | 14,065 / 14,065 | 85,894 / 85,894 | 459,762 / 459,762 |
| 2 | 14,064 / 109 | 85,893 / 671 | 459,761 / 3,595 |
| 8 | 14,058 / 0 | 85,887 / 0 | 459,755 / 0 |
| 64 | 14,002 / 0 | 85,831 / 0 | 459,699 / 0 |
| L | 13,956 / 0 | 85,783 / 0 | 459,639 / 0 |
| L+1 | 0 / 0 | 560 / 0 | 3,472 / 0 |
| 128 | 0 / 0 | 485 / 0 | 3,388 / 0 |
| 192 | 0 / 0 | 165 / 0 | 1,596 / 0 |
| 256 | 0 / 0 | 0 / 0 | 0 / 0 |

## Uniform scatter

Each row pairs 4,096 sets of k distinct uniformly sampled blocks. Counts include successes shared by both. For the exact probability, take the coefficient of x^k in the product of (1 + m x) over lane sizes m and divide by C(N, k). The two layouts have identical lane populations, so differences in sampled counts reflect sampling variation.

| Case | k | Exact for either | v1 | Adjacent | Both |
|---|---:|---:|---:|---:|---:|
| Projector | 8 | 77.2173% | 3,183 | 3,132 | 2,437 |
| Projector | 32 | 0.6881% | 30 | 34 | 0 |
| qwen35 | 8 | 95.9352% | 3,931 | 3,958 | 3,798 |
| qwen35 | 32 | 47.5144% | 1,917 | 1,955 | 905 |
| Fit 3 | 8 | 99.2299% | 4,067 | 4,067 | 4,038 |
| Fit 3 | 32 | 87.1745% | 3,563 | 3,592 | 3,115 |

## Deliberate stride collisions

Enumerate every pair (j, j + L) within one group. Both blocks always share a v1 lane. Adjacent parity succeeds when the pair crosses a run boundary.

| Case | Stride | Pairs | v1 | Adjacent |
|---|---:|---:|---:|---:|
| Projector | 110 | 13,955 | 0 | 11,990 |
| qwen35 | 112 | 85,222 | 0 | 74,592 |
| Fit 3 | 124 | 456,166 | 0 | 442,308 |

Reproduce from `zchip-code` with `python research/gguf_coverage.py --check`. Omit `--check` to print the tables. The [script](../research/gguf_coverage.py) checks a small layout by exhaustive enumeration. Scatter uses Python 3.12 `Random(20261227 + file_bytes + k).sample(range(N), k)` in each row.
