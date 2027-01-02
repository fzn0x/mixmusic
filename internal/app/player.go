package app

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/volume"
	"github.com/fzn0x/mixmusic/locales"
)

// PlaybackMode is how a track plays.
type PlaybackMode string

const (
	// PlaybackStream plays the track in MixMusic's audio engine, from Url.
	PlaybackStream PlaybackMode = "stream"
	// PlaybackConnect plays the track on a Spotify Connect device.
	PlaybackConnect PlaybackMode = "connect"
	// PlaybackSpotify plays the track in MixMusic, as a Spotify device of
	// its own, with Spotify's Web Playback SDK.
	PlaybackSpotify PlaybackMode = "spotify"
)

// PlaybackSource tells the player how to play a track.
type PlaybackSource struct {
	Mode PlaybackMode `json:"mode"`
	// URL is the audio of a stream.
	URL string `json:"url,omitempty"`
	// SurroundURL is the 5.1 surround audio of a stream, when YouTube has
	// some, which plays in its place while the settings ask for 5.1.
	SurroundURL string `json:"surroundUrl,omitempty"`
	// AudioTracks are the audio tracks of the video of a stream, when it
	// has more than one and YouTube told them, the original first, and
	// AudioTrack the ID of the one that plays (#663).
	AudioTracks []player.AudioTrack `json:"audioTracks,omitempty"`
	AudioTrack  string              `json:"audioTrack,omitempty"`
	// Track is the track that plays: for a Spotify track played from
	// YouTube Music, its recording there.
	Track media.Track `json:"track"`
	// Cached is set when the audio plays from the cache, without the
	// network.
	Cached bool `json:"cached,omitempty"`
	// Live is set for the stream of a live video, as it goes on, which the
	// engine plays from near its live edge: it has no length, can't seek,
	// and isn't cached.
	Live bool `json:"live,omitempty"`
	// File is set when the audio is a file of this computer that plays in
	// place of the track's stream (#680): the one the user chose for it,
	// or the one that stood in for a stream that failed. Track is the
	// track asked for, not a file's.
	File bool `json:"file,omitempty"`
	// NoCache is set when the track's source forbids keeping its audio or
	// offline record in the offline cache.
	NoCache bool `json:"noCache,omitempty"`
}

// Player prepares tracks for the player of the main window, controls
// Spotify Connect devices, and relays the player's state and commands
// between windows.
type Player struct{ a *App }

// Prepare finds how to play a track: the URL of its audio, found ahead so
// that errors such as YouTube refusing it show before playback starts, a
// Spotify Connect device, or Spotify in MixMusic. A track the user chose a
// file of this computer for plays from that file, in the engine, while it
// is there as it was chosen (#680).
//
// While the network is known to be gone, a Spotify track that plays
// through Spotify plays from its download, or the offline cache, instead,
// or can't play: no Spotify device would play it.
func (p *Player) Prepare(ctx context.Context, track media.Track) (PlaybackSource, error) {
	if track.Source == media.SourceRadio {
		return p.a.prepareRadio(ctx, track)
	}
	if track.Source == media.SourceFile {
		return p.a.prepareFile(ctx, track)
	}
	// A plugin's source of music plays in the engine, or from its
	// recording (#918).
	if track.Source.FromPlugin() {
		return p.PrepareStream(ctx, track)
	}
	if src, ok := p.a.ownSource(ctx, track); ok {
		return src, nil
	}
	if apiSource(track.Source) {
		return p.a.prepareSourced(ctx, track)
	}
	if track.Source == media.SourceSpotify {
		// A web session that can't stream plays Spotify's episodes no
		// way, On Spotify Connect neither, whose Web API refuses its token
		// (#1514): it says so at once, rather than try Connect and fall
		// back to YouTube Music, which has no recording of them (#1516).
		// Soloist, signed in on its own, plays them whatever the session.
		mode := soloistOr(p.a.settings.Get().SpotifyPlays())
		if track.IsEpisode() && p.a.webSessionCantStream() && mode != settings.SpotifyPlaybackSoloist {
			return PlaybackSource{}, errSpotifyEpisodeWebSession
		}
		// Its songs play from YouTube Music at once, under On Spotify
		// Connect too, rather than after Connect refuses it (#1518).
		if fromSpotify(mode) && p.a.webSessionCantStream() {
			if p.a.webSessionHidesSpotify(mode) {
				p.a.tellWebSessionPlays()
			}
			return p.PrepareStream(ctx, track)
		}
		if mode == settings.SpotifyPlaybackConnect || mode == settings.SpotifyPlaybackHere || mode == settings.SpotifyPlaybackSoloist {
			if p.a.offline() {
				if p.a.playsOffline(track) {
					return p.PrepareStream(ctx, track)
				}
				return PlaybackSource{}, player.ErrOffline
			}
			if mode == settings.SpotifyPlaybackConnect {
				return PlaybackSource{Mode: PlaybackConnect, Track: track}, nil
			}
			return PlaybackSource{Mode: PlaybackSpotify, Track: track}, nil
		}
	}
	return p.PrepareStream(ctx, track)
}

