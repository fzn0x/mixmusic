package diag

import (
	"runtime"
	"testing"
)

// touched is n bytes, each page of them written.
func touched(n int) []byte {
	b := make([]byte, n)
	for i := 0; i < len(b); i += 4096 {
		b[i] = 1
	}
	return b
}

// TestRestHandsBack: memory the program let go of goes back to the system
// as it rests.
func TestRestHandsBack(t *testing.T) {
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	freed := touched(64 << 20)
	runtime.KeepAlive(freed)
	freed = nil

	Rest(true)

	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	kept := func(m runtime.MemStats) uint64 { return m.HeapSys - m.HeapReleased }
	if kept(after) > kept(before)+16<<20 {
		t.Errorf("Go keeps %d MB of heap from the system after resting, %d before it took 64 MB",
			kept(after)>>20, kept(before)>>20)
	}
}

// TestRestTrimsWorkingSet: on Windows, what the program holds but doesn't
// read leaves the working set as it rests, Task Manager's number.
func TestRestTrimsWorkingSet(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows counts a working set to trim")
	}
	held := touched(64 << 20)
	resident, _, _ := processMemory()

	Rest(true)

	now, _, _ := processMemory()
	runtime.KeepAlive(held)
	if resident < 64<<20 || now > resident-48<<20 {
		t.Errorf("working set %d MB after resting, %d MB with 64 MB touched and held", now>>20, resident>>20)
	}
}
