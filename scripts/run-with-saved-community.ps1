# Run a probe or switch test with the SNMP write community saved once by
# Windows DPAPI (see the one-time setup), without it ever being shown or
# written anywhere else. Windows PowerShell 5 compatible.
#
#   powershell -ExecutionPolicy Bypass -File scripts\run-with-saved-community.ps1 192.168.98.253 scripts\probe-sntp-snmpv3.js
param(
  [Parameter(Mandatory = $true)][string]$SwitchHost,
  [Parameter(Mandatory = $true)][string]$Script,
  [Parameter(ValueFromRemainingArguments = $true)][string[]]$Rest
)
$f = Join-Path $env:LOCALAPPDATA ("sbs-management-tool\switch-$SwitchHost.cred")
if (-not (Test-Path $f)) { Write-Host "No saved community at $f. Run the one-time setup first."; exit 3 }
$sec = Get-Content $f | ConvertTo-SecureString
$ptr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($sec)
try {
  $env:SBS_COMM = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($ptr)
  node $Script $SwitchHost @Rest
  $code = $LASTEXITCODE
} finally {
  [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($ptr)
  Remove-Item Env:SBS_COMM -ErrorAction SilentlyContinue
  Remove-Variable sec, ptr -ErrorAction SilentlyContinue
}
exit $code
