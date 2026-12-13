package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// A session signed in by a code (#1216) is the sign-in of a phone without
// a computer: Google's device flow for OAuth, with an OAuth client of the
// user's own, of the type "TVs and Limited Input devices". Google shows the
// user a page to type the code at, in their browser, where they allow the
// client; the client then gets a refresh token, which gets the access
// tokens that sign YouTube Music's requests in place of the cookies of a
// browser's session and their SAPISIDHASH, as ytmusicapi signs them.
//
// The session is kept as a browser's is, as cookies, of names of
// MixMusic's own, which hold the client and the refresh token: so it is
// kept, switched to and signed out of as the other sessions are (#684).
// Those cookies never go to YouTube: a request of the session sends the
// access token alone, and the cookies YouTube sets in answer are not kept.

// The names of the cookies of a session signed in by a code.
const (
	oauthRefreshCookie = "MIXMUSIC_OAUTH_REFRESH"
	oauthClientCookie  = "MIXMUSIC_OAUTH_CLIENT"
	oauthSecretCookie  = "MIXMUSIC_OAUTH_SECRET"
)

// The scope the code asks for: YouTube's, which YouTube Music's library
// takes; Google lets a device ask for it.
const oauthScope = "https://www.googleapis.com/auth/youtube"

// Google's endpoints of the device flow, which New gives the client.
const (
	deviceCodeURL = "https://oauth2.googleapis.com/device/code"
	tokenURL      = "https://oauth2.googleapis.com/token"
)

// renewBefore is how long before its end an access token is renewed, so a
// request never carries one that ends on the way.
const renewBefore = time.Minute

// pollFloor is the shortest wait between two asks whether a code was
// allowed, and slowDown what Google's slow_down adds to it, as RFC 8628
// says: variables for tests.
var (
	pollFloor = time.Second
	slowDown  = 5 * time.Second
)

// OAuthClient is an OAuth client of Google Cloud, the user's own: its ID
// and its secret, which Google gives a client of the type "TVs and Limited
// Input devices", whose secret isn't a secret, as it ships with the app.
type OAuthClient struct {
	ID, Secret string
}

// DeviceCode is a code to sign in with, as Google gave it: the user types
// UserCode at URL, in a browser, and allows the client there.
type DeviceCode struct {
	UserCode string
	URL      string
	// Expires is when the code runs out, and Interval how often Google
	// may be asked whether the user allowed it.
	Expires  time.Time
	Interval time.Duration
	// device names the code to Google as the client asks for its token.
	device string
}

// The ends of a code that was never allowed.
var (
	// ErrCodeDenied is the answer of a code the user refused the client.
	ErrCodeDenied = errors.New("youtube music: the sign-in was refused")
	// ErrCodeExpired is the answer of a code that ran out before the user
	// allowed it.
	ErrCodeExpired = errors.New("youtube music: the code ran out before the sign-in was allowed")
)

// OAuthError is an error Google's OAuth endpoints answered with: Code is
// the error, such as "invalid_client", and Description its words.
type OAuthError struct {
	Status      int
	Code        string
	Description string
}

func (e *OAuthError) Error() string {
	if e.Description != "" {
		return fmt.Sprintf("google: %s: %s (HTTP %d)", e.Code, e.Description, e.Status)
	}
	return fmt.Sprintf("google: %s (HTTP %d)", e.Code, e.Status)
}