// PrepareStream finds the audio of a track to play in the engine, whatever
// the settings say of Spotify tracks: those play from their recording on
// YouTube Music. The player falls back to it when no Spotify device can
// play. It keeps how loud YouTube measured the track, or asks, for the
// engine to play it at an even loudness: a live stream has no measure.
// It tells the 5.1 surround audio of the track too, when YouTube has some.
// The downloads are told whether the video it found is live, as one
// doesn't download.
//
// A track downloaded plays from its download, without the network, also
// while it answers, in stereo: downloads hold no 5.1 audio. While the
// network is known to be gone, a Spotify track plays from its recording
// only when it was found before: searching for it would wait for the
// network.
//
// A video of several audio tracks plays in the one the user chose for the
// entry, else in the settings' Audio language when it has one in it, else
// in its original (trackKey): its address is the audio key of the track
// that plays.
func (p *Player) PrepareStream(ctx context.Context, track media.Track) (PlaybackSource, error) {
	if track.Source == media.SourceRadio {
		return p.a.prepareRadio(ctx, track)
	}
	if track.Source == media.SourceFile {
		return p.a.prepareFile(ctx, track)
	}
	if src, ok := p.a.ownSource(ctx, track); ok {
		return src, nil
	}
	if apiSource(track.Source) {
		if src, err := p.a.prepareSourced(ctx, track); !errors.Is(err, errPlaysRecording) {
			return src, err
		}
	}
	if track.Source == media.SourceSpotify && track.IsEpisode() {
		// Spotify Soloist plays them whatever the session: a Client ID
		// wouldn't help one that failed there.
		if p.a.webSessionCantStream() && soloistOr(p.a.settings.Get().SpotifyPlays()) != settings.SpotifyPlaybackSoloist {
			return PlaybackSource{}, errSpotifyEpisodeWebSession
		}
		return PlaybackSource{}, errSpotifyEpisode
	}
	// A download plays, but in another audio track than the one the user
	// chose for the entry.
	if k, ok := p.a.downloads.Lookup(track.ID); ok && p.a.downloadPlays(ctx, k.Audio) {
		p.learnLoudness(k.Audio)
		src := PlaybackSource{Mode: PlaybackStream, URL: streamURL(k.Audio), Track: k.Track, Cached: true}
		p.a.knownTracks(&src, k.Audio)
		return src, nil
	}
	var yt media.Track
	if p.a.offline() {
		known, ok := p.a.matcher.Matched(track)
		if !ok {
			return PlaybackSource{}, player.ErrOffline
		}
		yt = known
	} else {
		found, err := p.a.matcher.Match(ctx, track)
		if err != nil {
			return PlaybackSource{}, p.a.offlineErr(ctx, err)
		}
		yt = found
	}
	_, videoID, err := media.ParseID(yt.ID)
	if err != nil {
		return PlaybackSource{}, err
	}
	key := videoID
	if want := p.a.wantedTrack(ctx); want != "" {
		key = p.a.trackKey(ctx, videoID, want)
	}
	src := PlaybackSource{Mode: PlaybackStream, URL: streamURL(key), Track: yt}
	offline := p.a.offline()
	// Data saver sets aside the 5.1 audio that isn't held.
	aside := func() bool { return p.a.surroundAside(p.a.settings.Get()) }
	// The stereo audio of its recording may be downloaded for another
	// track.
	downloaded := p.a.downloads.Snapshot().HasVideo(key)
	stereo := downloaded || p.a.cache.Has(key)
	if cachedSurround := p.a.cache.Has(stream.SurroundKey(key)); cachedSurround || stereo {
		surround := p.a.settings.Get().Surround
		until := time.Now().Add(surroundWait)
		if !surround || !cachedSurround {
			if s, signedOut, ok := p.better(ctx, until, track, key); ok {
				return p.found(src, videoID, s, signedOut), nil
			}
		}
		if stereo && !downloaded {
			// As its stream was, once that is kept: the engine may hold it.
			_, mime, _ := p.a.cache.Find(key)
			src.URL = streamIn(key, p.a.cache.QualityOf(key), mime)
		}
		if cachedSurround {
			src.SurroundURL = surroundStreamURL(key)
		}
		// With 5.1 on, a track held in stereo plays its 5.1 audio when
		// YouTube has some, which takes asking it while the network
		// answers, for up to surroundWait: else it plays what is held,
		// and the answer, which comes on, is there for its next play.
		if surround && !cachedSurround && !offline && !aside() {
			ask, cancel := context.WithDeadline(ctx, until)
			if s, err := p.a.resolveStream(ask, key); err == nil && s.Surround != nil {
				src.SurroundURL = surroundStreamURL(key)
			}
			cancel()
		}
		// It plays without the network when the audio it plays is held.
		if surround && src.SurroundURL != "" {
			src.Cached = cachedSurround
		} else {
			src.Cached = stereo
		}
		// A track cached before MixMusic kept measures gets one now.
		p.learnLoudness(key)
		p.a.knownTracks(&src, key)
		return src, nil
	}
	// A stream found before plays without the network, as the engine may
	// hold its audio already; yt-dlp needs the network to find one.
	if p.a.resolver.Fresh(key) {
		live := p.a.resolver.Live(key)
		p.a.downloads.SetLive(videoID, live)
		if live {
			return liveSource(src, videoID), nil
		}
		// Resolve gives what it found at once.
		if s, err := p.a.resolver.Resolve(ctx, key); err == nil {
			key = stream.AudioKey(videoID, s.Track)
			src.URL = streamIn(key, s.Quality, s.MimeType)
			if s.Surround != nil && !aside() {
				src.SurroundURL = surroundStreamURL(key)
			}
			withTracks(&src, s)
		}
		// Its measure was kept as it was found, else it is asked for now.
		p.learnLoudness(key)
		return src, nil
	}
	if offline {
		return PlaybackSource{}, player.ErrOffline
	}
	var s stream.Stream
	signedOut := false
	if player.PlaysNow(ctx) {
		s, signedOut, err = p.a.resolveFirst(ctx, key)
	} else {
		s, err = p.a.resolveStream(ctx, key)
	}
	if err != nil {
		return PlaybackSource{}, err
	}
	return p.found(src, videoID, s, signedOut), nil
}

