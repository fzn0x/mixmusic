package app

import (
	"context"
	"errors"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/discord"
	"github.com/fzn0x/mixmusic/internal/discordphone"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// Tests read the SDK's notices in their own goroutine: read beside it, as
// the app does, the read would race with the tests that set onPhone after
// one listed the licenses. TestPhoneDiscordNotices reads them beside.
func init() { phoneDiscordNotices = readPhoneDiscordNotices }

// phoneDiscordApp is the user's own Discord application in the phones' tests,
// which show the same status whatever application the build has (#1151).
const phoneDiscordApp = "123456789012345678"

// fakePhoneDiscord is discordphone's Presence, which tells the test each
// call: "set" with the application and the activity as it starts, "clear",
// and "close" as it ends.
type fakePhoneDiscord struct {
	mu    sync.Mutex
	calls []string
	shown []discordphone.Activity
	apps  []string
	err   error // what Set and Clear return
	// notices are what Notices returns.
	notices string
	// setWaits has Set wait for its context's end, as a module whose
	// Discord app doesn't answer.
	setWaits bool
	// setGate, closeGate and noticesGate, when set, hold Set, Close and
	// Notices until they are closed.
	setGate, closeGate, noticesGate chan struct{}
}

func (f *fakePhoneDiscord) Set(ctx context.Context, appID string, a discordphone.Activity) error {
	f.mu.Lock()
	f.calls, f.shown, f.apps = append(f.calls, "set"), append(f.shown, a), append(f.apps, appID)
	gate, err, waits := f.setGate, f.err, f.setWaits
	f.mu.Unlock()
	if gate != nil {
		<-gate
	}
	if waits {
		<-ctx.Done()
		return ctx.Err()
	}
	return err
}

func (f *fakePhoneDiscord) Clear(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "clear")
	return f.err
}

func (f *fakePhoneDiscord) Notices() (string, error) {
	f.mu.Lock()
	gate := f.noticesGate
	f.mu.Unlock()
	if gate != nil {
		<-gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "notices")
	return f.notices, nil
}

func (f *fakePhoneDiscord) Close() error {
	f.mu.Lock()
	gate := f.closeGate
	f.mu.Unlock()
	if gate != nil {
		<-gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "close")
	return nil
}

// heldGate sets *gate, under mu, to a gate that holds the fake's calls
// until the returned func releases it, which the test's cleanup does too:
// the turns of the module's calls are the package's, and a gate left held
// would hold every later test's.
func heldGate(t *testing.T, gate *chan struct{}, mu *sync.Mutex) (release func()) {
	t.Helper()
	g := make(chan struct{})
	mu.Lock()
	*gate = g
	mu.Unlock()
	release = sync.OnceFunc(func() { close(g) })
	t.Cleanup(release)
	return release
}

// waitCalls waits for the module's calls to be want.
func (f *fakePhoneDiscord) waitCalls(t *testing.T, want ...string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !reflect.DeepEqual(f.got(), want); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the module was called %q, not %q", f.got(), want)
		}
	}
}

// got returns the calls so far.
func (f *fakePhoneDiscord) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

// onPhoneWithDiscord has the test run on a phone whose build has discordphone's
// module, as f, when f isn't nil, or none. The module's updates aren't
// spaced, but in the test of their spacing.
func onPhoneWithDiscord(t *testing.T, f *fakePhoneDiscord) {
	t.Helper()
	wasPhone, wasNew, wasBuilt, wasNow, wasEvery := onPhone, newPhoneDiscord, phoneDiscordBuilt, phoneNow, phoneEvery
	wasAccount, wasLinks := newPhoneAccount, phoneLinks
	t.Cleanup(func() {
		onPhone, newPhoneDiscord, phoneDiscordBuilt, phoneNow, phoneEvery = wasPhone, wasNew, wasBuilt, wasNow, wasEvery
		newPhoneAccount, phoneLinks = wasAccount, wasLinks
	})
	// Android's, whose status needs no linked account.
	newPhoneAccount = func() (discordphone.Account, error) { return nil, errors.ErrUnsupported }
	phoneLinks = func() phoneLinking { return phoneLinking{} }
	phoneEvery = 0
	phoneDiscordMissing.Store(false)
	t.Cleanup(func() { phoneDiscordMissing.Store(false) })
	phoneRate.mu.Lock()
	phoneRate.next = time.Time{}
	phoneRate.mu.Unlock()
	onPhone = true
	newPhoneDiscord = func() (discordphone.Presence, error) {
		if f == nil {
			return nil, errors.ErrUnsupported
		}
		return f, nil
	}
	phoneDiscordBuilt = func() bool { return f != nil }
}

// waitPresence waits for the call update made to Discord to return.
func waitPresence(t *testing.T, p *presence) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		p.mu.Lock()
		busy := p.busy
		p.mu.Unlock()
		if !busy {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("Discord's call didn't return")
		}
	}
}

// phoneDesktop is the settings of a new install with the user's own
// application.
func phoneDesktop(change func(d *settings.Desktop)) settings.Desktop {
	return desktop(func(d *settings.Desktop) {
		d.DiscordAppID = phoneDiscordApp
		if change != nil {
			change(d)
		}
	})
}

// TestPhoneWithoutDiscordModule tells Discord nothing from a phone whose
// build has no discordphone module, as every build has but Android's with
// Discord's Social SDK (#1151): presence makes no client, and PhoneDiscord,
// which shows the Settings' rows, is false. The module itself says so on
// this computer, and a computer never asks it.
func TestPhoneWithoutDiscordModule(t *testing.T) {
	wasPhone := onPhone
	t.Cleanup(func() { onPhone = wasPhone })
	onPhone = false
	if PhoneDiscord() {
		t.Error("a computer shows a phone's Discord rows")
	}
	onPhone = true
	if PhoneDiscord() {
		t.Error("a phone without discordphone's implementation shows its Discord rows")
	}

	onPhoneWithDiscord(t, nil)
	made := 0
	was := newPresenceClient
	newPresenceClient = func(appID string) presenceClient { made++; return was(appID) }
	t.Cleanup(func() { newPresenceClient = was })
	track := statusYouTube
	p := &presence{}
	p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true})
	waitPresence(t, p)
	if made != 0 || p.client != nil {
		t.Errorf("a phone without the module made %d clients", made)
	}
}

// TestPhonePresence shows what plays from a phone through discordphone's
// module, as a computer's Discord shows it, always named: a track shows,
// pausing clears it, the Discord app missing tries again at the next report
// without a word, and turning the status off closes the module's client.
func TestPhonePresence(t *testing.T) {
	f := &fakePhoneDiscord{}
	onPhoneWithDiscord(t, f)
	if !PhoneDiscord() {
		t.Fatal("a phone with discordphone's module shows no Discord rows")
	}
	track := statusYouTube
	plays := NowPlaying{Track: &track, Playing: true, PositionMs: 60_000}
	p := &presence{}
	p.update(phoneDesktop(nil), plays)
	waitPresence(t, p)
	if got := f.got(); !reflect.DeepEqual(got, []string{"set"}) {
		t.Fatalf("playing, the module was called %q", got)
	}
	a := f.shown[0]
	if f.apps[0] != phoneDiscordApp || a.Type != discordphone.Listening || a.Name != "MixMusic" ||
		a.Details != "Let It Happen" || a.State != "Tame Impala" || a.LargeImage != "https://example.com/544.jpg" || a.LargeText != "Currents" {
		t.Errorf("the module shows %+v as %q", a, f.apps[0])
	}
	if a.End-a.Start != 467_000 || a.Start == 0 {
		t.Errorf("the module's times are %d to %d", a.Start, a.End)
	}

	p.update(phoneDesktop(nil), NowPlaying{Track: &track})
	waitPresence(t, p)
	if got := f.got(); !reflect.DeepEqual(got, []string{"set", "clear"}) {
		t.Errorf("paused, the module was called %q", got)
	}

	// The Discord app missing: presence tries again, as on a computer
	// without Discord.
	f.mu.Lock()
	f.err = discordphone.ErrNoDiscord
	f.mu.Unlock()
	p.update(phoneDesktop(nil), plays)
	waitPresence(t, p)
	p.mu.Lock()
	warned, tries := p.warned, p.trackID
	p.mu.Unlock()
	if warned || tries != "" {
		t.Errorf("without the Discord app, presence warned %v and holds %q", warned, tries)
	}
	f.mu.Lock()
	f.err = nil
	f.mu.Unlock()
	phoneNow = func() time.Time { return time.Now().Add(phoneDiscordRetry) }
	p.update(phoneDesktop(nil), plays)
	waitPresence(t, p)
	if got := f.got(); !reflect.DeepEqual(got, []string{"set", "clear", "set", "set"}) {
		t.Errorf("once the Discord app is there, the module was called %q", got)
	}

	p.update(phoneDesktop(func(d *settings.Desktop) { d.DiscordPresence = false }), plays)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if got := f.got(); got[len(got)-1] == "close" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("turned off, the module was called %q", f.got())
		}
	}
}

