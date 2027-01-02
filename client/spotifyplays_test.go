package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/locales"
)

// spotifySignIns are the sign-ins the windows tell apart, with whether
// In MixMusic, and On Spotify Connect, play Spotify tracks from Spotify
// with each: a web session can't stream, and Spotify Connect refuses it
// (#1518); signed out, In MixMusic falls back to their recording, and
// Connect is left to tell why it can't.
var spotifySignIns = []struct {
	name          string
	sp            app.SpotifyAccount
	here, connect bool
}{
	{"a Client ID", app.SpotifyAccount{SignedIn: true, Streaming: true}, true, true},
	{"a web session", app.SpotifyAccount{SignedIn: true, WebSession: true}, false, false},
	{"signed out", app.SpotifyAccount{}, false, true},
}

// spotifyModes are the choices that play Spotify tracks from Spotify,
// and which of spotifySignIns' columns says whether they do. Spotify
// Soloist, where it runs, plays them whatever the sign-in: it signs in
// itself.
var spotifyModes = []struct {
	mode   settings.SpotifyPlayback
	column func(here, connect bool) bool
}{
	{settings.SpotifyPlaybackHere, func(here, _ bool) bool { return here }},
	{settings.SpotifyPlaybackConnect, func(_, connect bool) bool { return connect }},
	{settings.SpotifyPlaybackSoloist, func(_, _ bool) bool { return app.SoloistRunsHere() }},
}

// signedInAs shows the window signed in to Spotify as sp.
func signedInAs(s *shell, sp app.SpotifyAccount) {
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{Spotify: sp}}
	// The windows hear of a load a test puts as of the app's.
	drain(s)
}

// TestSoundNotesFollowSignIn has Even loudness and Skip silence say they
// don't reach Spotify tracks only while Spotify plays them, with In
// MixMusic or On Spotify Connect chosen: with a web session, or signed out
// under In MixMusic, those tracks play from YouTube Music in MixMusic's
// engine, which they reach (#1516, #1518). Even loudness reaches Spotify
// Soloist, and Crossfade says it doesn't blend Spotify's tracks (#1635).
func TestSoundNotesFollowSignIn(t *testing.T) {
	was := spotifyPlaysHere
	spotifyPlaysHere = true
	t.Cleanup(func() { spotifyPlaysHere = was })
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4000)
	for _, m := range spotifyModes {
		s.setPref(func(st *settings.Settings) { st.SpotifyOn, st.SpotifyPlayback = true, m.mode })
		s.save()
		show(s, tt, "/settings/playback")
		for _, c := range spotifySignIns {
			soundNotes(t, s, tt, string(m.mode)+", "+c.name, c.sp, m.column(c.here, c.connect), m.mode == settings.SpotifyPlaybackSoloist)
		}
	}
}

// soundNotes checks, signed in as sp, that Even loudness and Skip silence
// say they don't reach Spotify tracks only where Spotify plays them, but
// Even loudness where Soloist does, and that Crossfade says it doesn't
// blend them there. The words for Spotify go on from those without: a
// note is one or the other, whole.
func soundNotes(t *testing.T, s *shell, tt *ui.Tester, name string, sp app.SpotifyAccount, spotify, soloist bool) {
	t.Helper()
	signedInAs(s, sp)
	tt.Frame()
	for _, note := range []struct {
		without, with string
		spotify       bool
	}{
		{locales.LoudnessEvenDesc(), locales.LoudnessEvenDescSpotify(), spotify && !soloist},
		{locales.SkipSilenceDesc(), locales.SkipSilenceDescSpotify(), spotify},
	} {
		want, not := note.without, note.with
		if note.spotify {
			want, not = not, want
		}
		if texts := tt.Texts(); !slices.Contains(texts, want) || slices.Contains(texts, not) {
			t.Errorf("%s, the settings don't say %q alone: %q", name, want, texts)
		}
	}
	if said := slices.Contains(tt.Texts(), locales.CrossfadeSpotify()); said != spotify {
		t.Errorf("%s, Crossfade says it doesn't blend Spotify's tracks: %v", name, said)
	}
}

// TestSpotifyLocksFollowSignIn has speed, pitch and the sound moods locked
// for a Spotify track whose source isn't known yet only while Spotify
// plays it, with In MixMusic or On Spotify Connect chosen: with a web
// session, or signed out under In MixMusic, it plays from YouTube Music,
// at the speed and pitch set (#1516, #1518).
func TestSpotifyLocksFollowSignIn(t *testing.T) {
	s := newTestShell(t)
	song := testTrack("sp:t1", "Song", "Artist", "Album", media.SourceSpotify)
	s.editPlay(func(st *player.State) {
		st.Queue, st.Index, st.Playing, st.Source = []player.Item{{UID: "1", Track: song}}, 0, true, nil
	})
	for _, m := range spotifyModes {
		s.setPref(func(st *settings.Settings) { st.SpotifyOn, st.SpotifyPlayback = true, m.mode })
		for _, c := range spotifySignIns {
			signedInAs(s, c.sp)
			speed, pitch, mood := s.speedLocked(), s.pitchLocked(), s.moodLocked(settings.MoodNightcore)
			locked := speed == locales.SpeedMenuLockedSpotify() && pitch == locales.MoodLockedSpotify() && mood == locales.MoodLockedSpotify()
			open := speed != locales.SpeedMenuLockedSpotify() && pitch != locales.MoodLockedSpotify() && mood != locales.MoodLockedSpotify()
			if spotify := m.column(c.here, c.connect); spotify && !locked || !spotify && !open {
				t.Errorf("%s, %s: speed %q, pitch %q, Nightcore %q", m.mode, c.name, speed, pitch, mood)
			}
		}
	}
}

