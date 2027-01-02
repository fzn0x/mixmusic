package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/locales"
)

// prepared counts what the players of webSessionApp prepared to play.
var prepared atomic.Int32

// recordingServices are offlineServices that count what the player
// prepares, and know webSong's recording on YouTube Music, explicit.
type recordingServices struct {
	offlineServices
	n *atomic.Int32
}

func (s recordingServices) Prepare(ctx context.Context, t media.Track) (player.Source, error) {
	s.n.Add(1)
	return s.offlineServices.Prepare(ctx, t)
}

func (recordingServices) KnownRecording(t media.Track) (media.Track, bool) {
	if t.ID != webSong.ID {
		return media.Track{}, false
	}
	return media.Track{ID: "yt:rec", Source: media.SourceYouTube, Title: "Song", Explicit: true}, true
}

// webSessionApp is spdcTestApp with its Spotify tracks chosen to play as
// mode, on a system that plays Spotify itself as playsHere says, and a
// player whose notices it returns as they come.
func webSessionApp(t *testing.T, playsHere bool, mode settings.SpotifyPlayback) (*App, *Accounts, *player.Player, func() []string) {
	t.Helper()
	was := spotifyPlaysHere
	spotifyPlaysHere = playsHere
	t.Cleanup(func() { spotifyPlaysHere = was })
	a, accts := spdcTestApp(t)
	if err := a.settings.Update(func(s *settings.Settings) error {
		s.SpotifyPlayback = mode
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var err error
	if a.queue, err = store.Open(filepath.Join(a.opts.DataDir, "queue.json"), player.Saved{}); err != nil {
		t.Fatal(err)
	}
	stream := &quietStream{}
	p := player.New(recordingServices{offlineServices{playerServices{a}}, &prepared}, stream, connectDevice{a}, player.Saved{})
	stream.p.Store(p)
	if playsHere {
		p.SpotifyHere(hereDevice{&a.here}) // the page alone, of MixMusic's own device (spotifyown.go)
	}
	// The player writes the queue beside its goroutine, which Close doesn't
	// wait for: Flush does, before the folder goes.
	t.Cleanup(func() {
		p.Close()
		p.Flush()
	})
	var mu sync.Mutex
	var heard []string
	t.Cleanup(p.Notices(func(n player.Notice) {
		mu.Lock()
		heard = append(heard, n.Message)
		mu.Unlock()
	}))
	told := func() []string {
		p.Await()
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(heard)
	}
	return a, accts, p, told
}

// webSong is a Spotify song, whose stream a cancelled context ends before
// any request.
var webSong = media.Track{ID: "sp:s1", Source: media.SourceSpotify, Title: "Song", Artists: []media.Ref{{Name: "Artist"}}}

// playSongs prepares webSong n times, as the player does as it plays.
func playSongs(t *testing.T, a *App, n int) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for range n {
		if src, err := (&Player{a: a}).Prepare(ctx, webSong); err == nil || src.Mode == PlaybackSpotify {
			t.Fatalf("Prepare = %+v, %v; want the stream from YouTube Music, ended by the context", src, err)
		}
	}
}

// TestWebSessionTellsOnce signs in to Spotify with a web session and
// plays Spotify songs: where they would play in MixMusic, the player
// tells once a web session that they play from YouTube Music, and how to
// play them from Spotify, at the sign-in or, without a player then, as the
// first plays. On Spotify Connect, which refuses a web session, tells so
// too, on every system (#1518). Where YouTube Music is the choice, or this
// system can't play Spotify itself, there's nothing to tell (#1513).
func TestWebSessionTellsOnce(t *testing.T) {
	hint := locales.PlaybackSpotifyWebSessionHint()
	cases := []struct {
		name      string
		playsHere bool
		mode      settings.SpotifyPlayback
		early     bool // the player is there at the sign-in
		atSignIn  int  // told by the sign-in
		told      int  // told once songs played
	}{
		{"at the sign-in", true, settings.SpotifyPlaybackHere, true, 1, 1},
		{"as a song plays", true, settings.SpotifyPlaybackHere, false, 0, 1},
		{"YouTube Music chosen", true, settings.SpotifyPlaybackMatch, true, 0, 0},
		{"no Spotify in MixMusic here", false, settings.SpotifyPlaybackHere, true, 0, 0},
		{"On Spotify Connect, at the sign-in", false, settings.SpotifyPlaybackConnect, true, 1, 1},
		{"On Spotify Connect, as a song plays", true, settings.SpotifyPlaybackConnect, false, 0, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, accts, p, told := webSessionApp(t, tc.playsHere, tc.mode)
			if tc.early {
				a.goPlayer.Store(p)
			}
			if _, err := accts.SpotifyPasteSPDC(context.Background(), "sp_dc=valid-spdc-token"); err != nil {
				t.Fatal(err)
			}
			if got, want := told(), slices.Repeat([]string{hint}, tc.atSignIn); !slices.Equal(got, want) {
				t.Errorf("at the sign-in, told %q, want %q", got, want)
			}
			a.goPlayer.Store(p)
			playSongs(t, a, 3)
			if got, want := told(), slices.Repeat([]string{hint}, tc.told); !slices.Equal(got, want) {
				t.Errorf("told %q, want %q", got, want)
			}
		})
	}
}

