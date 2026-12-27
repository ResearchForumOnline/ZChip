# Windows release builds

From the repository root, with the Go toolchain on PATH, run

```sh
go run ./release/windows/build.go -out dist
```

The default builds x64 console executables for ZChip Auto, ZChip Server
and ZChip Code. Use `-edition auto`, `-edition server` or `-edition code`
to build just one. Use `-arch arm64` for Windows on Arm. Choose a fresh
output folder each time. The builder prints SHA-256 checksums and refuses
to replace an existing release executable.

The builder uses only the Go standard library. It asks `go list` for each
edition's Windows source and embedded assets, copies those files to a
temporary folder, and generates its Windows resource object there. The
temporary folder is removed when the build finishes. A plain `go build`
in an edition directory skips this branding step.

The four PNG files are unchanged copies of the Store icon kit's
`Square44x44Logo.targetsize-*_altform-unplated.png` at 24, 32, 48 and
256 pixels. The file and product versions come from each edition's
`AppVersion` or `ServerVersion` constant. A `-dev` suffix is retained in the
display strings and sets the Windows prerelease flag. The numeric version
uses just the three components. The build stages target-specific source and
embedded files from the selected edition and its local dependencies. Keep
the sibling `zchip-code` directory available when building Auto or Server.

For byte-for-byte checks, use the same source revision, Go toolchain and
target options for both builds. Compare the printed hashes before signing.
To inspect the metadata in Windows PowerShell, run

```powershell
Get-ChildItem .\dist\*.exe | ForEach-Object {
    $_.VersionInfo | Select-Object FileDescription, ProductName, FileVersion, OriginalFilename
}
```