// TestPhonePresenceWaitsForDiscord leaves the module alone for a while
// after it said the Discord app is missing or signed out, though presence
// tries at every report, every second while a track plays, and calls it
// again after: the research asks to keep the SDK's calls few (#1151).
func TestPhonePresenceWaitsForDiscord(t *testing.T) {
	f := &fakePhoneDiscord{err: discordphone.ErrNoDiscord}
	onPhoneWithDiscord(t, f)
	now := time.Now()
	phoneNow = func() time.Time { return now }
	track := statusYouTube
	p := &presence{}
	for i := range 5 {
		p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true, PositionMs: 60_000 + 1000*i})
		waitPresence(t, p)
	}
	if got := f.got(); !reflect.DeepEqual(got, []string{"set"}) {
		t.Errorf("five reports without the Discord app called the module %q", got)
	}
	p.mu.Lock()
	warned := p.warned
	p.mu.Unlock()
	if warned {
		t.Error("presence warned of the Discord app missing")
	}
	now = now.Add(phoneDiscordRetry)
	p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true, PositionMs: 70_000})
	waitPresence(t, p)
	// The second call without an answer lets go of the module's Presence.
	if got := f.got(); !reflect.DeepEqual(got, []string{"set", "set", "close"}) {
		t.Errorf("a minute later, the module was called %q", got)
	}
}

// TestPhonePresenceTriesSoon calls the module again seconds after the
// Discord app didn't answer, as Android starts it for a first status, and
// less often the longer it doesn't, up to a minute: a status that waited a
// minute for its second try looked broken. Every second call without an
// answer in a row, the module's Presence is closed and the next call makes
// another, as turning the status off and on does, which showed it at once
// where skipping to the next song didn't.
func TestPhonePresenceTriesSoon(t *testing.T) {
	f := &fakePhoneDiscord{err: discordphone.ErrNoDiscord}
	onPhoneWithDiscord(t, f)
	var made atomic.Int32
	newPhoneDiscord = func() (discordphone.Presence, error) {
		made.Add(1)
		return f, nil
	}
	now := time.Now()
	phoneNow = func() time.Time { return now }
	p := &presence{}
	songs := 0
	skip := func() {
		songs++
		track := statusYouTube
		track.ID += strconv.Itoa(songs)
		p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true})
		waitPresence(t, p)
	}
	want := []string{"set"}
	skip()
	for i, wait := range []time.Duration{5 * time.Second, 5 * time.Second, 15 * time.Second, 30 * time.Second, time.Minute, time.Minute} {
		now = now.Add(wait - time.Millisecond)
		skip()
		if got := f.got(); !reflect.DeepEqual(got, want) {
			t.Fatalf("before wait %d, of %v, ended, the module was called %q, not %q", i+1, wait, got, want)
		}
		now = now.Add(time.Millisecond)
		skip()
		if want = append(want, "set"); i%2 == 0 {
			want = append(want, "close")
		}
		if got := f.got(); !reflect.DeepEqual(got, want) {
			t.Fatalf("after wait %d, of %v, the module was called %q, not %q", i+1, wait, got, want)
		}
	}
	if got := made.Load(); got != 4 {
		t.Errorf("7 calls without an answer made the Presence %d times, not 4", got)
	}
}

// TestPhonePresenceSlowDiscord keeps the module's Presence where the Discord
// app answers its second call, as one that was only slow to start, and
// counts the calls without an answer afresh once a status showed: the next
// waits seconds again, and lets go of no Presence.
func TestPhonePresenceSlowDiscord(t *testing.T) {
	f := &fakePhoneDiscord{}
	onPhoneWithDiscord(t, f)
	now := time.Now()
	phoneNow = func() time.Time { return now }
	act := discord.Activity{Type: discord.Listening, Details: "Let It Happen"}
	c := newPhonePresence(phoneDiscordApp)
	t.Cleanup(func() { c.Close() })
	for range 3 {
		f.mu.Lock()
		f.err = discordphone.ErrNoDiscord
		f.mu.Unlock()
		if err := c.SetActivity(context.Background(), act); !errors.Is(err, discord.ErrNotRunning) {
			t.Fatalf("without an answer, a call returned %v", err)
		}
		f.mu.Lock()
		f.err = nil
		f.mu.Unlock()
		now = now.Add(phoneDiscordWaits[0])
		if err := c.SetActivity(context.Background(), act); err != nil {
			t.Fatalf("%v later, a call returned %v", phoneDiscordWaits[0], err)
		}
	}
	if got := f.got(); !reflect.DeepEqual(got, []string{"set", "set", "set", "set", "set", "set"}) {
		t.Errorf("the module was called %q", got)
	}
}

// TestPhonePresenceWokeWaitsAfresh starts the waits from the first again as
// MixMusic comes back to the foreground after the Discord app was away for
// long: it may only be starting then, so a call without an answer keeps the
// module's Presence, and the next goes seconds later, not a minute.
func TestPhonePresenceWokeWaitsAfresh(t *testing.T) {
	f := &fakePhoneDiscord{err: discordphone.ErrNoDiscord}
	onPhoneWithDiscord(t, f)
	now := time.Now()
	phoneNow = func() time.Time { return now }
	act := discord.Activity{Type: discord.Listening, Details: "Let It Happen"}
	c := &phonePresence{appID: phoneDiscordApp}
	t.Cleanup(func() { c.Close() })
	for range 5 {
		c.SetActivity(context.Background(), act)
		now = now.Add(phoneDiscordRetry)
	}
	want := []string{"set", "set", "close", "set", "set", "close", "set"}
	if got := f.got(); !reflect.DeepEqual(got, want) {
		t.Fatalf("5 calls without an answer called the module %q", got)
	}
	c.woke()
	c.SetActivity(context.Background(), act)
	if got := f.got(); !reflect.DeepEqual(got, append(want, "set")) {
		t.Errorf("back in the foreground, the module was called %q", got)
	}
	now = now.Add(phoneDiscordWaits[0])
	c.SetActivity(context.Background(), act)
	if got := f.got(); !reflect.DeepEqual(got, append(want, "set", "set", "close")) {
		t.Errorf("%v later, the module was called %q", phoneDiscordWaits[0], got)
	}
}

// TestPhonePresenceClosesInOrder clears a client's status before the next
// client shows one, though the first one's Close runs beside presence and
// takes its time: turned off and on again, the module is called "close"
// before "set" (#1151).
func TestPhonePresenceClosesInOrder(t *testing.T) {
	f := &fakePhoneDiscord{}
	onPhoneWithDiscord(t, f)
	track := statusYouTube
	plays := NowPlaying{Track: &track, Playing: true, PositionMs: 60_000}
	p := &presence{}
	p.update(phoneDesktop(nil), plays)
	waitPresence(t, p)
	release := heldGate(t, &f.closeGate, &f.mu)
	p.update(phoneDesktop(func(d *settings.Desktop) { d.DiscordPresence = false }), plays)
	p.update(phoneDesktop(nil), plays)
	// The second client's Set waits for the first one's Close.
	time.Sleep(50 * time.Millisecond)
	if got := f.got(); !reflect.DeepEqual(got, []string{"set"}) {
		t.Errorf("while the first client closes, the module was called %q", got)
	}
	release()
	f.waitCalls(t, "set", "close", "set")
	waitPresence(t, p)
}

