//go:build !windows

package starter

import (
	"os"
	"os/exec"
)

// job: elsewhere the server's stdin pipe closes when the starter ends,
// which the server takes as a stop.
type job struct{}

func newJob() *job             { return &job{} }
func (j *job) add(*os.Process) {}
func hide(*exec.Cmd)           {}
