package app

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/browser"
	"github.com/fzn0x/mixmusic/internal/phonenet"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// youtubeKeySecret is the key, in the system's credential store, of the
// key that encrypts the YouTube session: its cookies are more than the
// credential store keeps.
const youtubeKeySecret = "youtube-session-key"

// youtubeSignInURL signs in to Google and comes back to YouTube Music.
const youtubeSignInURL = "https://accounts.google.com/ServiceLogin?ltmpl=music&service=youtube&passive=true&continue=" +
	"https%3A%2F%2Fmusic.youtube.com%2F"

// youtubeCookie is a cookie of the YouTube session, as kept on disk.
type youtubeCookie struct {
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Domain   string    `json:"domain"`
	Path     string    `json:"path"`
	Expires  time.Time `json:"expires,omitzero"`
	Secure   bool      `json:"secure"`
	HTTPOnly bool      `json:"httpOnly"`
}

// youtubeStore keeps the cookies of the user's YouTube session in
// youtube-session.bin, encrypted with a key that key keeps in the system's
// credential store, or sealed for the Windows user where the Credential
// Manager isn't available. Where there is no credential store, as on Linux
// without a Secret Service, they are in youtube-session.json, readable by
// the user alone; once a store has their key, they move into
// youtube-session.bin (#104).
type youtubeStore struct {
	dir string
	key *secretStore

	mu sync.Mutex
	// cached is the key, once read or made: the cookies change often.
	cached []byte
}

func newYouTubeStore(dir string) *youtubeStore {
	return &youtubeStore{dir: dir, key: newSecretStore(dir, youtubeKeySecret, "", "youtube-session-key.dpapi")}
}

func (s *youtubeStore) sealed() string { return filepath.Join(s.dir, "youtube-session.bin") }
func (s *youtubeStore) plain() string  { return filepath.Join(s.dir, "youtube-session.json") }

// youtubeSession is a YouTube Music session MixMusic keeps (#684): the
// session of Google a way of signing in ended with, which may reach
// several Google accounts, and what MixMusic uses YouTube Music as with it.
type youtubeSession struct {
	// id names the session to the windows while it's kept.
	id      string
	cookies []*http.Cookie
	// authUser is the Google account of the session MixMusic uses, by its
	// index among those the session is signed in to (Client.SetAuthUser),
	// and channel its brand channel, by its page ID, "" for the account
	// itself: each session keeps its own, as a channel is of one session.
	authUser int
	channel  string
	// name is the name of that account or channel, and email the
	// account's address, as last read: they name the session where YouTube
	// isn't asked, as once it ended it.
	name, email string
	// browser and profile are those an imported session was read from
	// (YouTubeImportCookies), to read it again once YouTube ends it
	// (renewYouTube); "" for a session of another way.
	browser, profile string
}

// youtubeSessions are the sessions MixMusic keeps, in the order they came,
// and the one it uses, by its id.
type youtubeSessions struct {
	list    []youtubeSession
	current string
	// former is set for the session of a file of before #684, which kept
	// one, without its brand channel: settings.json kept that.
	former bool
}

// keptSession is a youtubeSession on disk.
type keptSession struct {
	ID       string          `json:"id"`
	Cookies  []youtubeCookie `json:"cookies"`
	AuthUser int             `json:"authUser,omitempty"`
	Channel  string          `json:"channel,omitempty"`
	Name     string          `json:"name,omitempty"`
	Email    string          `json:"email,omitempty"`
	Browser  string          `json:"browser,omitempty"`
	Profile  string          `json:"profile,omitempty"`
}

// sessionsFile is what youtube-session.bin holds: the sessions, and the
// one used. A file of before #684 held one session's cookies, with the
// account it used beside them unless it was the first, or the cookies
// alone: Load reads it as the first session.
type sessionsFile struct {
	Sessions []keptSession `json:"sessions"`
	Current  string        `json:"current,omitempty"`
	// Cookies and AuthUser are those of a file of before #684.
	Cookies  []youtubeCookie `json:"cookies,omitempty"`
	AuthUser int             `json:"authUser,omitempty"`
}

