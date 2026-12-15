package e2e

import (
	"sync"
	"testing"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/updater"
)

// The Updates window while an install runs. GitHub and the restart are
// not real here: the update routes answer from a script built with the
// server's own run bookkeeping (updater.NewRun), so the page sees the
// shapes the server sends.
const updFrom, updTo = "9.0.0", "9.1.0"

func updateStatus(extra map[string]any) map[string]any {
	s := map[string]any{
		"current": updFrom, "repo": "x/y", "settings": map[string]any{"autoCheck": true},
		"checkedAt": "2026-12-01T10:00:00Z", "checkError": nil,
		"latest":    map[string]any{"version": updTo, "tag": "v" + updTo, "name": "v" + updTo, "notes": "Notes for " + updTo, "publishedAt": "2026-12-01T09:00:00Z"},
		"available": true, "phase": "idle", "phaseError": nil, "lastOutcome": nil, "previous": nil, "progress": nil,
		"now": time.Now().UnixMilli(),
	}
	for k, v := range extra {
		s[k] = v
	}
	return s
}

// withEstimate is the run as the status route sends it.
func withEstimate(r *updater.Run) map[string]any {
	return map[string]any{
		"version": r.Version, "from": r.From, "startedAt": r.StartedAt, "endedAt": r.EndedAt, "state": r.State,
		"basis": r.Basis, "steps": r.Steps, "log": r.Log, "error": r.Error,
		"estimate": updater.Estimate(r, float64(time.Now().UnixMilli())),
	}
}

func one(f float64) *float64 { return &f }

func startInstall(p *Page) {
	p.GetByRole("button", Name(R(`^Updates`))).Click()
	p.GetByRole("button", Name("Install "+updTo+" and restart")).Click()
	p.GetByRole("button", Name(R(`^Tap again to `))).Click()
}

func TestUpdateInstallShowsStepsLogAndNewVersion(t *testing.T) {
	p := open(t)
	tr := updater.NewRun(updTo, updFrom, nil, nil, nil)
	tr.Line("Updating from " + updFrom + " to " + updTo)
	tr.Begin("download", "Downloading v"+updTo+" from GitHub")
	tr.Progress("download", nil, map[string]any{"bytes": 600000, "total": nil, "approx": false})
	// Each status read moves the script on one step; nil is the app away.
	script := []func() map[string]any{
		func() map[string]any {
			return updateStatus(map[string]any{"phase": "downloading", "progress": withEstimate(tr.Run)})
		},
		func() map[string]any {
			tr.Progress("download", one(1), map[string]any{"bytes": 1300000, "total": 1300000, "approx": false})
			tr.End("download", "")
			for _, id := range []string{"unpack", "verify"} {
				tr.Begin(id, "")
				tr.End(id, "")
			}
			tr.Begin("selfcheck", "Starting the new version's program once to check it runs here (-check)")
			tr.Line("SHA-256 matches GitHub")
			return updateStatus(map[string]any{"phase": "preparing", "progress": withEstimate(tr.Run)})
		},
		func() map[string]any {
			tr.End("selfcheck", "self-check ok: sbs-server ok windows/amd64")
			tr.Begin("restart", "")
			return updateStatus(map[string]any{"phase": "restarting", "progress": withEstimate(tr.Run)})
		},
		nil, nil,
		func() map[string]any {
			tr.End("restart", "Running "+updTo)
			return updateStatus(map[string]any{"current": updTo, "available": false, "progress": withEstimate(tr.Run),
				"lastOutcome": map[string]any{"kind": "installed", "version": updTo, "from": updFrom, "at": time.Now().UTC().Format(time.RFC3339)}})
		},
	}
	var mu sync.Mutex
	step := -1
	current := func() map[string]any { return updateStatus(nil) }
	p.Route("/api/update/status", func() Reply {
		mu.Lock()
		defer mu.Unlock()
		if step >= 0 && step < len(script)-1 {
			step++
		}
		if step >= 0 {
			if script[step] == nil {
				return Reply{Abort: true}
			}
			current = script[step]
		}
		return Reply{JSON: current()}
	})
	p.Route("/api/update/install", func() Reply {
		mu.Lock()
		defer mu.Unlock()
		step = 0
		return Reply{JSON: script[0]()}
	})

	startInstall(p)
	steps := p.Locator(".update-steps")
	steps.GetByText("Download the release").ToBeVisible()
	p.GetByText(R(`so far · about .* left`)).ToBeVisible()
	p.GetByText(R(`^Show the log`)).Click()
	p.Locator(".update-log-text").ToContainText("SHA-256 matches GitHub")
	steps.GetByText(R(`The app is restarting · \d+ s`)).ToBeVisible()
	p.GetByText("Now running " + updTo + ". Reloading the page…").ToBeVisible()

	// After the reload the window opens again on the result.
	p.GetByText("Updated from " + updFrom + " to " + updTo).Within(15 * time.Second).ToBeVisible()
	p.GetByText("What the last update did").Click()
	p.GetByText(R(`The update to 9\.1\.0 took`)).ToBeVisible()
}

