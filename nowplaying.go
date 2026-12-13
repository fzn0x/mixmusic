package main

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// nowPlayingPage gives the track playing the whole pane: its sleeve under
// a visualizer, or the picture of a music video, its credits, the
// transport, its lyrics, and what relates to it.
func (s *shell) nowPlayingPage(c *ui.Context) {
	k := &s.lk
	cur, ok := s.st.Current()
	s.loopEscape(c)
	s.pageScroll(c, func() {
		if !ok {
			s.pageHeader(c, locales.NowPlayingTitle(), nil, nil)
			ui.Text(c, k.words(locales.NowPlayingNothing())).FontSize(k.bigSize()).FontWeight(k.displayWeight()).Font(k.display).TextColor(k.accent)
			ui.Text(c, locales.NowPlayingEmpty()).FontSize(k.subtitleSize()).FontWeight(k.leadWeight())
			return
		}
		t := cur.Track
		s.pageHeader(c, t.Title, nil, nil)
		pane := s.paneWidth(c) - 2*k.gutter
		sleeve := min(max(260, pane*0.4), 420)
		// The larger view of a music video's picture takes the pane's
		// width, the rest under it (#602).
		rec, video := s.videoTrack()
		larger := video && s.set.MusicVideoLarger
		stack := larger || pane < 1100-s.railWidth()
		grid := ui.Row(c).Gap(48).AlignItems(ui.Start)
		if stack {
			grid.Column()
		}
		if larger {
			grid.Gap(24).AlignItems(ui.Stretch)
		}
		grid.Children(func() {
			if larger {
				_, h := c.Size()
				s.videoSleeveIn(c, t, rec, pane, max(h-k.barRoom()-2*k.gutter, videoFrame/2), true)
			} else {
				s.sleeve(c, t, sleeve)
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(24).Children(func() {
				ui.Row(c).Gap(8).Wrap().Children(func() {
					s.sourceMark(c, t.Source, false)
					s.artistLinks(c, "now-artists", t.Artists, k.text)
					if t.Album != nil && t.Album.Name != "" {
						ui.Text(c, "·").FontSize(k.smallSize()).TextColor(k.muted)
						if t.Album.ID == "" {
							ui.Text(c, t.Album.Name).FontSize(k.smallSize()).TextColor(k.muted)
						} else {
							link := s.buttonBase(c.Key("now-album")).Label(t.Album.Name).Cursor(ui.CursorPointer)
							if link.Clicked() {
								s.navigate(albumPath(t.Album.ID))
							}
							link.Children(func() { ui.Text(c, t.Album.Name).FontSize(k.smallSize()).TextColor(k.muted) })
						}
					}
					if s.st.Waiting {
						ui.Text(c, "·").FontSize(k.smallSize()).TextColor(k.muted)
						ui.Text(c, k.sentence(locales.NowPlayingWaiting())).FontSize(k.smallSize()).TextColor(k.muted)
					}
				})
				s.progress(c)
				ui.Row(c).Gap(12).Children(func() {
					// Play and next read left to right in every language.
					ui.Row(c).Direction(ui.LeftToRight).Gap(12).Children(func() {
						name, label := toggleOf(s.st)
						if s.roundButton(c, "now-toggle", name, label, true, s.st.Loading).Clicked() {
							s.p.Toggle()
						}
						if s.roundButton(c, "now-next", "next", locales.PlayerNext(), false, false).Clicked() {
							s.p.Next()
						}
					})
					ui.Row(c).Children(func() {
						s.likeButton(c, "now-like", t, 18)
						s.dislikeButton(c, "now-dislike", t, 18)
					})
					s.videoToggle(c)
					s.videoViewButtons(c, true)
					s.highlightButton(c)
					s.fullPlayerButton(c, "now-full", 18)
					// An episode has details, not lyrics: nothing to show full screen.
					if !t.IsEpisode() && s.iconButton(c, "now-stage", "expand", locales.LyricsFullScreen(), false, 18).Clicked() {
						s.toggleStage()
					}
					s.nowMore(c, t)
				})
				ui.Column(c).Height(420).Children(func() { s.lyrics(c, true) })
				s.pluginWidgets(c)
			})
		})
		s.related(c, t)
	})
}

// related shows what YouTube Music relates to the track, under the player:
// songs, playlists and artists like it. When it fails, the page goes
// without it.
func (s *shell) related(c *ui.Context, t media.Track) {
	key := "related-" + t.ID
	// A refresh asks YouTube Music again, past the shelves memoized for the session.
	fresh := s.refreshingKey(key)
	res := fetch(s, key, func(ctx context.Context) ([]media.Shelf, error) {
		if fresh {
			return s.svc.Catalog.RefreshRelated(ctx, t)
		}
		return s.svc.Catalog.Related(ctx, t)
	})
	if !res.done || res.err != nil || len(res.value) == 0 {
		return
	}
	ui.Column(c).Margin(48, 0, 0).Children(func() { s.shelves(c, "now-related", res.value) })
}

// visualizer draws the spectrum of what plays over the foot of the sleeve,
// in the accent, at every frame while it plays, and at 15 a second on
// battery. Where MixMusic hears
// nothing, as of a Spotify device elsewhere, it draws nothing.
func (s *shell) visualizer(c *ui.Context, size float32) {
	k := &s.lk
	ui.Box(c).Absolute().Left(0).Bottom(0).Size(size, size/3).PassThrough().Label(locales.NowPlayingVisualizer()).Draw(func(p *ui.Painter, r ui.Rect) {
		s.animate(p)
		bins := s.svc.Player.NativeAnalyser(false, false).Bytes
		const bars = 48
		if len(bins) < bars {
			return
		}
		w := r.W / bars
		for i := range bars {
			// The lower bins carry the music: spread them over the bars.
			v := float32(bins[i*len(bins)/(bars*2)]) / 255
			if v == 0 {
				// Silence: a flat line of bars would look broken.
				continue
			}
			h := max(2, v*r.H)
			p.Fill(ui.Rect{X: r.X + float32(i)*w + 1, Y: r.Y + r.H - h, W: w - 2, H: h}, k.accent.Alpha(0.85), 0)
		}
	})
}
