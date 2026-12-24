package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fzn0x/mixmusic/internal/discord"
	"github.com/fzn0x/mixmusic/internal/discordphone"
	"github.com/fzn0x/mixmusic/locales"
)

// The Discord status of a phone or a tablet (#1151): discordphone's native
// module sets it through Discord's Social SDK, where a computer's goes over
// the Discord app's IPC (presence.go), and presence tells it the same
// activity. Only builds that have the SDK have its implementation, Android's
// and iOS's: elsewhere PhoneDiscord is false, a phone's Settings show no
// Discord rows, and presence tells Discord nothing. A TV shows none in any
// case, as there's no Discord app for TVs (presence.tv, and the root's
// tvBuild). An iPhone or an iPad shows it only for a Discord account the
// user linked, as the application the build was made with (PhoneDiscordLinks).

// newPhoneDiscord makes the module's Presence, or errors.ErrUnsupported
// where the build has no implementation of it. Tests set it.
var newPhoneDiscord = discordphone.NewPresence

// PhoneDiscord tells whether this phone or tablet shows what plays on
// Discord: its build has discordphone's module, and, on an iPhone or an
// iPad, the Discord application it links accounts to. A computer's status
// goes over the Discord app's IPC instead, and this is false there.
func PhoneDiscord() bool {
	return onPhone && phoneDiscordBuilt() && (!phoneLinks().needed || phoneLinks().app != "")
}

// PhoneDiscordLinks tells whether this phone or tablet shows what plays on
// Discord only for an account the user links (#1151), as an iPhone and an
// iPad do, whose Settings link and unlink it.
func PhoneDiscordLinks() bool { return PhoneDiscord() && phoneLinks().needed }

// newPhoneAccount makes the module's Account, or errors.ErrUnsupported
// where the status needs no linked account, as on Android, or the build
// has no implementation of it. Tests set it.
var newPhoneAccount = discordphone.NewAccount

// phoneLinking is what a phone's build tells of linking a Discord account:
// whether its status needs one, and the Discord application it links to
// and shows the status as, which the build takes as it's built, "" for
// none.
type phoneLinking struct {
	needed bool
	app    string
}

// phoneLinks tells it, once (probePhoneLinks). Tests set it.
var phoneLinks = sync.OnceValue(probePhoneLinks)

// probePhoneLinks asks the module's Account what the build links.
func probePhoneLinks() phoneLinking {
	a, err := newPhoneAccount()
	switch {
	case errors.Is(err, errors.ErrUnsupported):
		return phoneLinking{}
	case err != nil:
		log.Printf("mixmusic: Discord's account on this device: %v", err)
		return phoneLinking{needed: true}
	}
	defer a.Close()
	app, err := a.App()
	if err != nil {
		log.Printf("mixmusic: Discord's application of this build: %v", err)
	}
	return phoneLinking{needed: true, app: app}
}

// phoneBuildApp is the Discord application an iPhone's or an iPad's
// build links accounts to, and shows the status as: "" elsewhere.
func phoneBuildApp() string {
	if !onPhone {
		return ""
	}
	return phoneLinks().app
}

// phoneAccount is the name of the Discord account linked on this device,
// as the module last told it: read beside the windows at the first ask,
// and kept as MixMusic links, unlinks, or hears that no account is linked
// any more. gen counts what was kept, for a read that started before.
var phoneAccount struct {
	mu          sync.Mutex
	asked, read bool
	name        string
	gen         int
}

// PhoneDiscordAccount returns the name of the Discord account linked on
// this iPhone or iPad, "" for none, and whether it's read yet: the first
// call reads it beside the caller, and the windows are told once it's
// read.
func PhoneDiscordAccount() (name string, read bool) {
	phoneAccount.mu.Lock()
	defer phoneAccount.mu.Unlock()
	if !phoneAccount.asked {
		phoneAccount.asked = true
		go readPhoneAccount(phoneAccount.gen)
	}
	return phoneAccount.name, phoneAccount.read
}

// readPhoneAccount reads the name of the linked account from the module,
// and keeps it unless another was kept since gen.
func readPhoneAccount(gen int) {
	name := ""
	if a, err := newPhoneAccount(); err == nil {
		name, err = a.Linked()
		a.Close()
		if err != nil {
			log.Printf("mixmusic: Discord's account on this device: %v", err)
		}
	}
	keepPhoneAccount(name, gen)
}

// setPhoneAccount keeps name as the linked account's, "" for none.
func setPhoneAccount(name string) { keepPhoneAccount(name, phoneAccountGen()) }

