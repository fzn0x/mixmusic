// Package jellyfin is a client of Jellyfin's API (https://api.jellyfin.org/):
// a sources.Source of the user's own Jellyfin server, its music library. It
// is Emby's client too (#1928), the server Jellyfin began as a fork of,
// whose API keeps most of the same calls: where Emby's differ, the client
// of an Emby server (Credentials.Emby) makes Emby's, as its own clients do
// (https://dev.emby.media/), in the forms Jellyfin also keeps.
//
// It signs in with Users/AuthenticateByName, the user's name and password,
// and keeps the access token it gives, which goes with every call in the
// Authorization header of the MediaBrowser scheme, with the client's name,
// its version, the device and its ID, as Jellyfin's clients send them: never
// in an address, where a proxy's log would keep it. Its answers are JSON,
// whose fields Jellyfin names in PascalCase.
package jellyfin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
)

// maxAnswer bounds the bytes of an answer.
const maxAnswer = 64 << 20

var (
	// ErrNotServer is why a call failed whose answer isn't Jellyfin's.
	ErrNotServer = errors.New("jellyfin: the answer isn't Jellyfin's")
	// ErrRefused is the server refusing the sign-in: a wrong user name or
	// password, or a token it no longer takes.
	ErrRefused = errors.New("jellyfin: the server refused the sign-in")
	// ErrNotFound is the server answering that it has no such item.
	ErrNotFound = errors.New("jellyfin: no such item")
)

// StatusError is an answer of another status than the call's.
type StatusError struct{ Status int }

func (e *StatusError) Error() string { return fmt.Sprintf("jellyfin: HTTP %d", e.Status) }

// Credentials sign in to a server: its address, and the access token and
// the user's ID its sign-in gave. DeviceID tells this copy of MixMusic
// apart from the user's other devices, and Version is MixMusic's: for an
// Emby server, which tells devices apart by their version too, the one it
// signed in with. Emby is set for an Emby server (Info.Emby).
type Credentials struct {
	Server   string `json:"server"`
	Token    string `json:"token,omitempty"`
	UserID   string `json:"userId,omitempty"`
	DeviceID string `json:"deviceId,omitempty"`
	Version  string `json:"version,omitempty"`
	Emby     bool   `json:"emby,omitempty"`
}

// Client calls a Jellyfin server's API.
type Client struct {
	http  *http.Client
	creds Credentials
}

// New returns a client of the server of c, which calls it with client.
func New(c Credentials, client *http.Client) *Client {
	if client == nil {
		client = http.DefaultClient
	}
	c.Server = strings.TrimRight(c.Server, "/")
	return &Client{http: client, creds: c}
}

// device names the system MixMusic runs on, as the server's dashboard
// lists its devices.
func device() string {
	switch runtime.GOOS {
	case "windows":
		return "Windows"
	case "darwin":
		return "macOS"
	case "linux":
		return "Linux"
	case "android":
		return "Android"
	case "ios":
		return "iOS"
	}
	return runtime.GOOS
}

// authorization is the Authorization header of every call: the client,
// the device, and the token once signed in, each value URL-encoded in
// quotes.
func (c *Client) authorization() string {
	version := c.creds.Version
	if version == "" {
		version = "dev"
	}
	fields := []string{
		`Client="MixMusic"`,
		`Device="` + url.QueryEscape(device()) + `"`,
		`DeviceId="` + url.QueryEscape(c.creds.DeviceID) + `"`,
		`Version="` + url.QueryEscape(version) + `"`,
	}
	if c.creds.Token != "" {
		fields = append(fields, `Token="`+url.QueryEscape(c.creds.Token)+`"`)
	}
	return "MediaBrowser " + strings.Join(fields, ", ")
}