func (s *youtubeStore) Load() (youtubeSessions, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.load()
	if err != nil {
		return youtubeSessions{}, err
	}
	var kept sessionsFile
	if trimmed := bytes.TrimSpace(data); len(trimmed) > 0 && trimmed[0] == '[' {
		err = json.Unmarshal(data, &kept.Cookies)
	} else {
		err = json.Unmarshal(data, &kept)
	}
	if err != nil {
		return youtubeSessions{}, err
	}
	if kept.Sessions == nil {
		// Today's session, read once as the first.
		first := youtubeSession{id: newSessionID(), cookies: httpCookies(kept.Cookies), authUser: max(kept.AuthUser, 0)}
		return youtubeSessions{list: []youtubeSession{first}, current: first.id, former: true}, nil
	}
	out := youtubeSessions{current: kept.Current}
	for _, k := range kept.Sessions {
		if k.ID == "" || len(k.Cookies) == 0 {
			continue
		}
		out.list = append(out.list, youtubeSession{id: k.ID, cookies: httpCookies(k.Cookies), authUser: max(k.AuthUser, 0),
			channel: k.Channel, name: k.Name, email: k.Email, browser: k.Browser, profile: k.Profile})
	}
	if out.index(out.current) < 0 {
		out.current = ""
		if len(out.list) > 0 {
			out.current = out.list[0].id
		}
	}
	return out, nil
}

// httpCookies are the cookies kept, as requests send them.
func httpCookies(kept []youtubeCookie) []*http.Cookie {
	cookies := make([]*http.Cookie, len(kept))
	for i, k := range kept {
		cookies[i] = &http.Cookie{Name: k.Name, Value: k.Value, Domain: k.Domain, Path: k.Path, Expires: k.Expires, Secure: k.Secure, HttpOnly: k.HTTPOnly}
	}
	return cookies
}

// keptCookies are cookies as they are kept.
func keptCookies(cookies []*http.Cookie) []youtubeCookie {
	kept := make([]youtubeCookie, len(cookies))
	for i, c := range cookies {
		kept[i] = youtubeCookie{Name: c.Name, Value: c.Value, Domain: c.Domain, Path: c.Path, Expires: c.Expires, Secure: c.Secure, HTTPOnly: c.HttpOnly}
	}
	return kept
}

// newSessionID returns an id for a new session.
func newSessionID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// index returns the index of the session of id, or -1.
func (k youtubeSessions) index(id string) int {
	return slices.IndexFunc(k.list, func(s youtubeSession) bool { return s.id == id })
}

