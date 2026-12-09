package sysproxy

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/netdial"
)

// A Check is what Test found of the way to an address (#660).
type Check struct {
	// Proxy is the proxy it went through, as Through names it; ""
	// directly.
	Proxy string
	// Took is how long the answer took to come, once it came.
	Took time.Duration
	// Status is the answer's HTTP status, 0 when none came.
	Status int
	// Failure is how it failed at the proxy, when AtProxy is set.
	Failure Failure
	AtProxy bool
	// TimedOut is set when time ran out, the connection's or the
	// answer's, short of the proxy.
	TimedOut bool
	// Err is why no answer came, nil when one did.
	Err error
}

// Test asks target the way MixMusic's requests go, through the proxy of
// its address, on a connection of its own: connect bounds the connection,
// to the proxy too, and its TLS, and answer the wait for the answer once
// the request went.
func Test(ctx context.Context, target string, connect, answer time.Duration) Check {
	ck := Check{Proxy: Through(target)}
	t := http.DefaultTransport.(*http.Transport).Clone()
	d := &netdial.Dialer{Timeout: connect, KeepAlive: -1}
	t.DialContext = d.DialContext
	t.TLSHandshakeTimeout = connect
	t.ResponseHeaderTimeout = answer
	t.DisableKeepAlives = true
	defer t.CloseIdleConnections()
	client := &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	// The proxy's tunnel and the TLS behind it each connect too.
	ctx, cancel := context.WithTimeout(ctx, 3*connect+answer)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		ck.Err = err
		return ck
	}
	start := time.Now()
	res, err := client.Do(req)
	if err != nil {
		ck.Err = err
		ck.Failure, ck.AtProxy = Failed(err)
		var ne net.Error
		ck.TimedOut = !ck.AtProxy && (errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout())
		return ck
	}
	res.Body.Close()
	ck.Took, ck.Status = time.Since(start), res.StatusCode
	if ck.Status == http.StatusProxyAuthRequired && ck.Proxy != "" {
		// A plain http address's request goes to the proxy, which answers
		// it itself.
		ck.Failure, ck.AtProxy = Failure{Proxy: hostOf(ck.Proxy), SignIn: true, Systems: Systems()}, true
	}
	return ck
}

// Local returns the transport of the requests to the devices of this
// network, which never take a proxy (#660): casting's, and the router's.
// Its connections are its own.
var Local = sync.OnceValue(func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	return t
})