// TestPhonePresenceCloseInFlight lets presence turn the status off while the
// module sets it: off returns at once, the module's client closes once the
// call returns, and a later call of that client tells presence nothing to
// warn of, without reaching the module (#1151).
func TestPhonePresenceCloseInFlight(t *testing.T) {
	f := &fakePhoneDiscord{}
	onPhoneWithDiscord(t, f)
	release := heldGate(t, &f.setGate, &f.mu)
	track := statusYouTube
	plays := NowPlaying{Track: &track, Playing: true, PositionMs: 60_000}
	p := &presence{}
	p.update(phoneDesktop(nil), plays)
	f.waitCalls(t, "set")
	p.mu.Lock()
	client := p.client
	p.mu.Unlock()
	off := make(chan struct{})
	go func() {
		p.update(phoneDesktop(func(d *settings.Desktop) { d.DiscordPresence = false }), plays)
		close(off)
	}()
	select {
	case <-off:
	case <-time.After(5 * time.Second):
		t.Fatal("turning the status off waited for the module")
	}
	release()
	f.waitCalls(t, "set", "close")
	waitPresence(t, p)
	err := client.SetActivity(context.Background(), discord.Activity{Type: discord.Listening, Details: "Late"})
	if !errors.Is(err, errPhoneClosed) || !errors.Is(err, discord.ErrNotRunning) {
		t.Errorf("a closed client's call returned %v", err)
	}
	if got := f.got(); !reflect.DeepEqual(got, []string{"set", "close"}) {
		t.Errorf("a closed client's call reached the module: %q", got)
	}
}

// TestPhonePresenceHungClose ends a client's turn after phoneCloseWait
// when the module's Close never returns: the next client's call that waits
// for it longer than it may is quiet, as of a Discord not running, and
// leaves the module alone a while; once that passes, its calls reach the
// module, and leave no goroutine behind (#1151).
func TestPhonePresenceHungClose(t *testing.T) {
	f := &fakePhoneDiscord{}
	onPhoneWithDiscord(t, f)
	wasWait := phoneCloseWait
	t.Cleanup(func() { phoneCloseWait = wasWait })
	phoneCloseWait = 300 * time.Millisecond
	now := time.Now()
	phoneNow = func() time.Time { return now }
	act := discord.Activity{Type: discord.Listening, Details: "Let It Happen"}
	first := newPhonePresence(phoneDiscordApp)
	if err := first.SetActivity(context.Background(), act); err != nil {
		t.Fatal(err)
	}
	heldGate(t, &f.closeGate, &f.mu)
	first.Close()

	next := newPhonePresence(phoneDiscordApp)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	err := next.SetActivity(ctx, act)
	cancel()
	if !errors.Is(err, discord.ErrNotRunning) {
		t.Errorf("waiting past its deadline for the hung Close, a call returned %v", err)
	}
	if err := next.SetActivity(context.Background(), act); !errors.Is(err, discord.ErrNotRunning) {
		t.Errorf("right after, a call returned %v, not quiet", err)
	}
	if got := f.got(); !reflect.DeepEqual(got, []string{"set"}) {
		t.Errorf("while the Close hangs, the module was called %q", got)
	}

	now = now.Add(phoneDiscordRetry)
	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := next.SetActivity(ctx, act); err != nil {
		t.Fatalf("past the Close's wait, a call returned %v", err)
	}
	before := runtime.NumGoroutine()
	for range 20 {
		if err := next.SetActivity(ctx, act); err != nil {
			t.Fatal(err)
		}
	}
	if after := runtime.NumGoroutine(); after > before+2 {
		t.Errorf("20 calls left %d goroutines, from %d", after, before)
	}
	if got := f.got(); len(got) != 22 || slices.Contains(got, "close") {
		t.Errorf("the module was called %q", got)
	}
}

// TestPhoneDiscordMissing tells a phone's Settings that the Discord app is
// missing or signed out once the module says so, and that it no longer is
// once a status shows, each time it changes, which redraws the windows: a
// status cleared meanwhile tells nothing of it (#1151).
func TestPhoneDiscordMissing(t *testing.T) {
	f := &fakePhoneDiscord{err: discordphone.ErrNoDiscord}
	onPhoneWithDiscord(t, f)
	now := time.Now()
	phoneNow = func() time.Time { return now }
	var told atomic.Int32
	t.Cleanup((&App{}).Watch(func() { told.Add(1) }))
	track := statusYouTube
	p := &presence{}
	report := func(i int, playing bool) {
		p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: playing, PositionMs: 60_000 + 1000*i})
		waitPresence(t, p)
	}
	if PhoneDiscordMissing() {
		t.Fatal("the Discord app is missing before MixMusic tried it")
	}
	report(0, true)
	report(1, true)
	if !PhoneDiscordMissing() || told.Load() != 1 {
		t.Errorf("the module said the Discord app is missing: missing %v, the windows told %d times", PhoneDiscordMissing(), told.Load())
	}
	f.mu.Lock()
	f.err = nil
	f.mu.Unlock()
	now = now.Add(phoneDiscordRetry)
	report(2, false)
	if !PhoneDiscordMissing() {
		t.Error("a status cleared tells the Discord app is there")
	}
	report(3, true)
	if PhoneDiscordMissing() || told.Load() != 2 {
		t.Errorf("a status shows: missing %v, the windows told %d times", PhoneDiscordMissing(), told.Load())
	}
	f.waitCalls(t, "set", "clear", "set")
}

// TestPhonePresencePausedMeanwhile clears the status of a track paused while
// the call that shows it waits, for its place after a burst of changes or
// for the module, though the player sends no report while paused: the
// newest report goes once the call returns (#1151).
func TestPhonePresencePausedMeanwhile(t *testing.T) {
	f := &fakePhoneDiscord{}
	onPhoneWithDiscord(t, f)
	phoneEvery = 100 * time.Millisecond
	p := &presence{}
	tracks := make([]media.Track, phoneBurst+1)
	for i := range tracks {
		tracks[i] = statusYouTube
		tracks[i].ID += strconv.Itoa(i)
	}
	for i := range phoneBurst {
		p.update(phoneDesktop(nil), NowPlaying{Track: &tracks[i], Playing: true})
		waitPresence(t, p)
	}
	release := heldGate(t, &f.setGate, &f.mu)
	last := &tracks[phoneBurst]
	p.update(phoneDesktop(nil), NowPlaying{Track: last, Playing: true, PositionMs: 1000})
	p.update(phoneDesktop(nil), NowPlaying{Track: last, PositionMs: 2000})
	release()
	want := append(slices.Repeat([]string{"set"}, phoneBurst+1), "clear")
	f.waitCalls(t, want...)
	waitPresence(t, p)
	p.mu.Lock()
	pending := p.pending
	p.mu.Unlock()
	if pending != nil {
		t.Errorf("a report waits still: %+v", pending)
	}
}

// TestPhonePresenceOffMeanwhile turns the status off while a call is held,
// a pause waiting behind it: the client closes, and the pause never makes
// a client again once the call returns (#1151).
func TestPhonePresenceOffMeanwhile(t *testing.T) {
	f := &fakePhoneDiscord{}
	onPhoneWithDiscord(t, f)
	var made atomic.Int32
	was := newPresenceClient
	newPresenceClient = func(appID string) presenceClient { made.Add(1); return was(appID) }
	t.Cleanup(func() { newPresenceClient = was })
	release := heldGate(t, &f.setGate, &f.mu)
	track := statusYouTube
	p := &presence{}
	p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true})
	f.waitCalls(t, "set")
	p.update(phoneDesktop(nil), NowPlaying{Track: &track})
	p.update(phoneDesktop(func(d *settings.Desktop) { d.DiscordPresence = false }), NowPlaying{Track: &track})
	release()
	f.waitCalls(t, "set", "close")
	waitPresence(t, p)
	p.mu.Lock()
	client := p.client
	p.mu.Unlock()
	if got := f.got(); !reflect.DeepEqual(got, []string{"set", "close"}) || made.Load() != 1 || client != nil {
		t.Errorf("turned off while a call was held, the module was called %q, %d clients were made, and one is left %v", got, made.Load(), client != nil)
	}
}

