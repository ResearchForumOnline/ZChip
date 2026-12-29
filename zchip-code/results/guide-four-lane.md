# Four-lane ZChip Mind guide

The guide compares a question with 531 learned phrase vectors. Each topic stores four anchors together, with their corresponding components adjacent. One traversal of the query updates four independent double-precision sums in the original component order. The shared model is read-only. Each request owns its input, scores and answers.

[ZMath Code](../../zmath/spiral.zm) simulates one qubit to precompute a bank permutation for each ring. The software simulation runs when generating the table. The guide uses the table once at index construction and ignores padding in the last group. It performs no simulation at query time.

## Which part saved time?

The primary gain was the four-lane layout. Winding the lanes changed 263 of 531 positions. **The experiment found no separate speed gain from the winding.** Across 18 paired rounds it beat ordinary four-lane ordering in nine for mixed questions and seven for full answers.

Median microseconds per question on one Windows x64 PC with an Intel Core i5-6400 and Go 1.27.5, 29 December 2026. Every timed group used the same inputs. The last column compares the spiral and scalar versions.

| Operation | Original scalar | Ordinary four-lane | Spiral four-lane | Faster pairs |
| --- | ---: | ---: | ---: | ---: |
| Mixed classification, 1,286 inputs | 220.972 | 102.587 | 101.401 | 18/18 |
| 78-question audit classification | 83.402 | 40.285 | 40.861 | 18/18 |
| Eight supported prompts | 224.340 | 106.962 | 107.703 | 18/18 |
| 15 unsupported prompts | 1.000 | 1.111 | 1.223 | 2/18 |
| Local answer service, audit | 123.457 | 85.046 | 85.856 | 18/18 |

The service measurement includes state lookup and answer formatting. It excludes network and browser latency. Unsupported prompts can exit before scoring. These small measurements concern guide retrieval only. The median allocation to build the index fell from 1.98 MB to 1.29 MB. Index construction time was mixed.

Both four-lane variants matched the scalar reference on all 632,421 computed score bit patterns, topic decisions and margins. There were 1,191 questions with a usable pooled vector. The [audit](../../zchip-auto/testdata/ask-audit.txt) yielded 15 correct answers and 33 abstentions for 48 supported questions. The guide declined all 30 unsupported questions. Coverage remains limited.

In the [repeat](../research/guide/repeat/guide-three-way.csv), mixed classification went from 210.758 to 99.423 µs and service time from 123.125 to 84.094 µs. Both improved over the scalar control in all 18 pairs. The ordinary four-lane service time was 85.140 µs.

## Parallel requests

With two Go workers, independent queries shared the read-only guide. Processing the service audit in two disjoint ranges took 47.225 µs per answer versus 85.822 µs sequentially. This measures batch throughput. The local server already supports independent connections. No extra worker was added to the product.

A test-only split of one question across two workers took 92.406 µs per answer in the same batch and used about 24% more process cycles than one worker. With 100 ms gaps between requests the split won 24 of 48 supported cases and 42 of 78 audit cases. Splitting a single request did not consistently reduce latency.

The [batch repeat](../research/guide/repeat/guide-dual.csv) ran under different system load. Independent service requests then won only five of twelve pairs. In the [paced repeat](../research/guide/repeat/guide-paced.csv), the split won only 16 of 48 supported prompts. These tests support retaining the existing independent request handling without starting a second worker for a single question.

## Evidence and reproduction

The three-way test used one Go worker, one warm-up group and all six orders three times. Index construction used 12 timed rounds. The concurrency experiment used all six orders twice. Windows performance counters surrounded each timed group. Windows process cycles and cumulative Go allocation were recorded separately. The reference and alternate implementations are included only in the [test overlay](../research/guide/).

[Three-way samples](../research/guide/guide-three-way.csv) · [Two-worker batches](../research/guide/guide-dual.csv) · [Paced requests](../research/guide/guide-paced.csv) · [Foreground deferral](foreground.md) · [Guide checks and repair](model-io.md)

Use Python 3 to verify the sample order, counts and summaries. On Windows with Go and Git installed, use a checkout containing the [two public revisions](model-io.md#historical-builds). The second command runs the original guide and control fixtures in a fresh directory. It excludes the later counter parser and phrase cache. No downloads are needed.

~~~sh
python zchip-code/research/guide_probes.py
python zchip-code/research/guide_probes.py --run local-guide-run
~~~