// phoneAccountGen is the generation of the account's name kept now, for
// what learns of it later to keep it unless another was kept meanwhile.
func phoneAccountGen() int {
	phoneAccount.mu.Lock()
	defer phoneAccount.mu.Unlock()
	return phoneAccount.gen
}

// keepPhoneAccount keeps name, unless another was kept since gen, and has
// the windows read it again once it changed.
func keepPhoneAccount(name string, gen int) {
	phoneAccount.mu.Lock()
	if phoneAccount.gen != gen {
		phoneAccount.mu.Unlock()
		return
	}
	changed := !phoneAccount.read || phoneAccount.name != name
	phoneAccount.asked, phoneAccount.read, phoneAccount.name = true, true, name
	phoneAccount.gen++
	phoneAccount.mu.Unlock()
	if changed {
		notify()
	}
}

// ErrDiscordLinkCanceled is returned by LinkDiscord once the user closed
// Discord's page without approving: nothing to tell.
var ErrDiscordLinkCanceled = errors.New("the Discord account wasn't linked: Discord's page was closed")

// LinkDiscord links the user's Discord account on this iPhone or iPad,
// whose status needs one (#1151), on Discord's page of the build's
// application, which the module opens in the Discord app or in a sheet of
// Discord's site, and returns its name: ErrDiscordLinkCanceled once the
// user closed the page, and ctx's error once ctx ended, as Settings'
// cancel ends it. The status shows at once.
func (s *Accounts) LinkDiscord(ctx context.Context) (string, error) {
	a, err := newPhoneAccount()
	if err != nil {
		return "", err
	}
	defer a.Close()
	name, err := a.Link(ctx)
	switch {
	case errors.Is(err, discordphone.ErrCanceled):
		return "", ErrDiscordLinkCanceled
	case err != nil && ctx.Err() != nil:
		// Cancelled, or given up on, which Go may tell as the module
		// links all the same: the account is read again beside the
		// caller.
		go readPhoneAccount(phoneAccountGen())
		return "", ctx.Err()
	case err != nil:
		reason := err.Error()
		return "", wordedLater("Discord didn't link the account: "+reason, func() string { return locales.DiscordLinkFailed(reason) }, err)
	}
	setPhoneAccount(name)
	s.a.presence.woke()
	return name, nil
}

// UnlinkDiscord forgets the Discord account linked on this iPhone or iPad,
// which ends its status, and asks Discord to revoke MixMusic's access to
// it, which a Discord out of reach doesn't get.
func (s *Accounts) UnlinkDiscord(ctx context.Context) error {
	a, err := newPhoneAccount()
	if err != nil {
		return err
	}
	defer a.Close()
	if err := a.Unlink(ctx); err != nil {
		return err
	}
	setPhoneAccount("")
	return nil
}

// phoneDiscordBuilt tells, once, whether the build has discordphone's
// module (probePhoneDiscord). Tests set it.
var phoneDiscordBuilt = sync.OnceValue(probePhoneDiscord)

// probePhoneDiscord tells whether the build has discordphone's module: its
// Presence is made, or fails otherwise than with errors.ErrUnsupported. Such
// a failure is told once; each call of a client makes the Presence again.
func probePhoneDiscord() bool {
	p, err := newPhoneDiscord()
	switch {
	case errors.Is(err, errors.ErrUnsupported):
		return false
	case err != nil:
		log.Printf("mixmusic: Discord on this device: %v", err)
		return true
	}
	p.Close()
	return true
}

// DiscordSDKNotice names the notices of Discord's Social SDK, which the
// phone builds that have it include (#1151).
const DiscordSDKNotice = "Discord's Social SDK, which shows what plays on Discord from this device"

// phoneDiscordNotices returns the notices of Discord's Social SDK, which a
// phone's build that has it carries: "" elsewhere, and until they are read.
// Its first call starts reading them beside the caller, as About's
// licenses are drawn, and App.Start makes it; the windows are told once
// they are read. Tests set it.
var phoneDiscordNotices = readLater(readPhoneDiscordNotices)

// readLater returns a func that returns what read returns, "" until it
// has: read once, beside the first call, the windows told once it's read.
func readLater(read func() string) func() string {
	var once sync.Once
	var text atomic.Pointer[string]
	return func() string {
		once.Do(func() {
			go func() {
				if t := read(); t != "" {
					text.Store(&t)
					notify()
				}
			}()
		})
		if t := text.Load(); t != nil {
			return *t
		}
		return ""
	}
}

