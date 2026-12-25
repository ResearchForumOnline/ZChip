# P7 · How sampling error changed through one trillion simulated shots

This retrospective compares cumulative counts with the supplied `exact_probs` for 96 circuits. From the first batch to the last, median total variation distance fell by a factor of **59.17** for the 24 direction circuits with multiple possible outcomes and **33.43** for the 25 such small circuits. **48 of those 49** finished closer to the reference than they started.

The 47 effectively deterministic circuits account for 458,333,333,331 shots. Each produced only its dominant outcome. They make up 35 of the 60 small circuits, so the median over that entire family stays at floating-point roundoff throughout.

## Five cumulative checkpoints

For each circuit, take its first 1, 10, 100 or 500 logged batches and then its full record. With observed frequency `qᵢ` and supplied probability `pᵢ`, total variation (TV) is `½ Σᵢ |qᵢ − pᵢ|`. Each circuit gets one vote in its family median. The table reports **TV in parts per million**. “Variable” means more than one reference bin above 10⁻¹². Maxima use all circuits.

| Family | Batches per circuit | Median, all | Median, variable | Maximum | Circuit at maximum |
| --- | ---: | ---: | ---: | ---: | --- |
| Direction | 1 | 3,111.875 | 3,157.375 | 3,424.500 | dir52 |
| Direction | 10 | 989.988 | 1,013.588 | 1,085.150 | dir42 |
| Direction | 100 | 310.215 | 320.198 | 352.480 | dir14 |
| Direction | 500 | 138.959 | 143.608 | 155.340 | dir30 |
| Direction | 3,473 (final) | 51.125 | 53.359 | 59.402 | dir35 |
| Small | 1 | ≈0 | 103.500 | 259.900 | reset_a3_w1 |
| Small | 10 | ≈0 | 27.690 | 105.830 | reset_a3_w2 |
| Small | 100 | ≈0 | 10.963 | 33.139 | reset_a3_w7 |
| Small | 500 | ≈0 | 4.917 | 14.635 | wall_fixed |
| Small | 834 (final) | ≈0 | 3.096 | 10.094 | wall_fixed |

Direction batches contain 4 million shots and small batches 10 million, with shorter final batches. Each direction circuit reached 13,888,888,888 or 13,888,888,889 shots. Each small circuit reached 8,333,333,333 or 8,333,333,334. The direction circuits have 256 bins each. Small circuits have two or four. Both shot counts and the number of possible outcomes affect TV.

All 24 variable direction circuits improved at each of the four transitions. Among variable small circuits, **21 of 25** had at least one increase. The numbers increasing at successive transitions were 4, 8, 9 and 10. Only `reset_a3_w5` ended farther from the reference than at batch one. Its TV in parts per million was 3.400, 15.000, 27.028, 13.866 and 5.898. An early prefix can land unusually close by chance. The checkpoints overlap and do not provide independent replications.

## Individual bins

The TV calculation includes **9,360 bins** across both families (9,216 direction and 144 small), using the supplied probabilities without renormalizing. Their largest per-circuit sum discrepancy was 2.22 × 10⁻¹⁵. The small-family median marked ≈0 is 2.22 × 10⁻¹⁶ in raw TV units.

- The largest final **absolute probability error** occurred in `wall_fixed`, bin 1. Its 6,331,355,153 observations in 8,333,333,334 shots give 0.7597626183 against 0.7597525247, a residual of **+10.094 parts per million**.
- The largest final **relative error** was **0.0550265%** in `dir53`, bin 6. Its empirical probability was 0.0039083995 against 0.0039062500, a residual of +2.149 parts per million. Relative error divides the absolute residual by the reference probability. It uses 6,242 bins above 10⁻¹². The other 1,959 zero and 1,159 near-zero reference bins recorded no observations. Bin indices start at zero.

## Provenance and limits

The [analysis script](../research/p7_convergence.py) replayed 175,068 batch records and checked every final count vector against the supplied summary. The counts sum to 500 billion simulated shots per family. The [derived data](P7-convergence.json) include all 480 circuit-level TV values in checkpoint order, the bin extrema and the circuits whose TV rose. The original logs are outside this repository.

The [P7 protocol](P7-spec.md) describes direction seeds as `circuit_index × 10⁶ + batch_index`. The supplied driver text instead sets each call's seed to `2,000,000 × (index + 1) + 32 × completed_batches + call_index`, with zero-based indices. The log contains no seeds, so it cannot establish which schedule ran. Two gaps between consecutive records exceeded one minute, lasting 10,847.9 and 9,436.0 seconds. Batch numbering remained contiguous per circuit. These pauses preclude treating elapsed time as uninterrupted sampling time.

The supplied simulator produced both the reference and the samples. This exploratory comparison measures their agreement. It cannot establish independent simulator correctness, hardware performance or shot independence. The original driver was read as text only. To reproduce from the three supplied `sim_*` data files, run from `zchip-code` with Python 3.

```sh
python -I -B research/p7_convergence.py /path/to/sweep
```
