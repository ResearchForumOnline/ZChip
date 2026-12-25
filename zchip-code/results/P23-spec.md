# P23 · End-to-end executable comparison

Recorded 25 December 2026 before running the comparison.

Use the 19,230,208-byte Windows x64 Auto handover build (version 0.1.0-dev, SHA-256 0583243966a7c264eb6a38391b92174dd9ae6596410c7f674177a8db2994545c) and the new 0.2.0 Windows x64 executable. Both run the same command, `vault scrub FILE 5623808`. Use only disposable files. The input concatenates the 77 byte-aligned, uniform V14 tensor payloads in the original ZChip Mind file without the header and row scales. Do not call this whole-model integrity verification.

The primary endpoint is median process wall time for a clean file. The secondary endpoint is median time to repair a copy with two low bits flipped every 1,000 words, starting at index 0. Warm up each build once on each condition, then measure 15 paired repetitions, alternating which build runs first. Include launch, I/O and process exit. Exclude preparation of the input and independent checking after exit. Use the same temporary drive and paths of equivalent length. Record every measurement. Reject the comparison if either process reports incorrect word counts, returns a failure, or leaves different bytes from the clean reference. Check any backup against the original damaged file. Report backup counts separately. The new build must retain a verified backup on every successful repair.

Also test malformed fixtures with the same command outside timing. A clean file with an extra byte and a truncated file must both remain unchanged in 0.2.0. A mixed file with recoverable errors plus a three-bit error must be rejected without changes. Include an all-valid six-bit substitution control. Word validation alone cannot distinguish two legal codewords. The managed model's whole-file comparison handles that case separately.

One PC, Windows, warm file cache and ordinary background activity. No claims about other computers, devices or model architectures. The two builds can differ in compiler and runtime, so use the within-build P21 and P22 tests to study the kernel in isolation.

## Recorded follow-up after the initial comparison

The first candidate lost the secondary repair endpoint (218.51 ms versus 127.05 ms), while the primary clean median improved (55.73 ms versus 92.86 ms). All samples are kept in P23-first.json. For the follow-up use the identical protocol with an optimized backup on Windows. Preserve the original data via an exclusive, verified link where supported and where there are no existing additional names. If unsupported, write a separate verified backup. Verify that modifying an existing alias cannot change the backup. Retain every outcome including losses. This optimization is informed by the first comparison.

## Final build verification

The link variant also lost repair time (213.82 ms versus 184.12 ms) and won clean time. See P23-link.json. A small temporary I/O diagnostic showed large variation in the time to flush dirty pages. The release will retain a synchronous flush and byte verification, reading back the staged file through its existing handle. We will repeat the protocol on the release build and keep any losses. We will make no blanket claim about disk repair.
