package remote

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// TestSignIn asks the computer controlled for its YouTube Music sign-in
// (#901): signed out, or its user refusing, it hands none over; allowed,
// it hands over the cookies, cleaned, and the account it uses.
func TestSignIn(t *testing.T) {
	h, _, _, sess := controlled(t)
	if !sess.Can(FeatureSignIn) {
		t.Fatalf("the computer controlled can %q", sess.features)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, c := range []struct {
		err  error
		want error
	}{
		{ErrNotSignedIn, ErrNotSignedIn},
		{ErrSignInDenied, ErrSignInDenied},
		{errors.New("the dialog failed"), ErrSignInDenied},
	} {
		h.mu.Lock()
		h.signInErr = c.err
		h.mu.Unlock()
		if _, err := sess.SignIn(ctx); !errors.Is(err, c.want) {
			t.Errorf("the host answered %v: %v, want %v", c.err, err, c.want)
		}
	}
	h.mu.Lock()
	h.signInErr = nil
	h.signIn = SignIn{AuthUser: 2, Cookies: []Cookie{
		{Name: "SAPISID", Value: "abc/def", Domain: ".youtube.com", Path: "/", Expires: 1900000000, Secure: true},
		{Name: "a b", Value: "x"},
		{Name: "SID", Value: "x;y"},
		{Name: "HSID", Value: "x\ny"},
		{Name: "", Value: "x"},
		{Name: "__Secure-3PSID", Value: "s3", HTTPOnly: true},
	}}
	h.mu.Unlock()
	got, err := sess.SignIn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, c := range got.Cookies {
		names = append(names, c.Name)
	}
	if got.AuthUser != 2 || !slices.Equal(names, []string{"SAPISID", "__Secure-3PSID"}) {
		t.Errorf("handed over account %d, cookies %q", got.AuthUser, names)
	}
	if c := got.Cookies[0]; c.Value != "abc/def" || c.Domain != ".youtube.com" || c.Path != "/" || c.Expires != 1900000000 || !c.Secure {
		t.Errorf("handed over %+v", c)
	}
	if !got.Cookies[1].HTTPOnly {
		t.Errorf("handed over %+v", got.Cookies[1])
	}
}

// TestSignInWaitsForTheUser hands the sign-in over once the user of the
// computer controlled allows it, and asks them once: another ask while
// they decide is refused at once, without asking them again.
func TestSignInWaitsForTheUser(t *testing.T) {
	h, _, _, sess := controlled(t)
	allow := make(chan struct{})
	h.mu.Lock()
	h.allow = allow
	h.signIn = SignIn{Cookies: []Cookie{{Name: "SAPISID", Value: "v"}}}
	h.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	type result struct {
		si  SignIn
		err error
	}
	done := make(chan result, 1)
	go func() {
		si, err := sess.SignIn(ctx)
		done <- result{si, err}
	}()
	asked := func() any { h.mu.Lock(); defer h.mu.Unlock(); return h.asked }
	waitFor(t, "the user asked", func() bool { return asked() == 1 }, asked)
	// Another ask, as another computer's MixMusic could send, while the
	// user decides.
	if err := sess.w.send(message{Type: "signin", SignInAsk: &SignInAsk{ID: 99}}, time.Second); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if n := asked(); n != 1 {
		t.Errorf("the user was asked %d times", n)
	}
	select {
	case r := <-done:
		t.Fatalf("handed over before the user allowed it: %+v, %v", r.si, r.err)
	default:
	}
	close(allow)
	r := <-done
	if r.err != nil || len(r.si.Cookies) != 1 {
		t.Errorf("allowed, handed over %+v, %v", r.si, r.err)
	}
}

// TestSignInLate tells that nobody answered on the computer controlled in
// time.
func TestSignInLate(t *testing.T) {
	was := signInFor
	signInFor = 300 * time.Millisecond
	t.Cleanup(func() { signInFor = was })
	h, _, _, sess := controlled(t)
	h.mu.Lock()
	h.allow = make(chan struct{})
	h.signIn = SignIn{Cookies: []Cookie{{Name: "SAPISID", Value: "v"}}}
	h.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := sess.SignIn(ctx); !errors.Is(err, ErrSignInLate) {
		t.Errorf("nobody answering: %v", err)
	}
}

// TestSignInRemoved hands nothing over to a computer removed while the
// user of the computer controlled was asked.
func TestSignInRemoved(t *testing.T) {
	h, _, d, sess := controlled(t)
	allow := make(chan struct{})
	h.mu.Lock()
	h.allow = allow
	h.signIn = SignIn{Cookies: []Cookie{{Name: "SAPISID", Value: "v"}}}
	h.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := sess.SignIn(ctx)
		done <- err
	}()
	asked := func() any { h.mu.Lock(); defer h.mu.Unlock(); return h.asked }
	waitFor(t, "the user asked", func() bool { return asked() == 1 }, asked)
	h.revoke(d.Identity.Fingerprint())
	close(allow)
	if err := <-done; !errors.Is(err, ErrSignInDenied) {
		t.Errorf("removed, the computer got %v", err)
	}
}

