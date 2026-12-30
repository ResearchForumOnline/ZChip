# ZChip Auto for Windows x64

Run `ZChip-Auto-Setup-x64.exe`, choose **Install**, then **Finish** to open
the monitor. Setup uses the current account and needs no administrator
rights. It installs under `%LOCALAPPDATA%\Programs\ZChip Auto`, adds Start
menu and desktop shortcuts, and starts ZChip at sign-in. It leaves existing
shortcuts with that name and any existing `ZChip` startup entry alone.

Choose **Quit** from the tray before updating or removing the app. Run
setup again to update, or remove **ZChip Auto** in Windows Settings under
**Apps**. Updates preserve deleted shortcuts and startup preferences.
Setup checks file hashes before replacing managed files. Uninstall keeps
changed files, unrelated files and all data under `%LOCALAPPDATA%\ZChip`.

Setup stages all six managed files together on the destination drive.
If a checked file move or registration write fails, setup attempts to restore
the prior files and their ownership records. If another program changes a
replacement while setup is running, setup preserves it and reports the
recovery folder. Keep that folder until recovery is complete. This handles
reported errors during setup. It cannot guarantee recovery from power loss.

For a file-only regression test, run `test-payload.ps1` with `-MakeNSIS`
and `-Scratch` pointing to a dedicated temporary directory. The test builds
a separate silent harness that uses synthetic data and the same payload
macros. It leaves the fixtures available for inspection. It never runs the
installer or writes registry values.

The default Windows profile also checks supported models while idle.
It keeps private .zcr recovery records and verified copies outside the
application directory. Uninstall leaves them with your model files.

## Build

Use PowerShell on Windows, NSIS 3.13 and the branded Auto executable from
the [Windows build](../windows/README.md). Run from the repository root
with a fresh output path.

```powershell
.\release\setup\build.ps1 -MakeNSIS 'C:\Tools\NSIS\makensis.exe' `
  -Payload .\dist\zchip-auto-windows-amd64.exe `
  -Readback .\dist\zchip-readback.dll `
  -OutputPath .\dist\ZChip-Auto-Setup-x64.exe
```

Extract the pinned zchip-readback.dll from the [matching portable kit](https://github.com/ResearchForumOnline/ZChip/releases/download/v0.3.9/ZChip-Auto-Portable-x64.zip) into dist before building. The setup build rejects an unexpected digest. See [native verification](../native/README.md).

The build embeds the four original PNGs in an ICO, compiles Unicode MUI2
with warnings treated as errors and prints the unsigned installer's SHA-256.

## Isolated checks

For a **separate test build**, add `-QaRoot` with an existing empty scratch
directory and `-QaId` with a fresh GUID to the command above. Use a distinct
output filename. The test build redirects its program and shortcut paths
under that directory and its registry keys under
`HKCU\Software\ZChipSetupQA\<QaId>`. It never launches ZChip.

Run only the test build with `/S` twice to check install and upgrade. Confirm
the installed executable matches the payload hash. Run the test folder's
`Programs\ZChip Auto\Uninstall.exe` with `/S` and wait for the child process
to finish. Check the resulting files and keys because the uninstaller
launcher can return before its child finishes.
