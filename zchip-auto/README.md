# ZChip Auto

Auto checks the local copy of ZChip Mind and can restore it from the copy inside the app. The monitor, integrity checks and guide run on your computer, with no account or telemetry.

**Automatic recovery on Windows.** With the default profile, [supported models](../zchip-code/GGUF.md) in Downloads, TalkToAi Code and Ollama can be protected without setup. The first full check must match a known SHA-256. Auto then saves a small, private recovery record. It checks for changes every five minutes and verifies unchanged files weekly. Work waits for idle time, AC power and lower CPU load. Recent disk retries defer checks.

**Fit 3** is a fine-tuned version of the [SpectraMind-Q language model](https://huggingface.co/shafire/SpectraMind-Q-ZChip-GGUF). Its large GGUF download is optional. Auto runs without it.

## Start on Windows

If you already have ZChip Auto, choose **Quit ZChip** in the tray before running the installer. The **Off** switch leaves the monitor running.

- **Install for this user.** Run [ZChip-Auto-Setup-x64.exe](https://github.com/ResearchForumOnline/ZChip/releases/download/v0.3.0/ZChip-Auto-Setup-x64.exe). Setup has no settings to fill in. Auto starts at sign-in. Removing it through **Settings → Apps → Installed apps** keeps your data.
- **Run a portable copy.** Double-click [zchip-auto-windows-amd64.exe](https://github.com/ResearchForumOnline/ZChip/releases/download/v0.3.0/zchip-auto-windows-amd64.exe). Starting at sign-in is optional. Use `autostart enable`, `autostart disable` or `autostart status` with the executable.

Closing the browser leaves Auto in the tray. The **Off** switch stops background checks and routing. Select **Quit ZChip** from the tray to exit.

On Linux x64, download [Auto](https://github.com/ResearchForumOnline/ZChip/releases/download/v0.3.0/zchip-auto-linux-amd64), run `chmod +x zchip-auto-linux-amd64` followed by `./zchip-auto-linux-amd64 run`, then open <http://127.0.0.1:38114/>.

## Use the monitor

- **Model recovery** shows progress and any reason a check was deferred. **Check models** requests a full pass without waiting for inactivity. The storage, power and load checks still apply. Recoverable damage creates a separate verified copy. Review its location before using it. **Off** stops background work.
- **Check now** compares the entire managed file with its embedded original, including the header, scales and 5,623,808 weights. A repair keeps the previous file as a sibling `.bak-*` backup. Auto leaves custom weight files untouched.
- **Ask ZChip Mind** explains the current session using local topic matching and prepared answers. Questions cannot change settings. Topic buttons also work when the model is unavailable.
- **Run benchmarks** measures specific CPU tasks on this machine. The five research certificates describe other test environments. They do not predict a PC-wide speed increase.

Data normally lives in `%LOCALAPPDATA%\ZChip` on Windows and `$XDG_DATA_HOME/zchip` or `~/.local/share/zchip` on Linux. Set `ZCHIP_DATA_DIR` to choose another directory.

## Raw V14 files

Use `vault scan FILE WORDS` for a read-only check. **`vault scrub FILE WORDS` can rewrite the file.** Both require the exact word count of a raw, LSB-first packed V14 stream with zero padding. Keep GGUF, ZCMIND14 and ordinary documents out of these commands. Scrub skips a rewrite if any word is rejected and saves a backup on successful repair. Recovery assumes at most two changed bits per word. A valid word substituted for another requires a separate trusted reference.

[Checksums](../release/manifests/v0.3.0-sha256.txt) · [Privacy](https://researchforumonline.github.io/ZChip/privacy.html) · [Licence](../LICENSING.md)
