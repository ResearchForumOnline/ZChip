# Two known erasures at a fixed parity budget

This standalone storage experiment compares two independent XOR lanes with two conventional P/Q erasure codes. Each protects 256 data blocks of 65,536 bytes with two parity blocks. That is **131,072 parity bytes for 16,777,216 data bytes**, or 0.78125% before metadata and digests.

On this PC, the faster P/Q encoder used **56.9% less median encoding time** than the original P/Q encoder. It still took **7.039 times the XOR median**. Both P/Q codes recovered two known missing blocks in the same original lane, a case in which the XOR control refused. Production ZChip continues to use its existing XOR format. This directory writes no sidecar, changes no trust decisions and performs no inference.

## What was recovered

The placement test used one 16-bit symbol per data block and enumerated every single and unordered double erasure in a 256-block stripe. Each successful reconstruction had to match both the retained reference bytes and their SHA-256. Rejection returns no reconstructed data.

| Method | Singles recovered | Doubles recovered | Doubles refused |
|---|---:|---:|---:|
| Independent XOR lanes (X) | 256 | 16,384 | 16,256 |
| P/Q with integer-labelled coefficients (L) | 256 | 32,640 | 0 |
| P/Q with power coefficients and Horner encoding (H) | 256 | 32,640 | 0 |

The two XOR lanes protect the even and odd positions separately. A pair with one loss per lane has $128^2=16{,}384$ possible placements. The other $2\binom{128}{2}=16{,}256$ pairs put both losses in one lane. These placement counts concern this stripe only. They do not estimate the frequency of real faults.

On the full-size synthetic input, all methods recovered three single-erasure cases and two cross-lane pairs. Both P/Q methods also recovered two same-lane pairs. XOR refused those. All methods refused the two three-erasure cases. [The initial records](results.json) and [supplementary records](horner-results.json) list the exact positions. The full-size experiment sampled these nine placements. Exhaustive placement testing used the smaller symbols above.

## Field and equations

Read each pair of bytes as a little-endian symbol, with bit zero the constant term. Arithmetic uses $\mathrm{GF}(2^{16})$ with modulus $x^{16}+x^{12}+x^3+x+1$, the field parameter from [RFC 5510, section 8.1](https://www.rfc-editor.org/rfc/rfc5510#section-8.1). Addition is XOR. The storage experiment defines its own coefficients and layout.

At each symbol offset let $D_i$ be the symbol from position $i$, with $0\leq i\leq255$.

$$
P=\bigoplus_i D_i,\qquad Q=\bigoplus_i a_i D_i.
$$

For L, $a_i$ is the field element whose bit pattern is the integer $i+1$. For H, $a_i=t^{255-i}$, where $t=x$ has representation 2. Both sets contain 256 distinct nonzero coefficients. The two encoders agree on P and produce different Q bytes. Decoding must use the matching coefficients.

XOR away all surviving contributions to obtain residuals $S,T$. A single erasure at $i$ gives $D_i=S$ and must satisfy $T=a_i S$. For two known erasures at $i,j$ the solution is

$$
D_i=(T\oplus a_j S)/(a_i\oplus a_j),\qquad D_j=S\oplus D_i.
$$

The division is defined because the coefficients are distinct. The experiment assumes intact parity, known missing positions and correct surviving data. It uses a separate reference digest to reject wrong reconstructions. Locating unknown corruption and maintaining independent backups remain separate tasks.

## Horner encoding

Starting at zero, H visits the data blocks in ascending order and updates $P\gets P\oplus D_i$ and $Q\gets tQ\oplus D_i$. [The encoder](horner.go) multiplies four independent little-endian symbols in a 64-bit word by $t$ at once.

~~~go
((v & 0x7fff7fff7fff7fff) << 1) ^
    (((v >> 15) & 0x0001000100010001) * 0x100b)
~~~

The mask removes the top bit of each lane before shifting. Moving the four carry flags to positions 0, 16, 32 and 48 makes the reduction terms disjoint. The product by `0x100b` places the low terms of the modulus in the flagged lanes. Tests cover all 65,536 symbol values in each lane, unaligned slices, short tails and corrupted parity.

H needs no coefficient table for encoding. L uses 262,144 bytes of precomputed products in RAM. The untimed P/Q decoders each use their own product table. In the supplementary run, an independent reference implementation used direct polynomial products, long division and byte-wise XOR. It matched the complete parity buffers of X, L and H for both full-size inputs. The tests also check reference-digest mismatches and malformed input.

## Read-only model sample

The selected file was `SpectraMind-Q-ZChip-Fit3-UD-IQ3_S.gguf`, 30,130,932,032 bytes. The [production geometry](../../gguf/format.go) gives 459,762 blocks, 29 groups, 15,854 blocks in the first group and 124 lanes in that group.

Each run with `-sample` reads only 128 pairs of adjacent blocks. At row $r=0,\ldots,127$, stripe positions $2r,2r+1$ come from file blocks $124r,124r+1$. This selects lanes 0 and 1 in the first group, totalling 16 MiB. We cleared and withheld source blocks 0 and 124 in a private in-memory copy. These map to stripe positions 0 and 2. L uses coefficients 1 and 3 there. H uses `0x8d92` and `0xab61`.

X refused. Both P/Q schemes reconstructed the exact sample. The original and reconstructed sample SHA-256 was `d4c494d710830e74b091b533082b99ca8221a907707625d4839ce2e32435e260`. The supplementary run required that same aggregate digest before replay. The rest of the file was never read. The digest describes the selected bytes only and supplies no whole-model verification.

## Encoding cost

Both experiments used the same synthetic bytes, Go 1.27.5 on Windows amd64, `GOMAXPROCS=2` and one encoding goroutine. Data came from Go's `math/rand.NewSource(20261227)`. The input SHA-256 was `f95f927e9edf3300dcbef9b503372462a8b9591d433b7865d5fe400df2e5df21`.

| Run | Measured rounds | X median ms | L median ms | H median ms |
|---|---:|---:|---:|---:|
| [Initial pair comparison](results.json) | 16 | 1.51845 | 22.91580 | — |
| [Three-encoder comparison](horner-results.json) | 18 | 1.41240 | 23.06270 | 9.94205 |

The first run alternated X and L after two warm-up pairs. L took 15.092 times the X median and never finished first. The second run used two warm-up rounds, then all six orders three times, reversing the order on each second round. Each encoder appeared first, middle and last six times. The ratio of L to H medians was 2.320. H finished before L in 18 of 18 rounds and before X in zero of 18 rounds. No measured rounds were dropped.

Timers cover shape checks, clearing reusable parity buffers and encoding. Each timed output was checked outside the clock. Allocation, coefficient setup, hashing, file reads, decoding and recovery were excluded. These numbers describe these specific implementations on one machine. The study makes no end-to-end latency or deployment claim.

## Reproduction

Use Go 1.23 or later from this directory. There are no external packages. Tests run without a model and check the retained timing records as well as correctness.

~~~sh
go test -count=1 -v .
go vet .
go run .
go run . -horner
~~~

To repeat the optional read-only sample, supply the original file. The commands emit JSON to standard output.

~~~sh
go run . -sample "SpectraMind-Q-ZChip-Fit3-UD-IQ3_S.gguf"
go run . -horner -sample "SpectraMind-Q-ZChip-Fit3-UD-IQ3_S.gguf"
~~~
