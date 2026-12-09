package sysproxy

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/netdial"
)

// withChoice makes c the choice of MixMusic's settings, for the test.
func withChoice(t *testing.T, c Choice) {
	t.Helper()
	old := chosen.Load()
	Choose(c)
	t.Cleanup(func() {
		chosen.Store(old)
		netdial.SetSOCKS4(nil)
		logged = systemsLine
	})
}

func TestChoiceComesBeforeTheEnvironment(t *testing.T) {
	captureLogs(t)
	withSystem(t, NewPicker(Settings{Server: "system.test:3128"}))
	withEnv(t, map[string]string{"HTTPS_PROXY": "http://env.test:8080"})

	withChoice(t, Choice{Mode: Manual, Proxy: mustURL(t, "socks5://manual.test:1080")})
	if got := proxyOf(t, "https://music.youtube.com/"); got != "socks5://manual.test:1080" {
		t.Errorf("Manual: %q", got)
	}
	withChoice(t, Choice{Mode: None})
	if got := proxyOf(t, "https://music.youtube.com/"); got != "" {
		t.Errorf("No proxy: %q", got)
	}
	// Manual with no address connects directly too.
	withChoice(t, Choice{Mode: Manual})
	if got := proxyOf(t, "https://music.youtube.com/"); got != "" {
		t.Errorf("Manual with no address: %q", got)
	}
	// System keeps today's order: the environment first.
	withChoice(t, Choice{Mode: System, Proxy: mustURL(t, "socks5://manual.test:1080")})
	if got := proxyOf(t, "https://music.youtube.com/"); got != "http://env.test:8080" {
		t.Errorf("System: %q, want the environment's", got)
	}
	withEnv(t, nil)
	if got := proxyOf(t, "https://music.youtube.com/"); got != "http://system.test:3128" {
		t.Errorf("System: %q, want the system's settings'", got)
	}
}

func TestManualBypassesAndStreams(t *testing.T) {
	captureLogs(t)
	withEnv(t, nil)
	withChoice(t, Choice{Mode: Manual, Proxy: mustURL(t, "http://who:secret@manual.test:3128"),
		Bypass: "<local>;10.0.0.0/8;*.corp.test", DirectStreams: true})
	for _, tc := range []struct{ url, want string }{
		{"https://music.youtube.com/youtubei/v1/search", "http://who:secret@manual.test:3128"},
		{"https://lrclib.net/api/get", "http://who:secret@manual.test:3128"},
		{"http://nas/", ""},
		{"http://10.1.2.3:8096/", ""},
		{"https://music.corp.test/", ""},
		{"http://127.0.0.1:41234/yt/x", ""},
		// The streams connect directly: the player API's answers, and
		// the audio.
		{"https://www.youtube.com/youtubei/v1/player?prettyPrint=false", ""},
		{"https://rr3---sn-a5mekn6s.googlevideo.com/videoplayback?id=x", ""},
	} {
		if got := proxyOf(t, tc.url); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.url, got, tc.want)
		}
	}
	withChoice(t, Choice{Mode: Manual, Proxy: mustURL(t, "http://manual.test:3128")})
	if got := proxyOf(t, "https://rr3---sn-a5mekn6s.googlevideo.com/videoplayback"); got != "http://manual.test:3128" {
		t.Errorf("the streams without Streams connect directly: %q", got)
	}
	// Casting and the router never take one.
	if Local().Proxy != nil {
		t.Error("the transport of this network's devices takes a proxy")
	}
}

