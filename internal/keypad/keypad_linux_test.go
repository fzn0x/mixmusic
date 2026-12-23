//go:build linux && !android && (amd64 || arm64)

package keypad

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ebitengine/purego"
)

// TestPlusPressed takes a press of the keypad's + with Ctrl, with Shift or
// Num Lock too, and nothing else: no Ctrl, other keys, and Ctrl with
// Alt or the Windows key, which other shortcuts use.
func TestPlusPressed(t *testing.T) {
	const kpSubtract, shift, numLock = 0xffad, 1 << 0, 1 << 4
	for _, c := range []struct {
		what   string
		keyval uint32
		state  uint32
		want   bool
	}{
		{"Ctrl and +", gdkKPAdd, gdkControlMask, true},
		{"Ctrl, Shift and +", gdkKPAdd, gdkControlMask | shift, true},
		{"Ctrl and + with Num Lock on", gdkKPAdd, gdkControlMask | numLock, true},
		{"+ alone", gdkKPAdd, 0, false},
		{"Ctrl, Alt and +", gdkKPAdd, gdkControlMask | 1<<3, false},
		{"Ctrl, Windows and + on X11", gdkKPAdd, gdkControlMask | 1<<6, false},
		{"Ctrl, Super and +", gdkKPAdd, gdkControlMask | 1<<26, false},
		{"Ctrl and the keypad's −", kpSubtract, gdkControlMask, false},
	} {
		if got := plusPressed(c.keyval, c.state); got != c.want {
			t.Errorf("%s: %v, want %v", c.what, got, c.want)
		}
	}
}

// GTK 4, to make a window, and GLib, to turn its main loop, as MyGo does.
var (
	gtkInitCheck            func() bool
	gtkWindowNew            func() uintptr
	gtkWindowSetTitle       func(win uintptr, title string)
	gtkWindowSetDefaultSize func(win uintptr, width, height int32)
	gtkWindowPresent        func(win uintptr)
	gtkWindowDestroy        func(win uintptr)
	gMainContextPending     func(context uintptr) bool
	gMainContextIteration   func(context uintptr, blocking bool) bool
)

// X, for the keycodes of the keys pressed.
var (
	xOpenDisplay     func(name uintptr) uintptr
	xCloseDisplay    func(display uintptr) int32
	xStringToKeysym  func(name string) uint64
	xKeysymToKeycode func(display uintptr, keysym uint64) uint8
)

