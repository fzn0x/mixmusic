package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/recognize"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestIdentifyCommand: Identify a song… is in the palette, on Mod+Shift+I,
// and in the search box; without a key, its sheet says what a take sends
// and leads to the settings.
func TestIdentifyCommand(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	var cmd *command
	for _, c := range s.commands() {
		if c.id == "identify.song" {
			cmd = &c
		}
	}
	if cmd == nil || cmd.title != "Identify a song…" || cmd.shortcut != "Mod+Shift+I" {
		t.Fatalf("the command is %+v", cmd)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Identify a song…"); !ok {
		t.Error("no button in the search box")
	}
	cmd.run()
	tt.Frame()
	got := strings.Join(tt.Texts(), " ")
	for _, want := range []string{"Identify a song", "Song recognition sends the sound of a take to AudD or ACRCloud", "settings"} {
		if !strings.Contains(got, want) {
			t.Errorf("the sheet lacks %q: %q", want, got)
		}
	}
	click(t, s, tt, "settings")
	if s.identifyOpen().Peek() || s.router.Path() != "/settings/playback" {
		t.Errorf("the sheet is open: %v, at %s", s.identifyOpen().Peek(), s.router.Path())
	}
}

// TestIdentifySettings: Settings › Playback has Identify a song after the
// sleep timer, with Keep a history on and Play a song once it's named
// off; a key saved shows its last characters, which Remove forgets.
func TestIdentifySettings(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 6000)
	show(s, tt, "/settings/playback")
	sleep, _ := tt.Find("Let the track finish")
	group, ok := tt.Find("Keep a history")
	if !ok || group.Y <= sleep.Y {
		t.Fatalf("the group is at %v, the sleep timer's at %v: %q", group, sleep, tt.Texts())
	}
	for name, want := range map[string]bool{"Keep a history": true, "Play a song once it's named": false} {
		if sw, ok := tt.AccessByRole(ui.RoleSwitch, name); !ok || sw.Checked != want {
			t.Errorf("%s: %+v", name, sw)
		}
	}
	got := strings.Join(tt.Texts(), " ")
	for _, want := range []string{"AudD's first 300 requests are free", "dashboard.audd.io", "API token"} {
		if !strings.Contains(got, want) {
			t.Errorf("the form lacks %q", want)
		}
	}
	s.identifyDraft(identifyTokenKey).text.Set(" abc-1234 ")
	click(t, s, tt, "save key")
	if got := s.a.IdentifyKeyStatus(); got != (app.IdentifyKeyStatus{Service: app.IdentifyAudD, Hint: "1234"}) {
		t.Fatalf("kept %+v", got)
	}
	tt.Frame()
	if !tt.HasText("Your key, ending in 1234, is kept " + secretWhere() + ". Takes send their sound to AudD.") {
		t.Errorf("no word of the key kept: %q", tt.Texts())
	}
	if s.identifyDraft(identifyTokenKey).text.Peek() != "" {
		t.Error("the token stayed in its field")
	}
	click(t, s, tt, "remove")
	if got := s.a.IdentifyKeyStatus(); got.Service != "" {
		t.Errorf("kept %+v once removed", got)
	}
	// ACRCloud's host is checked.
	s.identifyDraft(identifyServiceAt).text.Set(app.IdentifyACRCloud)
	s.identifyDraft(identifyHostKey).text.Set("example.com")
	s.identifyDraft(identifyAccessKey).text.Set("k")
	s.identifyDraft(identifySecretKey).text.Set("secret")
	tt.Frame()
	click(t, s, tt, "save key")
	if got := s.a.IdentifyKeyStatus(); got.Service != "" {
		t.Errorf("kept %+v of a host off ACRCloud's", got)
	}
}

// TestIdentifyStepSpacing: how to get a key and the link to where stand
// together, as far from the rows around them as rows are from each other,
// for both services.
func TestIdentifyStepSpacing(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 6000)
	show(s, tt, "/settings/playback")
	for _, x := range []struct{ service, step, link, next string }{
		{app.IdentifyAudD, locales.IdentifySettingsAudDSteps(), "dashboard.audd.io", locales.IdentifySettingsToken()},
		{app.IdentifyACRCloud, locales.IdentifySettingsACRSteps(), "console.acrcloud.com", locales.IdentifySettingsHost()},
	} {
		s.identifyDraft(identifyServiceAt).text.Set(x.service)
		tt.Frame()
		var at [4]ui.Rect
		for i, text := range []string{locales.IdentifySettingsService(), x.step, x.link, x.next} {
			r, ok := tt.Find(text)
			if !ok {
				t.Fatalf("%s: no %q: %q", x.service, text, tt.Texts())
			}
			at[i] = r
		}
		// The padding of a row, 14, at each side of the line between two.
		for i, want := range []struct{ least, most float32 }{{28, 60}, {4, 8}, {28, 60}} {
			if gap := at[i+1].Y - (at[i].Y + at[i].H); gap < want.least || gap > want.most {
				t.Errorf("%s: %v apart, want %v to %v: %v, then %v", x.service, gap, want.least, want.most, at[i], at[i+1])
			}
		}
	}
}

