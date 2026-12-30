# ZChip Auto

Auto checks the local copy of ZChip Mind and can restore it from the copy inside the app. The monitor, integrity checks and guide run on your computer, with no account or telemetry.

**Automatic recovery on Windows.** With the default profile, [supported models](../zchip-code/GGUF.md) in Downloads, TalkToAi Code and Ollama can be protected without setup. The first full check must match a known SHA-256. Auto then saves a small, private recovery record. It checks for changes every five minutes and verifies unchanged files weekly. Work waits for idle time, AC power and lower CPU load. Recent disk retries defer checks.

**Fit 3** is a fine-tuned version of the [SpectraMind-Q language model](https://huggingface.co/shafire/SpectraMind-Q-ZChip-GGUF). Its large GGUF download is optional. Auto runs without it.

## Verified ZIPs on Windows x64

The window and Quiet ZIPs keep the usual memory policy. For a command-line batch, run `archive -reuse -stats FILE1 FILE2` to try reusing buffers. Each ZIP is verified separately. Peak memory may rise and other work may slow down. See [when to use this option](ARCHIVES.md).

Right-click ZChip in the tray and select **Create verified ZIPs**, or run the executable with the `archive` command. Automatic chooses a worker limit for each file and can run a bounded 4/6/4 comparison during long jobs. See the [ZIP guide](ARCHIVES.md) for controls, safety checks and command-line use.

## Start on Windows

If you already have ZChip Auto, choose **Quit ZChip** in the tray before running the installer. The **Off** switch leaves the monitor running.

- **Install for this user.** Run [ZChip-Auto-Setup-x64.exe](https://github.com/ResearchForumOnline/ZChip/releases/download/v0.3.9/ZChip-Auto-Setup-x64.exe). Setup has no settings to fill in. Auto starts at sign-in. Removing it through **Settings → Apps → Installed apps** keeps your data.
- **Portable with native verification.** Extract [ZChip-Auto-Portable-x64.zip](https://github.com/ResearchForumOnline/ZChip/releases/download/v0.3.9/ZChip-Auto-Portable-x64.zip) into a fresh folder and launch **ZChip Auto.exe**. Keep the included DLL beside it.
- **Run a single-file copy.** Double-click [zchip-auto-windows-amd64.exe](https://github.com/ResearchForumOnline/ZChip/releases/download/v0.3.9/zchip-auto-windows-amd64.exe). Starting at sign-in is optional. Use `autostart enable`, `autostart disable` or `autostart status` with the executable.

Closing the browser leaves Auto in the tray. The **Off** switch stops background checks and routing. Select **Quit ZChip** from the tray to exit.

In this source build, the Windows startup commands check whether the sign-in entry belongs to the current executable. If another copy owns the entry, use that copy to disable its startup before enabling the new one.

On Linux x64, download [Auto](https://github.com/ResearchForumOnline/ZChip/releases/download/v0.3.9/zchip-auto-linux-amd64), run `chmod +x zchip-auto-linux-amd64` followed by `./zchip-auto-linux-amd64 run`, then open <http://127.0.0.1:38114/>.

On Linux, the startup commands in this source build use one managed launcher. New registrations use the systemd user manager when available, with XDG as a fallback. If a previous release created both entries, `autostart enable` confirms the systemd entry before removing the matching duplicate. Modified entries are left alone.

## Run the command line on macOS

From a source checkout with Go 1.23 or newer, run the following in Terminal.

```sh
cd zchip-auto
CGO_ENABLED=0 go build -trimpath -o ./zchip-auto .
./zchip-auto self-test
./zchip-auto run
```

Open <http://127.0.0.1:38114/> on the same Mac. Leave Terminal open and press Ctrl+C there to stop the monitor. The macOS build runs in the foreground. It has no native tray, automatic sign-in registration, automatic model discovery or power and CPU load monitoring. Use `./zchip-auto model FILE.gguf` for an explicit [supported model operation](../zchip-code/GGUF.md). A signed Mac app and installer are unavailable.

## Use the monitor

### Portable TalkToAi profiles on Windows (0.3.1)

Set `TALKTOAI_CODE_HOME` in the process that starts Auto to include a portable TalkToAi profile in its normal model checks. Use the absolute local folder containing `config.json`. Auto also checks the usual desktop and Store profiles. An already running monitor keeps its original environment.

For a read-only check of just the portable profile, run the following in PowerShell, adjusting the profile location to match your installation.

```powershell
$env:TALKTOAI_CODE_HOME = 'F:\Preview\Profile\TalkToAiCode'
.\zchip-auto-windows-amd64.exe talk-models
.\zchip-auto-windows-amd64.exe talk-models --json
```

The command compares local file sizes with the expected sizes for supported Fit 3 and Muse Q releases. A short file may still be downloading. A larger file may belong to a different release. A matching size alone cannot establish integrity.

Auto checks the profile’s `models` folder and uses only the `model_download_root` and `qwen4_model_root` settings from `config.json`. It checks specific repository and revision layouts. It skips linked paths, network locations and unrelated folders. The command does not start a service, read model contents, verify checksums or create recovery files.

JSON output includes the model basename, `bytes`, `expected_bytes` and `size_status` (`short`, `oversized`, `size_match` or `unknown`). Folder paths and settings stay private. Two separate copies can have the same name. `complete` indicates whether the profile could be inspected, and `contents_verified` is always false. Exit code 0 means discovery finished, even with no matches or mismatched sizes. Exit code 1 means incomplete discovery or an output error. Exit code 2 means invalid arguments.

### Monitor controls

On Windows, **Check models** waits for the first CPU reading. If the PC is on battery, connect AC power. After CPU usage exceeds 70%, wait for two readings at or below 70%. A missing reading pauses checks and does not count toward resuming. Manual requests bypass inactivity and saved results. The same power, disk and load checks still apply. Manual checks have priority over queued automatic checks. While an automatic check is running, the monitor pauses at progress updates if you resume using the PC or the CPU becomes busy. You may see a longer completion time.

The [ZMath scheduling program](../zmath/background.zm) is built into Auto. No separate compiler is needed. Run the downloaded executable with the `self-test` option to check the CPU and model decisions on sample data. This test does not inspect your models.

- **Model recovery** shows progress and any reason a check was deferred. Recoverable damage creates a separate verified copy. Review its location before using it. **Off** stops background work.
- **Check now** compares the entire managed file with its embedded original, including the header, scales and 5,623,808 weights. The first successful check validates every packed word. Later checks can reuse those results only after reading the current file and matching every byte against the SHA-256-verified embedded copy. A repair keeps the previous file as a sibling `.bak-*` backup. Auto leaves custom weight files untouched.
- **Ask ZChip Mind** explains the current session using local topic matching and prepared answers. Questions cannot change settings. Topic buttons also work when the model is unavailable. Open **Exact counts** for ten readings, including words checked, damaged, recovered in memory and rejected. Repeated scans count again. File restorations are separate. The guide cannot look up a named file or another PC.
- **Run benchmarks** measures specific CPU tasks on this machine. The five research certificates describe other test environments. They do not predict a PC-wide speed increase.

Data normally lives in `%LOCALAPPDATA%\ZChip` on Windows and `$XDG_DATA_HOME/zchip` or `~/.local/share/zchip` on Linux. Set `ZCHIP_DATA_DIR` to choose another directory.

## Raw V14 files

Use `vault scan FILE WORDS` for a read-only check. **`vault scrub FILE WORDS` can rewrite the file.** Both require the exact word count of a raw, LSB-first packed V14 stream with zero padding. Keep GGUF, ZCMIND14 and ordinary documents out of these commands. Scrub skips a rewrite if any word is rejected and saves a backup on successful repair. Recovery assumes at most two changed bits per word. A valid word substituted for another requires a separate trusted reference.

[Checksums](../release/manifests/v0.3.9-sha256.txt) · [Privacy](https://researchforumonline.github.io/ZChip/privacy.html) · [Licence](../LICENSING.md)
