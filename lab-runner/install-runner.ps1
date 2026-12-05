# Sets up the lab runner on a Windows machine (Windows Server or Windows 10/11)
# in one go: docs/LAB-RUNNER.md, steps 1 to 3. Run it in PowerShell as
# Administrator, with the registration token from GitHub (Settings > Actions >
# Runners > New self-hosted runner; it is good for one hour):
#
#   powershell -ExecutionPolicy Bypass -File install-runner.ps1 -Token <TOKEN>
#
# It makes C:\sbs-lab (the runner guard and the backups) and C:\actions-runner
# (the runner), allows TFTP from the lab switch only through the firewall,
# downloads the current GitHub Actions runner, registers it for this
# repository with the label sbs-lab, installs it as a Windows service, and
# points it at the guard and the backup folder. Running it again replaces the
# runner's registration and leaves the backups alone.
#
# The runner service runs as NETWORK SERVICE, except on a domain controller,
# which has no local accounts: there it runs as the domain user
# sbs-lab-runner (an ordinary Domain Users member, made here if it does not
# exist, with a long random password that is given only to the service).
# -ServiceAccount DOMAIN\user picks another account; its password is asked.
#
# Windows PowerShell 5 compatible.
param(
  [Parameter(Mandatory = $true)][string]$Token,
  [string]$ServiceAccount = '',
  [string]$Name = 'sbs-lab',
  [string]$Ref = 'main',
  [string]$LabSwitch = '192.168.98.253',
  [string]$RunnerDir = 'C:\actions-runner',
  [string]$LabDir = 'C:\sbs-lab'
)
$ErrorActionPreference = 'Stop'
$Repo = 'josvitt/sbs-management-tool'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$ProgressPreference = 'SilentlyContinue'

function Step([string]$m) { Write-Host ''; Write-Host "== $m" -ForegroundColor Cyan }

$admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin) { throw 'Run this in PowerShell as Administrator.' }

