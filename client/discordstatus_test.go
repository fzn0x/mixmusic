package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// discordSwitch turns a switch of the Discord status by its label, and
// returns the settings saved.
func discordSwitch(t *testing.T, s *shell, tt *ui.Tester, label string) {
	t.Helper()
	click(t, s, tt, label)
	drain(s)
	tt.Frame()
}

// builtApp stands for the Discord application a release's build links in,
// which the source never holds (#1151).
const builtApp = "111122223333444455"

// The tests run as the release's copies do, built with MixMusic's own
// Discord application, unless a test says otherwise.
func init() { settings.DefaultDiscordAppID = builtApp }

// builtWith has the test run as a copy built with MixMusic's own Discord
// application id, or without one for "", as the release's -X sets it.
func builtWith(t *testing.T, id string) {
	t.Helper()
	was := settings.DefaultDiscordAppID
	settings.DefaultDiscordAppID = id
	t.Cleanup(func() { settings.DefaultDiscordAppID = was })
}

// TestDiscordStatusRows chooses what the Discord status shows from
// Settings › On the desktop (#352, #682): under Discord's switch and its
// application ID, a preview of the status, its activity, its lines, its
// pictures, the time, two buttons and keeping it while paused, as a new
// install has them, which show only while Discord shows what plays. The
// preview follows each switch.
func TestDiscordStatusRows(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3200)
	show(s, tt, "/settings/desktop")
	var above float32
	for _, text := range []string{"Show what plays on Discord", "Discord application ID", "Preview", "Activity", "Listening to", "Member list shows", "First line", "Second line",
		"Large picture", "Large picture's hover text", "Small picture", "Small picture's hover text", "Time left", "Button 1", "Button 2", "Keep while paused", "Start at login"} {
		r, ok := tt.Find(text)
		if !ok || r.Y <= above {
			t.Fatalf("Settings › Desktop shows %q out of place: %q", text, tt.Texts())
		}
		above = r.Y
	}
	// Nothing plays: the preview shows a song of the sample's, as a new
	// install shows it, a minute and 12 seconds in.
	for _, text := range []string{"Listening to MixMusic", "Song title", "Artist", "1:12", "3:34", "Nothing plays: this is how a song would show."} {
		if _, ok := tt.Find(text); !ok {
			t.Errorf("the preview doesn't show %q: %q", text, tt.Texts())
		}
	}
	for _, text := range []string{"Listen on YouTube Music", "YouTube Music"} {
		if _, ok := tt.Find(text); ok {
			t.Errorf("a new install's preview shows %q", text)
		}
	}

	discordSwitch(t, s, tt, "Show the time left on Discord")
	if got := s.svc.Preferences.Get(); got.DiscordTimeLeft {
		t.Error("the switch didn't save discordTimeLeft")
	}
	if tt.HasText("1:12") || tt.HasText("3:34") {
		t.Errorf("without the time, the preview shows it: %q", tt.Texts())
	}
	discordSwitch(t, s, tt, "Show button 1 on Discord")
	if !s.svc.Preferences.Get().DiscordListenButton {
		t.Error("the switch didn't save discordListenButton")
	}
	if _, ok := tt.Find("Listen on YouTube Music"); !ok {
		t.Errorf("the preview has no button: %q", tt.Texts())
	}
	discordSwitch(t, s, tt, "Show button 2 on Discord")
	if !s.svc.Preferences.Get().DiscordButton2 {
		t.Error("the switch didn't save discordButton2")
	}
	discordSwitch(t, s, tt, "Keep the Discord status while paused")
	if !s.svc.Preferences.Get().DiscordKeepWhilePaused {
		t.Error("the switch didn't save discordKeepWhilePaused")
	}

	s.setPref(func(st *settings.Settings) { st.DiscordPresence = false })
	s.save()
	tt.Frame()
	for _, text := range []string{"Preview", "Listening to", "First line", "Large picture", "Button 1", "Keep while paused"} {
		if _, ok := tt.Find(text); ok {
			t.Errorf("with Discord off, the settings show %q", text)
		}
	}
}

