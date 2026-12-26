package settings

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestDiscordStatus shows the Discord status as before it could be chosen
// in new installs and in the settings of earlier versions, which lack the
// keys: the title, then the artists, with the cover and the time left, no
// badge or button, and cleared while paused (#352).
func TestDiscordStatus(t *testing.T) {
	for _, file := range []string{`{}`, `{"showOnDiscord":true,"discordAppId":"123456789012345678"}`} {
		s, err := Decode([]byte(file))
		if err != nil {
			t.Fatal(err)
		}
		d := s.Desktop
		if d.DiscordName != "" {
			t.Errorf("%s: discordName is %q, want empty", file, d.DiscordName)
		}
		if d.DiscordFirstLine != "{title}" || d.DiscordSecondLine != "{artist}" {
			t.Errorf("%s: the lines are %q and %q", file, d.DiscordFirstLine, d.DiscordSecondLine)
		}
		if !d.DiscordCover || !d.DiscordTimeLeft || d.DiscordServiceBadge || d.DiscordListenButton || d.DiscordKeepWhilePaused {
			t.Errorf("%s: cover %v, time %v, badge %v, button %v, kept paused %v", file,
				d.DiscordCover, d.DiscordTimeLeft, d.DiscordServiceBadge, d.DiscordListenButton, d.DiscordKeepWhilePaused)
		}
	}
	s, err := Decode([]byte(`{"discordName":"{title}","discordFirstLine":"","discordCover":false,"discordKeepWhilePaused":true}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.DiscordName != "{title}" || s.DiscordFirstLine != "" || s.DiscordSecondLine != "{artist}" || s.DiscordCover || !s.DiscordKeepWhilePaused {
		t.Errorf("the user's choices read as %+v", s.Desktop)
	}
	s, err = Decode([]byte(`{"discordName":"{artist}"}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.DiscordName != "{artist}" {
		t.Errorf("discordName {artist} read as %q", s.DiscordName)
	}
}

// TestDiscordLines keeps a line of the Discord status on one line, and no
// longer than Discord shows, as JavaScript counts its characters.
func TestDiscordLines(t *testing.T) {
	cases := []struct{ in, want string }{
		{"{title}", "{title}"},
		{"  {artist} · {album}  ", "{artist} · {album}"},
		{"{title}\n{artist}\t!", "{title} {artist} !"},
		{"", ""},
		{strings.Repeat("a", 128), strings.Repeat("a", 128)},
		{strings.Repeat("a", 130), strings.Repeat("a", 128)},
		// Two code units each, as Discord counts them.
		{strings.Repeat("🎵", 65), strings.Repeat("🎵", 64)},
		{strings.Repeat("a", 127) + " b", strings.Repeat("a", 127)},
	}
	for _, c := range cases {
		var s Settings
		s.DiscordName, s.DiscordFirstLine, s.DiscordSecondLine = c.in, c.in, c.in
		got := s.Clean()
		if got.DiscordName != c.want || got.DiscordFirstLine != c.want || got.DiscordSecondLine != c.want {
			t.Errorf("%q cleans to %q, %q and %q, want %q", c.in, got.DiscordName, got.DiscordFirstLine, got.DiscordSecondLine, c.want)
		}
	}
}

// TestLastfmNowPlayingStartsOn checks that an install, and one whose file
// predates the setting, sends the now-playing update (#682).
func TestLastfmNowPlayingStartsOn(t *testing.T) {
	if !Default().LastfmNowPlaying {
		t.Error("a new install doesn't send now playing")
	}
}

// TestDiscordMemberLine shows the second line, the artist, in the member
// list of a new install, and of one that never chose what it shows, whose
// file up to 0.5.15 says the application's name all the same. What the user
// chose stays: a line, a name of their own, and since, the name (#1697).
func TestDiscordMemberLine(t *testing.T) {
	if got := Default().DiscordMemberLine; got != DiscordMemberSecond {
		t.Errorf("a new install shows %q", got)
	}
	for file, want := range map[string]string{
		`{}`:                           DiscordMemberSecond,
		`{"discordMemberLine":"name"}`: DiscordMemberSecond,
		`{"discordMemberLine":"name","discordName":" "}`:             DiscordMemberSecond,
		`{"discordMemberLine":"name","discordName":"{title}"}`:       DiscordMemberName,
		`{"discordName":"{title}"}`:                                  DiscordMemberName,
		`{"discordMemberLine":"first"}`:                              DiscordMemberFirst,
		`{"discordMemberLine":"first","discordName":"{title}"}`:      DiscordMemberFirst,
		`{"discordMemberLine":"second","discordName":"{title}"}`:     DiscordMemberSecond,
		`{"discordMemberLine":"third"}`:                              DiscordMemberSecond,
		`{"discordMemberLine":2,"showOnDiscord":true}`:               DiscordMemberSecond,
		`{"discordMemberShows":"name"}`:                              DiscordMemberName,
		`{"discordMemberShows":"name","discordMemberLine":"second"}`: DiscordMemberName,
		`{"discordMemberShows":"second","discordName":"{title}"}`:    DiscordMemberSecond,
	} {
		s, err := Decode([]byte(file))
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if s.DiscordMemberLine != want {
			t.Errorf("%s shows %q, want %q", file, s.DiscordMemberLine, want)
		}
		// Saved, it stays as it is.
		data, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if again, err := Decode(data); err != nil || again.DiscordMemberLine != want {
			t.Errorf("%s, saved, shows %q, %v, want %q", file, again.DiscordMemberLine, err, want)
		}
	}
}

// TestDiscordChoices shows the status as it was before its activity,
// pictures, hover texts and buttons could be chosen, in settings that lack
// their keys, and keeps what the user chose that Discord takes (#682).
func TestDiscordChoices(t *testing.T) {
	s, err := Decode([]byte(`{"discordCover":false,"discordServiceBadge":true,"discordListenButton":true}`))
	if err != nil {
		t.Fatal(err)
	}
	d := s.Desktop
	if d.DiscordActivity != DiscordListening || d.DiscordMemberLine != DiscordMemberSecond {
		t.Errorf("activity %q, member line %q", d.DiscordActivity, d.DiscordMemberLine)
	}
	// The earlier switches say what the pictures show until they are chosen.
	if d.DiscordLarge() != DiscordImageNone || d.DiscordSmall() != DiscordImageBadge {
		t.Errorf("pictures %q and %q", d.DiscordLarge(), d.DiscordSmall())
	}
	if d.DiscordLargeText != "{album}" || d.DiscordSmallText != "{service}" {
		t.Errorf("hover texts %q and %q", d.DiscordLargeText, d.DiscordSmallText)
	}
	if d.DiscordButton2 || d.DiscordButtons[0].Link != DiscordLinkTrack || d.DiscordButtons[1].Link != DiscordLinkArtist {
		t.Errorf("buttons %+v, second on %v", d.DiscordButtons, d.DiscordButton2)
	}

	s, err = Decode([]byte(`{"discordActivity":"streaming","discordMemberShows":"first","discordLargeImage":"artist","discordSmallImage":"gif",` +
		`"discordLargeUrl":"http://example.com/a.png","discordSmallUrl":"https://example.com/b.png","discordSmallText":"",` +
		`"discordButtons":[{"label":"` + strings.Repeat("a", 40) + `","link":"nowhere","url":" https://example.com "},{"link":"album"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	d = s.Desktop
	if d.DiscordActivity != DiscordListening || d.DiscordMemberLine != DiscordMemberFirst {
		t.Errorf("activity %q, member line %q", d.DiscordActivity, d.DiscordMemberLine)
	}
	if d.DiscordLarge() != DiscordImageArtist || d.DiscordSmall() != DiscordImageNone {
		t.Errorf("pictures %q and %q", d.DiscordLarge(), d.DiscordSmall())
	}
	if d.DiscordLargeURL != "" || d.DiscordSmallURL != "https://example.com/b.png" {
		t.Errorf("links %q and %q: only an https one is kept", d.DiscordLargeURL, d.DiscordSmallURL)
	}
	if d.DiscordSmallText != "" || d.DiscordLargeText != "{album}" {
		t.Errorf("hover texts %q and %q: an empty one stays empty", d.DiscordLargeText, d.DiscordSmallText)
	}
	if b := d.DiscordButtons[0]; b.Label != strings.Repeat("a", 32) || b.Link != DiscordLinkTrack || b.URL != "https://example.com" {
		t.Errorf("button 1 %+v", b)
	}
	if b := d.DiscordButtons[1]; b.Link != DiscordLinkAlbum {
		t.Errorf("button 2 %+v", b)
	}
}