// TestPhonePresenceNewestMeanwhile sends the newest of the reports that came
// while a call was held: a pause, then another track that plays, shows that
// track, and never clears it (#1151).
func TestPhonePresenceNewestMeanwhile(t *testing.T) {
	f := &fakePhoneDiscord{}
	onPhoneWithDiscord(t, f)
	release := heldGate(t, &f.setGate, &f.mu)
	track, next := statusYouTube, statusYouTube
	next.ID, next.Title = next.ID+"-next", "The Less I Know the Better"
	p := &presence{}
	p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true})
	f.waitCalls(t, "set")
	p.update(phoneDesktop(nil), NowPlaying{Track: &track})
	p.update(phoneDesktop(nil), NowPlaying{Track: &next, Playing: true})
	release()
	f.waitCalls(t, "set", "set")
	waitPresence(t, p)
	if got := f.got(); !reflect.DeepEqual(got, []string{"set", "set"}) || f.shown[1].Details != next.Title {
		t.Errorf("after a pause and another track, the module was called %q, last showing %q", got, f.shown[len(f.shown)-1].Details)
	}
}

// TestPhonePresencePlayingMeanwhile sends a report that came while a call
// was held as the player would make it then: its track moved on meanwhile,
// so the status's start is where it was as the report came, not later
// (#1151).
func TestPhonePresencePlayingMeanwhile(t *testing.T) {
	f := &fakePhoneDiscord{}
	onPhoneWithDiscord(t, f)
	release := heldGate(t, &f.setGate, &f.mu)
	track, next := statusYouTube, statusYouTube
	next.ID += "-next"
	p := &presence{}
	p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true, PositionMs: 60_000})
	f.waitCalls(t, "set")
	came := time.Now()
	p.update(phoneDesktop(nil), NowPlaying{Track: &next, Playing: true, PositionMs: 10_000})
	time.Sleep(600 * time.Millisecond)
	release()
	f.waitCalls(t, "set", "set")
	waitPresence(t, p)
	want := came.Add(-10 * time.Second).UnixMilli()
	if got := f.shown[1].Start; got < want-200 || got > want+200 {
		t.Errorf("held 600 ms, the next track's status starts at %d, %d ms from %d", got, got-want, want)
	}
}

// TestPhonePresenceSlowAfterItsPlace is quiet when the module doesn't
// answer within what the wait for its place left of the call's time, as
// the next report tries again, rather than a failure presence warns of
// (#1151).
func TestPhonePresenceSlowAfterItsPlace(t *testing.T) {
	f := &fakePhoneDiscord{}
	onPhoneWithDiscord(t, f)
	// Spaced wide, and a deadline wider, so that a stalled machine still
	// waits for the place, and the module still gets its call.
	phoneEvery = time.Second
	act := discord.Activity{Type: discord.Listening, Details: "Let It Happen"}
	c := newPhonePresence(phoneDiscordApp)
	t.Cleanup(func() { c.Close() })
	for range phoneBurst {
		if err := c.SetActivity(context.Background(), act); err != nil {
			t.Fatal(err)
		}
	}
	f.mu.Lock()
	f.setWaits = true
	f.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	if err := c.SetActivity(ctx, act); !errors.Is(err, discord.ErrNotRunning) {
		t.Errorf("a module that didn't answer after the wait for its place returned %v", err)
	}
	if PhoneDiscordMissing() {
		t.Error("a module slow after the wait for its place tells the Discord app is missing")
	}
	f.waitCalls(t, slices.Repeat([]string{"set"}, phoneBurst+1)...)
}

// TestPhonePresenceNoWindow leaves the module alone, without a word, while
// it says MixMusic shows no window, as once swiped away from the recent
// apps while music plays, and calls it again as MixMusic comes back to the
// foreground; the Settings don't say the Discord app is missing (#1151).
func TestPhonePresenceNoWindow(t *testing.T) {
	f := &fakePhoneDiscord{err: discordphone.ErrNoWindow}
	onPhoneWithDiscord(t, f)
	now := time.Now()
	phoneNow = func() time.Time { return now }
	track := statusYouTube
	p := &presence{}
	report := func(i int) {
		p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true, PositionMs: 60_000 + 1000*i})
		waitPresence(t, p)
	}
	for i := range 5 {
		report(i)
	}
	p.mu.Lock()
	warned := p.warned
	p.mu.Unlock()
	if got := f.got(); !reflect.DeepEqual(got, []string{"set"}) || warned || PhoneDiscordMissing() {
		t.Errorf("without a window, five reports called the module %q, warned %v, and tell the Discord app missing %v", got, warned, PhoneDiscordMissing())
	}
	f.mu.Lock()
	f.err = nil
	f.mu.Unlock()
	p.woke()
	f.waitCalls(t, "set", "set")
	waitPresence(t, p)
}

// TestPhonePresenceWokeSameTrack tells Discord the track that still plays
// again as MixMusic comes back to the foreground, though nothing changed:
// its status may have gone with MixMusic's window (#1151).
func TestPhonePresenceWokeSameTrack(t *testing.T) {
	f := &fakePhoneDiscord{}
	onPhoneWithDiscord(t, f)
	track := statusYouTube
	p := &presence{}
	p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true, PositionMs: 60_000})
	waitPresence(t, p)
	p.woke()
	f.waitCalls(t, "set", "set")
	waitPresence(t, p)
}

// TestPhonePresenceWokeNewest sends, as MixMusic comes back to the
// foreground, the report that's newest as the resend goes: a pause that
// came between woke and its resend isn't undone by the track it paused
// (#1151).
func TestPhonePresenceWokeNewest(t *testing.T) {
	f := &fakePhoneDiscord{}
	onPhoneWithDiscord(t, f)
	var resend func()
	was := phoneWokeRun
	phoneWokeRun = func(f func()) { resend = f }
	t.Cleanup(func() { phoneWokeRun = was })
	track := statusYouTube
	p := &presence{}
	p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true, PositionMs: 60_000})
	waitPresence(t, p)
	p.woke()
	p.update(phoneDesktop(nil), NowPlaying{Track: &track, PositionMs: 61_000})
	waitPresence(t, p)
	resend()
	waitPresence(t, p)
	if got := f.got(); got[len(got)-1] != "clear" {
		t.Errorf("a pause between woke and its resend ended in %q", got)
	}
}

// TestPhonePresenceClearsAfterAFailure clears the status once the track
// pauses, or nothing plays, after a Set failed: the module may still show
// the track before it, the Discord app missing or not, and the
// client's wait, or a report that matches the cleared state, mustn't keep it up
// (#1151).
func TestPhonePresenceClearsAfterAFailure(t *testing.T) {
	refused := errors.New("the SDK refused the status")
	for _, c := range []struct {
		name string
		err  error
		then func(t *media.Track) NowPlaying
	}{
		{"missing, then paused", discordphone.ErrNoDiscord, func(t *media.Track) NowPlaying { return NowPlaying{Track: t} }},
		{"missing, then nothing", discordphone.ErrNoDiscord, func(*media.Track) NowPlaying { return NowPlaying{} }},
		{"refused, then paused", refused, func(t *media.Track) NowPlaying { return NowPlaying{Track: t} }},
		{"refused, then nothing", refused, func(*media.Track) NowPlaying { return NowPlaying{} }},
	} {
		f := &fakePhoneDiscord{}
		onPhoneWithDiscord(t, f)
		now := time.Now()
		phoneNow = func() time.Time { return now }
		a, b := statusYouTube, statusYouTube
		b.ID += "-b"
		p := &presence{}
		p.update(phoneDesktop(nil), NowPlaying{Track: &a, Playing: true})
		waitPresence(t, p)
		f.mu.Lock()
		f.err = c.err
		f.mu.Unlock()
		p.update(phoneDesktop(nil), NowPlaying{Track: &b, Playing: true})
		waitPresence(t, p)
		f.mu.Lock()
		f.err = nil
		f.mu.Unlock()
		p.update(phoneDesktop(nil), c.then(&b))
		waitPresence(t, p)
		if got := f.got(); !reflect.DeepEqual(got, []string{"set", "set", "clear"}) {
			t.Errorf("%s: the module was called %q", c.name, got)
		}
	}
}

