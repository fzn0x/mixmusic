package app

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/browser"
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

// youtubeSession is the YouTube session as kept: its cookies, and the
// Google account of the session MixMusic uses, by its index among those
// the session is signed in to (Client.SetAuthUser).
type youtubeSession struct {
	cookies  []*http.Cookie
	authUser int
}

// sessionFile is a youtubeSession on disk. The session of the first
// account is kept as its cookies alone, as MixMusic kept every session
// before it could use another account, and still reads it.
type sessionFile struct {
	Cookies  []youtubeCookie `json:"cookies"`
	AuthUser int             `json:"authUser,omitempty"`
}

func (s *youtubeStore) Load() (youtubeSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.load()
	if err != nil {
		return youtubeSession{}, err
	}
	var kept sessionFile
	if trimmed := bytes.TrimSpace(data); len(trimmed) > 0 && trimmed[0] == '[' {
		err = json.Unmarshal(data, &kept.Cookies)
	} else {
		err = json.Unmarshal(data, &kept)
	}
	if err != nil {
		return youtubeSession{}, err
	}
	cookies := make([]*http.Cookie, len(kept.Cookies))
	for i, k := range kept.Cookies {
		cookies[i] = &http.Cookie{Name: k.Name, Value: k.Value, Domain: k.Domain, Path: k.Path, Expires: k.Expires, Secure: k.Secure, HttpOnly: k.HTTPOnly}
	}
	return youtubeSession{cookies: cookies, authUser: max(kept.AuthUser, 0)}, nil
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

func (s *youtubeStore) Save(session youtubeSession) error {
	kept := sessionFile{Cookies: make([]youtubeCookie, len(session.cookies)), AuthUser: session.authUser}
	for i, c := range session.cookies {
		kept.Cookies[i] = youtubeCookie{Name: c.Name, Value: c.Value, Domain: c.Domain, Path: c.Path, Expires: c.Expires, Secure: c.Secure, HTTPOnly: c.HttpOnly}
	}
	var data []byte
	var err error
	if kept.AuthUser > 0 {
		data, err = json.Marshal(kept)
	} else {
		data, err = json.Marshal(kept.Cookies)
	}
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
}

// openYouTube signs the YouTube client in with the session kept, if any.
func (a *App) openYouTube() {
	// Version 0.2.0 gave yt-dlp the session in this file. Streams are
	// found signed out now, so the copy goes.
	os.Remove(filepath.Join(a.opts.CacheDir, "youtube-cookies.txt"))
	removeCookieExports()
	browser.RemoveLeftovers()
	a.watchYouTube()
	session, err := a.youtubeStore.Load()
	if err != nil || len(session.cookies) == 0 {
		return
	}
	a.youtube.SetCookies(session.cookies)
	a.youtube.SetAuthUser(session.authUser)
	a.youtube.SetChannel(a.settings.Get().YouTubeChannel)
}

// watchYouTube keeps the cookies YouTube changes, with the account the
// session uses, and has the accounts tell when YouTube ends the session.
func (a *App) watchYouTube() {
	a.youtube.OnCookies = func(cookies []*http.Cookie) {
		// A session YouTube Music hasn't taken yet is not kept.
		if a.youtubeChecking.Load() {
			return
		}
		if err := a.youtubeStore.Save(youtubeSession{cookies, a.youtube.AuthUser()}); err != nil {
			log.Printf("mixmusic: keeping the YouTube session: %v", err)
		}
	}
	// YouTube ended the session: the accounts say so, and ask to sign in
	// again.
	a.youtube.OnRejected = func() {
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
			return YouTubeAccount{SignedIn: true, Error: err.Error(), Fault: err, AuthUser: a.youtube.AuthUser()}
		}
		me = &acct
		a.mu.Lock()
		a.youtubeMe = me
		a.mu.Unlock()
	}
	return YouTubeAccount{SignedIn: true, Account: me, Premium: a.youtube.Premium(), AuthUser: a.youtube.AuthUser()}
}