// readPhoneDiscordNotices reads the notices of Discord's Social SDK from
// discordphone's module, on a phone whose build has it: an iPhone's
// without the Discord application to show the status as too, whose rows
// stay hidden, as the SDK's licence asks its notices wherever it ships.
func readPhoneDiscordNotices() string {
	if !onPhone || !phoneDiscordBuilt() {
		return ""
	}
	p, err := newPhoneDiscord()
	if err != nil {
		return "" // the probe told it
	}
	defer p.Close()
	n, err := p.Notices()
	if err != nil {
		log.Printf("mixmusic: the notices of Discord's Social SDK: %v", err)
		return ""
	}
	return n
}

// phoneNotices are the licenses of what only some phone builds include:
// Discord's Social SDK.
func phoneNotices() []Notice {
	if n := phoneDiscordNotices(); n != "" {
		return []Notice{{Name: DiscordSDKNotice, Text: n}}
	}
	return nil
}

// phoneDiscordMissing is set while the module said, at its last call, that
// the Discord app is missing or signed out, until a status shows or the
// client closes: a phone's Settings tell it.
var phoneDiscordMissing atomic.Bool

// setPhoneDiscordMissing sets phoneDiscordMissing, and has the windows
// read it again once it changes.
func setPhoneDiscordMissing(missing bool) {
	if phoneDiscordMissing.Swap(missing) != missing {
		notify()
	}
}

// PhoneDiscordMissing tells whether the Discord app was missing or signed
// out on this phone or tablet as MixMusic last told it what plays.
func PhoneDiscordMissing() bool { return phoneDiscordMissing.Load() }

// phoneDiscordRetry is how long a client leaves the module alone after it
// refused a call, and after it said, time after time, that the Discord app
// is missing or signed out (phoneDiscordWaits): presence tries at every
// report, every second while a track plays, the screen off too.
const phoneDiscordRetry = time.Minute

// phoneDiscordWaits are how long a client leaves the module alone after
// the Discord app didn't answer, by how many times in a row it didn't:
// seconds at first, as Android starts the Discord app for a first status,
// which may take longer than the module waits for its answer, and
// phoneDiscordRetry after the last of them.
var phoneDiscordWaits = [...]time.Duration{5 * time.Second, 5 * time.Second, 15 * time.Second, 30 * time.Second}

// phoneDiscordTries is how many calls in a row the Discord app may leave
// unanswered before the module's Presence is made again: on a phone, the
// status didn't show, whatever song came next, until it was turned off and
// on, which makes the Presence again. The second call goes to the same
// Presence, whose Discord app may only have been slow to start.
const phoneDiscordTries = 2

// phoneNow is the clock of that wait. Tests set it.
var phoneNow = time.Now

// phoneCloseWait is how long the end of the module's Presence, by a
// client's Close or by a call (phoneDiscordTries), holds its turn at most: the
// module's Close is a call of the platform's without a deadline, and one
// that never returns must not hold every later call. Tests set it.
var phoneCloseWait = 5 * time.Second

// phoneBurst and phoneEvery space the module's updates, of every client:
// phoneBurst go at once, and then one each phoneEvery, the 5 in 20 s that
// Discord's older Game SDK allowed, where the Social SDK documents no
// limit. A burst of changes, such as skipping track after track, so waits
// a few seconds at most, within presence's 5 s; presence keeps the newest
// report that comes meanwhile, and sends it once the call returns
// (presence.pending). Tests set phoneEvery, 0 for no spacing.
const phoneBurst = 5

var phoneEvery = 4 * time.Second

// phoneRate is when the updates made so far are spaced out to, from which
// the next waits: a generic cell rate algorithm.
var phoneRate struct {
	mu   sync.Mutex
	next time.Time
}

// phoneSlot takes the next update's place and returns how long it waits
// for it.
func phoneSlot() time.Duration {
	if phoneEvery <= 0 {
		return 0
	}
	phoneRate.mu.Lock()
	defer phoneRate.mu.Unlock()
	now := time.Now()
	at := phoneRate.next
	if at.Before(now) {
		at = now
	}
	phoneRate.next = at.Add(phoneEvery)
	return max(0, at.Sub(now)-(phoneBurst-1)*phoneEvery)
}

// phoneTurns orders the module's calls, of every phonePresence, in the
// order they are made: each takes its turn as it is made, and waits for the
// turn before it. A client closed beside its caller (Close) so clears its
// status before the next client's first call shows another.
var phoneTurns struct {
	mu   sync.Mutex
	last chan struct{} // closed once the turn last taken ends; nil for none
}

