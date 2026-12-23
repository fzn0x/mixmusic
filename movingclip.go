package main

// The clips of albums' moving covers on the now playing page (#569). With
// Show moving covers on and a plugin that gives albums' clips
// (internal/app/albumclips.go), the sleeve loops the clip of the album
// that plays, muted and cut to fill its square, wherever the track
// plays: a loop follows no clock. It plays in the loop mode of the page
// of the picture of music videos (video.go, public/video.js), whose web
// view, link and fade it shares, and pauses with the music.
//
// The picture of a music video wins, and nothing shows while the mini
// player is open. The cover shows until the clip's first frame, and on any
// failure: a clip that didn't play is tried once more, of another
// rendition, then the track keeps its cover until MixMusic starts again.
// While the desktop asks for less motion, a button plays it.
//
// A song's own clip, as Spotify's Canvas, which a plugin gives (#635),
// loops so too, before its album's (internal/app/songclips.go).

import (
	"context"
	"log"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// movingClips is what the window keeps of the clips of the tracks played,
// by their IDs: the clip that didn't play, which the next ask leaves out,
// those whose clips failed twice, which keep their covers, and those the
// user asked to play while the desktop asks for less motion.
type movingClips struct {
	failed         map[string]string
	broken, played map[string]bool
	// sources names the sources of clips the frame before asked
	// (followClipSources).
	sources string
}

// clipKey is the key of what fetch got of the clip of track id.
func clipKey(id string) string { return "clip:" + id }

// clipSleeve builds the sleeve of t, size wide, as the clip of its song or
// its album that loops, and reports whether it did: not while the clip is
// looked for, nor before a frame told the window's pixels, nor for a
// track of none.
func (s *shell) clipSleeve(t media.Track, size float32) bool {
	m := &s.moving.clips
	s.followPicture()
	// Made again as a plugin that gives clips starts or stops.
	s.followPlugins(s.svc.Player.ClipSources)
	if !s.set.MovingCovers || !s.svc.Player.HasClips() || m.broken[t.ID] || s.pixelScale <= 0 || s.videoProblem() != "" || s.svc.System.MiniPlayerOpen() {
		return false
	}
	s.followClipSources()
	// Out of sight, no clip is looked for, nor a web view made: it is made
	// again once it shows.
	seen := s.inSight()
	if s.loads[clipKey(t.ID)] == nil && !seen() {
		return false
	}
	res := s.clipSource(t)
	if !res.done || res.err != nil {
		return false
	}
	src := &res.value
	// Read for a track with a clip alone: the page is made again with it.
	s.video.ver.Get()
	label := locales.MovingClipAlbum(t.Title)
	if src.Song {
		label = locales.MovingClipSong(t.Title)
	}
	k := &s.lk
	v := &s.video
	asked := !s.still() || m.played[t.ID]
	shown := func() bool {
		st := v.status.Get()
		return st.Src == src.Src && st.Shown
	}
	ui.Box().Key("sleeve-clip").Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(k.radiusSm), style.Overflow(style.Clip)).Children(func() {
		// A GIF cover holds still under the clip that shows.
		s.movingCoverLarge("sleeve", t.Artwork, size, func() bool { return s.sounding() && !shown() }, locales.CollectionMovingCover(t.Title))
		switch {
		case !asked:
			b := s.buttonBase().Key("sleeve-clip-play").Style(style.Width(42), style.Height(42), style.Radius(21), style.Background(k.accent), style.Position(style.Absolute), style.InsetEnd(8), style.Bottom(8), style.Cursor(style.CursorPointer)).Label(locales.MovingClipPlay()).Tooltip(locales.MovingClipPlay())
			b.OnClick(func() {
				if m.played == nil {
					m.played = map[string]bool{}
				}
				m.played[t.ID] = true
				s.touch()
			})
			b.Children(func() {
				ui.Icon(icon("play")).Style(style.FontSize(18), style.TextColor(k.accentText))
			})
			return
		case v.view == nil:
			if seen() {
				makePicture(s)
			}
			return
		}
		web := ui.WebView(v.view).Key("clip "+src.Src).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(size), style.Height(size)).Label(label)
		// Until its first frame, the page shows nothing over the cover.
		fade := ui.AnimateTo(func() float32 { return b2f(shown()) }, ui.Animation{Duration: videoFade, Ease: ui.EaseOut})
		web.Style(style.Opacity(fade.Get))
		s.contextMenu(ui.Box().Key("sleeve-clip-over").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(size), style.Height(size)), func(m *ui.Menu) { s.trackMenu(m, t) })
		filter := ""
		if k.fx.phosphor {
			filter = videoFilter
		}
		s.wantVideo(src, func() videoWant {
			return videoWant{src: src, track: t.ID, active: true, playing: s.st.Playing && !s.st.Buffering, filter: filter}
		})
	})
	return true
}

