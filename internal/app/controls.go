package app

// The system's media controls show what MixMusic's own audio engine plays,
// which they control: a Spotify device shows there what it plays itself.

import (
	"errors"
	"log"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/nowplaying"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// controls shows what MixMusic's own audio engine plays in the system's
// media controls, and passes on what they ask, as the media keys do.
type controls struct {
	mu sync.Mutex
	c  *nowplaying.Controls
	// tried is set once MixMusic reached for the system's controls.
	tried bool
	// native is set while the engine has the player's track.
	native bool
	// waits is set on a phone while the player's track waits for the
	// network, and as it then loads: the engine may have no track yet, as
	// once MixMusic opened, and a phone keeps MixMusic running in the
	// background for what its controls show alone (#1590).
	waits bool
	np    NowPlaying
	at    time.Time // when np came
	// covers hands the controls the covers of the artwork store, once
	// they're reached.
	covers *controlsCovers
	// lines follows the line sung now of the track playing, and sung is
	// what it told last (sungline.go).
	lines *sungTracker
	sung  sungNow
}

// controlCommands are the player's commands for what the system's
// controls ask without a value.
var controlCommands = map[nowplaying.Command]Command{
	nowplaying.Play:     CommandPlay,
	nowplaying.Pause:    CommandPause,
	nowplaying.Toggle:   CommandToggle,
	nowplaying.Next:     CommandNext,
	nowplaying.Previous: CommandPrevious,
}

// setNative tells whether MixMusic's own audio engine has the player's
// track, from its load to its stop.
func (a *App) setNative(on bool) {
	a.controls.mu.Lock()
	a.controls.native = on
	a.controls.mu.Unlock()
	a.showControls()
	a.followSung()
}

// setSung takes the line sung now, as the controls' tracker follows it.
func (a *App) setSung(now sungNow) {
	a.controls.mu.Lock()
	a.controls.sung = now
	a.controls.mu.Unlock()
	a.showControls()
}

// reportControls takes what the player plays.
func (a *App) reportControls(np NowPlaying) {
	a.controls.mu.Lock()
	a.controls.take(np, time.Now())
	a.controls.mu.Unlock()
	a.showControls()
	a.followSung()
}

// showControls shows the engine's track in the system's controls, or
// nothing when the engine has none, nor a phone one that waits. It reaches for the controls the first
// time it has one.
func (a *App) showControls() {
	c := &a.controls
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.has() {
		a.reachControls()
	}
	if c.c == nil {
		return
	}
	info := c.shown()
	if info != nil {
		// An episode's skips, which macOS's Now Playing offers (#647).
		info.SkipBack, info.SkipForward = controlsSkip(a.settings.Get(), c.np)
		info.Line, info.Lyrics, info.LineIn = mediaLine(c.sung, info.ID, a.settings.Get().Desktop)
		// A station is no song to like (#924).
		if controlsLike && c.np.Track.Source != media.SourceRadio {
			info.Likeable, info.Liked = true, a.IsLiked(info.ID)
		}
	}
	c.c.Show(info)
}

// reachControls reaches for the system's controls, the first time it is
// called. The lock of a.controls is held, and let go meanwhile.
func (a *App) reachControls() {
	c := &a.controls
	if c.c != nil || c.tried {
		return
	}
	c.tried = true
	c.mu.Unlock()
	open := a.opts.Controls
	if open == nil {
		open = func(handle func(nowplaying.Request)) (*nowplaying.Controls, error) {
			return nowplaying.Open(handle, mygo.RunOnMain)
		}
	}
	ctl, err := open(a.controlsAsked)
	c.mu.Lock()
	switch {
	case err == nil:
		c.c = ctl
		c.c.SetWords(controlsWords())
		c.covers = a.newControlsCovers(a.showControls)
	case !errors.Is(err, nowplaying.ErrUnsupported):
		log.Printf("mixmusic: the system's media controls: %v", err)
	}
}

// controlsSpeak is set where the system's controls say words of MixMusic's
// own beside what plays: Android's, in the notification of the music and in
// its settings, which name the notification's channel. Tests set it.
var controlsSpeak = runtime.GOOS == "android"

// controlsLike is set where the system's controls have a heart, which likes
// the track that plays: Android's, in the notification of the music and where
// else its session shows (#1922). Tests set it.
var controlsLike = runtime.GOOS == "android"

// followLikes keeps the heart of the system's controls as the library has the
// track, wherever it is liked.
func (a *App) followLikes() {
	if controlsLike {
		a.library.Watch(a.showControls)
	}
}

// controlsWords are the words of the system's controls, in the app's
// language.
func controlsWords() nowplaying.Words {
	return nowplaying.Words{
		Channel:  locales.NotificationChannelPlayback(),
		Previous: locales.PlayerPrevious(),
		Play:     locales.PlayerPlay(),
		Pause:    locales.PlayerPause(),
		Next:     locales.PlayerNext(),
		Like:     locales.PlayerLike(),
		Unlike:   locales.PlayerUnlike(),
	}
}

// nameControls has the system's controls say their words in the app's
// language, as it changes. It reaches for them even if nothing has played:
// Android keeps the channel MixMusic made the last time it ran, and its name.
func (a *App) nameControls() {
	c := &a.controls
	c.mu.Lock()
	defer c.mu.Unlock()
	if controlsSpeak {
		a.reachControls()
	}
	if c.c != nil {
		c.c.SetWords(controlsWords())
	}
}

// take takes what the player plays, reported at at. c.mu is held.
func (c *controls) take(np NowPlaying, at time.Time) {
	c.np, c.at = np, at
	c.waits = onPhone && (np.Waiting || c.waits && np.Loading)
}

// has tells whether the system's controls have a track to show. c.mu is
// held.
func (c *controls) has() bool { return (c.native || c.waits) && c.np.Track != nil }

// shown is what the system's controls show: the engine's track, with its
// cover once the artwork store has it, or nil. c.mu is held.
func (c *controls) shown() *nowplaying.Info {
	if !c.has() {
		return nil
	}
	info := controlsInfo(c.np, c.at)
	if c.covers != nil {
		info.Cover, info.CoverFile = c.covers.get(info.Artwork)
	}
	return info
}

// controlsInfo is what np shows in the system's controls, reported at at.
func controlsInfo(np NowPlaying, at time.Time) *nowplaying.Info {
	t := np.Track
	info := &nowplaying.Info{
		ID:       t.ID,
		Title:    t.Title,
		Artwork:  controlsArtwork(t.Artwork),
		Duration: time.Duration(np.DurationMs) * time.Millisecond,
		Position: time.Duration(np.PositionMs) * time.Millisecond,
		At:       at,
		Playing:  np.plays(),
		Waiting:  np.Waiting,
		Volume:   np.Volume,
		Rate:     np.speed(),
	}
	switch {
	case np.Live:
		// A live stream has no length, and no seeking: the controls show
		// how long it played.
		info.Duration = 0
	case info.Duration <= 0:
		info.Duration = time.Duration(t.DurationMs) * time.Millisecond
	}
	for _, artist := range t.Artists {
		info.Artists = append(info.Artists, artist.Name)
	}
	if t.Album != nil {
		info.Album = t.Album.Name
	}
	return info
}

// setSpeed keeps speed, as the system's controls ask it, as the speed of
// the kind of track they show, which the player takes in: the podcasts'
// for an episode, else the songs'. They ask the rate heard, which a sound
// mood's tape shifts: the speed set is it over the shift.
func (a *App) setSpeed(speed float64) {
	a.controls.mu.Lock()
	episode := a.controls.np.Track != nil && a.controls.np.Track.IsEpisode()
	a.controls.mu.Unlock()
	st := a.settings.Get()
	kept := &st.SongSpeed
	if episode {
		kept = &st.PodcastSpeed
	}
	if speed = settings.CleanSpeed(speed / a.moodShift()); speed == *kept {
		return
	}
	*kept = speed
	if _, err := (&Preferences{a}).Set(st); err != nil {
		log.Printf("mixmusic: keeping the speed: %v", err)
	}
}

// controlsAsked does what the system's controls ask.
func (a *App) controlsAsked(r nowplaying.Request) {
	switch r.Command {
	case nowplaying.Raise:
		a.showMain()
	case nowplaying.Seek:
		a.command(PlayerCommand{Command: CommandSeek, Value: ms(r.Position)})
	case nowplaying.Skip:
		a.skipAsked(r)
	case nowplaying.SetVolume:
		a.command(PlayerCommand{Command: CommandVolume, Value: r.Volume})
	case nowplaying.SetRate:
		a.setSpeed(r.Rate)
	case nowplaying.Like:
		// The heart it was asked with tells of the like itself.
		if p := a.goPlayer.Load(); p != nil {
			a.likeGoPlayer(p, nil)
		}
	default:
		if c, ok := controlCommands[r.Command]; ok {
			a.command(PlayerCommand{Command: c})
		}
	}
}

// linesInControls tells whether the system's media controls show the line
// sung now: as Show lyrics in media controls has it on a computer, and Show
// lyrics in the notification on a phone (#1814).
func linesInControls(set settings.Desktop) bool {
	if onPhone {
		return set.NotificationLyrics
	}
	return set.MediaLyrics
}

// lineApart is set where the system's media controls take the line beside the
// title and the artist: Android's show it in place of the title, while the
// scrobbler apps, the cars and the headphones that read the two get the
// track's own (#1814). Tests set it.
var lineApart = runtime.GOOS == "android"

// mediaLine is what the system's media controls show of the line sung
// now, of the track id: nothing while the setting is off, for another
// track than the one followed, and for lyrics whose source asks for a
// linked credit, which the controls can't show: those tracks keep their
// plain title and artist. On a phone, the lyrics of a source that asks for
// none stand in for them, where one has some (controlsLyrics).
func mediaLine(now sungNow, id string, set settings.Desktop) (line, lyrics string, in nowplaying.LineIn) {
	in = nowplaying.LineInArtist
	switch {
	case lineApart:
		in = nowplaying.LineApart
	case set.MediaLyricsIn == settings.MediaLyricsTitle:
		in = nowplaying.LineInTitle
	}
	if !linesInControls(set) || now.Track != id || now.Credit {
		return "", "", in
	}
	return now.Line, now.Lyrics, in
}
