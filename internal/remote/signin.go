package remote

// Signing in to YouTube Music from a computer (#901): the computer that
// controls, as a phone, asks the one controlled for its YouTube Music
// sign-in, and the one controlled hands it over once its user allows it
// there. Google may refuse a sign-in in a phone's web view, and MyGo reads
// no cookies there, where the computer already holds the session. It goes
// as all goes between the two: encrypted, to a computer paired alone.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

// SignInAsk is what the computer that controls asks for: the sign-in of
// the one controlled to Service, YouTube Music's where it is "". ID tells
// the answer apart from another ask's.
type SignInAsk struct {
	ID      int64  `json:"id"`
	Service string `json:"service,omitempty"`
}

// The services a computer hands its sign-in to: YouTube Music's, as a
// MixMusic before #1041 asks it, and Spotify's, a web session (sp_dc).
const (
	ServiceYouTube = ""
	ServiceSpotify = "spotify"
)

// Cookie is a cookie of a sign-in, as a browser keeps it: Expires is in
// Unix seconds, 0 for a cookie of the browser's session.
type Cookie struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Domain   string `json:"domain,omitempty"`
	Path     string `json:"path,omitempty"`
	Expires  int64  `json:"expires,omitempty"`
	Secure   bool   `json:"secure,omitempty"`
	HTTPOnly bool   `json:"httpOnly,omitempty"`
}

// SignIn is the sign-in the computer controlled hands over, as asked: the
// cookies of its YouTube Music session, and the Google account of it it
// uses, by its index among those the session is signed in to. Refused
// tells why it hands none over: refusedDenied, refusedSignedOut,
// refusedLate or refusedBusy.
type SignIn struct {
	ID       int64    `json:"id"`
	Cookies  []Cookie `json:"cookies,omitempty"`
	AuthUser int      `json:"authUser,omitempty"`
	Refused  string   `json:"refused,omitempty"`
}

// Why the computer controlled hands no sign-in over.
const (
	refusedDenied    = "denied"
	refusedSignedOut = "signed-out"
	refusedLate      = "late"
	refusedBusy      = "busy"
)

var (
	// ErrSignInDenied: the user of the computer controlled didn't allow
	// it.
	ErrSignInDenied = errors.New("that computer's user didn't allow it")
	// ErrNotSignedIn: the computer controlled isn't signed in.
	ErrNotSignedIn = errors.New("that computer isn't signed in")
	// ErrSignInLate: nobody answered on the computer controlled in time
	// (signInFor).
	ErrSignInLate = errors.New("nobody answered on that computer in time")
	// ErrSignInBusy: the computer controlled asks its user already.
	ErrSignInBusy = errors.New("that computer asks its user already")
)

// signInFor is how long the computer controlled waits for its user to
// allow a sign-in; tests shorten it.
var signInFor = 2 * time.Minute

// The bounds of a sign-in: Google's session takes a few dozen cookies.
const (
	maxCookies     = 100
	maxCookieValue = 4096
	maxCookieName  = 256
)

// errOfRefused is the error of why a sign-in was refused.
func errOfRefused(why string) error {
	switch why {
	case refusedSignedOut:
		return ErrNotSignedIn
	case refusedLate:
		return ErrSignInLate
	case refusedBusy:
		return ErrSignInBusy
	}
	return ErrSignInDenied
}

// refusedOf is why a sign-in is refused, as the host's error tells.
func refusedOf(err error) string {
	switch {
	case errors.Is(err, ErrNotSignedIn):
		return refusedSignedOut
	case errors.Is(err, ErrSignInLate), errors.Is(err, context.DeadlineExceeded):
		return refusedLate
	case errors.Is(err, ErrSignInBusy):
		return refusedBusy
	}
	return refusedDenied
}

// cleanSignIn bounds what a sign-in holds, and drops the cookies without a
// name, or whose names or values hold what no cookie holds: a space, a
// control character, or a byte past ASCII, and in a name =, ; or a comma.
func cleanSignIn(si SignIn) SignIn {
	var kept []Cookie
	for _, c := range si.Cookies {
		if len(kept) == maxCookies {
			break
		}
		name, value := cleanToken(c.Name, maxCookieName), cleanToken(c.Value, maxCookieValue)
		if name == "" || strings.ContainsAny(name, "=;,") || value != c.Value || strings.Contains(value, ";") {
			continue
		}
		c.Domain, c.Path = cleanToken(c.Domain, maxCookieName), cleanToken(c.Path, maxCookieName)
		kept = append(kept, c)
	}
	si.Cookies, si.AuthUser = kept, max(si.AuthUser, 0)
	if si.Refused != "" {
		si.Cookies, si.AuthUser = nil, 0
	}
	return si
}

