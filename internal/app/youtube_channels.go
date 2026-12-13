package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// errUnswitchable refuses a brand channel the list of the session's
// channels tells no page ID of.
var errUnswitchable = errors.New("YouTube doesn't let MixMusic switch to this channel")

// errSessionEnded refuses an account or channel of a session YouTube
// ended, in the words the accounts say it with.
var errSessionEnded = wordedLater("YouTube Music no longer accepts this sign-in. Sign out, then sign in again.",
	func() string { return locales.AccountSettingsYouTubeAgain(locales.ErrorYouTubeSessionRejected()) }, youtube.ErrSessionRejected)

// YouTubeChannel is an account or a channel of one of the YouTube Music
// sessions MixMusic keeps, as the Account and channel row and the top
// bar's menu list them (#684).
type YouTubeChannel struct {
	youtube.AccountChannel
	// Session is the id of its session; "" names the session in use.
	Session string `json:"session,omitempty"`
	// Ended marks those of a session YouTube ended, which MixMusic can't
	// use until that session is signed in again.
	Ended bool `json:"ended,omitempty"`
}

// YouTubeChannels returns the channels the YouTube sessions kept can use
// YouTube Music as: each Google account they are signed in to, of the list
// of live sign-ins (#582), and the brand channels those manage, grouped by
// the accounts' addresses (#684). An account two sessions reach is listed
// once, of the session in use, else of the session that uses it. Of a
// session YouTube ended, or whose list can't be read, the account or
// channel it used is listed, as last read, Ended for the former. Current
// marks the one MixMusic uses; none is current when that one is no longer
// of its session. A channel MixMusic can't switch to is never current.
func (s *Accounts) YouTubeChannels(ctx context.Context) ([]YouTubeChannel, error) {
	a := s.a
	if !a.youtube.SignedIn() {
		return nil, youtube.ErrSignedOut
	}
	kept := a.youtubeSessionsNow()
	lists := make([][]youtube.AccountChannel, len(kept.list))
	ended := make([]bool, len(kept.list))
	errs := make([]error, len(kept.list))
	var wg sync.WaitGroup
	for i, session := range kept.list {
		wg.Go(func() {
			c := a.youtube
			if session.id != kept.current {
				c = a.sessionClient(session)
			}
			lists[i], errs[i] = c.Channels(ctx)
			// The list may answer an ended session with no channel: the
			// account's menu tells.
			if errs[i] != nil || len(lists[i]) == 0 {
				c.Account(ctx)
			}
			ended[i] = c.Rejected()
		})
	}
	wg.Wait()
	var rows []YouTubeChannel
	for i, session := range kept.list {
		switch {
		case ended[i]:
			a.youtubeSessionEnded(session.id)
		case errs[i] != nil && session.id == kept.current:
			return nil, errs[i]
		case errs[i] == nil && len(lists[i]) > 0:
			a.sessionRead(session.id, lists[i])
			for _, ch := range lists[i] {
				rows = append(rows, YouTubeChannel{AccountChannel: ch, Session: session.id})
			}
			continue
		}
		rows = append(rows, YouTubeChannel{AccountChannel: youtube.AccountChannel{Name: cmp.Or(session.name, session.email), AuthUser: session.authUser,
			PageID: session.channel, Email: session.email}, Session: session.id, Ended: ended[i]})
	}
	rows = byAccount(rows, kept)
	page, user := a.youtube.Channel(), a.youtube.AuthUser()
	for i, ch := range rows {
		rows[i].Current = ch.Session == kept.current && !ch.Ended && !ch.Unswitchable && ch.PageID == page && ch.AuthUser == user
	}
	return rows, nil
}

// byAccount groups rows by the addresses of their accounts, in the order
// they first come, those without one by their sessions, and lists an
// account and channel two sessions reach once: of the session in use, else
// of the session that uses that account, else of the first.
func byAccount(rows []YouTubeChannel, kept youtubeSessions) []YouTubeChannel {
	group := func(ch YouTubeChannel) string {
		if ch.Email != "" {
			return "@" + strings.ToLower(ch.Email)
		}
		return "#" + ch.Session
	}
	rank := func(ch YouTubeChannel) int {
		switch i := kept.index(ch.Session); {
		case ch.Session == kept.current:
			return 2
		case i >= 0 && strings.EqualFold(kept.list[i].email, ch.Email):
			return 1
		}
		return 0
	}
	var order []string
	groups := map[string][]YouTubeChannel{}
	for _, ch := range rows {
		g := group(ch)
		if _, ok := groups[g]; !ok {
			order = append(order, g)
		}
		same := slices.IndexFunc(groups[g], func(o YouTubeChannel) bool {
			return ch.Email != "" && o.PageID == ch.PageID && o.Name == ch.Name
		})
		switch {
		case same < 0:
			groups[g] = append(groups[g], ch)
		case rank(ch) > rank(groups[g][same]):
			groups[g][same] = ch
		}
	}
	out := make([]YouTubeChannel, 0, len(rows))
	for _, g := range order {
		out = append(out, groups[g]...)
	}
	return out
}

