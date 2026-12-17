// Package youtube reads YouTube Music's catalog through InnerTube, the API
// the YouTube Music website itself uses: search, the home feed, albums,
// artists, playlists and radios. It needs no account and no API key;
// signed in with the cookies of the user's browser session, it also reads
// and changes their library.
package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	defaultBaseURL = "https://music.youtube.com"
	clientName     = "WEB_REMIX"
	// clientNameID is the numeric ID of clientName, for the headers.
	clientNameID = "67"
	userAgent    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"
)

// Client reads YouTube Music. The zero Client is not usable: create one
// with New. Its methods are safe for concurrent use.
type Client struct {
	// HTTP makes the requests.
	HTTP *http.Client
	// Language and Region localize results, as "en" and "US". Language
	// stays English, whose words the parsers read, as the counts of plays
	// (parsePlays). Region is the country whose charts, releases and home
	// YouTube Music shows (#650): SetRegion changes it while requests go.
	Language, Region string
	// BaseURL is the API's origin, replaced in tests.
	BaseURL string
	// DeviceCodeURL and TokenURL are Google's endpoints of the sign-in by a
	// code (oauth.go), replaced in tests: "" for Google's.
	DeviceCodeURL, TokenURL string

	// OnCookies is called with the session's cookies when YouTube changed
	// some, so that the app keeps the session fresh.
	OnCookies func([]*http.Cookie)
	// OnRejected is called, once, when YouTube stops accepting the
	// session, so that the app asks the user to sign in again.
	OnRejected func()

	mu      sync.Mutex
	visitor string // the visitor ID YouTube assigned, sent back to it
	// visitorGen advances on each identity change so an in-flight call
	// cannot write the previous identity's visitor ID back.
	visitorGen uint64
	cookies    []*http.Cookie // the signed-in session, if any
	rejected   bool           // YouTube answered the session as a visitor
	// off is set while the user turned YouTube Music off (#951): the
	// client asks as a visitor, keeping cookies for when it's on again.
	off    bool
	pageID string // the brand channel the session acts as, if any
	// authUser is the Google account the session acts as, by its index
	// among those it is signed in to: a browser signed in to several
	// numbers them from 0.
	authUser int
	// private is what a private session keeps from the account (#662,
	// private.go).
	private Private
	// premium is what YouTube Music's answers told of the account's
	// Premium (premium.go).
	premium premiumSeen
	// access is the access token of a session signed in by a code, and
	// renewing lets one request at a time renew it (oauth.go).
	access   accessToken
	renewing sync.Mutex
}

// SetRegion makes YouTube Music show the content of the country code, one
// of Regions, from the next request on: its gl field, which YouTube
// Music's own app sends and YouTube doesn't document.
func (c *Client) SetRegion(code string) {
	c.mu.Lock()
	c.Region = code
	c.mu.Unlock()
}

// region is the country requests ask for the content of.
func (c *Client) region() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Region
}

// New returns a client for YouTube Music in English, for the US.
func New() *Client {
	return &Client{
		HTTP:     &http.Client{Timeout: 20 * time.Second},
		Language: "en",
		Region:   "US",
		BaseURL:  defaultBaseURL,
	}
}

// APIError is an error InnerTube answered with.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("youtube music: HTTP %d", e.Status)
	}
	return fmt.Sprintf("youtube music: %s (HTTP %d)", e.Message, e.Status)
}

// clientVersion returns a version of the website's client that YouTube
// accepts: the website's build of a few days ago.
func clientVersion(now time.Time) string { return musicClient.version(now) }

// innerClient is a client of InnerTube: its name, its number, and the
// major version its builds carry.
type innerClient struct{ name, id, major string }

// musicClient is YouTube Music's website, which MixMusic speaks as.
var musicClient = innerClient{name: clientName, id: clientNameID, major: "1"}

// webBaseURL is YouTube's own origin, where the website's search lives.
// webClient, the website's client, is declared in channels.go.
const webBaseURL = "https://www.youtube.com"