func TestManualYTDLP(t *testing.T) {
	captureLogs(t)
	withEnv(t, map[string]string{"HTTPS_PROXY": "http://env.test:8080"})
	const yt = "https://music.youtube.com/"
	environ := []string{"PATH=/bin", "HTTPS_PROXY=http://env.test:8080", "no_proxy=*", "All_Proxy=socks5://x:1"}
	for _, tc := range []struct {
		c    Choice
		args []string
		env  []string
	}{
		{Choice{Mode: None}, []string{"--proxy", ""}, nil},
		{Choice{Mode: Manual, Proxy: mustURL(t, "socks4a://manual.test:1080")}, []string{"--proxy", "socks4a://manual.test:1080"}, nil},
		{Choice{Mode: Manual, Proxy: mustURL(t, "socks5://manual.test:1080"), DirectStreams: true}, []string{"--proxy", ""}, nil},
		// The sign-in stays off the command line.
		{Choice{Mode: Manual, Proxy: mustURL(t, "http://who:s%40cret@manual.test:3128")}, nil, []string{"PATH=/bin",
			"http_proxy=http://who:s%40cret@manual.test:3128", "https_proxy=http://who:s%40cret@manual.test:3128",
			"all_proxy=http://who:s%40cret@manual.test:3128"}},
	} {
		withChoice(t, tc.c)
		if got := YTDLPArgs(yt); !slices.Equal(got, tc.args) {
			t.Errorf("%+v: args %q, want %q", tc.c, got, tc.args)
		}
		if got := YTDLPEnv(yt, environ); !slices.Equal(got, tc.env) {
			t.Errorf("%+v: environment %q, want %q", tc.c, got, tc.env)
		}
	}
}

func TestChooseLogsWithoutTheSignIn(t *testing.T) {
	logs := captureLogs(t)
	withEnv(t, nil)
	c := Choice{Mode: Manual, Proxy: mustURL(t, "socks5://who:secret@manual.test:1080"), Bypass: "<local>;10.0.0.0/8", DirectStreams: true}
	withChoice(t, c)
	withChoice(t, c) // the same again logs nothing
	withChoice(t, Choice{Mode: None})
	withChoice(t, Choice{Mode: System})
	want := []string{
		"mixmusic: the proxy of MixMusic's settings: connecting through socks5://manual.test:1080, with a sign-in, except 2 addresses, YouTube's streams directly",
		"mixmusic: the proxy of MixMusic's settings: connecting directly",
		"mixmusic: the proxy of MixMusic's settings: the system's, as the environment or the system's settings name it",
	}
	if got := lines(logs); !slices.Equal(got, want) {
		t.Errorf("log:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if strings.Contains(logs.String(), "secret") || strings.Contains(logs.String(), "who") {
		t.Errorf("the log names the sign-in:\n%s", logs)
	}
}

func TestThrough(t *testing.T) {
	captureLogs(t)
	withEnv(t, nil)
	withSystem(t, nil)
	if got := Through("https://music.youtube.com/"); got != "" {
		t.Errorf("no proxy: %q", got)
	}
	withChoice(t, Choice{Mode: Manual, Proxy: mustURL(t, "socks4://who@manual.test:1080"), Bypass: "<local>"})
	for url, want := range map[string]string{
		"https://music.youtube.com/": "socks4://manual.test:1080",
		"http://nas/":                "",
		"http://localhost:8080/":     "",
	} {
		if got := Through(url); got != want {
			t.Errorf("%s: %q, want %q", url, got, want)
		}
	}
	if Systems() {
		t.Error("Manual follows the system's settings")
	}
	// Go's transport is given the SOCKS4 proxy as a SOCKS5 one, whose
	// dials netdial bridges.
	if got := proxyOf(t, "https://music.youtube.com/"); got != "socks5://manual.test:1080" {
		t.Errorf("the transport gets %q", got)
	}
}

// TestSOCKS4ThroughTheDefaultTransport reaches an address through a
// SOCKS4a proxy of the settings, as every client cloning
// http.DefaultTransport does.
func TestSOCKS4ThroughTheDefaultTransport(t *testing.T) {
	captureLogs(t)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, r.Host) }))
	defer site.Close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	asked := make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		head := make([]byte, 8)
		io.ReadFull(r, head)
		user, _ := r.ReadString(0)
		name, _ := r.ReadString(0)
		asked <- strings.TrimSuffix(user, "\x00") + "@" + strings.TrimSuffix(name, "\x00")
		c.Write([]byte{0, 90, 0, 0, 0, 0, 0, 0})
		up, err := net.Dial("tcp", site.Listener.Addr().String())
		if err != nil {
			return
		}
		go io.Copy(up, r)
		io.Copy(c, up)
	}()
	withChoice(t, Choice{Mode: Manual, Proxy: mustURL(t, "socks4a://listener@"+ln.Addr().String())})
	client := &http.Client{Transport: http.DefaultTransport.(*http.Transport).Clone()}
	res, err := client.Get("http://music.test/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != "music.test" {
		t.Errorf("answered %q", body)
	}
	if got := <-asked; got != "listener@music.test" {
		t.Errorf("the proxy was asked for %q", got)
	}
}

