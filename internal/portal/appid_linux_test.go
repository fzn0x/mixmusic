//go:build linux && !android && (amd64 || arm64)

package portal

import (
	"testing"

	"github.com/ebitengine/purego"
)

// WebKitGTK reads the app's ID from GLib's default application, which
// NameApp makes: the Flatpak portal refuses the processes of its pages
// under another name (#1726).
func TestNameApp(t *testing.T) {
	if err := loadGIO(); err != nil {
		t.Skip(err)
	}
	var (
		getDefault func() uintptr
		getID      func(app uintptr) string
	)
	purego.RegisterLibFunc(&getDefault, gioLib, "g_application_get_default")
	purego.RegisterLibFunc(&getID, gioLib, "g_application_get_application_id")
	const id = "io.github.fzn0x.mixmusic"
	if err := NameApp(id); err != nil {
		t.Fatal(err)
	}
	app := getDefault()
	if app == 0 {
		t.Fatal("GLib has no default application")
	}
	if got := getID(app); got != id {
		t.Errorf("GLib's default application is %q, not %q", got, id)
	}
	if err := NameApp("mixmusic"); err == nil {
		t.Error("a name that is no ID gave no error")
	}
}