// refusingDiscord is a computer's Discord client, which refuses what it's
// told while err is set, and tells the test each call.
type refusingDiscord struct {
	mu    sync.Mutex
	calls []string
	err   error
}

func (f *refusingDiscord) SetActivity(context.Context, discord.Activity) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "set")
	return f.err
}

func (f *refusingDiscord) Clear(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "clear")
	return f.err
}

func (f *refusingDiscord) Close() error { return nil }

// TestPresenceClearsAfterARefusal clears a computer's status once nothing
// plays after Discord refused the track that followed, which left the one
// before it up: a report of nothing playing matched the state a failure
// left, and nothing went (#1151).
func TestPresenceClearsAfterARefusal(t *testing.T) {
	wasPhone := onPhone
	t.Cleanup(func() { onPhone = wasPhone })
	onPhone = false
	f := &refusingDiscord{}
	was := newPresenceClient
	newPresenceClient = func(string) presenceClient { return f }
	t.Cleanup(func() { newPresenceClient = was })
	a, b := statusYouTube, statusYouTube
	b.ID += "-b"
	p := &presence{}
	p.update(phoneDesktop(nil), NowPlaying{Track: &a, Playing: true})
	waitPresence(t, p)
	f.mu.Lock()
	f.err = errors.New("Discord refused the activity")
	f.mu.Unlock()
	p.update(phoneDesktop(nil), NowPlaying{Track: &b, Playing: true})
	waitPresence(t, p)
	f.mu.Lock()
	f.err = nil
	f.mu.Unlock()
	p.update(phoneDesktop(nil), NowPlaying{})
	waitPresence(t, p)
	f.mu.Lock()
	defer f.mu.Unlock()
	if !reflect.DeepEqual(f.calls, []string{"set", "set", "clear"}) {
		t.Errorf("a computer's Discord was called %q", f.calls)
	}
}

// TestPhonePresenceWokeKeptPaused tells Discord a status kept while paused
// as MixMusic comes back to the foreground, where the module said it had
// no window, though the player sends no report while paused (#1151).
func TestPhonePresenceWokeKeptPaused(t *testing.T) {
	f := &fakePhoneDiscord{err: discordphone.ErrNoWindow}
	onPhoneWithDiscord(t, f)
	track := statusYouTube
	p := &presence{}
	kept := phoneDesktop(func(d *settings.Desktop) { d.DiscordKeepWhilePaused = true })
	p.update(kept, NowPlaying{Track: &track, PositionMs: 60_000})
	waitPresence(t, p)
	f.mu.Lock()
	f.err = nil
	f.mu.Unlock()
	p.woke()
	f.waitCalls(t, "set", "set")
	waitPresence(t, p)
	if a := f.shown[1]; a.Details != "Let It Happen" {
		t.Errorf("back in the foreground, the module shows %+v", a)
	}
}

// TestPhonePresenceSlowAfterItsTurn is quiet when the module doesn't answer
// within what the wait for its turn, behind a closing client, left of the
// call's time, as when the application's ID changes while a status shows:
// the next report tries again (#1151).
func TestPhonePresenceSlowAfterItsTurn(t *testing.T) {
	f := &fakePhoneDiscord{}
	onPhoneWithDiscord(t, f)
	act := discord.Activity{Type: discord.Listening, Details: "Let It Happen"}
	first := newPhonePresence(phoneDiscordApp)
	if err := first.SetActivity(context.Background(), act); err != nil {
		t.Fatal(err)
	}
	release := heldGate(t, &f.closeGate, &f.mu)
	first.Close()
	f.mu.Lock()
	f.setWaits = true
	f.mu.Unlock()
	next := newPhonePresence(phoneDiscordApp)
	t.Cleanup(func() { next.Close() })
	// The close's turn ends once the Set took the turn after it, so that
	// the Set waits for it, however slow the machine.
	phoneTurns.mu.Lock()
	closing := phoneTurns.last
	phoneTurns.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	set := make(chan error, 1)
	go func() { set <- next.SetActivity(ctx, act) }()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		phoneTurns.mu.Lock()
		taken := phoneTurns.last != closing
		phoneTurns.mu.Unlock()
		if taken {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the Set never took its turn")
		}
	}
	release()
	if err := <-set; !errors.Is(err, discord.ErrNotRunning) {
		t.Errorf("a module that didn't answer after the wait for its turn returned %v", err)
	}
	if PhoneDiscordMissing() {
		t.Error("a module slow after the wait for its turn tells the Discord app is missing")
	}
	f.waitCalls(t, "set", "close", "set")
}

// TestPhoneDiscordMissingEndsWithItsClient ends the Settings' note once the
// client it was of closes, as the application's ID changes or the status
// is turned off: the next client tries afresh (#1151).
func TestPhoneDiscordMissingEndsWithItsClient(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(d *settings.Desktop)
	}{
		{"another application", func(d *settings.Desktop) { d.DiscordAppID = "234567890123456789" }},
		{"turned off", func(d *settings.Desktop) { d.DiscordPresence = false }},
	} {
		f := &fakePhoneDiscord{err: discordphone.ErrNoDiscord}
		onPhoneWithDiscord(t, f)
		track := statusYouTube
		p := &presence{}
		p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true})
		waitPresence(t, p)
		if !PhoneDiscordMissing() {
			t.Fatalf("%s: the module said the Discord app is missing, and the note doesn't", c.name)
		}
		// Nothing to show yet, so that only the close can end the note.
		p.update(phoneDesktop(c.change), NowPlaying{})
		waitPresence(t, p)
		if PhoneDiscordMissing() {
			t.Errorf("%s: the note of the closed client stays", c.name)
		}
		p.update(phoneDesktop(func(d *settings.Desktop) { d.DiscordPresence = false }), NowPlaying{})
	}
}

// TestPhoneDiscordMissingAfterItsClient keeps the note off once its client
// closed, though a Set in flight then says the Discord app is missing, as
// when the application's ID is corrected while a status goes (#1151).
func TestPhoneDiscordMissingAfterItsClient(t *testing.T) {
	f := &fakePhoneDiscord{err: discordphone.ErrNoDiscord}
	onPhoneWithDiscord(t, f)
	release := heldGate(t, &f.setGate, &f.mu)
	act := discord.Activity{Type: discord.Listening, Details: "Let It Happen"}
	c := newPhonePresence(phoneDiscordApp)
	set := make(chan error, 1)
	go func() { set <- c.SetActivity(context.Background(), act) }()
	f.waitCalls(t, "set")
	c.Close()
	release()
	<-set
	f.waitCalls(t, "set", "close")
	if PhoneDiscordMissing() {
		t.Error("a Set in flight as its client closed brought the note back")
	}
}

// TestPhonePresenceSlowTriesAgain calls the module again at the next
// report after a call ran out of its time without waiting for its place or
// its turn, as a first Set that loads the SDK and wakes the Discord app
// may: it isn't refused, and isn't left alone a minute (#1151).
func TestPhonePresenceSlowTriesAgain(t *testing.T) {
	f := &fakePhoneDiscord{setWaits: true}
	onPhoneWithDiscord(t, f)
	act := discord.Activity{Type: discord.Listening, Details: "Let It Happen"}
	c := newPhonePresence(phoneDiscordApp)
	t.Cleanup(func() { c.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := c.SetActivity(ctx, act); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a call out of its time returned %v", err)
	}
	f.mu.Lock()
	f.setWaits = false
	f.mu.Unlock()
	if err := c.SetActivity(context.Background(), act); err != nil {
		t.Errorf("the next call returned %v", err)
	}
	if got := f.got(); !reflect.DeepEqual(got, []string{"set", "set"}) {
		t.Errorf("the module was called %q", got)
	}
}

// TestPhonePresenceRefusedWaits leaves the module alone a minute after it
// refused a status otherwise than for the Discord app, as the SDK refuses
// one it finds wrong, where every report sent it again, and tells it once;
// the Settings don't say the Discord app is missing (#1151).
func TestPhonePresenceRefusedWaits(t *testing.T) {
	f := &fakePhoneDiscord{err: errors.New("the SDK refused the status")}
	onPhoneWithDiscord(t, f)
	now := time.Now()
	phoneNow = func() time.Time { return now }
	track := statusYouTube
	p := &presence{}
	for i := range 5 {
		p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true, PositionMs: 60_000 + 1000*i})
		waitPresence(t, p)
	}
	p.mu.Lock()
	warned := p.warned
	p.mu.Unlock()
	if got := f.got(); !reflect.DeepEqual(got, []string{"set"}) || !warned || PhoneDiscordMissing() {
		t.Errorf("five reports of a refused status called the module %q, warned %v, and tell the Discord app missing %v", got, warned, PhoneDiscordMissing())
	}
	now = now.Add(phoneDiscordRetry)
	p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true, PositionMs: 70_000})
	waitPresence(t, p)
	if got := f.got(); !reflect.DeepEqual(got, []string{"set", "set"}) {
		t.Errorf("a minute later, the module was called %q", got)
	}
}

