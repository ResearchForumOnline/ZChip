# Creating verified ZIPs

## Optional batch memory reuse

The archive window, Quiet ZIPs and standard command line keep the previous memory policy. For two to eight files, try the optional reuse mode when other work on the machine can wait. Here is an example in the portable folder.

```powershell
& ".\ZChip Auto.exe" archive -reuse -stats -- ".\Notes.txt" ".\Data.csv"
```

Reuse can reduce cumulative allocations. It can also increase peak memory and slow other applications. Leave it off during calls, games or other work sensitive to pauses. The `-reuse` and `-low-memory` options cannot be combined. One file alone does not benefit from queue reuse.

The ZMath controller permits reuse when at least 768 MiB of system memory is available. It drops the reserve if memory becomes low or unreadable between files. The `-stats` report includes `ReuseEnabled` when reuse is enabled for that file. A missing field means the usual policy is in effect.

The queue can retain up to two compressors and two pairs of buffers, each individual buffer limited to 2 MiB. The verifier may borrow the input buffers only after all writers finish. Every ZIP gets a fresh entry, checksum and full readback. Closing the queue releases these references.

## Writing and verifying archives

When a block is unlikely to compress, the Windows x64 writer can reuse its in-memory copy after updating the checksum. The ZMath controller reserves room for the stored DEFLATE headers. The writer fills those slots from the end of the block towards the beginning, so it can safely read the remaining data. This reduces peak memory on some already-compressed files. ZIP verification still checks the full entry and its CRC. The input file is opened for reading only.

Windows x64 can use ZChip Auto as a foreground ZIP creator. The existing monitor, guide, model recovery and sign-in controls are separate. Opening the archive tool directly does not start the monitor or enable sign-in.

1. Right-click ZChip in the notification area and select **Create verified ZIPs**. Alternatively run the executable with the `archive` command.
2. Choose or drop up to eight ordinary local files. **Add files** accepts a further selection. A drop only adds files to the list.
3. Choose **Create ZIPs**. The queue processes the files in order. Existing ZIP inputs are packed like any other file. No archive is extracted.
4. Select a completed row for the full destination and worker history. **New batch**, **Clear** and removing a row only affect the list.

For a file named `Notes.txt`, the first available output is `Notes.txt - ZChip.zip`. If that exists, the engine tries numbered names. A partial archive is written to the destination folder and checked before a no-replace commit. Staging requires write access and disk space. Keep the original available until the queue finishes. ZIP verification covers the written archive's uncompressed length, structure and CRC. It is not encryption, a signature or a second backup.

A failed file stops the queue. Earlier verified archives remain. Correct the problem and retry the unsaved rows. After an interrupted status stream, inspect the output directory before retrying. The app refuses a normal window close during compression. It does not alter other programs or power settings.

Shortcuts, links, junctions, folders, network shares and alternate data streams are unsupported. Use an ordinary local folder for both input and output. Choosing a single GGUF by dropping it directly on the main executable retains the existing model workflow. Drop it into the archive window when you intend to compress it.

## Automatic scheduling

The worker limit controls how many software workers can take new blocks. In-flight blocks may finish after it changes. The monitor shows the most recent limit, signal and reason. First assignments and signal-only updates do not increment the change count. With a fixed cap of four a three-block input can use three. Short jobs can use just one.

- **Automatic** uses the ZMath admission and capacity policies. Until two Windows readings establish CPU load, even a short job starts with at most two workers. If the job lasts long enough, the worker limit can rise as capacity becomes available. Later short files can use a recent valid reading. Windows supplies aggregate elapsed, processor and memory readings. The engine subtracts its own CPU use. It never samples keystrokes, window titles or other processes.
- The standard sampling interval is 55 ms. An eligible four-core configuration uses 110 ms to reduce timing noise. The engine requires three stable capacity readings in the standard case or two longer readings on the four-core path. An unreadable or restricted topology never enables six.
- The comparison requires at least 128 one-MiB jobs, at least 96 blocks left when it starts, at least 1,536 MiB of available RAM and sustained headroom. It takes three adjacent 24-block windows in the order four, six and four. The extra two workers do real work in that trial. Seeing a peak of six alone does not mean six won.
- Keeping six requires at least a 10% throughput gain over **both** four-worker windows, no more than 8% extra CPU time and a bounded maximum interval between completed blocks. Incomplete, too-short or dissimilar samples cannot win. Loss of capacity ends the trial or retention. Different parts of a file can differ in complexity, so the result applies to this job and is never stored as a device-wide preference.
- **2 workers** and **4 workers** are fixed upper limits. There is no fixed-six command. **Low memory** uses the streaming Go read-back path. This affects verification, not the compression limit.

The native verifier is used only on newly produced ZIPs. The desktop and monitor share one executable. An optional companion `zchip-readback.dll` beside it is checked against its pinned digest before loading. If it is missing, the complete streaming Go check still runs. A library that fails validation stops native verification. Restore the matching files or select **Low memory**.

With the pinned Windows library and sufficient memory, ZMath chooses a verification reader. When the combined buffers exceed 8 MiB, entries stored at 1% or less or 85% or more of their original length use incremental verification. Middle ratios can use the faster one-shot reader up to the existing limits of 32 MiB per buffer and 48 MiB combined. Larger entries stream. Entries below 1 MiB use the Go reader. Each route verifies the full stream, length and CRC before the ZIP becomes visible.

## Commands

```powershell
.\zchip-auto-windows-amd64.exe archive
.\zchip-auto-windows-amd64.exe archive .\notes.txt ".\scene 01.blend"
.\zchip-auto-windows-amd64.exe archive -workers 2 -low-memory -o .\Output .\data.bin
.\zchip-auto-windows-amd64.exe archive -stats .\large-file.bin
```

Options precede the filenames. The output directory must already exist. `-events` writes progress as JSON after the prefix `ZCHIP `. The CLI includes local file paths in these messages. Treat any saved log as private.

**Ctrl+O** opens the picker. **Ctrl+Enter** starts pending rows. **Tab**, **Shift+Tab** and arrow keys move focus. **Enter** and **Space** activate a control. **Delete** removes a focused row. **F1** opens help.

## Verification for developers

`go -C zchip-auto test ./internal/...` exercises ZIP boundaries, malformed updates, cancellation, no-replace outputs, scheduling and the desktop event reducer. One test injects CPU/time readings into a real six-worker compression pool and checks the resulting ZIP. Its timings are synthetic.

For an integration check pass `archive -self-check` and an existing empty local folder. The command creates two sample files, runs the hidden archive window against this executable, reads back both ZIPs with Go's standard library and compares every byte. Success leaves a report named `check.txt` and exits with code zero. The check rejects nonempty folders and does not remove the evidence. The sample files are small enough that this check does not demonstrate six-worker throughput.

## Quiet ZIPs on Windows

Extract the whole portable ZIP to a writable local folder. For a long archive job during a call, drag one to eight local files onto **Quiet ZIPs.cmd**. It creates a **ZChip archives** folder beside the command. Each input gets a separate verified ZIP. Keep the command beside **ZChip Auto.exe**. ZIPs are unencrypted, so choose a private destination for personal files.

Quiet ZIPs starts its own archive process at Windows below-normal priority. It leaves your other applications, power plan and startup settings alone. The tradeoff is time. When the computer stays busy, the ZIP may finish much later. Use the ordinary archive window when finishing the ZIP first matters more. The application never skips verification to gain speed.
