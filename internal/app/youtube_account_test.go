package app

import (
	"bytes"
	"errors"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSealOpen(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	data := []byte(`[{"name":"SAPISID","value":"x"}]`)
	sealed, err := seal(key, data)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("SAPISID")) {
		t.Fatal("the session is readable in the file")
	}
	got, err := open(key, sealed)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("open = %q, %v", got, err)
	}
	if _, err := open(bytes.Repeat([]byte{8}, 32), sealed); err == nil {
		t.Error("another key opened the session")
	}
	if _, err := open(key, sealed[:4]); err == nil {
		t.Error("a damaged file opened")
	}
}

// testYouTube is a youtubeStore in a folder of its own.
func testYouTube(t *testing.T, keep keeper, seal sealer) *youtubeStore {
	t.Helper()
	dir := t.TempDir()
	key := &secretStore{key: youtubeKeySecret, keep: keep, seal: seal}
	if seal != nil {
		key.sealed = filepath.Join(dir, "youtube-session-key.dpapi")
	}
	return &youtubeStore{dir: dir, key: key}
}

var testCookies = []*http.Cookie{{Name: "SAPISID", Value: "x", Domain: ".youtube.com", Path: "/", Secure: true}}

// oneSession is the sessions of one, of the cookies given.
func oneSession(cookies []*http.Cookie, authUser int) youtubeSessions {
	return youtubeSessions{list: []youtubeSession{{id: "first", cookies: cookies, authUser: authUser}}, current: "first"}
}

// loadInUse reads the session in use of those s keeps.
func loadInUse(s *youtubeStore) (youtubeSession, error) {
	kept, err := s.Load()
	if err != nil {
		return youtubeSession{}, err
	}
	if session, ok := kept.inUse(); ok {
		return session, nil
	}
	return youtubeSession{}, errors.New("no session in use")
}

func loadCookies(t *testing.T, s *youtubeStore) []*http.Cookie {
	t.Helper()
	session, err := loadInUse(s)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got := session.cookies
	if len(got) != 1 || got[0].Name != "SAPISID" || got[0].Value != "x" {
		t.Fatalf("loaded %v", got)
	}
	return got
}

// TestYouTubeStore keeps the session in youtube-session.bin, with its key
// in the store, or sealed where the store isn't available, and in a plain
// file only where there's neither.
func TestYouTubeStore(t *testing.T) {
	t.Run("store", func(t *testing.T) {
		k := newKeeper()
		s := testYouTube(t, k, fakeSealer{})
		if err := s.Save(oneSession(testCookies, 0)); err != nil {
			t.Fatal(err)
		}
		if err := s.Save(oneSession(testCookies, 0)); err != nil {
			t.Fatal(err)
		}
		if len(k.kept[youtubeKeySecret]) != 32 || !exists(s.sealed()) || exists(s.plain()) {
			t.Errorf("the key has %d bytes, the session files: sealed %v, plain %v", len(k.kept[youtubeKeySecret]), exists(s.sealed()), exists(s.plain()))
		}
		if k.gets != 1 {
			t.Errorf("the key was read %d times for two saves", k.gets)
		}
		s.cached = nil // the next start
		loadCookies(t, s)
	})
	t.Run("sealed key", func(t *testing.T) {
		s := testYouTube(t, unavailableKeeper(), fakeSealer{})
		if err := s.Save(oneSession(testCookies, 0)); err != nil {
			t.Fatal(err)
		}
		if !exists(s.key.sealed) || !exists(s.sealed()) || exists(s.plain()) {
			t.Errorf("sealed key %v, session sealed %v, plain %v", exists(s.key.sealed), exists(s.sealed()), exists(s.plain()))
		}
		s.cached = nil
		loadCookies(t, s)
	})
	t.Run("no store", func(t *testing.T) {
		s := testYouTube(t, unavailableKeeper(), nil)
		if err := s.Save(oneSession(testCookies, 0)); err != nil {
			t.Fatal(err)
		}
		if !exists(s.plain()) || exists(s.sealed()) {
			t.Errorf("plain %v, sealed %v", exists(s.plain()), exists(s.sealed()))
		}
		loadCookies(t, s)
		if !exists(s.plain()) {
			t.Error("the plain file went with no store to move to")
		}
	})
	t.Run("moves", func(t *testing.T) {
		for _, c := range []struct {
			name string
			keep *fakeKeeper
			seal sealer
		}{{"into the store", newKeeper(), nil}, {"into the sealed key", unavailableKeeper(), fakeSealer{}}} {
			s := testYouTube(t, c.keep, c.seal)
			write(t, s.plain(), []byte(`[{"name":"SAPISID","value":"x","domain":".youtube.com","path":"/","secure":true,"httpOnly":false}]`))
			loadCookies(t, s)
			if exists(s.plain()) || !exists(s.sealed()) {
				t.Errorf("%s: plain %v, sealed %v", c.name, exists(s.plain()), exists(s.sealed()))
			}
			s.cached = nil
			loadCookies(t, s)
		}
	})
	// Each session keeps its account and channel beside its cookies, with
	// what names it and the browser it was imported from.
	t.Run("sessions", func(t *testing.T) {
		s := testYouTube(t, newKeeper(), nil)
		other := []*http.Cookie{{Name: "SAPISID", Value: "y"}}
		want := youtubeSessions{list: []youtubeSession{
			{id: "a", cookies: testCookies, authUser: 2, channel: "111", name: "Ada Records", email: "ada@example.com", browser: "firefox", profile: "work"},
			{id: "b", cookies: other, name: "Bob", email: "bob@example.com"},
		}, current: "b"}
		if err := s.Save(want); err != nil {
			t.Fatal(err)
		}
		s.cached = nil
		got, err := s.Load()
		if err != nil {
			t.Fatal(err)
		}
		if got.current != "b" || got.former || len(got.list) != 2 {
			t.Fatalf("loaded %+v", got)
		}
		for i, w := range want.list {
			g := got.list[i]
			g.cookies, w.cookies = nil, nil
			if !reflect.DeepEqual(g, w) {
				t.Errorf("session %d = %+v, want %+v", i, g, w)
			}
		}
		if got.list[1].cookies[0].Value != "y" || got.list[0].cookies[0].Domain != ".youtube.com" {
			t.Errorf("cookies %+v, %+v", got.list[0].cookies[0], got.list[1].cookies[0])
		}
	})
	t.Run("clear", func(t *testing.T) {
		k := newKeeper()
		s := testYouTube(t, k, fakeSealer{})
		if err := s.Save(oneSession(testCookies, 0)); err != nil {
			t.Fatal(err)
		}
		if err := s.Clear(); err != nil {
			t.Fatal(err)
		}
		if len(k.kept) != 0 || exists(s.sealed()) || s.cached != nil {
			t.Errorf("left %d secrets, sealed %v, a cached key %v", len(k.kept), exists(s.sealed()), s.cached != nil)
		}
		if _, err := s.Load(); err == nil {
			t.Error("a session was loaded after clearing")
		}
	})
}