// load reads the cookies' JSON: from youtube-session.bin, or from the plain
// file, which moves into youtube-session.bin once a store has a key.
func (s *youtubeStore) load() ([]byte, error) {
	key, err := s.key.Load()
	if err == nil {
		sealed, err := os.ReadFile(s.sealed())
		if err == nil {
			data, err := open(key, sealed)
			if err != nil {
				return nil, err
			}
			s.cached = key
			removeFile(s.plain()) // left by a run without a store
			return data, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	} else if !errors.Is(err, mygo.ErrSecretNotFound) && !unavailable(err) {
		return nil, err
	}
	data, rerr := os.ReadFile(s.plain())
	if rerr != nil {
		return nil, rerr
	}
	if !unavailable(err) {
		if err := s.save(data); err != nil {
			log.Printf("mixmusic: moving %s: %v", filepath.Base(s.plain()), err)
		} else {
			log.Printf("mixmusic: moved the YouTube Music session out of %s, in plain text", filepath.Base(s.plain()))
		}
	}
	return data, nil
}

// Save keeps the sessions, in the format of #684, whichever they were read
// from.
func (s *youtubeStore) Save(k youtubeSessions) error {
	kept := sessionsFile{Sessions: make([]keptSession, len(k.list)), Current: k.current}
	for i, session := range k.list {
		kept.Sessions[i] = keptSession{ID: session.id, Cookies: keptCookies(session.cookies), AuthUser: session.authUser,
			Channel: session.channel, Name: session.name, Email: session.email, Browser: session.browser, Profile: session.profile}
	}
	data, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.save(data)
}

func (s *youtubeStore) save(data []byte) error {
	key := s.cached
	if key == nil {
		k, err := s.key.Load()
		if errors.Is(err, mygo.ErrSecretNotFound) {
			k = make([]byte, 32)
			rand.Read(k)
			err = s.key.Save(k)
		}
		switch {
		case err != nil && unavailable(err) && s.key.seal == nil:
			// No store to keep a key: os.CreateTemp makes the file
			// readable by the user alone.
			return store.WriteFile(s.plain(), data)
		case err != nil:
			return err
		}
		key, s.cached = k, k
	}
	sealed, err := seal(key, data)
	if err != nil {
		return err
	}
	if err := store.WriteFile(s.sealed(), sealed); err != nil {
		return err
	}
	removeFile(s.plain())
	return nil
}

func (s *youtubeStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cached = nil
	err := s.key.Clear()
	for _, f := range []string{s.sealed(), s.plain()} {
		if rmErr := os.Remove(f); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			err = errors.Join(err, rmErr)
		}
	}
	return err
}

// seal encrypts data with AES-GCM, the nonce first.
func seal(key, data []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	rand.Read(nonce)
	return gcm.Seal(nonce, nonce, data, nil), nil
}

// open decrypts what seal encrypted.
func open(key, sealed []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(sealed) < gcm.NonceSize() {
		return nil, errors.New("the YouTube session file is damaged")
	}
	return gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], nil)
}

// YouTubeAccount is the state of the YouTube Music sign-in.
type YouTubeAccount struct {
	SignedIn bool             `json:"signedIn"`
	Account  *youtube.Account `json:"account"`
	// Premium is set once YouTube Music told that the account has
	// YouTube Music Premium, which YouTube Premium gives too.
	Premium bool `json:"premium,omitempty"`
	// AuthUser is the index of the Google account of the session MixMusic
	// uses, 0 for the first (youtube.Client.SetAuthUser).
	AuthUser int `json:"authUser,omitempty"`
	// Error tells why the account could not be read, if it could not, and
	// Fault is that error, which the windows say in their language.
	Error string `json:"error,omitempty"`
	Fault error  `json:"-"`
	// Sessions are the sessions MixMusic keeps, in the order they came,
	// each signed out of on its own (#684).
	Sessions []YouTubeSession `json:"sessions,omitempty"`
}

// openYouTube signs the YouTube client in with the session in use of those
// kept, if any.
func (a *App) openYouTube() {
	// Version 0.2.0 gave yt-dlp the session in this file. Streams are
	// found signed out now, so the copy goes.
	os.Remove(filepath.Join(a.opts.CacheDir, "youtube-cookies.txt"))
	removeCookieExports()
	browser.RemoveLeftovers()
	a.watchYouTube()
	kept, err := a.youtubeStore.Load()
	if err != nil || len(kept.list) == 0 {
		return
	}
	k := &a.youtubeKept
	k.mu.Lock()
	defer k.mu.Unlock()
	k.youtubeSessions = kept
	if kept.former {
		// Today's session, with the channel settings.json kept: kept as of
		// #684 from now on, and settings.json without the key.
		k.list[0].channel = k.formerChannel
		if err := a.saveSessions(); err != nil {
			log.Printf("mixmusic: keeping the YouTube session: %v", err)
		} else if k.formerKey {
			if err := a.settings.Update(func(*settings.Settings) error { return nil }); err != nil {
				log.Printf("mixmusic: settings.json keeps youtubeChannel: %v", err)
			}
		}
		k.former = false
	}
	a.takeSession()
}