// RequestCode asks Google for a code to sign in to YouTube Music with, by
// the client oc.
func (c *Client) RequestCode(ctx context.Context, oc OAuthClient) (DeviceCode, error) {
	oc.ID, oc.Secret = strings.TrimSpace(oc.ID), strings.TrimSpace(oc.Secret)
	if oc.ID == "" || oc.Secret == "" {
		return DeviceCode{}, errors.New("youtube music: a code needs the client's ID and secret")
	}
	var answer struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURL string `json:"verification_url"`
		// The name RFC 8628 gives it, which Google may answer with too.
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       int    `json:"expires_in"`
		Interval        int    `json:"interval"`
	}
	now := time.Now()
	if err := c.oauthPost(ctx, c.deviceCodeURL(), url.Values{"client_id": {oc.ID}, "scope": {oauthScope}}, &answer); err != nil {
		return DeviceCode{}, err
	}
	code := DeviceCode{
		UserCode: answer.UserCode,
		URL:      answer.VerificationURL,
		Expires:  now.Add(time.Duration(answer.ExpiresIn) * time.Second),
		Interval: time.Duration(answer.Interval) * time.Second,
		device:   answer.DeviceCode,
	}
	if code.URL == "" {
		code.URL = answer.VerificationURI
	}
	if code.device == "" || code.UserCode == "" || code.URL == "" {
		return DeviceCode{}, errors.New("youtube music: Google gave no code")
	}
	if code.Interval <= 0 {
		code.Interval = 5 * time.Second
	}
	if answer.ExpiresIn <= 0 {
		code.Expires = now.Add(30 * time.Minute)
	}
	return code, nil
}

// WaitForSignIn asks Google, at the pace it gives, whether the user allowed
// code, until they did, refused, or the code ran out, and returns the
// session signed in by it: cookies to sign in with (SetCookies), which hold
// the client oc and the refresh token. ctx ends the wait.
func (c *Client) WaitForSignIn(ctx context.Context, oc OAuthClient, code DeviceCode) ([]*http.Cookie, error) {
	oc.ID, oc.Secret = strings.TrimSpace(oc.ID), strings.TrimSpace(oc.Secret)
	interval := max(code.Interval, pollFloor)
	for {
		if !code.Expires.IsZero() && time.Now().After(code.Expires) {
			return nil, ErrCodeExpired
		}
		t := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			t.Stop()
			return nil, ctx.Err()
		case <-t.C:
		}
		var answer tokenAnswer
		err := c.oauthPost(ctx, c.tokenURL(), url.Values{
			"client_id":     {oc.ID},
			"client_secret": {oc.Secret},
			"device_code":   {code.device},
			"grant_type":    {"urn:ietf:params:oauth:grant-type:device_code"},
		}, &answer)
		var oe *OAuthError
		switch {
		case err == nil && answer.RefreshToken != "":
			c.keepAccess(answer.RefreshToken, answer.AccessToken, answer.ExpiresIn)
			return CodeSession(oc, answer.RefreshToken), nil
		case err == nil:
			return nil, errors.New("youtube music: Google gave no refresh token")
		case !errors.As(err, &oe):
			return nil, err
		case oe.Code == "authorization_pending":
		case oe.Code == "slow_down":
			interval += slowDown
		case oe.Code == "access_denied":
			return nil, ErrCodeDenied
		case oe.Code == "expired_token", oe.Code == "invalid_grant":
			return nil, ErrCodeExpired
		default:
			return nil, err
		}
	}
}

