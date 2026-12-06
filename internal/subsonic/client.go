// Package subsonic is a client of the Subsonic API, version 1.16.1
// (https://www.subsonic.org/pages/api.jsp), and of OpenSubsonic's
// additions to it (https://opensubsonic.github.io/docs/), which Navidrome,
// gonic, Airsonic and the other Subsonic servers speak: a sources.Source
// of the user's own server.
//
// It signs each call in with a salted token, the MD5 of the password and
// a salt of its own, and sends the password itself, hex-encoded, only once
// the server refuses tokens (error 41), as servers that check passwords
// with LDAP do. An API key of OpenSubsonic's goes in place of both, without
// the user's name. Its answers are asked for in JSON.
package subsonic

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

const (
	// APIVersion is the version of the API the client speaks.
	APIVersion = "1.16.1"
	// clientName is how the client names itself to the server, c.
	clientName = "MixMusic"
	// maxAnswer bounds the bytes of an answer: the artists of a library of
	// tens of thousands of albums fit.
	maxAnswer = 64 << 20
)

// The codes of the API's errors that the client tells apart.
const (
	codeWrongPassword = 40
	codeNoTokens      = 41
	codeNoMechanism   = 42
	codeConflicting   = 43
	codeInvalidKey    = 44
	codeNotAuthorized = 50
	codeNotFound      = 70
	apiKeyExtension   = "apiKeyAuthentication"
)

var (
	// ErrNotServer is why a call failed whose answer isn't the API's:
	// the address is of something else, or of a server's pages.
	ErrNotServer = errors.New("subsonic: the answer isn't the Subsonic API's")
	// ErrNoAPIKeys is why a sign-in with an API key failed on a server that
	// takes none.
	ErrNoAPIKeys = errors.New("subsonic: the server takes no API keys")
)

// Error is the server's refusal of a call: its code and its message.
type Error struct {
	Code    int
	Message string
	// HelpURL, of OpenSubsonic's, tells where to get past it, as where to
	// make an API key.
	HelpURL string
}

func (e *Error) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("subsonic: error %d", e.Code)
	}
	return fmt.Sprintf("subsonic: %s (error %d)", e.Message, e.Code)
}

// Refused reports whether err is the server refusing the sign-in: a wrong
// user name or password, an API key it doesn't know, or a way of signing
// in it doesn't take.
func Refused(err error) bool {
	var e *Error
	if !errors.As(err, &e) {
		return errors.Is(err, ErrNoAPIKeys)
	}
	switch e.Code {
	case codeWrongPassword, codeNoTokens, codeNoMechanism, codeConflicting, codeInvalidKey:
		return true
	}
	return false
}

// NotFound reports whether err is the server answering that it has no
// such item.
func NotFound(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == codeNotFound
}