// TestYouTubeStoreBefore684 reads the session file of the versions before
// #684 once, as the first session, whichever of its two forms it has, and
// keeps it as of #684 once saved.
func TestYouTubeStoreBefore684(t *testing.T) {
	for _, c := range []struct {
		name, file string
		authUser   int
	}{
		{"cookies", `[{"name":"SAPISID","value":"x","domain":".youtube.com","path":"/","secure":true,"httpOnly":false}]`, 0},
		{"account", `{"cookies":[{"name":"SAPISID","value":"x","domain":".youtube.com","path":"/","secure":true,"httpOnly":false}],"authUser":2}`, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := testYouTube(t, newKeeper(), nil)
			if err := s.save([]byte(c.file)); err != nil {
				t.Fatal(err)
			}
			s.cached = nil
			kept, err := s.Load()
			if err != nil {
				t.Fatal(err)
			}
			first, ok := kept.inUse()
			if !kept.former || len(kept.list) != 1 || !ok || first.id == "" || first.authUser != c.authUser || first.channel != "" {
				t.Fatalf("loaded %+v", kept)
			}
			loadCookies(t, s)
			if err := s.Save(kept); err != nil {
				t.Fatal(err)
			}
			data, err := s.load()
			if err != nil || !bytes.HasPrefix(data, []byte(`{"sessions":[{"id":"`+first.id+`"`)) {
				t.Errorf("kept as %.40s…, %v", data, err)
			}
			again, err := s.Load()
			if err != nil || again.former || again.current != first.id || again.list[0].authUser != c.authUser {
				t.Errorf("read again %+v, %v", again, err)
			}
		})
	}
}

// TestYouTubeChannelMovesIntoSession reads today's files once: the session
// of youtube-session.bin, of the second account, and the brand channel
// settings.json keeps beside it, which goes into that session as it's kept
// as of #684. settings.json keeps its other settings, without the key.
func TestYouTubeChannelMovesIntoSession(t *testing.T) {
	a := fileApp(t, `{"youtubeChannel": "112233445566778899", "crossfade": 7}`)
	a.youtubeStore = testYouTube(t, newKeeper(), nil)
	today := `{"cookies":[{"name":"SAPISID","value":"x","domain":".youtube.com","path":"/","secure":true,"httpOnly":false}],"authUser":1}`
	if err := a.youtubeStore.save([]byte(today)); err != nil {
		t.Fatal(err)
	}
	a.openYouTube()
	if !a.youtube.SignedIn() || a.youtube.AuthUser() != 1 || a.youtube.Channel() != "112233445566778899" {
		t.Errorf("signed in %v, as account %d, channel %q", a.youtube.SignedIn(), a.youtube.AuthUser(), a.youtube.Channel())
	}
	a.youtubeStore.cached = nil
	kept, err := a.youtubeStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	if session, ok := kept.inUse(); kept.former || !ok || session.authUser != 1 || session.channel != "112233445566778899" {
		t.Errorf("kept %+v", kept)
	}
	text := readSettings(t, a.settings.Path())
	if strings.Contains(text, "youtubeChannel") || !strings.Contains(text, `"crossfade": 7`) {
		t.Errorf("settings.json is\n%s", text)
	}

	// Read again, as at the next start, the sessions are as kept.
	a.youtubeKept.youtubeSessions = youtubeSessions{}
	a.openYouTube()
	if a.youtube.AuthUser() != 1 || a.youtube.Channel() != "112233445566778899" {
		t.Errorf("the next start uses account %d, channel %q", a.youtube.AuthUser(), a.youtube.Channel())
	}
}