// watchYouTube keeps the cookies YouTube changes of the session in use,
// and has the accounts tell when YouTube ends it.
func (a *App) watchYouTube() {
	a.youtube.OnCookies = func(cookies []*http.Cookie) { a.keepCookies("", cookies) }
	// YouTube ended the session: the accounts say so, and ask to sign in
	// again; its rows are marked, and the other sessions go on.
	a.youtube.OnRejected = func() {
		k := &a.youtubeKept
		k.mu.Lock()
		// Not one the client switched from since, which no longer counts.
		id := ""
		if a.youtube.Rejected() {
			id = k.current
		}
		k.mu.Unlock()
		a.youtubeSessionEnded(id)
		a.mu.Lock()
		a.youtubeMe, a.profileErrs.youtube = nil, nil
		a.mu.Unlock()
		notify()
	}
}

func (a *App) youtubeAccount(ctx context.Context) YouTubeAccount {
	if !a.youtube.SignedIn() {
		return YouTubeAccount{}
	}
	a.mu.Lock()
	me := a.youtubeMe
	a.mu.Unlock()
	if me == nil {
		acct, err := a.youtube.Account(ctx)
		if err != nil {
			return YouTubeAccount{SignedIn: true, Error: err.Error(), Fault: err, AuthUser: a.youtube.AuthUser(), Sessions: a.youtubeSessionList()}
		}
		me = &acct
		a.mu.Lock()
		a.youtubeMe = me
		a.mu.Unlock()
		a.sessionNamed(acct.Name)
	}
	return YouTubeAccount{SignedIn: true, Account: me, Premium: a.youtube.Premium(), AuthUser: a.youtube.AuthUser(), Sessions: a.youtubeSessionList()}
}

// YouTubeLogin opens a window where the user signs in to Google, and signs
// MixMusic in to YouTube Music with that session once Google comes back to
// YouTube Music. Nothing the user types passes through MixMusic: it reads
// the cookies of the session the window ends with. Signed in already, the
// window adds an account (#684): it starts without the Google session its
// web view keeps, which Google would send straight back to YouTube Music,
// as the account MixMusic has.
func (s *Accounts) YouTubeLogin(ctx context.Context) (AccountsStatus, error) {
	if err := needWebView(webViewSignIn); err != nil {
		return AccountsStatus{}, err
	}
	if len(s.a.youtubeSessionsNow().list) > 0 {
		if err := forgetWindowSession(); err != nil {
			log.Printf("mixmusic: the sign-in window keeps a Google session: %v", err)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()
	if onPhone {
		if page, err := newSignInPage(); err == nil {
			return s.youtubePageLogin(ctx, page)
		}
	}
	done := make(chan []*http.Cookie, 1)
	closed := make(chan struct{})
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:  locales.AccountSettingsYouTubeWindowTitle(),
		Width:  480,
		Height: 720,
		URL:    youtubeSignInURL,
	})
	s.a.answerProxySignIn(win)
	check := func(url string) {
		if !strings.HasPrefix(url, "https://music.youtube.com") {
			return
		}
		cookies, err := windowSession()
		if err == nil && len(cookies) > 0 {
			select {
			case done <- cookies:
			default:
			}
		}
	}
	// Navigation events run on the UI thread, inside the webview's own
	// handler, where a cookie call waits for a webview that cannot answer
	// until the handler returns: the windows freeze, this one blank.
	// Google sends a session it knows straight back to YouTube Music, so
	// the first navigation already gets here.
	win.Page().OnDidNavigate(func(url string) { go check(url) })
	win.OnClosed(func() { close(closed) })
	defer win.Close()

	var cookies []*http.Cookie
	select {
	case cookies = <-done:
	case <-closed:
		return AccountsStatus{}, worded("the sign-in window closed before signing in", youtubeWindowClosedWords(), nil)
	case <-ctx.Done():
		return AccountsStatus{}, worded("signing in to YouTube Music took too long; try again", locales.AccountSettingsYouTubeTooLong(), nil)
	}
	return s.windowSignIn(ctx, cookies)
}

