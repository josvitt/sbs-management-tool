//go:build windows

package starter

import (
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Job is a Windows job object that ends the server with the starter: when
// the starter's last handle to it closes (the starter exits or is killed),
// every process in it is ended.
type Job struct{ h windows.Handle }

func NewJob() *Job {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return &Job{}
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(h)
		return &Job{}
	}
	return &Job{h: h}
}

func (j *Job) Add(p *os.Process) {
	if j.h == 0 || p == nil {
		return
	}
	ph, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(p.Pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(ph)
	_ = windows.AssignProcessToJobObject(j.h, ph)
}

// Hide keeps a program run from the app from opening a console window of
// its own (the app itself has none since 2.77.0).
func Hide(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}