// discordPicked chooses option of the select of label, and saves.
func discordPicked(t *testing.T, s *shell, tt *ui.Tester, label, option string) {
	t.Helper()
	pop, ok := tt.AccessByRole(ui.RolePopUpButton, label)
	if !ok {
		t.Fatalf("no select %q: %q", label, tt.Texts())
	}
	tt.ClickAt(pt(pop.Bounds.X+pop.Bounds.W/2, pop.Bounds.Y+pop.Bounds.H/2))
	drain(s)
	tt.Frame()
	click(t, s, tt, option)
}

// TestDiscordStatusChoices chooses the activity, the member list's line,
// the pictures and where a button leads, and sees the preview follow, and a
// field for a link of one's own appear (#682).
func TestDiscordStatusChoices(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3200)
	show(s, tt, "/settings/desktop")
	discordPicked(t, s, tt, "Activity", "Competing")
	if got := s.svc.Preferences.Get().DiscordActivity; got != settings.DiscordCompeting {
		t.Fatalf("the select saved the activity %q", got)
	}
	if _, ok := tt.Find("Competing in MixMusic"); !ok {
		t.Errorf("the preview's header doesn't follow the activity: %q", tt.Texts())
	}
	if _, ok := tt.Find("Competing in"); !ok {
		t.Errorf("the name's row doesn't follow the activity: %q", tt.Texts())
	}
	if got := s.svc.Preferences.Get().DiscordMemberLine; got != settings.DiscordMemberSecond {
		t.Errorf("the member list shows %q at first", got)
	}
	discordPicked(t, s, tt, "Member list shows", "The first line")
	if got := s.svc.Preferences.Get().DiscordMemberLine; got != settings.DiscordMemberFirst {
		t.Errorf("the select saved the member line %q", got)
	}

	// The sample has no cover: the badge takes its place once chosen.
	discordPicked(t, s, tt, "Large picture", "The service's badge")
	if got := s.svc.Preferences.Get(); got.DiscordLargeImage != settings.DiscordImageBadge || got.DiscordCover != true {
		t.Errorf("the select saved %q", got.DiscordLargeImage)
	}
	if _, ok := tt.Find("Link of the large picture"); ok {
		t.Errorf("a field for a link shows without a link of one's own: %q", tt.Texts())
	}
	discordPicked(t, s, tt, "Small picture", "A link of your own")
	if _, ok := tt.Find("Link of the small picture"); !ok {
		t.Errorf("no field for the link of the small picture: %q", tt.Texts())
	}

	discordSwitch(t, s, tt, "Show button 2 on Discord")
	for _, text := range []string{"Label of button 2", "Where button 2 leads"} {
		if _, ok := tt.Find(text); !ok {
			t.Errorf("an open button has no %q: %q", text, tt.Texts())
		}
	}
	discordPicked(t, s, tt, "Where button 2 leads", "A link of your own")
	if got := s.svc.Preferences.Get().DiscordButtons[1].Link; got != settings.DiscordLinkCustom {
		t.Errorf("the select saved the link %q", got)
	}
	if _, ok := tt.Find("Link of button 2"); !ok {
		t.Errorf("no field for the link of button 2: %q", tt.Texts())
	}
}