// youtubeSignIn signs MixMusic in to YouTube Music with the cookies of a
// session, as the first Google account of it still signed in and that
// account itself, once a signed-in request shows that YouTube Music takes
// them; then it keeps them, and that account's index beside them. A
// browser keeps an account signed out of, as from another device, in its
// session: the first may be one (#582). Every way of signing in ends
// here. Nothing is kept of a session YouTube Music did not take: it is
// asked on a client of its own, and the session in use goes on.
//
// The session joins those kept, as the one used (#684), in the place of a
// session kept that uses one of the Google accounts it reaches, by their
// addresses, or that is the same session of Google. One used then goes on
// as the account and channel it used, when the new one reaches them.
func (a *App) youtubeSignIn(ctx context.Context, cookies []*http.Cookie) (AccountsStatus, error) {
	return a.youtubeSignInFrom(ctx, cookies, "", "")
}

// youtubeSignInFrom is youtubeSignIn of a session imported from the
// browser of id, of profile, which reads it again once YouTube ends it
// (youtube_renew.go); "" for a session of another way.
func (a *App) youtubeSignInFrom(ctx context.Context, cookies []*http.Cookie, browser, profile string) (AccountsStatus, error) {
	c := a.youtubeClient()
	c.SetCookies(cookies)
	me, err := c.UseFirstAccount(ctx)
	if err != nil {
		if errors.Is(err, youtube.ErrSessionRejected) {
			return AccountsStatus{}, worded("YouTube Music did not accept the session: it may have ended, as when you sign out of Google. Sign in to YouTube Music again, then try again",
				locales.AccountSettingsYouTubeSessionEnded(), err)
		}
		return AccountsStatus{}, wordedLater("YouTube Music did not accept the sign-in: "+err.Error(),
			func() string { return locales.AccountSettingsYouTubeNotAccepted(ErrorText(err)) }, err)
	}
	session := youtubeSession{id: newSessionID(), authUser: c.AuthUser(), name: me.Name, browser: browser, profile: strings.TrimSpace(profile)}
	// The accounts it reaches, of the list of live sign-ins, name the
	// sessions it takes the place of. Unread, it takes the place of none
	// but its own.
	reached, err := c.Channels(ctx)
	if err != nil {
		log.Printf("mixmusic: the accounts of the new YouTube Music session: %v", err)
	}
	session.email = accountEmail(reached, session.authUser)
	session.cookies = c.Cookies()
	k := &a.youtubeKept
	k.mu.Lock()
	was := k.clone()
	k.list = slices.DeleteFunc(k.list, func(old youtubeSession) bool {
		if !youtube.SameSession(old.cookies, session.cookies) && !reaches(reached, old.email) {
			return false
		}
		if old.id == k.current {
			if ch, ok := identityOf(reached, old.email, old.channel); ok {
				session.authUser, session.channel, session.name = ch.AuthUser, ch.PageID, ch.Name
			}
		}
		delete(k.ended, old.id)
		delete(k.renewed, old.id)
		delete(k.asks, old.id)
		return true
	})
	k.list, k.current = append(k.list, session), session.id
	if err := a.saveSessions(); err != nil {
		k.youtubeSessions = was
		k.mu.Unlock()
		return AccountsStatus{}, err
	}
	a.youtube.SetCookies(nil) // what the session before was told
	a.takeSession()
	k.mu.Unlock()
	// The client in use reads the profile again, which tells whether the
	// account has Premium too.
	a.mu.Lock()
	a.youtubeMe, a.profileErrs.youtube = nil, nil
	a.mu.Unlock()
	// Nor the refusals of the audio found as the account before (#578),
	// nor the streams found as it (#643).
	a.resolver.ForgetRefusals()
	a.resolver.ForgetAccountStreams()
	a.related.clear()
	// A phone keeps no other copy, whichever way it signed in, as from a
	// computer after its window's sign-in failed on the network.
	forgetPhoneWindowSession()
	status := a.accountsStatus(ctx)
	notify()
	return status, nil
}

