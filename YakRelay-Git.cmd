@echo off
powershell.exe -NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File "%~dp0scripts\start-git-tool.ps1" %*
exit /b %ERRORLEVEL%