// phoneTurn takes the next turn: wait is closed once the turn before ends,
// and the taker closes done once its own does.
func phoneTurn() (wait <-chan struct{}, done chan struct{}) {
	phoneTurns.mu.Lock()
	defer phoneTurns.mu.Unlock()
	before := phoneTurns.last
	if before == nil {
		before = make(chan struct{})
		close(before)
	}
	done = make(chan struct{})
	phoneTurns.last = done
	return before, done
}

// phonePresence is presence's client on a phone: discordphone's Presence,
// which its first call makes, and the call after phoneDiscordTries without
// an answer again.
type phonePresence struct {
	appID string

	mu     sync.Mutex
	p      discordphone.Presence
	closed bool
	// quietUntil is when the client calls the module again after it said
	// the Discord app is missing or signed out.
	quietUntil time.Time
	// unanswered counts the calls in a row the Discord app didn't answer,
	// until a status shows.
	unanswered int
}

// errPhoneClosed is returned by a call of a phonePresence after Close: a
// client presence has let go of, which it tells nothing of, as of a
// Discord that isn't running.
var errPhoneClosed = fmt.Errorf("the Discord status of this device was closed: %w", discord.ErrNotRunning)

// newPhonePresence returns presence's client of the application appID on
// a phone.
func newPhonePresence(appID string) presenceClient { return &phonePresence{appID: appID} }

func (c *phonePresence) SetActivity(ctx context.Context, a discord.Activity) error {
	err := c.call(ctx, false, func(p discordphone.Presence) error { return p.Set(ctx, c.appID, phoneActivity(a)) })
	if err == nil {
		c.mu.Lock()
		c.unanswered = 0
		c.mu.Unlock()
		setPhoneDiscordMissing(false)
	}
	return err
}

func (c *phonePresence) Clear(ctx context.Context) error {
	return c.call(ctx, true, func(p discordphone.Presence) error { return p.Clear(ctx) })
}

// Close ends the module's client, which clears the status, in its turn:
// after the call in flight, and before any call made later, of this client
// or the next, beside the caller, which holds presence's lock. The turn
// ends with the module's Close, or after phoneCloseWait. Calls made after
// it return errPhoneClosed.
func (c *phonePresence) Close() error {
	c.mu.Lock()
	closed := c.closed
	c.closed = true
	c.mu.Unlock()
	if closed {
		return nil
	}
	// The next client, of another application or after the status was
	// turned off, tries afresh: the Settings' note waits for it.
	setPhoneDiscordMissing(false)
	wait, done := phoneTurn()
	bound := phoneCloseWait
	go func() {
		defer close(done)
		<-wait
		// Again once the call in flight ended, which may have set it.
		setPhoneDiscordMissing(false)
		c.mu.Lock()
		p := c.p
		c.p = nil
		c.mu.Unlock()
		if p != nil {
			closePhoneDiscord(p, bound)
		}
	}()
	return nil
}

// closePhoneDiscord closes p, the module's Presence, and returns once it
// has, or after bound: in the turn of its caller.
func closePhoneDiscord(p discordphone.Presence, bound time.Duration) {
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		p.Close()
	}()
	select {
	case <-closed:
	case <-time.After(bound):
		log.Printf("mixmusic: Discord on this device: the module's client didn't close in %v", bound)
	}
}

