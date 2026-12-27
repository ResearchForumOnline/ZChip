# Can two parity blocks do more at the same storage cost?

**Yes, for located erasures in this model.** There is a processing cost. This is a research comparison and the ZCGGUF01 format remains unchanged.

[Sample and timings](../research/dual/results.json) · [Go experiment](../research/dual/) · [Exact combinatorial counts](gguf-paired.json) · [Python check](../research/gguf_paired.py)

## Equal budgets

The original layout protects two columns of up to 128 blocks with two independent XOR blocks. Consider pooling those columns. A conventional two-parity construction uses an XOR sum P and a weighted sum Q with distinct nonzero coefficients on 16-bit symbols. The field uses the polynomial listed for m = 16 in [RFC 5510](https://www.rfc-editor.org/rfc/rfc5510.html#section-8.1). The experiment uses its own coefficient ordering and makes no wire compatibility claim. Both arrangements use 131,072 parity bytes per full 16 MiB sample. Common block digests and metadata are held constant in the model. The code experiment isolates parity computation.

For each of the three file sizes in the [layout comparison](gguf-coverage.md), every group has an even number of lanes. Pair lanes 0 with 1, 2 with 3, and so on, separately in each group. The original design can restore any pattern with at most one known damaged member per lane. Every such pattern has at most two in each pair. A method able to restore any two in a pair therefore retains those successes and adds some cases the original rejects. It fails with three unknown blocks in the same paired set. This conclusion assumes exactly located erasures, correct lengths, an intact record and readable surviving blocks.

## Exact model of uniformly scattered losses

| File | Distinct losses | Separate lanes | Paired P/Q |
|---|---:|---:|---:|
| Vision projector | 8 | 77.2173% | 98.2926% |
| Vision projector | 32 | 0.6881% | 28.1646% |
| Qwen3.5 9B | 8 | 95.9352% | 99.9515% |
| Qwen3.5 9B | 32 | 47.5144% | 95.9879% |
| Fit 3 IQ3_S | 8 | 99.2299% | 99.9983% |
| Fit 3 IQ3_S | 32 | 87.1745% | 99.8502% |
| Fit 3 IQ3_S | 64 | 57.1454% | 98.7645% |

Each percentage is a fraction of equally probable sets of k distinct block positions. It is not a field reliability estimate. The exact success count is the coefficient of degree k after multiplying one polynomial per bucket. A lane of size m contributes 1 + mx. A paired bucket of size m contributes 1 + mx + C(m,2)x². Divide by C(N,k) for N total blocks. The verifier uses integer arithmetic, enumerates every loss set for four small cases with short final rows and checks that the two-erasure model includes every original success. Run `python research/gguf_paired.py --check` from `zchip-code`.

## What actually ran

The Go experiment read 128 pairs of consecutive 64 KiB blocks from the first group of the Fit 3 model. For each row r the pair was 124r and 124r + 1. Only those 16 MiB were used. With blocks 0 and 124 absent in memory, the two independent XOR lanes refused the request. The prototype restored the full sample to its original digest. At one-symbol scale it recovered every one of 32,640 pairs of positions. Two independent lanes recovered 16,384 pairs. A set of full-size synthetic cases and refusals is recorded separately.

In the first implementation, creating P and Q for 16 MiB took a median 22.916 ms versus 1.518 ms for the XOR control. The table-based P/Q encoder won none of 16 alternating warmed pairs and used another 262,144 bytes of transient lookup tables. That ratio concerns parity processing in memory. The effect on a full download, storage scan or verified file repair remains unmeasured.

## Follow-up on encoding time

The [follow-up experiment](../research/dual/horner-results.json) compared all six execution orders three times each. It used the same 16 MiB payload and 128 KiB parity budget. A streaming method changed the Q coefficients to consecutive powers and updated four independent 16-bit symbols per 64-bit word. Q therefore differs from the first prototype. Both variants restored the same bytes. The streaming encoder avoids the earlier multiplication table. The decoder still needs separate work outside this timing.

| Encoding method | Median across 18 rounds | Faster than separate XOR |
|---|---:|---:|
| Separate XOR | 1.412 ms | Baseline |
| Table P/Q | 23.063 ms | 0/18 |
| Streaming P/Q | 9.942 ms | 0/18 |

The streaming method won 18 of 18 rounds against table P/Q, reducing median time by 56.9%. Its median remained 7.04 times that of separate XOR in this comparison. The result motivates further testing before changing the storage format. It does not imply that an entire file operation would take seven times as long.
