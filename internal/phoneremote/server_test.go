package phoneremote

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/remote"
)

// fakeHost is a Host that records what the page asks of it.
type fakeHost struct {
	mu      sync.Mutex
	state   remote.State
	did     []remote.Command
	watch   []func()
	allow   bool
	asked   []string
	code    string
	cancel  func()
	hidden  int
	played  []string
	queries []string
}

func (h *fakeHost) State() remote.State {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.state
}

func (h *fakeHost) Do(c remote.Command) {
	h.mu.Lock()
	h.did = append(h.did, c)
	h.mu.Unlock()
}

func (h *fakeHost) Watch(fn func()) func() {
	h.mu.Lock()
	h.watch = append(h.watch, fn)
	h.mu.Unlock()
	return func() {}
}

func (h *fakeHost) poke() {
	h.mu.Lock()
	fns := h.watch
	h.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

func (h *fakeHost) Cover(_ context.Context, entry string) ([]byte, error) {
	if entry == "e1" {
		return []byte("\x89PNG\r\n\x1a\n...."), nil
	}
	return nil, errors.New("no cover")
}

func (h *fakeHost) Search(_ context.Context, q string) (json.RawMessage, error) {
	h.mu.Lock()
	h.queries = append(h.queries, q)
	h.mu.Unlock()
	return json.RawMessage(`{"results":[{"id":"s1","kind":"song","title":"A song"}]}`), nil
}

func (h *fakeHost) Play(_ context.Context, id, when string) error {
	h.mu.Lock()
	h.played = append(h.played, id+" "+when)
	h.mu.Unlock()
	return nil
}

func (h *fakeHost) Look() Look {
	return Look{Computer: "Desk", Lang: "en", Dir: "ltr", Words: map[string]string{"play": "Play"}}
}

func (h *fakeHost) Ask(context.Context, string) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.asked = append(h.asked, "asked")
	return h.allow, nil
}

func (h *fakeHost) ShowCode(_, code string, _ time.Time, cancel func()) func() {
	h.mu.Lock()
	h.code, h.cancel = code, cancel
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		h.hidden++
		h.mu.Unlock()
	}
}

// clock is a clock tests move by hand.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// served starts a server of h on 127.0.0.1, with phones kept when keep,
// and returns it, its address and its clock.
func served(t *testing.T, h *fakeHost, keep bool) (*Server, string, *clock) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	clk := &clock{now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	s := New(Config{Addr: ln.Addr().String(), Host: h, Keep: keep, Now: clk.Now})
	go func() { _ = s.Serve(ln) }()
	t.Cleanup(s.Close)
	return s, ln.Addr().String(), clk
}

// call makes a call to the server at addr, as the page does.
func call(t *testing.T, addr, method, path, token string, body any, tweak ...func(*http.Request)) (*http.Response, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		r = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, "http://"+addr+path, r)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for _, f := range tweak {
		f(req)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	return res, data
}

// pairOne pairs a phone by the QR code's secret, the user allowing it,
// and returns its token.
func pairOne(t *testing.T, s *Server, h *fakeHost, addr string) string {
	t.Helper()
	h.mu.Lock()
	h.allow = true
	h.mu.Unlock()
	url, _ := s.URL()
	_, secret, _ := strings.Cut(url, "#")
	res, data := call(t, addr, "POST", "/api/pair", "", map[string]string{"name": "My phone", "secret": secret})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("pairing: %d %s", res.StatusCode, data)
	}
	var out struct{ Token string }
	_ = json.Unmarshal(data, &out)
	if out.Token == "" {
		t.Fatalf("no token: %s", data)
	}
	return out.Token
}

func TestPageAndPolicy(t *testing.T) {
	_, addr, _ := served(t, &fakeHost{}, false)
	res, data := call(t, addr, "GET", "/", "", nil)
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") || !bytes.Contains(data, []byte("app.js")) {
		t.Fatalf("the page: %d %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	csp := res.Header.Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'none'", "script-src 'self'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("the policy %q lacks %q", csp, want)
		}
	}
	for _, path := range []string{"/app.js", "/app.css", "/icon.svg"} {
		if res, _ := call(t, addr, "GET", path, "", nil); res.StatusCode != 200 {
			t.Errorf("%s: %d", path, res.StatusCode)
		}
	}
	for _, path := range []string{"/page/app.js", "/../go.mod", "/secret.txt"} {
		if res, _ := call(t, addr, "GET", path, "", nil); res.StatusCode != 404 {
			t.Errorf("%s: %d, want 404", path, res.StatusCode)
		}
	}
	if res, _ := call(t, addr, "POST", "/", "", map[string]string{}); res.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST /: %d", res.StatusCode)
	}
}