// Credentials sign in to a server: its address, without /rest, and the
// user's name and password, or an API key in their place.
type Credentials struct {
	Server   string `json:"server"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
	APIKey   string `json:"apiKey,omitempty"`
}

// Client calls a server's API.
type Client struct {
	http  *http.Client
	creds Credentials
	// rest is the address of the API, the server's /rest/.
	rest string

	mu sync.Mutex
	// plain is set once the server refused tokens: the password goes
	// itself, hex-encoded.
	plain bool
	// kind is the server's name, as its answers tell it.
	kind string
}

// New returns a client of the server of c, which calls it with client.
func New(c Credentials, client *http.Client) *Client {
	if client == nil {
		client = http.DefaultClient
	}
	return &Client{http: client, creds: c, rest: strings.TrimRight(c.Server, "/") + "/rest/"}
}

// auth returns the parameters every call carries: the version, the
// client's name, the format, and the sign-in.
func (c *Client) auth() url.Values {
	v := url.Values{"v": {APIVersion}, "c": {clientName}, "f": {"json"}}
	c.mu.Lock()
	plain := c.plain
	c.mu.Unlock()
	switch {
	case c.creds.APIKey != "":
		v.Set("apiKey", c.creds.APIKey)
	case plain:
		v.Set("u", c.creds.User)
		v.Set("p", "enc:"+hex.EncodeToString([]byte(c.creds.Password)))
	default:
		salt := newSalt()
		sum := md5.Sum([]byte(c.creds.Password + salt))
		v.Set("u", c.creds.User)
		v.Set("t", hex.EncodeToString(sum[:]))
		v.Set("s", salt)
	}
	return v
}

// newSalt is a salt of 12 random hex digits, new for each call.
func newSalt() string {
	var b [6]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// address is the address of method, with params, without the sign-in.
func (c *Client) address(method string, params url.Values) string {
	if len(params) == 0 {
		return c.rest + method
	}
	return c.rest + method + "?" + params.Encode()
}

// Authorize adds the sign-in to req, a request of one of the server's
// addresses of its API, as of a cover or a stream, and reports whether it
// is one: the addresses carry none, so that they can be kept.
func (c *Client) Authorize(req *http.Request) bool {
	if !strings.HasPrefix(req.URL.Scheme+"://"+req.URL.Host+req.URL.Path, c.rest) {
		return false
	}
	q := req.URL.Query()
	for k, v := range c.auth() {
		q[k] = v
	}
	req.URL.RawQuery = q.Encode()
	return true
}

// call calls method with params, and decodes the payload of its answer
// into out, if not nil. A server that refuses tokens is asked again with
// the password.
func (c *Client) call(ctx context.Context, method string, params url.Values, out any) (header, error) {
	h, err := c.callOnce(ctx, method, params, out)
	var e *Error
	if errors.As(err, &e) && e.Code == codeNoTokens && c.creds.APIKey == "" {
		c.mu.Lock()
		again := !c.plain
		c.plain = true
		c.mu.Unlock()
		if again {
			return c.callOnce(ctx, method, params, out)
		}
	}
	return h, err
}

func (c *Client) callOnce(ctx context.Context, method string, params url.Values, out any) (header, error) {
	q := c.auth()
	for k, v := range params {
		q[k] = v
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.rest+method+"?"+q.Encode(), nil)
	if err != nil {
		return header{}, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		// The address carries the sign-in: the error names the method alone.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return header{}, fmt.Errorf("subsonic: %s: %w", method, err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return header{}, fmt.Errorf("subsonic: %s: %w", method, err)
	}
	var env struct {
		Response json.RawMessage `json:"subsonic-response"`
	}
	if err := json.Unmarshal(body, &env); err != nil || len(env.Response) == 0 || bytes.Equal(env.Response, []byte("null")) {
		return header{}, fmt.Errorf("%w (HTTP %d)", ErrNotServer, res.StatusCode)
	}
	var h header
	if err := json.Unmarshal(env.Response, &h); err != nil || h.Status == "" {
		return header{}, fmt.Errorf("%w (HTTP %d)", ErrNotServer, res.StatusCode)
	}
	if h.Type != "" {
		c.mu.Lock()
		c.kind = h.Type
		c.mu.Unlock()
	}
	if h.Status != "ok" {
		if h.Error == nil {
			return h, &Error{}
		}
		return h, &Error{Code: h.Error.Code, Message: h.Error.Message, HelpURL: h.Error.HelpURL}
	}
	if out != nil {
		if err := json.Unmarshal(env.Response, out); err != nil {
			return h, fmt.Errorf("subsonic: %s: %w", method, err)
		}
	}
	return h, nil
}

// Info is what a server tells of itself.
type Info struct {
	// Name is the server's, as "Navidrome", or "Subsonic" when it doesn't
	// tell; Version its own version, as it tells it.
	Name    string
	Version string
	// API is the version of the API it speaks, and OpenSubsonic is set
	// when it speaks OpenSubsonic's additions too.
	API          string
	OpenSubsonic bool
	// User is the name the sign-in is of: the user's own, or the one an
	// API key is of.
	User string
}

// Check signs in, and returns what the server tells of itself: with an API
// key, once the server says it takes them (ErrNoAPIKeys when it doesn't),
// and whose user it is of.
func (c *Client) Check(ctx context.Context) (Info, error) {
	if c.creds.APIKey == "" {
		h, err := c.call(ctx, "ping", nil, nil)
		if err != nil {
			return Info{}, err
		}
		return info(h, c.creds.User), nil
	}
	var ext struct {
		Extensions list[extension] `json:"openSubsonicExtensions"`
	}
	// A server of the API before OpenSubsonic knows no such call, and
	// takes no API keys.
	var e *Error
	if _, err := c.callOnce(ctx, "getOpenSubsonicExtensions", nil, &ext); err != nil && !errors.As(err, &e) {
		return Info{}, err
	}
	takes := false
	for _, e := range ext.Extensions {
		takes = takes || e.Name == apiKeyExtension
	}
	if !takes {
		return Info{}, ErrNoAPIKeys
	}
	var tok struct {
		TokenInfo struct {
			Username string `json:"username"`
		} `json:"tokenInfo"`
	}
	h, err := c.call(ctx, "tokenInfo", nil, &tok)
	if err != nil {
		return Info{}, err
	}
	return info(h, tok.TokenInfo.Username), nil
}

// info is the Info of an answer's header, of user.
func info(h header, user string) Info {
	return Info{Name: serverName(h.Type), Version: h.ServerVersion, API: h.Version, OpenSubsonic: h.OpenSubsonic, User: user}
}

// serverName names a server by the type its answers tell, as people know
// it: "Subsonic" when they tell none.
func serverName(kind string) string {
	switch k := strings.ToLower(kind); k {
	case "":
		return "Subsonic"
	case "navidrome":
		return "Navidrome"
	case "gonic":
		return "gonic"
	case "airsonic", "airsonic-advanced":
		return "Airsonic"
	case "ampache":
		return "Ampache"
	case "lms":
		return "LMS"
	}
	return kind
}

// Name names the server, as its last answer told it.
func (c *Client) Name() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return serverName(c.kind)
}
