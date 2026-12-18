package youtube

import (
	"crypto/sha1"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// authHashes are the cookies whose value signs a request, and the name of
// the hash each gives in the Authorization header, as YouTube's own website
// sends them.
var authHashes = []struct{ cookie, scheme string }{
	{"SAPISID", "SAPISIDHASH"},
	{"__Secure-1PAPISID", "SAPISID1PHASH"},
	{"__Secure-3PAPISID", "SAPISID3PHASH"},
}

// SetCookies signs the client in as the user of a browser session of
// music.youtube.com, with its cookies, or out with none.
func (c *Client) SetCookies(cookies []*http.Cookie) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(cookies) == 0 {
		// Signed out: no account or channel of the session any more.
		c.pageID, c.authUser = "", 0
	}
	c.cookies = nil
	c.clearVisitor()
	c.rejected = false
	for _, ck := range cookies {
		if ck != nil && ck.Name != "" {
			copy := *ck
			c.cookies = append(c.cookies, &copy)
		}
	}
}

// Cookies returns the cookies the client signs in with, those YouTube
// changed since included.
func (c *Client) Cookies() []*http.Cookie {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]*http.Cookie, len(c.cookies))
	for i, ck := range c.cookies {
		copy := *ck
		out[i] = &copy
	}
	return out
}

// SetOff has the client ask as a visitor while off is set, as while the
// user turned YouTube Music off: it signs nothing, and keeps the session,
// which Cookies still gives, for when it's on again. It reports whether
// that changed what the client asks as.
func (c *Client) SetOff(off bool) (changed bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.off == off {
		return false
	}
	c.off = off
	c.clearVisitor()
	return true
}

// SignedIn reports whether the client signs requests in: it has the cookie
// that signs them, and YouTube Music isn't off.
func (c *Client) SignedIn() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.off && signingCookie(c.cookies) != ""
}

// Rejected reports whether YouTube stopped accepting the session: it ended
// it, as when the user signed out of Google everywhere.
func (c *Client) Rejected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rejected
}

// reject records that YouTube stopped accepting session, the session that
// signed a request, by its signing cookie (signRequestAs), and tells
// OnRejected the first time. A session the client no longer signs in
// with, as one the app switched from while the request went (#684),
// changes nothing.
func (c *Client) reject(session string) {
	c.mu.Lock()
	if session == "" || session != signingCookie(c.cookies) {
		c.mu.Unlock()
		return
	}
	first := !c.rejected
	c.rejected = true
	fn := c.OnRejected
	c.mu.Unlock()
	if first && fn != nil {
		go fn()
	}
}

// signing returns the signing cookie of the session the client signs in
// with now, "" while signed out.
func (c *Client) signing() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return signingCookie(c.cookies)
}

// session returns why what needs the account cannot be done, or nil.
func (c *Client) session() error {
	if !c.SignedIn() {
		return ErrSignedOut
	}
	if c.Rejected() {
		return ErrSessionRejected
	}
	return nil
}

// HasSigningCookie reports whether cookies hold one that signs requests,
// such as SAPISID: whether they can be a signed-in session at all, before
// YouTube Music is asked whether it takes them.
func HasSigningCookie(cookies []*http.Cookie) bool { return signingCookie(cookies) != "" }

// SameSession reports whether the cookies a and b are of one session, signed
// in by one signing cookie: as when YouTube changed others of them since.
func SameSession(a, b []*http.Cookie) bool {
	s := signingCookie(a)
	return s != "" && s == signingCookie(b)
}

// signingCookie returns the value of the cookie that signs requests: the
// session's key. A session signed in by a code is known by its refresh
// token (codeKey).
func signingCookie(cookies []*http.Cookie) string {
	if _, refresh := codeSession(cookies); refresh != "" {
		return codeKey(refresh)
	}
	for _, h := range authHashes {
		for _, ck := range cookies {
			if ck.Name == h.cookie && ck.Value != "" {
				return ck.Value
			}
		}
	}
	return ""
}