func TestRefusesOtherHostsAndSites(t *testing.T) {
	_, addr, _ := served(t, &fakeHost{}, false)
	if res, _ := call(t, addr, "GET", "/", "", nil, func(r *http.Request) { r.Host = "rebind.example:8285" }); res.StatusCode != http.StatusMisdirectedRequest {
		t.Errorf("another host: %d", res.StatusCode)
	}
	if res, _ := call(t, addr, "POST", "/api/code", "", map[string]string{"name": "x"}, func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") }); res.StatusCode != http.StatusForbidden {
		t.Errorf("another origin: %d", res.StatusCode)
	}
	if res, _ := call(t, addr, "GET", "/api/look", "", nil, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }); res.StatusCode != http.StatusForbidden {
		t.Errorf("another site: %d", res.StatusCode)
	}
	if res, _ := call(t, addr, "GET", "/api/look", "", nil, func(r *http.Request) { r.Header.Set("Origin", "http://"+addr) }); res.StatusCode != 200 {
		t.Errorf("the page's own origin: %d", res.StatusCode)
	}
	// A link another app opens opens the page.
	if res, _ := call(t, addr, "GET", "/", "", nil, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }); res.StatusCode != 200 {
		t.Errorf("the page from a link elsewhere: %d", res.StatusCode)
	}
}

func TestWritesAreSmallJSON(t *testing.T) {
	_, addr, _ := served(t, &fakeHost{}, false)
	res, _ := call(t, addr, "POST", "/api/code", "", map[string]string{"name": "x"}, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") })
	if res.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain: %d", res.StatusCode)
	}
	res, _ = call(t, addr, "POST", "/api/code", "", map[string]string{"name": strings.Repeat("x", 2000)})
	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("2 KB: %d", res.StatusCode)
	}
}

func TestPairBySecret(t *testing.T) {
	h := &fakeHost{state: remote.State{Playing: true, Volume: 0.5}}
	s, addr, clk := served(t, h, false)
	if res, _ := call(t, addr, "GET", "/api/state", "", nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unpaired state: %d", res.StatusCode)
	}
	url, until := s.URL()
	if !strings.HasPrefix(url, "http://"+addr+"/#") || !until.Equal(clk.Now().Add(2*time.Minute)) {
		t.Fatalf("URL %q until %v", url, until)
	}
	if again, _ := s.URL(); again != url {
		t.Errorf("the URL changed before it was used: %q, %q", url, again)
	}
	_, secret, _ := strings.Cut(url, "#")
	if len(secret) < 43 {
		t.Errorf("a secret of %d characters, want 256 bits", len(secret))
	}
	token := pairOne(t, s, h, addr)
	res, data := call(t, addr, "GET", "/api/state", token, nil)
	if res.StatusCode != 200 || !strings.Contains(string(data), `"playing":true`) {
		t.Fatalf("state: %d %s", res.StatusCode, data)
	}
	// The secret works once.
	res, data = call(t, addr, "POST", "/api/pair", "", map[string]string{"name": "Other", "secret": secret})
	if res.StatusCode != http.StatusForbidden || !strings.Contains(string(data), "expired") {
		t.Errorf("the secret again: %d %s", res.StatusCode, data)
	}
	if next, _ := s.URL(); next == url {
		t.Error("the URL stayed once its secret was used")
	}
	phones := s.Phones()
	if len(phones) != 1 || phones[0].Name != "My phone" || phones[0].Hash != hashOf(token) || strings.Contains(phones[0].Hash, token) {
		t.Errorf("phones %+v", phones)
	}
}

func TestPairBySecretRefused(t *testing.T) {
	h := &fakeHost{}
	s, addr, clk := served(t, h, false)
	url, _ := s.URL()
	_, secret, _ := strings.Cut(url, "#")
	res, data := call(t, addr, "POST", "/api/pair", "", map[string]string{"name": "Phone", "secret": secret})
	if res.StatusCode != http.StatusForbidden || !strings.Contains(string(data), "refused") {
		t.Errorf("refused: %d %s", res.StatusCode, data)
	}
	// A secret run out pairs nothing.
	url, _ = s.URL()
	_, secret, _ = strings.Cut(url, "#")
	clk.add(2*time.Minute + time.Second)
	h.allow = true
	res, data = call(t, addr, "POST", "/api/pair", "", map[string]string{"name": "Phone", "secret": secret})
	if res.StatusCode != http.StatusForbidden || !strings.Contains(string(data), "expired") {
		t.Errorf("run out: %d %s", res.StatusCode, data)
	}
	if len(s.Phones()) != 0 {
		t.Errorf("phones %+v", s.Phones())
	}
}

