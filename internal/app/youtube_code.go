package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// A phone or a tablet signs in to YouTube Music by a code (#1216), as a TV
// does, where it can't open Google's sign-in in a window nor read a
// browser's session: Google's device flow for OAuth, with a Google Cloud
// OAuth client of the user's own (youtube/oauth.go). The session joins
// those kept as any other does (youtubeSignIn).

// YouTubeCode is a code to sign in to YouTube Music with: the user types
// Code at URL, in their browser, and allows MixMusic there, before
// Expires.
type YouTubeCode struct {
	Code    string    `json:"code"`
	URL     string    `json:"url"`
	Expires time.Time `json:"expires"`

	client youtube.OAuthClient
	device youtube.DeviceCode
}

// YouTubeCode asks Google for a code to sign in to YouTube Music with, by
// the OAuth client of id and secret, the user's own.
func (s *Accounts) YouTubeCode(ctx context.Context, id, secret string) (YouTubeCode, error) {
	oc := youtube.OAuthClient{ID: id, Secret: secret}
	code, err := s.a.youtubeClient().RequestCode(ctx, oc)
	if err != nil {
		return YouTubeCode{}, codeError(err)
	}
	return YouTubeCode{Code: code.UserCode, URL: code.URL, Expires: code.Expires, client: oc, device: code}, nil
}

// YouTubeCodeSignIn waits until the user allowed code, at Google's page,
// then signs MixMusic in to YouTube Music with the session it gives, as
// youtubeSignIn does. It ends once they refused it, it ran out, or ctx
// ended.
func (s *Accounts) YouTubeCodeSignIn(ctx context.Context, code YouTubeCode) (AccountsStatus, error) {
	if code.device.UserCode == "" {
		return AccountsStatus{}, errors.New("no code to wait for: ask for one first")
	}
	session, err := s.a.youtubeClient().WaitForSignIn(ctx, code.client, code.device)
	if err != nil {
		return AccountsStatus{}, codeError(err)
	}
	return s.a.youtubeSignIn(ctx, session)
}

// YouTubeCodeClient returns the OAuth client of the last session kept
// that was signed in by a code, for the next code to ask with: "" when
// none was.
func (s *Accounts) YouTubeCodeClient() (id, secret string) {
	k := &s.a.youtubeKept
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, session := range slices.Backward(k.list) {
		if oc, ok := youtube.CodeClient(session.cookies); ok {
			return oc.ID, oc.Secret
		}
	}
	return "", ""
}

// codeError words what ended a sign-in by a code.
func codeError(err error) error {
	var oe *youtube.OAuthError
	switch {
	case errors.Is(err, youtube.ErrCodeDenied):
		return worded("you didn't allow MixMusic at Google's page. Get a new code to try again",
			locales.AccountSettingsYouTubeCodeDenied(), err)
	case errors.Is(err, youtube.ErrCodeExpired):
		return worded("the code ran out before you allowed it. Get a new code to try again",
			locales.AccountSettingsYouTubeCodeExpired(), err)
	case errors.As(err, &oe) && (oe.Code == "invalid_client" || oe.Code == "unauthorized_client" || oe.Code == "invalid_scope"):
		return worded("Google refused the client: check its ID and secret, that its type is TVs and Limited Input devices, and that its project has the YouTube Data API on",
			locales.AccountSettingsYouTubeCodeBadClient(), err)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	}
	return wordedLater("the sign-in by a code failed: "+err.Error(),
		func() string { return locales.AccountSettingsYouTubeCodeFailed(ErrorText(err)) }, err)
}
