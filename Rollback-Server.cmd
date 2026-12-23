@echo off
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0Rollback-Server.ps1" %*
set "RC=%ERRORLEVEL%"
echo.
pause
exit /b %RC%