// TestDiscordStatusLines types the lines of the Discord status: the
// preview shows what is typed as it is typed, and tells of what isn't a
// placeholder; Enter saves the line, and reset puts back the title.
func TestDiscordStatusLines(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/desktop")
	click(t, s, tt, "First line on Discord")
	tt.Key(0, ui.KeyEnd)
	for range len("{title}") {
		tt.Key(0, ui.KeyBackspace)
	}
	tt.Type("{artist} · {title} {year}")
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("Artist · Song title {year}"); !ok {
		t.Errorf("the preview doesn't show the line as it's typed: %q", tt.Texts())
	}
	if !tt.HasText("{year} isn't a placeholder, and shows as typed.") {
		t.Errorf("nothing tells that {year} is no placeholder: %q", tt.Texts())
	}
	if got := s.svc.Preferences.Get().DiscordFirstLine; got != "{title}" {
		t.Errorf("the line was saved as it was typed: %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Frame()
	if got := s.svc.Preferences.Get().DiscordFirstLine; got != "{artist} · {title} {year}" {
		t.Errorf("Enter saved the line %q", got)
	}
	reset := ""
	for _, text := range tt.Texts() {
		if strings.EqualFold(text, "reset") {
			reset = text
		}
	}
	if reset == "" {
		t.Fatalf("no reset: %q", tt.Texts())
	}
	click(t, s, tt, reset)
	if got := s.svc.Preferences.Get().DiscordFirstLine; got != "{title}" {
		t.Errorf("reset put back %q", got)
	}
	if _, ok := tt.Find("Song title"); !ok {
		t.Errorf("after reset, the preview shows %q", tt.Texts())
	}
}

// TestDiscordStatusName types what Discord shows after "Listening to":
// an empty template keeps MixMusic's or a custom application's name,
// typing updates the preview header live, Enter saves it, and reset
// clears it back to empty.
func TestDiscordStatusName(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/desktop")
	if _, ok := tt.Find("Listening to MixMusic"); !ok {
		t.Fatalf("new install preview header: %q", tt.Texts())
	}
	if got := s.svc.Preferences.Get().DiscordName; got != "" {
		t.Fatalf("new install Listening to = %q, want empty", got)
	}
	s.setPref(func(st *settings.Settings) { st.DiscordAppID = "123456789012345678" })
	s.save()
	tt.Frame()
	if _, ok := tt.Find("Listening to your application"); !ok {
		t.Fatalf("with a custom app ID and empty Listening to, the preview header shows %q", tt.Texts())
	}
	click(t, s, tt, "Listening to on Discord")
	tt.Type("{artist} · {title} {year}")
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("Listening to Artist · Song title {year}"); !ok {
		t.Errorf("the preview header doesn't follow Listening to as it's typed: %q", tt.Texts())
	}
	if !tt.HasText("{year} isn't a placeholder, and shows as typed.") {
		t.Errorf("nothing tells that {year} is no placeholder: %q", tt.Texts())
	}
	if got := s.svc.Preferences.Get().DiscordName; got != "" {
		t.Errorf("Listening to was saved as it was typed: %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Frame()
	if got := s.svc.Preferences.Get().DiscordName; got != "{artist} · {title} {year}" {
		t.Errorf("Enter saved Listening to %q", got)
	}
	reset := ""
	for _, text := range tt.Texts() {
		if strings.EqualFold(text, "reset") {
			reset = text
		}
	}
	if reset == "" {
		t.Fatalf("no reset: %q", tt.Texts())
	}
	click(t, s, tt, reset)
	if got := s.svc.Preferences.Get().DiscordName; got != "" {
		t.Errorf("reset put back %q, want empty", got)
	}
	if _, ok := tt.Find("Listening to your application"); !ok {
		t.Errorf("after reset with custom app ID, the preview header shows %q", tt.Texts())
	}
	s.setPref(func(st *settings.Settings) { st.DiscordAppID = "" })
	s.save()
	tt.Frame()
	if _, ok := tt.Find("Listening to MixMusic"); !ok {
		t.Errorf("after clearing custom app ID, the preview header shows %q", tt.Texts())
	}
}

// TestDiscordApplicationNeeded asks for the ID of the user's own Discord
// application in a copy built without MixMusic's, as Flathub's, Nix's and
// those built from the source, and says what it does without claiming that
// nothing shows, as it says the same once an ID is pasted; the field asks
// for the ID, the search finds the row by those words, and the preview names
// the user's application. A release's copy says MixMusic's application
// shows, and previews it (#1151).
func TestDiscordApplicationNeeded(t *testing.T) {
	const needed = "This copy of MixMusic has no Discord application of its own: Discord shows what plays as one you create in the developer portal, once you paste its application ID here."
	const shown = "Discord shows the name of MixMusic's application. To show another, create one in the developer portal and paste its application ID."
	// Words only the text of a copy without an application has.
	const neededWords = "this copy discord application"
	for _, c := range []struct {
		built, about, placeholder, header string
	}{
		{"", needed, "Your application's ID", "Listening to your application"},
		{builtApp, shown, "MixMusic's", "Listening to MixMusic"},
	} {
		builtWith(t, c.built)
		if about, placeholder := discordAppWords(); about("developer portal") != c.about || placeholder != c.placeholder {
			t.Errorf("built with %q, the row says %q, its field %q", c.built, about("developer portal"), placeholder)
		}
		s := newTestShell(t)
		tt := testerOf(t, s, 1280, 2400)
		show(s, tt, "/settings/desktop")
		for _, text := range []string{c.about, c.header} {
			if _, ok := tt.Find(text); !ok {
				t.Errorf("built with %q, Settings › Desktop doesn't show %q: %q", c.built, text, tt.Texts())
			}
		}
		for _, text := range []string{needed, shown} {
			if _, ok := tt.Find(text); ok && text != c.about {
				t.Errorf("built with %q, Settings › Desktop says %q", c.built, text)
			}
		}
		if field, ok := tt.AccessByRole(ui.RoleTextField, "Discord application ID"); !ok || field.Placeholder != c.placeholder {
			t.Errorf("built with %q, the field of the application ID shows %q while empty", c.built, field.Placeholder)
		}
		// The search finds the row by the words it shows, and not by
		// those of the other copy's.
		show(s, tt, settingsPath("", "application id"))
		if _, ok := tt.Find(c.about); !ok {
			t.Errorf("built with %q, searching the application ID doesn't find its row: %q", c.built, tt.Texts())
		}
		show(s, tt, settingsPath("", neededWords))
		if _, ok := tt.Find(needed); ok != (c.built == "") {
			t.Errorf("built with %q, searching %q finds the row %v", c.built, neededWords, ok)
		}
		// The user's own application shows as theirs either way, and the
		// row claims nothing of what Discord shows that is no longer so.
		s.setPref(func(st *settings.Settings) { st.DiscordAppID = "123456789012345678" })
		s.save()
		show(s, tt, "/settings/desktop")
		if _, ok := tt.Find("Listening to your application"); !ok {
			t.Errorf("built with %q, the user's application previews as %q", c.built, tt.Texts())
		}
		if _, ok := tt.Find(c.about); !ok {
			t.Errorf("built with %q and the user's application, the row says %q", c.built, tt.Texts())
		}
		for _, text := range tt.Texts() {
			if strings.Contains(text, "Discord shows nothing") {
				t.Errorf("built with %q and the user's application, Settings › Desktop says %q", c.built, text)
			}
		}
	}
}

// TestDiscordStatusPaused previews a paused track: as Discord will show it
// once it plays again, while the status doesn't keep it, and marked as
// paused, without its times, while it does.
func TestDiscordStatusPaused(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.p.Pause()
	s.settle(t, func(st player.State) bool { return !st.Playing })
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/desktop")
	if !tt.HasText("While paused, your profile shows nothing") {
		t.Errorf("the preview doesn't say that a pause clears the status: %q", tt.Texts())
	}
	if _, ok := tt.Find(testTracks[0].Title); !ok {
		t.Errorf("the preview doesn't show the paused track: %q", tt.Texts())
	}
	discordSwitch(t, s, tt, "Keep the Discord status while paused")
	if tt.HasText("While paused, your profile shows nothing") {
		t.Errorf("kept while paused, the preview says it shows nothing: %q", tt.Texts())
	}
	if _, ok := tt.Find("Paused"); !ok {
		t.Errorf("the preview doesn't mark the track as paused: %q", tt.Texts())
	}
	if _, ok := tt.Find("Time played"); ok {
		t.Errorf("paused, the preview shows the time: %q", tt.Texts())
	}
}

// TestDiscordStatusSearch finds the rows of the Discord status by their
// words.
func TestDiscordStatusSearch(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	for q, want := range map[string]string{"listening to": "Listening to",
		"placeholders": "First line", "button": "Button 1", "hover": "Large picture's hover text", "member list": "Member list shows",
		"keep while paused": "Keep while paused", "rich presence": "Time left", "discord preview": "Preview"} {
		show(s, tt, settingsPath("", q))
		if _, ok := tt.Find(want); !ok {
			t.Errorf("searching %q doesn't find %q: %q", q, want, tt.Texts())
		}
	}
}