// YouTubeLogin opens a window where the user signs in to Google, and signs
// MixMusic in to YouTube Music with that session once Google comes back to
// YouTube Music. Nothing the user types passes through MixMusic: it reads
// the cookies of the session the window ends with.
func (s *Accounts) YouTubeLogin(ctx context.Context) (AccountsStatus, error) {
	if err := needWebView(webViewSignIn); err != nil {
		return AccountsStatus{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()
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
		return AccountsStatus{}, worded("the sign-in window closed before signing in", locales.AccountSettingsYouTubeWindowClosed(), nil)
	case <-ctx.Done():
		return AccountsStatus{}, worded("signing in to YouTube Music took too long; try again", locales.AccountSettingsYouTubeTooLong(), nil)
	}
	return s.a.youtubeSignIn(ctx, cookies)
}

// youtubeSignIn signs MixMusic in to YouTube Music with the cookies of a
// session, as the first Google account of it still signed in and that
// account itself, once a signed-in request shows that YouTube Music takes
// them; then it keeps them, and that account's index beside them. A
// browser keeps an account signed out of, as from another device, in its
// session: the first may be one (#582). Every way of signing in ends
// here. Nothing is kept of a session YouTube Music did not take.
func (a *App) youtubeSignIn(ctx context.Context, cookies []*http.Cookie) (AccountsStatus, error) {
	a.youtubeChecking.Store(true)
	defer a.youtubeChecking.Store(false)
	a.youtube.SetCookies(nil) // no account or channel of a session before
	a.youtube.SetCookies(cookies)
	a.mu.Lock()
	a.youtubeMe, a.profileErrs.youtube = nil, nil
	a.mu.Unlock()
	// Nor the refusals of the audio found as the account before (#578).
	a.resolver.ForgetRefusals()
	me, err := a.youtube.UseFirstAccount(ctx)
	if err != nil {
		a.youtube.SetCookies(nil)
		if errors.Is(err, youtube.ErrSessionRejected) {
			return AccountsStatus{}, worded("YouTube Music did not accept the session: it may have ended, as when you sign out of Google. Sign in to YouTube Music again, then try again",
				locales.AccountSettingsYouTubeSessionEnded(), err)
		}
		return AccountsStatus{}, wordedLater("YouTube Music did not accept the sign-in: "+err.Error(),
			func() string { return locales.AccountSettingsYouTubeNotAccepted(ErrorText(err)) }, err)
	}
	// As signing out does: over the settings as they are now, which an
	// edit of settings.json may have changed since they were read.
	if a.settings.Get().YouTubeChannel != "" {
		if err := a.settings.Update(func(set *settings.Settings) error { set.YouTubeChannel = ""; return nil }); err != nil {
			log.Printf("mixmusic: forgetting the YouTube Music channel: %v", err)
		}
	}
	if err := a.youtubeStore.Save(youtubeSession{a.youtube.Cookies(), a.youtube.AuthUser()}); err != nil {
		a.youtube.SetCookies(nil)
		return AccountsStatus{}, err
	}
	a.mu.Lock()
	a.youtubeMe = &me
	a.mu.Unlock()
	status := a.accountsStatus(ctx)
	notify()
	return status, nil
}

// windowSession returns the cookies of the sign-in window that a request to
// YouTube Music sends, when they hold a signed-in session.
func windowSession() ([]*http.Cookie, error) {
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

// YouTubeLogout signs MixMusic out of YouTube Music, and forgets the
// Google session of the sign-in window.
func (s *Accounts) YouTubeLogout(ctx context.Context) error {
	s.a.youtube.SetCookies(nil)
	s.a.mu.Lock()
	s.a.youtubeMe, s.a.profileErrs.youtube = nil, nil
	s.a.mu.Unlock()
	err := s.a.youtubeStore.Clear()
	if s.a.settings.Get().YouTubeChannel != "" {
		if serr := s.a.settings.Update(func(set *settings.Settings) error { set.YouTubeChannel = ""; return nil }); serr == nil {
			notify()
		}
	}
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
	notify()
	return err
}