// found is src as s plays, a stream found of a video, signed out as a track
// starts (ResolveFirst) or not.
func (p *Player) found(src PlaybackSource, videoID string, s stream.Stream, signedOut bool) PlaybackSource {
	p.a.downloads.SetLive(videoID, s.Live)
	if s.Live {
		return liveSource(src, videoID)
	}
	// Asked for in a language, the stream found tells the very track.
	key := stream.AudioKey(videoID, s.Track)
	src.URL = streamIn(key, s.Quality, s.MimeType)
	withTracks(&src, s)
	switch {
	case signedOut:
		// It starts with the stream found signed out, which plays to its
		// end from a path of its own: the one found as the account, as it
		// is found on, is the next play's, in 5.1 when YouTube has some
		// (#955).
		src.URL = signedOutURL(key)
	case s.Surround != nil && !p.a.surroundAside(p.a.settings.Get()):
		src.SurroundURL = surroundStreamURL(key)
	}
	if s.Measured {
		p.a.loudness.keep(key, s.Loudness)
	} else {
		// yt-dlp tells no loudness: YouTube's player API does, while
		// YouTube holds yt-dlp's stream back.
		p.a.loudness.learn(key)
	}
	return src
}

// surroundWait bounds how long a track cached in stereo waits, with 5.1
// on, for YouTube to tell whether it has 5.1 audio.
var surroundWait = 3 * time.Second

