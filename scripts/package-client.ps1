# Checks the source, builds the Windows client with build-client-windows.ps1 and packs it for a GitHub release.
# Installs nothing and uploads nothing. Used by the YakRelay Git tool; see docs/GIT_TOOL_HE.md.
[CmdletBinding()]
param()
$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot
$work = Join-Path ([IO.Path]::GetTempPath()) ('yakrelay-package-' + [guid]::NewGuid().ToString('N'))
Push-Location $repo
try {
    $version = (Get-Content -LiteralPath 'VERSION' -Raw).Trim()
    $wanted = (Get-Content -LiteralPath 'build\locks\go.json' -Raw | ConvertFrom-Json).version
    $go = Join-Path $repo ".tools\go$wanted\go\bin\go.exe"
    if (!(Test-Path -LiteralPath $go)) {
        $found = Get-Command go.exe -ErrorAction SilentlyContinue
        if (!$found) { throw "Go $wanted was not found. Extract it to .tools\go$wanted (see build\locks\go.json)." }
        $go = $found.Source
    }
    $env:GOTOOLCHAIN = 'local'
    $env:GOCACHE = Join-Path $repo '.cache\go-build'; $env:GOMODCACHE = Join-Path $repo '.cache\go-mod'
    $actual = (& $go version | Out-String).Trim()
    if ($actual -notmatch "^go version go$([regex]::Escape($wanted)) ") { throw "Go $wanted is required, found: $actual" }

    New-Item -ItemType Directory -Path $work | Out-Null
    Write-Output 'Checking the source (go vet, go test)...'
    $checks = foreach ($c in @(@('vet', 'vet ./...'), @('test', 'test -count=1 ./...'))) {
        $p = Start-Process -FilePath $go -ArgumentList $c[1] -NoNewWindow -PassThru -RedirectStandardOutput "$work\$($c[0]).out" -RedirectStandardError "$work\$($c[0]).err"
        [void]$p.Handle # keeps the exit code readable
        @{ Name = $c[0]; Process = $p }
    }
    foreach ($c in $checks) {
        $c.Process.WaitForExit()
        if ($c.Process.ExitCode) {
            Get-Content -LiteralPath "$work\$($c.Name).out", "$work\$($c.Name).err" | Where-Object { $_ -notmatch '^(ok|\?)\s' } | Select-Object -Last 40
            throw "go $($c.Name) failed. No package was created."
        }
    }

    Write-Output "Building the Windows client $version..."
    & (Join-Path $PSScriptRoot 'build-client-windows.ps1') -GoExe $go
    $name = "YakRelay-$version-windows-amd64.zip"
    $zip = Join-Path $repo "dist\$name"
    $temp = Join-Path $work $name
    Compress-Archive -Path (Join-Path $repo "dist\windows-client-$version\*") -DestinationPath $temp
    Move-Item -LiteralPath $temp -Destination $zip -Force
    $hash = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash.ToLowerInvariant()
    [IO.File]::WriteAllText("$zip.sha256", "$hash  $name`n", (New-Object Text.UTF8Encoding $false))
    Write-Output "Packed: dist\$name"
} catch {
    [Console]::Error.WriteLine($_.Exception.Message)
    exit 1
} finally {
    Pop-Location
    if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }
}