Step 'Service account'
$isDC = (Get-CimInstance Win32_ComputerSystem).DomainRole -ge 4
$ServicePassword = $null
if ($ServiceAccount) {
  $sec = Read-Host "Password for $ServiceAccount" -AsSecureString
  $ServicePassword = [Runtime.InteropServices.Marshal]::PtrToStringBSTR([Runtime.InteropServices.Marshal]::SecureStringToBSTR($sec))
} elseif ($isDC) {
  Import-Module ActiveDirectory
  $user = 'sbs-lab-runner'
  $bytes = New-Object byte[] 24
  [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
  $ServicePassword = ([BitConverter]::ToString($bytes) -replace '-', '') + 'aA1!'
  $secPw = ConvertTo-SecureString $ServicePassword -AsPlainText -Force
  if (Get-ADUser -Filter "SamAccountName -eq '$user'" -ErrorAction SilentlyContinue) {
    Set-ADAccountPassword -Identity $user -Reset -NewPassword $secPw
    Write-Host "Domain user $user exists; gave it a new random password"
  } else {
    New-ADUser -Name $user -SamAccountName $user -AccountPassword $secPw -Enabled $true -PasswordNeverExpires $true `
      -CannotChangePassword $true -Description 'Runs the SBS lab GitHub Actions runner service'
    Write-Host "Made domain user $user (Domain Users only)"
  }
  $ServiceAccount = "$((Get-ADDomain).NetBIOSName)\$user"
}
$Grantee = if ($ServiceAccount) { $ServiceAccount } else { 'NT AUTHORITY\NETWORK SERVICE' }
Write-Host "The runner service will run as $Grantee"

Step 'Folders'
$Backups = Join-Path $LabDir 'backups'
New-Item -ItemType Directory -Force $LabDir, $Backups, $RunnerDir | Out-Null
Write-Host "$LabDir, $Backups, $RunnerDir"

Step 'The runner guard'
$Guard = Join-Path $LabDir 'job-started-guard.ps1'
$local = Join-Path $PSScriptRoot 'job-started-guard.ps1'
if ($PSScriptRoot -and (Test-Path $local)) {
  Copy-Item $local $Guard -Force
  Write-Host "Copied from $local"
} else {
  Invoke-WebRequest -UseBasicParsing "https://raw.githubusercontent.com/$Repo/$Ref/lab-runner/job-started-guard.ps1" -OutFile $Guard
  Write-Host "Downloaded from $Repo@$Ref"
}
# Only Administrators may change it; the runner service only reads it.
icacls $Guard /inheritance:r /grant:r 'BUILTIN\Administrators:F' 'NT AUTHORITY\SYSTEM:F' "${Grantee}:RX" | Out-Null
icacls $Backups /grant "${Grantee}:(OI)(CI)M" | Out-Null

Step 'Firewall: TFTP from the lab switch only'
$rule = 'SBS lab switch TFTP'
if (-not (Get-NetFirewallRule -DisplayName $rule -ErrorAction SilentlyContinue)) {
  New-NetFirewallRule -DisplayName $rule -Direction Inbound -Protocol UDP -RemoteAddress $LabSwitch -Action Allow | Out-Null
  Write-Host "Added: inbound UDP from $LabSwitch"
} else { Write-Host 'Already there' }

Step 'Can this machine reach the lab switch?'
if (Test-Connection -ComputerName $LabSwitch -Count 2 -Quiet) { Write-Host "$LabSwitch answers ping" }
else { Write-Warning "$LabSwitch does not answer ping from here. The tests need it to answer SNMP (UDP 161)." }

Step 'Download the GitHub Actions runner'
$release = Invoke-RestMethod -UseBasicParsing 'https://api.github.com/repos/actions/runner/releases/latest'
$asset = $release.assets | Where-Object { $_.name -like 'actions-runner-win-x64-*.zip' } | Select-Object -First 1
if (-not $asset) { throw 'Could not find the Windows x64 runner in the latest release.' }
$zip = Join-Path $env:TEMP $asset.name
Invoke-WebRequest -UseBasicParsing $asset.browser_download_url -OutFile $zip
Write-Host "$($asset.name) ($($release.tag_name))"

Push-Location $RunnerDir
try {
  if (Test-Path '.\.runner') {
    # Registered before: drop the local registration and its service. The new
    # registration below takes over the same name on GitHub (--replace).
    Step 'Remove the earlier local registration'
    Get-Service "actions.runner.*" -ErrorAction SilentlyContinue | ForEach-Object {
      Stop-Service $_.Name -ErrorAction SilentlyContinue
      sc.exe delete $_.Name | Out-Null
    }
    Remove-Item -Force -ErrorAction SilentlyContinue .\.runner, .\.credentials, .\.credentials_rsaparams, .\.service
  }
  Expand-Archive -Path $zip -DestinationPath $RunnerDir -Force

  Step 'Register the runner and install the service'
  $cfg = @('--unattended', '--url', "https://github.com/$Repo", '--token', $Token, '--name', $Name,
    '--labels', 'sbs-lab', '--work', '_work', '--runasservice', '--replace')
  if ($ServiceAccount) { $cfg += @('--windowslogonaccount', $ServiceAccount, '--windowslogonpassword', $ServicePassword) }
  & .\config.cmd @cfg
  if ($LASTEXITCODE -ne 0) { throw "config.cmd failed (exit $LASTEXITCODE). Read the lines above; for an expired token, get a new one and run this again." }

  Step 'Point the runner at the guard and the backup folder'
  Set-Content -Path (Join-Path $RunnerDir '.env') -Encoding ASCII -Value @(
    "ACTIONS_RUNNER_HOOK_JOB_STARTED=$Guard",
    "SBS_LAB_BACKUP_DIR=$Backups"
  )
  Get-Content (Join-Path $RunnerDir '.env')
  Get-Service "actions.runner.*" | Restart-Service
  Get-Service "actions.runner.*" | Format-Table -AutoSize Name, Status
} finally { Pop-Location }

Write-Host ''
Write-Host 'Done. On GitHub, Settings > Actions > Runners should list the runner as Idle with the label sbs-lab.' -ForegroundColor Green
if ($isDC -and -not $PSBoundParameters.ContainsKey('ServiceAccount')) {
  Write-Host "On a domain controller, the 'Log on as a service' right that config.cmd gave $ServiceAccount can be taken away by the Default Domain Controllers Policy at the next policy refresh. If the runner shows Offline later, add $ServiceAccount to that right in the policy (Group Policy Management)."
}
Write-Host 'Still to do on GitHub (docs/LAB-RUNNER.md, steps 4 and 5): the secret SBS_LAB_COMMUNITY, and approval for external contributors.'
