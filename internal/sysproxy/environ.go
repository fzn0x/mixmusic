package sysproxy

import (
	"net/url"
	"strings"

	"golang.org/x/net/http/httpproxy"
)

// envNames are the variables that hand the choice of a proxy to the
// environment, in capitals or in lower case, as MyGo's netproxy has them:
// when one is set, the environment decides alone, and the system's
// settings aren't read.
var envNames = [...]string{"HTTPS_PROXY", "HTTP_PROXY", "ALL_PROXY", "NO_PROXY"}

// environ is the environment's proxy setup.
type environ struct {
	// decides is whether one of envNames is set.
	decides bool
	// from is the variable naming the proxy MixMusic connects through, the
	// first of HTTPS_PROXY, HTTP_PROXY and ALL_PROXY that is set, and
	// server its value; both "" when only NO_PROXY is.
	from, server string
	// proxy is MixMusic's choice for an address, ytdlp yt-dlp's.
	proxy, ytdlp func(*url.URL) (*url.URL, error)
}

// readEnviron reads the environment's proxy setup with getenv: the proxy
// of HTTPS_PROXY for https addresses and of HTTP_PROXY for http ones, else
// the one of ALL_PROXY, as curl and yt-dlp take it; none for the hosts
// NO_PROXY names, as http.ProxyFromEnvironment reads it. A variable in
// lower case comes first, as Go has it.
func readEnviron(getenv func(string) string) environ {
	var e environ
	value := map[string]string{}
	for _, name := range envNames {
		v := getenv(strings.ToLower(name))
		if v == "" {
			v = getenv(name)
		}
		value[name] = v
		e.decides = e.decides || v != ""
		if e.from == "" && v != "" && name != "NO_PROXY" {
			e.from, e.server = name, v
		}
	}
	https, http, all, no := value["HTTPS_PROXY"], value["HTTP_PROXY"], value["ALL_PROXY"], value["NO_PROXY"]
	e.proxy = (&httpproxy.Config{HTTPSProxy: or(https, all), HTTPProxy: or(http, all), NoProxy: no}).ProxyFunc()
	// yt-dlp takes HTTP_PROXY for https too when HTTPS_PROXY is not set.
	e.ytdlp = (&httpproxy.Config{HTTPSProxy: or(https, http, all), HTTPProxy: or(http, all), NoProxy: no}).ProxyFunc()
	return e
}

// String says what MixMusic connects through, for the log, with no user
// name or password.
func (e environ) String() string {
	if e.from == "" {
		return "connecting directly, from NO_PROXY"
	}
	return "connecting through " + redactedServer(e.server) + ", from " + e.from
}

// or returns the first of values that is not "".
func or(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