// TestSignInOlder can't ask a computer whose MixMusic doesn't tell it signs
// in others.
func TestSignInOlder(t *testing.T) {
	_, _, _, sess := controlled(t)
	sess.features = slices.DeleteFunc(slices.Clone(sess.features), func(f string) bool { return f == FeatureSignIn })
	if _, err := sess.SignIn(context.Background()); !errors.Is(err, ErrOlder) {
		t.Errorf("asked an older computer: %v", err)
	}
}

// TestSignInToSpotify asks the computer controlled for its Spotify sign-in
// (#1041): the host hears the service asked, and hands its sp_dc over. A
// computer that signs others in to YouTube Music alone isn't asked, as it
// would hand its YouTube Music sign-in over in Spotify's place; and an
// ask for YouTube Music names no service, as a MixMusic before it did.
func TestSignInToSpotify(t *testing.T) {
	h, _, _, sess := controlled(t)
	if !sess.Can(FeatureSignInSpotify) {
		t.Fatalf("the computer controlled can %q", sess.features)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	h.mu.Lock()
	h.signIn = SignIn{Cookies: []Cookie{{Name: "sp_dc", Value: "AQBxyz", Domain: ".spotify.com", Path: "/", Secure: true, HTTPOnly: true}}}
	h.mu.Unlock()
	got, err := sess.SignInTo(ctx, ServiceSpotify)
	if err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	service := h.service
	h.mu.Unlock()
	if service != ServiceSpotify || len(got.Cookies) != 1 || got.Cookies[0].Name != "sp_dc" || got.Cookies[0].Value != "AQBxyz" {
		t.Errorf("asked for %q, handed over %+v", service, got.Cookies)
	}
	if _, err := sess.SignIn(ctx); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	service = h.service
	h.mu.Unlock()
	if service != ServiceYouTube {
		t.Errorf("an ask for YouTube Music named %q", service)
	}
	sess.features = slices.DeleteFunc(slices.Clone(sess.features), func(f string) bool { return f == FeatureSignInSpotify })
	if _, err := sess.SignInTo(ctx, ServiceSpotify); !errors.Is(err, ErrOlder) {
		t.Errorf("asked a computer that signs in to YouTube Music alone: %v", err)
	}
}

// TestCleanSignIn drops the cookies of a sign-in refused, and bounds them.
func TestCleanSignIn(t *testing.T) {
	if si := cleanSignIn(SignIn{Refused: refusedDenied, AuthUser: 3, Cookies: []Cookie{{Name: "SID", Value: "v"}}}); len(si.Cookies) != 0 || si.AuthUser != 0 {
		t.Errorf("a refusal keeps %+v", si)
	}
	many := make([]Cookie, maxCookies+5)
	for i := range many {
		many[i] = Cookie{Name: "c", Value: "v"}
	}
	if si := cleanSignIn(SignIn{Cookies: many, AuthUser: -1}); len(si.Cookies) != maxCookies || si.AuthUser != 0 {
		t.Errorf("kept %d cookies, account %d", len(si.Cookies), si.AuthUser)
	}
}

// TestSignInAgainAtOnce asks for the sign-in again as soon as each answer
// comes: the computer controlled is never still asking its user. It
// answered before it let the ask go, so one sent at once could be told
// that computer asks its user already (TestSignIn, on #1120's Go
// (ubuntu-latest)).
func TestSignInAgainAtOnce(t *testing.T) {
	h, _, _, sess := controlled(t)
	h.mu.Lock()
	h.signInErr = ErrNotSignedIn
	h.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for i := range 300 {
		if _, err := sess.SignIn(ctx); !errors.Is(err, ErrNotSignedIn) {
			t.Fatalf("ask %d: %v", i, err)
		}
	}
}
