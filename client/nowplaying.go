package main

import (
	"context"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// nowPlayingPage gives the track playing the whole pane: its sleeve under
// a visualizer, or the picture of a music video, its credits, the
// transport, its lyrics, and what relates to it.
func (s *shell) nowPlayingPage() {
	k := &s.lk
	s.loopEscape()
	s.pageScroll(func() {
		// Made again as the queue entry that plays changes, and as the
		// settings and the window's size change.
		s.island(func() {
			s.curEntry.Get()
			s.prefs.Get()
			cur, ok := s.st.Current()
			if !ok {
				s.pageHeader(locales.NowPlayingTitle(), nil, nil)
				ui.Text(k.words(locales.NowPlayingNothing())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
				ui.Text(locales.NowPlayingEmpty()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
				return
			}
			t := cur.Track
			s.pageHeader(t.Title, nil, nil)
			pane := s.paneWidth() - 2*k.gutter
			sleeve := min(max(260, pane*0.4), 420)
			// The larger view of a music video's picture takes the pane's
			// width, the rest under it (#602).
			rec, video := s.videoTrack()
			larger := video && s.set.MusicVideoLarger
			stack := larger || pane < 1100-s.railWidth()
			grid := ui.Row().Style(style.Gap(48), style.Align(style.Start))
			if stack {
				grid.Style(style.Direction(style.Vertical))
				if s.crowded() {
					grid.Style(style.Align(style.Stretch))
				}
			}
			if larger {
				grid.Style(style.Gap(24), style.Align(style.Stretch))
			}
			grid.Children(func() {
				if larger {
					// The video follows the window's height.
					pg := s.cur
					ui.DynamicOn(func() float32 { return ui.Current().Size().Get().Height }, func(h float32) {
						s.inPage(pg, func() { s.videoSleeveIn(t, rec, pane, max(h-k.barRoom()-2*k.gutter, videoFrame/2), true) })
					})
				} else {
					s.sleeve(t, sleeve)
				}
				words := ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(24))
				if stack {
					// Under the sleeve it is as wide as what it holds, but no
					// wider than the page.
					words.Style(style.MaxWidth(style.Percent(100)))
				}
				words.Children(func() {
					ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
						s.sourceMark(t.Source, false)
						s.artistLinks("now-artists", t.Artists, k.text)
						if t.Album != nil && t.Album.Name != "" {
							ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
							if t.Album.ID == "" {
								ui.Text(t.Album.Name).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
							} else {
								link := s.buttonBase().Key("now-album").Label(t.Album.Name).Style(style.Cursor(style.CursorPointer), style.When(s.crowded, style.Shrink(1), style.MinWidth(0)))
								link.OnClick(func() {
									s.navigate(albumPath(t.Album.ID))
								})
								link.Children(func() {
									ui.Text(t.Album.Name).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
								})
							}
						}
						ui.Show(func() bool { return s.play.Get().Waiting }, func() {
							ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
							ui.Text(k.sentence(locales.NowPlayingWaiting())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
						})
					})
					// As near the names as under them on a phone.
					gap := float32(4)
					if s.hasOther() {
						gap = 10 // the switch fills its line, as the badge doesn't
					}
					ui.Row().Style(style.MarginTop(gap-24), style.Gap(12), style.Align(style.Center), style.When(s.crowded, style.Wrap(true))).Children(func() {
						s.songOrVideo("now-song-or-video")
						s.qualityButtonSlot("now-quality")
					})
					s.progress()
					ui.Row().Style(style.Gap(12), style.When(s.crowded, style.Wrap(true))).Children(func() {
						// Play and next read left to right in every language.
						ui.Row().Direction(ui.LeftToRight).Style(style.Gap(12)).Children(func() {
							s.roundButtonLive("now-toggle",
								func() string { name, _ := toggleOf(s.play.Get()); return name },
								func() string { _, label := toggleOf(s.play.Get()); return label },
								true, func() bool { return s.play.Get().Loading }).OnClick(func() {
								s.p.Toggle()
							})
							s.roundButton("now-next", "next", locales.PlayerNext(), false, false).OnClick(func() {
								s.p.Next()
							})
						})
						ui.Row().Children(func() {
							s.likeButton("now-like", t, 18)
							s.dislikeButton("now-dislike", t, 18)
						})
						s.videoToggle()
						s.videoViewButtons(true)
						s.highlightButton()
						s.fullPlayerButton("now-full", 18)
						// An episode has details, not lyrics: nothing to show full screen.
						if !t.IsEpisode() {
							s.iconButton("now-stage", "expand", locales.LyricsFullScreen(), false, 18).OnClick(func() {
								s.toggleStage()
							})
						}
						s.nowMore(t)
					})
					ui.Column().Style(style.Height(420)).Children(func() { s.lyrics(true) })
					s.pluginWidgets()
				})
			})
			// Apart from the page, which its answer would make again, and with
			// it the seek bar in the user's hand.
			s.island(func() { s.related(t) })
		})
	})
}

// related shows what YouTube Music relates to the track, under the player:
// songs, playlists and artists like it. When it fails, the page goes
// without it.
func (s *shell) related(t media.Track) {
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
	ui.Column().Style(style.Margin(48, 0, 0)).Children(func() { s.shelves("now-related", res.value) })
}

// visualizerRest is how long the visualizer waits to listen again while it
// hears nothing.
const visualizerRest = 250 * time.Millisecond

// heardNow is what MixMusic hears now, as the bytes of an analyser: none, or
// all 0, for nothing. It is a variable for tests, which play no sound.
var heardNow = func(s *shell) []int { return s.svc.Player.NativeAnalyser(false, false).Bytes }

// visualizer draws the spectrum of what plays over the foot of the sleeve,
// in the accent, at every frame while it plays, and at 15 a second on
// battery. Where MixMusic hears nothing, as of a Spotify device elsewhere, it
// draws nothing, and listens again every visualizerRest.
func (s *shell) visualizer(size float32) {
	k := &s.lk
	ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Bottom(0), style.Width(size), style.Height(size/3)).PassThrough(true).Label(locales.NowPlayingVisualizer()).Draw(func(p *ui.Painter, r ui.Rect) {
		bins := heardNow(s)
		const bars = 48
		if len(bins) < bars || !slices.ContainsFunc(bins, func(v int) bool { return v > 0 }) {
			p.RepaintAfter(visualizerRest)
			return
		}
		s.animate(p)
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
