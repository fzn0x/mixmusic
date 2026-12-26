package proc

import (
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

// Tied starts cmd, a program that runs beside MixMusic, and has it end when
// MixMusic does, however that goes: a crash leaves it no chance to end the
// program itself. done gets how the program ended, once.
func Tied(cmd *exec.Cmd) (done <-chan error, err error) {
	started, ended := make(chan error, 1), make(chan error, 1)
	go func() {
		// Linux ends the program with the thread that started it (Pdeathsig),
		// not with MixMusic: this one stays for as long as the program runs.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		untie, err := startTied(cmd)
		started <- err
		if err != nil {
			return
		}
		err = cmd.Wait()
		untie()
		ended <- err
	}()
	if err := <-started; err != nil {
		return nil, err
	}
	return ended, nil
}

// End asks the program p to end, and ends it by force after patience, or at
// once on Windows, where nothing asks a program without a window. ended
// closes, or gets a value, as p ended.
func End[T any](p *os.Process, patience time.Duration, ended <-chan T) {
	if p.Signal(syscall.SIGTERM) != nil {
		_ = p.Kill()
	}
	t := time.NewTimer(patience)
	defer t.Stop()
	select {
	case <-ended:
	case <-t.C:
		_ = p.Kill()
		<-ended
	}
}
