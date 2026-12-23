package main

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// speedSteps are the speeds the speed button's menu offers, which its
// slider goes between and past, from settings.MinSpeed to
// settings.MaxSpeed.
var speedSteps = []float64{0.75, 1, 1.1, 1.25, 1.5, 1.75, 2}

// playingSpeed is the setting of the speed of the kind of track that plays,
// and whether it's the podcasts': an episode plays at theirs, a song, or
// nothing, at the songs'.
func (s *shell) playingSpeed() (speed *float64, podcasts bool) {
	if cur, ok := s.st.Current(); ok && cur.Track.IsEpisode() {
		return &s.set.PodcastSpeed, true
	}
	return &s.set.SongSpeed, false
}

// speedTitle names the speed of songs, or of podcasts.
func speedTitle(podcasts bool) string {
	if podcasts {
		return locales.SpeedOfPodcasts()
	}
	return locales.SpeedOfSongs()
}

// setSpeed sets the speed of the kind of track that plays, which the
// settings keep and the player takes in.
func (s *shell) setSpeed(v float64) {
	speed, _ := s.playingSpeed()
	*speed = settings.CleanSpeed(v)
	s.save()
}

// speedLocked tells why the speed of what plays can't change, or "" when
// it can: Spotify's players, in MixMusic or on Spotify Connect, play its
// tracks and episodes at their own speed, as a live stream plays as it's
// broadcast, and as a renderer that turned another speed down plays. A
// Spotify track not on its device yet, as it loads, goes there, unless
// Spotify tracks play from YouTube Music.
func (s *shell) speedLocked() string {
	spotify := locales.SpeedMenuLockedSpotify()
	src := s.st.Source
	if d, own := s.svc.Player.CastOwnSpeed(); own && s.st.Remote {
		return locales.SpeedMenuLockedCast(d.Name)
	}
	switch {
	case src != nil && src.Mode != player.ModeStream:
		return spotify
	case s.st.Live:
		return locales.SpeedMenuLockedLive()
	case src == nil && s.set.SpotifyPlays() != settings.SpotifyPlaybackMatch:
		if cur, ok := s.st.Current(); ok && cur.Track.Source == media.SourceSpotify {
			return spotify
		}
	}
	return ""
}

// speedButton shows the speed of the kind of track that plays, beside the
// volume, unless it's 1×, and opens speedMenu, which changes it. While it
// can't change, the button is dimmed, and its tip tells why: MyGo shows no
// tip on a disabled button, so the box around it shows the button's. A
// live stream's opens, as a live stream takes a pitch (#652): its menu
// dims the speed alone.
func (s *shell) speedButton() {
	k := &s.lk
	speed, podcasts := s.playingSpeed()
	why := s.speedLocked()
	locked := why != "" && !s.st.Live
	label := locales.SpeedTitle()
	switch {
	case why != "":
		label = locales.SpeedMenuLabel(why)
	case *speed != 1:
		label = locales.SpeedMenuLabel(speedLabel(*speed))
	}
	tip := ui.Box().Key("speed-tip").Style(style.NoShrink(true))
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	open := ui.Local(tip, "open", func() bool { return false })
	if locked {
		*open = false
	}
	// The tip would cover the menu.
	if !*open {
		tip.Tooltip(label)
	}
	tip.Children(func() {
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): .Radius(k.round(32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		b := s.buttonBase().Style(style.Height(32), style.MinWidth(32), style.Padding(0, 6, 0, 6), style.Radius(k.round(32)), style.Cursor(style.CursorPointer)).Label(label).
			Disabled(locked).Expanded(*open)
		ink := k.muted
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		switch {
		case locked:
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			b.Style(ui.LiveOpacity(0.45))
		case *speed != 1:
			ink = k.accent
		case *open || b.Hovered():
			ink = k.text
		}
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Pressed() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(k.press)
		} else if *open || b.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(k.hover)
		}
		s.pressMotion(b, 0.9)
		// TODO(mygo 1.0): this handler changes *open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		b.OnClick(func() {
			*open = !*open
		})
		b.Children(func() {
			ui.Box().Style(style.Columns(style.Repeat(1, style.Fr(1))), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if *open {
					// While its menu shows, the button keeps the width of the
					// widest speed, which its slider may set: the menu hangs from
					// its end, and jittered across as each speed the slider
					// passed, 3× or 1.65×, made it narrower or wider (#1051).
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(widestSpeed).Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true), style.ColumnStart(1), style.RowStart(1), style.Opacity(0)).AccessHidden(true)
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if why != "" || *speed == 1 {
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon("speed")).Style(style.FontSize(18), style.TextColor(ink), style.ColumnStart(1), style.RowStart(1), style.JustifySelf(style.Center))
					return
				}
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(speedLabel(*speed)).Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(ink), style.SingleLine(true), style.NoShrink(true), style.ColumnStart(1), style.RowStart(1), style.JustifySelf(style.Center))
			})
		})
		s.speedMenu(b, open, speed, podcasts)
	})
}

