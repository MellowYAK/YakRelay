# Builds the YakRelay Git window when its source changed, then opens it. See docs/GIT_TOOL_HE.md.
[CmdletBinding()]
param([switch]$InstallShortcut, [switch]$NoLaunch)
$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot
try {
    $sources = @('GitEngine.cs', 'GitText.cs', 'GitWindow.cs') | ForEach-Object { Join-Path $repo "desktop\windows\$_" }
    # A new source gets its own folder, so an open window never blocks an update.
    $id = ($sources | ForEach-Object { (Get-FileHash -LiteralPath $_ -Algorithm SHA256).Hash.Substring(0, 6) }) -join ''
    $out = Join-Path $repo "dist\git-tool\$($id.ToLowerInvariant())"
    $exe = Join-Path $out 'YakRelayGit.exe'
    if (!(Test-Path -LiteralPath $exe)) {
        $csc = Join-Path $env:WINDIR 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
        if (!(Test-Path -LiteralPath $csc)) { throw 'Windows .NET Framework C# compiler required' }
        New-Item -ItemType Directory -Force -Path $out | Out-Null
        $temp = Join-Path $out 'YakRelayGit.tmp.exe'
        $options = @('/nologo', '/target:winexe', '/optimize+', '/platform:anycpu', '/codepage:65001', "/out:$temp", '/r:System.dll', '/r:System.Core.dll', '/r:System.Drawing.dll', '/r:System.Windows.Forms.dll')
        $icon = Join-Path $env:ProgramFiles 'Git\mingw64\share\git\git-for-windows.ico'
        if (Test-Path -LiteralPath $icon) { $options += "/win32icon:$icon" }
        $messages = & $csc $options $sources | Out-String
        if ($LASTEXITCODE) { throw "Build failed:`n$messages" }
        Move-Item -LiteralPath $temp -Destination $exe -Force
    }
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
    Add-Type -AssemblyName System.Windows.Forms
    [void][Windows.Forms.MessageBox]::Show($_.Exception.Message, 'YakRelay Git', 'OK', 'Error')
    exit 1
}
