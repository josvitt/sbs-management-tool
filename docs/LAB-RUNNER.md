# The lab runner: live switch tests, unattended

The live switch tests (the lab program, `go/cmd/lab`; the tests are in
`go/internal/labtests`) run on the lab switch,
**192.168.98.253** (a Cisco C1300), from a GitHub Actions *self-hosted runner*
on a machine in the lab. Nobody has to watch: the run backs the switch up
first and puts it back afterwards, whatever happened in between.

The recorded-switch SNMP agent (`go/cmd/snmp-agent`) that the ordinary CI
tests use is not affected; it stays as it is.

## What a run does

The workflow is `.github/workflows/live-switch-tests.yml` (**Live switch
tests** in the Actions tab).

1. **Back up.** `lab backup` cancels any reboot left
   scheduled on the switch, saves running to startup if they differ (so a
   reboot brings back exactly what was there), and copies the running and
   startup configurations to a folder **on the runner machine**:
   `SBS_LAB_BACKUP_DIR\run-<run number>-<attempt>`. The newest 30 are kept.
2. **Run the tests**, one by one (`lab run`). After each one the
   switch's configurations are compared with the backup. A test that left
   anything different is named in the results, and the switch is put back
   before the next test: startup is copied back if it changed, then the
   switch is rebooted, which loads startup. If the switch cannot be put back,
   the run stops there.
3. **Put back**, always, even when a test failed or the run was cancelled
   (`lab restore`): one more compare, and the same put-back
   if anything differs. The run ends with RESTORED OK or NOT RESTORED.

The lab program refuses any address but `SBS_LAB_HOST` (192.168.98.253, set in the
workflow), so no other switch can be touched.

**What stays private.** This repository is public, so its job logs and
uploaded results can be read by anyone. The configurations never leave the
runner machine. The log names a changed line by its first two words only, and
by its first word alone when the line holds a password, key or community.
The full differences are kept next to the backup on the runner
(`diff-*.txt`). The tests' own results files (uploaded as `lab-results`,
kept 14 days) never contain the community.