// connectProxy is an HTTP proxy that tunnels CONNECT requests to the one
// address it reaches, for the sign-in user:password, or for anyone with
// no sign-in.
func connectProxy(t *testing.T, to, signIn string) *httptest.Server {
	p := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if signIn != "" && r.Header.Get("Proxy-Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte(signIn)) {
			w.Header().Set("Proxy-Authenticate", `Basic realm="proxy"`)
			w.WriteHeader(http.StatusProxyAuthRequired)
			return
		}
		if r.Method != http.MethodConnect {
			http.Error(w, "CONNECT only", http.StatusForbidden)
			return
		}
		up, err := net.Dial("tcp", to)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		conn, buf, _ := w.(http.Hijacker).Hijack()
		io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n")
		go func() { io.Copy(up, buf); up.Close() }()
		io.Copy(conn, up)
		conn.Close()
	}))
	t.Cleanup(p.Close)
	return p
}

// youtube stands for YouTube Music's address the test connection asks,
// over TLS, answering 204: clients of its own trust it.
func youtube(t *testing.T) *httptest.Server {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	t.Cleanup(s.Close)
	tr := http.DefaultTransport.(*http.Transport)
	before := tr.TLSClientConfig
	tr.TLSClientConfig = s.Client().Transport.(*http.Transport).TLSClientConfig
	t.Cleanup(func() { tr.TLSClientConfig = before })
	return s
}

func TestTestNamesWhatHappened(t *testing.T) {
	captureLogs(t)
	withEnv(t, nil)
	withSystem(t, nil)
	site := youtube(t)
	target := site.URL + "/generate_204"
	proxy := connectProxy(t, site.Listener.Addr().String(), "who:secret")
	proxyURL := func(user string) *url.URL {
		u := mustURL(t, proxy.URL)
		if user != "" {
			u.User = url.UserPassword(user, "secret")
		}
		return u
	}
	// httptest's addresses are loopback ones, which never take a proxy:
	// the test's site goes by the name its certificate has, which only
	// the proxy reaches.
	target = strings.Replace(target, "127.0.0.1", "example.com", 1)

	withChoice(t, Choice{Mode: Manual, Proxy: proxyURL("who")})
	ck := Test(context.Background(), target, 10*time.Second, 10*time.Second)
	if ck.Err != nil || ck.Status != http.StatusNoContent || ck.Took <= 0 || ck.Proxy != "http://"+proxy.Listener.Addr().String() {
		t.Errorf("signed in: %+v", ck)
	}

	withChoice(t, Choice{Mode: Manual, Proxy: proxyURL("someone")})
	ck = Test(context.Background(), target, 10*time.Second, 10*time.Second)
	if !ck.AtProxy || !ck.Failure.SignIn || ck.Failure.Proxy != proxy.Listener.Addr().String() || ck.Failure.Systems {
		t.Errorf("refused sign-in: %+v", ck)
	}
	if f, ok := Failed(ck.Err); !ok || !f.SignIn {
		t.Errorf("Failed(%v): %+v, %v", ck.Err, f, ok)
	}

	// A proxy that isn't there.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	gone := ln.Addr().String()
	ln.Close()
	withChoice(t, Choice{Mode: Manual, Proxy: mustURL(t, "http://"+gone)})
	ck = Test(context.Background(), target, 10*time.Second, 10*time.Second)
	if !ck.AtProxy || ck.Failure.SignIn || ck.Failure.Proxy != gone {
		t.Errorf("no answer: %+v", ck)
	}

	// A proxy that never answers the tunnel's request.
	silent, _ := net.Listen("tcp", "127.0.0.1:0")
	defer silent.Close()
	go func() {
		for {
			c, err := silent.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(io.Discard, bufio.NewReader(c)) }()
		}
	}()
	withChoice(t, Choice{Mode: Manual, Proxy: mustURL(t, "http://"+silent.Addr().String())})
	ck = Test(context.Background(), target, 200*time.Millisecond, 200*time.Millisecond)
	if !ck.TimedOut || ck.AtProxy {
		t.Errorf("silent: %+v", ck)
	}
}

