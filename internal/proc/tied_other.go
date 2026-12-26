//go:build !windows && !linux

package proc

import (
	"os/exec"
	"strconv"
)

// startTied starts cmd, and a shell that waits for the end of a pipe only
// MixMusic holds open, and then ends cmd: macOS has nothing to tie a program
// to another.
func startTied(cmd *exec.Cmd) (untie func(), err error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	watch := exec.Command("/bin/sh", "-c", `read -r _; kill "$1"`, "sh", strconv.Itoa(cmd.Process.Pid))
	hold, err := watch.StdinPipe()
	if err == nil {
		err = watch.Start()
	}
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, err
	}
	return func() {
		// Before the pipe closes: the program ended, and its number may be
		// another's by now.
		_ = watch.Process.Kill()
		_ = watch.Wait()
		_ = hold.Close()
	}, nil
}