// TestWebSessionToldAcrossRuns has a run after the one that told it play
// Spotify songs from YouTube Music without a word: the data folder keeps
// that the web session was told. Signing out forgets it, and so does the
// next web session's sign-in, which tells again. An episode, which plays
// from neither, tells nothing.
func TestWebSessionToldAcrossRuns(t *testing.T) {
	hint := locales.PlaybackSpotifyWebSessionHint()
	a, accts, p, told := webSessionApp(t, true, settings.SpotifyPlaybackHere)
	if _, err := accts.SpotifyPasteSPDC(context.Background(), "sp_dc=valid-spdc-token"); err != nil {
		t.Fatal(err)
	}
	a.goPlayer.Store(p)
	episode := media.Track{ID: "sp:ep1", Source: media.SourceSpotify,
		Episode: &media.Episode{Show: media.Ref{ID: "sp:sh1", Name: "Show"}}}
	if _, err := (&Player{a: a}).Prepare(context.Background(), episode); err != errSpotifyEpisodeWebSession {
		t.Fatalf("Prepare of an episode = %v, want errSpotifyEpisodeWebSession", err)
	}
	if got := told(); len(got) != 0 {
		t.Fatalf("an episode told %q", got)
	}
	playSongs(t, a, 1)
	if got := told(); !slices.Equal(got, []string{hint}) {
		t.Fatalf("told %q, want the hint once", got)
	}
	a.webSessionTold.Store(false) // as a new run starts
	playSongs(t, a, 2)
	if got := told(); len(got) != 1 {
		t.Errorf("a new run told again: %q", got)
	}
	signOutQuietly(t)
	if err := accts.SpotifyLogout(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a.webSessionToldPath()); !os.IsNotExist(err) {
		t.Errorf("signed out, the file that says it was told stays: %v", err)
	}
	if _, err := accts.SpotifyPasteSPDC(context.Background(), "sp_dc=valid-spdc-token"); err != nil {
		t.Fatal(err)
	}
	if got := told(); !slices.Equal(got, []string{hint, hint}) {
		t.Errorf("the next web session told %q, want the hint again", got)
	}
}

// TestWebSessionPlaysFromYouTube has what follows what plays take a web
// session's Spotify tracks as playing from YouTube Music, where the
// settings choose In MixMusic, which they keep: the player, so that it
// checks AI labels, fetches ahead and plays them in the engine, the
// podcasts, whose episodes can't play, and the track's details. A sign-out
// gives In MixMusic back to them.
func TestWebSessionPlaysFromYouTube(t *testing.T) {
	a, accts, p, _ := webSessionApp(t, true, settings.SpotifyPlaybackHere)
	a.goPlayer.Store(p)
	if _, err := accts.SpotifyPasteSPDC(context.Background(), "sp_dc=valid-spdc-token"); err != nil {
		t.Fatal(err)
	}
	if got := a.settings.Get().SpotifyPlayback; got != settings.SpotifyPlaybackHere {
		t.Errorf("the settings say %q, want %q kept", got, settings.SpotifyPlaybackHere)
	}
	if got := (playerServices{a}).Settings().SpotifyPlays(); got != settings.SpotifyPlaybackMatch {
		t.Errorf("the player's settings play Spotify tracks %q, want %q", got, settings.SpotifyPlaybackMatch)
	}
	if (&Catalog{a: a}).SpotifyEpisodesPlay() {
		t.Error("Spotify's episodes play, with a web session that can't stream")
	}
	if plays, ok := spotifyPlayer(webSong, a.playSettings(a.settings.Get()), nil); ok {
		t.Errorf("the track's details say it plays %q, not from YouTube Music", plays)
	}
	signOutQuietly(t)
	if err := accts.SpotifyLogout(); err != nil {
		t.Fatal(err)
	}
	// Signed out, In MixMusic falls back to the recording anyway.
	if got := (playerServices{a}).Settings().SpotifyPlays(); got != settings.SpotifyPlaybackMatch {
		t.Errorf("signed out, the player's settings play Spotify tracks %q, want %q", got, settings.SpotifyPlaybackMatch)
	}
	if !(&Catalog{a: a}).SpotifyEpisodesPlay() {
		t.Error("signed out, Spotify's episodes say they can't play, rather than ask to sign in")
	}
}

