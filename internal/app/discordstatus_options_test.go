package app

import (
	"context"
	"github.com/fzn0x/mixmusic/internal/audio"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/discord"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// optionTrack is a song of YouTube Music whose artist and album have pages.
var optionTrack = media.Track{ID: "yt:w3XzgjlKFjc", Source: media.SourceYouTube, Title: "Let It Happen",
	Artists: []media.Ref{{ID: "yt:UCaUNlEcDhc0jVqNdpGnIaPQ", Name: "Tame Impala"}},
	Album:   &media.Ref{ID: "yt:MPREb_example", Name: "Currents"}, DurationMs: 467000,
	Artwork: []media.Image{{URL: "https://example.com/544.jpg", Width: 544}}}

// TestDiscordActivityKind sets the activity and the member list's line
// (#682).
func TestDiscordActivityKind(t *testing.T) {
	np := NowPlaying{Track: &optionTrack, Playing: true}
	cases := []struct {
		activity, member string
		typ              discord.ActivityType
		display          discord.StatusDisplay
	}{
		{"", "", discord.Listening, discord.ShowName},
		{settings.DiscordListening, settings.DiscordMemberName, discord.Listening, discord.ShowName},
		{settings.DiscordPlaying, settings.DiscordMemberFirst, discord.Playing, discord.ShowDetails},
		{settings.DiscordWatching, settings.DiscordMemberSecond, discord.Watching, discord.ShowState},
		{settings.DiscordCompeting, settings.DiscordMemberName, discord.Competing, discord.ShowName},
		{"streaming", "third", discord.Listening, discord.ShowName},
	}
	for _, c := range cases {
		d := desktop(func(d *settings.Desktop) { d.DiscordActivity, d.DiscordMemberLine = c.activity, c.member })
		if a := DiscordActivity(d, np, statusNow); a.Type != c.typ || a.StatusDisplay != c.display {
			t.Errorf("%q, %q: type %d, display %d, want %d, %d", c.activity, c.member, a.Type, a.StatusDisplay, c.typ, c.display)
		}
	}
}

// TestDiscordActivityPictures chooses each picture, its hover text, and
// what stands in for a picture that is missing.
func TestDiscordActivityPictures(t *testing.T) {
	np := NowPlaying{Track: &optionTrack, Playing: true}
	artist := DiscordExtras{ArtistImage: "https://example.com/artist.jpg"}
	cases := []struct {
		name                    string
		change                  func(d *settings.Desktop)
		x                       DiscordExtras
		large, largeText, small string
		smallText               string
	}{
		{"as before", nil, artist, "https://example.com/544.jpg", "Currents", "", ""},
		{"the artist large, the cover small", func(d *settings.Desktop) {
			d.DiscordLargeImage, d.DiscordSmallImage = settings.DiscordImageArtist, settings.DiscordImageCover
			d.DiscordLargeText, d.DiscordSmallText = "{artist}", "{album} by {artist}"
		}, artist, "https://example.com/artist.jpg", "Tame Impala", "https://example.com/544.jpg", "Currents by Tame Impala"},
		{"the artist's picture, not known yet", func(d *settings.Desktop) {
			d.DiscordLargeImage, d.DiscordSmallImage = settings.DiscordImageArtist, settings.DiscordImageBadge
		}, DiscordExtras{}, discordBadges + "youtube-music.png", "YouTube Music", "", ""},
		{"custom pictures", func(d *settings.Desktop) {
			d.DiscordLargeImage, d.DiscordSmallImage = settings.DiscordImageCustom, settings.DiscordImageCustom
			d.DiscordLargeURL, d.DiscordSmallURL = "https://example.com/l.png", "https://example.com/s.png"
			d.DiscordLargeText, d.DiscordSmallText = "", "{service} {speed}"
		}, artist, "https://example.com/l.png", "", "https://example.com/s.png", "YouTube Music"},
		{"no pictures", func(d *settings.Desktop) {
			d.DiscordLargeImage, d.DiscordSmallImage = settings.DiscordImageNone, settings.DiscordImageNone
		}, artist, "", "", "", ""},
		{"a lone small picture moves up", func(d *settings.Desktop) {
			d.DiscordLargeImage, d.DiscordSmallImage = settings.DiscordImageNone, settings.DiscordImageCustom
			d.DiscordSmallURL = "https://example.com/s.png"
		}, artist, "https://example.com/s.png", "YouTube Music", "", ""},
		{"a custom picture without a link", func(d *settings.Desktop) {
			d.DiscordLargeImage = settings.DiscordImageCustom
		}, artist, "", "", "", ""},
	}
	for _, c := range cases {
		a := DiscordActivityWith(desktop(c.change), np, statusNow, c.x)
		if a.LargeImage != c.large || a.LargeText != c.largeText || a.SmallImage != c.small || a.SmallText != c.smallText {
			t.Errorf("%s:\n got %q %q %q %q\nwant %q %q %q %q", c.name, a.LargeImage, a.LargeText, a.SmallImage, a.SmallText,
				c.large, c.largeText, c.small, c.smallText)
		}
	}
	// Paused, the pause badge still shows, whatever the small picture.
	d := desktop(func(d *settings.Desktop) {
		d.DiscordKeepWhilePaused, d.DiscordSmallImage = true, settings.DiscordImageNone
	})
	if a := DiscordActivity(d, NowPlaying{Track: &optionTrack}, statusNow); DiscordBadge(a.SmallImage) != BadgePaused {
		t.Errorf("paused, the small picture is %q", a.SmallImage)
	}
}

// TestDiscordActivityButtons chooses where each button leads and what it
// says, and leaves out one that has no link or no label.
func TestDiscordActivityButtons(t *testing.T) {
	np := NowPlaying{Track: &optionTrack, Playing: true, Speed: 1.25}
	x := DiscordExtras{Quality: "Opus in WebM · 160 kbit/s"}
	button := func(link, label, url string) settings.DiscordButton {
		return settings.DiscordButton{Label: label, Link: link, URL: url}
	}
	cases := []struct {
		name   string
		change func(d *settings.Desktop)
		track  media.Track
		want   []discord.Button
	}{
		{"none at first", nil, optionTrack, nil},
		{"the first, as before", func(d *settings.Desktop) { d.DiscordListenButton = true }, optionTrack,
			[]discord.Button{{Label: "Listen on YouTube Music", URL: "https://music.youtube.com/watch?v=w3XzgjlKFjc"}}},
		{"the first to the artist, with its own label", func(d *settings.Desktop) {
			d.DiscordListenButton = true
			d.DiscordButtons[0] = button(settings.DiscordLinkArtist, "More of {artist}", "")
		}, optionTrack, []discord.Button{{Label: "More of Tame Impala", URL: "https://music.youtube.com/channel/UCaUNlEcDhc0jVqNdpGnIaPQ"}}},
		{"the first to the artist, without a label", func(d *settings.Desktop) {
			d.DiscordListenButton = true
			d.DiscordButtons[0] = button(settings.DiscordLinkArtist, "", "")
		}, optionTrack, []discord.Button{{Label: "Listen on YouTube Music", URL: "https://music.youtube.com/channel/UCaUNlEcDhc0jVqNdpGnIaPQ"}}},
		{"the second, to the album", func(d *settings.Desktop) {
			d.DiscordButton2 = true
			d.DiscordButtons[1] = button(settings.DiscordLinkAlbum, "{album}", "")
		}, optionTrack, []discord.Button{{Label: "Currents", URL: "https://music.youtube.com/browse/MPREb_example"}}},
		{"the second, without a label, is left out", func(d *settings.Desktop) { d.DiscordButton2 = true }, optionTrack, nil},
		{"both, the second a custom link with placeholders", func(d *settings.Desktop) {
			d.DiscordListenButton, d.DiscordButton2 = true, true
			d.DiscordButtons[1] = button(settings.DiscordLinkCustom, "Search {title} {speed}",
				"https://example.com/search?q={title}+{artist}&speed={speed}&q={quality}&none={nothing}")
		}, optionTrack, []discord.Button{
			{Label: "Listen on YouTube Music", URL: "https://music.youtube.com/watch?v=w3XzgjlKFjc"},
			{Label: "Search Let It Happen 1.25×", URL: "https://example.com/search?q=Let+It+Happen+Tame+Impala&speed=1.25%C3%97&q=Opus+in+WebM+%C2%B7+160+kbit%2Fs&none={nothing}"}}},
		{"a file has no track link, but a custom one", func(d *settings.Desktop) {
			d.DiscordListenButton, d.DiscordButton2 = true, true
			d.DiscordButtons[1] = button(settings.DiscordLinkCustom, "Home", "https://example.com")
		}, statusFile, []discord.Button{{Label: "Home", URL: "https://example.com"}}},
		{"a file has no artist page", func(d *settings.Desktop) {
			d.DiscordListenButton = true
			d.DiscordButtons[0] = button(settings.DiscordLinkArtist, "Artist", "")
		}, statusFile, nil},
		{"a custom link that is not a link", func(d *settings.Desktop) {
			d.DiscordButton2 = true
			d.DiscordButtons[1] = button(settings.DiscordLinkCustom, "Home", "")
		}, optionTrack, nil},
	}
	for _, c := range cases {
		track := c.track
		a := DiscordActivityWith(desktop(c.change), NowPlaying{Track: &track, Playing: true, Speed: np.Speed}, statusNow, x)
		if len(a.Buttons) != len(c.want) {
			t.Errorf("%s: buttons %+v, want %+v", c.name, a.Buttons, c.want)
			continue
		}
		for i := range c.want {
			if a.Buttons[i] != c.want[i] {
				t.Errorf("%s: button %d is %+v, want %+v", c.name, i+1, a.Buttons[i], c.want[i])
			}
		}
	}
}

// TestDiscordSpeedAndQuality shows {speed} when the speed isn't 1, and
// {quality} when it is known, and nothing, with the separator before it,
// where they aren't.
func TestDiscordSpeedAndQuality(t *testing.T) {
	cases := []struct {
		template string
		speed    float64
		quality  string
		want     string
	}{
		{"{artist} · {speed}", 0, "", "Tame Impala"},
		{"{artist} · {speed}", 1, "", "Tame Impala"},
		{"{artist} · {speed}", 1.25, "", "Tame Impala · 1.25×"},
		{"{artist} · {speed}", 0.5, "", "Tame Impala · 0.5×"},
		{"{artist} · {speed}", 1.004, "", "Tame Impala"},
		{"{artist} · {quality}", 1, "", "Tame Impala"},
		{"{artist} · {quality}", 1, "Opus in WebM · 160 kbit/s", "Tame Impala · Opus in WebM · 160 kbit/s"},
		{"{quality}", 1, "FLAC · 900 kbit/s", "FLAC · 900 kbit/s"},
	}
	for _, c := range cases {
		d := desktop(func(d *settings.Desktop) { d.DiscordSecondLine = c.template })
		np := NowPlaying{Track: &optionTrack, Playing: true, Speed: c.speed}
		if a := DiscordActivityWith(d, np, statusNow, DiscordExtras{Quality: c.quality}); a.State != c.want {
			t.Errorf("%s at speed %v, quality %q: %q, want %q", c.template, c.speed, c.quality, a.State, c.want)
		}
	}
}

// TestPresenceFindsTheArtistAndQuality asks the service for the artist's
// picture only while a picture is the artist's, once for each artist, and
// for the quality only while a text says {quality}; the status is told
// again once either is found.
func TestPresenceFindsTheArtistAndQuality(t *testing.T) {
	builtWith(t, builtApp)
	f := &statusDiscord{shown: make(chan *discord.Activity, 8)}
	was := newPresenceClient
	newPresenceClient = func(string) presenceClient { return f }
	t.Cleanup(func() { newPresenceClient = was })
	var mu sync.Mutex
	asked, rated := 0, 0
	var p presence
	p.artistOf = func(_ context.Context, tr media.Track) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		asked++
		return "https://example.com/" + tr.Artists[0].ID + ".jpg", nil
	}
	p.qualityOf = func(media.Track) string {
		mu.Lock()
		defer mu.Unlock()
		rated++
		return "Opus in WebM · 160 kbit/s"
	}
	count := func() (int, int) {
		mu.Lock()
		defer mu.Unlock()
		return asked, rated
	}
	next := func() *discord.Activity {
		t.Helper()
		select {
		case a := <-f.shown:
			for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
				p.mu.Lock()
				busy := p.busy
				p.mu.Unlock()
				if !busy {
					break
				}
			}
			return a
		case <-time.After(200 * time.Millisecond):
			return nil
		}
	}
	track := optionTrack
	plays := NowPlaying{Track: &track, Playing: true}

	// As a new install chooses, neither is asked.
	p.update(desktop(nil), plays)
	if a := next(); a == nil || a.LargeImage != "https://example.com/544.jpg" {
		t.Fatalf("a new install shows %+v", a)
	}
	if asked, rated := count(); asked != 0 || rated != 0 {
		t.Errorf("asked for %d pictures and %d qualities", asked, rated)
	}

	d := desktop(func(d *settings.Desktop) {
		d.DiscordLargeImage, d.DiscordSecondLine = settings.DiscordImageArtist, "{quality}"
	})
	p.update(d, plays)
	if a := next(); a == nil || a.State != "Opus in WebM · 160 kbit/s" {
		t.Fatalf("the quality shows as %+v", a)
	}
	// The picture is told once found, by the next report.
	deadline := time.Now().Add(5 * time.Second)
	var a *discord.Activity
	for a == nil && time.Now().Before(deadline) {
		p.update(d, plays)
		a = next()
	}
	if a == nil || a.LargeImage != "https://example.com/yt:UCaUNlEcDhc0jVqNdpGnIaPQ.jpg" {
		t.Fatalf("the artist's picture shows as %+v", a)
	}
	p.update(d, plays)
	if again := next(); again != nil {
		t.Errorf("the same report shows %+v again", again)
	}
	if asked, rated := count(); asked != 1 || rated != 1 {
		t.Errorf("asked for %d pictures and %d qualities, want 1 each", asked, rated)
	}
}

// TestTrackQuality tells the format and bitrate as Track info does, and
// nothing where it knows neither.
func TestTrackQuality(t *testing.T) {
	cases := []struct {
		name string
		info TrackInfo
		want string
	}{
		{"nothing known", TrackInfo{Plays: PlaysEngine}, ""},
		{"a stream", TrackInfo{Plays: PlaysEngine, Stream: &TrackStream{Codec: "Opus", Container: "WebM", Bitrate: 160.2}}, "Opus in WebM · 160 kbit/s"},
		{"a file", TrackInfo{Plays: PlaysEngine, File: &TrackFile{Format: audio.Format{Codec: "FLAC", Container: "FLAC", Duration: 10 * time.Second}, Size: 1_000_000}}, "FLAC · About 800 kbit/s, on average"},
		{"a format alone", TrackInfo{Plays: PlaysEngine, Engine: &audio.Loaded{Ready: true, Format: audio.Format{Codec: "AAC", Container: "MP4"}}}, "AAC in MP4"},
		{"Spotify's own player", TrackInfo{Plays: PlaysSpotify, Stream: &TrackStream{Codec: "Opus", Bitrate: 160}}, ""},
	}
	for _, c := range cases {
		if got := TrackQuality(c.info); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
