# Recover a local GGUF download

A missing piece of a large model can otherwise mean downloading the entire file again. ZChip can reconstruct some patterns of damage offline if it had a good copy to start with. The recovery record holds a small amount of parity data and a checksum for each block. Keep it **private**, like the model.

## Automatic recovery in Windows Auto 0.3.0

Launch Auto once. No account, model selection or folder setup is needed. The default Windows profile checks for the 16 published Fit 3 and Muse Q filenames in Downloads and the supported TalkToAi Code model folders. It also recognises two Qwen3.5 blobs in Ollama, the 9B model and its vision projector. An exact name selects a reference. Every initial record requires a matching whole-file SHA-256.

- **Schedule.** Auto looks for changes every five minutes. It waits for a minute without input, a stable file, AC power and lighter CPU use. Unchanged files normally get a full check every seven days. A same-size change with a preserved timestamp can wait until then. Use **Check models** to request a full pass now. **Off** cancels work.
- **Storage.** A private `.zcr` record is kept beside each supported GGUF. The records and copies for Ollama are stored in `ZChip Recovery` beside the blobs directory. Auto checks for space for the proposed write plus 5 GiB. It postpones work when Windows logged a disk retry on that physical disk within 24 hours or safe access cannot be verified. Network paths, reparse points and hard-linked files are excluded.
- **Recovery.** If later damage is repairable, Auto writes a separate `.recovered.gguf` file, reads the staged copy back and verifies the complete SHA-256 before publishing it. The monitor gives the path. The input and any existing output remain untouched. No running application is redirected. If two faults share a parity lane, or the original is already damaged before protection, use an independent backup or download a fresh copy.
- **Other profiles.** Custom assistant or data folders and portable-mode configurations disable automatic model discovery. On Linux or for an individual GGUF elsewhere, use the model command below. Server and Code commands here refer to the source build.

[See the Windows recovery test](results/auto-030.md) and [the controlled timing comparison](results/gguf-overlap.md).

