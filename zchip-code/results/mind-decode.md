# ZChip Mind decoding on one Windows PC

The local guide needs 409,600 token values. Its model contains 5,623,808 packed weights in 77 tensors. Auto now verifies all of them while expanding only the token table in blocks of up to 1,024 signed bytes. That saved **416,128 bytes of temporary allocation per guide load** in both paired runs. The model and the token values kept in memory are unchanged.

Auto and Server share a [decoder](../mind14/decode.go) built from [ZMath Code](../../zmath/mind.zm). A 16 KiB table supplies a payload and a status for every 14-bit input. Four clean words decode together. A correctable error leaves the fast path for one group. The previous loader switched to individual words for the remainder of the tensor. Both versions refuse the model at the first rejected word.

## Results

Each row gives the median of 16 in-memory measurements per method. The last column counts pairs where the new path took less time.

| Run | Workload | Previous ms | Current ms | Time saved | Faster pairs |
| --- | --- | ---: | ---: | ---: | ---: |
| 1 | Guide load | 11.732 | 9.624 | 17.97% | 16/16 |
| 1 | Clean signed decode | 7.667 | 7.212 | 5.93% | 13/16 |
| 1 | Signed decode with sparse faults | 32.261 | 7.869 | 75.61% | 16/16 |
| 2 | Guide load | 12.267 | 9.020 | 26.47% | 15/16 |
| 2 | Clean signed decode | 7.834 | 7.245 | 7.52% | 13/16 |
| 2 | Signed decode with sparse faults | 31.248 | 7.426 | 76.24% | 16/16 |

The guide test includes header parsing, scale validation and token expansion. Median bytes allocated fell from 2,537,616 to 2,121,488. The signed decode tests reuse output buffers, omit the header and scales, and measure all 77 tensors in order. Both paths allocated a median 32 bytes during each signed decode measurement.

The sparse case changes two low bits in the first word and then every 1,008 words of each tensor in a working copy. This produces 5,640 recoverable words and exercises the older scalar path early in each tensor. It is a deliberately difficult comparison. A single late error would affect much less work. Timing varies with system load, and some clean pairs ran slower. These timings exclude file reads, whole-file checksums, process startup, the browser, GGUF operations and language model inference.

## Reproduce

Measured on 28 December 2026 on Windows x64 using Go 1.27.5 and one Go worker. The fixture was the embedded 9,957,711-byte ZChip Mind model. The comparison uses the release loader from [b0fac2d](https://github.com/ResearchForumOnline/ZChip/commit/b0fac2dc307bf099ba4d8b2bc7bccfa0c2985e5d) and the current implementation in the same executable. The test overlay inserts the previous functions only for this experiment.

The first pair warms both paths. The following 16 pairs alternate order. In the [first run](../research/mind-decode-pairs.csv) and [repeat](../research/mind-decode-pairs-repeat.csv), 0 in the first column after the pair number means the previous method ran first. Windows high-resolution counter measurements surround the work. Memory readings and result comparisons occur outside the timed region. Every pair checks status and each returned signed value or token embedding.

Run the first command to check the stored observations and recompute the summaries. For a new run, use a checkout containing the baseline commit, a Go toolchain and a fresh CSV filename.

```sh
python zchip-code/research/mind_decode.py
python zchip-code/research/mind_decode.py --run local-pairs.csv
```

The [Auto tests](../../zchip-auto/mind_decode_test.go) and [Server tests](../../zchip-server/mind_decode_test.go) separately place each of the 16,384 possible words in each of four packed positions and three short tail positions. They check the first rejection, previous recovery counts, input immutability and signed values against the scalar decoder.