// SignIn asks the computer controlled for its YouTube Music sign-in, which
// its user allows or not there. A computer whose welcome doesn't tell
// FeatureSignIn can't: ErrOlder. ErrSignInDenied, ErrNotSignedIn,
// ErrSignInLate and ErrSignInBusy tell why it handed none over.
func (s *Session) SignIn(ctx context.Context) (SignIn, error) {
	return s.SignInTo(ctx, ServiceYouTube)
}

// SignInTo is SignIn for service: Spotify's needs a computer whose welcome
// tells FeatureSignInSpotify, as an older one would hand its YouTube
// Music sign-in over in its place.
func (s *Session) SignInTo(ctx context.Context, service string) (SignIn, error) {
	if !s.Can(FeatureSignIn) || service == ServiceSpotify && !s.Can(FeatureSignInSpotify) {
		return SignIn{}, ErrOlder
	}
	s.signing.Lock()
	defer s.signing.Unlock()
	answer := make(chan SignIn, 1)
	s.mu.Lock()
	s.asked++
	id := s.asked
	s.signedIn = answer
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.signedIn == answer {
			s.signedIn = nil
		}
		s.mu.Unlock()
	}()
	select {
	case <-s.done:
		return SignIn{}, s.Err()
	default:
	}
	if err := s.w.send(message{Type: "signin", SignInAsk: &SignInAsk{ID: id, Service: service}}, s.timing.silence()); err != nil {
		return SignIn{}, err
	}
	for {
		select {
		case si := <-answer:
			if si.ID != id {
				// The answer to an ask that gave up waiting.
				continue
			}
			if si.Refused != "" {
				return SignIn{}, errOfRefused(si.Refused)
			}
			if len(si.Cookies) == 0 {
				return SignIn{}, ErrNotSignedIn
			}
			return si, nil
		case <-s.done:
			return SignIn{}, s.Err()
		case <-ctx.Done():
			return SignIn{}, ctx.Err()
		}
	}
}

// signedInAnswer hands the sign-in the computer controlled answered with to
// the ask that waits for it.
func (s *Session) signedInAnswer(si SignIn) {
	s.mu.Lock()
	answer := s.signedIn
	s.mu.Unlock()
	if answer == nil {
		return
	}
	select {
	case answer <- si:
	default:
	}
}

// signInAsks runs one ask of a connection's at a time: its user sees one
// question, whatever the other computer sends.
type signInAsks struct {
	mu     sync.Mutex
	asking bool
}

// signIn answers the ask of the computer at the other end of c: the host
// asks its user, for up to signInFor, while the session lasts, and hands
// the sign-in over once allowed, to a computer still paired.
func (s *Server) signIn(ctx context.Context, c *serverConn, asks *signInAsks, ask SignInAsk) {
	asks.mu.Lock()
	busy := asks.asking
	asks.asking = true
	asks.mu.Unlock()
	if busy {
		_ = c.w.send(message{Type: "signedin", SignIn: &SignIn{ID: ask.ID, Refused: refusedBusy}}, s.Timing.silence())
		return
	}
	// The ask is let go before its answer goes: the phone may ask again as
	// soon as the answer comes, and was then told this computer still
	// asked its user. It is let go once, also should the host panic, and
	// never after, which would let the next ask go.
	released := false
	done := func() {
		if released {
			return
		}
		released = true
		asks.mu.Lock()
		asks.asking = false
		asks.mu.Unlock()
	}
	defer done()
	ctx, cancel := context.WithTimeout(ctx, signInFor)
	defer cancel()
	si, err := s.Host.SignIn(ctx, c.peer, ask.Service)
	switch {
	case err != nil:
		si = SignIn{Refused: refusedOf(err)}
	case !s.Host.Allowed(c.peer):
		// Removed while its user was asked.
		si = SignIn{Refused: refusedDenied}
	}
	si = cleanSignIn(si)
	si.ID = ask.ID
	if ctx.Err() != nil && si.Refused == "" {
		si = SignIn{ID: ask.ID, Refused: refusedLate}
	}
	done()
	_ = c.w.send(message{Type: "signedin", SignIn: &si}, s.Timing.silence())
}