func TestPairByCode(t *testing.T) {
	h := &fakeHost{}
	s, addr, _ := served(t, h, false)
	ask := func() string {
		t.Helper()
		res, data := call(t, addr, "POST", "/api/code", "", map[string]string{"name": "  Kitchen\tphone "})
		if res.StatusCode != 200 {
			t.Fatalf("asking a code: %d %s", res.StatusCode, data)
		}
		var out struct{ Ask string }
		_ = json.Unmarshal(data, &out)
		return out.Ask
	}
	a := ask()
	if len(h.code) != 6 {
		t.Fatalf("the code shown %q", h.code)
	}
	// Another phone waits while one pairs.
	if res, _ := call(t, addr, "POST", "/api/code", "", map[string]string{"name": "Other"}); res.StatusCode != http.StatusConflict {
		t.Errorf("a second code: %d", res.StatusCode)
	}
	wrong := "000000"
	if h.code == wrong {
		wrong = "111111"
	}
	res, data := call(t, addr, "POST", "/api/pair", "", map[string]string{"name": "x", "ask": a, "code": wrong})
	if res.StatusCode != http.StatusForbidden || !strings.Contains(string(data), "wrong") {
		t.Errorf("a wrong code: %d %s", res.StatusCode, data)
	}
	// One try: the right code no longer pairs.
	res, data = call(t, addr, "POST", "/api/pair", "", map[string]string{"name": "x", "ask": a, "code": h.code})
	if res.StatusCode != http.StatusForbidden || !strings.Contains(string(data), "expired") {
		t.Errorf("after one try: %d %s", res.StatusCode, data)
	}
	if h.hidden == 0 {
		t.Error("the code still shows")
	}
	a = ask()
	shown := h.code[:3] + " " + h.code[3:]
	res, data = call(t, addr, "POST", "/api/pair", "", map[string]string{"name": "ignored", "ask": a, "code": shown})
	if res.StatusCode != 200 {
		t.Fatalf("the right code: %d %s", res.StatusCode, data)
	}
	if p := s.Phones(); len(p) != 1 || p[0].Name != "Kitchen phone" {
		t.Errorf("phones %+v, want the name given as it asked", p)
	}
}

func TestPairByCodeCanceled(t *testing.T) {
	h := &fakeHost{}
	_, addr, _ := served(t, h, false)
	_, data := call(t, addr, "POST", "/api/code", "", map[string]string{"name": "Phone"})
	var out struct{ Ask string }
	_ = json.Unmarshal(data, &out)
	h.cancel()
	res, data := call(t, addr, "POST", "/api/pair", "", map[string]string{"name": "Phone", "ask": out.Ask, "code": h.code})
	if res.StatusCode != http.StatusForbidden || !strings.Contains(string(data), "canceled") {
		t.Errorf("canceled: %d %s", res.StatusCode, data)
	}
	if res, _ := call(t, addr, "POST", "/api/code", "", map[string]string{"name": "Phone"}); res.StatusCode != 200 {
		t.Errorf("a code after one canceled: %d", res.StatusCode)
	}
}

func TestBurst(t *testing.T) {
	h := &fakeHost{}
	s, addr, clk := served(t, h, false)
	token := pairOne(t, s, h, addr)
	codes := map[int]int{}
	for range burst + 1 {
		res, _ := call(t, addr, "GET", "/api/state", token, nil)
		codes[res.StatusCode]++
	}
	if codes[200] != burst || codes[http.StatusTooManyRequests] != 1 {
		t.Errorf("a burst of %d: %v", burst+1, codes)
	}
	clk.add(200 * time.Millisecond)
	if res, _ := call(t, addr, "GET", "/api/state", token, nil); res.StatusCode != 200 {
		t.Errorf("a fifth of a second on: %d", res.StatusCode)
	}
}

func TestCommandsRunOnce(t *testing.T) {
	h := &fakeHost{}
	s, addr, _ := served(t, h, false)
	token := pairOne(t, s, h, addr)
	send := func(body map[string]any) int {
		res, _ := call(t, addr, "POST", "/api/command", token, body)
		return res.StatusCode
	}
	if c := send(map[string]any{"id": "a1", "op": "volume", "volume": 2}); c != http.StatusNoContent {
		t.Fatalf("volume: %d", c)
	}
	if c := send(map[string]any{"id": "a1", "op": "volume", "volume": 2}); c != http.StatusNoContent {
		t.Fatalf("again: %d", c)
	}
	for _, bad := range []map[string]any{{"id": "b", "op": "format"}, {"id": "c", "op": "like", "liked": true}, {"op": "play"}, {"id": "d", "op": "repeat", "repeat": "twice"}} {
		if c := send(bad); c != http.StatusBadRequest {
			t.Errorf("%v: %d", bad, c)
		}
	}
	if len(h.did) != 1 || h.did[0].Op != remote.OpVolume || h.did[0].Volume != 1 {
		t.Errorf("did %+v, want one volume at 1", h.did)
	}
}

