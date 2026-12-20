package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	xwebdav "golang.org/x/net/webdav"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// The songs here are made up, as in computer_test.go.

// shareKeeper is the credential store of the tests of the network
// folders.
type shareKeeper struct {
	mu   sync.Mutex
	kept map[string][]byte
}

func (k *shareKeeper) Get(key string) ([]byte, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.kept[key]
	if !ok {
		return nil, mygo.ErrSecretNotFound
	}
	return bytes.Clone(v), nil
}

func (k *shareKeeper) Set(key string, v []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.kept[key] = bytes.Clone(v)
	return nil
}

func (k *shareKeeper) Delete(key string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.kept, key)
	return nil
}

func (k *shareKeeper) has(text string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, v := range k.kept {
		if strings.Contains(string(v), text) {
			return true
		}
	}
	return false
}

// davOf is a WebDAV server of the test's, of one song under /dav/music,
// that takes alice's sign-in with sesame alone.
func davOf(t *testing.T) *httptest.Server {
	t.Helper()
	fs := xwebdav.NewMemFS()
	ctx := context.Background()
	for _, dir := range []string{"/music", "/music/Gulls"} {
		if err := fs.Mkdir(ctx, dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f, err := fs.OpenFile(ctx, "/music/Gulls/03.wav", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	f.Write(localWAV("Gulls at Noon", "The Harbour Lights", "Shore", "2019", 330))
	f.Close()
	dav := &xwebdav.Handler{Prefix: "/dav", FileSystem: fs, LockSystem: xwebdav.NewMemLS()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, pass, ok := r.BasicAuth(); !ok || user != "alice" || pass != "sesame" {
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		dav.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestComputerShares adds a network folder in Settings › Playback › Music
// on this computer (#925): the form warns of plain http, the folder's row
// tells its tracks, its password goes to the credential store alone, a
// wrong one typed again is refused, and taking it out forgets it.
func TestComputerShares(t *testing.T) {
	keep := &shareKeeper{kept: map[string][]byte{}}
	s := newTestShellOf(t, func(o *app.Options) { o.ShareSecrets = keep })
	srv := davOf(t)
	host := strings.TrimPrefix(srv.URL, "http://")
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/playback")
	click(t, s, tt, "add a network folder")
	until(t, s, tt, "the form", func() bool { return tt.HasText(locales.ComputerShareAbout(secretWhere())) })
	s.drafts[shareAddressKey].text = srv.URL + "/dav/music"
	s.drafts[shareUserKey].text = "alice"
	s.drafts[sharePasswordKey].text = "sesame"
	until(t, s, tt, "the warning of plain http", func() bool { return tt.HasText(locales.ServerSettingsPlain()) })
	click(t, s, tt, "add")
	name := host + "/dav/music"
	until(t, s, tt, "the folder added", func() bool {
		return len(s.svc.Preferences.Get().NetworkShares) == 1 && tt.HasText(name) && !tt.HasText(locales.ComputerShareAbout(secretWhere()))
	})
	if !keep.has("sesame") {
		t.Error("the credential store keeps no password")
	}
	s.svc.LocalFiles.Rescan()
	// Until the scan ends, which shows the folders' line again under
	// Folders in place of how far it came: that line is longer, and moves
	// the rows below it, so a click as the scan ends would land where the
	// button was. The folder's track shows before then.
	until(t, s, tt, "the folder's track, the scan over", func() bool {
		return tt.HasText("1 track") && tt.HasText(locales.ComputerSettingsAbout()) && tt.HasText("Rescan network folders")
	})

	// A wrong password, typed again, is refused, in the window's words.
	click(t, s, tt, "change password")
	s.drafts[shareNewPassword].text = "guess"
	click(t, s, tt, "save")
	until(t, s, tt, "the password refused", func() bool { return tt.HasText(locales.ServerErrorPassword(host)) })
	if keep.has("guess") {
		t.Error("the password refused is kept")
	}

	// Taken out, its password goes too.
	click(t, s, tt, "remove")
	until(t, s, tt, "the question", func() bool { return tt.HasText(locales.ComputerRemoveFolderQuestion(name)) })
	click(t, s, tt, locales.LibraryRemove())
	until(t, s, tt, "the folder taken out, its password forgotten", func() bool {
		return len(s.svc.Preferences.Get().NetworkShares) == 0 && !keep.has("sesame")
	})
}

// TestComputerShareRefused tells of a network folder whose server refused
// the password that it isn't asked again by itself: its tracks come back
// once the password is typed again, or a rescan.
func TestComputerShareRefused(t *testing.T) {
	keep := &shareKeeper{kept: map[string][]byte{}}
	s := newTestShellOf(t, func(o *app.Options) { o.ShareSecrets = keep })
	srv := davOf(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	n, err := s.svc.LocalFiles.AddShare(ctx, srv.URL+"/dav/music", "alice", "sesame")
	if err != nil {
		t.Fatal(err)
	}
	// The password changed on the server's side.
	keep.Set("network-share-"+n.ID, []byte(`{"password":"stale"}`))
	st := s.svc.Preferences.Get()
	st.NetworkShares = append(st.NetworkShares, n)
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	s.svc.LocalFiles.Rescan()
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/playback")
	want := locales.ComputerShareRefusedProblem(locales.ComputerShareRefused())
	until(t, s, tt, "the folder that refused the password", func() bool { return tt.HasText(want) })
}
