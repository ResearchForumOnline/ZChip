# ZChip Developer Kit for Windows x64

Extract the whole ZIP into a new folder. Keep the executables, runtime
and examples together. You can use the local examples without signing
in, installing software or adding anything to PATH.

## Start here

1. Open ZChip-Developer and double-click Open-ZChip-Code.cmd.
   This opens a Command Prompt in the kit folder. Type exit to close it.
2. Try the following commands, one line at a time.

```bat
.\zchip-code.exe zmath version
.\zchip-code.exe check zmath\vault.zm
.\zchip-code.exe run zmath\vault.zm
.\zchip-code.exe call zmath\vault.zm inspect 5858
```

The vault example works on four simulated words in memory. The last
command recovers payload 7 from a word with two changed bits. A different
valid word can pass the check, so keep an independent copy of real data.

## Run the included tests

Double-click Run-ZM-Tests.cmd. Read the list, then press Y to continue
or N to cancel. The launcher uses Windows PowerShell to verify the
packaged test files, Code and the runtime, then checks all four programs
before running any of them. It stops on the first failure. No other
programs in the examples folder are selected automatically.

- vault.zm checks all 65,536 word and slot combinations.
- codebooks.zm compares 32,768 lookups with a distance search.
- bench.zm compares three dot products. Expect -8192.
- phase.zm compares readout errors at three shot budgets on a CPU.

These checks detect changes after packaging. Verify the ZIP against the
release checksum before opening it. To experiment, edit a copy of a
program and use check and run yourself. A syntax check cannot tell you
whether a program is safe. Review unfamiliar code before you run it.

## Try the circuit and the readout planner

```bat
.\zchip-code.exe run zmath\phase.zq
.\zchip-code.exe call zmath\phase.zm plan 7 0 8192
.\zchip-code.exe phase --payload 7 --axis X --shots 8192
```

The circuit runs locally. Compare the last two commands to see how
the example and the planner divide the same shot budget. No hardware
job is submitted. For more examples, see
https://github.com/ResearchForumOnline/ZChip/tree/main/zmath

## Runtime and configuration

ZChip Code automatically looks beside itself for runtime\zmath.exe
when using its default engine name. It verifies the bundled ZMath Code
0.1.8 executable before use. An explicit zmath_path in your Code
configuration takes precedence. Run .\zchip-code.exe config path
to locate that configuration. The test launcher uses its own empty
configuration only for the duration of the checks.

These launchers do not register a service, change registry settings,
download tools or enable automatic startup. The optional ai ask command
uses a separate external provider and can send your prompt to that
provider. The examples do not use it.

## ZChip Server

The console does not start Server. Use .\zchip-server.exe --help
to review its options. The vault scan command is read-only and expects
a raw packed V14 stream with its exact word count. The serve command
can write local state and repair configured streams. Review your
configuration and keep backups before starting a service.

## Licence and notices

See LICENSE.md and LICENSING.md for ZChip terms, and NOTICE.txt for
attribution. The runtime directory contains the separate ZMath Code
licence, third-party licences and original notice.

<!-- source-only -->
## Building the ZIP from a checkout

Use Windows PowerShell 5.1 or PowerShell 7. From the repository root,
supply the directory containing the two branded Windows x64 builds,
the extracted ZMath Code 0.1.8 Windows x64 directory and a new ZIP path.

```powershell
.\release\developer\pack.ps1 -BinaryDir .\dist -RuntimeDir C:\Tools\zmath-0.1.8-windows-amd64 -OutputPath .\dist\ZChip-Developer-Windows-x64.zip
```

The inputs are zchip-code-windows-amd64.exe, zchip-server-windows-amd64.exe
and the separate runtime distribution. The packer checks the PE machine
type and requires this SHA-256 for zmath.exe.

```text
e0d5b50b9ab6b06720e50de5cc1e84b4cd8a61e7ec307c2b24db64bfa011b8fc
```

The packer reads the local inputs, includes the .zm and .zq files directly
under zmath, generates the launchers and prints the ZIP checksum. It never
runs a payload. It refuses to replace an existing archive. The kit contains
a plain-text copy of the user instructions above and a SHA256SUMS.txt file.
Keep compiled binaries and release archives outside version control.
