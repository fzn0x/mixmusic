package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestServerForm offers to sign in to a music server between YouTube Music
// and Last.fm, with its address, a user name and a password or API key,
// and warns of a plain http address.
func TestServerForm(t *testing.T) {
	s, texts := showAccounts(t, app.AccountsStatus{})
	got := texts()
	for _, want := range []string{"music server", "Navidrome or another Subsonic server, Jellyfin, or Plex", "Sign in with Plex", "Address", "User name",
		"Leave it empty to sign in to a Subsonic server with an API key.", "Password or API key", "sign in", "test"} {
		if !strings.Contains(got, want) {
			t.Errorf("the form lacks %q: %q", want, got)
		}
	}
	// The groups' titles show in lowercase, in the Tiles layout.
	if i, j, k := strings.Index(got, "youtube music YouTube Music needs"), strings.Index(got, "music server Play"), strings.Index(got, "last.fm Last.fm lets only"); i < 0 || j < i || k < j {
		t.Errorf("Music server isn't between YouTube Music and Last.fm: %q", got)
	}
	if strings.Contains(got, "your password travels to the server unencrypted") {
		t.Error("a warning without a plain http address")
	}
	s.listenbrainzDraft(serverAddressKey).text.Set("http://192.168.1.10:4533")
	if !strings.Contains(texts(), "your password travels to the server unencrypted") {
		t.Errorf("no warning of plain http: %q", texts())
	}
}

// TestServerSignedInGroup names the server and the user, offers sign out
// and the server's quality, and says how many plays wait for it.
func TestServerSignedInGroup(t *testing.T) {
	_, texts := showAccounts(t, app.AccountsStatus{Server: app.ServerAccount{SignedIn: true, Kind: app.ServerSubsonic, Name: "Navidrome",
		Address: "https://music.example.com", Host: "music.example.com", User: "alice", Waiting: 2}})
	got := texts()
	for _, want := range []string{"Signed in as alice", "Navidrome at music.example.com", "sign out", "Server quality",
		"Original", "320 kbit/s", "192 kbit/s", "128 kbit/s"} {
		if !strings.Contains(got, want) {
			t.Errorf("the group lacks %q: %q", want, got)
		}
	}
	if strings.Contains(got, "Password or API key") {
		t.Errorf("the form shows signed in: %q", got)
	}
}

// TestQualityOnMeteredRows chooses the quality of the music server's songs,
// and of music videos, over a metered connection, which on a phone is its
// mobile data: at first the other connections', then those offered, and a
// height chosen in the menu beside the video button (#1620).
func TestQualityOnMeteredRows(t *testing.T) {
	for name, phone := range map[string]bool{"computer": false, "phone": true} {
		t.Run(name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = phone
			server, video := "Server quality on a metered connection", "Video quality on a metered connection"
			if phone {
				server, video = "Server quality on mobile data", "Video quality on mobile data"
			}
			s := newTestShell(t)
			s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{Server: app.ServerAccount{SignedIn: true,
				Kind: app.ServerSubsonic, Name: "Navidrome", User: "alice"}}}
			tt := testerOf(t, s, map[bool]int{true: 390, false: 1280}[phone], 6000)
			pick := func(row, was, choice string) settings.Settings {
				t.Helper()
				if got := qualityChosen(tt, row); got != was {
					t.Errorf("%s shows %q, not %q", row, got, was)
				}
				clickRole(t, s, tt, ui.RolePopUpButton, row)
				click(t, s, tt, choice)
				drain(s)
				tt.Frame()
				if got := qualityChosen(tt, row); got != choice {
					t.Errorf("%s shows %q after %q", row, got, choice)
				}
				return s.svc.Preferences.Get()
			}
			show(s, tt, settingsPath("accounts", ""))
			// The other choices are in Server quality's own row too, so the
			// keys choose the third.
			clickRole(t, s, tt, ui.RolePopUpButton, server)
			for _, key := range []ui.Key{ui.KeyDown, ui.KeyDown, ui.KeyEnter} {
				tt.Key(0, key)
			}
			drain(s)
			tt.Frame()
			if set := s.svc.Preferences.Get(); set.ServerQualityOnMetered != 192 || set.ServerQuality != 0 || qualityChosen(tt, server) != "192 kbit/s" {
				t.Errorf("192 kbit/s saved %d, and %d on other connections; the row shows %q", set.ServerQualityOnMetered, set.ServerQuality, qualityChosen(tt, server))
			}
			if set := pick(server, "192 kbit/s", "Same as Server quality"); set.ServerQualityOnMetered != 0 {
				t.Errorf("Same saved %d", set.ServerQualityOnMetered)
			}
			show(s, tt, settingsPath("playback", ""))
			if set := pick(video, "Same as Video quality", "480p"); set.MusicVideoQualityOnMetered != 480 || set.MusicVideoQuality != 0 {
				t.Errorf("480p saved %d, and %d on other connections", set.MusicVideoQualityOnMetered, set.MusicVideoQuality)
			}
			if set := pick(video, "480p", "Smallest"); set.MusicVideoQualityOnMetered != 144 {
				t.Errorf("Smallest saved %d", set.MusicVideoQualityOnMetered)
			}
			s.setMeteredVideoQuality(1080)
			drain(s)
			tt.Frame()
			if set := pick(video, "1080p", "Same as Video quality"); set.MusicVideoQualityOnMetered != 0 {
				t.Errorf("Same saved %d", set.MusicVideoQualityOnMetered)
			}
		})
	}
}