// Authorize adds the sign-in to req, a request of one of the server's
// addresses, as of a cover or a stream, and reports whether it is one.
func (c *Client) Authorize(req *http.Request) bool {
	if !strings.HasPrefix(req.URL.Scheme+"://"+req.URL.Host+req.URL.Path, c.creds.Server+"/") {
		return false
	}
	req.Header.Set("Authorization", c.authorization())
	return true
}

// address is the address of path, with query.
func (c *Client) address(path string, query url.Values) string {
	if len(query) == 0 {
		return c.creds.Server + path
	}
	return c.creds.Server + path + "?" + query.Encode()
}

// call calls path with method, sending body as JSON when not nil, and
// decodes the answer into out, when not nil.
func (c *Client) call(ctx context.Context, method, path string, query url.Values, body, out any) error {
	var r io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.address(path, query), r)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", c.authorization())
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("jellyfin: %s: %w", path, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return fmt.Errorf("jellyfin: %s: %w", path, err)
	}
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return ErrRefused
	case res.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case res.StatusCode >= 300:
		return &StatusError{Status: res.StatusCode}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%w (%v)", ErrNotServer, err)
	}
	return nil
}

// Info is what a server tells of itself, without a sign-in.
type Info struct {
	// Name is the server's own name, which its owner gave it; Product is
	// "Jellyfin Server", or "Emby Server".
	Name, Product, Version, ID string
	// Emby is set for an Emby server, whose answer names no product, as
	// Jellyfin's does.
	Emby bool
}

// PublicInfo asks the server what it is, without a sign-in: ErrNotServer
// when it is neither Jellyfin nor Emby.
func (c *Client) PublicInfo(ctx context.Context) (Info, error) {
	var out struct {
		ServerName  string `json:"ServerName"`
		ProductName string `json:"ProductName"`
		Version     string `json:"Version"`
		ID          string `json:"Id"`
	}
	err := c.call(ctx, http.MethodGet, "/System/Info/Public", nil, nil, &out)
	var se *StatusError
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrRefused) || errors.As(err, &se) {
		return Info{}, ErrNotServer
	}
	if err != nil {
		return Info{}, err
	}
	product := strings.ToLower(out.ProductName)
	switch {
	case out.ID == "" || out.Version == "":
		return Info{}, ErrNotServer
	case strings.Contains(product, "jellyfin"):
		return Info{Name: out.ServerName, Product: out.ProductName, Version: out.Version, ID: out.ID}, nil
	case product == "" || strings.Contains(product, "emby"):
		// Emby's answer has ServerName, Version and Id, and no
		// ProductName, which Jellyfin added.
		return Info{Name: out.ServerName, Product: "Emby Server", Version: out.Version, ID: out.ID, Emby: true}, nil
	}
	return Info{}, ErrNotServer
}

// Session is what signing in gives: the token, and the user's ID and
// name.
type Session struct {
	Token, UserID, User string
}

// SignIn signs in as user with password, and returns the session, which
// the client calls with from then on: ErrRefused for a wrong user name or
// password.
func (c *Client) SignIn(ctx context.Context, user, password string) (Session, error) {
	var out struct {
		AccessToken string `json:"AccessToken"`
		User        struct {
			ID   string `json:"Id"`
			Name string `json:"Name"`
		} `json:"User"`
	}
	c.creds.Token = ""
	body := map[string]string{"Username": user, "Pw": password}
	if err := c.call(ctx, http.MethodPost, "/Users/AuthenticateByName", nil, body, &out); err != nil {
		return Session{}, err
	}
	if out.AccessToken == "" || out.User.ID == "" {
		return Session{}, ErrNotServer
	}
	c.creds.Token, c.creds.UserID = out.AccessToken, out.User.ID
	return Session{Token: out.AccessToken, UserID: out.User.ID, User: out.User.Name}, nil
}

// SignOut ends the session on the server, which forgets its token.
func (c *Client) SignOut(ctx context.Context) error {
	return c.call(ctx, http.MethodPost, "/Sessions/Logout", nil, nil, nil)
}