// TestWebSessionEpisodesNeedClientID has a web session's Spotify episodes
// play with no choice of Settings › Playback, On Spotify Connect too, whose
// Web API refuses the session's token (#1514): the player doesn't try one,
// and the notice as one is played says a sign-in with a Client ID plays
// them.
func TestWebSessionEpisodesNeedClientID(t *testing.T) {
	episode := media.Track{ID: "sp:ep1", Source: media.SourceSpotify,
		Episode: &media.Episode{Show: media.Ref{ID: "sp:sh1", Name: "Show"}}}
	for _, mode := range []settings.SpotifyPlayback{settings.SpotifyPlaybackHere, settings.SpotifyPlaybackConnect, settings.SpotifyPlaybackMatch} {
		t.Run(string(mode), func(t *testing.T) {
			a, accts, _, _ := webSessionApp(t, true, mode)
			if _, err := accts.SpotifyPasteSPDC(context.Background(), "sp_dc=valid-spdc-token"); err != nil {
				t.Fatal(err)
			}
			if (&Catalog{a: a}).SpotifyEpisodesPlay() {
				t.Error("Spotify's episodes play, with a web session that can't stream")
			}
			if src, err := (&Player{a: a}).Prepare(context.Background(), episode); err != errSpotifyEpisodeWebSession {
				t.Errorf("Prepare of an episode = (%+v, %v), want errSpotifyEpisodeWebSession", src, err)
			}
		})
	}
	if got, ok := WordsOf(errSpotifyEpisodeWebSession); !ok || got != locales.PodcastsSpotifyWebSession(locales.PodcastsSettingsAccounts()) {
		t.Errorf("the notice says %q, %v", got, ok)
	}
}

// TestPlayerSpotifyPlays is how the player plays Spotify tracks, which the
// windows read for what reaches them (#1516): In MixMusic plays them from
// YouTube Music signed out and with a web session that can't stream, On
// Spotify Connect with such a web session (#1518), and the other choices
// stay.
func TestPlayerSpotifyPlays(t *testing.T) {
	clientID := SpotifyAccount{SignedIn: true, Streaming: true}
	web := SpotifyAccount{SignedIn: true, WebSession: true}
	for _, c := range []struct {
		mode settings.SpotifyPlayback
		sp   SpotifyAccount
		want settings.SpotifyPlayback
	}{
		{settings.SpotifyPlaybackHere, clientID, settings.SpotifyPlaybackHere},
		{settings.SpotifyPlaybackHere, web, settings.SpotifyPlaybackMatch},
		{settings.SpotifyPlaybackHere, SpotifyAccount{}, settings.SpotifyPlaybackMatch},
		{settings.SpotifyPlaybackHere, SpotifyAccount{SignedIn: true, WebSession: true, Streaming: true}, settings.SpotifyPlaybackHere},
		{settings.SpotifyPlaybackConnect, web, settings.SpotifyPlaybackMatch},
		{settings.SpotifyPlaybackConnect, SpotifyAccount{SignedIn: true, WebSession: true, Streaming: true}, settings.SpotifyPlaybackConnect},
		{settings.SpotifyPlaybackConnect, clientID, settings.SpotifyPlaybackConnect},
		{settings.SpotifyPlaybackConnect, SpotifyAccount{}, settings.SpotifyPlaybackConnect},
		{settings.SpotifyPlaybackMatch, clientID, settings.SpotifyPlaybackMatch},
	} {
		if got := PlayerSpotifyPlays(c.mode, c.sp); got != c.want {
			t.Errorf("PlayerSpotifyPlays(%s, %+v) = %s, want %s", c.mode, c.sp, got, c.want)
		}
	}
}

// TestPlaySettingsPhone leaves Pause at volume 0 off for a phone's player,
// where the settings, as from a computer's backup, have it on: the phone
// shows no switch of it (#1568).
func TestPlaySettingsPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		if got := new(App).playSettings(settings.Settings{Playback: settings.Playback{PauseAtZero: true}}).PauseAtZero; got == phone {
			t.Errorf("on a phone %v, the player has Pause at volume 0 %v", phone, got)
		}
	}
}

// TestWebSessionConnectPlaysFromYouTube has a web session's Spotify
// tracks play from YouTube Music at once under On Spotify Connect, which
// the settings keep, rather than try Connect, whose Web API refuses the
// session's token (#1518): the player, and the track's details. A sign-in
// with a Client ID would play them on Connect again.
func TestWebSessionConnectPlaysFromYouTube(t *testing.T) {
	a, accts, p, _ := webSessionApp(t, false, settings.SpotifyPlaybackConnect)
	a.goPlayer.Store(p)
	if _, err := accts.SpotifyPasteSPDC(context.Background(), "sp_dc=valid-spdc-token"); err != nil {
		t.Fatal(err)
	}
	if got := a.settings.Get().SpotifyPlayback; got != settings.SpotifyPlaybackConnect {
		t.Errorf("the settings say %q, want %q kept", got, settings.SpotifyPlaybackConnect)
	}
	if got := (playerServices{a}).Settings().SpotifyPlays(); got != settings.SpotifyPlaybackMatch {
		t.Errorf("the player's settings play Spotify tracks %q, want %q", got, settings.SpotifyPlaybackMatch)
	}
	if plays, ok := spotifyPlayer(webSong, a.sessionSettings(a.settings.Get()), nil); ok {
		t.Errorf("the track's details say it plays %q, not from YouTube Music", plays)
	}
	playSongs(t, a, 1)
}

