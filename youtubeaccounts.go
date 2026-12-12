package main

// Several YouTube Music accounts (#684): each session MixMusic keeps has
// its row in Settings › Accounts, with its sign out; add account signs in
// with another, beside them; and the picture of the account or channel in
// use, in the top bar, opens a menu of them all to switch between, as the
// palette's Switch YouTube Music account does.

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// youtubeAdding is add account, chosen: the ways to sign in show under the
// sessions until one signs in, which the session in use, other than from,
// tells.
type youtubeAdding struct {
	on   bool
	from string
}

// youtubeInUseSession returns the id of the session in use, as the
// accounts' state tells it, "" before it tells any.
func (s *shell) youtubeInUseSession() string {
	for _, ss := range s.accounts().YouTube.Sessions {
		if ss.Current {
			return ss.ID
		}
	}
	return ""
}

// startAdding shows the ways to sign in with another Google account.
func (s *shell) startAdding() {
	s.youtubeAdd = youtubeAdding{on: true, from: s.youtubeInUseSession()}
	s.youtubeCookies.problem = ""
}

// youtubeSessions shows the YouTube Music sessions kept: a row of each,
// with its sign out, add account beside the first, sign out of all after
// them while there are several, and the ways to sign in once add account
// was chosen.
func (s *shell) youtubeSessions(c *ui.Context, yt app.YouTubeAccount) {
	sessions := yt.Sessions
	if len(sessions) == 0 {
		sessions = []app.YouTubeSession{{Current: true}}
	}
	if s.youtubeAdd.on && s.youtubeInUseSession() != s.youtubeAdd.from {
		s.youtubeAdd = youtubeAdding{} // signed in with another
	}
	several := len(sessions) > 1
	for i, ss := range sessions {
		name := ss.Name
		if ss.Current && yt.Account != nil {
			name = yt.Account.Name
		}
		name = cmp.Or(name, ss.Email)
		who := locales.AccountSettingsSignedIn()
		if name != "" {
			who = locales.AccountSettingsSignedInAs(name)
		}
		desc := locales.AccountSettingsYouTubeSignedInDesc()
		switch {
		case ss.AsksRenew:
			desc = locales.AccountSettingsYouTubeRenewAsk(ss.Browser, passwordPrompt())
		case several && ss.Ended:
			desc = locales.AccountSettingsYouTubeAgain(locales.ErrorYouTubeSessionRejected())
		case several && ss.Email != "" && ss.Email != name:
			desc = ss.Email
		case several:
			desc = ""
		}
		id, out := ss.ID, "youtube-out"
		if several {
			out += "-" + id
		}
		s.row(c, who, desc, func() {
			ui.Row(c).Gap(8).Children(func() {
				if ss.AsksRenew && s.button(c, "youtube-renew-"+id, locales.AccountSettingsYouTubeRenewButton(), true).Disabled(s.signingIn != "").Clicked() {
					s.renewYouTube(id)
				}
				if i == 0 && s.button(c, "youtube-add", locales.AccountSettingsYouTubeAddAccount(), false).Disabled(s.youtubeAdd.on).Clicked() {
					s.startAdding()
				}
				if s.button(c, out, locales.AccountSettingsSignOut(), false).Clicked() {
					if several {
						s.signOutOfYouTubeSession(id, name)
					} else {
						s.signOutOfYouTube()
					}
				}
			})
		}, "sign out, log out, add account, another account, switch account", locales.AccountSettingsYouTubeAddTitle())
	}
	if several {
		s.found(c, locales.AccountSettingsYouTubeSignOutAll(), "sign out log out", func() {
			ui.Row(c).Padding(12, 0).Children(func() {
				if s.button(c, "youtube-out-all", locales.AccountSettingsYouTubeSignOutAll(), false).Clicked() {
					s.signOutOfYouTube()
				}
			})
		})
	}
	if s.youtubeAdd.on {
		s.row(c, locales.AccountSettingsYouTubeAddTitle(), locales.AccountSettingsYouTubeAddDesc(), func() {
			if s.button(c, "youtube-add-cancel", locales.LibraryCancel(), false).Disabled(strings.HasPrefix(s.signingIn, "youtube")).Clicked() {
				s.youtubeAdd = youtubeAdding{}
			}
		})
		s.youtubeSignInWays(c)
	}
}

