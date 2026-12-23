@echo off
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0Sign-Out-All.ps1" %*
set "RC=%ERRORLEVEL%"
echo.
pause
exit /b %RC%
