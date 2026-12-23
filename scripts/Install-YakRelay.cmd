@echo off
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0install-client.ps1" -Launch
if errorlevel 1 (
  echo YakRelay setup did not finish. Review the message above.
  pause
)