// call calls f with the module's Presence, made if it isn't yet, in its
// turn, once phoneSlot lets it. A Discord app missing or signed out is
// discord.ErrNotRunning, which presence tries again without a word, as on a
// computer without Discord; the module is left alone meanwhile, for
// phoneDiscordWaits, and its Presence made again after phoneDiscordTries
// of them. It is left alone for phoneDiscordRetry after its Presence
// couldn't be made, and after ctx ended before the turn came, and after
// the module refused the call otherwise. A Clear (clearing) goes through
// either wait while the module's Presence may show a status. ctx ending
// before the slot comes is quiet too, for the next report to try again,
// and so is ctx ending the module's call after it waited for its slot or
// its turn, which left it less than ctx's time.
func (c *phonePresence) call(ctx context.Context, clearing bool, f func(discordphone.Presence) error) error {
	c.mu.Lock()
	closed, quiet := c.closed, phoneNow().Before(c.quietUntil)
	// A Clear goes through the wait while the module's Presence may show
	// a status: a Set that failed may have left the one before it up.
	if clearing && c.p != nil {
		quiet = false
	}
	c.mu.Unlock()
	switch {
	case closed:
		return errPhoneClosed
	case quiet:
		return discord.ErrNotRunning
	}
	slot := phoneSlot()
	if slot > 0 {
		t := time.NewTimer(slot)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
			return discord.ErrNotRunning
		}
	}
	waited := slot > 0
	wait, done := phoneTurn()
	select {
	case <-wait:
	default:
		// The turn before, such as a closing client's, takes its time.
		waited = true
		select {
		case <-wait:
		case <-ctx.Done():
			// The turn ends only after the one before it.
			go func() {
				<-wait
				close(done)
			}()
			c.quiet()
			return discord.ErrNotRunning
		}
	}
	defer close(done)
	c.mu.Lock()
	p, closed := c.p, c.closed
	c.mu.Unlock()
	if closed {
		return errPhoneClosed // its Close, the next turn, clears it
	}
	if p == nil {
		var err error
		if p, err = newPhoneDiscord(); err != nil {
			c.quiet()
			return err
		}
		c.mu.Lock()
		c.p = p
		c.mu.Unlock()
	}
	// What the call says of the account holds unless one was linked or
	// unlinked meanwhile.
	gen := phoneAccountGen()
	err := f(p)
	// An account linked or unlinked meanwhile, as a link wakes presence
	// for, isn't the one the call failed for: no wait then.
	changed := phoneAccountGen() != gen
	switch {
	case errors.Is(err, discordphone.ErrNoDiscord):
		if c.noAnswer() {
			// In this call's turn: the next call makes another.
			closePhoneDiscord(p, phoneCloseWait)
		}
		setPhoneDiscordMissing(true)
		return discord.ErrNotRunning
	case errors.Is(err, discordphone.ErrNotLinked):
		// Until an account is linked, which ends the wait (woke): an
		// iPhone's or an iPad's status shows for one alone, and the module
		// forgot the one Discord refused.
		if !changed {
			c.quiet()
		}
		keepPhoneAccount("", gen)
		return discord.ErrNotRunning
	case errors.Is(err, discordphone.ErrNoWindow):
		// Until MixMusic's window shows again, which ends the wait
		// (woke): the Discord app may well be there.
		c.quiet()
		return discord.ErrNotRunning
	case err != nil && waited && ctx.Err() != nil:
		// The wait for its place, or for its turn, left the module less
		// than ctx's time: the next report tries again.
		return discord.ErrNotRunning
	case err != nil && ctx.Err() == nil:
		// Refused otherwise, as by the SDK, which presence tells once:
		// left alone a while too, as presence tries again at every
		// report. A call that ran out of ctx's time, as a slow first
		// Set, goes again at the next report instead.
		if !changed {
			c.quiet()
		}
	}
	return err
}

// quiet leaves the module alone for phoneDiscordRetry.
func (c *phonePresence) quiet() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.quietUntil = phoneNow().Add(phoneDiscordRetry)
}

// noAnswer counts a call the Discord app didn't answer, leaves the module
// alone for its place in phoneDiscordWaits, and tells whether the client let
// go of the module's Presence, as after every phoneDiscordTries of them: the
// caller closes it.
func (c *phonePresence) noAnswer() (letGo bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	wait := phoneDiscordRetry
	if c.unanswered < len(phoneDiscordWaits) {
		wait = phoneDiscordWaits[c.unanswered]
	}
	c.quietUntil = phoneNow().Add(wait)
	c.unanswered++
	if c.unanswered%phoneDiscordTries != 0 || c.p == nil {
		return false
	}
	c.p = nil
	return true
}

// woke has the client call the module at the next report, as MixMusic
// comes back to the foreground: the user may have installed or signed in to
// the Discord app meanwhile. The waits start from the first again, as the
// Discord app may only be starting, but not after a single call without an
// answer: one call each time MixMusic comes back, as for a status kept while
// paused, still makes the module's Presence again.
func (c *phonePresence) woke() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.quietUntil = time.Time{}
	if c.unanswered >= phoneDiscordTries {
		c.unanswered = 0
	}
}

// PhoneStatusName names a phone's status that has no name of its own,
// whatever its application: the SDK names it "Game" otherwise, where a
// computer's Discord shows the application's name. The preview of the
// phone's Settings says it too.
const PhoneStatusName = "MixMusic"

// phoneActivity is a as the Social SDK takes it: fitted as SetActivity fits
// it for a computer's Discord, and named.
func phoneActivity(a discord.Activity) discordphone.Activity {
	f := a.Fitted()
	p := discordphone.Activity{
		Type:          discordphone.ActivityType(f.Type),
		Name:          cmp.Or(f.Name, PhoneStatusName),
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
