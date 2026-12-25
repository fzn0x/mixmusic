//go:build linux

package proc

import (
	"os/exec"
	"syscall"
)

// startTied starts cmd with a signal to end it as the thread that starts it
// ends, which Tied keeps.
func startTied(cmd *exec.Cmd) (untie func(), err error) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Pdeathsig = syscall.SIGTERM
	return func() {}, cmd.Start()
}