// signOutOfYouTube asks, then signs out of every YouTube Music session.
func (s *shell) signOutOfYouTube() {
	s.ask(locales.AccountSettingsYouTubeSignOutTitle(), locales.AccountSettingsYouTubeSignOutBody(), locales.AccountSettingsSignOut(), func() {
		s.youtubePick, s.youtubeAdd = false, youtubeAdding{}
		s.account("", "", func(ctx context.Context) error { return s.svc.Accounts.YouTubeLogout(ctx) })
	})
}

// signOutOfYouTubeSession asks, then signs out of the YouTube Music session
// of id alone, which uses name.
func (s *shell) signOutOfYouTubeSession(id, name string) {
	s.ask(locales.AccountSettingsYouTubeSignOutOneTitle(name), locales.AccountSettingsYouTubeSignOutOneBody(), locales.AccountSettingsSignOut(), func() {
		s.account("", "", func(ctx context.Context) error { return s.svc.Accounts.YouTubeSessionLogout(ctx, id) })
	})
}

// renewYouTube reads the session of id again from the browser it was
// imported from, as the user said yes to.
func (s *shell) renewYouTube(id string) {
	s.account("youtube-renew", locales.AccountSettingsYouTubeSignedIn(), func(ctx context.Context) error {
		return s.svc.Accounts.YouTubeRenew(ctx, id)
	})
}

// askRenew asks, in a toast of the main window, before MixMusic reads a
// browser again for a session YouTube ended, where that asks first, as on
// macOS: once a session.
func (s *shell) askRenew(yt app.YouTubeAccount) {
	if !s.main {
		return
	}
	for _, ss := range yt.Sessions {
		if !ss.AsksRenew || s.renewAsked[ss.ID] {
			continue
		}
		if s.renewAsked == nil {
			s.renewAsked = map[string]bool{}
		}
		s.renewAsked[ss.ID] = true
		id := ss.ID
		s.actionToasts = append(s.actionToasts, actionToast{locales.AccountSettingsYouTubeRenewAsk(ss.Browser, passwordPrompt()), locales.AccountSettingsYouTubeRenewButton(), func() { s.renewYouTube(id) }})
	}
}

// useYouTubeChannel switches to ch, of the Account and channel list: the
// notice names it once switched, unless YouTube Music answered as the
// account itself, which the app tells.
func (s *shell) useYouTubeChannel(ch app.YouTubeChannel) {
	s.youtubePick = false
	s.account("", locales.AccountSettingsYouTubeUsingAs(ch.Name), func(ctx context.Context) error {
		_, err := s.svc.Accounts.SetYouTubeChannel(ctx, ch)
		return err
	})
}

// youtubeAccountButton is the picture of the YouTube Music account or
// channel in use, beside the palette's button while signed in. It opens a
// menu of every account and channel of the sessions kept: choosing one
// switches to it, and add account, last, adds a session in Settings ›
// Accounts.
func (s *shell) youtubeAccountButton(c *ui.Context) {
	yt := s.accounts().YouTube
	if !yt.SignedIn {
		s.youtubeMenuOpen = false
		return
	}
	s.askRenew(yt)
	k := &s.lk
	label := locales.CmdSwitchYouTubeAccount()
	b := s.buttonBase(c.Key("youtube-account")).Size(32, 32).Shrink(0).Radius(16).Label(label).Tooltip(label).Cursor(ui.CursorPointer)
	if b.Hovered() || s.youtubeMenuOpen {
		b.Background(k.hover)
	}
	photo, name := "", ""
	if yt.Account != nil {
		photo, name = yt.Account.Photo, yt.Account.Name
	}
	b.Children(func() { s.accountPicture(c, "youtube-account-photo", photo, name, 26) })
	b.PopoverMenuButton(s.youtubeAccountMenu, ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd, Open: &s.youtubeMenuOpen})
}

