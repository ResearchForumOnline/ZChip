# How placement changes paired block failures

This is an offline layout experiment on the sizes of three GGUF files. **The shipping format in this source tree remains ZCGGUF01.** All calculations assume an intact recovery record, stable block positions and correct identification of damaged blocks.

One parity block can restore one lost member. If two missing members share the same parity block, neither can be reconstructed by this method. Interleaving spreads successive members out. A drawback is that faults exactly one row apart always meet in the same lane.

## Two rules with equal space

Each group has width L. Both rules use L lanes and the same 64 KiB parity, block hashes, group sizes and lane-size distribution. Write block j as row r and column c with j = rL + c. The production assignment is c. The experimental assignment is (c + s[r]) mod L. Start with s[0] = 0. After row r, increment the shift by

~~~text
1 + ((r × (r + 1) / 2 mod 127) mod 8).
~~~

This bounded schedule is one example. It has no claim to optimality. Every full row contributes exactly one block to every lane. A partial last row adds at most one. A pair one width apart always has a different lane in the second rule because each shift is positive and less than L. In adjacent rows, the gap between two members of one lane can fall to L − 8. More distant rows have at least L + 1 positions between corresponding occurrences measured as the difference in indices. A contiguous window with length equal to the minimum gap cannot contain both endpoints. The counts below give the exact minima for these particular files.

## Exact counts

| File | L | Guaranteed burst, current / experimental | Pairs blocked at distance L, current / experimental | Within-group pairs | Blocked pairs in either layout |
|---|---:|---:|---:|---:|---:|
| Qwen vision projector | 110 | 110 / 102 | 13,955 / 0 | 98,905,080 | 892,175 |
| Qwen3.5 9B | 112 | 112 / 104 | 85,222 / 0 | 614,771,991 | 5,446,522 |
| Fit 3 IQ3 | 124 | 124 / 116 | 456,166 / 0 | 3,644,271,793 | 29,161,486 |

The Python verifier visits every colliding pair once per distinct group geometry, then multiplies by the number of identical groups. It counts all possible pairs at distance d in a group of n blocks as max(0, n − d). It does not run billions of physical fault injections. The independent ZMath program accumulates counts as blocks arrive and checks minimum gap, distance-L collisions and total collisions for every distinct group size under both rules.

In Fit 3, damage spaced **123 blocks** apart has zero collisions with the current placement. The experimental placement blocks 63,709 of 456,195 such pairs. Its largest blocked fraction between distances 1 and 248 occurs at distance 121, with 70,180 of 456,253 pairs blocked. Above 248 through 3,968, it occurs at 3,224 with 49,818 of 366,266 blocked. These intervals describe the experiment and do not predict any device's failure pattern.

The total number of blocked pairs is the sum of m(m − 1)/2 over lane sizes m. The layouts have the same lane sizes. Thus the aggregate count cannot change. The [other coverage study](gguf-coverage.md) gives the analogous result for larger sets of uniformly scattered damage. Choosing a rule solely from a successful demonstration at one spacing would give a misleading conclusion. We retained the larger guaranteed burst window of v1.

## Reproduction

See [the counts](gguf-strides.json), [Python](../research/gguf_strides.py) and [the independent ZMath implementation](../../zmath/gguf_lanes.zm). From `zchip-code` with Python 3.11 or newer and ZMath Code 0.1.8, run

~~~sh
python research/gguf_strides.py --check --zmath /path/to/zmath
~~~

Omitting `--zmath` runs the Python comparison alone. Both methods use only lengths, with no model content or network access.
