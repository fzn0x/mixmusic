package soloist

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// hold opens a file of Soloist's data for itself, as an antivirus does, until
// the return is called.
func hold(t *testing.T, m *Manager) (letGo func()) {
	t.Helper()
	path := filepath.Join(m.data(), "held")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(windows.StringToUTF16Ptr(path), windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return func() { windows.CloseHandle(h) }
}

// TestRemoveBusy removes Soloist though another program holds a file of it for
// a moment, and keeps it installed, to be removed again, if that goes on.
func TestRemoveBusy(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(1)})
	install(t, m)
	use(t, m).Release()
	letGo := hold(t, m)
	set(t, &patience, 200*time.Millisecond)
	if err := m.Remove(); err == nil || version(t, m) != "1" {
		t.Errorf("held for long: %v, version %q is here", err, version(t, m))
	}
	patience = 20 * time.Second
	time.AfterFunc(300*time.Millisecond, letGo)
	if err := m.Remove(); err != nil || version(t, m) != "" {
		t.Errorf("held for a moment: %v, version %q is here", err, version(t, m))
	}
	if _, err := os.Stat(m.data()); !os.IsNotExist(err) {
		t.Errorf("its data stays: %v", err)
	}
}