**Which tests.** `all` is every test `lab list` names except
`ssh-host-key`, which replaces the switch's SSH host key and cannot be fully
undone. Name it to run it. A list is comma-separated, for example
`vlans,ports`. The one-off probes and recording tools of the Node days were
removed in 2.84.0; the last commit that had them is
[04e42b4](https://github.com/josvitt/sbs-management-tool/tree/04e42b4342179595feb523f5addc080f18c71bd0/scripts).
The Go read-out probes (`*-probe`, each used once to decode a feature that
has since shipped) were removed on 15 Dec 2026; the last commit that had them
is [0f718e2](https://github.com/josvitt/sbs-management-tool/tree/0f718e294388a588e62e8568e53ebc675f837446/go/internal/labtests).

## Starting a run

- **By hand:** Actions tab > **Live switch tests** > **Run workflow**, pick
  the branch, and type `all` or a list of test names.
- **From a Claude thread or the command line** (needs write access):

  ```
  gh api -X POST repos/josvitt/sbs-management-tool/actions/workflows/live-switch-tests.yml/dispatches \
    -f ref=<branch> -f 'inputs[tests]=vlans,ports'
  ```

Every test runs against the Go server, as the app ships
(`labkit` `StartApp`).

A `:flag` after the name (`maint:roundtrip`) adds
`--flag` to the test's arguments, for the steps a test runs only when asked.

Only one run uses the switch at a time; a second one waits for the first.

## Why fork pull requests can never run here

A self-hosted runner on a public repository is only safe if code from
strangers can never reach it. Anyone can open a pull request, and a pull
request can carry its own workflow files, so the workflow's own settings are
not enough. Three things keep it out:

1. **The workflow starts only by hand** (`workflow_dispatch`), which needs
   write access. It has no `pull_request` trigger.
2. **The runner refuses every other job before it starts.** Its job-started
   hook (`lab-runner/job-started-guard.ps1`, or `.sh` on Linux) lets a job
   run only if it is this repository's `live-switch-tests.yml`, started by
   push, by hand or on a schedule, all of which need write access. A pull
   request's job fails before any of its steps run. The hook lives outside
   the runner's work folder, where no job can change it.
3. **GitHub asks before running any outside contributor's workflow**
   (repository setting, step 5 below).

GitHub never gives repository secrets, such as the community, to a pull
request from a fork.

## Setting it up (Joe)

About 20 minutes. Pick an always-on machine in the lab that can reach
192.168.98.253. Ideally it is not your everyday PC, and it does **not run the
SBS Management Tool service**: the tests stop with "the app is running on this
PC" when the app answers on port 3000, and both need UDP port 69 for the
configuration copies. Windows is assumed below; Linux notes are at the end.

### Steps 1 to 3 in one go (Windows or Windows Server)

`lab-runner\install-runner.ps1` does steps 1 to 3 below by itself. On the
runner machine:

1. On GitHub: the repository > **Settings** > **Actions** > **Runners** >
   **New self-hosted runner**, and copy the token shown in the `config.cmd`
   line (good for one hour). Nothing else on that page is needed.
2. Open PowerShell **as Administrator** and run:

   ```powershell
   cd $env:TEMP
   foreach ($f in 'install-runner.ps1', 'job-started-guard.ps1') {
     Invoke-WebRequest -UseBasicParsing "https://raw.githubusercontent.com/josvitt/sbs-management-tool/main/lab-runner/$f" -OutFile $f
   }
   powershell -ExecutionPolicy Bypass -File .\install-runner.ps1 -Token <TOKEN>
   ```

It ends with the service running and tells you what is left (steps 4 and 5).
On a domain controller, which has no local accounts, the service runs as a
domain user, `sbs-lab-runner` (Domain Users only), which the script makes
with a long random password that only the service knows.
Running it again with a new token re-registers the runner.

The manual steps, for reference:

### 1. Make a folder for the lab files

In PowerShell **as Administrator**:

```powershell
New-Item -ItemType Directory -Force C:\sbs-lab, C:\sbs-lab\backups, C:\actions-runner
```

Copy `lab-runner\job-started-guard.ps1` from the repository to
`C:\sbs-lab\job-started-guard.ps1`.

### 2. Let the switch reach this machine over TFTP

The switch sends its configuration to the runner over TFTP (UDP 69). Allow it
from the lab switch only:

```powershell
New-NetFirewallRule -DisplayName "SBS lab switch TFTP" -Direction Inbound -Protocol UDP -RemoteAddress 192.168.98.253 -Action Allow
```

A switch that is the gateway of this machine's network sends from its address
on that network, not from the address the app reaches it by: allow that
address too (for lab .254 on the 192.168.10.0/24 network, 192.168.10.1). The
app's error for a copy that never arrived names it, and the lab test
`tftp-path-probe` lists the switch's addresses and routes.

**The test copy of the app's server.** Each lab test starts the app's Go
server, which receives the switch's TFTP copies, syslog and traps itself. On
Windows it is built at one fixed path,
`%LOCALAPPDATA%\sbs-management-tool\lab\sbs-server.exe` (or
`sbs-server-2.exe` beside it while another test runs the first). Windows
Firewall keys its program rules by path. When the server was built in a new
temp folder each run, Windows asked "allow access?" each time, and every
prompt left unanswered added a *block* rule for that program. A block rule
beats the UDP 69 allow rule above, so the copies never arrived (Joe's PC,
16 Dec 2026). Allow the fixed path once, from an admin PowerShell, scoped to
the lab switches:

```powershell
foreach ($n in 'sbs-server.exe', 'sbs-server-2.exe') {
  New-NetFirewallRule -DisplayName "SBS lab test server ($n)" -Direction Inbound -Action Allow -Profile Any `
    -Program "$env:LOCALAPPDATA\sbs-management-tool\lab\$n" -RemoteAddress 192.168.98.253,192.168.98.254,192.168.10.1
}
```

### 3. Install the runner as a Windows service

1. On GitHub: the repository > **Settings** > **Actions** > **Runners** >
   **New self-hosted runner** > **Windows**, x64. Keep that page open: it
   shows the download commands and a one-hour registration token.
2. In the same Administrator PowerShell, `cd C:\actions-runner` and run the
   page's **Download** commands (they download and unzip the runner).
3. Run the page's `config.cmd` command, adding the label and the service:

   ```powershell
   .\config.cmd --url https://github.com/josvitt/sbs-management-tool --token <TOKEN FROM THE PAGE> --labels sbs-lab --runasservice
   ```

   Press Enter for the runner group, give it a name such as `sbs-lab`, and
   keep the default work folder `_work`. When it asks for the service
   account, Enter keeps the default (NETWORK SERVICE), which is enough.
4. Tell the runner about the guard and the backup folder: create the file
   `C:\actions-runner\.env` with these two lines:

   ```
   ACTIONS_RUNNER_HOOK_JOB_STARTED=C:\sbs-lab\job-started-guard.ps1
   SBS_LAB_BACKUP_DIR=C:\sbs-lab\backups
   ```

5. Give the service account the backup folder, then restart the service so it
   reads `.env`:

   ```powershell
   icacls C:\sbs-lab\backups /grant "NT AUTHORITY\NETWORK SERVICE:(OI)(CI)M"
   Get-Service actions.runner.* | Restart-Service
   ```

On GitHub, **Settings** > **Actions** > **Runners** should now list the
runner as **Idle** with the labels `self-hosted`, `Windows`, `X64`, `sbs-lab`.

### 4. Add the community as a secret

The repository > **Settings** > **Secrets and variables** > **Actions** >
**New repository secret**:

- Name: `SBS_LAB_COMMUNITY`
- Secret: the lab switch's read-write SNMP community

GitHub hides it in logs, and the scripts print `<C>` in its place.

### 5. Require approval for outside contributors' workflows

The repository > **Settings** > **Actions** > **General** > **Approval for
running fork pull request workflows from contributors** > **Require approval
for all external contributors** > **Save**.

### 6. Try it

Actions > **Live switch tests** > **Run workflow**, branch `main`, tests
`logs` (a short one). It should end with the summary table, `PASSED`, and
`RESTORED OK`.

### On Linux instead

Same steps, with these changes: run the runner's Linux commands from the
same GitHub page, then `sudo ./svc.sh install <user>` and
`sudo ./svc.sh start`; copy `lab-runner/job-started-guard.sh` to
`/opt/sbs-lab/` and point `ACTIONS_RUNNER_HOOK_JOB_STARTED` at it in the
runner's `.env`; and let an ordinary user receive on UDP 69:

```sh
echo 'net.ipv4.ip_unprivileged_port_start=69' | sudo tee /etc/sysctl.d/90-sbs-lab-tftp.conf
sudo sysctl --system
```

## When a run says NOT RESTORED

The switch did not match the backup even after a reboot. The step's log says
which lines differ (first words only); the full lines are in
`diff-*.txt` next to the backup on the runner machine, and the backup itself
is `running.cfg` and `startup.cfg` there. Rebooting the switch loads the
backed-up startup; anything that is not in the configuration (an SSH host
key, a certificate, a file on flash) is not covered by the backup.

## Proven on the lab switch

5 Dec 2026, .253 (C1300-24MGP-4X), from the Windows PC with the scripts of the time run by
hand: the backup saved running to startup (it had unsaved changes) and copied
both, 171 lines each, in about 9 s; a compare read SAME AS THE BACKUP;
`lab-run.js --tests=logs` passed 10 of 10 checks with the switch as backed up
afterwards; a restore with nothing changed ended RESTORED OK without a
reboot. Then sysContact was changed over SNMP and not saved: the restore
named the changed line (`snmp-server contact …`, value hidden), rebooted the
switch, which was back after 130 s, and ended RESTORED OK with the original
contact, 182 s in all. Running read after the reboot matched the backup
exactly, so a reboot is a clean put-back on this firmware (4.1.9.92).