// TestPhonePresenceSpaced spaces the module's updates as Discord's older
// Game SDK allowed: a burst of phoneBurst goes at once, the next waits for
// its place, and one whose deadline comes first is quiet, for the next
// report to try again, without reaching the module (#1151).
func TestPhonePresenceSpaced(t *testing.T) {
	f := &fakePhoneDiscord{}
	onPhoneWithDiscord(t, f)
	phoneEvery = 200 * time.Millisecond
	act := discord.Activity{Type: discord.Listening, Details: "Let It Happen"}
	c := newPhonePresence(phoneDiscordApp)
	t.Cleanup(func() { c.Close() })
	start := time.Now()
	for range phoneBurst {
		if err := c.SetActivity(context.Background(), act); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(start); d >= phoneEvery {
		t.Errorf("a burst of %d updates took %v", phoneBurst, d)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	err := c.Clear(ctx)
	cancel()
	if !errors.Is(err, discord.ErrNotRunning) {
		t.Errorf("past the burst, an update whose deadline came first returned %v", err)
	}
	if got := len(f.got()); got != phoneBurst {
		t.Errorf("the module was called %q", f.got())
	}
	start = time.Now()
	if err := c.SetActivity(context.Background(), act); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d < phoneEvery/2 {
		t.Errorf("past the burst, an update waited %v", d)
	}
	f.waitCalls(t, "set", "set", "set", "set", "set", "set")
}

// TestPhonePresenceMakeFails leaves the module alone a minute after it
// couldn't make its Presence, which counts as built, and tells it once:
// five reports make it once, and a minute later it is made again (#1151).
func TestPhonePresenceMakeFails(t *testing.T) {
	onPhoneWithDiscord(t, &fakePhoneDiscord{})
	var made atomic.Int32
	newPhoneDiscord = func() (discordphone.Presence, error) {
		made.Add(1)
		return nil, errors.New("the SDK's library didn't load")
	}
	now := time.Now()
	phoneNow = func() time.Time { return now }
	track := statusYouTube
	p := &presence{}
	report := func(i int) {
		p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true, PositionMs: 60_000 + 1000*i})
		waitPresence(t, p)
	}
	for i := range 5 {
		report(i)
	}
	if got := made.Load(); got != 1 {
		t.Errorf("five reports made the Presence %d times", got)
	}
	now = now.Add(phoneDiscordRetry)
	report(5)
	if got := made.Load(); got != 2 {
		t.Errorf("a minute later, the Presence was made %d times in all", got)
	}
}

// TestPhonePresenceWakes calls the module at once as MixMusic comes back to
// the foreground, where it would have waited a while after the Discord app
// was missing: it may have been installed meanwhile (#1151).
func TestPhonePresenceWakes(t *testing.T) {
	f := &fakePhoneDiscord{err: discordphone.ErrNoDiscord}
	onPhoneWithDiscord(t, f)
	now := time.Now()
	phoneNow = func() time.Time { return now }
	track := statusYouTube
	p := &presence{}
	report := func(i int) {
		p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true, PositionMs: 60_000 + 1000*i})
		waitPresence(t, p)
	}
	report(0)
	report(1)
	f.mu.Lock()
	f.err = nil
	f.mu.Unlock()
	report(2)
	if got := f.got(); !reflect.DeepEqual(got, []string{"set"}) {
		t.Fatalf("within the wait, the module was called %q", got)
	}
	p.woke()
	f.waitCalls(t, "set", "set")
	waitPresence(t, p)
}

// TestPhoneDiscordProbe counts a module that fails to make its Presence
// otherwise than as unsupported as there, which each call makes again, and
// closes the Presence the probe made (#1151).
func TestPhoneDiscordProbe(t *testing.T) {
	f := &fakePhoneDiscord{}
	was := newPhoneDiscord
	t.Cleanup(func() { newPhoneDiscord = was })
	for _, c := range []struct {
		err  error
		want bool
	}{
		{errors.ErrUnsupported, false},
		{errors.New("the SDK's library didn't load"), true},
		{nil, true},
	} {
		newPhoneDiscord = func() (discordphone.Presence, error) {
			if c.err != nil {
				return nil, c.err
			}
			return f, nil
		}
		if got := probePhoneDiscord(); got != c.want {
			t.Errorf("with %v, the probe says %v", c.err, got)
		}
	}
	if got := f.got(); !reflect.DeepEqual(got, []string{"close"}) {
		t.Errorf("the probe called the module %q", got)
	}
}

// TestTVTellsDiscordNothing makes no client in the TV build, as the app's
// options say it, which has no Discord app, module or not (#1151).
func TestTVTellsDiscordNothing(t *testing.T) {
	f := &fakePhoneDiscord{}
	onPhoneWithDiscord(t, f)
	a := newQuietApp(t, func(o *Options) { o.TVApp = true })
	track := statusYouTube
	a.presence.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true})
	waitPresence(t, &a.presence)
	a.presence.mu.Lock()
	client := a.presence.client
	a.presence.mu.Unlock()
	if client != nil || len(f.got()) != 0 {
		t.Errorf("a TV made a client and called the module %q", f.got())
	}
}

// TestPhoneDiscordNotices shows the notices of Discord's Social SDK among
// the licenses, read once from the module, on a phone whose build has it,
// and nowhere else; the licenses never wait for the module, which reads them
// beside them and tells the windows once it has (#1151).
func TestPhoneDiscordNotices(t *testing.T) {
	was := phoneDiscordNotices
	t.Cleanup(func() { phoneDiscordNotices = was })
	const text = "Discord's notices, and those of what the SDK includes"
	shown := func() bool {
		for _, n := range (&System{}).Notices() {
			if n.Name == DiscordSDKNotice {
				return n.Text == text
			}
		}
		return false
	}
	for _, c := range []struct {
		phone, module bool
	}{{false, true}, {true, false}, {true, true}} {
		f := &fakePhoneDiscord{notices: text}
		onPhoneWithDiscord(t, f)
		onPhone = c.phone
		if !c.module {
			onPhoneWithDiscord(t, nil)
		}
		// read ends before the test goes on, which sets what it reads.
		read := make(chan struct{})
		phoneDiscordNotices = readLater(func() string {
			defer close(read)
			return readPhoneDiscordNotices()
		})
		var told atomic.Int32
		stop := (&App{}).Watch(func() { told.Add(1) })
		release := heldGate(t, &f.noticesGate, &f.mu)
		first := make(chan bool, 1)
		go func() { first <- shown() }()
		select {
		case got := <-first:
			if got {
				t.Error("the licenses show the SDK's notices before the module read them")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the licenses waited for the module's notices")
		}
		release()
		<-read
		want := c.phone && c.module
		for deadline := time.Now().Add(5 * time.Second); want && told.Load() == 0 && time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		}
		if got := shown(); got != want {
			t.Errorf("on a phone %v with the module %v, the licenses show the SDK's notices %v", c.phone, c.module, got)
		}
		if got := told.Load(); got != map[bool]int32{false: 0, true: 1}[want] {
			t.Errorf("on a phone %v with the module %v, the windows were told %d times", c.phone, c.module, got)
		}
		if want := []string{"notices", "close"}; c.phone && c.module && !reflect.DeepEqual(f.got(), want) {
			t.Errorf("reading the notices twice called the module %q, not %q", f.got(), want)
		}
		stop()
	}
}