// The check before the restart ends within a second, so the last answer
// before the app goes away can still show it running.
func TestUpdateRestartUnseenShowsOnTheRestartStep(t *testing.T) {
	p := open(t)
	tr := updater.NewRun(updTo, updFrom, nil, nil, nil)
	for _, id := range []string{"download", "unpack", "verify"} {
		tr.Begin(id, "")
		tr.End(id, "")
	}
	tr.Begin("selfcheck", "Starting the new version's program once to check it runs here (-check)")
	// Before Install: nothing running. After it: the app is already away.
	var mu sync.Mutex
	away := false
	p.Route("/api/update/status", func() Reply {
		mu.Lock()
		defer mu.Unlock()
		if away {
			return Reply{Abort: true}
		}
		return Reply{JSON: updateStatus(nil)}
	})
	p.Route("/api/update/install", func() Reply {
		mu.Lock()
		defer mu.Unlock()
		away = true
		return Reply{JSON: updateStatus(map[string]any{"phase": "preparing", "progress": withEstimate(tr.Run)})}
	})
	startInstall(p)
	steps := p.Locator(".update-steps")
	restart := steps.Locator(".update-step", HasText("Restart into the new version"))
	restart.GetByText(R(`The app is restarting · \d+ s`)).ToBeVisible()
	restart.ToHaveClass(R(`running`))
	steps.Locator(".update-step", HasText("Check the new version loads")).ToHaveClass(R(`done`))
}

func TestUpdateFailureShowsWhereItStopped(t *testing.T) {
	p := open(t)
	tr := updater.NewRun(updTo, updFrom, nil, nil, nil)
	for _, id := range []string{"download", "unpack", "verify"} {
		tr.Begin(id, "")
		tr.End(id, "")
	}
	tr.Begin("selfcheck", "")
	tr.Line("the program did not start: ETIMEDOUT")
	var mu sync.Mutex
	failed := false
	p.Route("/api/update/status", func() Reply {
		mu.Lock()
		defer mu.Unlock()
		if !failed {
			failed = true
			tr.Fail("The new version failed its start-up check: ETIMEDOUT")
		}
		return Reply{JSON: updateStatus(map[string]any{"progress": withEstimate(tr.Run), "phaseError": tr.Run.Error})}
	})
	p.Route("/api/update/install", func() Reply {
		mu.Lock()
		defer mu.Unlock()
		return Reply{JSON: updateStatus(map[string]any{"phase": "preparing", "progress": withEstimate(tr.Run)})}
	})
	startInstall(p)
	p.GetByText(R(`stopped, nothing was changed: .*ETIMEDOUT`)).ToBeVisible()
	p.Locator(".update-step.failed").ToContainText("Check the new version loads")
	p.Locator(".update-log-text").ToContainText("did not start")
}
