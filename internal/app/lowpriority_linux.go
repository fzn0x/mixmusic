package app

import "syscall"

// lowerThreadPriority lowers the priority of the thread it runs on, which
// the caller holds, to a nice of 10: Linux's scheduler, and Android's,
// still give it its share, so that it never holds the rest of the app up,
// as a thread that never runs could, while the Go runtime stops the world.
func lowerThreadPriority() {
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, syscall.Gettid(), 10)
}