// liveSource is src as the live stream of a video, which the engine opens
// at its own address.
func liveSource(src PlaybackSource, videoID string) PlaybackSource {
	src.Live = true
	src.URL = schemeURL(streamScheme) + strings.TrimPrefix(stream.LivePath(videoID), "/")
	return src
}

// learnLoudness asks YouTube how loud a video MixMusic holds the audio of
// is, unless the book knows, or the network is gone: the engine would wait
// for an answer that can't come.
func (p *Player) learnLoudness(videoID string) {
	if p.a.online != nil && p.a.online.Offline() {
		return
	}
	p.a.loudness.learn(videoID)
}

// StreamFailure tells why the audio of a track, the recording PrepareStream
// returned, failed to load: in plain words, which the windows say in their
// language, or nil when its audio arrived, and the engine could not play
// it.
func (p *Player) StreamFailure(track media.Track) error {
	_, videoID, err := media.ParseID(track.ID)
	if err != nil {
		return nil
	}
	return engineWords(p.a.proxy.Fault(videoID))
}

// ForgetMatch drops the YouTube Music recording found for a Spotify track,
// so that the next play searches again. A track downloaded downloads
// again, as its new match, and the player no longer skips the track for
// the label of the recording it drops.
func (p *Player) ForgetMatch(trackID string) error {
	if err := p.a.matcher.Forget(trackID); err != nil {
		return err
	}
	p.a.downloads.Rematch(trackID)
	if gp := p.a.goPlayer.Load(); gp != nil {
		gp.ForgetLabel(trackID)
	}
	return nil
}

// streamURL is the address of a video's audio, which the engine opens.
func streamURL(videoID string) string {
	return schemeURL(streamScheme) + strings.TrimPrefix(stream.Path(videoID), "/")
}

// signedOutURL is streamURL of the stream found signed out that a track
// started with (stream.SignedOutPath).
func signedOutURL(videoID string) string {
	return schemeURL(streamScheme) + strings.TrimPrefix(stream.SignedOutPath(videoID), "/")
}

// Report tells the app what the player plays, for the tray, the main
// window's title, notifications, the system's media controls, Discord and
// Last.fm.
func (p *Player) Report(np NowPlaying) {
	p.a.mu.Lock()
	prev := p.a.nowPlaying
	p.a.nowPlaying = np
	started := p.a.startOf(np)
	tray := p.a.tray
	bar := p.a.taskbar
	p.a.mu.Unlock()
	s := p.a.settings.Get()
	p.a.scrobble(np)
	p.a.keepPosition(np)
	// A private session keeps the plays from YouTube Music and Discord
	// (private.go).
	p.a.reportWatchtime(np, s.YouTubeHistory && !s.Private.CoversPlays())
	p.a.presence.update(s.Desktop, privateNow(s, np))
	p.a.reportOverlay(np)
	p.a.reportControls(np)
	if bar != nil {
		bar.Show(np.plays(), np.Track != nil)
	}

	if tip := trayTip(np); tray != nil && tip != trayTip(prev) {
		tray.SetToolTip(tip)
	}
	if windowTitle(np, s.ShowInTitle) != windowTitle(prev, s.ShowInTitle) {
		p.a.retitle()
	}
	if started && s.ReadTracks {
		said := trackSaid(*np.Track)
		p.a.sayNext(func() { p.a.sayInFront(said) })
	}
	// A phone's media notification shows the track already, as its lock
	// screen does (internal/nowplaying): a second one adds nothing (#1304).
	if started && s.Notifications && !onPhone && !p.a.playingInFront() {
		go p.a.notifyTrack(*np.Track)
	}
}

// startOf reports whether np tells that a track started: it sounds, no
// longer loading, and it isn't the track whose start was told last. A
// track is reported loading first, then playing, so it is the second
// report that tells it started; paused and played again, it didn't start
// again. Nothing playing at all forgets the track, which starts again
// when played again. a.mu guards it.
func (a *App) startOf(np NowPlaying) bool {
	switch {
	case np.Track == nil:
		a.started = ""
		return false
	case !np.Playing || np.Loading || np.Track.ID == a.started:
		return false
	}
	a.started = np.Track.ID
	return true
}

