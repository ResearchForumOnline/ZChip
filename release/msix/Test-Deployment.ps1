# For a clean, disposable GitHub-hosted runner only. This never signs a release.
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:GITHUB_EVENT_NAME -ne 'push' -or !$env:RUNNER_TEMP -or
    $env:RUNNER_ENVIRONMENT -ne 'github-hosted' -or $env:GITHUB_REPOSITORY -ne 'ResearchForumOnline/ZChip' -or
    $env:GITHUB_REF -ne 'refs/heads/qa/msix-1.3.0.0' -or $env:RUNNER_OS -ne 'Windows') {
    throw 'This test requires the hosted Windows test VM'
}
$script:passed = [Collections.Generic.List[string]]::new()
function Assert-Check($Value, [string]$Name) {
    if (!$Value) { throw "Failed: $Name" }
    $script:passed.Add($Name)
    Write-Host "PASS $Name"
}
function Get-Digest([string]$Path) { (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash }
$source = Join-Path $env:RUNNER_TEMP 'candidate.msix'
Assert-Check ((Get-Digest $source) -eq '706C47F75A9997C8A3CBDA8CB406BDD4C71A53666494247EC22EFAF2F39894A1') 'unsigned submission hash'
$copy = Join-Path $env:RUNNER_TEMP 'installation-only.msix'
Assert-Check (!(Test-Path -LiteralPath $copy)) 'fresh signature target'
Assert-Check (!$env:ZCHIP_DATA_DIR) 'default data directory'
[IO.File]::Copy($source,$copy,$false)
Add-Type -AssemblyName System.IO.Compression.FileSystem
$zip = [IO.Compression.ZipFile]::OpenRead($source)
try {
    Assert-Check ($null -eq $zip.GetEntry('AppxSignature.p7x') -and $zip.Entries.Count -eq 23) 'unsigned candidate inventory'
    $reader = [IO.StreamReader]::new($zip.GetEntry('AppxManifest.xml').Open())
    try { [xml]$manifest = $reader.ReadToEnd() } finally { $reader.Dispose() }
} finally { $zip.Dispose() }
$identity = $manifest.Package.Identity
Assert-Check ($identity.Name -eq 'talktoai.ZChipAuto' -and $identity.Version -eq '1.3.0.0' -and $identity.ProcessorArchitecture -eq 'x64') 'x64 identity and version'
Assert-Check ($identity.Publisher -ceq 'CN=9B704446-6F62-4D52-954E-775436315422' -and $manifest.Package.Properties.PublisherDisplayName -ceq 'talktoai') 'approved publisher'
Assert-Check (!(Get-AppxPackage -Name $identity.Name)) 'fresh account'
Assert-Check (!(Get-Process -Name 'ZChip Auto' -ErrorAction SilentlyContinue)) 'no existing process'
Assert-Check (!(Test-Path "$env:LOCALAPPDATA\ZChip")) 'clean model folder'
$sign = Get-ChildItem 'C:\Program Files (x86)\Windows Kits\10\bin\*\x64\signtool.exe' | Sort-Object FullName -Descending | Select-Object -First 1
Assert-Check ($null -ne $sign -and (Get-AuthenticodeSignature $sign.FullName).Status -eq 'Valid') 'Microsoft SignTool'
$certificate = $null
$trusted = $null
$installed = $null
try {
    $certificate = New-SelfSignedCertificate -Type CodeSigningCert -Subject $identity.Publisher -KeyAlgorithm RSA -KeyLength 2048 -HashAlgorithm SHA256 -KeyExportPolicy NonExportable -NotAfter ([datetime]::Now.AddHours(1)) -CertStoreLocation Cert:\CurrentUser\My
    $publicKey = Join-Path $env:RUNNER_TEMP 'test-only.cer'
    $null = Export-Certificate -Cert $certificate -FilePath $publicKey
    $trusted = Import-Certificate -CertStoreLocation Cert:\LocalMachine\TrustedPeople -FilePath $publicKey
    & $sign.FullName sign /fd SHA256 /sha1 $certificate.Thumbprint $copy
    Assert-Check ($LASTEXITCODE -eq 0) 'temporary test signature on copy'
    & $sign.FullName verify /pa $copy
    Assert-Check ($LASTEXITCODE -eq 0) 'signature verified'
    Add-AppxPackage -Path $copy -ErrorAction Stop
    $installed = Get-AppxPackage -Name $identity.Name
    Assert-Check ($installed.Status -eq 'Ok' -and $installed.Version -eq $identity.Version -and $installed.Publisher -eq $identity.Publisher) 'package installed and registered'
    $program = Join-Path $installed.InstallLocation 'ZChip Auto.exe'
    Assert-Check ((Get-Digest $program) -eq 'BF9D8ECBE2CABF9E12E89B01C5184CB00A932D7906C8D751A4746F6E217BC1C5') 'installed release executable'
    Assert-Check ((Get-Digest (Join-Path $installed.InstallLocation 'LICENSE.md')) -eq (Get-Digest 'LICENSE.md')) 'installed licence matches repository'
    Assert-Check ((Get-Digest (Join-Path $installed.InstallLocation 'LICENSE.md')) -eq 'FED812F85B17EC138A7D24A64DDC83939C90FB73F912AA7223D827DA55DF1A4B') 'ZChip Licence 1.0 unchanged'
    Assert-Check ((Get-Digest (Join-Path $installed.InstallLocation 'LICENSE-GO.txt')) -eq '911F8F5782931320F5B8D1160A76365B83AEA6447EE6C04FA6D5591467DB9DAD') 'Go licence included'
    Assert-Check ((Get-Digest (Join-Path $installed.InstallLocation 'NOTICE.txt')) -eq 'BFF7BD594C14EA8DF7CE42E79F75CCEFBA57BA1F78667B92A7B844480D7ABC06') 'release notice included'
    $registered = Get-AppxPackageManifest -Package $installed.PackageFullName
    $app = $registered.Package.Applications.Application
    Assert-Check ($app.Extensions.Extension.StartupTask.Enabled -eq 'true' -and $app.Extensions.Extension.StartupTask.TaskId -eq 'ZChipAutoStart') 'startup declaration registered'
    Assert-Check ($app.Id -ceq 'ZChipAuto' -and $app.Executable -ceq 'ZChip Auto.exe' -and $app.EntryPoint -ceq 'Windows.FullTrustApplication') 'registered desktop app'
    $aumid = $installed.PackageFamilyName + '!' + $app.Id
    Write-Host "Runner interactive: $([Environment]::UserInteractive)"
    Write-Host "Runner session: $([Diagnostics.Process]::GetCurrentProcess().SessionId)"
    $base = 'http://127.0.0.1:38114'
    Add-Type -AssemblyName System.Net.Http
    $handler = [System.Net.Http.HttpClientHandler]::new()
    $handler.UseProxy = $false
    $client = [System.Net.Http.HttpClient]::new($handler)
    $client.Timeout = [TimeSpan]::FromSeconds(6)
    function Read-ZChipStatus {
        $client.GetStringAsync("$base/api/status").GetAwaiter().GetResult() | ConvertFrom-Json
    }
    function Send-ZChipRequest([string]$Action, [int]$Expected = 204, [string]$Json = '', [string]$Origin = $base) {
        $req = [System.Net.Http.HttpRequestMessage]::new([Net.Http.HttpMethod]::Post, "$base/api/$Action")
        $req.Headers.Add('Origin', $Origin)
        if ($Json) { $req.Content = [Net.Http.StringContent]::new($Json, [Text.Encoding]::UTF8, 'application/json') }
        try {
            $res = $client.SendAsync($req).GetAwaiter().GetResult()
            try {
                Assert-Check ([int]$res.StatusCode -eq $Expected) "$Action response $Expected"
                if ($Expected -eq 200) { $res.Content.ReadAsStringAsync().GetAwaiter().GetResult() | ConvertFrom-Json }
            } finally { $res.Dispose() }
        } finally { $req.Dispose() }
    }
    function Wait-ZChipIdle {
        foreach ($j in 1..240) {
            Start-Sleep -Milliseconds 250
            $snapshot = Read-ZChipStatus
            if (!$snapshot.bench_running -and !$snapshot.check_running) { return $snapshot }
        }
        throw 'Monitor job timed out'
    }
    Add-Type -TypeDefinition @"
using System;
using System.Runtime.InteropServices;
using System.Text;
public static class PackageTest {
  [DllImport("kernel32.dll", CharSet=CharSet.Unicode, ExactSpelling=true)]
  private static extern int GetPackageFullName(IntPtr process, ref uint length, StringBuilder buffer);
  public static string PackageOf(IntPtr process) {
    uint size = 1024;
    var buf = new StringBuilder((int)size);
    int code = GetPackageFullName(process, ref size, buf);
    if (code != 0) throw new InvalidOperationException("GetPackageFullName " + code);
    return buf.ToString();
  }
}
"@
    function Start-ZChipPackage {
        Start-Process -FilePath "shell:AppsFolder\$aumid" -WindowStyle Hidden
        foreach ($i in 1..50) {
            Start-Sleep -Milliseconds 450
            try { $snapshot = Read-ZChipStatus; break } catch { if ($i -eq 50) { throw } }
        }
        $processes = @(Get-Process -Name 'ZChip Auto' -ErrorAction Stop)
        Assert-Check ($processes.Count -eq 1 -and $processes[0].Path -eq $program) 'single installed process'
        Assert-Check ([PackageTest]::PackageOf($processes[0].Handle) -eq $installed.PackageFullName) 'live Windows package identity'
        return $snapshot
    }
    # Never touch an existing download. The disposable VM gets two tiny synthetic
    # fixtures. One matches a published name only. Neither is a usable model.
    $downloads = Join-Path $env:USERPROFILE 'Downloads'
    [void][IO.Directory]::CreateDirectory($downloads)
    Assert-Check (!((Get-Item -LiteralPath $downloads).Attributes -band [IO.FileAttributes]::ReparsePoint)) 'ordinary runner Downloads directory'
    $fixtureName = 'SpectraMind-Q-ZChip-Fit3-UD-Q4_K_M.gguf'
    $fixture = Join-Path $downloads $fixtureName
    $untargeted = Join-Path $downloads 'ZChip-unrelated-sample.gguf'
    $fixtureDigests = @{}
    foreach ($path in $fixture,$untargeted) {
        Assert-Check (!(Test-Path -LiteralPath $path) -and !(Test-Path -LiteralPath ($path+'.zcr')) -and !(Test-Path -LiteralPath ($path+'.recovered.gguf'))) 'new runner-only fixture path'
        $bytes = [Text.Encoding]::ASCII.GetBytes("ZChip synthetic marker $([IO.Path]::GetFileName($path))")
        $handle = [IO.File]::Open($path, 'CreateNew','Write','None')
        try { $handle.Write($bytes,0,$bytes.Length) } finally { $handle.Dispose() }
        $fixtureDigests[$path] = Get-Digest $path
    }
    function Wait-ModelReport {
        foreach ($i in 1..120) {
            Start-Sleep -Milliseconds 250
            $report = (Read-ZChipStatus).model_recovery
            if ($report.state -eq 'ready' -and !$report.active) { return $report }
        }
        throw 'The installed model watcher never reached ready.'
    }
    function Confirm-ModelFixture($Report) {
        $items = @($Report.items | Where-Object { $null -ne $_ })
        Assert-Check ($items.Count -eq 1 -and $items[0].name -ceq $fixtureName) 'known download discovered and unrelated file ignored'
        # A hosted VM may prohibit the Windows disk-health query. Deferral is
        # safe there and must never imply successful protection.
        Assert-Check ($items[0].state -in 'incomplete','disk') 'did not trust a name-only match'
        Write-Host ('Observed synthetic download state ' + $items[0].state)
        foreach ($path in $fixture,$untargeted) {
            Assert-Check ((Get-Digest $path) -eq $fixtureDigests[$path]) 'synthetic bytes unchanged'
            Assert-Check (!(Test-Path -LiteralPath ($path+'.zcr')) -and !(Test-Path -LiteralPath ($path+'.recovered.gguf'))) 'no false recovery output'
        }
    }
    $first = Start-ZChipPackage
    Assert-Check ($first.version -eq '0.3.0' -and !$first.off -and !$first.health_error -and $first.agent.words_valid -eq 5623808 -and $first.agent.words_rejected -eq 0) 'healthy first start'
    Assert-Check ($first.managed_mind -and $first.model_recovery.state -in 'waiting','discovering','ready' -and $first.model_recovery.active -is [bool]) 'automatic model watcher available'
    $ui = $client.GetStringAsync("$base/").GetAwaiter().GetResult()
    Assert-Check ($ui.Contains('id="askForm"') -and $client.GetByteArrayAsync("$base/zchip.png").GetAwaiter().GetResult().Length -gt 300) 'local monitor and artwork'
    Assert-Check ($ui.Contains('id="model-recovery"') -and $ui.Contains('id="models"') -and $ui.Contains('/api/status')) 'model panel and action in installed monitor'
    $automatic = Wait-ModelReport
    Confirm-ModelFixture $automatic
    Send-ZChipRequest models 403 '' 'https://example.invalid'
    Send-ZChipRequest models 202
    Start-Sleep -Milliseconds 300
    Confirm-ModelFixture (Wait-ModelReport)
    foreach ($topic in 'status','integrity','repair','bench','routing','research','privacy','mind') {
        $answer = Send-ZChipRequest ask 200 (@{topic=$topic} | ConvertTo-Json -Compress)
        Assert-Check ($answer.topic -eq $topic -and $answer.answer.Length -gt 10) "offline $topic"
    }
    Send-ZChipRequest off 403 '' 'https://example.invalid'
    Assert-Check (!(Read-ZChipStatus).off) 'rejected foreign control'
    Send-ZChipRequest off
    Assert-Check ((Read-ZChipStatus).off) 'switch off'
    Send-ZChipRequest bench 409
    Send-ZChipRequest check 409
    Send-ZChipRequest models 409
    Assert-Check (!(Read-ZChipStatus).model_recovery.active) 'model watcher paused'
    Send-ZChipRequest on
    Send-ZChipRequest check
    $checked = Wait-ZChipIdle
    Assert-Check (!$checked.health_error -and $checked.vault.files_scrubbed -gt $first.vault.files_scrubbed) 'recheck'
    Send-ZChipRequest bench
    $timed = Wait-ZChipIdle
    Assert-Check (!$timed.bench_error -and @($timed.local_results | Where-Object { $_.control_ms -gt 0 -and $_.zchip_ms -gt 0 }).Count -eq 4) 'four timing pairs'
    # Only change the sample made by this package on the fresh VM.
    $familyRoot = Join-Path $env:LOCALAPPDATA ('Packages\' + $installed.PackageFamilyName)
    $fileName = 'bundled-mind-v1.v14'
    $sample = @(
        if (Test-Path $familyRoot) { Get-ChildItem -LiteralPath $familyRoot -File -Recurse -Filter $fileName }
        if (Test-Path "$env:LOCALAPPDATA\ZChip\$fileName") { Get-Item -LiteralPath "$env:LOCALAPPDATA\ZChip\$fileName" }
    )
    Assert-Check ($sample.Count -eq 1 -and !$sample[0].LinkType) 'single fresh per-user managed model'
    $target = $sample[0].FullName
    $original = Get-Digest $target
    Assert-Check ($original -eq 'DFF41A443769826F5158CD3B20FD8E3B4A0B2EF673B521A5BADB703F8DDDA09E') 'known embedded model before test'
    $stream = [IO.File]::Open($target, 'Open', 'ReadWrite', 'None')
    try {
        $offset = $stream.Length - 16
        $stream.Position = $offset
        $value = $stream.ReadByte()
        $stream.Position = $offset
        $stream.WriteByte([byte]($value -bxor 1))
        $stream.Flush($true)
    } finally { $stream.Dispose() }
    $changed = Get-Digest $target
    Assert-Check ($changed -ne $original) 'one controlled bit change in test data'
    Send-ZChipRequest check
    $fixed = Wait-ZChipIdle
    $backups = @(Get-ChildItem -LiteralPath $sample[0].DirectoryName -File -Filter ($fileName + '.bak*'))
    Assert-Check (!$fixed.health_error -and (Get-Digest $target) -eq $original) 'automatic byte-exact recovery'
    Assert-Check ($backups.Count -eq 1 -and (Get-Digest $backups[0].FullName) -eq $changed) 'original damaged bytes retained'
    Assert-Check ($fixed.repair_notes[0].text -match 'Restored') 'repair visible in monitor'
    Send-ZChipRequest off
    $testProcess = Get-Process -Name 'ZChip Auto'
    Assert-Check ($testProcess.Path -eq $program -and [PackageTest]::PackageOf($testProcess.Handle) -eq $installed.PackageFullName) 'identify test process before restart'
    $testProcess.Kill()
    Assert-Check ($testProcess.WaitForExit(8000)) 'end isolated session'
    $reopened = Start-ZChipPackage
    Assert-Check ($reopened.off -and $reopened.agent.words_valid -eq 5623808) 'pause preserved on package restart'
    Assert-Check (!$reopened.model_recovery.active) 'model checks stay paused after restart'
    Send-ZChipRequest models 409
    Send-ZChipRequest on
    Assert-Check (!(Read-ZChipStatus).off) 'resume after restart'
    Assert-Check ((Get-Digest $source) -eq '706C47F75A9997C8A3CBDA8CB406BDD4C71A53666494247EC22EFAF2F39894A1') 'unsigned Store candidate unchanged'
    Confirm-ModelFixture (Wait-ModelReport)
    Assert-Check ((Get-Digest $program) -eq 'BF9D8ECBE2CABF9E12E89B01C5184CB00A932D7906C8D751A4746F6E217BC1C5') 'installed executable unchanged after repair and restart'
    $client.Dispose()
} finally {
    try {
        if ($installed) {
            Remove-AppxPackage -Package $installed.PackageFullName -ErrorAction Stop
            Assert-Check (!(Get-AppxPackage -Name $identity.Name)) 'uninstall cleared registration'
        }
    } finally {
        if ($trusted -and $trusted.Thumbprint -eq $certificate.Thumbprint) {
            Remove-Item -LiteralPath "Cert:\LocalMachine\TrustedPeople\$($trusted.Thumbprint)"
        }
        if ($certificate) { Remove-Item -LiteralPath "Cert:\CurrentUser\My\$($certificate.Thumbprint)" -DeleteKey }
    }
}
Assert-Check (!(Test-Path -LiteralPath "Cert:\CurrentUser\My\$($certificate.Thumbprint)") -and !(Test-Path -LiteralPath "Cert:\LocalMachine\TrustedPeople\$($certificate.Thumbprint)")) 'temporary signing material removed'
# Both small download fixtures disappear with the disposable VM. Retain no model bytes.
$summary = [ordered]@{
    run = "$env:GITHUB_SERVER_URL/$env:GITHUB_REPOSITORY/actions/runs/$env:GITHUB_RUN_ID"
    commit = $env:GITHUB_SHA
    msix = Get-Digest $source
    binary = 'BF9D8ECBE2CABF9E12E89B01C5184CB00A932D7906C8D751A4746F6E217BC1C5'
    app = '0.3.0'
    package = $identity.Version
    model_fixture = $automatic.items[0].state
    tests = $script:passed.ToArray()
    total = $script:passed.Count
    result = 'success'
}
$summary | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath (Join-Path $env:RUNNER_TEMP 'installed-package.json') -Encoding utf8
Write-Host ("All " + $script:passed.Count + " installed-package checks passed.")
