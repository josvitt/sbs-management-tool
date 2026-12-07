//go:build !windows

package starter

import (
	"os"
	"os/exec"
)

// Job: elsewhere the server's stdin pipe closes when the starter ends,
// which the server takes as a stop.
type Job struct{}

func NewJob() *Job             { return &Job{} }
func (j *Job) Add(*os.Process) {}
func Hide(*exec.Cmd)           {}
