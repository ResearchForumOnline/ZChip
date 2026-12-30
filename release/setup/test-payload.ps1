# File-only test. Builds the macro harness, never the real installer.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$MakeNSIS,
    [Parameter(Mandatory)][string]$Scratch
)
$ErrorActionPreference = 'Stop'
$root = Join-Path (Resolve-Path -LiteralPath $Scratch).ProviderPath ("payload-" + [guid]::NewGuid().ToString('N'))
if ($root.Contains('$')) {throw 'Use a folder without a dollar sign.'}
New-Item -ItemType Directory -Path $root | Out-Null
$fixture = Join-Path $root 'rollback-test.exe'
& $MakeNSIS /WX /V2 /INPUTCHARSET UTF8 "/DTEST_OUTPUT=$fixture" (Join-Path $PSScriptRoot 'payload_test.nsi')
if ($LASTEXITCODE) {throw "Failed to compile file-only test ($LASTEXITCODE)."}
$files = 'LICENSE-GO.txt','NOTICE.txt','LICENSE.md','Uninstall.exe','zchip-readback.dll','ZChip Auto.exe'
foreach ($case in 'success','rollback','new-install','missing-stage','partial-swap','changed-file','locked-library') {
    $dir = Join-Path $root $case
    $app = Join-Path $dir 'synthetic'
    $stage = Join-Path $app 'stage'
    New-Item -ItemType Directory -Path $stage | Out-Null
    $runner = Join-Path $dir 'rollback-test.exe'
    Copy-Item -LiteralPath $fixture -Destination $runner
    [IO.File]::WriteAllText((Join-Path $stage 'fixture-marker.txt'),'fixture')
    [IO.File]::WriteAllText((Join-Path $app 'custom.txt'),'untouched')
    foreach ($file in $files) {
        if ($case -ne 'new-install') {
            [IO.File]::WriteAllText((Join-Path $app $file),"old $file")
        }
        if ($case -ne 'missing-stage' -or $file -ne 'LICENSE.md') {
            [IO.File]::WriteAllText((Join-Path $stage "new-$file"),"new $file")
        }
    }
    $expected = 1
    $lock = $null
    switch ($case) {
        'success' { $expected = 0 }
        'partial-swap' { [IO.File]::WriteAllText((Join-Path $app 'simulate-partial.txt'),'yes') }
        'changed-file' {
            $expected = 2
            [IO.File]::WriteAllText((Join-Path $app 'simulate-changed.txt'),'yes')
        }
        'locked-library' {
            $lock = [IO.File]::Open((Join-Path $app 'zchip-readback.dll'),'Open','Read','Read')
        }
        default { [IO.File]::WriteAllText((Join-Path $app 'simulate-failure.txt'),'yes') }
    }
    try {
        $proc = Start-Process -FilePath $runner -WorkingDirectory $dir -WindowStyle Hidden -Wait -PassThru
        if ($proc.ExitCode -ne $expected) {throw "$case returned $($proc.ExitCode), expected $expected"}
    } finally {
        if ($lock) {$lock.Dispose()}
    }
    foreach ($file in $files) {
        $path = Join-Path $app $file
        if ($case -eq 'new-install') {
            if (Test-Path -LiteralPath $path) {throw "$file remains after failed install"}
            continue
        }
        $want = if ($case -eq 'success') {"new $file"} else {"old $file"}
        if ($case -eq 'changed-file' -and $file -eq 'NOTICE.txt') {
            $want = 'changed by another writer'
            if ([IO.File]::ReadAllText((Join-Path $stage "old-$file")) -ne "old $file") {throw 'Recovery copy lost'}
        }
        if ([IO.File]::ReadAllText($path) -ne $want) {throw "$case unexpected $file"}
    }
    if ([IO.File]::ReadAllText((Join-Path $app 'custom.txt')) -ne 'untouched') {throw "$case changed unrelated data"}
    Write-Output "PASS $case"
}