// command has the player do what the tray, the media keys, the system's
// media controls or a deep link ask.
func (a *App) command(cmd PlayerCommand) {
	if p := a.goPlayer.Load(); p != nil {
		a.commandGoPlayer(p, cmd)
	}
}

// trayTip is the tray's tooltip for what plays. Windows cuts tooltips at
// 127 characters.
func trayTip(np NowPlaying) string { return cut(playingLine(np), 120) }

// windowTitle is the main window's title: what plays, unless the settings
// keep it to MixMusic's name.
func windowTitle(np NowPlaying, show bool) string {
	if !show {
		return "MixMusic"
	}
	return cut(playingLine(np), 256)
}

// playingLine names what plays, as the tray's tooltip and the main
// window's title show it: "One More Time - Daft Punk", after "Paused: "
// while it's paused, or "MixMusic" with nothing to play.
func playingLine(np NowPlaying) string {
	if np.Track == nil {
		return "MixMusic"
	}
	line := oneLine(np.Track.Title)
	if line == "" {
		return "MixMusic"
	}
	if artists := oneLine(np.Track.ArtistNames()); artists != "" {
		line += " - " + artists
	}
	if !np.plays() {
		line = locales.TrayPaused(line)
	}
	return line
}

// oneLine is s as a title shows it, on one line: valid UTF-8, macOS taking
// no title that isn't, with control characters, line breaks among them, as
// spaces, and no runs of spaces. The marks that turn the direction of the
// text after them go, so that a title can't turn its artists around.
func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r):
			return ' '
		// The embeddings and overrides, then the isolates.
		case r >= '\u202a' && r <= '\u202e', r >= '\u2066' && r <= '\u2069':
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "�"))
	return strings.Join(strings.Fields(s), " ")
}

// cut cuts s to n characters at most, the last of them an ellipsis.
func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// showNote shows a notification; tests, which run no MyGo loop for it to
// wait for, replace it.
var showNote = (*mygo.Notification).Show

// notifyTrack shows a notification of the track that started, with its
// cover once it loaded, unless another track started meanwhile
// (trackNote).
func (a *App) notifyTrack(t media.Track) {
	opts, ok := a.trackNote(t)
	if !ok {
		return
	}
	n := mygo.NewNotification(opts)
	n.OnClick(a.showMain)
	if err := showNote(n); err != nil && !errors.Is(err, mygo.ErrNotificationsDenied) {
		log.Printf("mixmusic: notification: %v", err)
	}
}

// notifyLiked tells that the track that plays joined the liked songs, or
// left them, while neither the main window nor the mini player is in
// front: liked from elsewhere, as by a global shortcut, nothing else
// shows it.
func (a *App) notifyLiked(t media.Track, liked bool) {
	title, body := likedNote(t, liked)
	a.notifyRated("liked", title, body)
}

// notifyDisliked tells that the track that plays was disliked, or no
// longer, while neither the main window nor the mini player is in front,
// as notifyLiked does.
func (a *App) notifyDisliked(t media.Track, disliked bool) {
	title, body := dislikedNote(t, disliked)
	a.notifyRated("disliked", title, body)
}

// notifyRated shows the notification id of a track liked or disliked from
// outside MixMusic's windows, unless one that shows it is in front.
func (a *App) notifyRated(id, title, body string) {
	if !a.settings.Get().Notifications || a.inFront() {
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{ID: id, Title: title, Body: body, Silent: true})
	n.OnClick(a.showMain)
	if err := showNote(n); err != nil && !errors.Is(err, mygo.ErrNotificationsDenied) {
		log.Printf("mixmusic: notification: %v", err)
	}
}

// likedNote is what the notification of a track liked, or no longer,
// says.
func likedNote(t media.Track, liked bool) (title, body string) {
	title = locales.NotifyUnliked()
	if liked {
		title = locales.NotifyLiked()
	}
	return title, noteBody(t)
}

// dislikedNote is what the notification of a track disliked, or no
// longer, says.
func dislikedNote(t media.Track, disliked bool) (title, body string) {
	title = locales.NotifyUndisliked()
	if disliked {
		title = locales.NotifyDisliked()
	}
	return title, noteBody(t)
}

// noteBody names a track in a notification: its title and artists.
func noteBody(t media.Track) string {
	body := t.Title
	if artists := t.ArtistNames(); artists != "" {
		body += " - " + artists
	}
	return body
}

