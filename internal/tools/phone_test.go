package tools

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// TestPhoneRunsNoYTDLP finds no yt-dlp on a phone, though one is where a
// computer runs it, nor a JavaScript runtime, and installs and updates
// none, without asking GitHub (#887). Its error is ErrNoYTDLP too.
func TestPhoneRunsNoYTDLP(t *testing.T) {
	dir := t.TempDir()
	noToolDirs(t, dir)
	for _, name := range []string{exe("yt-dlp"), exe("deno")} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { asked++ }))
	defer srv.Close()
	saved := releaseURL
	releaseURL = srv.URL
	t.Cleanup(func() { releaseURL = saved })

	m := New(dir)
	m.Phone = true
	m.Configure(filepath.Join(dir, exe("yt-dlp")), "deno")
	if _, err := m.YTDLP(); err != ErrPhone || !errors.Is(err, ErrNoYTDLP) {
		t.Errorf("YTDLP() error = %v, want ErrPhone, which is ErrNoYTDLP", err)
	}
	if _, _, ok := m.JSRuntime(); ok {
		t.Error("a phone found a JavaScript runtime")
	}
	if err := m.InstallYTDLP(context.Background(), nil); err != ErrPhone {
		t.Errorf("InstallYTDLP() = %v, want ErrPhone", err)
	}
	if updated, err := m.UpdateYTDLP(context.Background()); updated || err != nil {
		t.Errorf("UpdateYTDLP() = %v, %v", updated, err)
	}
	if st := m.Status(context.Background()); st.YTDLP.Found || st.JSRuntime.Found {
		t.Errorf("Status() = %+v", st)
	}
	if asked != 0 {
		t.Errorf("a phone asked GitHub %d times", asked)
	}
}