// TestWebSessionSignOutLeavesSong signs out of a web session while a
// Spotify song plays from its recording: the player goes on with it, not
// loading it again for In MixMusic, which can't play signed out, nor for
// On Spotify Connect (#1518), nor telling of a fallback. A web session's
// sign-in under On Spotify Connect leaves it too.
func TestWebSessionSignOutLeavesSong(t *testing.T) {
	for _, tc := range []struct {
		mode      settings.SpotifyPlayback
		playsHere bool
	}{
		{settings.SpotifyPlaybackHere, true},
		{settings.SpotifyPlaybackConnect, false},
	} {
		t.Run(string(tc.mode), func(t *testing.T) {
			a, accts, p, told := webSessionApp(t, tc.playsHere, tc.mode)
			a.goPlayer.Store(p)
			if _, err := accts.SpotifyPasteSPDC(context.Background(), "sp_dc=valid-spdc-token"); err != nil {
				t.Fatal(err)
			}
			p.PlayTracks([]media.Track{webSong}, 0)
			until(t, "the song plays", func() bool { return p.State().Playing && p.State().Source != nil })
			settled := func() {
				p.Await()
				time.Sleep(300 * time.Millisecond) // a load starts beside the player's loop
				p.Await()
			}
			before, heard := prepared.Load(), len(told())
			signOutQuietly(t)
			if err := accts.SpotifyLogout(); err != nil {
				t.Fatal(err)
			}
			settled()
			if n := prepared.Load() - before; n != 0 {
				t.Errorf("the sign-out prepared the song %d more times", n)
			}
			if got := told(); len(got) != heard {
				t.Errorf("the sign-out told %q", got[heard:])
			}
			if tc.mode != settings.SpotifyPlaybackConnect {
				return
			}
			before = prepared.Load()
			if _, err := accts.SpotifyPasteSPDC(context.Background(), "sp_dc=valid-spdc-token"); err != nil {
				t.Fatal(err)
			}
			settled()
			if n := prepared.Load() - before; n != 0 {
				t.Errorf("the sign-in prepared the song %d more times", n)
			}
		})
	}
}

// TestWebSessionReflagsPlayer has the player follow a sign-in: a Spotify
// song whose recording is explicit is passed over while explicit songs
// are hidden and a web session plays it from that recording, and plays
// again once a sign-in with a Client ID plays it in MixMusic.
func TestWebSessionReflagsPlayer(t *testing.T) {
	a, accts, p, _ := webSessionApp(t, true, settings.SpotifyPlaybackHere)
	if err := a.settings.Update(func(s *settings.Settings) error {
		s.HideExplicit = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	clientID := func() {
		a.spotify.SetToken(spotify.Token{AccessToken: "app-tok", RefreshToken: "app-refresh", Scope: "streaming user-read-private", Expiry: time.Now().Add(time.Hour)})
		a.followSpotifySession()
	}
	clientID()
	a.goPlayer.Store(p)
	a.apply(a.settings.Get())
	other := media.Track{ID: "yt:first", Source: media.SourceYouTube, Title: "First"}
	p.Enqueue([]media.Track{other, webSong})
	skip := func() string {
		p.Await()
		for _, e := range p.State().Queue {
			if e.Track.ID == webSong.ID {
				return e.Skip
			}
		}
		return "not queued"
	}
	if got := skip(); got != "" {
		t.Fatalf("signed in with a Client ID, the song is passed over: %q", got)
	}
	if _, err := accts.SpotifyPasteSPDC(context.Background(), "sp_dc=valid-spdc-token"); err != nil {
		t.Fatal(err)
	}
	if got := skip(); got != player.SkipExplicit {
		t.Errorf("with a web session, the song's explicit recording isn't passed over: %q", got)
	}
	clientID()
	if got := skip(); got != "" {
		t.Errorf("signed in with a Client ID again, the song is still passed over: %q", got)
	}
}

// signOutQuietly has a sign-out of a web session leave the sign-in
// window's cookies alone, as a phone with no web views does: on a
// computer, they're the web view's, which needs the app's loop.
func signOutQuietly(t *testing.T) {
	t.Helper()
	onPhoneWith(t, nil, errors.New("no web views in a test"))
}