// Devices returns the user's Spotify Connect devices.
func (p *Player) Devices(ctx context.Context) ([]spotify.Device, error) {
	return p.a.spotify.Devices(ctx)
}

// ConnectPlay plays a Spotify track, or a podcast's episode, on the
// Spotify Connect device of the settings, or the active one, from
// positionMs.
func (p *Player) ConnectPlay(ctx context.Context, track media.Track, positionMs int) error {
	_, _, err := media.ParseID(track.ID)
	if err != nil || track.Source != media.SourceSpotify {
		return errors.New("only Spotify tracks play on Spotify Connect")
	}
	device := p.a.settings.Get().SpotifyDevice
	err = p.a.spotify.Play(ctx, device, []string{spotify.TrackURI(track)}, positionMs)
	var apiErr *spotify.APIError
	if errors.As(err, &apiErr) && apiErr.Status == 404 && device == "" {
		// No device is active: wake up the first one that takes commands.
		devices, derr := p.a.spotify.Devices(ctx)
		if derr != nil {
			return err
		}
		for _, d := range devices {
			if !d.Restricted {
				return p.a.spotify.Play(ctx, d.ID, []string{spotify.TrackURI(track)}, positionMs)
			}
		}
	}
	return err
}

// playHereRetry is how long PlayHere waits before asking Spotify again.
var playHereRetry = time.Second

// PlayHere plays a Spotify track, or a podcast's episode, from positionMs
// on the device of the Web Playback SDK, MixMusic's own, by its ID, and
// the Spotify tracks and episodes ahead after it, which the device goes
// on to by itself: up to the first that isn't one, so that it plays none
// but those, in their order. Spotify may not know a device that just
// connected for a moment, so it asks again a few times.
func (p *Player) PlayHere(ctx context.Context, deviceID string, track media.Track, positionMs int, ahead ...media.Track) error {
	_, _, err := media.ParseID(track.ID)
	if err != nil || track.Source != media.SourceSpotify {
		return errors.New("only Spotify tracks play with Spotify")
	}
	uris := []string{spotify.TrackURI(track)}
	for _, t := range ahead {
		if _, _, err := media.ParseID(t.ID); err != nil || t.Source != media.SourceSpotify {
			break
		}
		uris = append(uris, spotify.TrackURI(t))
	}
	for try := 0; ; try++ {
		err = p.a.spotify.Play(ctx, deviceID, uris, positionMs)
		var apiErr *spotify.APIError
		if try == 4 || !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
			return err
		}
		select {
		case <-time.After(playHereRetry):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// ConnectPause pauses the Spotify Connect device.
func (p *Player) ConnectPause(ctx context.Context) error {
	return p.a.spotify.Pause(ctx, p.a.settings.Get().SpotifyDevice)
}

// ConnectResume resumes the Spotify Connect device.
func (p *Player) ConnectResume(ctx context.Context) error {
	return p.a.spotify.Resume(ctx, p.a.settings.Get().SpotifyDevice)
}

// ConnectSeek moves the Spotify Connect device to positionMs.
func (p *Player) ConnectSeek(ctx context.Context, positionMs int) error {
	return p.a.spotify.Seek(ctx, p.a.settings.Get().SpotifyDevice, positionMs)
}

// ConnectVolume sets the volume of the Spotify Connect device to the
// player's volume v, from 0 to 1: the percentage earlier versions sent for
// the same loudness of MixMusic's own player, on the curve of the settings,
// so that a Spotify track on a device keeps its balance against a YouTube
// Music one.
func (p *Player) ConnectVolume(ctx context.Context, v float64) error {
	s := p.a.settings.Get()
	return p.a.spotify.SetVolume(ctx, s.SpotifyDevice, connectPercent(s.VolumeCurve, v))
}

// connectPercent is the percentage of a Spotify Connect device's volume
// the volume v is sent as on curve c.
func connectPercent(c volume.Curve, v float64) int { return int(c.Share(v)*100 + 0.5) }

// ConnectState returns what the Spotify Connect device plays, or nil when
// no device is active.
func (p *Player) ConnectState(ctx context.Context) (*spotify.PlaybackState, error) {
	return p.a.spotify.State(ctx)
}
