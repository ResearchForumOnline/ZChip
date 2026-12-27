# Offline Recovery of Large GGUF Models with ZChip

[Shafaet Brady Hussain](https://orcid.org/0009-0003-3420-7544) · TalkToAI · 27 December 2026 · Working paper

**[Read the nine-page paper](ZChip-Offline-GGUF-Recovery.pdf)** · [Checksums and measurements](../../zchip-code/results/gguf-recovery.json) · [Try the recovery workflow](../../zchip-code/GGUF.md)

Can a small private record save a damaged language-model download? We deliberately damaged disposable copies of a vision projector, Qwen3.5 9B, Muse Q Q2_K and SpectraMind-Q ZChip Fit 3 IQ3_S. The four completed planned trials restored 62 damaged blocks. A separate full read matched each trusted SHA-256. Protecting the 30.13 GB Fit 3 file required 250.38 MB. The paper records an additional unplanned change and an interrupted trial separately.

[Try a recovery in your browser](https://researchforumonline.github.io/ZChip/recovery.html) with a 32 MiB synthetic file. The experiment reproduces the [command-line results](../../zchip-code/results/browser-fixture.json) for three successful repairs and one refusal.

**[Follow-up on verification time](../../zchip-code/results/gguf-overlap.md)**. A subsequent implementation overlapped the full digest and block checks. The median read-only check of a 5.63 GB Qwen3.5 9B copy fell from 37.78 to 21.54 seconds in four pairs on the same PC. These measurements are separate from the original paper's recovery trials.

## Evidence and limits

| Question | Source material |
|---|---|
| What happened to each real file? | [Trial methods and negative control](../../zchip-code/results/gguf-recovery.md) and [fault replay](../../zchip-code/research/gguf_replay.py) |
| What was deliberately refused? | [100 synthetic injections](../../zchip-code/results/gguf-fault-matrix.json) and [test driver](../../zchip-code/research/gguf_fault_matrix.py) |
| How much does layout matter? | [Equal-cost controls](../../zchip-code/results/gguf-coverage.md), [stride experiment](../../zchip-code/results/gguf-strides.md) and [ZMath check](../../zmath/gguf_lanes.zm) |
| Does more powerful parity help? | [Equal-budget P/Q comparison](../../zchip-code/results/gguf-paired.md) and [encoding experiments](../../zchip-code/research/dual/) |
| What else changed? | [Signed interpretation](../../zmath/SIGNED.md), [monitor startup](../../zchip-code/results/monitor-startup.md), [scan calibration](../../zchip-code/results/scan-plan.md) and [P22 replication](../../zchip-code/results/P22.md) |

The deployed algorithm in this source tree uses one XOR parity per lane. The two-parity experiment recovered more two-block losses but required more computation. No drive reliability, system-wide acceleration, model-quality or quantum advantage is claimed. The tests were performed by the project team. Independent replication is welcome.

## Reproduce locally

Use the complete repository checkout with Go and Python 3.11+. From the repository root use `go test -C zchip-code ./...` and `go build -C zchip-code -o ../zchip-code-local .`. The [user guide](../../zchip-code/GGUF.md) has exact replay commands. The signed interchange checks use the [ZMath-Code example library](https://github.com/ResearchForumOnline/ZMath-Code/tree/a11e48e0aa439a36a1add94d9ed8a9bbdff03c61/examples/zchip_signed). Neither raw model data nor private recovery records are distributed with the paper.

Published under [Creative Commons Attribution 4.0 International](https://creativecommons.org/licenses/by/4.0/) for the paper. Software, model weights and third-party materials retain their own terms.
