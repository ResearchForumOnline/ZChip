# SpectraMind-Q ZChip Fit 3

*Attention adaptation, simulated output scales and short-answer accuracy*

[Shafaet Brady Hussain](https://orcid.org/0009-0003-3420-7544) · [TalkToAI](https://talktoai.org/) · ORCID 0009-0003-3420-7544

Study v1 · 27 December 2026 · [Paper licensed under CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)

[Compare scores and try a new test pair](https://talktoai.org/research/spectramind-q-zchip-fit-3/) · [Download the PDF](SpectraMind-Q-ZChip-Fit-3.pdf) · [10.5281/zenodo.25676708](https://doi.org/10.5281/zenodo.25676708) · [Academia.edu](https://www.academia.edu/184978476/SpectraMind_Q_ZChip_Fit_3) · [Model files](https://huggingface.co/shafire/SpectraMind-Q-ZChip-GGUF)

## Abstract

Which change improved short answers? On a repeated 200-question test, rank-8 attention adaptation raised the live score from 142 to 152. Adding simulated circuit scales changed two replies and no grades. On a separate set of 48 question pairs, the original and the update each solved both variants in just one pair.

### Direct generation on a matched runtime

We repeated the archived English test [1] with the same SpectraMind-Q input tokens, using greedy generation, a 24-token limit and no tools. The five groups each contained 40 questions on maths, logic and data, research methods, quantum exercises or science. Maths and science used samples from GSM8K and ARC-Challenge [2, 3].

**Table 1. Correct answers on the reused test**

| Configuration | All / 200 | Maths / 40 | Logic / 40 | Strict / 200 |
| --- | ---: | ---: | ---: | ---: |
| Archived original | 146 | 17 | 31 | 141 |
| Live original | 142 | 17 | 29 | 133 |
| Fit 3 attention | 152 | 20 | 33 | 150 |
| Fit 3 attention + scales | 152 | 20 | 33 | 150 |

*All, maths and logic allow conservative formatting and exact numeric equivalents. Strict requires the expected case and text after trimming whitespace. Empty, withheld and length-limited results fail both rules. The archive used a different GPU layout.*

### A gain that depends on the comparison

Against the live original, the combined update corrected 14 items and lost four, a net gain of 5.0 percentage points. Against the archive it corrected 14 and lost eight. Exact two-sided McNemar probabilities were 0.031 and 0.286 respectively. The live maths and logic comparisons gave 0.453 and 0.219. Repeated use of this test and comparison of multiple updates make these unadjusted results exploratory.

The stricter live count rose by 17. The smaller gain after normalization indicates that some of the improvement came from producing answers in the requested form.

## Two interventions, tested separately

We loaded SpectraMind-Q UD-IQ3_S [4, 9] with llama.cpp on Windows, four CPU threads, a 2,048-token context and a GeForce RTX 3050. The Qwen4 35B-A3B model routes each token to eight of 256 experts at a routed layer. We held placement and attention weights fixed when testing the output scales. The live scores refer to in-memory replacements on this source file.

### Attention adaptation

Low-rank adaptation (LoRA) [5] trained 1,720,320 parameters for 40 query, key, value and output matrices. We used rank 8, alpha 16 and one epoch of 508 optimizer steps, with a peak learning rate of 0.000018. Two Tesla T4 GPUs ran the Kaggle job. We merged the deltas into half-precision matrices and checked the readback of every replacement.

The 1,016 training examples included paired problems, 216 calculator proposals and technical and formatting examples. A separate 132 examples guided checkpoint selection. Development loss fell from 0.56042 to 0.45958. Training and development shared task families, so this loss estimates fit to the development examples.

### A classical three-qubit simulation

We learned the output scales separately. Each of 1,024 groups of eight scales uses six angles. Three Y rotations, a ring of controlled flips and three more Y rotations give eight probabilities. For probability p and original scale g, the model uses

`g′ = g × [1 + 0.045 × tanh(2 × (8p − 1))]`

The change is bounded by 4.5% of the original magnitude. All 8,192 values are fixed during decoding.

The scale search used frozen activations from 728 prompts, with 150 for development. A proxy scored up to five target tokens per answer against 47 alternatives per step, keeping the remaining probability mass fixed. This procedure avoids full generation.

**Table 2. Development results for three scale settings**

| Scale rule | Parameters | Proxy loss | Token accuracy |
| --- | ---: | ---: | ---: |
| Original scales | 0 | 0.56807 | 82.59% |
| Linear contrasts | 6,144 | 0.54592 | 83.75% |
| Simulated circuit | 6,144 | 0.54670 | 83.75% |

*Both learned rules tied on proxy accuracy. The linear control had slightly lower loss. These comparisons do not establish an advantage for entangling gates.*

## What changed on new questions?

Three small panels used eight experts, direct prompts and no tools. Each question had a partner with one changed detail and a different correct answer. We count exact individual answers here. The original and Fit 3 saw the same inputs in each panel.

**Table 3. Strict answers by panel, original to Fit 3 with scales**

| Panel | Items | Maths | Logic | Combined | Gains / losses |
| --- | ---: | ---: | ---: | ---: | ---: |
| Transfer 3 | 32 | 2 to 4 | 6 to 8 | 8 to 12 | 4 / 0 |
| Transfer 4 | 24 | 4 to 5 | 6 to 7 | 10 to 12 | 3 / 1 |
| Transfer 6 | 24 | 0 to 2 | 9 to 10 | 9 to 12 | 3 / 0 |
| Pooled | 80 | 6 to 11 | 21 to 25 | 27 to 36 | 10 / 1 |

Fit 3 scored 11/40 on maths and 25/40 on logic. These are descriptive totals across separate sessions. The small panels share authorship and skills with the training work, and both variants of a pair can fail for the same reason. They are a weak basis for claims about general reasoning.

### A failure that survived fine-tuning

On a different 96-item transfer test, both models missed all 48 packing-cost totals. Fit 3 improved logic from 22/48 to 25/48. Each model solved only 1/48 complete pairs, with one pair gained and one lost. Later application tools solved 96/96 on replay after engineers saw the failure categories. Those runs loaded no model.

### Reasoning budget and expert count

On 32 other items (Transfer 5), with eight experts and trained scales, strict accuracy rose from 11/32 to 22/32 after adding a short instruction and up to 88 internal tokens. Mean request time rose from 2.32 to 3.44 seconds. With four experts, the same change gave 13/32 to 25/32. Under this extra budget the scales added zero correct answers at either expert count. No original-model baseline ran in this panel.

A separate six-prompt timing test used four loads in 8, 4, 4, 8 order. We timed 15 decode steps after the first token per request. With trained scales and forced histories, switching from eight to four experts raised throughput from 7.11 to 11.16 tokens/s. All 12 greedy sequences changed. On Transfer 5 the four-expert reasoning condition lost three previously correct answers and gained six. The faster configuration changes the model’s behaviour.

## Limits of the evidence

Reusing the 200-item test to compare several fits can reward chance variation. A prior training audit flagged a related probability exercise. Excluding that item left the normalized live difference unchanged at 151 versus 141 correct out of 199. The short English tasks do not measure long conversations or factual reliability.

An assisted run on the same 200 items scored 161 for Fit 3 and 153 for the original. Both scored 29/40 in maths. Fit 3 with original scales scored 160 overall. The application can ask for a formula and evaluate it externally. An incorrect formula can still produce a precise number.

With eight experts and forced token histories, the scale-on to scale-off speed ratio was 1.028. Its conditional 95% prompt interval was 0.857 to 1.190. Two load pairs cannot capture machine-level variation. These data do not establish faster decoding from the circuit. Prior V14 storage and quantum measurements [6-8] address different workloads. The present study used conventional CPUs and GPUs throughout.

### Reproducibility and distribution

In a known-offset deletion test, ZMath projection tables recovered all 6,144 FP32 angles after 44,244 bytes were removed. In a separate test, a 17,883,824-byte V14 record and trusted metadata restored the 6,387,076-byte Fit 3 archive in 12 deletion or overwrite trials. Neither test covers the whole model.

The distributed GGUF is a separate build. The reported scores and timings apply to in-memory overlays. No application solvers, monitoring or recovery service is implied by the model file.

[Model page](https://huggingface.co/shafire/SpectraMind-Q-ZChip-GGUF) · [ZChip project](https://github.com/ResearchForumOnline/ZChip)

*Evidence identifiers are SHA-256 prefixes. Source 714ef140c7618cd8, adapter 6d67e4ba787185b8, trained scales 1be26a65b5437347. Aggregates include the paired 200-item audit, three-panel comparison, Transfer 2 and the controlled timing study.*

## References

1. [Hussain, S. B. Earlier ten-model GGUF comparison. Zenodo 25502516.](https://doi.org/10.5281/zenodo.25502516)
2. [Cobbe et al. Training Verifiers to Solve Math Word Problems. arXiv 2110.14168.](https://arxiv.org/abs/2110.14168)
3. [Clark et al. The AI2 Reasoning Challenge. arXiv 1803.05457.](https://arxiv.org/abs/1803.05457)
4. [TalkToAI. SpectraMind-Q, UD-IQ3_S. Hugging Face, revision 48c16d9c.](https://huggingface.co/shafire/SpectraMind-Q/tree/48c16d9c69a67b2a7648346355be95728cd6d8f7)
5. [Hu et al. Low-Rank Adaptation of Large Language Models. arXiv 2106.09685.](https://arxiv.org/abs/2106.09685)
6. [Hussain, S. B. V14 direction study and Tuna-9 measurements. Zenodo 25567741.](https://doi.org/10.5281/zenodo.25567741)
7. [Hussain, S. B. ZChip and One Trillion Simulated Shots. Zenodo 25643449.](https://doi.org/10.5281/zenodo.25643449)
8. [Hussain, S. B. GPU-resident V14 storage and integrity scrubbing. Zenodo 25640925.](https://doi.org/10.5281/zenodo.25640925)
9. [Hussain, S. B. SpectraMind-Q weights and chat templates. Zenodo 25257241.](https://doi.org/10.5281/zenodo.25257241)

© 2026 Shafaet Brady Hussain. [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) applies to this paper. Model and software terms are separate.

## Cite this working paper

```bibtex
@techreport{Hussain2026SpectraMindQFit3,
  author      = {Hussain, Shafaet Brady},
  title       = {{SpectraMind-Q ZChip Fit 3}},
  institution = {TalkToAI},
  type        = {Working paper},
  year        = {2026},
  month       = dec,
  doi         = {10.5281/zenodo.25676708},
  url         = {https://doi.org/10.5281/zenodo.25676708}
}
```

PDF SHA-256 `4df30a17ab8e88c5f4a27160b1e847cf647e977a835ed39440e0dad749cd2570`

[All ZChip papers](../)