// TestPhoneActivity gives the Social SDK what a computer's Discord gets,
// fitted as SetActivity fits it, and named MixMusic when it has no name of
// its own, as the SDK says "Game" otherwise (#1151).
func TestPhoneActivity(t *testing.T) {
	for _, c := range []struct{ phone, computer int }{
		{int(discordphone.Playing), int(discord.Playing)}, {int(discordphone.Listening), int(discord.Listening)},
		{int(discordphone.Watching), int(discord.Watching)}, {int(discordphone.Competing), int(discord.Competing)},
		{int(discordphone.ShowName), int(discord.ShowName)}, {int(discordphone.ShowState), int(discord.ShowState)},
		{int(discordphone.ShowDetails), int(discord.ShowDetails)},
	} {
		if c.phone != c.computer {
			t.Errorf("a phone's value %d is a computer's %d", c.phone, c.computer)
		}
	}
	start := time.UnixMilli(1_700_000_000_000)
	a := discord.Activity{
		Type: discord.Competing, Details: "X", State: "Tame Impala", StatusDisplay: discord.ShowState,
		Start: start, End: start.Add(time.Minute),
		LargeImage: "https://example.com/a.jpg", LargeText: "Currents", SmallImage: "https://example.com/b.png", SmallText: "Spotify",
		Buttons: []discord.Button{{Label: "Listen", URL: "https://a.example/"}, {Label: "Open", URL: "file:///a.mp3"}},
	}
	want := discordphone.Activity{
		Type: discordphone.Competing, Name: "MixMusic", Details: "X ", State: "Tame Impala", StatusDisplay: discordphone.ShowState,
		Start: 1_700_000_000_000, End: 1_700_000_060_000,
		LargeImage: "https://example.com/a.jpg", LargeText: "Currents", SmallImage: "https://example.com/b.png", SmallText: "Spotify",
		Buttons: []discordphone.Button{{Label: "Listen", URL: "https://a.example/"}},
	}
	if got := phoneActivity(a); !reflect.DeepEqual(got, want) {
		t.Errorf("phoneActivity() = %+v\nwant %+v", got, want)
	}
	a.Name = "Let It Happen"
	if got := phoneActivity(a).Name; got != "Let It Happen" {
		t.Errorf("a status named by the user is named %q on a phone", got)
	}
	if got := phoneActivity(discord.Activity{Type: discord.Listening}); got.Start != 0 || got.End != 0 || got.Buttons != nil {
		t.Errorf("a status without times or buttons gives the SDK %+v", got)
	}
}

// TestPhoneFileWords names a file on a phone or a tablet as on "my
// device", not "my computer", in {service} and the file's badge, which
// others read on the user's profile (#1151).
func TestPhoneFileWords(t *testing.T) {
	wasPhone := onPhone
	t.Cleanup(func() { onPhone = wasPhone })
	d := desktop(func(d *settings.Desktop) { d.DiscordServiceBadge, d.DiscordSecondLine = true, "{artist} on {service}" })
	for _, c := range []struct {
		phone        bool
		place, badge string
	}{
		{false, "Me on my computer", "A file on my computer"},
		{true, "Me on my device", "A file on my device"},
	} {
		onPhone = c.phone
		if got := ExpandDiscordLine("{service}", statusFile); got != c.place[len("Me on "):] {
			t.Errorf("on a phone %v, {service} of a file is %q", c.phone, got)
		}
		a := DiscordActivityWith(d, NowPlaying{Track: &statusFile, Playing: true, PositionMs: 60_000}, statusNow, DiscordExtras{})
		if a == nil || a.State != c.place || a.LargeText != c.badge {
			t.Errorf("on a phone %v, a file shows %+v", c.phone, a)
		}
	}
}

// fakePhoneAccount is discordphone's Account on an iPhone or an iPad: the
// build's application, the account linked, and what Link and Unlink do.
type fakePhoneAccount struct {
	mu     sync.Mutex
	app    string
	name   string
	linkTo string // the account Link links
	err    error  // what Link and Unlink return
	calls  []string
	// linkWaits has Link wait for its context's end, and link linkTo all
	// the same, as the module may as Go gives up on the call.
	linkWaits bool
}

func (f *fakePhoneAccount) App() (string, error) { return f.app, nil }

func (f *fakePhoneAccount) Linked() (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "linked")
	return f.name, nil
}

func (f *fakePhoneAccount) Link(ctx context.Context) (string, error) {
	f.mu.Lock()
	waits := f.linkWaits
	f.mu.Unlock()
	if waits {
		<-ctx.Done()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "link")
	if waits {
		f.name = f.linkTo
		return "", ctx.Err()
	}
	if f.err != nil {
		return "", f.err
	}
	f.name = f.linkTo
	return f.name, nil
}

func (f *fakePhoneAccount) Unlink(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "unlink")
	if f.err != nil {
		return f.err
	}
	f.name = ""
	return nil
}

func (f *fakePhoneAccount) Close() error { return nil }

// onIPhoneWithDiscord has the test run on an iPhone whose build has
// discordphone's module, as f and a, whose status shows for a linked
// account alone, as a's application (#1151). The account's name is read
// afresh.
func onIPhoneWithDiscord(t *testing.T, f *fakePhoneDiscord, a *fakePhoneAccount) {
	t.Helper()
	onPhoneWithDiscord(t, f)
	newPhoneAccount = func() (discordphone.Account, error) { return a, nil }
	phoneLinks = sync.OnceValue(probePhoneLinks)
	forgetPhoneAccount()
	t.Cleanup(forgetPhoneAccount)
}

// forgetPhoneAccount has the next PhoneDiscordAccount read the account
// afresh.
func forgetPhoneAccount() {
	phoneAccount.mu.Lock()
	defer phoneAccount.mu.Unlock()
	phoneAccount.asked, phoneAccount.read, phoneAccount.name = false, false, ""
	phoneAccount.gen++
}

// waitPhoneAccount waits for PhoneDiscordAccount to have read name.
func waitPhoneAccount(t *testing.T, name string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if got, read := PhoneDiscordAccount(); read && got == name {
			return
		}
		if time.Now().After(deadline) {
			got, read := PhoneDiscordAccount()
			t.Fatalf("the linked account is %q, read %v, not %q", got, read, name)
		}
	}
}

// TestPhoneDiscordLinks shows an iPhone's or an iPad's Discord rows, with
// the rows that link an account, only where its build has an application,
// which it takes as it's built, and Android's without them (#1151).
func TestPhoneDiscordLinks(t *testing.T) {
	onIPhoneWithDiscord(t, &fakePhoneDiscord{}, &fakePhoneAccount{})
	if PhoneDiscord() || PhoneDiscordLinks() {
		t.Error("an iPhone's build without a Discord application shows Discord rows")
	}
	onIPhoneWithDiscord(t, &fakePhoneDiscord{}, &fakePhoneAccount{app: "234567890123456789"})
	if !PhoneDiscord() || !PhoneDiscordLinks() {
		t.Error("an iPhone's build with a Discord application shows no rows that link an account")
	}
	onPhoneWithDiscord(t, &fakePhoneDiscord{})
	if !PhoneDiscord() || PhoneDiscordLinks() {
		t.Errorf("Android shows its Discord rows %v, and rows that link an account %v", PhoneDiscord(), PhoneDiscordLinks())
	}
	onIPhoneWithDiscord(t, nil, &fakePhoneAccount{app: "234567890123456789"})
	if PhoneDiscord() || PhoneDiscordLinks() {
		t.Error("an iPhone's build without discordphone's Presence shows Discord rows")
	}
}

