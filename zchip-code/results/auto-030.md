# Windows Auto 0.3.0 recovery test

27 December 2026 · Shafaet Brady Hussain · TalkToAI

**Both Windows trials recovered all 5,629,109,120 bytes from a damaged Qwen3.5 9B copy.** Auto needed a previously verified original and a 46,788,880-byte local recovery record, about 0.83% of the model size. The copy it read remained damaged and 13 bytes short. The new file matched the release SHA-256 in each trial.

## What the timer covered

| Operation | First run (s) | Repeat (s) |
|---|---:|---:|
| Verify a complete model and prepare its recovery record | 23.632 | 28.047 |
| Recognise unchanged file metadata from a saved receipt | 0.130 | 0.135 |
| Force a complete check of the healthy file and record | 28.614 | 26.507 |
| Assess damage, reconstruct and read back a separate verified copy | 115.734 | 89.623 |

Each row times one call through the Windows model watcher. The receipt row skips reading the model. An extra independent read of the recovered file followed the timed repair. The trials ran on one Windows PC with four Go execution threads available. Other jobs and filesystem caches were left alone. Both trials used the same damage pattern. Timings describe these trials only.

**The speed comparison is separate.** In [four earlier alternating pairs](gguf-overlap.md), overlapping full-file hashing and block checks cut the median time for a healthy check of this model from 37.781 to 21.539 seconds. No baseline repair of this 5.63 GB file was timed here. Neither experiment measures tokens per second or general computer performance.

## Reproduction

The [Windows test](../../zchip-auto/large_model_windows_test.go) takes an explicitly supplied read-only reference. Its SHA-256 must be `02d45dc1cf451ba2475ac33b301c2dd8f985abe4c182ce04a1f2f5bf0260278d`. Use healthy local storage with enough free space in the test temporary directory for two copies, a recovery record and at least 5 GiB extra. Use Windows, Go 1.27.x and a complete checkout. From the repository root, substitute the absolute path to your own verified reference.

~~~powershell
$env:ZCHIP_TEST_QWEN_COPY = '<absolute path to the verified copy>'
$env:GOMAXPROCS = '4'
go -C zchip-auto test -count=1 -run '^TestRealQwenManagedLarge$' -timeout 25m -v .
~~~

The test uses a fresh, private Ollama-style folder. It forces the idle and power conditions to be eligible and retains the production disk, path, space and hash checks. It changes one bit at each offset 0, 65,550, 1,073,741,861 and 4,294,967,337 and removes the final 13 bytes. This covers five blocks in distinct recovery lanes or groups. The first trial used a local harness. The published repeat adds an explicit input path, free-space preflight and an assertion on the damaged-block count. The desktop app has no test path setting.

The [smaller Windows tests](../../zchip-auto/model_recovery_windows_test.go) run without a large model. They check byte preservation, corrupt records, untrusted or incomplete downloads, same-lane faults, a conflicting output, a weekly check, low space, disk deferral, battery, load and cancellation during staging. A damaged first download or an unrecoverable pattern still needs another trusted copy.

## What was installed

- Both the standalone installer and the Store candidate use x64 Auto executable SHA-256 `bf9d8ecbe2cabf9e12e89b01c5184cb00a932d7906c8d751a4746f6e217bc1c5`.
- Desktop testing included a 0.2.1 upgrade, refusal to replace an open file, preserved startup and shortcuts, removal with an unrelated file present, two isolated profiles and 44 built-in checks.
- The unsigned MSIX 1.3.0.0 had SHA-256 `706c47f75a9997c8a3cbda8cb406bdd4c71a53666494247ec22efaf2f39894a1`. The SDK checks covered 21 payload files, 299 uncompressed blocks, 15 indexed icons and 44 built-in checks.
- [99 checks on a disposable Windows runner](https://github.com/ResearchForumOnline/ZChip/actions/runs/52160191554) passed with a temporarily signed test copy. This covered installed startup registration, discovery and refusal of an incomplete model, an unrelated file, control origins, pause across restart, byte-exact restoration and backup of the built-in guide and uninstallation. The 5.63 GB tests above exercised the watcher separately. Store signing and a real Windows sign-in are outside the installed test.
