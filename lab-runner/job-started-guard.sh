#!/usr/bin/env bash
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
# its work folder, but not here), e.g. /opt/sbs-lab/job-started-guard.sh.
set -u
REPO="josvitt/sbs-management-tool"
WORKFLOW="$REPO/.github/workflows/live-switch-tests.yml@"

refuse() { echo "Lab runner guard: refused. $1" >&2; exit 1; }

[ "${GITHUB_REPOSITORY:-}" = "$REPO" ] || refuse "Repository '${GITHUB_REPOSITORY:-?}' is not $REPO."
case "${GITHUB_EVENT_NAME:-}" in
  push|workflow_dispatch|schedule) ;;
  *) refuse "Event '${GITHUB_EVENT_NAME:-?}' may not run here (only push, workflow_dispatch and schedule)." ;;
esac
case "${GITHUB_WORKFLOW_REF:-}" in
  "$WORKFLOW"*) ;;
  *) refuse "Workflow '${GITHUB_WORKFLOW_REF:-?}' is not the live switch test workflow." ;;
esac
# A fork's commits never arrive as a push to this repository, but say so
# plainly if the payload ever names a fork.
if [ -n "${GITHUB_EVENT_PATH:-}" ] && [ -f "$GITHUB_EVENT_PATH" ] && grep -q '"fork": *true' "$GITHUB_EVENT_PATH"; then
  refuse "The event comes from a fork."
fi
echo "Lab runner guard: allowed (${GITHUB_EVENT_NAME} by ${GITHUB_ACTOR:-?} on ${GITHUB_REF:-?})."
