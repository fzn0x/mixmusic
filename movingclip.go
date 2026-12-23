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
	if !s.set.MovingCovers || !s.svc.Player.HasClips() || m.broken[t.ID] || s.pixelScale <= 0 || s.videoProblem() != "" || s.svc.System.MiniPlayerOpen() {
		return false
	}
	s.followClipSources()
	res := s.clipSource(t)
	if !res.done || res.err != nil {
		return false
	}
	src := &res.value
	label := locales.MovingClipAlbum(t.Title)
	if src.Song {
		label = locales.MovingClipSong(t.Title)
	}
	k := &s.lk
	v := &s.video
	asked := !s.still() || m.played[t.ID]
	playing := s.st.Playing && !s.st.Buffering
	shown := v.status.Src == src.Src && v.status.Shown
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Key("sleeve-clip").Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(k.radiusSm), style.Overflow(style.Clip)).Children(func() {
		// A GIF cover holds still under the clip that shows.
		s.movingCoverLarge("sleeve", t.Artwork, size, playing && !shown, locales.CollectionMovingCover(t.Title))
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case !asked:
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): .Background(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := s.buttonBase().Style(style.Width(42), style.Height(42), style.Radius(21), style.Background(k.accent), style.Position(style.Absolute), style.InsetEnd(8), style.Bottom(8), style.Cursor(style.CursorPointer)).Label(locales.MovingClipPlay()).Tooltip(locales.MovingClipPlay())
			// TODO(mygo 1.0): this handler changes m.played, m.played[t.ID], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			b.OnClick(func() {
				if m.played == nil {
					m.played = map[string]bool{}
				}
				m.played[t.ID] = true
			})
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(k.accentText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon("play")).Style(style.FontSize(18), style.TextColor(k.accentText))
			})
			return
		case v.view == nil:
			s.makeVideoView()
			return
		}
		target := float32(0)
		if shown {
			target = 1
		}
		web := ui.WebView(v.view).Key("clip "+src.Src).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(size), style.Height(size)).Label(label)
		// Until its first frame, the page shows nothing over the cover.
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		web.Style(ui.LiveOpacity(web.Animate("fade", target, videoFade)))
		ui.Box().Key("sleeve-clip-over").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(size), style.Height(size)).ContextMenu(func(m *ui.Menu) { s.trackMenu(m, t) })
		filter := ""
		if k.fx.phosphor {
			filter = videoFilter
		}
		v.want = videoWant{src: src, track: t.ID, active: true, playing: playing, filter: filter}
		v.built = true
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
	delete(s.showing, key)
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
	// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	m.Item(locales.MovingClipFindAgain()).OnClick(func() {
		s.svc.Player.ForgetMovingCover(t)
		c := &s.moving.clips
		delete(c.failed, t.ID)
		delete(c.broken, t.ID)
		s.forget(clipKey(t.ID))
		s.notes = append(s.notes, notice(locales.MovingClipLooking(t.Title)))
	})
}