// youtubeClient returns a client of YouTube Music of its own, as a.youtube
// asks, signed out: to ask YouTube Music of a session other than the one
// in use.
func (a *App) youtubeClient() *youtube.Client {
	c := youtube.New()
	c.HTTP, c.BaseURL = a.youtube.HTTP, a.youtube.BaseURL
	return c
}

// windowSession returns the cookies of the sign-in window that a request to
// YouTube Music sends, when they hold a signed-in session.
func windowSession() ([]*http.Cookie, error) {
	if onPhone {
		return phoneWindowSession()
	}
	list, err := mygo.Cookies.List(mygo.CookieFilter{URL: "https://music.youtube.com/"})
	if err != nil {
		return nil, err
	}
	var cookies []*http.Cookie
	signed := false
	for _, c := range list {
		cookies = append(cookies, &http.Cookie{Name: c.Name, Value: c.Value, Domain: c.Domain, Path: c.Path, Expires: c.Expires, Secure: c.Secure, HttpOnly: c.HTTPOnly})
		if c.Name == "SAPISID" || c.Name == "__Secure-3PAPISID" {
			signed = true
		}
	}
	if !signed {
		return nil, nil
	}
	return cookies, nil
}

// newSignInPage shows a sign-in page in a plain web view of the system's
// own, which Android's phones, tablets and TVs sign in in: phonenet's
// native module. It is ErrUnsupported elsewhere, where MyGo's web window
// shows it. A variable for tests.
var newSignInPage = phonenet.NewSignInPage

// youtubeWindowClosedWords says the sign-in closed early as a page on a
// phone, a tablet or a TV, whose window is MyGo's when no plain web view
// opens, and as a window on a computer (#1401).
func youtubeWindowClosedWords() string {
	if onPhone {
		return locales.AccountSettingsYouTubeWindowClosedDevice()
	}
	return locales.AccountSettingsYouTubeWindowClosed()
}

// youtubePageLogin is YouTubeLogin in page, a plain web view: Google
// refuses its sign-in in MyGo's web window on Android, which adds its
// bridge and a script to every page it shows (#1398). The page closes as
// Google sends it on to YouTube Music, signed in, and its cookies are the
// session, as the window's are.
func (s *Accounts) youtubePageLogin(ctx context.Context, page phonenet.SignInPage) (AccountsStatus, error) {
	signedIn, err := page.Open(ctx, youtubeSignInURL, "https://music.youtube.com")
	switch {
	case ctx.Err() != nil:
		return AccountsStatus{}, worded("signing in to YouTube Music took too long; try again", locales.AccountSettingsYouTubeTooLong(), nil)
	case err != nil:
		return AccountsStatus{}, err
	case !signedIn:
		return AccountsStatus{}, worded("the sign-in page closed before signing in", locales.AccountSettingsYouTubeWindowClosedDevice(), nil)
	}
	cookies, err := windowSession()
	if err != nil {
		return AccountsStatus{}, err
	}
	if cookies == nil {
		// YouTube Music opened signed out.
		return AccountsStatus{}, worded("the sign-in page closed before signing in", locales.AccountSettingsYouTubeWindowClosedDevice(), nil)
	}
	return s.windowSignIn(ctx, cookies)
}

