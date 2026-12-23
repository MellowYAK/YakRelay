@echo off
setlocal DisableDelayedExpansion
set "TOOL="
for /f "usebackq delims=" %%E in (`powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\start-git-tool.ps1" -Cli`) do set "TOOL=%%E"
if not defined TOOL exit /b 1
"%TOOL%" "%~dp0." %*
exit /b %ERRORLEVEL%
