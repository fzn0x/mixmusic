package app

import (
	"cmp"
	"context"
	"errors"
	"log"
	"sync"

	"github.com/fzn0x/mixmusic/internal/discord"
	"github.com/fzn0x/mixmusic/internal/discordphone"
)

// The Discord status of a phone or a tablet (#1151): discordphone's native
// module sets it through Discord's Social SDK, where a computer's goes over
// the Discord app's IPC (presence.go), and presence tells it the same
// activity. The module has no implementation yet: PhoneDiscord is false,
// a phone's Settings show no Discord rows, and presence tells Discord
// nothing, as before.

// newPhoneDiscord makes the module's Presence, or errors.ErrUnsupported
// where the build has no implementation of it. Tests set it.
var newPhoneDiscord = discordphone.NewPresence

// PhoneDiscord tells whether this phone or tablet shows what plays on
// Discord: its build has discordphone's module. A computer's status goes
// over the Discord app's IPC instead, and this is false there.
func PhoneDiscord() bool { return onPhone && phoneDiscordBuilt() }

// phoneDiscordBuilt tells, once, whether newPhoneDiscord makes a Presence,
// which it does at once, with no connection: the Settings ask as they
// draw. Tests set it.
var phoneDiscordBuilt = sync.OnceValue(func() bool {
	p, err := newPhoneDiscord()
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) {
			log.Printf("mixmusic: Discord on this device: %v", err)
		}
		return false
	}
	p.Close()
	return true
})

// phonePresence is presence's client on a phone: discordphone's Presence,
// which its first call makes.
type phonePresence struct {
	appID string
	// calls is held by the call that talks to the module, one at a time,
	// and by Close.
	calls  sync.Mutex
	p      discordphone.Presence
	closed bool
}

// errPhoneClosed is returned by a call of a phonePresence after Close.
var errPhoneClosed = errors.New("the Discord status of this device was closed")

// newPhonePresence returns presence's client of the application appID on
// a phone.
func newPhonePresence(appID string) presenceClient { return &phonePresence{appID: appID} }

func (c *phonePresence) SetActivity(ctx context.Context, a discord.Activity) error {
	return c.call(func(p discordphone.Presence) error { return p.Set(ctx, c.appID, phoneActivity(a)) })
}

func (c *phonePresence) Clear(ctx context.Context) error {
	return c.call(func(p discordphone.Presence) error { return p.Clear(ctx) })
}

// Close ends the module's client, which clears the status, once the call
// in flight returns: beside the caller, which holds presence's lock.
func (c *phonePresence) Close() error {
	go func() {
		c.calls.Lock()
		defer c.calls.Unlock()
		c.closed = true
		if c.p != nil {
			c.p.Close()
			c.p = nil
		}
	}()
	return nil
}

// call calls f with the module's Presence, made if it isn't yet. A Discord
// app missing or signed out is discord.ErrNotRunning, which presence tries
// again on the next report without a word, as on a computer without
// Discord.
func (c *phonePresence) call(f func(discordphone.Presence) error) error {
	c.calls.Lock()
	defer c.calls.Unlock()
	if c.closed {
		return errPhoneClosed
	}
	if c.p == nil {
		p, err := newPhoneDiscord()
		if err != nil {
			return err
		}
		c.p = p
	}
	err := f(c.p)
	if errors.Is(err, discordphone.ErrNoDiscord) {
		return discord.ErrNotRunning
	}
	return err
}

// phoneAppName names a phone's status that has no name of its own: the SDK
// names it "Game" otherwise, where a computer's Discord shows the
// application's name, MixMusic's own at first.
const phoneAppName = "MixMusic"

// phoneActivity is a as the Social SDK takes it: fitted as SetActivity fits
// it for a computer's Discord, and named.
func phoneActivity(a discord.Activity) discordphone.Activity {
	f := a.Fitted()
	p := discordphone.Activity{
		Type:          discordphone.ActivityType(f.Type),
		Name:          cmp.Or(f.Name, phoneAppName),
		StatusDisplay: discordphone.StatusDisplay(f.StatusDisplay),
		Details:       f.Details,
		State:         f.State,
		LargeImage:    f.LargeImage,
		LargeText:     f.LargeText,
		SmallImage:    f.SmallImage,
		SmallText:     f.SmallText,
	}
	if !f.Start.IsZero() {
		p.Start = f.Start.UnixMilli()
	}
	if !f.End.IsZero() {
		p.End = f.End.UnixMilli()
	}
	for _, b := range f.Buttons {
		p.Buttons = append(p.Buttons, discordphone.Button{Label: b.Label, URL: b.URL})
	}
	return p
}