// SetYouTubeChannel makes MixMusic use YouTube Music as ch, one of
// YouTubeChannels: of its session, a Google account, by its index
// (AuthUser), and a brand channel of it, by its page ID, or the account
// itself without one. The home, library and likes are theirs. The session
// keeps both beside its cookies (#684), and becomes the one in use, at
// once.
//
// Switched to a brand channel, YouTube Music may still answer as the
// Google account itself, as the account list names it: MixMusic then goes
// back to the session, account and channel it used before, and says so.
// Any other answer, or none, keeps the switch.
func (s *Accounts) SetYouTubeChannel(ctx context.Context, ch YouTubeChannel) (AccountsStatus, error) {
	if !s.a.youtube.SignedIn() {
		return AccountsStatus{}, errNotSignedIn
	}
	if ch.Unswitchable {
		return AccountsStatus{}, errUnswitchable
	}
	if settings.PageID(ch.PageID) != ch.PageID || ch.AuthUser < 0 {
		return AccountsStatus{}, wordedLater("that is not a channel of the account", locales.AccountSettingsYouTubeNotChannel, nil)
	}
	kept := s.a.youtubeSessionsNow()
	id := cmp.Or(ch.Session, kept.current)
	i := kept.index(id)
	if i < 0 {
		return AccountsStatus{}, errNotSignedIn
	}
	if ch.Ended || s.a.youtubeEnded(id) {
		return AccountsStatus{}, errSessionEnded
	}
	var itself *youtube.AccountChannel
	if ch.PageID != "" {
		c := s.a.youtube
		if id != kept.current {
			c = s.a.sessionClient(kept.list[i])
		}
		itself = youtubeAccountItself(ctx, c, ch.AccountChannel)
	}
	wasID, wasUser, wasPage := kept.current, s.a.youtube.AuthUser(), s.a.youtube.Channel()
	if err := s.a.useYouTubeAccount(id, ch.AuthUser, ch.PageID); err != nil {
		return AccountsStatus{}, err
	}
	status := s.a.accountsStatus(ctx)
	me := status.YouTube.Account
	switch {
	case me == nil || ch.Name == "" || ch.Is(*me):
	case itself != nil && itself.Is(*me):
		if err := s.a.useYouTubeAccount(wasID, wasUser, wasPage); err != nil {
			log.Printf("mixmusic: going back to the YouTube Music account used before: %v", err)
		}
		notify()
		account, channel := me.Name, ch.Name
		return AccountsStatus{}, wordedLater(fmt.Sprintf("YouTube Music answered as the account %s, not as its channel %s: MixMusic goes on as before", account, channel),
			func() string { return locales.AccountSettingsYouTubeAnsweredAsAccount(account, channel) }, nil)
	default:
		log.Print("mixmusic: YouTube Music answers with another name than the account list gives the channel chosen")
	}
	notify()
	return status, nil
}

// youtubeAccountItself returns the Google account itself of ch, a brand
// channel, as the list of the session of c names it, or nil when the list
// can't be read or doesn't name it.
func youtubeAccountItself(ctx context.Context, c *youtube.Client, ch youtube.AccountChannel) *youtube.AccountChannel {
	channels, err := c.Channels(ctx)
	if err != nil {
		return nil
	}
	for _, it := range channels {
		if it.PageID == "" && !it.Unswitchable && it.AuthUser == ch.AuthUser && it.Email == ch.Email {
			return &it
		}
	}
	return nil
}

// useYouTubeAccount makes the client use YouTube Music with the session
// of id, "" for the one in use, as its Google account of index authUser,
// and as its brand channel of pageID, or the account itself with "", and
// keeps them beside the session, which becomes the one in use. The
// profile read of the one before goes. On a failure, nothing changed.
func (a *App) useYouTubeAccount(id string, authUser int, pageID string) error {
	k := &a.youtubeKept
	k.mu.Lock()
	id = cmp.Or(id, k.current)
	i := k.index(id)
	if i < 0 {
		k.mu.Unlock()
		return errNotSignedIn
	}
	was := k.clone()
	// The session left keeps the cookies YouTube changed last.
	if j := k.index(k.current); j >= 0 && j != i && youtube.SameSession(k.list[j].cookies, a.youtube.Cookies()) {
		k.list[j].cookies = a.youtube.Cookies()
	}
	// The client takes the account and its channel at once, as a brand
	// channel is of one account.
	k.list[i].authUser, k.list[i].channel = max(authUser, 0), pageID
	k.current = id
	if err := a.saveSessions(); err != nil {
		k.youtubeSessions = was
		k.mu.Unlock()
		return err
	}
	a.takeSession()
	k.mu.Unlock()
	// The profile was the former account's, though the channel may be the
	// same: each account's own.
	a.mu.Lock()
	a.youtubeMe, a.profileErrs.youtube = nil, nil
	a.mu.Unlock()
	// The tracks whose audio found as the account YouTube refused are
	// asked for as it again at once, as of a session of its own (#578), and
	// the streams found as the account before it go (#643).
	a.resolver.ForgetRefusals()
	a.resolver.ForgetAccountStreams()
	if a.related != nil {
		a.related.clear()
	}
	return nil
}