func (c *Client) webOrigin() string {
	if c.BaseURL != "" && c.BaseURL != defaultBaseURL {
		return c.BaseURL
	}
	return webBaseURL
}

// version returns a version of the client that YouTube accepts: its build
// of a few days ago.
func (ic innerClient) version(now time.Time) string {
	return ic.major + "." + now.UTC().AddDate(0, 0, -3).Format("20060102") + ".01.00"
}

// call posts body to an InnerTube endpoint, such as "search" or "browse",
// adding the client context, and returns the decoded response.
func (c *Client) call(ctx context.Context, endpoint string, body map[string]any, query url.Values) (node, error) {
	return c.callAs(ctx, musicClient, endpoint, body, query)
}

// callAs is call, speaking as another client of InnerTube.
func (c *Client) callAs(ctx context.Context, ic innerClient, endpoint string, body map[string]any, query url.Values) (node, error) {
	return c.callWith(ctx, ic, endpoint, body, query, callOptions{})
}

// callOptions change how callWith asks.
type callOptions struct {
	// header holds headers sent besides the fixed ones.
	header http.Header
	// anonymous asks as a visitor YouTube doesn't know: signed out, without
	// the visitor ID, and keeping neither the cookies nor the visitor ID of
	// the answer, as yt-dlp finds streams.
	anonymous bool
	// baseURL is the origin to ask, when it isn't the client's: YouTube's
	// own, for the website's search.
	baseURL string
	// account, when set, asks as the Google account of that index of the
	// session itself, not as the client's account and channel. What the
	// answer tells of Premium isn't kept: it is another account's.
	account *int
	// probe asks whether the account asked as is still signed in: an
	// answer as signed out tells of that account alone, so it doesn't end
	// the session.
	probe bool
	// visitor, when non-nil, overrides the client's visitor ID for this
	// request without reading or writing c.visitor or updating session
	// cookies: pointing to "" omits X-Goog-Visitor-Id so signed-out calls
	// start without the session's cached visitor ID.
	visitor *string
}

// feedOptions returns callOptions for Home, Related, and RadioOf.
// Signed-in calls keep the session's persistent X-Goog-Visitor-Id;
// signed-out calls omit it and carry the response's visitorData in visitor.
func (c *Client) feedOptions(visitor *string) callOptions {
	if c.SignedIn() {
		return callOptions{}
	}
	return callOptions{visitor: visitor}
}

