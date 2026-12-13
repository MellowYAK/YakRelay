@echo off
powershell.exe -NoProfile -File "%~dp0install-client.ps1" -PrepareSSH -Launch
if errorlevel 1 (
  echo YakRelay setup did not finish. Review the message above.
  pause
)
