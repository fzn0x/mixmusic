//go:build darwin && !ios && (amd64 || arm64)

package output

// Other apps' sound on macOS (#671): Core Audio's processes, which it lists
// from macOS 14.2 on, each of which tells whether it runs an output stream
// (kAudioProcessPropertyIsRunningOutput). A process counts while it does,
// unless it is one of MixMusic's own (WatchOptions.Exclude) or one of
// macOS's services. That is an open stream, not a sound: an app that keeps
// a silent stream running counts as well, as only a process tap hears how
// loud another app plays, which records it, and which macOS asks the user
// to allow (tap_darwin.go). Reading whether a stream runs records nothing
// and asks nothing. The processes are read each second. Apple doesn't say
// from which version the property answers, so OtherSoundAvailable asks it
// of this process's own object first.

import (
	"os"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// kAudioProcessPropertyIsRunningOutput is 'piro': a UInt32, 1 while the
// process runs IO with an output stream active.
const kAudioProcessPropertyIsRunningOutput = 0x7069726F

// OtherSoundAvailable reports whether Core Audio tells which processes run
// an output stream: from macOS 14.2 on, where it answers for this process.
func OtherSoundAvailable() bool { return outputAnswers() }

var outputAnswers = sync.OnceValue(func() bool {
	if loadTaps() != nil {
		return false
	}
	self := processObject(uint32(os.Getpid()))
	if self == 0 {
		return false
	}
	_, ok := runsOutput(self)
	return ok
})

// runsOutput reports whether the process of Core Audio's object id runs an
// output stream, and false for ok when it doesn't answer.
func runsOutput(id uint32) (running, ok bool) {
	var v uint32
	if !getProperty(id, kAudioProcessPropertyIsRunningOutput, kAudioObjectPropertyScopeGlobal, 0, &v) {
		return false, false
	}
	return v != 0, true
}

// WatchOtherSound reads what other apps play, as o says, until stop: it
// tells o.Changed the first reading, and each time it changes. It fails
// with ErrNoOtherSound where Core Audio doesn't tell.
func WatchOtherSound(o WatchOptions) (stop func(), err error) {
	if !OtherSoundAvailable() {
		return nil, ErrNoOtherSound
	}
	quit, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		t := teller{changed: o.Changed}
		tick := time.NewTicker(idleEvery)
		defer tick.Stop()
		for {
			t.tell(OtherSound{Sound: otherRunsOutput(o)})
			select {
			case <-quit:
				return
			case <-tick.C:
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() { close(quit) })
		<-done
	}, nil
}

// otherRunsOutput reports whether a process runs an output stream that
// isn't one of the processes o excludes, nor one of macOS's services. o's
// Exclude is asked only once a process runs one.
func otherRunsOutput(o WatchOptions) bool {
	var exclude map[uint32]bool
	asked := false
	for _, id := range processObjects() {
		if running, _ := runsOutput(id); !running {
			continue
		}
		var pid int32
		if !getProperty(id, kAudioProcessPropertyPID, kAudioObjectPropertyScopeGlobal, 0, &pid) || pid <= 0 {
			continue
		}
		if !asked && o.Exclude != nil {
			exclude, asked = o.Exclude(), true
		}
		if exclude[uint32(pid)] || systemExecutable(executable(uint32(pid))) {
			continue
		}
		return true
	}
	return false
}

// systemFolders hold macOS's own services, whose sound never counts: its
// daemons and agents, Siri, the alert and notification sounds, Background
// Sounds, Control Center and the like. Its apps, in /System/Applications,
// WebKit's processes, which play for the app whose web view they serve,
// and the tools of /usr/bin, such as afplay, aren't in them.
var systemFolders = []string{
	"/System/Library/CoreServices/",
	"/System/Library/PrivateFrameworks/",
	"/usr/libexec/",
	"/usr/sbin/",
}

// callAudio is the daemon that plays the sound of FaceTime's calls, and
// of the calls a Mac takes from an iPhone (Continuity): a call is a main
// reason to pause the music, so it counts as another app, though it lives
// among macOS's services.
const callAudio = "/usr/libexec/avconferenced"

// systemExecutable reports whether the executable at path is one of
// macOS's services, apart from callAudio.
func systemExecutable(path string) bool {
	if path == callAudio {
		return false
	}
	for _, f := range systemFolders {
		if strings.HasPrefix(path, f) {
			return true
		}
	}
	return false
}

// pidPath is libSystem's proc_pidpath, nil where it isn't there.
var pidPath = sync.OnceValue(func() func(pid int32, buf unsafe.Pointer, size uint32) int32 {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return nil
	}
	sym, err := purego.Dlsym(lib, "proc_pidpath")
	if err != nil {
		return nil
	}
	var fn func(pid int32, buf unsafe.Pointer, size uint32) int32
	purego.RegisterFunc(&fn, sym)
	return fn
})

// executable returns the path of the executable of the process pid, ""
// when macOS doesn't tell it.
func executable(pid uint32) string {
	fn := pidPath()
	if fn == nil {
		return ""
	}
	// PROC_PIDPATHINFO_MAXSIZE.
	var buf [4096]byte
	n := fn(int32(pid), unsafe.Pointer(&buf[0]), uint32(len(buf)))
	if n <= 0 {
		return ""
	}
	return string(buf[:min(int(n), len(buf))])
}