// TestPhonePresenceBuildApp shows an iPhone's status as the application
// its build links accounts to, whatever the application's ID in the
// settings, which its URL scheme couldn't follow (#1151).
func TestPhonePresenceBuildApp(t *testing.T) {
	const built = "234567890123456789"
	f := &fakePhoneDiscord{}
	onIPhoneWithDiscord(t, f, &fakePhoneAccount{app: built, name: "ada"})
	track := statusYouTube
	p := &presence{}
	p.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true, PositionMs: 60_000})
	waitPresence(t, p)
	f.mu.Lock()
	defer f.mu.Unlock()
	if !reflect.DeepEqual(f.calls, []string{"set"}) || f.apps[0] != built {
		t.Errorf("the module was called %q, as %q", f.calls, f.apps)
	}
}

// TestPhonePresenceNotLinked leaves the module alone while no account is
// linked on an iPhone, as it said, and forgets the name it knew: the
// status shows at once once one is linked (#1151).
func TestPhonePresenceNotLinked(t *testing.T) {
	f := &fakePhoneDiscord{err: discordphone.ErrNotLinked}
	a := &fakePhoneAccount{app: "234567890123456789", name: "ada", linkTo: "ada"}
	onIPhoneWithDiscord(t, f, a)
	waitPhoneAccount(t, "ada")
	now := time.Now()
	phoneNow = func() time.Time { return now }
	track := statusYouTube
	app := &App{}
	report := func(i int) {
		app.presence.update(phoneDesktop(nil), NowPlaying{Track: &track, Playing: true, PositionMs: 60_000 + 1000*i})
		waitPresence(t, &app.presence)
	}
	for i := range 3 {
		report(i)
	}
	app.presence.mu.Lock()
	warned := app.presence.warned
	app.presence.mu.Unlock()
	if got := f.got(); !reflect.DeepEqual(got, []string{"set"}) || warned || PhoneDiscordMissing() {
		t.Errorf("not linked, three reports called the module %q, warned %v, and tell the Discord app missing %v", got, warned, PhoneDiscordMissing())
	}
	if name, read := PhoneDiscordAccount(); name != "" || !read {
		t.Errorf("not linked, the account is %q, read %v", name, read)
	}

	f.mu.Lock()
	f.err = nil
	f.mu.Unlock()
	name, err := (&Accounts{a: app}).LinkDiscord(context.Background())
	if err != nil || name != "ada" {
		t.Fatalf("LinkDiscord() = %q, %v", name, err)
	}
	f.waitCalls(t, "set", "set")
	waitPresence(t, &app.presence)
	if got, read := PhoneDiscordAccount(); got != "ada" || !read {
		t.Errorf("linked, the account is %q, read %v", got, read)
	}
}

// TestLinkDiscord keeps the name of the account linked, tells a page the
// user closed apart, and words a link Discord refused with Discord's words
// (#1151).
func TestLinkDiscord(t *testing.T) {
	a := &fakePhoneAccount{app: "234567890123456789", linkTo: "ada"}
	onIPhoneWithDiscord(t, &fakePhoneDiscord{}, a)
	waitPhoneAccount(t, "")
	s := &Accounts{a: &App{}}

	a.err = discordphone.ErrCanceled
	if _, err := s.LinkDiscord(context.Background()); !errors.Is(err, ErrDiscordLinkCanceled) {
		t.Errorf("a closed page links with %v", err)
	}
	a.err = errors.New(`{"error": "invalid_client"}`)
	_, err := s.LinkDiscord(context.Background())
	if err == nil || ErrorWords(err) != `Discord didn't link your account: {"error": "invalid_client"}` {
		t.Errorf("a link Discord refused says %q", ErrorWords(err))
	}
	if name, _ := PhoneDiscordAccount(); name != "" {
		t.Errorf("after failures, the account is %q", name)
	}

	a.err = nil
	if name, err := s.LinkDiscord(context.Background()); err != nil || name != "ada" {
		t.Fatalf("LinkDiscord() = %q, %v", name, err)
	}
	if name, read := PhoneDiscordAccount(); name != "ada" || !read {
		t.Errorf("linked, the account is %q, read %v", name, read)
	}
	if err := s.UnlinkDiscord(context.Background()); err != nil {
		t.Fatal(err)
	}
	if name, read := PhoneDiscordAccount(); name != "" || !read {
		t.Errorf("unlinked, the account is %q, read %v", name, read)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !reflect.DeepEqual(a.calls, []string{"linked", "link", "link", "link", "unlink"}) {
		t.Errorf("the module was called %q", a.calls)
	}
}

// TestPhoneAccountReadLate keeps the account a link named over a read of
// the Keychain that started before it and ends after: the read is stale
// (#1151).
func TestPhoneAccountReadLate(t *testing.T) {
	onIPhoneWithDiscord(t, &fakePhoneDiscord{}, &fakePhoneAccount{app: "234567890123456789"})
	phoneAccount.mu.Lock()
	phoneAccount.asked = true // no read of its own
	gen := phoneAccount.gen
	phoneAccount.mu.Unlock()
	setPhoneAccount("ada")
	keepPhoneAccount("", gen)
	if name, read := PhoneDiscordAccount(); name != "ada" || !read {
		t.Errorf("a late read left the account %q, read %v", name, read)
	}
	phoneAccount.mu.Lock()
	gen = phoneAccount.gen
	phoneAccount.mu.Unlock()
	keepPhoneAccount("", gen)
	if name, _ := PhoneDiscordAccount(); name != "" {
		t.Errorf("a read after the link left the account %q", name)
	}
}

// TestPhoneDiscordNoticesWithoutApp lists the SDK's notices on an iPhone
// whose build has the SDK but no Discord application, whose Discord rows
// stay hidden: the SDK ships in it all the same (#1151).
func TestPhoneDiscordNoticesWithoutApp(t *testing.T) {
	const text = "Discord's notices"
	onIPhoneWithDiscord(t, &fakePhoneDiscord{notices: text}, &fakePhoneAccount{})
	if PhoneDiscord() {
		t.Fatal("an iPhone's build without a Discord application shows Discord rows")
	}
	if n := phoneNotices(); len(n) != 1 || n[0].Name != DiscordSDKNotice || n[0].Text != text {
		t.Errorf("the licenses list %+v", n)
	}
}

// TestPhoneNotLinkedAfterLink keeps the name of an account linked while a
// Set was in flight, which then says none is: it spoke of the account
// before, and leaves the module free for the next report, which a link
// wakes presence for (#1151).
func TestPhoneNotLinkedAfterLink(t *testing.T) {
	f := &fakePhoneDiscord{err: discordphone.ErrNotLinked}
	onIPhoneWithDiscord(t, f, &fakePhoneAccount{app: "234567890123456789"})
	waitPhoneAccount(t, "")
	release := heldGate(t, &f.setGate, &f.mu)
	c := newPhonePresence("234567890123456789")
	t.Cleanup(func() { c.Close() })
	done := make(chan error, 1)
	go func() {
		done <- c.SetActivity(context.Background(), discord.Activity{Type: discord.Listening, Details: "Let It Happen"})
	}()
	f.waitCalls(t, "set")
	setPhoneAccount("ada")
	release()
	if err := <-done; !errors.Is(err, discord.ErrNotRunning) {
		t.Fatalf("SetActivity() = %v", err)
	}
	if name, _ := PhoneDiscordAccount(); name != "ada" {
		t.Errorf("a Set from before the link left the account %q", name)
	}
	f.mu.Lock()
	f.err = nil
	f.mu.Unlock()
	if err := c.SetActivity(context.Background(), discord.Activity{Type: discord.Listening, Details: "Let It Happen"}); err != nil {
		t.Errorf("the next Set = %v", err)
	}
	f.waitCalls(t, "set", "set")
}

// TestLinkDiscordGivenUp returns the context's error as it is once the
// link was cancelled or given up on, and reads the account again beside
// the caller, as the module may have linked it all the same (#1151).
func TestLinkDiscordGivenUp(t *testing.T) {
	a := &fakePhoneAccount{app: "234567890123456789", linkTo: "ada", linkWaits: true}
	onIPhoneWithDiscord(t, &fakePhoneDiscord{}, a)
	waitPhoneAccount(t, "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (&Accounts{a: &App{}}).LinkDiscord(ctx); err != context.Canceled {
		t.Fatalf("a cancelled link returned %#v", err)
	}
	waitPhoneAccount(t, "ada")
}
