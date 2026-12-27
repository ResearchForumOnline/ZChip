# Muse Q ZChip Glimmer 1.5 30B

*Lower development loss and a five-answer decline on a repeated test*

[Shafaet Brady Hussain](https://orcid.org/0009-0003-3420-7544) · [TalkToAI](https://talktoai.org/) · ORCID 0009-0003-3420-7544

Study v1 · 27 December 2026 · [Paper licensed under CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)

[Download the PDF](Muse-Q-ZChip-Glimmer-1.5-30B.pdf) · [10.5281/zenodo.25676824](https://doi.org/10.5281/zenodo.25676824) · [Academia.edu](https://www.academia.edu/184978532/Muse_Q_ZChip_Glimmer_1_5_30B) · [Experimental model](https://huggingface.co/shafire/Muse-Q-ZChip-Glimmer-1.5-30B-GGUF)

## Abstract

A joint attention and scale update lowered development loss, yet the original Muse Q5 answered more short questions correctly. In a four-condition comparison, the update scored 139/200 against 144/200 for the live original. The simulated circuit scales changed no grades under either attention setting.

### A controlled comparison on one desktop

We tested whether a learned set of output scales could improve the earlier Muse Q adaptation of Meta’s Glimmer 1.5 30B [1-3]. Each row below used the same Q5_K_M source, 200 English questions and a 24-token answer limit. We replaced attention weights and output scales independently in process memory. Neither the calculator nor other external tools ran.

**Table 1. Correct answers with original and updated weights**

| Attention | Scales | All / 200 | Maths / 40 | Logic / 40 | Strict / 200 |
| --- | ---: | ---: | ---: | ---: | ---: |
| Original | Original | 144 | 15 | 31 | 142 |
| Original | Trained | 144 | 15 | 31 | 142 |
| Updated | Original | 139 | 13 | 31 | 136 |
| Updated | Trained | 139 | 13 | 31 | 136 |

*The first three numeric columns allow conservative formatting and exact numeric equivalents. Strict scoring requires the expected case and text after trimming whitespace. The original row contains the earlier Muse Q adapter.*

### What the aggregate hides

Of 200 paired decisions, both models passed 137 and failed 54. The joint update corrected two answers and lost seven. That gives a net decline of 2.5 percentage points. All four conditions completed the test without an empty, withheld or length-limited answer.

The updated model remains experimental. These results favour the original Muse Q5 on this particular test. They leave open how the two versions compare on new user tasks, different quantizations and longer conversations.

## How the update was built

The starting point was the earlier Muse Q adapter applied to a BF16 release of Glimmer 1.5 [1, 2, 4]. We continued rank-8 low-rank adaptation (LoRA) [5] on the query, key, value and output projections of blocks 40 through 51. The 48 matrices used 96 factors with 3,391,488 trainable entries. We also optimized 4,992 circuit angles.

### Learning fixed output scales

We divided the 6,656 final normalization scales into 832 groups of eight. Three simulated qubits start at zero. Three Y rotations prepare a state, a ring of controlled flips connects the qubits, and three final Y rotations precede the probability calculation. The six learned angles specify one group. For an outcome with probability p, we replace the corresponding original scale g using

`g′ = g × [1 + 0.045 × tanh(2 × (8p − 1))]`

The rule bounds each change by 4.5% of its original magnitude. The largest observed relative movement was 4.30%.

The simulator computes all eight probabilities directly. Generation uses the resulting fixed scales. The GPU training run used no hardware quantum measurements. Earlier V14 hardware and simulation studies [6, 7] address storage and error protection.

### Selection and its control

Training ran for one epoch on two Kaggle Tesla T4 GPUs. AdamW used peak learning rates of 0.00004 for the attention factors and 0.008 for the angles. The 1,016 training examples included 216 calculation proposals. The 132 development examples supplied 648 target tokens. We chose the lowest joint token-weighted loss among four checkpoints.

**Table 2. Development loss at selection**

| Condition | Training step | Loss |
| --- | ---: | ---: |
| Previous Muse Q adapter | 0 | 0.76298 |
| Updated attention, original scales | 339 | 0.43611 |
| Updated attention, trained scales | 339 | 0.43423 |

*Holding the updated attention fixed, the scales reduced loss by 0.00188, about 0.43%. This is a within-checkpoint comparison. The same examples selected the checkpoint. No separate adapter was trained from scratch without the circuit.*

## Where the five answers were lost

We replayed an English test used in an earlier model comparison [3]. It contained 40 questions per subject, including samples from GSM8K and ARC-Challenge [8, 9]. We used the Muse-specific template, a cached 149-token prefix, a 2,048-token context and greedy llama.cpp generation on an RTX 3050 with four CPU threads and Vulkan. Input token hashes matched the archived Muse run.

**Table 3. Normalized results for five subjects, 40 items each**

| Subject | Live original | Joint update | Difference |
| --- | ---: | ---: | ---: |
| Maths | 15 | 13 | -2 |
| Logic and data | 31 | 31 | 0 |
| Research methods | 30 | 30 | 0 |
| Quantum exercises | 29 | 27 | -2 |
| Science | 39 | 38 | -1 |
| All questions | 144 | 139 | -5 |

*The earlier Q5 archive also scored 144/200, with 15 in maths and 30 in logic. The live control scored 31 in logic. Equal totals across runtimes can hide different topic results. All paired tests here compare live conditions only.*

### Testing the competing explanations

The exact two-sided McNemar test on the nine discordant normalized grades gave p = 0.180. The conservative 95% interval for the difference was -8.63 to +2.58 percentage points. We combined 97.5% exact binomial intervals for the discordance rate and the fraction of discordances won. The Holm-adjusted p value across 36 live tests was 1.000. This fixed set gives limited information about future performance.

At both attention settings, switching the scales changed zero normalized grades. For the updated attention condition, the corresponding 95% interval spanned -2.17 to +2.17 percentage points. A tie on this sample leaves small effects unresolved.

The training job used a BF16 source. Desktop generation used mixed-precision Q5 weights, a finite answer budget and a different task distribution. Each could contribute to the gap between development loss and exact answers. The design cannot isolate those causes. This comparison provides no independent transfer or matched speed estimate. The same source examples informed both model projects.

## What the integrity checks establish

We recovered the original half-precision attention tensors from pinned byte ranges. Combining them with the previous adapter reproduced all 48 historical target digests. Rebuilding the new projections from those originals avoids applying both adapters to the same matrix. The runtime checked the replacements, and two ZMath versions reproduced all 6,656 final FP32 scales exactly. This verifies the arithmetic used to construct the model.

### Recovery under controlled damage

**Table 4. Two distinct recovery targets**

| Target | Original bytes | V14 bytes | Tests passed |
| --- | ---: | ---: | ---: |
| Circuit angles | 19,968 | 55,916 | 10 / 10 |
| Adapter archive | 12,684,718 | 35,517,216 | 12 / 12 |

For the angles, the longest tested contiguous deletion removed 35,946 bytes. For the complete adapter ZIP, nine deletion tests and three overwrite tests restored the original digest. The median repair and validation time was 3.87 seconds. Each repair used a separate recovery record and trusted metadata. No whole-model repair or decoding speedup follows from these tests.

Separate application solvers handled 96 replayed cases without loading a model. Engineers wrote those tools after reviewing the error categories in another experiment. That result measures software coverage only.

The experimental GGUF is a separate build. Scores apply to the in-memory Q5 comparison. The distributed file requires its own tests, and the application’s recovery and arithmetic tools run separately.

[Model page](https://huggingface.co/shafire/Muse-Q-ZChip-Glimmer-1.5-30B-GGUF) · [ZChip project](https://github.com/ResearchForumOnline/ZChip)

*SHA-256 prefixes identify the test artifacts. Q5 source 55709b248f750907, new adapter 83550f7f81bd760c, scales ea77aec8ed3afa83. The paired audit checked four sets of 200 recorded decisions against their receipts. It relied on the frozen scoring code.*

## References

1. [Meta. Muse Glimmer 1.5 30B. Upstream model on Hugging Face.](https://huggingface.co/meta-models/Muse-Glimmer-1.5-30B)
2. [TalkToAI. SpectraMind-Q Muse Glimmer 1.5 30B GGUF. Hugging Face, revision 253f4db5.](https://huggingface.co/shafire/SpectraMind-Q-Muse-Glimmer-1.5-30B-GGUF/tree/253f4db5c9a1497457da633e0e79b8d8e1d6717a)
3. [Hussain, S. B. Earlier ten-model GGUF comparison. Zenodo 25502516.](https://doi.org/10.5281/zenodo.25502516)
4. [ggml-org. Muse Glimmer 1.5 30B, BF16 source. Hugging Face, revision 4d7120d7.](https://huggingface.co/ggml-org/Muse-Glimmer-1.5-30B-GGUF/tree/4d7120d7c9272fb8b6a99856c30d1a551dcbc2aa)
5. [Hu et al. Low-Rank Adaptation of Large Language Models. arXiv 2106.09685.](https://arxiv.org/abs/2106.09685)
6. [Hussain, S. B. V14 direction study and Tuna-9 measurements. Zenodo 25567741.](https://doi.org/10.5281/zenodo.25567741)
7. [Hussain, S. B. ZChip and One Trillion Simulated Shots. Zenodo 25643449.](https://doi.org/10.5281/zenodo.25643449)
8. [Cobbe et al. Training Verifiers to Solve Math Word Problems. arXiv 2110.14168.](https://arxiv.org/abs/2110.14168)
9. [Clark et al. The AI2 Reasoning Challenge. arXiv 1803.05457.](https://arxiv.org/abs/1803.05457)

© 2026 Shafaet Brady Hussain. [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) applies to this paper. Model and software terms are separate.

## Cite this working paper

```bibtex
@techreport{Hussain2026MuseQZChip,
  author      = {Hussain, Shafaet Brady},
  title       = {{Muse Q ZChip Glimmer 1.5 30B}},
  institution = {TalkToAI},
  type        = {Working paper},
  year        = {2026},
  month       = dec,
  doi         = {10.5281/zenodo.25676824},
  url         = {https://doi.org/10.5281/zenodo.25676824}
}
```

PDF SHA-256 `26442efb24ccab5b8fc118d76a7c3f52897329af25cbf242bf2b828a804beb22`

[All ZChip papers](../)