// tokenAnswer is what Google's token endpoint answers with.
type tokenAnswer struct {
	AccessToken  string `json:"access_token"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
}

// CodeSession returns the session signed in by a code of the client oc,
// whose refresh token is refresh, as the cookies it is kept as.
func CodeSession(oc OAuthClient, refresh string) []*http.Cookie {
	cookie := func(name, value string) *http.Cookie {
		return &http.Cookie{Name: name, Value: value, Domain: "music.youtube.com", Path: "/", Secure: true, HttpOnly: true}
	}
	return []*http.Cookie{
		cookie(oauthRefreshCookie, refresh),
		cookie(oauthClientCookie, oc.ID),
		cookie(oauthSecretCookie, oc.Secret),
	}
}

// CodeClient returns the OAuth client of a session signed in by a code,
// and whether cookies are one.
func CodeClient(cookies []*http.Cookie) (OAuthClient, bool) {
	oc, refresh := codeSession(cookies)
	return oc, refresh != ""
}

// codeSession returns the client and the refresh token of a session signed
// in by a code, "" for the token of another.
func codeSession(cookies []*http.Cookie) (oc OAuthClient, refresh string) {
	for _, ck := range cookies {
		switch ck.Name {
		case oauthRefreshCookie:
			refresh = ck.Value
		case oauthClientCookie:
			oc.ID = ck.Value
		case oauthSecretCookie:
			oc.Secret = ck.Value
		}
	}
	if oc.ID == "" {
		return OAuthClient{}, ""
	}
	return oc, refresh
}

// CodeSigned reports whether the client is signed in by a code: whether a
// session's requests carry an access token, not cookies.
func (c *Client) CodeSigned() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, refresh := codeSession(c.cookies)
	return refresh != ""
}

// keepAccess keeps the access token of the session of refresh, which
// expires in expiresIn seconds, for the requests to come.
func (c *Client) keepAccess(refresh, access string, expiresIn int) {
	if access == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.access = accessToken{refresh: refresh, token: access, expires: time.Now().Add(time.Duration(expiresIn) * time.Second)}
}

// accessToken is the access token of a session signed in by a code, by its
// refresh token, while it lasts.
type accessToken struct {
	refresh, token string
	expires        time.Time
}

// freshAccess has an access token for the session signed in by a code that
// the client signs in with, renewing it when it ends within renewBefore.
// It does nothing for another session, or while the client is off. A
// refresh token Google refuses, as once the user took the client's access
// back, ends the session: the client rejects it, and returns
// ErrSessionRejected.
func (c *Client) freshAccess(ctx context.Context) error {
	c.renewing.Lock()
	defer c.renewing.Unlock()
	c.mu.Lock()
	oc, refresh := codeSession(c.cookies)
	off, access := c.off, c.access
	c.mu.Unlock()
	if off || refresh == "" {
		return nil
	}
	if access.refresh == refresh && time.Until(access.expires) > renewBefore {
		return nil
	}
	var answer tokenAnswer
	err := c.oauthPost(ctx, c.tokenURL(), url.Values{
		"client_id":     {oc.ID},
		"client_secret": {oc.Secret},
		"refresh_token": {refresh},
		"grant_type":    {"refresh_token"},
	}, &answer)
	var oe *OAuthError
	if errors.As(err, &oe) && (oe.Code == "invalid_grant" || oe.Code == "invalid_client" || oe.Code == "unauthorized_client") {
		c.reject(codeKey(refresh))
		return ErrSessionRejected
	}
	if err != nil {
		return err
	}
	if answer.AccessToken == "" {
		return errors.New("youtube music: Google gave no access token")
	}
	// Google keeps the refresh token as it was: one it gives besides is
	// not taken, as the session is known by the first.
	c.keepAccess(refresh, answer.AccessToken, answer.ExpiresIn)
	return nil
}

// codeKey is how a session signed in by a code is known, by its refresh
// token: what signingCookie gives for it.
func codeKey(refresh string) string { return "oauth " + refresh }

// signWithCode signs req with the access token of the session of refresh,
// as ytmusicapi does, and reports whether there was one: the session's
// cookies stay home.
func (c *Client) signWithCode(req *http.Request, now time.Time, refresh string) bool {
	c.mu.Lock()
	access := c.access
	c.mu.Unlock()
	if access.refresh != refresh || access.token == "" || !now.Before(access.expires) {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+access.token)
	req.Header.Set("X-Goog-Request-Time", strconv.FormatInt(now.Unix(), 10))
	return true
}

func (c *Client) deviceCodeURL() string {
	if c.DeviceCodeURL != "" {
		return c.DeviceCodeURL
	}
	return deviceCodeURL
}

func (c *Client) tokenURL() string {
	if c.TokenURL != "" {
		return c.TokenURL
	}
	return tokenURL
}

// oauthPost posts form to one of Google's OAuth endpoints and decodes its
// answer into v, or returns the OAuthError it answered with.
func (c *Client) oauthPost(ctx context.Context, endpoint string, form url.Values, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("google: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("google: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		var e struct {
			Error       string `json:"error"`
			Description string `json:"error_description"`
		}
		if json.Unmarshal(raw, &e) != nil || e.Error == "" {
			return &OAuthError{Status: res.StatusCode, Code: http.StatusText(res.StatusCode)}
		}
		return &OAuthError{Status: res.StatusCode, Code: e.Error, Description: e.Description}
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("google: decoding %s: %w", endpoint, err)
	}
	return nil
}
