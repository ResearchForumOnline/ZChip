# A software ZChip for ZChip Mind

Run a small V14 transformer locally and inspect the computations. This is an opt-in CPU experiment for the single 9,957,711-byte [ZChip Mind checkpoint](../../zchip-auto/zchip-mind.v14) in this repository. It does not change the Auto guide, install a driver or accelerate other programs. Treat sampled text as a decoder diagnostic.

## Run a prompt

Open this directory in a trusted checkout. Use a little-endian machine with Python 3.10+, [ZMath Code 0.1.14](https://github.com/ResearchForumOnline/ZMath-Code/releases/tag/v0.1.14) or 0.1.15 on PATH or in the `ZMATH` environment variable, and Zig with `zig cc` or a C17 compiler named `cc`. The CLI builds the device in a temporary directory, checks the model SHA-256 and prints token IDs and a greedy continuation as JSON. No network or GPU is required.

```sh
python mind.py "ZChip is" --tokens 12
```

Use a nonempty prompt. Prompt and generated context share 256 positions. Generation stops on a special token, the context limit or the requested output length. A single invocation can request 1–64 new tokens.

## Inside the device

* [engine.zm](engine.zm) validates packed 14-bit words and unpacks the 32 payload values using the model’s signed offset of 16 and per-row scales. ZMath handles embeddings, normalization, attention, residuals, MLP projections and the output head.
* Four output accumulators share each input activation. Each accumulator keeps the scalar reduction order. The lanes describe data flow in code. They require no specific CPU instruction set.
* Each layer stores keys and values separately for each session. Eight heads reuse a private 256-entry scratch row. A new token reads its prefix without rebuilding prior projections.
* [host.c](host.c) binds typed buffers to the generated functions and checks work sizes. [mind.py](mind.py) handles checkpoint layout, byte-pair tokenization, session storage and scheduling. Use `decoder.session(tiled=False)` to select the single-lane control.

The checkpoint supplies the shapes. The reference and device implement six pre-normalized blocks, width 256, 8 heads of width 32, a 1,024-unit tanh-approximation GELU feed-forward network, normalization epsilon 1e-5 and a 1,600-token vocabulary. Agreement tests cover this interpretation. They do not establish training provenance or chat quality.

## Two prompts and packed V14 input

ZMath Code 0.1.15 can use the same checkpoint and public interface. Its native host emitter recognizes dot products over checked float inputs, paired energy sums and the little-endian V14 stream. It reads one packed word directly, validates the complete codeword, then applies the signed offset and the row scale. With the earlier 0.1.14 compiler, feature detection selects the ZMath byte reader. Both paths are covered by the same read and error tests.

Run two independent requests with one load. For example, `python mind.py "ZChip is" --also "V14" --tokens 6` returns a JSON object with two entries in `results`, in the supplied order. The two prompts each get their own context. They never see the other prompt's attention state. Use `generate(decoder, [first, second])` to reuse a loaded decoder in a Python host. Select one or two units with `--chips 1` or `--chips 2`. In automatic mode the two-request probe compares two whole projections with two sequential projections. One-request mode tests a split of one projection. Both modes require exact agreement, respect CPU availability and keep a single unit if the margin is insufficient. The default uses one invocation's measurements and stores no decisions.

The caller executes one unit. A worker executes the second unit. A lock admits one pair at a time and a private return queue carries the second result. The caller drains that result even if its own half fails. Invalid commands and recursive waits are rejected. One-request four-lane decoding keeps projections smaller than 131,072 coefficients on the caller. Larger projections use the chosen row assignment. With two prompts each unit handles a complete sequence, so the row layout setting does not affect the independent path.

### Development measurements on Windows

These are local CPU measurements on one Intel Core i5-6400. The timing starts with a loaded model except in the load experiment. Changing how many threads are available on one PC does not simulate a different processor.

| Eight tokens with scores copied at every step | One unit | Two units | Two faster |
| --- | ---: | ---: | ---: |
| Ordinary arithmetic | 45.03 ms | 41.50 ms | 28/28 |
| Simulated branch energies | 83.32 ms | 63.01 ms | 28/28 |
| Two independent sequences | 95.59 ms | 53.62 ms | 27/28 |

[All 28 paired comparisons](preview-pairs.json) use rotating orders and exclude the first warm-up round. For single-sequence ordinary arithmetic, the spiral row schedule finished before striping in 12 of 28 trials. This does not support attributing the speedup to the spiral. A separate direct C translation with the same four accumulators was slightly faster on its test sequences. The evidence supports a faster ZMath implementation relative to its own earlier path. It gives no general performance guarantee.

A standalone load comparison on fresh Python processes, with the operating system cache left intact, measured median decoder construction at 242.50 ms using the earlier unpack routine and 135.80 ms using the packed reader. All 12 pairs improved. The compiled kernels were prepared before the test. All 77 tensors matched, including all 5,623,808 values. [Full-context validation](preview-context.json) compares 409,600 scores per mode. The ordinary paths match byte for byte. The branch calculation changed some low-order bits, with the same winning tokens. Keep the ordinary path when exact rounding matters.

To run the additional validation after building a trusted local library, use `python check_requests.py build/mind.dll` and `python check_units.py build/mind.dll --rounds 28`. The first script checks all four packed word alignments, corrupted and truncated payloads, independent request order, failed commands, recursive waits, contention and shutdown.

### Reuse work across edited prompts

[One private prompt stream](prompt_stream.py) keeps the key/value rows of a single local ZChip Mind session in memory. It compares exact token IDs from the beginning of each new, fully tokenized input. A different first token forces a fresh computation. An exact repeat still evaluates its final token. Nothing is implicitly prepended to the next request. Sharing a prefix across two users is deliberately outside this interface.

```python
from mind import Decoder
from prompt_stream import prompt_stream

model = Decoder("build/mind.dll")
with prompt_stream(model) as prompts:
    print(prompts.generate("ZChip stores a word", tokens=6))
    print(prompts.generate("ZChip stores a weight", tokens=6))
    prompts.reset()
```

Use one stream for one caller and one immutable checkpoint. If a model or its weights change, create another stream. The caller owns the thread. The stream holds at most 256 tokens in six key/value tables (3 MiB in total). Long inputs and invalid token IDs fail before any cache changes. Shortening a prompt erases discarded rows. Reset and close clear the tables. They do not guarantee secure deletion from the entire Python process. The program writes no prompt history to disk.

The default stream calls the compiled ZMath layers on the CPU. A trusted external batching function can supply the same operation for a long, newly supplied suffix. It may only append rows. If the backend reports an execution failure, the stream disables it and recomputes every affected row with the CPU. A cancellation propagates and clears this session.

Run `python check_stream.py build/mind.dll` with assertions enabled to compare changed, shortened, repeated and full-context prompts against new sessions, including byte comparisons of keys, values and logits, invalid requests, interruption, thread boundaries, reset and fallback.

## Earlier release measurements

Install NumPy in your test environment. Use a new build directory and pass only your own freshly compiled library to the validator. Leave Python assertions enabled.

```sh
python -c "from pathlib import Path; import mind; d=Path('build'); d.mkdir(); print(mind.build(d))"
python validate.py build/mind.dll --pairs 8
```

Use `build/mind.so` on Linux or `build/mind.dylib` on macOS. The validator compares all 5,623,808 unpacked weights in 77 tensors with a separate NumPy unpacker and the bundled lookup table. A double-precision reference recomputes the causal prefix. On the test PC, all 30 next-token choices agreed. The largest absolute difference across 48,000 logits was 0.00000116. The cached four-lane and single-lane outputs matched byte for byte.

### Eight input tokens, scores after each token

| Computation | Median elapsed time |
| --- | ---: |
| Four lanes, rebuilding every prefix | 1,292 ms |
| One lane, retaining keys and values | 531 ms |
| Four lanes, retaining keys and values | 309 ms |

[All eight trials and token IDs](cpu-results.json) came from one Windows x64 PC with an Intel Core i5-6400 under variable desktop load. Each trial used the same IDs and compared every score byte. The mode order reversed on alternating trials after one untimed warm-up set. Timing includes session allocation, decoding and copying the scores. It excludes compilation, checkpoint loading, tokenization and validation. The four-lane cached version finished ahead of the single-lane cached version in all eight trials. These are internal comparisons of this CPU implementation. They do not measure GPU performance, SpectraMind Q inference or other runtimes.

## Earlier two-unit implementation

`python mind.py "ZChip is" --tokens 12 --chips auto` is the default. On hosts with at least two available CPUs, auto mode tries the same 256-to-1,024 projection locally on both paths. It selects two units only when the results match byte for byte and at least two of three timed pairs save more than 10% after warm-up. The choice lasts one invocation. No configuration is saved. Selection adds work at startup and may cost more than it saves on a very short prompt. Use `--chips 1` or `--chips 2` to fix the count.

In that build, each execution unit had an input queue, a completion queue and 256 private scratch values per native call. The controller broadcasts a read-only activation and weight array. The units own disjoint blocks of output rows. Neither writes the other’s partial sums. A completion barrier drains both results, including failures, before the next layer can read them. Two independent requests use separate attention storage. The model is a functional CPU implementation. Queue lengths, bytes and row ownership are explicit. The host CPU supplies timing, memory and arithmetic. This is not a cycle-accurate semiconductor design.

The [ZMath layout](../../zmath/spiral.zm) simulates one-qubit rotations when building the schedule. The phase program places each row group in one of four banks. Opposite arms go to different units. See the [derivation and controls](../results/spiral-layout.md). Use `--layout halves`, `stripes`, `spiral` or `mirror` with two units to select an assignment.

The optional `--interference` command evaluates the same dot product by simulating the branch energies of a Hadamard on an auxiliary qubit. For real rows x and w the two amplitude vectors after mixing are proportional to x+w and x−w. The dot product equals (‖x+w‖²−‖x−w‖²)/4. This is a direct, noiseless calculation with no sampled measurements. The common normalization cancels, including when either row is zero. Subtraction may lose precision and this method costs more arithmetic. It stays opt-in.

### Reproduce the paired experiment

To reproduce the original implementation, use the baseline source that accompanies the archived timings. After building that library, run `python check_units.py build/mind.dll --rounds 14`. Each round rotates the seven schedules and reverses order in the second cycle. One warm-up cycle is excluded. The device threads are reused. The eight score vectors must agree bit for bit across unit counts for the same arithmetic mode. [Raw measurements](pair-results.json) from the same Windows CPU include every trial, with variable background load. The independent-request comparison times two eight-token sequences, the original and its reversal.

| Work | One unit | Two units | Paired wins for two |
| --- | ---: | ---: | ---: |
| One sequence, four-lane arithmetic | 471 ms | 271 ms | 14/14 |
| One sequence, simulated interference | 640 ms | 358 ms | 14/14 |
| Two independent sequences, ordinary arithmetic | 1,076 ms | 548 ms | 14/14 |

Two units shared the same host CPU. The ordinary path used the same activation four times per load. The interference calculation produced the same 12,800 scores on this particular input. No result here implies a general quantum or hardware advantage.

### Full context and precision

`python validate.py build/mind.dll --full` compares a fixed 256-token prefix with NumPy. In [409,600 scores](full-results.json), splitting ordinary projections between two units changed zero bytes. The simulated interference expression changed 74,172 values by at most 0.000000954. All 256 winning tokens matched the reference in each mode. This is why the standard route keeps the original accumulation order.
