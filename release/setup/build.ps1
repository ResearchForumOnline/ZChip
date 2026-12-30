[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Payload,
    [Parameter(Mandatory)][string]$MakeNSIS,
    [Parameter(Mandatory)][string]$OutputPath,
    [Parameter(Mandatory)][string]$Readback,
    [string]$QaRoot,
    [ValidatePattern('^[a-zA-Z0-9_-]{8,64}$')][string]$QaId
)
$ErrorActionPreference = 'Stop'
$Payload = (Resolve-Path -LiteralPath $Payload).ProviderPath
$MakeNSIS = (Resolve-Path -LiteralPath $MakeNSIS).ProviderPath
$OutputPath = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($OutputPath)
if (Test-Path -LiteralPath $OutputPath) { throw "Output already exists: $OutputPath" }
$Readback = (Resolve-Path -LiteralPath $Readback).ProviderPath
if ((Get-FileHash -LiteralPath $Readback -Algorithm SHA256).Hash -ne '253fd7eb536c113fe8a8c61d9d39c65f39d7ee6fce53d9ef15a9e990d9e941ac') { throw 'Use the pinned x64 read-back library from the portable ZIP.' }
$version = [Diagnostics.FileVersionInfo]::GetVersionInfo($Payload)
if ($version.ProductName -ne 'ZChip Auto' -or $version.FileVersion -ne '0.3.8') {
    throw 'Build the branded ZChip Auto 0.3.8 executable first.'
}
$reader = [IO.BinaryReader]::new([IO.File]::OpenRead($Payload))
try {
    $reader.BaseStream.Position = 0x3c
    $reader.BaseStream.Position = $reader.ReadInt32()
    if ($reader.ReadUInt32() -ne 0x4550 -or $reader.ReadUInt16() -ne 0x8664) {
        throw 'Expected a Windows x64 executable.'
    }
} finally { $reader.Dispose() }
if ([bool]$QaRoot -ne [bool]$QaId) { throw 'Specify both -QaRoot and -QaId or neither.' }
$qa = @()
if ($QaRoot) {
    $QaRoot = (Resolve-Path -LiteralPath $QaRoot).ProviderPath
    if (-not (Test-Path -LiteralPath $QaRoot -PathType Container) -or
        $QaRoot -eq [IO.Path]::GetPathRoot($QaRoot)) { throw 'Use a dedicated QA directory.' }
    $qa = @("/DQA_ROOT=$QaRoot", "/DQA_ID=$QaId")
}
foreach ($path in @($Payload, $OutputPath, $QaRoot, $Readback)) {
    if ($path -match '\$') { throw 'NSIS paths must not contain a dollar sign.' }
}
$bin = [IO.Path]::GetDirectoryName($OutputPath)
[void][IO.Directory]::CreateDirectory($bin)
$stage = Join-Path $bin ('.nsis-' + [guid]::NewGuid().ToString('N'))
[void][IO.Directory]::CreateDirectory($stage)
$icon = Join-Path $stage 'ZChip.ico'
$setup = Join-Path $stage 'ZChip-Auto-Setup-x64.exe'
try {
    # ICONDIR and four ICONDIRENTRY records, followed by unmodified PNGs.
    $sizes = 24, 32, 48, 256
    $writer = [IO.BinaryWriter]::new([IO.File]::Open($icon, 'CreateNew'))
    try {
        $writer.Write([uint16]0)
        $writer.Write([uint16]1)
        $writer.Write([uint16]$sizes.Count)
        $offset = 6 + 16 * $sizes.Count
        $images = @()
        foreach ($size in $sizes) {
            $data = [IO.File]::ReadAllBytes((Join-Path $PSScriptRoot "..\windows\icons\$size.png"))
            if ($data[24] -ne 8 -or $data[25] -ne 2) { throw 'Expected RGB8 icons.' }
            $images += ,$data
            $writer.Write([byte]($size % 256))
            $writer.Write([byte]($size % 256))
            $writer.Write([uint16]0)
            $writer.Write([uint16]1)
            $writer.Write([uint16]24)
            $writer.Write([uint32]$data.Length)
            $writer.Write([uint32]$offset)
            $offset += $data.Length
        }
        foreach ($data in $images) { $writer.Write([byte[]]$data) }
    } finally { $writer.Dispose() }
    & $MakeNSIS /WX /V2 /INPUTCHARSET UTF8 "/DPAYLOAD=$Payload" "/DREADBACK=$Readback" "/DICON=$icon" "/DOUTPUT=$setup" @qa (Join-Path $PSScriptRoot 'ZChip.nsi')
    if ($LASTEXITCODE -ne 0) { throw "NSIS build failed ($LASTEXITCODE)." }
    [IO.File]::Move($setup, $OutputPath)
    Get-FileHash -LiteralPath $OutputPath -Algorithm SHA256
} finally {
    [IO.File]::Delete($icon)
    [IO.File]::Delete($setup)
    [IO.Directory]::Delete($stage, $false)
}
