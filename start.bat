@echo off
setlocal

cd /d "%~dp0"

REM Runs the app in a window of its own (no service, no Node): the Go program
REM in bin\ with -run, which starts the server, starts it again after an
REM update and stops on Ctrl+C. It runs from a copy in daemon\, because an
REM update renames bin\, which Windows refuses while a program in it runs.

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

if not exist daemon mkdir daemon
copy /y "%PROG%" "daemon\sbs-run.exe" >nul
if errorlevel 1 (
  echo.
  echo Could not copy %PROG% to daemon\sbs-run.exe. Is the app already running
  echo in another window? Close that window first, then run start.bat again.
  echo.
  pause
  exit /b 1
)

if "%PORT%"=="" set PORT=3000

echo.
echo Starting SBS Management Tool...
echo.

start "SBS Management Tool Server" cmd /k ""%~dp0daemon\sbs-run.exe" -run -app "%~dp0.""

timeout /t 2 /nobreak >nul
start "" "http://localhost:%PORT%"

echo SBS Management Tool is running in the "SBS Management Tool Server" window.
echo Close that window (or press Ctrl+C in it) to stop the server.
echo This window can be closed now.
