//go:build linux && !android && (amd64 || arm64)

package keypad

// GTK 4 hands a key press to the window's capture-phase controllers before
// the widget with the focus, MyGo's surface: a GtkEventControllerKey in the
// capture phase on the window, added after MyGo's own, which passes this
// key on, sees the press first and may take it. Only the window with the
// keyboard's focus gets keys. GTK and GObject are called with purego, as
// MyGo calls them.

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"
)

const (
	gdkKPAdd = 0xffab

	gdkControlMask = 1 << 2
	// otherMods are Alt's mask and the Windows key's: Mod4 on X11, and
	// GDK's Super, Hyper and Meta.
	otherMods = 1<<3 | 1<<6 | 1<<26 | 1<<27 | 1<<28

	// gtkPhaseCapture is GTK_PHASE_CAPTURE: the controller sees the event
	// on its way down to the focused widget.
	gtkPhaseCapture = 1
)

var (
	gSignalConnectData                    func(instance uintptr, signal string, handler, data, destroy uintptr, flags int32) uint64
	gtkEventControllerKeyNew              func() uintptr
	gtkEventControllerSetPropagationPhase func(controller uintptr, phase int32)
	gtkWidgetAddController                func(widget, controller uintptr)

	loadGTK = sync.OnceValue(func() error {
		gobject, err := purego.Dlopen("libgobject-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return fmt.Errorf("keypad: GObject: %w", err)
		}
		purego.RegisterLibFunc(&gSignalConnectData, gobject, "g_signal_connect_data")
		gtk, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return fmt.Errorf("keypad: GTK 4: %w", err)
		}
		purego.RegisterLibFunc(&gtkEventControllerKeyNew, gtk, "gtk_event_controller_key_new")
		purego.RegisterLibFunc(&gtkEventControllerSetPropagationPhase, gtk, "gtk_event_controller_set_propagation_phase")
		purego.RegisterLibFunc(&gtkWidgetAddController, gtk, "gtk_widget_add_controller")
		return nil
	})
	// keyPress is keyPressed as a callback, which purego makes a limited
	// number of: once.
	keyPress = sync.OnceValue(func() uintptr { return purego.NewCallback(keyPressed) })

	// watchers are what runs at a press, by the number of their Watch,
	// which the handler is given: a window's address may come back.
	watchers  sync.Map
	lastWatch atomic.Uintptr
)

func watch(win uintptr, plus func() bool) (func(), error) {
	if win == 0 {
		return nil, errors.New("keypad: no such window")
	}
	if err := loadGTK(); err != nil {
		return nil, err
	}
	id := lastWatch.Add(1)
	watchers.Store(id, plus)
	keys := gtkEventControllerKeyNew()
	if keys == 0 {
		watchers.Delete(id)
		return nil, errors.New("keypad: no key controller")
	}
	gtkEventControllerSetPropagationPhase(keys, gtkPhaseCapture)
	if gSignalConnectData(keys, "key-pressed", keyPress(), id, 0, 0) == 0 {
		watchers.Delete(id)
		return nil, errors.New("keypad: no key-pressed on the controller")
	}
	// The window owns the controller from here.
	gtkWidgetAddController(win, keys)
	// The controller stays, and passes every key on: the window may be gone
	// at stop, and its controllers with it.
	return func() { watchers.Delete(id) }, nil
}

// keyPressed is the handler of the controller's key-pressed, on GTK's
// thread.
func keyPressed(_ uintptr, keyval, _ uint32, state uint32, id uintptr) bool {
	if !plusPressed(keyval, state) {
		return false
	}
	plus, ok := watchers.Load(id)
	// Taken, the press goes no further: not to the surface, nor its input
	// method, which would type a "+".
	return ok && plus.(func() bool)()
}

// plusPressed tells whether a press of keyval with state is the keypad's +
// with Ctrl held, without Alt or the Windows key: held as it repeats too.
func plusPressed(keyval, state uint32) bool {
	return keyval == gdkKPAdd && state&gdkControlMask != 0 && state&otherMods == 0
}