// speedMenu is the speed button's menu, above it while *open: the steps
// of speedSteps, the one set checked, which set the speed and close it,
// and a slider for the speeds between and past them; then the pitch of
// songs (pitch.go). While the speed can't change, as of a live stream,
// its steps and slider are dimmed, and their tip tells why.
func (s *shell) speedMenu(anchor ui.Element, open *bool, speed *float64, podcasts bool) {
	k := &s.lk
	title := speedTitle(podcasts)
	why := s.speedLocked()
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		// TODO(mygo 1.0): .Font is an attribute now: put s.Font(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MarginY is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
		panel.AttachTo(anchor, style.AnchorTopEnd, style.AnchorBottomEnd).MarginY(8).Width(220).Padding(6).Gap(2).
			Radius(k.radiusSm).Background(k.raised).Border(1, k.border).Shadow(0, 12, 32, -8, style.RGBA(0, 0, 0, 0.55)).
			TextColor(k.text).Font(k.body)
		panel.Children(func() {
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			ui.Text(k.words(title)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true)).Padding(4, 10, 6)
			// In a window too short for the menu, as a zoomed one can be,
			// its rows scroll under the title, as the sleep timer's do.
			ui.ScrollView().Key("speed-rows").Style(style.Shrink(1), style.MinHeight(0), style.Gap(2)).Children(func() {
				speedPart := ui.Column().Key("speed-part").Style(style.Gap(2))
				if why != "" {
					// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
					speedPart.Tooltip(locales.SpeedMenuLabel(why)).Style(ui.LiveOpacity(0.45))
				}
				speedPart.Children(func() { s.speedChoices(open, speed, title, why != "") })
				s.pitchRows()
				s.moodRows(open)
			})
		})
	})
}

// speedChoices are the speed's part of the speed button's menu: a row for
// each of speedSteps, and the slider. While locked, they're dimmed.
func (s *shell) speedChoices(open *bool, speed *float64, title string, locked bool) {
	k := &s.lk
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, step := range speedSteps {
		on := step == *speed
		label := speedLabel(step)
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		b := s.buttonBase().Style(style.Height(32), style.Padding(0, 10, 0, 10), style.Gap(10), style.Radius(k.radiusSm), style.Justify(style.Start), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label(label).Role(ui.RoleMenuItemRadio).Checked(on).
			Disabled(locked)
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Pressed() && !locked {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(k.press)
		} else if b.Hovered() && !locked {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(k.hover)
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if b.Clicked() && !locked {
			s.setSpeed(step)
			*open = false
		}
		b.Children(func() {
			ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true)).Children(func() {
				if on {
					// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon("check")).Style(style.FontSize(16), style.TextColor(k.accent))
				}
			})
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(k.bodySize()), style.FontFeatures("tnum"), style.SingleLine(true))
			if step == 1 {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(k.sentence(locales.SpeedNormal())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
			}
		})
	}
	// TODO(mygo 1.0): .Background(k.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Height(1), style.Margin(4, 6), style.Background(k.border))
	ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Padding(4, 10)).Children(func() {
		// The window's arrows keep seeking and setting the volume.
		x := *speed
		// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep x in a *ui.Signal and pass it
		slider := ui.Slider(&x, settings.MinSpeed, settings.MaxSpeed).Key("speed-slider").KeepFocus().Disabled(locked)
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		if slider.Step(settings.SpeedStep).Grow(1).MinWidth(0).Label(title).Changed() && !locked {
			s.setSpeed(x)
		}
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(speedLabel(*speed)).Style(style.FontSize(k.smallSize()), style.FontFeatures("tnum"), style.TextColor(k.muted), style.Width(40), style.TextAlign(style.End), style.SingleLine(true))
	})
}

// speedItems are the speed of the kind of track that plays in a menu, as
// the mini player's: a submenu of speedSteps, and of the speed set when
// it's none of them, the one set checked; or, while the speed can't
// change, why.
func (s *shell) speedItems(m *ui.Menu) {
	if why := s.speedLocked(); why != "" {
		m.Item(locales.SpeedMenuLabel(why)).Disabled(true)
		return
	}
	speed, podcasts := s.playingSpeed()
	set := *speed
	m.Submenu(speedTitle(podcasts), func(m *ui.Menu) {
		for _, v := range menuSpeeds(set) {
			m.Item(speedLabel(v)).Radio(v == set).OnClick(func() {
				s.setSpeed(v)
			})
		}
	})
}

// menuSpeeds are speedSteps, and v among them, in order, when it's none.
func menuSpeeds(v float64) []float64 {
	i, found := slices.BinarySearch(speedSteps, v)
	if found {
		return speedSteps
	}
	return slices.Insert(slices.Clone(speedSteps), i, v)
}
