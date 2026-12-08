// Package wincheck holds the checks that run the built Windows program for
// real, on a Windows runner in CI (.github/workflows/ci.yml): the service
// installed, updated, stopped, started and removed; the single-file
// download running alone and updating itself; and a folder install
// becoming the single program. Each is skipped unless its environment
// names what to run.
package wincheck
