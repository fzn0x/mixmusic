package app

// Skips (#647): the global shortcuts Forward and Back, and the skip
// commands of macOS's Now Playing, move within what plays, as the window's
// arrow keys do: an episode by Settings › Playback › Speed's Skip back and
// Skip forward, anything else by settings.SongSkip.

import (
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/nowplaying"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// skipOf is how far t skips with s: ahead when forward, else back, as a
// negative duration.
func skipOf(s settings.Settings, t media.Track, forward bool) time.Duration {
	back, ahead := settings.SongSkip, settings.SongSkip
	if t.IsEpisode() {
		back, ahead = s.PodcastSkip.Back, s.PodcastSkip.Forward
	}
	if forward {
		return time.Duration(ahead) * time.Second
	}
	return -time.Duration(back) * time.Second
}

// skip moves within what the player plays by its skip: ahead when
// forward, else back.
func (a *App) skip(forward bool) {
	p := a.goPlayer.Load()
	if p == nil {
		return
	}
	cur, ok := p.State().Current()
	if !ok {
		return
	}
	a.skipBy(skipOf(a.settings.Get(), cur.Track, forward))
}

// skipBy moves within what the player plays by d, not before its start.
func (a *App) skipBy(d time.Duration) {
	p := a.goPlayer.Load()
	if p == nil {
		return
	}
	st := p.State()
	if _, ok := st.Current(); !ok || st.Live {
		return
	}
	p.Seek(max(st.Position+d, 0))
}

// controlsSkip is how far the system's controls skip what they show: an
// episode's skips, which macOS's Now Playing offers while one plays, or
// none for anything else.
func controlsSkip(s settings.Settings, np NowPlaying) (back, forward time.Duration) {
	if np.Track == nil || !np.Track.IsEpisode() || np.Live {
		return 0, 0
	}
	return -skipOf(s, *np.Track, false), skipOf(s, *np.Track, true)
}

// skipAsked moves as the system's controls ask: back for a negative
// Request.By.
func (a *App) skipAsked(r nowplaying.Request) {
	if r.By != 0 {
		a.skipBy(r.By)
	}
}
