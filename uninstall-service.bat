@echo off
setlocal
cd /d "%~dp0"

net session >nul 2>&1
if errorlevel 1 (
  echo.
  echo This must be run as Administrator.
  echo Right-click uninstall-service.bat and choose "Run as administrator".
  echo.
  pause
  exit /b 1
)

set "PROG=bin\sbs-server-windows-amd64.exe"
if /i "%PROCESSOR_ARCHITECTURE%"=="ARM64" if exist "bin\sbs-server-windows-arm64.exe" set "PROG=bin\sbs-server-windows-arm64.exe"
if not exist "%PROG%" ( echo The server program %PROG% is missing from this folder. & pause & exit /b 1 )

echo Removing the "SBS Management Tool" Windows service...
"%PROG%" -service uninstall -app "%~dp0."

echo.
echo Done. Your saved switches and history were left in place in this folder.
echo To run the app interactively instead, use start.bat.
echo.
pause
