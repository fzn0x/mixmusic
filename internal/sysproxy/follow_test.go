package sysproxy

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
)

// fakeSystem stands for netproxy's reading of the system's settings: it
// answers an address of answers with its proxy, any other with answer, ""
// to connect directly, and fails with err when it can't read them.
type fakeSystem struct {
	mu      sync.Mutex
	answer  string
	answers map[string]string // host → its proxy
	err     error
	asked   int
}

func (s *fakeSystem) Proxy(r *http.Request) (*url.URL, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked++
	if s.err != nil {
		return nil, s.err
	}
	answer, ok := s.answers[r.URL.Hostname()]
	if !ok {
		answer = s.answer
	}
	if answer == "" {
		return nil, nil
	}
	return url.Parse(answer)
}

// set makes the settings answer every address with answer.
func (s *fakeSystem) set(answer string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answer, s.answers = answer, nil
}

func TestFollowerPicksTheSystemsProxy(t *testing.T) {
	captureLogs(t)
	withEnv(t, nil)
	sys := &fakeSystem{answer: "http://system.test:3128", answers: map[string]string{"intranet.test": ""}}
	withSystem(t, newFollower(sys.Proxy, false))
	for _, tc := range []struct{ url, want string }{
		{"https://music.youtube.com/watch?v=x", "http://system.test:3128"},
		{"https://rr1---sn-test.googlevideo.com/videoplayback", "http://system.test:3128"},
		// The settings' exceptions, or a setup script, send it directly.
		{"https://intranet.test/", ""},
	} {
		if got := proxyOf(t, tc.url); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.url, got, tc.want)
		}
	}
	// Loopback never asks.
	asked := sys.asked
	for _, raw := range []string{"http://127.0.0.1:41234/yt/x", "http://localhost:8080/", "http://[::1]:8080/"} {
		if got := proxyOf(t, raw); got != "" {
			t.Errorf("%s: %q", raw, got)
		}
	}
	if sys.asked != asked {
		t.Errorf("asked the system about loopback")
	}
	// A change of the settings applies to the next request.
	sys.set("")
	if got := proxyOf(t, "https://music.youtube.com/"); got != "" {
		t.Errorf("after the proxy was turned off: %q", got)
	}
}

func TestFollowerConnectsDirectlyWhenTheSystemCantAnswer(t *testing.T) {
	captureLogs(t)
	withEnv(t, nil)
	// netproxy answers none when the system can't, as without GIO or with
	// a setup script that fails; a failure connects directly too.
	for _, sys := range []*fakeSystem{{}, {answer: "http://system.test:3128", err: errors.New("the setup script failed")}} {
		withSystem(t, newFollower(sys.Proxy, false))
		if got := proxyOf(t, "https://music.youtube.com/"); got != "" {
			t.Errorf("err %v: %q, want direct", sys.err, got)
		}
	}
}

func TestFollowerLogsTheProxyWhenItChanges(t *testing.T) {
	logs := captureLogs(t)
	withEnv(t, nil)
	sys := &fakeSystem{answer: "http://who:secret@system.test:3128", answers: map[string]string{"nas.lan": ""}}
	withSystem(t, newFollower(sys.Proxy, false))
	pick := func(hosts ...string) {
		for _, host := range hosts {
			proxyOf(t, "https://"+host+"/")
		}
	}

	// Each answer is logged the first time, whichever address has it.
	pick("music.youtube.com", "music.youtube.com", "i.ytimg.com", "nas.lan", "music.youtube.com", "nas.lan")
	want := []string{
		"mixmusic: the proxy settings: connecting through http://system.test:3128, first to music.youtube.com",
		"mixmusic: the proxy settings: connecting directly, first to nas.lan",
	}
	if got := lines(logs); !slices.Equal(got, want) {
		t.Errorf("log:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if strings.Contains(logs.String(), "who") || strings.Contains(logs.String(), "secret") {
		t.Errorf("the log names the credentials:\n%s", logs)
	}

	// The proxy turned off: every address changes, logged once.
	logs.Reset()
	sys.set("")
	pick("music.youtube.com", "i.ytimg.com", "nas.lan", "lrclib.net")
	// And on again, through another proxy.
	sys.set("socks5://system.test:1080")
	pick("i.ytimg.com", "music.youtube.com")
	// And off again.
	sys.set("")
	pick("music.youtube.com", "i.ytimg.com")
	want = []string{
		"mixmusic: the proxy settings changed: connecting directly, first to music.youtube.com",
		"mixmusic: the proxy settings changed: connecting through socks5://system.test:1080, first to i.ytimg.com",
		"mixmusic: the proxy settings changed: connecting directly, first to music.youtube.com",
	}
	if got := lines(logs); !slices.Equal(got, want) {
		t.Errorf("log:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestFollowerForgetsAddressesPastItsLimit(t *testing.T) {
	logs := captureLogs(t)
	withEnv(t, nil)
	sys := &fakeSystem{answer: "http://system.test:3128"}
	f := newFollower(sys.Proxy, false)
	withSystem(t, f)
	for i := range followed + 10 {
		proxyOf(t, fmt.Sprintf("https://rr%d.googlevideo.com/", i))
	}
	if n := len(f.answers); n > followed {
		t.Errorf("remembers %d addresses", n)
	}
	if n := len(lines(logs)); n != 1 {
		t.Errorf("logged %d lines for one proxy:\n%s", n, logs)
	}
}

// lines is what was logged, a line each.
func lines(b *strings.Builder) []string {
	return strings.FieldsFunc(b.String(), func(r rune) bool { return r == '\n' })
}