func TestUnusedPhonesPairAgain(t *testing.T) {
	h := &fakeHost{}
	s, addr, clk := served(t, h, false)
	token := pairOne(t, s, h, addr)
	clk.add(29 * time.Minute)
	if res, _ := call(t, addr, "GET", "/api/state", token, nil); res.StatusCode != 200 {
		t.Fatalf("29 minutes on: %d", res.StatusCode)
	}
	clk.add(31 * time.Minute)
	if res, _ := call(t, addr, "GET", "/api/state", token, nil); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("31 minutes unused: %d", res.StatusCode)
	}

	var told []Phone
	h2 := &fakeHost{}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	clk2 := &clock{now: clk.Now()}
	kept := New(Config{Addr: ln.Addr().String(), Host: h2, Keep: true, Now: clk2.Now, OnPhones: func(p []Phone) { told = p }})
	go func() { _ = kept.Serve(ln) }()
	defer kept.Close()
	token = pairOne(t, kept, h2, ln.Addr().String())
	if len(told) != 1 {
		t.Fatalf("told %+v", told)
	}
	clk2.add(48 * time.Hour)
	if res, _ := call(t, ln.Addr().String(), "GET", "/api/state", token, nil); res.StatusCode != 200 {
		t.Errorf("kept, 2 days unused: %d", res.StatusCode)
	}
}

func TestSearchPlayAndCover(t *testing.T) {
	h := &fakeHost{}
	s, addr, _ := served(t, h, false)
	token := pairOne(t, s, h, addr)
	res, data := call(t, addr, "POST", "/api/search", token, map[string]string{"query": " lantern "})
	if res.StatusCode != 200 || !strings.Contains(string(data), "A song") || h.queries[0] != "lantern" {
		t.Errorf("search: %d %s %v", res.StatusCode, data, h.queries)
	}
	if res, _ := call(t, addr, "POST", "/api/play", token, map[string]string{"id": "s1", "when": "next"}); res.StatusCode != http.StatusNoContent || h.played[0] != "s1 next" {
		t.Errorf("play: %d %v", res.StatusCode, h.played)
	}
	if res, _ := call(t, addr, "POST", "/api/play", token, map[string]string{"id": "s1", "when": "tomorrow"}); res.StatusCode != http.StatusBadRequest {
		t.Errorf("play tomorrow: %d", res.StatusCode)
	}
	if res, _ := call(t, addr, "GET", "/api/cover?entry=e1", token, nil); res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" {
		t.Errorf("cover: %d %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if res, _ := call(t, addr, "GET", "/api/cover?entry=e2", token, nil); res.StatusCode != 404 {
		t.Errorf("no cover: %d", res.StatusCode)
	}
}

// TestEvents streams the state at once and as it changes, and ends the
// stream of a phone removed.
func TestEvents(t *testing.T) {
	h := &fakeHost{state: remote.State{Volume: 0.25}}
	s, addr, _ := served(t, h, false)
	token := pairOne(t, s, h, addr)
	req, _ := http.NewRequest("GET", "http://"+addr+"/api/events", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("type %q", res.Header.Get("Content-Type"))
	}
	lines := bufio.NewScanner(res.Body)
	next := func() string {
		t.Helper()
		for lines.Scan() {
			if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				return data
			}
		}
		return ""
	}
	if first := next(); !strings.Contains(first, `"volume":0.25`) {
		t.Fatalf("first event %q", first)
	}
	h.mu.Lock()
	h.state.Volume = 0.75
	h.mu.Unlock()
	h.poke()
	if second := next(); !strings.Contains(second, `"volume":0.75`) {
		t.Fatalf("second event %q", second)
	}
	s.Remove(s.Phones()[0].ID)
	done := make(chan struct{})
	go func() {
		for lines.Scan() {
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the stream of a phone removed goes on")
	}
	if res, _ := call(t, addr, "GET", "/api/state", token, nil); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("a phone removed: %d", res.StatusCode)
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{" a\x00b  c ": "ab c", "": "", "\t\n": "", strings.Repeat("é", 50): strings.Repeat("é", 40)} {
		got, ok := cleanName(in)
		if got != want || ok != (want != "") {
			t.Errorf("cleanName(%q) = %q, %v", in, got, ok)
		}
	}
}

func TestNewCode(t *testing.T) {
	for range 100 {
		c := newCode()
		if len(c) != 6 || strings.Trim(c, "0123456789") != "" {
			t.Fatalf("code %q", c)
		}
	}
}