// youtubeAccountMenu lists every account and channel of the sessions kept,
// each with its picture, its name, its handle and, for several accounts,
// its email, the one in use checked. Those MixMusic can't switch to show
// disabled, saying why. Add account comes last.
func (s *shell) youtubeAccountMenu(m *ui.Menu) {
	k := &s.lk
	list := fetch(s, "channels", s.svc.Accounts.YouTubeChannels).value
	accounts := slices.ContainsFunc(list, func(ch app.YouTubeChannel) bool { return ch.Email != list[0].Email })
	for _, ch := range list {
		why := ""
		switch {
		case ch.Ended:
			why = locales.AccountSettingsYouTubeEnded()
		case ch.Unswitchable:
			why = locales.AccountSettingsYouTubeUnswitchable()
		}
		var said []string
		if ch.Handle != "" {
			said = append(said, ch.Handle)
		}
		if accounts && ch.Email != "" {
			said = append(said, ch.Email)
		}
		line := strings.Join(said, " · ")
		id := ch.Session + "|" + strconv.Itoa(ch.AuthUser) + "|" + ch.PageID + "|" + ch.Name
		item := m.Item(ch.Name).ID(id).Radio(ch.Current).Disabled(why != "")
		if line != "" {
			item.Subtitle(line)
		}
		if why != "" {
			item.Tooltip(why)
		}
		item.Content(func(x ui.MenuItemContent) {
			ui.Row(x.Context).Gap(10).AlignItems(ui.Center).MinWidth(0).Children(func() {
				s.accountPicture(x.Context, "youtube-menu-photo-"+id, ch.Photo, ch.Name, 28)
				ui.Column(x.Context).Gap(2).MinWidth(0).Children(func() {
					ui.Text(x.Context, ch.Name).FontSize(k.bodySize()).SingleLine().MinWidth(0)
					if line != "" {
						ui.Text(x.Context, line).FontSize(k.captionSize()).TextColor(x.Muted).SingleLine().MinWidth(0)
					}
					if why != "" {
						ui.Text(x.Context, why).FontSize(k.captionSize()).TextColor(x.Muted).SingleLine().MinWidth(0)
					}
				})
			})
		})
		if item.Chosen() && !ch.Current {
			s.useYouTubeChannel(ch)
		}
	}
	if len(list) > 0 {
		m.Separator()
	}
	if m.Item(k.sentence(locales.AccountSettingsYouTubeAddAccount())).ID("youtube-add-account").Chosen() {
		s.startAdding()
		s.navigate("/settings/accounts")
	}
}

// accountPicture is the round picture of an account or a channel, of the
// URL photo, or the first letter of its name without one.
func (s *shell) accountPicture(c *ui.Context, key, photo, name string, size float32) {
	if photo != "" {
		s.cover(c, key, []media.Image{{URL: photo}}, size, true)
		return
	}
	k := &s.lk
	r, _ := utf8.DecodeRuneInString(strings.TrimSpace(name))
	ui.Box(c.Key(key)).Size(size, size).Radius(size / 2).Shrink(0).Background(k.surface3).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		if r != utf8.RuneError {
			ui.Text(c, string(unicode.ToUpper(r))).FontSize(size * 0.45).TextColor(k.text)
		}
	})
}

// youtubeAccountCommands is Switch YouTube Music account, while signed in
// to it: the top bar's menu of the accounts opens, or, on a phone, which
// has none, Settings › Accounts.
func (s *shell) youtubeAccountCommands() []command {
	if !s.accounts().YouTube.SignedIn {
		return nil
	}
	return []command{{"accounts.switchYouTube", locales.CmdSwitchYouTubeAccount(), "", locales.CmdGroupSettings(), func() {
		if onPhone {
			s.navigate("/settings/accounts")
			return
		}
		s.youtubeMenuOpen = true
	}}}
}
