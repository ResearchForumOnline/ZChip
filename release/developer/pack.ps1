#requires -Version 5.1
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string] $BinaryDir,
    [Parameter(Mandatory)][string] $RuntimeDir,
    [Parameter(Mandatory)][string] $OutputPath
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.IO.Compression
$root = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..\..'))
$binaryRoot = (Resolve-Path -LiteralPath $BinaryDir).ProviderPath
$runtimeRoot = (Resolve-Path -LiteralPath $RuntimeDir).ProviderPath
$zipPath = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($OutputPath)
if ([IO.Path]::GetExtension($zipPath) -ne '.zip' -or (Test-Path -LiteralPath $zipPath)) {
    throw 'Choose a new .zip output path. Existing files are never replaced.'
}

$files = [ordered]@{}
$utf8 = [Text.UTF8Encoding]::new($false)
$crlf = [string][char]13 + [char]10
$expectedEngine = 'e0d5b50b9ab6b06720e50de5cc1e84b4cd8a61e7ec307c2b24db64bfa011b8fc'

function Add-KitFile([string] $Name, [string] $Path) {
    $item = Get-Item -LiteralPath $Path -Force
    if ($item.PSIsContainer -or ($item.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
        throw "A regular file is required for $Name"
    }
    $bytes = [IO.File]::ReadAllBytes($item.FullName)
    if (!$bytes.Length) { throw "Empty input for $Name" }
    if ($Name.EndsWith('.exe')) {
        if ($bytes.Length -lt 64 -or [BitConverter]::ToUInt16($bytes,0) -ne 0x5a4d) {
            throw "Missing Windows executable header for $Name"
        }
        $pe = [BitConverter]::ToInt32($bytes,60)
        if ($pe -lt 64 -or $pe -gt $bytes.Length-26 -or
            [BitConverter]::ToUInt32($bytes,$pe) -ne 0x4550 -or
            [BitConverter]::ToUInt16($bytes,$pe+4) -ne 0x8664 -or
            [BitConverter]::ToUInt16($bytes,$pe+24) -ne 0x20B) {
            throw "Expected a Windows x64 executable for $Name"
        }
    }
    $files.Add($Name, $bytes)
}
function Add-KitText([string] $Name, [string] $Text) {
    $files.Add($Name, $utf8.GetBytes(($Text.TrimEnd() -replace '\r?\n',$crlf) + $crlf))
}
function Get-KitHash([string] $Name) {
    $sha = [Security.Cryptography.SHA256]::Create()
    try { return [BitConverter]::ToString($sha.ComputeHash($files[$Name])).Replace('-','').ToLowerInvariant() }
    finally { $sha.Dispose() }
}

# Hash the exact bytes that will be written. Never run a release input.
Add-KitFile 'runtime/zmath.exe' (Join-Path $runtimeRoot 'zmath.exe')
if ((Get-KitHash 'runtime/zmath.exe') -ne $expectedEngine) {
    throw 'ZMath executable does not match the verified 0.1.8 Windows x64 runtime.'
}
foreach ($name in 'LICENSE','LICENSE-GO','LICENSE-SYS','LICENSE-TERM','NOTICE','PRIVACY.md') {
    Add-KitFile "runtime/$name" (Join-Path $runtimeRoot $name)
}
foreach ($edition in 'code','server') {
    Add-KitFile "zchip-$edition.exe" (Join-Path $binaryRoot "zchip-$edition-windows-amd64.exe")
}
foreach ($name in 'LICENSE.md','LICENSING.md') { Add-KitFile $name (Join-Path $root $name) }
$examples = Get-ChildItem -LiteralPath (Join-Path $root 'zmath') -File |
    Where-Object { $_.Extension -in '.zm','.zq' } | Sort-Object Name
foreach ($source in $examples) {
    if ($source.Name -notmatch '^[A-Za-z0-9_.-]+\.z[mq]$') { throw "Unexpected example name: $($source.Name)" }
    Add-KitFile "zmath/$($source.Name)" $source.FullName
}

# Keep the bundled test run independent of a user's engine override.
Add-KitText 'runtime/tests.json' '{}'
$checks = @('zchip-code.exe','runtime/zmath.exe','runtime/tests.json',
            'zmath/vault.zm','zmath/codebooks.zm','zmath/bench.zm','zmath/phase.zm')
if (!$files.Contains('zmath/phase.zq')) { throw 'Missing zmath/phase.zq' }
$pins = foreach ($name in $checks) {
    if (!$files.Contains($name)) { throw "Missing test input $name" }
    "'$name'='$(Get-KitHash $name)'"
}

$guide = [IO.File]::ReadAllText((Join-Path $PSScriptRoot 'README.md'))
$guide = ($guide -split '<!-- source-only -->',2)[0] -replace '(?m)^#+ ',''
$guide = $guide -replace '(?m)^\x60{3}(?:bat)?\r?\n',''
Add-KitText 'README.txt' $guide
Add-KitText 'NOTICE.txt' @'
ZChip Code, ZChip Server and ZChip examples
Copyright 2026 Shafaet Brady Hussain
https://github.com/ResearchForumOnline/ZChip
See LICENSE.md and LICENSING.md for ZChip terms.

ZMath Code 0.1.8 for Windows x64 is distributed separately in runtime.
https://github.com/ResearchForumOnline/ZMath-Code
The engine is unchanged. See runtime/NOTICE for its original attributions,
including the V14 mapping, and runtime/LICENSE for Apache 2.0.
The Go runtime licence is in runtime/LICENSE-GO. The engine also includes
components covered by runtime/LICENSE-SYS and runtime/LICENSE-TERM.
'@
Add-KitText 'Open-ZChip-Code.cmd' @'
@echo off
setlocal EnableExtensions DisableDelayedExpansion
pushd "%~dp0" || exit /b 1
echo ZChip Developer Kit for Windows x64
echo.
echo Try these local commands
echo   .\zchip-code.exe zmath version
echo   .\zchip-code.exe check zmath\vault.zm
echo   .\zchip-code.exe run zmath\vault.zm
echo   .\zchip-code.exe phase --payload 7 --axis X --shots 8192
echo   .\zchip-server.exe --help
echo.
echo See README.txt for examples. Type exit to close this prompt.
echo.
"%SystemRoot%\System32\cmd.exe" /D /K
popd
endlocal
'@

# All command names are fixed. The only generated values are the pinned
# hashes and literal paths above. Never execute files selected by a wildcard.
$runner = @'
@echo off
setlocal EnableExtensions DisableDelayedExpansion
pushd "%~dp0" || exit /b 1
echo ZChip Developer Kit - local ZMath tests
echo.
echo Review the four programs in the zmath folder before continuing.
echo This will verify the included files, check the syntax, then run
echo vault.zm, codebooks.zm, bench.zm and phase.zm on this computer.
echo.
"%SystemRoot%\System32\choice.exe" /C YN /M "Run the four local tests?"
if errorlevel 2 goto cancelled
if not errorlevel 1 goto cancelled
echo Verifying the bundled runtime, Code and test inputs...
"%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe" -NoLogo -NoProfile -NonInteractive -Command "$ErrorActionPreference='Stop'; $expected=@{__PINS__}; $sha=[Security.Cryptography.SHA256]::Create(); foreach($name in $expected.Keys) { $f=[IO.File]::OpenRead($name); try { $hash=[BitConverter]::ToString($sha.ComputeHash($f)).Replace('-','') } finally { $f.Dispose() }; if ($hash -ne $expected[$name]) { throw ('File changed: ' + $name) } }"
if errorlevel 1 goto failed
set "ZCHIP_CODE_CONFIG=%CD%\runtime\tests.json"
for %%F in (vault codebooks bench phase) do (
    echo Checking %%F.zm
    ".\zchip-code.exe" check "zmath\%%F.zm"
    if errorlevel 1 goto failed
)
for %%F in (vault codebooks bench phase) do (
    echo.
    echo Running %%F.zm
    ".\zchip-code.exe" run "zmath\%%F.zm"
    if errorlevel 1 goto failed
)
echo.
echo All four ZMath tests passed.
pause
popd
exit /b 0
:failed
echo Tests stopped. Review the error above and check that the kit is intact.
pause
popd
exit /b 1
:cancelled
echo Cancelled. No tests were run.
popd
exit /b 2
'@
Add-KitText 'Run-ZM-Tests.cmd' ($runner.Replace('__PINS__',($pins -join ';')))
$sums = foreach ($name in $files.Keys) { "$(Get-KitHash $name)  $name" }
Add-KitText 'SHA256SUMS.txt' ($sums -join $crlf)

# Fixed timestamps and explicit entry names keep paths and local build
# dates out of the archive. Publish only a fully closed ZIP.
$folder = [IO.Path]::GetDirectoryName($zipPath)
[void][IO.Directory]::CreateDirectory($folder)
$temp = Join-Path $folder ([IO.Path]::GetRandomFileName())
$stream = [IO.File]::Open($temp,[IO.FileMode]::CreateNew,[IO.FileAccess]::Write)
try {
    try {
        $zip = [IO.Compression.ZipArchive]::new($stream,[IO.Compression.ZipArchiveMode]::Create,$true)
        try {
            foreach ($name in $files.Keys) {
                $entry = $zip.CreateEntry("ZChip-Developer/$name",[IO.Compression.CompressionLevel]::Optimal)
                $entry.LastWriteTime = [DateTimeOffset]::new(2026,12,25,0,0,0,[TimeSpan]::Zero)
                $out = $entry.Open()
                try { $out.Write($files[$name],0,$files[$name].Length) }
                finally { $out.Dispose() }
            }
        } finally { $zip.Dispose() }
    } finally { $stream.Dispose() }
    [IO.File]::Move($temp,$zipPath)
} finally {
    if ([IO.File]::Exists($temp)) { Remove-Item -LiteralPath $temp }
}
Get-FileHash -LiteralPath $zipPath -Algorithm SHA256
