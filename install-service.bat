@echo off
setlocal
cd /d "%~dp0"

REM Installs the "SBS Management Tool" Windows service: the Go program in
REM bin\ copies itself to daemon\sbs-service.exe and registers that copy
REM (go\internal\service). Node is not needed. An older service of this folder
REM (the one that ran through Node) is removed first; your data stays.

REM --- Must run elevated: creating a Windows service needs Administrator. ---
net session >nul 2>&1
if errorlevel 1 (
  echo.
  echo This installer must be run as Administrator.
  echo Right-click install-service.bat and choose "Run as administrator", then try again.
  echo.
  pause
  exit /b 1
)

REM The program built for this PC; Windows on Arm runs the x64 one.
set "PROG=bin\sbs-server-windows-amd64.exe"
if /i "%PROCESSOR_ARCHITECTURE%"=="ARM64" if exist "bin\sbs-server-windows-arm64.exe" set "PROG=bin\sbs-server-windows-arm64.exe"
if not exist "%PROG%" (
  echo.
  echo The server program %PROG% is missing from this folder.
  echo Download the release again from GitHub and unpack the whole folder.
  echo In a copy of the source, build it first with: npm run build:server
  echo.
  pause
  exit /b 1
)

REM It runs from a copy in daemon\ (kept by every update): the service may
REM swap in an update as soon as it starts, which renames bin\, and Windows
REM refuses that while a program in bin\ is still running.
if not exist daemon mkdir daemon
copy /y "%PROG%" "daemon\sbs-install.exe" >nul
if errorlevel 1 (
  echo.
  echo Could not copy %PROG% to daemon\sbs-install.exe - see above.
  echo.
  pause
  exit /b 1
)

echo.
"daemon\sbs-install.exe" -service install -app "%~dp0."
if errorlevel 1 (
  echo.
  echo Something went wrong - see the messages above.
  echo.
  pause
  exit /b 1
)

echo.
echo ------------------------------------------------------------------
echo The service is running.
echo.
echo   1. Open the dashboard:  http://localhost:3000  (or run open-ui.bat)
echo   2. Add your switches and credentials in the browser.
echo.
echo The service runs in the background (no window), starts automatically on
echo boot, and keeps collecting from your switches even with no browser open.
echo Enter credentials through the web UI, not by editing files - the service
echo owns the encrypted store and keeps it across reboots.
echo ------------------------------------------------------------------
echo.
pause
