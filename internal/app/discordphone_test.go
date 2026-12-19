package app

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/discord"
	"github.com/fzn0x/mixmusic/internal/discordphone"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// phoneDiscordApp is the user's own Discord application in the phones' tests,
// which show the same status whatever application the build has (#1151).
const phoneDiscordApp = "123456789012345678"

// fakePhoneDiscord is discordphone's Presence, which tells the test each
// call: "set" with the application and the activity, "clear" and "close".
type fakePhoneDiscord struct {
	mu    sync.Mutex
	calls []string
	shown []discordphone.Activity
	apps  []string
	err   error // what Set and Clear return
}

func (f *fakePhoneDiscord) Set(_ context.Context, appID string, a discordphone.Activity) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls, f.shown, f.apps = append(f.calls, "set"), append(f.shown, a), append(f.apps, appID)
	return f.err
}

func (f *fakePhoneDiscord) Clear(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "clear")
	return f.err
}

func (f *fakePhoneDiscord) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "close")
	return nil
}

// got returns the calls so far.
func (f *fakePhoneDiscord) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

// onPhoneWithDiscord has the test run on a phone whose build has discordphone's
// module, as f, when f isn't nil, or none.
func onPhoneWithDiscord(t *testing.T, f *fakePhoneDiscord) {
	t.Helper()
	wasPhone, wasNew, wasBuilt := onPhone, newPhoneDiscord, phoneDiscordBuilt
	t.Cleanup(func() { onPhone, newPhoneDiscord, phoneDiscordBuilt = wasPhone, wasNew, wasBuilt })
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
// build has no discordphone module, as every build has until Android's
// implementation lands (#1151): presence makes no client, and PhoneDiscord,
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
