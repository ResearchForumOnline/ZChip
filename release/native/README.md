# Windows x64 ZIP verification

The optional `zchip-readback.dll` in the Windows installer and portable ZIP contains the C wrappers here, libdeflate and zlib 1.3.1. The distribution includes the applicable notices in [NOTICE.txt](../NOTICE.txt). The Go compressor uses github.com/klauspost/compress v1.18.2, pinned in the Auto module's go.mod and go.sum.

The accepted DLL SHA-256 is `253fd7eb536c113fe8a8c61d9d39c65f39d7ee6fce53d9ef15a9e990d9e941ac`. Recover that exact binary from the portable ZIP. Independent rebuilds can differ. Review new toolchains and revalidate the native read-back tests before updating the pin.

The app opens a regular file beside its own executable, holds it without write or delete sharing, checks its SHA-256 and loads that absolute path. Native code handles read-back only for a new archive immediately after the writer closes it. It never decodes imported ZIPs. `check_stream.c` bounds the whole-entry check. `incremental.c` uses an incremental raw DEFLATE reader for larger entries. The Go archive reader still validates the full uncompressed size and CRC before publishing the archive.

A single EXE without this DLL uses streaming Go verification. A mismatched DLL fails validation. `archive -low-memory FILE` explicitly selects the Go reader.

## Controller sources

[controller.zm](../../zchip-auto/internal/archive/controller.zm) supplies the V14 admission, sampling, throughput and queue memory checks. ZMath Code 0.1.17 emitted the integer host. [phase.zm](../../zchip-auto/internal/archive/phase.zm) and [radial.zm](../../zchip-auto/internal/archive/radial.zm) generate the four-arm sample tables. The software simulation runs on a CPU. No QPU or driver is required.

Run `python release/native/check_controller.py PATH_TO_ZMATH` with the Go formatter and ZMath Code 0.1.17 available. The check runs in temporary storage. It compares the emitted host after adjusting the package and Windows target, validates both sample tables and checks every signal word against the V14 vocabulary.
