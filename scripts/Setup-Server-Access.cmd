@echo off
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0setup-server-access.ps1"
set "RC=%ERRORLEVEL%"
echo.
pause
exit /b %RC%