// TestWatch presses keys in a GTK window, as a keyboard does, with
// xdotool. Ctrl and the keypad's + go to plus, and no further while it
// takes them. Other keys, those plus leaves, and every key after stop, go
// on to a controller of the window added later, as MyGo's surface gets
// them after the window.
func TestWatch(t *testing.T) {
	if _, err := Watch(0, func() bool { return true }); err == nil {
		t.Error("watched no window")
	}
	if os.Getenv("DISPLAY") == "" {
		t.Skip("no X display: run the test under xvfb-run")
	}
	if _, err := exec.LookPath("xdotool"); err != nil {
		t.Skip("no xdotool, which presses the keys")
	}
	// GTK keeps to the thread it started on.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	gtk, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Skip(err)
	}
	glib, err := purego.Dlopen("libglib-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Skip(err)
	}
	for name, fn := range map[string]any{
		"gtk_init_check":              &gtkInitCheck,
		"gtk_window_new":              &gtkWindowNew,
		"gtk_window_set_title":        &gtkWindowSetTitle,
		"gtk_window_set_default_size": &gtkWindowSetDefaultSize,
		"gtk_window_present":          &gtkWindowPresent,
		"gtk_window_destroy":          &gtkWindowDestroy,
	} {
		purego.RegisterLibFunc(fn, gtk, name)
	}
	purego.RegisterLibFunc(&gMainContextPending, glib, "g_main_context_pending")
	purego.RegisterLibFunc(&gMainContextIteration, glib, "g_main_context_iteration")
	if !gtkInitCheck() {
		t.Fatal("GTK can't open the display")
	}
	x11, err := purego.Dlopen("libX11.so.6", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	for name, fn := range map[string]any{
		"XOpenDisplay":     &xOpenDisplay,
		"XCloseDisplay":    &xCloseDisplay,
		"XStringToKeysym":  &xStringToKeysym,
		"XKeysymToKeycode": &xKeysymToKeycode,
	} {
		purego.RegisterLibFunc(fn, x11, name)
	}
	display := xOpenDisplay(0)
	if display == 0 {
		t.Fatal("X can't open the display")
	}
	defer xCloseDisplay(display)
	// byKeycode gives keys, as xdotool names them, with the key pressed,
	// the last, by its keycode, as a keyboard sends it. Given a key's name,
	// xdotool also holds the modifiers of the first map entry at its level
	// in the key's type. Since xkeyboard-config 2.46, the type of the
	// keypad's + and −, CTRL+ALT, has Alt's entry first at their first
	// level (#407): ctrl+KP_Add went as Ctrl, Alt and the keypad's +, which
	// is XF86Next_VMode, and which the X server keeps.
	byKeycode := func(keys string) string {
		t.Helper()
		i := strings.LastIndex(keys, "+") + 1
		code := xKeysymToKeycode(display, xStringToKeysym(keys[i:]))
		if code == 0 {
			t.Fatalf("%s: no key has it in X's keymap", keys[i:])
		}
		return keys[:i] + strconv.Itoa(int(code))
	}
	const title = "MixMusic keypad test"
	win := gtkWindowNew()
	gtkWindowSetTitle(win, title)
	gtkWindowSetDefaultSize(win, 200, 200)
	gtkWindowPresent(win)
	defer gtkWindowDestroy(win)

	// The callbacks run on this thread, in gMainContextIteration.
	take := true
	var calls, passed int
	stop, err := Watch(win, func() bool {
		calls++
		return take
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	later := purego.NewCallback(func(_ uintptr, keyval, _, _ uint32, _ uintptr) bool {
		// The keys pressed, not Shift, Ctrl, Alt or Super.
		if keyval < 0xffe1 || keyval > 0xffee {
			passed++
		}
		return false
	})
	// A controller of the bubble phase, which sees the keys after the
	// capture phase's, as MyGo's surface does.
	keys := gtkEventControllerKeyNew()
	if gSignalConnectData(keys, "key-pressed", later, 0, 0, 0) == 0 {
		t.Fatal("no key-pressed on the controller")
	}
	gtkWidgetAddController(win, keys)

	// turn turns GTK's main loop until done, for 5 seconds at most.
	turn := func(done func() bool) bool {
		for end := time.Now().Add(5 * time.Second); !done(); time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				return false
			}
			for gMainContextPending(0) {
				gMainContextIteration(0, false)
			}
		}
		return true
	}
	xdotool := func(args ...string) {
		t.Helper()
		type result struct {
			out []byte
			err error
		}
		ran := make(chan result, 1)
		go func() {
			out, err := exec.Command("xdotool", args...).CombinedOutput()
			ran <- result{out, err}
		}()
		var r *result
		if !turn(func() bool {
			select {
			case got := <-ran:
				r = &got
			default:
			}
			return r != nil
		}) {
			t.Fatalf("xdotool %v: still running", args)
		}
		if r.err != nil {
			t.Fatalf("xdotool %v: %v: %s", args, r.err, r.out)
		}
	}
	xdotool("search", "--sync", "--onlyvisible", "--name", "^"+title+"$", "windowfocus", "--sync")

	press := func(keys string, wantCalls, wantPassed int) {
		t.Helper()
		c0, p0 := calls, passed
		xdotool("key", byKeycode(keys))
		if !turn(func() bool { return calls > c0 || passed > p0 }) {
			t.Fatalf("%s: the window got no key", keys)
		}
		if calls-c0 != wantCalls || passed-p0 != wantPassed {
			t.Errorf("%s: plus ran %d times and the key went on %d, want %d and %d",
				keys, calls-c0, passed-p0, wantCalls, wantPassed)
		}
	}
	press("ctrl+KP_Add", 1, 0)
	press("ctrl+shift+KP_Add", 1, 0)
	press("KP_Add", 0, 1)
	// Not Ctrl, Alt and the keypad's +: X's keymap makes it XF86Next_VMode,
	// which the X server keeps, and no window gets (TestPlusPressed).
	press("ctrl+super+KP_Add", 0, 1)
	press("ctrl+KP_Subtract", 0, 1)
	take = false
	press("ctrl+KP_Add", 1, 1)
	take = true
	stop()
	press("ctrl+KP_Add", 0, 1)
}