// authorization returns the Authorization header of a request signed at
// now, from origin: a hash of the time, the cookie and the origin for each
// signing cookie there is.
func authorization(cookies []*http.Cookie, now time.Time, origin string) string {
	ts := strconv.FormatInt(now.Unix(), 10)
	var parts []string
	for _, h := range authHashes {
		for _, ck := range cookies {
			if ck.Name == h.cookie && ck.Value != "" {
				sum := sha1.Sum([]byte(ts + " " + ck.Value + " " + origin))
				parts = append(parts, h.scheme+" "+ts+"_"+hex.EncodeToString(sum[:]))
				break
			}
		}
	}
	return strings.Join(parts, " ")
}

// cookieHeader writes the Cookie header of the cookies that have not
// expired.
func cookieHeader(cookies []*http.Cookie, now time.Time) string {
	var parts []string
	for _, ck := range cookies {
		if !ck.Expires.IsZero() && ck.Expires.Before(now) {
			continue
		}
		parts = append(parts, ck.Name+"="+ck.Value)
	}
	return strings.Join(parts, "; ")
}

// signRequest adds the user's cookies and signature to a request, when the
// client is signed in, and reports whether it did.
func (c *Client) signRequest(req *http.Request, now time.Time) bool {
	return c.signRequestAs(req, now, nil) != ""
}

// signRequestAs is signRequest, signing as account, the index of a Google
// account of the session, that account itself, when it isn't nil: not as
// the client's account and channel. It returns the session it signed with,
// by its signing cookie, for what the answer tells of it (keepCookies,
// reject), or "" when it didn't sign.
func (c *Client) signRequestAs(req *http.Request, now time.Time, account *int) string {
	c.mu.Lock()
	cookies, page, user, off := c.cookies, c.pageID, c.authUser, c.off
	c.mu.Unlock()
	if account != nil {
		page, user = "", max(*account, 0)
	}
	session := signingCookie(cookies)
	if off || session == "" {
		return ""
	}
	if _, refresh := codeSession(cookies); refresh != "" {
		// A code's session signs with its access token alone, which
		// freshAccess got: as the account the user allowed, whatever
		// account asks for.
		if !c.signWithCode(req, now, refresh) {
			return ""
		}
		return session
	}
	req.Header.Set("Cookie", cookieHeader(cookies, now))
	req.Header.Set("Authorization", authorization(cookies, now, defaultBaseURL))
	req.Header.Set("X-Goog-AuthUser", strconv.Itoa(user))
	req.Header.Set("X-Origin", defaultBaseURL)
	if page != "" {
		req.Header.Set("X-Goog-PageId", page)
	}
	return session
}

// keepCookies merges the cookies a response set into the session, and
// reports the session to OnCookies when one of them changed. Cookies set
// to expire leave it. session is the one that signed the request
// (signRequestAs): the answer to another, or to a visitor, is not kept.
func (c *Client) keepCookies(session string, set []*http.Cookie, now time.Time) {
	if len(set) == 0 {
		return
	}
	c.mu.Lock()
	if c.off || session == "" || signingCookie(c.cookies) != session || strings.HasPrefix(session, codeKey("")) {
		c.mu.Unlock()
		// Signed out or off: what YouTube sets for visitors is not kept;
		// nor what it set for a session the client switched from; nor
		// what it set for a code's, which sends no cookies (oauth.go).
		return
	}
	changed := false
	for _, ck := range set {
		gone := ck.MaxAge < 0 || (!ck.Expires.IsZero() && ck.Expires.Before(now))
		i := -1
		for j, old := range c.cookies {
			if old.Name == ck.Name {
				i = j
				break
			}
		}
		switch {
		case gone && i >= 0:
			c.cookies = append(c.cookies[:i], c.cookies[i+1:]...)
			changed = true
		case gone:
		case i >= 0:
			if c.cookies[i].Value != ck.Value || !c.cookies[i].Expires.Equal(ck.Expires) {
				copy := *ck
				c.cookies[i] = &copy
				changed = true
			}
		default:
			copy := *ck
			c.cookies = append(c.cookies, &copy)
			changed = true
		}
	}
	fn := c.OnCookies
	c.mu.Unlock()
	if changed && fn != nil {
		fn(c.Cookies())
	}
}
