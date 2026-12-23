@echo off
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0Login-Status.ps1" %*
set "RC=%ERRORLEVEL%"
echo.
pause
exit /b %RC%
