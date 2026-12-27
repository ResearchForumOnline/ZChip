# ZChip papers

## Model storage and recovery

[Offline Recovery of Large GGUF Models with ZChip](gguf-recovery/) · [PDF](gguf-recovery/ZChip-Offline-GGUF-Recovery.pdf) · [Reproduction guide](../zchip-code/GGUF.md)

Four controlled model-file repairs, 100 synthetic fault injections and a comparison of single and dual parity at the same storage cost. The paper also reports failures and the limits of each layout.

## ZChip in local language models

[Shafaet Brady Hussain](https://orcid.org/0009-0003-3420-7544), TalkToAI · 27 December 2026

| Working paper | Original | Update | Read and download |
| --- | ---: | ---: | --- |
| [SpectraMind-Q ZChip Fit 3](spectramind-q-fit-3/) | 142/200 | 152/200 | [PDF](spectramind-q-fit-3/SpectraMind-Q-ZChip-Fit-3.pdf) · [DOI](https://doi.org/10.5281/zenodo.25676708) · [Academia.edu](https://www.academia.edu/184978476/SpectraMind_Q_ZChip_Fit_3) · [Model](https://huggingface.co/shafire/SpectraMind-Q-ZChip-GGUF) |
| [Muse Q ZChip Glimmer 1.5 30B](muse-q-glimmer-1-5/) (experimental) | 144/200 | 139/200 | [PDF](muse-q-glimmer-1-5/Muse-Q-ZChip-Glimmer-1.5-30B.pdf) · [DOI](https://doi.org/10.5281/zenodo.25676824) · [Academia.edu](https://www.academia.edu/184978532/Muse_Q_ZChip_Glimmer_1_5_30B) · [Model](https://huggingface.co/shafire/Muse-Q-ZChip-Glimmer-1.5-30B-GGUF) |

Each row compares the update with its own parent on a repeated English test.
The experiments changed weights in memory. The scores do not cover every
GGUF export. The simulated circuit scales changed no grades in either study.
Fit 3 gained ten correct answers from attention adaptation. For Muse,
the original Q5 answered five more questions correctly than the update.

Both papers are available under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
Each model page lists the separate terms for the weights and the Windows companion.

## ZChip and One Trillion Simulated Shots

Shafaet Brady Hussain (2026). [*ZChip and One Trillion Simulated Shots*](../docs/zchip-trillion.pdf).
[Zenodo DOI 10.5281/zenodo.25643449](https://doi.org/10.5281/zenodo.25643449).

The author releases **only this PDF** under
[Creative Commons Attribution 4.0 International](https://creativecommons.org/licenses/by/4.0/).
The software, source code, data, logs and other project materials retain
their existing terms. See the [ZChip Licence 1.0](../LICENSE.md).

The paper examines one trillion simulated shots across 96 circuits.
The simulator supplied both the samples and reference probabilities.
Agreement with those references cannot independently establish simulator
correctness or physical hardware performance.

The original logs remain private. The public record includes the
[P7 protocol](../zchip-code/results/P7-spec.md),
[convergence analysis](../zchip-code/results/P7-convergence.md),
[derived data](../zchip-code/results/P7-convergence.json) and
[analysis script](../zchip-code/research/p7_convergence.py).
A full replay requires the original logs.

## Separate working paper in preparation

**Hussain, S. B. — *ZChip: a simulated quantum processor in ZMath Code,
and verified storage for a complete language model.***

The storage, coding-theory and kernel sections are complete and match
the [results files](../zchip-code/results/). Two prespecified sections
still await results, the Tuna-9 hardware validation (§11) and the embedded
agent (§12). Publication here and on Zenodo is planned when both are ready.
This separate manuscript has no DOI yet. Until then, cite the relevant
results files directly.

The manuscript draws on four earlier results by the author.

- The four-mode exact counter from *Quantum counters*
- The anchored reset from *When a Second Reset Changes the Verdict*
- The six-label readout from [*Six labels suffice*](https://doi.org/10.5281/zenodo.25567741)
- The changing-wall circuits from the *Quantum Seal* series

ZChip’s local tests also replicate and extend practical results from
*Quantumfied*.