**[Try a repair without installing anything](https://researchforumonline.github.io/ZChip/recovery.html)**. The browser uses one generated 32 MiB tensor. The [Go command-line receipt](results/browser-fixture.json) records the expected model, record and damaged-file digests. To repeat the comparison, run `node research/browser_replay.cjs` with Node 22+ from `zchip-code`. The [Python driver](research/browser_fixture.py) regenerates the command-line evidence.

## One file, no settings

1. Finish downloading a model from [SpectraMind-Q ZChip Fit 3](https://huggingface.co/shafire/SpectraMind-Q-ZChip-GGUF/tree/main) or [Muse Q ZChip Glimmer](https://huggingface.co/shafire/Muse-Q-ZChip-Glimmer-1.5-30B-GGUF/tree/main). Keep the original filename. Use a private, writable folder.
2. On Windows, drop one file onto the new **zchip-auto.exe**. For a terminal, use `zchip-auto model "FILE.gguf"` or `zchip-server model "FILE.gguf"`. Replace FILE.gguf with the actual path. This is a single offline operation. It does not start a service.
3. On the first pass, ZChip recognises the name and checks every byte against the published SHA-256. A file with the right name and the wrong content fails. A successful first pass writes `FILE.gguf.zcr` beside it.
4. Repeat the action whenever you want to verify the model. If damage is recoverable, look for `FILE.gguf.recovered.gguf`. The original stays untouched. Point the application at the verified replacement after you review it.

The [catalogue](gguf/catalog.go) contains 16 specific release hashes. An offline test compares each entry with [two pinned public snapshots](gguf/testdata/releases.json) from [Fit 3](https://huggingface.co/shafire/SpectraMind-Q-ZChip-GGUF/tree/e7fc62fb506fb1512d5bddb2b1f119627c154efb) and [Muse](https://huggingface.co/shafire/Muse-Q-ZChip-Glimmer-1.5-30B-GGUF/tree/a647c545d933daa9700bdaed9a8e4bf3c00dc68b). A renamed file, new revision or another model needs an explicit trusted hash with Code. No account, network access, folder indexing or system setting changes are involved. Windows Auto also checks its own local assistant independently.

**Server contract.** Standard output carries a JSON report on a completed scan. Exit 0 means protected or healthy. Exit 3 means a verified copy is available and the input still has damage. Exit 1 indicates failure or an unrecoverable pattern. Exit 2 indicates incorrect argument count. Check the exit code and `Status` before consuming `Output`. A file error can leave stdout empty. No running process is redirected.

## Build just the edition you want

Use a complete checkout and Go 1.23 or later. Run from the repository root. Auto and Server import the same implementation via local Go module replacements. The Code subdirectory must remain in the checkout while building. Each resulting program runs independently.

~~~sh
go build -C zchip-auto -trimpath -o ../zchip-auto-local .
go build -C zchip-server -trimpath -o ../zchip-server-local .
go build -C zchip-code -trimpath -o ../zchip-code-local .
~~~

On Windows use names ending in `.exe`, for example `go build -C zchip-auto -trimpath -o ../zchip-auto.exe .`.

## Other models and separate storage

Use a digest supplied by a trusted distributor. Replace HEX with 64 hexadecimal digits. Put options before the input path.

~~~sh
zchip-code gguf auto -sha256 HEX "file.gguf"
zchip-code gguf protect -sha256 HEX -recovery "safe/file.zcr" "file.gguf"
zchip-code gguf check -sha256 HEX -recovery "safe/file.zcr" "file.gguf"
zchip-code gguf repair -sha256 HEX -recovery "safe/file.zcr" -out "new.gguf" "file.gguf"
~~~

These are examples of two workflows. The first uses an adjacent record and automatic output. The remaining three use a separate record. Create the destination directories first. The explicit repair path can be on another volume. Auto needs a trusted hash unless the original filename is in the catalogue. Only `protect` accepts `-trust-local` in place of a hash. That establishes the bytes you have as the reference and cannot identify pre-existing damage.

Use `-json` to get machine-readable results, `-progress` for per-pass byte counts on stderr and Ctrl+C to request cancellation. `-stop-on-eof` is for controlling parents with piped stdin. Either a byte or EOF requests a stop. Code exits 1 for a damaged `check` even when repair is possible. A successful Code repair exits 0. `SHA256` refers to the healthy model, `ActualSHA256` to the input scanned. Counts include every damaged block, while `Offsets` lists at most the first 32 in bytes.

## Automatic verification

When a repair is requested, [ZMath Code](../zmath/model_io.zm) calculates the group sizes and how many corrections fit in the 1 MiB budget. Auto, Server and Code can retain up to 16 verified blocks from the read-only pass. After the recovery record and input have passed their checks, the app copies the source into a fresh file and applies those corrections. Larger recoverable cases use streamed reconstruction. Both paths check the complete staged copy against the expected SHA-256 and recheck the source and record before making the output available. No additional output file is opened for a healthy or unrecoverable source.

For an input of at least 32 MiB on a runtime with at least two logical CPUs, one optional worker computes the whole-file digest alongside the block checks. Concurrent scans continue serially if the worker is already busy. Both paths keep the same file format and verification requirements. See the [real and synthetic file comparisons](results/gguf-overlap.md), including a single-CPU control.

## Storage and failure modes

- Enrolment checks the little-endian GGUF v2 or v3 header and a 24-byte to 4 TiB size bound. It checks bytes, without evaluating tensors or assessing model safety.
- A healthy check reads the full model and record. A repair rereads the input, writes one complete new file and reads it back against the original digest. Allow space for the full output. Windows, macOS and Linux builds check available space before staging. Free space can still change during a write.
- Output begins in a private, temporary file in the destination directory. The final link requires a filesystem supporting hard links. Existing destinations are never overwritten. A forced termination or power loss may leave a `.zchip-partial-*` file. Do not load partial files.
- Byte substitutions and some missing tails are supported. The engine refuses extra bytes, more than 8 MiB missing from the end, invalid records, unreadable I/O, or conflicting damage in a parity lane. A smaller missing tail can still exceed a lane's capacity. Insertions and deletions that shift later data are outside the design.
- Keep a separate backup. A bad drive can lose both files together. A record cannot authenticate a publisher. A checksum is only as trustworthy as its source. Use a private directory with stable storage, no concurrent writers and no file synchronisation during a trial.

## What the recovery file holds

The `ZCGGUF01` record starts with the eight-byte identifier and an unsigned little-endian 64-bit model size. Split the original into consecutive 65,536-byte blocks. For N blocks, use G = ⌈N / 16,384⌉ groups of up to ⌈N / G⌉ blocks. For a group with n blocks, assign local block j to lane j mod L, where L = ⌈n / 128⌉. The record stores n SHA-256 values in block order followed by L full XOR parity blocks in lane order. A short final block is zero-padded only for parity. Two trailing SHA-256 values cover the original model and all prior bytes of the record respectively.

One damaged block per lane can be reconstructed by XOR with all the other members. Reconstructed bytes must match the stored block digest. Each group uses at most 8 MiB of parity buffers. This is ordinary interleaved parity. No GGUF tensor, inference code, V14 value or quantisation scale is rewritten in place.

## Evidence

- [Real-file trials and exact checksums](results/gguf-recovery.md)
- [Matched-cost coverage and failure cases](results/gguf-coverage.md)
- [Experimental placement study with ZMath](results/gguf-strides.md)
- [Equal-storage comparison with two-parity recovery](results/gguf-paired.md)
- [Synthetic fault matrix](results/gguf-fault-matrix.json) and [independent replay](research/gguf_replay.py)

For a small local test, from `zchip-code`, use Python 3.11+ and a private scratch directory. Input and output names below refer to the builds above. Add `.exe` on Windows.

~~~sh
python research/gguf_replay.py --cli ../zchip-code-local --scratch ./scratch
python research/gguf_fault_matrix.py --cli ../zchip-code-local --scratch ./scratch
python research/gguf_coverage.py --check
python research/gguf_strides.py --check
~~~
