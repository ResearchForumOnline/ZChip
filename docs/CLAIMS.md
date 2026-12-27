# Claims register

Every public claim made for ZChip — in the README, on the project site,
in the Store listing and in release notes — traces to a row in this
register: a protocol item, a results file, and, for speed claims, an
issued certificate. If a claim is not in this register, it is not a
ZChip claim. Losses are registered too.

| # | Claim | Basis | Record |
|---|---|---|---|
| 1 | V14 storage recovered 2,912 / 2,912 two-flip-damaged words exactly, 0 silently wrong; triple redundancy 85.71% with 480 silently wrong | P2 (frozen protocol) | `zchip-code/results/P2.md` |
| 2 | A complete language model (ZBA-Mobile-0.6B, 596,049,920 values) round-tripped through V14 storage byte-identical, 0 undetected damaged weights | P3 | `zchip-code/results/P3.md` |
| 3 | Per-row scale faults went from 320,000 / 320,000 silently wrong to 0 silently wrong (980,000 one-flip + 47,530,000 two-flip cases), at +0.392% total size | P3b | `zchip-code/results/P3b.md` |
| 4 | R3 reduced weighted six-flip direct substitutions from 672 to 598.017 (−11.01%). Wrong outcomes after full decoding rose from 34,720 to 35,237.879 (+1.49%), within the prespecified 2% tolerance. | P15 | `zchip-code/results/P15.md` |
| 5 | ZMath simulator faster than Qiskit Aer on 132 / 132 workloads (1.64×–492×); a cached NumPy sampler faster than ZMath on all 132 | P1 | `zchip-code/results/P1.md` |
| 6 | A direct classical counter beats the quantum counter on wall time (~3 orders of magnitude) | P4 | `zchip-code/results/P4.md` |
| 7 | Cold load 3.32× vs gguf-py full-dequantise (reference VM) | P8 certificate | `certs/certificates.json` |
| 8 | Funnel decode 1.92×, funnel encode 1.77× vs the NumPy reimplementation (reference VM) | P8 certificates | `certs/certificates.json` |
| 9 | GPU cold load 2.05× vs the gguf-py full-dequantise path (Kaggle 2× Tesla T4) | P11 G1 certificate | `certs/certificates.json`, `zchip-code/results/P11.md` |
| 10 | GPU-resident scrub 2.30× vs host LUT scrub (Kaggle 2× Tesla T4), uniform stored form; R3-form re-verification pending | P11 G3 certificate | `certs/certificates.json`, `zchip-code/results/P11.md` |
| 11 | GPU funnel decode: NumPy faster (0.41×) — **no certificate; a registered loss** | P11 G2 | `zchip-code/results/P11.md` |
| 12 | Direction-score (S4) candidacy: closed as measured against us — **no claim** | P13 + S4 audit | `zchip-code/results/P13.md` |
| 13 | Hardware validation on Tuna-9 is in progress (262,144 shots run at v0.1.0); no hardware result is claimed yet | P5/P7 prespecified | `zchip-code/results/P7-spec.md` |
| 14 | Both signed bridges preserved 17,330 row scores on the specified ZChip Mind file. Misinterpreting the signs changed 17,285 scores in the negative control. | Cross-runtime V14 check | [Method](../zmath/SIGNED.md) · [Receipt](../zchip-code/results/signed-run.json) |
| 15 | Offline GGUF restoration with one bad block per lane. Equal-cost layouts trade contiguous coverage for sensitivity to periodic damage. | Controlled files, seeded faults, exact placement counts | [Files](../zchip-code/results/gguf-recovery.md) · [Coverage](../zchip-code/results/gguf-coverage.md) · [Strides](../zchip-code/results/gguf-strides.md) |
| 16 | The built-in guide retained 25.25 MiB less decoded tensor data. Two paired series measured local monitor preparation. | Windows x64, one machine | [Results and limits](../zchip-code/results/monitor-startup.md) |
| 17 | New packed-file calibration chose parallelism in 7 of 20 sustained batches. Cold process starts included losses. A separate P22 repeat matched the original input and recovered all injected faults. | Exploratory file measurements and a repeat of P22, no new routing certificate | [File scans](../zchip-code/results/scan-plan.md) · [P22](../zchip-code/results/P22.md) |
| 18 | Two experimental parity encoders restored blocks 0 and 124 in a 16 MiB sample of Fit 3 at the same parity budget. Both used more CPU time for encoding than separate XOR in the measured trials. | In-memory, known erasures, no change to the file format | [Paired parity](../zchip-code/results/gguf-paired.md) |

**Never claimed:** quantum computational advantage; beating classical
computing in general; whole-computer speedup; any result for a workload,
machine or stored form not named in its row.