// followClipSources has the clips of the tracks looked for again once the
// sources asked change, as when a plugin that gives songs' clips starts,
// or stops being asked: what shows stays until the answer.
func (s *shell) followClipSources() {
	m := &s.moving.clips
	sources := s.svc.Player.ClipSources()
	if sources == m.sources {
		return
	}
	m.sources = sources
	for key := range s.loads {
		if strings.HasPrefix(key, "clip:") {
			s.refetch(key)
		}
	}
}

// clipSource returns the clip of the song or the album of t, looked for
// once, for the largest sleeve, so that a window resized keeps it; one
// that didn't play is left out. It follows the player, as the picture
// does: a refresh of the page doesn't ask for it again.
func (s *shell) clipSource(t media.Track) *loaded[app.VideoSource] {
	key := clipKey(t.ID)
	o := app.CoverClipOptions{Px: s.artPixels(videoFrame), Failed: s.moving.clips.failed[t.ID]}
	l := fetch(s, key, func(ctx context.Context) (app.VideoSource, error) { return s.svc.Player.MovingCover(ctx, t, o) })
	s.notRefreshed(key)
	return l
}

// clipTold takes in that the page couldn't play the clip of what plays,
// and reports whether it was that clip: it is looked for again, leaving
// it out, once; then the track keeps its cover, and the clip goes.
func (s *shell) clipTold(st videoStatus) bool {
	cur, ok := s.st.Current()
	if !ok {
		return false
	}
	t := cur.Track
	l, ok := s.loads[clipKey(t.ID)].(*loaded[app.VideoSource])
	if !ok || !l.done || l.err != nil || l.value.Src != st.Src {
		return false
	}
	m := &s.moving.clips
	if _, again := m.failed[t.ID]; again {
		if m.broken == nil {
			m.broken = map[string]bool{}
		}
		if !m.broken[t.ID] {
			m.broken[t.ID] = true
			log.Printf("mixmusic: the moving cover of %s doesn't play: %s", t.ID, st.Failed)
			s.svc.Player.BreakMovingCover(t, st.Src)
			s.touch()
		}
		return true
	}
	if m.failed == nil {
		m.failed = map[string]string{}
	}
	m.failed[t.ID] = st.Src
	s.forget(clipKey(t.ID))
	return true
}

// movingCoverItem is Find the moving cover again, in the menu of a track,
// while albums' clips are looked for: what was found of its album's, or
// that it has none, is forgotten, and looked for again.
func (s *shell) movingCoverItem(m *ui.Menu, t media.Track) {
	if !s.set.MovingCovers || !s.svc.Player.HasClips() || t.IsEpisode() {
		return
	}
	m.Item(locales.MovingClipFindAgain()).OnClick(func() {
		s.svc.Player.ForgetMovingCover(t)
		c := &s.moving.clips
		delete(c.failed, t.ID)
		delete(c.broken, t.ID)
		s.forget(clipKey(t.ID))
		s.tell(notice(locales.MovingClipLooking(t.Title)))
	})
}