// TestSpotifyPodcastWebSession has a Spotify podcast's page, with a web
// session, ask for a sign-in with a Client ID in Settings › Accounts, not
// for a choice of Settings › Playback, whichever is chosen: none plays its
// episodes (#1516). With a Client ID and In MixMusic, it asks nothing, nor
// through Spotify Soloist, which plays them with a web session too.
func TestSpotifyPodcastWebSession(t *testing.T) {
	sp := media.Podcast{ID: "sp:s1", Source: media.SourceSpotify, Title: "The Daily Thing", Authors: []media.Ref{},
		Episodes: []media.Track{{ID: "sp:e1", Source: media.SourceSpotify, Title: "Monday", Episode: &media.Episode{Released: "2026-11"}}}}
	for _, mode := range []settings.SpotifyPlayback{settings.SpotifyPlaybackHere, settings.SpotifyPlaybackMatch} {
		s := newTestShell(t)
		if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.SpotifyOn, st.SpotifyPlayback = true, mode }); err != nil {
			t.Fatal(err)
		}
		signedInAs(s, app.SpotifyAccount{SignedIn: true, WebSession: true})
		s.loads["podcast:sp:s1"] = &loaded[media.Podcast]{done: true, value: sp}
		tt := testerOf(t, s, 1280, 1000)
		show(s, tt, podcastPath("sp:s1"))
		if !showsText(tt.Texts(), "Client ID") || !showsText(tt.Texts(), "Settings › Accounts") || showsText(tt.Texts(), "Settings › Playback") {
			t.Errorf("%s, the page shows %q", mode, tt.Texts())
		}
		click(t, s, tt, "Settings › Accounts")
		if got := s.router.Path(); got != "/settings/accounts" {
			t.Errorf("%s, the link opens %q", mode, got)
		}
	}
	s := newTestShell(t)
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.SpotifyOn, st.SpotifyPlayback = true, settings.SpotifyPlaybackHere }); err != nil {
		t.Fatal(err)
	}
	signedInAs(s, app.SpotifyAccount{SignedIn: true, Streaming: true})
	s.loads["podcast:sp:s1"] = &loaded[media.Podcast]{done: true, value: sp}
	tt := testerOf(t, s, 1280, 1000)
	show(s, tt, podcastPath("sp:s1"))
	if showsText(tt.Texts(), "Client ID") || showsText(tt.Texts(), "Settings ›") {
		t.Errorf("with a Client ID, the page shows %q", tt.Texts())
	}
	// Spotify Soloist, signed in on its own, plays them with a web session.
	if !app.SoloistRunsHere() {
		return
	}
	s = newTestShell(t)
	s.setPref(func(st *settings.Settings) { st.SpotifyOn, st.SpotifyPlayback = true, settings.SpotifyPlaybackSoloist })
	signedInAs(s, app.SpotifyAccount{SignedIn: true, WebSession: true})
	s.loads["podcast:sp:s1"] = &loaded[media.Podcast]{done: true, value: sp}
	tt = testerOf(t, s, 1280, 1000)
	show(s, tt, podcastPath("sp:s1"))
	if showsText(tt.Texts(), "Client ID") || showsText(tt.Texts(), "Settings ›") {
		t.Errorf("through Spotify Soloist, the page shows %q", tt.Texts())
	}
}

// TestConnectFollowsSignIn has On Spotify Connect, with a web session that
// can't stream, show the web session's hint in Settings › Playback in
// place of Spotify Connect's devices, which the player bar and the now
// playing sheet don't offer either: Spotify Connect refuses the session,
// and Spotify tracks play from YouTube Music (#1518). With a Client ID,
// the devices show, and no hint.
func TestConnectFollowsSignIn(t *testing.T) {
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) { st.SpotifyOn, st.SpotifyPlayback = true, settings.SpotifyPlaybackConnect })
	s.save()
	s.loads["devices"] = &loaded[[]spotify.Device]{done: true}
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/playback")
	for _, c := range []struct {
		name    string
		sp      app.SpotifyAccount
		connect bool
	}{
		{"a Client ID", app.SpotifyAccount{SignedIn: true}, true},
		{"a web session", app.SpotifyAccount{SignedIn: true, WebSession: true}, false},
	} {
		signedInAs(s, c.sp)
		tt.Frame()
		hint, devices := tt.HasText(locales.PlaybackSpotifyWebSessionHint()), tt.HasText(locales.PlaybackDevice())
		if devices != c.connect || hint == c.connect {
			t.Errorf("%s: the devices show %v, the web session's hint %v: %q", c.name, devices, hint, tt.Texts())
		}
		if lossless := tt.HasText(locales.PlaybackLosslessConnect()); lossless != c.connect {
			t.Errorf("%s: Spotify Connect's lossless note shows %v", c.name, lossless)
		}
		if got := s.spotifyPlays() == settings.SpotifyPlaybackConnect; got != c.connect {
			t.Errorf("%s: the windows offer Spotify Connect's devices: %v", c.name, got)
		}
		if got := s.svc.Preferences.Get().SpotifyPlayback; got != settings.SpotifyPlaybackConnect {
			t.Errorf("%s, the settings keep %q", c.name, got)
		}
	}
}
