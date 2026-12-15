# Run a switch test of the Go lab program (go/cmd/lab) with the SNMP write
# community saved once by Windows DPAPI (see the one-time setup), without
# it ever being shown or written anywhere else. Needs Go. Windows
# PowerShell 5 compatible.
#
#   powershell -ExecutionPolicy Bypass -File scripts\run-with-saved-community.ps1 192.168.98.253 system
param(
  [Parameter(Mandatory = $true)][string]$SwitchHost,
  [Parameter(Mandatory = $true)][string]$Test,
  [Parameter(ValueFromRemainingArguments = $true)][string[]]$Rest
)
$f = Join-Path $env:LOCALAPPDATA ("sbs-management-tool\switch-$SwitchHost.cred")
if (-not (Test-Path $f)) { Write-Host "No saved community at $f. Run the one-time setup first."; exit 3 }
try { $sec = Get-Content $f | ConvertTo-SecureString -ErrorAction Stop }
catch { Write-Host "The saved community at $f cannot be opened on this account. Run the one-time setup again."; exit 3 }
$ptr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($sec)
try {
  $env:SBS_COMM = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($ptr)
  Push-Location (Join-Path $PSScriptRoot '..\go')
  try {
    go run ./cmd/lab test $Test $SwitchHost @Rest
    $code = $LASTEXITCODE
  } finally { Pop-Location }
} finally {
  [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($ptr)
  Remove-Item Env:SBS_COMM -ErrorAction SilentlyContinue
  Remove-Variable sec, ptr -ErrorAction SilentlyContinue
}
exit $code
