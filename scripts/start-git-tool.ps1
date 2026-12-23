# Builds the YakRelay Git window or command line when its source changed. See docs/GIT_TOOL_HE.md.
# Without options it opens the window. -Cli prints the path of the command line program instead.
[CmdletBinding()]
param([switch]$InstallShortcut, [switch]$NoLaunch, [switch]$Cli)
$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot

function Get-Tool([string]$name, [string]$target, [string[]]$files) {
    $sources = $files | ForEach-Object { Join-Path $repo "desktop\windows\$_" }
    # A new source gets its own folder, so an open window never blocks an update.
    $id = ($sources | ForEach-Object { (Get-FileHash -LiteralPath $_ -Algorithm SHA256).Hash.Substring(0, 6) }) -join ''
    $out = Join-Path $repo "dist\git-tool\$($id.ToLowerInvariant())"
    $exe = Join-Path $out "$name.exe"
    if (Test-Path -LiteralPath $exe) { return $exe }
    $csc = Join-Path $env:WINDIR 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
    if (!(Test-Path -LiteralPath $csc)) { throw 'Windows .NET Framework C# compiler required' }
    New-Item -ItemType Directory -Force -Path $out | Out-Null
    $temp = Join-Path $out "$name.$PID.tmp.exe"
    $options = @('/nologo', "/target:$target", '/optimize+', '/platform:anycpu', '/codepage:65001', "/out:$temp", '/r:System.dll', '/r:System.Core.dll', '/r:System.Drawing.dll', '/r:System.Windows.Forms.dll')
    $icon = Join-Path $env:ProgramFiles 'Git\mingw64\share\git\git-for-windows.ico'
    if (Test-Path -LiteralPath $icon) { $options += "/win32icon:$icon" }
    $messages = & $csc $options $sources | Out-String
    if ($LASTEXITCODE) { throw "Build failed:`n$messages" }
    Move-Item -LiteralPath $temp -Destination $exe -Force
    return $exe
}

try {
    if ($Cli) { return (Get-Tool 'YakRelayGitCli' 'exe' @('GitEngine.cs', 'GitRelease.cs', 'GitText.cs', 'GitCli.cs')) }
    $exe = Get-Tool 'YakRelayGit' 'winexe' @('GitEngine.cs', 'GitRelease.cs', 'GitText.cs', 'GitWindow.cs')
    if ($InstallShortcut) {
        $desktop = [Environment]::GetFolderPath('DesktopDirectory')
        if (!(Test-Path -LiteralPath $desktop -PathType Container)) { throw 'Desktop folder unavailable' }
        $shortcut = (New-Object -ComObject WScript.Shell).CreateShortcut((Join-Path $desktop 'YakRelay Git.lnk'))
        $shortcut.TargetPath = Join-Path $repo 'YakRelay-Git.cmd'
        $shortcut.WorkingDirectory = $repo
        $shortcut.WindowStyle = 7
        $shortcut.IconLocation = "$exe,0"
        $shortcut.Description = 'YakRelay Git'
        $shortcut.Save()
    }
    if (!$NoLaunch) { Start-Process -FilePath $exe -ArgumentList ('"{0}"' -f $repo) -WorkingDirectory $repo }
} catch {
    if ($Cli) { [Console]::Error.WriteLine($_.Exception.Message); exit 1 }
    Add-Type -AssemblyName System.Windows.Forms
    [void][Windows.Forms.MessageBox]::Show($_.Exception.Message, 'YakRelay Git', 'OK', 'Error')
    exit 1
}
