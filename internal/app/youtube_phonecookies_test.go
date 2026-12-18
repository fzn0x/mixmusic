package app

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/phonenet"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// fakeWebCookies is a phone's cookie store: Header answers header, and
// Forget keeps the origins it was asked to forget.
type fakeWebCookies struct {
	header  string
	err     error
	url     string
	forgot  []string
	forgets int
}

func (f *fakeWebCookies) Header(_ context.Context, url string) (string, error) {
	f.url = url
	return f.header, f.err
}

func (f *fakeWebCookies) Forget(_ context.Context, origins []string) error {
	f.forgets++
	f.forgot = origins
	return f.err
}

// onPhoneWith runs MixMusic as on a phone, its web views' cookies those of
// f, until the test ends.
func onPhoneWith(t *testing.T, f phonenet.WebCookies, err error) {
	t.Helper()
	was, wasNew := onPhone, newWebCookies
	onPhone = true
	newWebCookies = func() (phonenet.WebCookies, error) { return f, err }
	t.Cleanup(func() { onPhone, newWebCookies = was, wasNew })
}

// TestPhoneWindowSession takes a phone's sign-in window's session from its
// web view's cookies, which MixMusic reads itself there (#1398): those a
// request to music.youtube.com sends, as YouTube's, once they sign in.
func TestPhoneWindowSession(t *testing.T) {
	f := &fakeWebCookies{header: "VISITOR_INFO1_LIVE=v; SID=s; HSID=h; SSID=x; APISID=a; SAPISID=p; __Secure-3PAPISID=p3"}
	onPhoneWith(t, f, nil)
	cookies, err := windowSession()
	if err != nil {
		t.Fatal(err)
	}
	if f.url != "https://music.youtube.com/" {
		t.Errorf("asked the cookies of %q", f.url)
	}
	if len(cookies) != 7 || !youtube.HasSigningCookie(cookies) {
		t.Fatalf("session = %v", cookies)
	}
	for _, c := range cookies {
		if c.Domain != ".youtube.com" || c.Path != "/" || !c.Secure {
			t.Errorf("cookie %s of %s%s, secure %v: want YouTube's", c.Name, c.Domain, c.Path, c.Secure)
		}
	}

	// Signed out, as the window opens: no session yet.
	f.header = "VISITOR_INFO1_LIVE=v; YSC=y"
	if cookies, err := windowSession(); err != nil || cookies != nil {
		t.Errorf("signed out: %v, %v", cookies, err)
	}
	f.header = ""
	if cookies, err := windowSession(); err != nil || cookies != nil {
		t.Errorf("no cookies: %v, %v", cookies, err)
	}

	// A store that can't answer, and a phone with none.
	f.header, f.err = "SAPISID=p", errors.New("no web view")
	if _, err := windowSession(); !errors.Is(err, f.err) {
		t.Errorf("a store's error: %v", err)
	}
	onPhoneWith(t, nil, errors.ErrUnsupported)
	if _, err := windowSession(); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("no store: %v", err)
	}
}

// TestPhoneForgetsWindowSession forgets the Google session of a phone's
// sign-in window, of Google's and YouTube's origins alone: the store keeps
// the cookies of the other sign-ins too (#1398).
func TestPhoneForgetsWindowSession(t *testing.T) {
	f := &fakeWebCookies{}
	onPhoneWith(t, f, nil)
	if err := forgetWindowSession(); err != nil {
		t.Fatal(err)
	}
	if f.forgets != 1 || !slices.Equal(f.forgot, googleOrigins) {
		t.Errorf("forgot %v, %d times", f.forgot, f.forgets)
	}
	for _, o := range f.forgot {
		if !slices.Contains([]string{"youtube.com", "google.com"}, registrable(o)) {
			t.Errorf("forgot the cookies of %s", o)
		}
	}
	f.err = errors.New("no web view")
	if err := forgetWindowSession(); !errors.Is(err, f.err) {
		t.Errorf("a store's error: %v", err)
	}
}

// registrable is the last two labels of an origin's host.
func registrable(origin string) string {
	host := origin[len("https://"):]
	dots := 0
	for i := len(host) - 1; i >= 0; i-- {
		if host[i] == '.' {
			if dots++; dots == 2 {
				return host[i+1:]
			}
		}
	}
	return host
}

// fakeSignInPage is Android's sign-in page in a plain web view: Open
// answers signed and err, or waits for ctx's end when wait is set, and
// keeps what it was asked.
type fakeSignInPage struct {
	signed    bool
	err       error
	wait      bool
	url, done string
}

func (f *fakeSignInPage) Open(ctx context.Context, url, done string) (bool, error) {
	f.url, f.done = url, done
	if f.wait {
		<-ctx.Done()
		return false, ctx.Err()
	}
	return f.signed, f.err
}

// TestYouTubePageLogin signs a phone in to YouTube Music at Google's page
// in a plain web view, as Android does, Google refusing it in MyGo's web
// window (#1398): the page's cookies, once Google sends it on to YouTube
// Music, are the session. A page left, one that opened YouTube Music
// signed out, one that took too long and one that failed sign nothing in.
func TestYouTubePageLogin(t *testing.T) {
	a, _ := cookieApp(t, premiumMenu(true))
	s := &Accounts{a}
	f := &fakeWebCookies{header: "SAPISID=madeup-sapisid; LOGIN_INFO=madeup-login"}
	onPhoneWith(t, f, nil)
	page := &fakeSignInPage{signed: true}
	status, err := s.youtubePageLogin(context.Background(), page)
	if err != nil {
		t.Fatal(err)
	}
	if page.url != youtubeSignInURL || page.done != "https://music.youtube.com" {
		t.Errorf("opened %q until %q", page.url, page.done)
	}
	if !status.YouTube.SignedIn || !youtube.HasSigningCookie(a.youtube.Cookies()) {
		t.Errorf("not signed in: %+v", status.YouTube)
	}

	closed := locales.AccountSettingsYouTubeWindowClosed()
	if _, err := s.youtubePageLogin(context.Background(), &fakeSignInPage{}); ErrorText(err) != closed {
		t.Errorf("a page left: %v", err)
	}
	f.header = "VISITOR_INFO1_LIVE=v"
	if _, err := s.youtubePageLogin(context.Background(), &fakeSignInPage{signed: true}); ErrorText(err) != closed {
		t.Errorf("YouTube Music opened signed out: %v", err)
	}
	failed := errors.New("no activity")
	if _, err := s.youtubePageLogin(context.Background(), &fakeSignInPage{err: failed}); !errors.Is(err, failed) {
		t.Errorf("a page that failed: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := s.youtubePageLogin(ctx, &fakeSignInPage{wait: true}); ErrorText(err) != locales.AccountSettingsYouTubeTooLong() {
		t.Errorf("a page that took too long: %v", err)
	}
}