// windowSignIn signs in with the session the sign-in window holds. Signed
// in, a phone forgets the window's own once MixMusic keeps its copy
// (youtubeSignInFrom). It forgets it too once YouTube Music refused it, and
// after any failure while a session is kept, as add account forgets it
// before Google's page anyway (YouTubeLogin). A first sign-in that failed
// otherwise, as on the network, leaves it, so that trying again needs no
// password (forgetPhoneWindowSession).
func (s *Accounts) windowSignIn(ctx context.Context, cookies []*http.Cookie) (AccountsStatus, error) {
	status, err := s.a.youtubeSignIn(ctx, cookies)
	if err != nil && (errors.Is(err, youtube.ErrSessionRejected) || len(s.a.youtubeSessionsNow().list) > 0) {
		forgetPhoneWindowSession()
	}
	return status, err
}

// forgetPhoneWindowSession forgets, on a phone, the Google session its
// sign-in window signed in to: MixMusic's own copy is encrypted, the web
// view's cookie store isn't, and Android's backup takes it (#1398).
// Forgetting it signs nothing out: the next sign-in, as add account, asks
// Google again.
func forgetPhoneWindowSession() {
	if !onPhone {
		return
	}
	if err := forgetWindowSession(); err != nil {
		log.Printf("mixmusic: the sign-in window keeps a Google session: %v", err)
	}
}

// newWebCookies reads the cookies of the web views on a phone, where
// mygo.Cookies reads none (egoist/mygo#2108): phonenet's native module. A
// variable for tests.
var newWebCookies = phonenet.NewWebCookies

// webCookiesWait is how long a phone's cookie store has to answer.
const webCookiesWait = 10 * time.Second

// phoneWindowSession is windowSession on a phone or a tablet, whose web
// view's cookies MixMusic reads itself (#1398). They come as a Cookie
// header, names and values alone, so the session is of music.youtube.com,
// as a pasted header's is.
func phoneWindowSession() ([]*http.Cookie, error) {
	wc, err := newWebCookies()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), webCookiesWait)
	defer cancel()
	header, err := wc.Header(ctx, "https://music.youtube.com/")
	if err != nil {
		return nil, err
	}
	cookies := pastedCookies(header, time.Now())
	if !youtube.HasSigningCookie(cookies) {
		return nil, nil
	}
	return cookies, nil
}

// googleOrigins are the origins whose cookies hold a Google session the
// sign-in window signed in to: a phone forgets theirs alone, as the
// cookies of the other sign-ins share its store.
var googleOrigins = []string{
	"https://music.youtube.com", "https://www.youtube.com", "https://youtube.com",
	"https://accounts.google.com", "https://www.google.com", "https://google.com",
}

// YouTubeLogout signs MixMusic out of YouTube Music, of every session it
// keeps, and forgets the Google session of the sign-in window.
func (s *Accounts) YouTubeLogout(ctx context.Context) error {
	k := &s.a.youtubeKept
	k.mu.Lock()
	k.youtubeSessions, k.ended, k.renewed, k.asks = youtubeSessions{}, nil, nil, nil
	s.a.youtube.SetCookies(nil)
	err := s.a.youtubeStore.Clear()
	k.mu.Unlock()
	s.a.related.clear()
	s.a.mu.Lock()
	s.a.youtubeMe, s.a.profileErrs.youtube = nil, nil
	s.a.mu.Unlock()
	err = errors.Join(err, forgetWindowSession())
	notify()
	return err
}

// forgetWindowSession deletes the Google session the sign-in window's web
// view keeps, of youtube.com and google.com. It is a variable for tests,
// which have no web view to ask.
var forgetWindowSession = func() error {
	if onPhone {
		wc, err := newWebCookies()
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), webCookiesWait)
		defer cancel()
		return wc.Forget(ctx, googleOrigins)
	}
	var err error
	for _, domain := range []string{"youtube.com", "google.com"} {
		list, lerr := mygo.Cookies.List(mygo.CookieFilter{Domain: domain})
		if lerr != nil {
			continue
		}
		for _, c := range list {
			if derr := mygo.Cookies.Delete(c); derr != nil {
				err = errors.Join(err, derr)
			}
		}
	}
	return err
}
