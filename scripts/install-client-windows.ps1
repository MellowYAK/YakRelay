[CmdletBinding()]
param([string]$PackageDir = $PSScriptRoot, [switch]$Launch, [switch]$PrepareSSH)
$ErrorActionPreference = 'Stop'
$PackageDir = (Resolve-Path -LiteralPath $PackageDir).Path
$version=(Get-Content -LiteralPath (Join-Path $PackageDir 'VERSION') -Raw).Trim()
if ($version -notmatch '^[0-9]+\.[0-9]+\.[0-9]+(?:-[a-z0-9.]+)?$') { throw 'Invalid version' }
$root=Join-Path $env:LOCALAPPDATA 'YakRelayClient'
$release=Join-Path $root "releases\$version"
$desktop=[Environment]::GetFolderPath('DesktopDirectory')
if (!(Test-Path -LiteralPath $desktop -PathType Container)) { throw 'Desktop folder unavailable' }
$link=Join-Path $desktop 'YakRelay.lnk'
$files=@('YakRelayTransportCheck.exe','yakrelay.exe','YakRelayTray.exe','install-client.ps1','VERSION','check-windows-transport-security.ps1','WINDOWS_TRANSPORT_SECURITY.md','prepare-windows-openssh.ps1','start-ssh-pilot.ps1','Install-YakRelay.cmd','WINDOWS_SETUP.md')
$manifest=@{}
foreach($line in Get-Content -LiteralPath (Join-Path $PackageDir 'SHA256SUMS')){
    if($line -notmatch '^([0-9a-f]{64})  (YakRelayTransportCheck\.exe|yakrelay\.exe|YakRelayTray\.exe|install-client\.ps1|VERSION|check-windows-transport-security\.ps1|WINDOWS_TRANSPORT_SECURITY\.md|prepare-windows-openssh\.ps1|start-ssh-pilot\.ps1|Install-YakRelay\.cmd|WINDOWS_SETUP\.md)$'){throw 'Invalid package manifest'}
    if($manifest.ContainsKey($Matches[2])){throw 'Duplicate manifest entry'}
    $manifest[$Matches[2]]=$Matches[1]
}
foreach($name in $files){
    if (!$manifest.ContainsKey($name) -or (Get-FileHash -LiteralPath (Join-Path $PackageDir $name) -Algorithm SHA256).Hash.ToLowerInvariant() -ne $manifest[$name]) { throw 'Package hash mismatch' }
}
$ws=New-Object -ComObject WScript.Shell
if(Test-Path -LiteralPath $link){
    $existing=$ws.CreateShortcut($link)
    if(!$existing.TargetPath.StartsWith($root+'\releases\',[StringComparison]::OrdinalIgnoreCase)){throw 'An unrelated desktop shortcut already exists; not replacing it'}
}
if(Test-Path -LiteralPath $release){
    foreach($name in $files){
        if((Get-FileHash -LiteralPath (Join-Path $release $name) -Algorithm SHA256).Hash.ToLowerInvariant() -ne $manifest[$name]){throw 'Existing release differs; install a new version'}
    }
}else{
    $stage=Join-Path $root ("stage-"+[guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Force -Path $stage | Out-Null
    try {
        foreach($name in $files){Copy-Item -LiteralPath (Join-Path $PackageDir $name) -Destination (Join-Path $stage $name)}
        Copy-Item -LiteralPath (Join-Path $PackageDir 'SHA256SUMS') -Destination $stage
        Set-Content -LiteralPath (Join-Path $stage 'installed-at.txt') -Value ([DateTimeOffset]::UtcNow.ToString("o")) -Encoding ASCII
        New-Item -ItemType Directory -Force -Path (Split-Path -Parent $release) | Out-Null
        Move-Item -LiteralPath $stage -Destination $release
    }finally{if(Test-Path -LiteralPath $stage){Remove-Item -LiteralPath $stage -Recurse -Force}}
}
$target=Join-Path $release 'YakRelayTray.exe'
$shortcut=$ws.CreateShortcut($link)
$shortcut.TargetPath=$target
$shortcut.WorkingDirectory=$release
$shortcut.Description='YakRelay local MCP management client'
$shortcut.IconLocation=$target+',0'
$shortcut.Save()
$check=$ws.CreateShortcut($link)
if($check.TargetPath -ne $target){throw 'Shortcut verification failed'}
Write-Output "Installed: $release"
Write-Output "Desktop shortcut: $link"
if($PrepareSSH){
    $checker=Join-Path $release 'prepare-windows-openssh.ps1'
    & powershell.exe -NoProfile -File $checker
    $code=$LASTEXITCODE
    if($code -eq 3){
        $answer=Read-Host 'Install official Windows OpenSSH Client now? Requires Windows administrator approval [y/N]'
        if($answer -match '^(y|yes)$'){
            & powershell.exe -NoProfile -File $checker -InstallMissing
            $code=$LASTEXITCODE
        }
    }
    if($code -ne 0){Write-Warning 'Dashboard installed; optional SSH pilot unavailable. See WINDOWS_SETUP.md.'}
}
if($Launch){Start-Process -FilePath $target -WorkingDirectory $release}
