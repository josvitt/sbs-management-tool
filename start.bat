@echo off
setlocal

cd /d "%~dp0"

REM Starts the app with no window of its own: the Go program in bin\ with
REM -tray, which hands over to a copy in daemon\ (an update renames bin\,
REM which Windows refuses while a program in it runs) and puts an icon in
REM the notification area, by the clock. Right-click the icon for the
REM dashboard, the logs, starting at sign-in, the service and Quit.
REM This window closes by itself.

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

start "" "%PROG%" -tray -open -app "%~dp0."
