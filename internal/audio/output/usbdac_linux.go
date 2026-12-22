//go:build linux

package output

import (
	"runtime"
	"syscall"
)

// pumpThread locks the goroutine of a USB DAC's stream (usbdac_stream.go)
// to its thread, for good, so that the thread ends with it, and raises
// the thread's priority to nice -16 where the system lets it, as Android
// lets apps raise theirs to -20 (its init.rc sets RLIMIT_NICE so). It
// can't have SCHED_FIFO, which apps aren't given.
func pumpThread() {
	runtime.LockOSThread()
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, syscall.Gettid(), -16)
}