// identifiedSongs writes songs named into the folder of an app, before it
// opens.
func identifiedSongs(songs []app.Identified) func(o *app.Options) {
	return func(o *app.Options) {
		data, _ := json.Marshal(songs)
		os.WriteFile(filepath.Join(o.DataDir, "identified.json"), data, 0o644)
	}
}

// TestIdentifiedTab lists the songs named under their days, searches them,
// opens a card, and clears them once asked.
func TestIdentifiedTab(t *testing.T) {
	now := time.Now()
	songs := []app.Identified{
		{ID: "b", Song: recognize.Song{Title: "Hello", Artist: "Adele", Album: "25", Genre: "Pop", Label: "XL Recording",
			ISRC: "GBBKS1500214", Released: "2015-10-23", Service: "ACRCloud"}, Source: settings.IdentifyComputer, At: now},
		{ID: "a", Song: recognize.Song{Title: "Warriors", Artist: "Imagine Dragons", Service: "AudD"},
			Source: settings.IdentifyFile, File: "mix.mp3", At: now.AddDate(0, -2, 0)},
	}
	s := newTestShellOf(t, identifiedSongs(songs))
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/library/identified")
	got := strings.Join(tt.Texts(), " ")
	// The Tiles layout writes the tab and the days in lower case.
	for _, want := range []string{"identified", "today", "Hello", "Adele · This computer's sound", "earlier", "Warriors", "mix.mp3"} {
		if !strings.Contains(got, want) {
			t.Errorf("the tab lacks %q: %q", want, got)
		}
	}
	s.identifyQuery().Set("dragons")
	redraw(s)
	if tt.HasText("Hello") || !tt.HasText("Warriors") {
		t.Errorf("searching dragons shows %q", tt.Texts())
	}
	s.identifyQuery().Set("")
	// The card's track, as YouTube Music would find it.
	hello := testTrack("yt:hello", "Hello", "Adele", "25", media.SourceYouTube)
	s.loads[identifiedTrackKey(songs[0])] = &loaded[media.Track]{done: true, value: hello}
	redraw(s)
	click(t, s, tt, "Hello")
	if s.identifyCard().Peek() == "" || s.identify.card.ID != "b" {
		t.Fatalf("the card is %+v", s.identify)
	}
	got = strings.Join(tt.Texts(), " ")
	for _, want := range []string{"XL Recording", "GBBKS1500214", "2015-10-23", "ACRCloud", "Pop", "play next", "add to queue"} {
		if !strings.Contains(got, want) {
			t.Errorf("the card lacks %q: %q", want, got)
		}
	}
	click(t, s, tt, "add to queue")
	s.p.Await()
	if q := s.p.State().Queue; len(q) != 1 || q[0].Track.ID != "yt:hello" {
		t.Errorf("the queue holds %+v", q)
	}
	click(t, s, tt, "close")
	click(t, s, tt, "clear identified songs")
	if !s.identifyClearing().Peek() {
		t.Fatal("Clear didn't ask")
	}
	// The question's Clear has the focus.
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Frame()
	if n := len(s.a.Identified()); n != 0 {
		t.Errorf("%d songs left", n)
	}
}

// TestOpenIdentified: a notification's page opens a song's card, or the
// sheet.
func TestOpenIdentified(t *testing.T) {
	songs := []app.Identified{{ID: "x1", Song: recognize.Song{Title: "Hello"}, At: time.Now()}}
	s := newTestShellOf(t, identifiedSongs(songs))
	if !s.openIdentified(app.IdentifiedPage("x1")) || s.identifyCard().Peek() == "" || s.identify.card.Song.Title != "Hello" {
		t.Errorf("the card is %+v", s.identify)
	}
	if !s.openIdentified(app.IdentifyPage) || !s.identifyOpen().Peek() {
		t.Error("the sheet didn't open")
	}
	if s.openIdentified("/identifying") || s.openIdentified("/library") {
		t.Error("took another page")
	}
}

func TestIdentifiedGroup(t *testing.T) {
	// A Wednesday.
	now := time.Date(2026, time.December, 16, 15, 0, 0, 0, time.Local)
	for at, want := range map[time.Time]string{
		now.Add(-time.Hour): "Today",
		time.Date(2026, time.December, 15, 23, 0, 0, 0, time.Local): "Yesterday",
		time.Date(2026, time.December, 14, 9, 0, 0, 0, time.Local):  "This week",
		time.Date(2026, time.December, 13, 9, 0, 0, 0, time.Local):  "This month",
		time.Date(2026, time.November, 30, 9, 0, 0, 0, time.Local):  "Earlier",
	} {
		if got := identifiedGroup(at, now); got != want {
			t.Errorf("%v: %q, want %q", at, got, want)
		}
	}
}
