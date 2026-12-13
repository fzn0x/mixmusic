package main

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// youtubeCodeHelp is where docs/accounts.md tells how to make the OAuth
// client a code asks with.
const youtubeCodeHelp = "https://fzn0x.github.io/mixmusic/docs/accounts/#sign-in-with-a-code"

// codeSignIns are the app's sign-in by a code, which tests replace.
type codeSignIns interface {
	YouTubeCode(ctx context.Context, id, secret string) (app.YouTubeCode, error)
	YouTubeCodeSignIn(ctx context.Context, code app.YouTubeCode) (app.AccountsStatus, error)
	YouTubeCodeClient() (id, secret string)
}

// codeSignInsOf is the app's sign-in by a code.
var codeSignInsOf = func(s *shell) codeSignIns { return s.svc.Accounts }

// youtubeCodeForm is the sign-in by a code: the client's ID and secret, as
// typed, the code Google gave, while it waits for the user, what stops
// that wait, and why the last try failed.
type youtubeCodeForm struct {
	id, secret string
	filled     bool
	code       app.YouTubeCode
	stop       context.CancelFunc
	problem    string
}

// youtubeCodeSignIn is a phone's way to sign in to YouTube Music without a
// computer (#1216): MixMusic shows a code, which the user types at Google's
// page in their browser, with an OAuth client of their own. busy is set
// while a sign-in waits.
func (s *shell) youtubeCodeSignIn(c *ui.Context, busy bool) {
	k, f := &s.lk, &s.youtubeCode
	if !f.filled {
		// The client of the last session signed in by a code, as a phone
		// adds an account with the one it has.
		f.filled = true
		f.id, f.secret = codeSignInsOf(s).YouTubeCodeClient()
	}
	if !s.findable(locales.AccountSettingsYouTubeCodeTitle(), locales.AccountSettingsYouTubeCodeDesc(), locales.AccountSettingsYouTubeCodeHint(), f.problem) {
		return
	}
	s.show(c, func() {
		if f.problem != "" {
			s.alert(c, locales.AccountSettingsYouTubeDidntSignIn(), f.problem, nil).Margin(12, 0)
		}
		ui.Text(c, locales.AccountSettingsYouTubeCodeTitle()).FontSize(k.bodySize()).Padding(14, 0, 0, 0)
		s.hint(c, locales.AccountSettingsYouTubeCodeDesc())
		s.linkOf(c, k.sentence(locales.AccountSettingsYouTubeCodeHowTo()), youtubeCodeHelp).FontSize(k.smallSize())
		if f.code.Code != "" {
			s.youtubeCodeShown(c)
			return
		}
		ui.Column(c).Gap(10).Padding(12, 0).MaxWidth(720).Children(func() {
			keyboard(ui.TextInput(c.Key("youtube-code-id"), &f.id), fieldCode).Placeholder("….apps.googleusercontent.com").
				Label(locales.AccountSettingsYouTubeCodeClientID())
			keyboard(ui.TextInput(c.Key("youtube-code-secret"), &f.secret), fieldCode).Placeholder("GOCSPX-…").
				Label(locales.AccountSettingsYouTubeCodeClientSecret())
		})
		label := locales.AccountSettingsYouTubeCodeGet()
		if s.signingIn == "youtube-code" {
			label = locales.AccountSettingsYouTubeCodeAsking()
		}
		empty := strings.TrimSpace(f.id) == "" || strings.TrimSpace(f.secret) == ""
		if s.button(c, "youtube-code-get", label, true).Disabled(busy || empty).Clicked() {
			s.askYouTubeCode()
		}
		s.hint(c, locales.AccountSettingsYouTubeCodeHint())
	})
}

// youtubeCodeShown shows the code Google gave, which the user types at its
// page, while MixMusic waits for them to allow it there.
func (s *shell) youtubeCodeShown(c *ui.Context) {
	k, f := &s.lk, &s.youtubeCode
	ui.Column(c).Gap(10).Padding(12, 0).MaxWidth(720).Children(func() {
		ui.Text(c, locales.AccountSettingsYouTubeCodeYours()).FontSize(k.smallSize()).TextColor(k.muted)
		ui.Text(c, f.code.Code).FontSize(k.titleSize()).FontWeight(k.leadWeight()).Selectable()
		ui.Text(c, locales.AccountSettingsYouTubeCodeShown(f.code.URL)).FontSize(k.smallSize()).TextColor(k.muted)
		ui.Row(c).Gap(8).Wrap().Children(func() {
			if s.button(c, "youtube-code-open", locales.AccountSettingsYouTubeCodeOpen(), true).Clicked() {
				copyText(f.code.Code)
				openWebPage(s, f.code.URL)
			}
			if s.button(c, "youtube-code-cancel", locales.LibraryCancel(), false).Clicked() {
				s.stopYouTubeCode()
			}
		})
		ui.Text(c, locales.AccountSettingsYouTubeCodeWaiting()).FontSize(k.smallSize()).TextColor(k.muted)
	})
}

// askYouTubeCode asks Google for a code with the client typed, then waits,
// beside the main thread, for the user to allow it, until it runs out or
// they cancel. A sign-in that fails says why above the ways, as the
// others do.
func (s *shell) askYouTubeCode() {
	f := &s.youtubeCode
	id, secret := strings.TrimSpace(f.id), strings.TrimSpace(f.secret)
	signIns := codeSignInsOf(s)
	s.signingIn, f.problem = "youtube-code", ""
	ctx, stop := context.WithCancel(context.Background())
	f.stop = stop
	go func() {
		defer stop()
		asking, done := context.WithTimeout(ctx, 30*time.Second)
		code, err := signIns.YouTubeCode(asking, id, secret)
		done()
		if err == nil {
			s.update(func() {
				if s.signingIn == "youtube-code" {
					f.code = code
				}
			})
			// Google's own end, and a little after: the user may allow it
			// in its last seconds.
			waiting, done := context.WithDeadline(ctx, code.Expires.Add(10*time.Second))
			_, err = signIns.YouTubeCodeSignIn(waiting, code)
			done()
		}
		cancelled := ctx.Err() != nil
		s.update(func() {
			if cancelled {
				return // stopYouTubeCode cleared the form: nothing to tell
			}
			if s.signingIn == "youtube-code" {
				s.signingIn = ""
			}
			f.code, f.stop = app.YouTubeCode{}, nil
			if err != nil {
				msg := app.ErrorWords(err)
				if msg != "" {
					msg = strings.ToUpper(msg[:1]) + msg[1:]
				}
				f.problem = msg
				s.forget("accounts")
				return
			}
			s.youtubePick = true
			s.notes = append(s.notes, notice(locales.AccountSettingsYouTubeSignedIn()))
			clear(s.loads)
		})
	}()
}

// stopYouTubeCode stops waiting for the code shown.
func (s *shell) stopYouTubeCode() {
	f := &s.youtubeCode
	if f.stop != nil {
		f.stop()
	}
	if s.signingIn == "youtube-code" {
		s.signingIn = ""
	}
	f.code, f.stop = app.YouTubeCode{}, nil
}
