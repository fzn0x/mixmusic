package main

import (
	"context"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// nowPlayingPage gives the track playing the whole pane: its sleeve under
// a visualizer, or the picture of a music video, its credits, the
// transport, its lyrics, and what relates to it.
func (s *shell) nowPlayingPage() {
	c := ui.Current()
	k := &s.lk
	cur, ok := s.st.Current()
	s.loopEscape()
	s.pageScroll(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !ok {
			s.pageHeader(locales.NowPlayingTitle(), nil, nil)
			// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.NowPlayingNothing())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
			// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
			// TODO(mygo 1.0): .Column is an attribute now: put s.Direction(s.Vertical) in the element's Style, given a signal or a function of the state
			grid.Column()
		}
		if larger {
			// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
			grid.Gap(24).AlignItems(style.Stretch)
		}
		grid.Children(func() {
			if larger {
				// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
				_, h := c.Size()
				s.videoSleeveIn(t, rec, pane, max(h-k.barRoom()-2*k.gutter, videoFrame/2), true)
			} else {
				s.sleeve(t, sleeve)
			}
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(24)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
					s.sourceMark(t.Source, false)
					s.artistLinks("now-artists", t.Artists, k.text)
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if t.Album != nil && t.Album.Name != "" {
						// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
						if t.Album.ID == "" {
							// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(t.Album.Name).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
						} else {
							// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
							link := s.buttonBase().Label(t.Album.Name).Style(style.Cursor(style.CursorPointer))
							link.OnClick(func() {
								s.navigate(albumPath(t.Album.ID))
							})
							link.Children(func() {
								// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(t.Album.Name).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
							})
						}
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if s.st.Waiting {
						// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
						// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(k.sentence(locales.NowPlayingWaiting())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
					}
				})
				s.progress()
				ui.Row().Style(style.Gap(12)).Children(func() {
					// Play and next read left to right in every language.
					ui.Row().Direction(ui.LeftToRight).Style(style.Gap(12)).Children(func() {
						name, label := toggleOf(s.st)
						s.roundButton("now-toggle", name, label, true, s.st.Loading).OnClick(func() {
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
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if !t.IsEpisode() && s.iconButton("now-stage", "expand", locales.LyricsFullScreen(), false, 18).Clicked() {
						s.toggleStage()
					}
					s.nowMore(t)
				})
				ui.Column().Style(style.Height(420)).Children(func() { s.lyrics(true) })
				s.pluginWidgets()
			})
		})
		s.related(t)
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
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Margin(48, 0, 0).Children(func() { s.shelves("now-related", res.value) })
}

// visualizer draws the spectrum of what plays over the foot of the sleeve,
// in the accent, at every frame while it plays, and at 15 a second on
// battery. Where MixMusic hears
// nothing, as of a Spotify device elsewhere, it draws nothing.
func (s *shell) visualizer(size float32) {
	k := &s.lk
	ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Bottom(0), style.Width(size), style.Height(size/3)).PassThrough(true).Label(locales.NowPlayingVisualizer()).Draw(func(p *ui.Painter, r ui.Rect) {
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