func TestFailedNamesTheProxy(t *testing.T) {
	captureLogs(t)
	withEnv(t, nil)
	withSystem(t, nil)
	withChoice(t, Choice{Mode: Manual, Proxy: mustURL(t, "socks5://who:secret@manual.test:1080")})
	dial := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	for _, tc := range []struct {
		err  error
		want Failure
		ok   bool
	}{
		{&url.Error{Op: "Get", URL: "https://lrclib.net/api", Err: &net.OpError{Op: "proxyconnect", Net: "tcp", Err: dial}},
			Failure{Proxy: "manual.test:1080"}, true},
		{&url.Error{Op: "Get", URL: "https://lrclib.net/api", Err: &net.OpError{Op: "socks connect", Err: errors.New("username/password authentication failed")}},
			Failure{Proxy: "manual.test:1080", SignIn: true}, true},
		{&url.Error{Op: "Get", URL: "https://lrclib.net/api", Err: &net.OpError{Op: "socks connect", Err: io.ErrUnexpectedEOF}},
			Failure{Proxy: "manual.test:1080"}, true},
		{&url.Error{Op: "Get", URL: "https://lrclib.net/api", Err: &ConnectError{Proxy: "corp.test:3128", Status: 403, text: "403 Forbidden"}},
			Failure{Proxy: "corp.test:3128", Status: 403}, true},
		// yt-dlp's runs fail at YouTube Music's proxy.
		{errors.Join(errors.New("yt-dlp: unable to download"), YTDLPFailure("('Unable to connect to proxy', OSError('Tunnel connection failed: 407 Proxy Authentication Required'))")),
			Failure{Proxy: "manual.test:1080", SignIn: true}, true},
		{&url.Error{Op: "Get", URL: "https://lrclib.net/api", Err: &net.OpError{Op: "socks connect", Err: errors.New("unknown error host unreachable")}}, Failure{}, false},
		{&url.Error{Op: "Get", URL: "https://lrclib.net/api", Err: dial}, Failure{}, false},
		{nil, Failure{}, false},
	} {
		if got, ok := Failed(tc.err); got != tc.want || ok != tc.ok {
			t.Errorf("%v: %+v, %v; want %+v, %v", tc.err, got, ok, tc.want, tc.ok)
		}
	}
}

func TestYTDLPFailure(t *testing.T) {
	for msg, want := range map[string]error{
		"yt-dlp: Unable to download API page: ('Unable to connect to proxy', NewConnectionError('Failed to establish a new connection'))": ErrNoAnswer,
		"yt-dlp: Unable to download webpage: <urlopen error Tunnel connection failed: 407 Proxy Authentication Required>":                 ErrSignIn,
		"yt-dlp: Unable to download webpage: [Errno 2] unknown username or invalid password":                                              ErrSignIn,
		"yt-dlp: Unable to download webpage: <urlopen error Tunnel connection failed: 403 Forbidden>":                                     nil,
		"yt-dlp: Video unavailable": nil,
	} {
		if got := YTDLPFailure(msg); got != want {
			t.Errorf("%s: %v, want %v", msg, got, want)
		}
	}
}
