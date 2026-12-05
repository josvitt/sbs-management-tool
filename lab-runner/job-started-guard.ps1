# Runs on the lab runner before every job (ACTIONS_RUNNER_HOOK_JOB_STARTED in
# the runner's .env; docs/LAB-RUNNER.md). A job that fails this check fails
# before any of its steps run, so nothing it carries reaches this machine or
# the lab switch.
#
# Allowed: the live switch test workflow of this repository, started by a
# push, by hand (workflow_dispatch) or on a schedule. All three need write
# access to the repository. Refused: everything else, above all pull requests, which on a
# public repository anyone can open, with any workflow file in them.
#
# Copy this file OUTSIDE the runner's work folder (a job can change files in
# its work folder, but not here), e.g. C:\sbs-lab\job-started-guard.ps1.
$ErrorActionPreference = 'Stop'
$Repo = 'josvitt/sbs-management-tool'
$Workflow = "$Repo/.github/workflows/live-switch-tests.yml@"

function Refuse([string]$why) {
  [Console]::Error.WriteLine("Lab runner guard: refused. $why")
  exit 1
}

if ($env:GITHUB_REPOSITORY -ne $Repo) { Refuse "Repository '$($env:GITHUB_REPOSITORY)' is not $Repo." }
if (@('push', 'workflow_dispatch', 'schedule') -notcontains $env:GITHUB_EVENT_NAME) {
  Refuse "Event '$($env:GITHUB_EVENT_NAME)' may not run here (only push, workflow_dispatch and schedule)."
}
if (-not ("$($env:GITHUB_WORKFLOW_REF)".StartsWith($Workflow))) {
  Refuse "Workflow '$($env:GITHUB_WORKFLOW_REF)' is not the live switch test workflow."
}
if ($env:GITHUB_EVENT_PATH -and (Test-Path $env:GITHUB_EVENT_PATH)) {
  if ((Get-Content -Raw $env:GITHUB_EVENT_PATH) -match '"fork":\s*true') { Refuse 'The event comes from a fork.' }
}
Write-Output "Lab runner guard: allowed ($($env:GITHUB_EVENT_NAME) by $($env:GITHUB_ACTOR) on $($env:GITHUB_REF))."
exit 0
