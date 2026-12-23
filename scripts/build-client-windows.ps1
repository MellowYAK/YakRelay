[CmdletBinding()]
param([string]$GoExe = 'go.exe')
$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot
Push-Location $repo
try {
    $version = (Get-Content -LiteralPath 'VERSION' -Raw).Trim()
    if ($version -notmatch '^[0-9]+\.[0-9]+\.[0-9]+(?:-[a-z0-9.]+)?$') { throw 'Invalid version' }
    $csc = Join-Path $env:WINDIR 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
    if (!(Test-Path -LiteralPath $csc)) { throw 'Windows .NET Framework C# compiler required' }
    $out = Join-Path $repo "dist\windows-client-$version"
    New-Item -ItemType Directory -Force -Path $out | Out-Null
    $env:GOTOOLCHAIN='local'
    $env:CGO_ENABLED='0'
    & $GoExe build -trimpath -o (Join-Path $out 'yakrelay.exe') ./cmd/yakrelay
    if ($LASTEXITCODE) { throw 'Go client build failed' }
    $actual = (& (Join-Path $out 'yakrelay.exe') version | Out-String).Trim()
    if ($LASTEXITCODE -or $actual -ne $version) { throw 'Version mismatch' }
    # The tray takes its version only from VERSION, like the dashboard.
    if (Select-String -LiteralPath 'desktop\windows\Tray.cs' -Pattern '\d+\.\d+\.\d+-dev' -Quiet) { throw 'Tray.cs must not contain a version number' }
    if ($version -notmatch '^(\d+\.\d+\.\d+)(?:-[a-z]+\.(\d+))?$') { throw 'Unsupported version format' }
    $numeric = '{0}.{1}' -f $Matches[1], [int]$Matches[2]
    $versionSource = Join-Path $out 'TrayVersion.tmp.cs'
    Set-Content -LiteralPath $versionSource -Encoding ASCII -Value @(
        "[assembly: System.Reflection.AssemblyVersion(""$numeric"")]",
        "[assembly: System.Reflection.AssemblyInformationalVersion(""$version"")]")
    & $csc /nologo /target:winexe /optimize+ /platform:anycpu "/out:$(Join-Path $out 'YakRelay.exe.tray.tmp.exe')" /r:System.dll /r:System.Core.dll /r:System.Drawing.dll /r:System.Windows.Forms.dll /r:System.Web.Extensions.dll /r:System.IO.Compression.dll /r:System.IO.Compression.FileSystem.dll (Join-Path $repo 'desktop\windows\Tray.cs') (Join-Path $repo 'desktop\windows\Updater.cs') $versionSource
    $code = $LASTEXITCODE
    Remove-Item -LiteralPath $versionSource -Force
    if ($code) { throw 'Tray build failed' }
    if ((Get-Item -LiteralPath (Join-Path $out 'YakRelay.exe.tray.tmp.exe')).VersionInfo.ProductVersion -ne $version) { throw 'Tray version mismatch' }
    Move-Item -LiteralPath (Join-Path $out 'YakRelay.exe.tray.tmp.exe') -Destination (Join-Path $out 'YakRelayTray.exe') -Force
    $automation=Join-Path $env:WINDIR 'Microsoft.NET\assembly\GAC_MSIL\System.Management.Automation\v4.0_3.0.0.0__31bf3856ad364e35\System.Management.Automation.dll'
    & $csc /nologo /r:$automation /nologo /target:exe /optimize+ /platform:anycpu "/out:$(Join-Path $out 'YakRelayTransportCheck.exe')" (Join-Path $repo 'desktop\windows\TransportCheck.cs')
    if ($LASTEXITCODE) { throw 'Transport checker build failed' }
    Copy-Item -LiteralPath 'scripts/install-client-windows.ps1' -Destination (Join-Path $out 'install-client.ps1') -Force
    Copy-Item -LiteralPath 'scripts/check-windows-transport-security.ps1' -Destination $out -Force
    Copy-Item -LiteralPath 'docs/WINDOWS_TRANSPORT_SECURITY.md' -Destination $out -Force
    foreach($file in @('prepare-windows-openssh.ps1','start-ssh-pilot.ps1','Install-YakRelay.cmd')) { Copy-Item -LiteralPath (Join-Path 'scripts' $file) -Destination $out -Force }
    Copy-Item -LiteralPath 'docs/WINDOWS_SETUP.md' -Destination $out -Force
    Set-Content -LiteralPath (Join-Path $out 'VERSION') -Value $version -Encoding ASCII
    $entries = foreach($name in @('YakRelayTransportCheck.exe','yakrelay.exe','YakRelayTray.exe','install-client.ps1','VERSION','check-windows-transport-security.ps1','WINDOWS_TRANSPORT_SECURITY.md','prepare-windows-openssh.ps1','start-ssh-pilot.ps1','Install-YakRelay.cmd','WINDOWS_SETUP.md')){
        $hash=(Get-FileHash -LiteralPath (Join-Path $out $name) -Algorithm SHA256).Hash.ToLowerInvariant()
        "$hash  $name"
    }
    Set-Content -LiteralPath (Join-Path $out 'SHA256SUMS') -Value $entries -Encoding ASCII
    Write-Output "Package: $out"
} finally { Pop-Location }