// callWith is callAs, asking as o says.
func (c *Client) callWith(ctx context.Context, ic innerClient, endpoint string, body map[string]any, query url.Values, o callOptions) (node, error) {
	version := ic.version(time.Now())
	var (
		visitor    string
		visitorGen uint64
	)
	user := map[string]any{}
	if !o.anonymous {
		c.mu.Lock()
		if c.pageID != "" && !c.off && signingCookie(c.cookies) != "" && o.account == nil {
			user["onBehalfOfUser"] = c.pageID
		}
		visitor, visitorGen = c.visitor, c.visitorGen
		c.mu.Unlock()
	}
	payload := map[string]any{
		"context": map[string]any{
			"client": map[string]any{
				"clientName":    ic.name,
				"clientVersion": version,
				"hl":            c.Language,
				"gl":            c.region(),
			},
			"user": user,
		},
	}
	for k, v := range body {
		payload[k] = v
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return node{}, err
	}
	if query == nil {
		query = url.Values{}
	}
	query.Set("prettyPrint", "false")
	base := c.BaseURL
	if o.baseURL != "" {
		base = o.baseURL
	}
	u := strings.TrimRight(base, "/") + "/youtubei/v1/" + endpoint + "?" + query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(data))
	if err != nil {
		return node{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Origin", base)
	req.Header.Set("Referer", strings.TrimRight(base, "/")+"/")
	req.Header.Set("X-YouTube-Client-Name", ic.id)
	req.Header.Set("X-YouTube-Client-Version", version)
	for k, vs := range o.header {
		req.Header[http.CanonicalHeaderKey(k)] = vs
	}
	if !o.anonymous {
		v := visitor
		if o.visitor != nil {
			v = *o.visitor
		}
		if v != "" {
			req.Header.Set("X-Goog-Visitor-Id", v)
		}
	}
	session := ""
	if !o.anonymous {
		// A code's session renews its access token first. Ended, the
		// request goes as a visitor's; nor renewed, it fails.
		if err := c.freshAccess(ctx); err != nil && !errors.Is(err, ErrSessionRejected) {
			return node{}, err
		}
	}
	now := time.Now()
	if !o.anonymous {
		session = c.signRequestAs(req, now, o.account)
	}
	signed := session != ""
	signedAs := c.signedAs(signed && o.account == nil)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return node{}, fmt.Errorf("youtube music: %w", err)
	}
	defer res.Body.Close()
	if signed && o.visitor == nil {
		c.keepCookies(session, res.Cookies(), now)
	}
	if signed && deniedStatus(res.StatusCode) && !refusable[endpoint] && !o.probe {
		c.reject(session)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return node{}, fmt.Errorf("youtube music: %w", err)
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		if res.StatusCode != http.StatusOK {
			return node{}, &APIError{Status: res.StatusCode}
		}
		return node{}, fmt.Errorf("youtube music: decoding %s: %w", endpoint, err)
	}
	n := node{v}
	if res.StatusCode != http.StatusOK {
		return node{}, &APIError{Status: res.StatusCode, Message: n.get("error", "message").str()}
	}
	if v := n.get("responseContext", "visitorData").str(); v != "" && !o.anonymous && o.visitor == nil && !o.probe && o.account == nil {
		c.setVisitorIDIfGen(v, visitorGen)
	}
	if signed && accountEndpoints[endpoint] && loggedOut(n) && !o.probe {
		c.reject(session)
	}
	if signed && !loggedOut(n) {
		c.seePremium(signedAs, n)
	}
	return n, nil
}

// accountEndpoints are those whose answer says whether YouTube took the
// session: the account's menu and the pages of its library.
var accountEndpoints = map[string]bool{"browse": true, "account/account_menu": true}

// refusable are the endpoints whose 401 or 403 may refuse the request
// alone, as YouTube refuses an edit or a delete of another account's
// playlist, with the session as good as before. Their callers ask for the
// account, with refusedOrEnded, before they count the session ended.
var refusable = map[string]bool{"browse/edit_playlist": true, "playlist/delete": true}

// deniedStatus reports whether YouTube answered a request with a status
// that ends a session, for most endpoints.
func deniedStatus(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden
}

// refusedOrEnded tells which err, the answer to a request of a refusable
// endpoint, is: a refusal of that request, which it returns as refused,
// or the session ended, which the account's menu then says too. Other
// errors stay as they are.
func (c *Client) refusedOrEnded(ctx context.Context, err, refused error) error {
	var api *APIError
	if !errors.As(err, &api) || !deniedStatus(api.Status) {
		return err
	}
	// The account's menu rejects the session as YouTube ended it.
	c.Account(ctx)
	if c.Rejected() {
		return ErrSessionRejected
	}
	return refused
}

// loggedOut reports whether YouTube answered as to a visitor, signed out.
func loggedOut(n node) bool {
	for _, s := range n.get("responseContext", "serviceTrackingParams").list() {
		for _, p := range s.get("params").list() {
			if p.get("key").str() == "logged_in" {
				return p.get("value").str() == "0"
			}
		}
	}
	return false
}

func (c *Client) visitorID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.visitor
}

func (c *Client) setVisitorID(v string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.visitor = v
}

// setVisitorIDIfGen stores v only when the identity generation still matches gen.
func (c *Client) setVisitorIDIfGen(v string, gen uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.visitorGen == gen {
		c.visitor = v
	}
}

// clearVisitor drops the cached visitor ID and bumps visitorGen so an
// in-flight request from the previous identity cannot write it back. The
// caller holds c.mu.
func (c *Client) clearVisitor() {
	c.visitor = ""
	c.visitorGen++
}
