package sysproxy

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/fzn0x/mixmusic/internal/netdial"
)

// A Failure is how a request failed at its proxy (#660), which the windows
// name: a song, a search or a run of yt-dlp.
type Failure struct {
	// Proxy is the proxy's host and port.
	Proxy string
	// SignIn is set when the proxy refused the sign-in, or asked for one
	// it wasn't given.
	SignIn bool
	// Status is the HTTP status the proxy answered a tunnel's request
	// with, other than 200 and 407; 0 when it didn't answer.
	Status int
	// Systems is set when the proxy is the system's settings', which
	// change it, rather than MixMusic's own.
	Systems bool
}

// The failures of yt-dlp's requests at their proxy, as YTDLPFailure tells
// them.
var (
	ErrNoAnswer = errors.New("the proxy did not answer")
	ErrSignIn   = errors.New("the proxy refused the sign-in")
)

// A ConnectError is a proxy's answer, other than 200, to the request of a
// tunnel, which Go's transport says in its status's words alone.
type ConnectError struct {
	// Proxy is the proxy's host and port, and Status its answer.
	Proxy  string
	Status int
	text   string
}

func (e *ConnectError) Error() string { return "the proxy at " + e.Proxy + " answered " + e.text }

// connectResponse is http.DefaultTransport's OnProxyConnectResponse: a
// ConnectError for an answer other than 200.
func connectResponse(_ context.Context, proxy *url.URL, _ *http.Request, res *http.Response) error {
	if res.StatusCode == http.StatusOK {
		return nil
	}
	return &ConnectError{Proxy: proxy.Host, Status: res.StatusCode, text: res.Status}
}

// Failed tells whether err is the failure of a request at its proxy, and
// how: the proxy didn't answer, refused the sign-in, or answered another
// status than a tunnel's. The proxy is the one MixMusic takes for the
// address of the request, or YouTube Music's, as for a run of yt-dlp,
// when err names none.
func Failed(err error) (Failure, bool) {
	var f Failure
	var ce *ConnectError
	switch {
	case err == nil:
		return f, false
	case errors.As(err, &ce):
		f.Proxy, f.Status, f.SignIn = ce.Proxy, ce.Status, ce.Status == http.StatusProxyAuthRequired
		if f.SignIn {
			f.Status = 0
		}
	case errors.Is(err, ErrSignIn) || errors.Is(err, netdial.ErrUserID) || socksSignIn(err):
		f.SignIn = true
	case errors.Is(err, ErrNoAnswer) || noAnswer(err):
	default:
		return f, false
	}
	target := "https://music.youtube.com/"
	var ue *url.Error
	if errors.As(err, &ue) {
		target = ue.URL
	}
	if f.Proxy == "" {
		p := Through(target)
		if p == "" {
			// The choice changed since: the proxy is no longer known.
			return f, false
		}
		f.Proxy = hostOf(p)
	}
	f.Systems = Systems()
	return f, true
}

// hostOf is the host and port of a proxy's name, as Through gives it.
func hostOf(name string) string {
	_, host, _ := strings.Cut(name, "://")
	return host
}

// socksSignIn reports whether err is a SOCKS5 proxy's refusal of the
// sign-in, or its asking for one, in the words of Go's transport.
func socksSignIn(err error) bool {
	var oe *net.OpError
	if !errors.As(err, &oe) || oe.Op != "socks connect" || oe.Err == nil {
		return false
	}
	switch oe.Err.Error() {
	case "username/password authentication failed", "no acceptable authentication methods", "invalid username/password":
		return true
	}
	return false
}

// noAnswer reports whether err is a request's failure to reach its proxy,
// as Go's transport tells it: the connection to the proxy, or its TLS,
// failed (proxyconnect), or the proxy hung up, or never answered, during
// the SOCKS handshake. A SOCKS proxy that answered it couldn't connect
// did answer.
func noAnswer(err error) bool {
	var oe *net.OpError
	if !errors.As(err, &oe) {
		return false
	}
	switch {
	case oe.Op == "proxyconnect":
		return true
	case oe.Op != "socks connect" || oe.Err == nil:
		return false
	case errors.Is(oe.Err, netdial.ErrRefused), strings.HasPrefix(oe.Err.Error(), "unknown error "):
		return false
	}
	return true
}

// YTDLPFailure is ErrSignIn or ErrNoAnswer when msg, an error yt-dlp
// printed, tells that its proxy refused the sign-in or didn't answer, in
// the words of yt-dlp's SOCKS client and of the Python libraries it sends
// requests with; nil otherwise. A proxy that answered a tunnel's request
// with another status keeps yt-dlp's words.
func YTDLPFailure(msg string) error {
	lower := strings.ToLower(msg)
	for _, m := range []string{"407 proxy authentication required", "unknown username or invalid password",
		"all offered authentication methods were rejected", "identd"} {
		if strings.Contains(lower, m) {
			return ErrSignIn
		}
	}
	if strings.Contains(lower, "tunnel connection failed") {
		return nil
	}
	for _, m := range []string{"unable to connect to proxy", "cannot connect to proxy"} {
		if strings.Contains(lower, m) {
			return ErrNoAnswer
		}
	}
	return nil
}