// TestServerLibrary shows Library › Music server once signed in: Shuffle
// all, the server's playlists, albums and artists, its shelves, and the
// songs starred there.
func TestServerLibrary(t *testing.T) {
	s := newTestShell(t)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{Server: app.ServerAccount{SignedIn: true, Name: "Navidrome", User: "alice"}}}
	album := media.Album{ID: "srv:al1", Source: media.SourceServer, Title: "Colorsmoke EP", Artists: []media.Ref{{Name: "Synthetic"}}}
	s.loads["server:playlists"] = &loaded[[]media.Playlist]{done: true, value: []media.Playlist{{ID: "srv:pl1", Source: media.SourceServer, Title: "Evening"}}}
	s.loads["server:albums"] = &loaded[[]media.Album]{done: true, value: []media.Album{album}}
	s.loads["server:artists"] = &loaded[[]media.Artist]{done: true, value: []media.Artist{{ID: "srv:ar1", Source: media.SourceServer, Name: "Synthetic"}}}
	s.loads["server:shelves"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{{Key: "newest", Title: "Recently added", Source: media.SourceServer,
		Items: []media.Item{{Kind: media.ItemAlbum, Album: &album}}}}}
	s.loads["server:liked"] = &loaded[[]media.Track]{done: true, value: []media.Track{{ID: "srv:s1", Source: media.SourceServer, Title: "BrownSmoke", Artists: []media.Ref{{Name: "Synthetic"}}}}}
	tt := testerOf(t, s, 1280, 3200)
	show(s, tt, "/library/server")
	tt.Frame()
	if !hasAll(t, tt, "music server", "shuffle all", "Evening", "Colorsmoke EP", "artists", "Synthetic", "recently added", "starred on navidrome", "BrownSmoke") {
		t.Fatalf("the pivot shows %q", tt.Texts())
	}
	if tt.HasText("artists you follow") || tt.HasText("Artists you follow") {
		t.Error("the server's artists show as followed")
	}
}

// TestServerLibrarySignedOut leaves the pivot out while the user isn't
// signed in to a server.
func TestServerLibrarySignedOut(t *testing.T) {
	s := newTestShell(t)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{}}
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/library/liked")
	tt.Frame()
	if tt.HasText("music server") {
		t.Errorf("the pivot shows signed out: %q", tt.Texts())
	}
}

// TestTrackInfoOfAServerTrack names the server, and tells what streams of
// the track: its file as the server keeps it, or a transcode.
func TestTrackInfoOfAServerTrack(t *testing.T) {
	s := newTestShell(t)
	withTrackInfo(t, app.TrackInfo{Plays: app.PlaysEngine, Server: &app.TrackServer{Name: "Navidrome", Host: "music.example.com",
		Found: true, Original: true, Format: "flac", Bitrate: 880, SampleRate: 44100}})
	tt := tester(t, s)
	s.showTrackInfo(media.Track{ID: "srv:s1", Source: media.SourceServer, Title: "BrownSmoke", DurationMs: 304000})
	until(t, s, tt, "the dialog", func() bool { return tt.HasText("Navidrome at music.example.com") })
	if !hasAll(t, tt, "FLAC", "The file as Navidrome keeps it", "880 kbit/s", "44.1 kHz") {
		t.Fatalf("the dialog shows %q", tt.Texts())
	}
}

// TestServerSearch finds the music server's songs and albums in a section
// of their own, with All music chosen.
func TestServerSearch(t *testing.T) {
	s := newTestShell(t)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{Server: app.ServerAccount{SignedIn: true, Name: "Navidrome"}}}
	s.loads["search:smoke"] = &loaded[app.SearchResponse]{done: true}
	s.loads["searchserver:smoke"] = &loaded[media.SearchResults]{done: true, value: media.SearchResults{
		Tracks: []media.Track{{ID: "srv:s1", Source: media.SourceServer, Title: "BrownSmoke", Artists: []media.Ref{{Name: "Synthetic"}}}},
		Albums: []media.Album{{ID: "srv:al1", Source: media.SourceServer, Title: "Colorsmoke EP"}},
	}}
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("smoke"))
	tt.Frame()
	if !hasAll(t, tt, "music server", "BrownSmoke", "Colorsmoke EP") {
		t.Errorf("the search: %q", tt.Texts())
	}
}
