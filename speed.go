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

// speedOf is the speed of the kind of track that plays, and whether it's
// the podcasts', as a binding reads it: playingSpeed's, which handlers
// read.
func (s *shell) speedOf() (speed float64, podcasts bool) {
	set := s.prefs.Get()
	if cur, ok := s.play.Get().Current(); ok && cur.Track.IsEpisode() {
		return set.PodcastSpeed, true
	}
	return set.SongSpeed, false
}

// slidSpeed is the speed of the kind of track that plays, as the slider of
// the speed button's menu has it, which sets it as it goes: the settings
// save it once it rests, and a finger lifts. It follows s.set's at any
// change of them.
func (s *shell) slidSpeed() *ui.Signal[float64] {
	speed := ui.NewSignal(1.0)
	ui.WatchFunc(func() float64 {
		s.prefs.Get()
		s.play.Get()
		v, _ := s.playingSpeed()
		return *v
	}, func(v, _ float64) { speed.Set(v) }, nil)
	return speed
}

// speedLocked tells why the speed of what plays can't change, or "" when
// it can: Spotify's players, in MixMusic or on Spotify Connect, play its
// tracks and episodes at their own speed, as a live stream plays as it's
// broadcast, and as a renderer that turned another speed down plays. A
// Spotify track not on its device yet, as it loads, goes there, unless
// Spotify tracks play from YouTube Music. Bindings follow what it reads.
func (s *shell) speedLocked() string {
	spotify := locales.SpeedMenuLockedSpotify()
	st := s.play.Get()
	set := s.prefs.Get()
	src := st.Source
	if d, own := s.svc.Player.CastOwnSpeed(); own && st.Remote {
		return locales.SpeedMenuLockedCast(d.Name)
	}
	switch {
	case src != nil && src.Mode != player.ModeStream:
		return spotify
	case st.Live:
		return locales.SpeedMenuLockedLive()
	case src == nil && s.spotifyPlaysOf(set) != settings.SpotifyPlaybackMatch:
		if cur, ok := st.Current(); ok && cur.Track.Source == media.SourceSpotify {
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
	speed := s.slidSpeed()
	why := ui.NewMemo(s.speedLocked)
	locked := func() bool { return why.Get() != "" && !s.play.Get().Live }
	dimmed := func() bool { return why.Get() != "" }
	off := func() bool { return speed.Get() != 1 }
	label := func() string {
		switch {
		case why.Get() != "":
			return locales.SpeedMenuLabel(why.Get())
		case speed.Get() != 1:
			return locales.SpeedMenuLabel(speedLabel(speed.Get()))
		}
		return locales.SpeedTitle()
	}
	open := ui.NewSignal(false)
	ui.Watch(locked, func(on, _ bool) {
		if on {
			open.Set(false)
		}
	})
	tip := ui.Box().Key("speed-tip").Style(style.NoShrink(true))
	// The tip would cover the menu.
	tip.Tooltip(func() string {
		if open.Get() {
			return ""
		}
		return label()
	})
	tip.Children(func() {
		b := s.buttonBase().Key("speed").Style(k.oneLine(32), style.MinWidth(32), style.Padding(0, 6, 0, 6), style.Cursor(style.CursorPointer),
			style.TextColor(k.muted), s.hover(style.Background(k.hover), style.TextColor(k.text)), style.Pressed(style.Background(k.press)),
			style.When(open, style.Background(k.hover), style.TextColor(k.text)), style.When(off, style.TextColor(k.accent)),
			style.When(dimmed, style.TextColor(k.muted), style.Opacity(0.45)), s.pressLook(0.9, 0)).Label(label).
			Disabled(locked).Expanded(open)
		b.OnClick(func() {
			open.Set(!open.Peek())
		})
		b.Children(func() {
			ui.Box().Style(style.Columns(style.Repeat(1, style.Fr(1))), style.Align(style.Center)).Children(func() {
				// While its menu shows, the button keeps the width of the
				// widest speed, which its slider may set: the menu hangs from
				// its end, and jittered across as each speed the slider
				// passed, 3× or 1.65×, made it narrower or wider (#1051).
				ui.Show(open, func() {
					ui.Text(widestSpeed).Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true), style.ColumnStart(1), style.RowStart(1), style.Opacity(0)).AccessHidden(true)
				})
				ui.Show(func() bool { return why.Get() != "" || speed.Get() == 1 }, func() {
					ui.Icon(icon("speed")).Style(style.FontSize(18), style.ColumnStart(1), style.RowStart(1), style.JustifySelf(style.Center))
				}, func() {
					ui.Text(func() string { return speedLabel(speed.Get()) }).Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true), style.ColumnStart(1), style.RowStart(1), style.JustifySelf(style.Center))
				})
			})
		})
		s.speedMenu(b, open, speed, why)
	})
}

// speedMenu is the speed button's menu, above it while open: the steps
// of speedSteps, the one set checked, which set the speed and close it,
// and a slider for the speeds between and past them; then the pitch of
// songs (pitch.go). While the speed can't change, as of a live stream,
// its steps and slider are dimmed, and their tip tells why. speed and why
// follow the speed and what locks it, and speed the slider as it goes.
func (s *shell) speedMenu(anchor ui.Element, open *ui.Signal[bool], speed *ui.Signal[float64], why *ui.Memo[string]) {
	k := &s.lk
	title := func() string { _, podcasts := s.speedOf(); return speedTitle(podcasts) }
	s.overHeads(open)
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		wordRole(panel, ui.RolePopup)
		panel.Style(style.MarginY(8), style.Width(s.lk.wide(220)), style.Padding(6), style.Gap(2),
			style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: -8, Color: style.RGBA(0, 0, 0, 0.55)}),
			style.TextColor(k.text), style.Font(k.body))
		s.menuFace(panel)
		panel.Children(func() {
			ui.Text(func() string { return k.words(title()) }).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true), style.Padding(4, 10, 6))
			// In a window too short for the menu, as a zoomed one can be,
			// its rows scroll under the title, as the sleep timer's do.
			rows := ui.ScrollView().Key("speed-rows").Style(style.Shrink(1), style.MinHeight(0), style.Gap(2))
			s.readsOver(namedOver(rows, func() string { return k.words(title()) }))
			rows.Children(func() {
				speedPart := ui.Column().Key("speed-part").Style(style.Gap(2), style.When(func() bool { return why.Get() != "" }, style.Opacity(0.45)))
				speedPart.Tooltip(func() string {
					if w := why.Get(); w != "" {
						return locales.SpeedMenuLabel(w)
					}
					return ""
				})
				speedPart.Children(func() { s.speedChoices(open, speed, title, func() bool { return why.Get() != "" }) })
				s.pitchRows()
				s.moodRows(open)
			})
		})
	}, ui.Placement{Side: ui.SideTop, Align: style.End})
}

// speedChoices are the speed's part of the speed button's menu: a row for
// each of speedSteps, and the slider. While locked, they're dimmed.
func (s *shell) speedChoices(open *ui.Signal[bool], speed *ui.Signal[float64], title func() string, locked func() bool) {
	k := &s.lk
	for _, step := range speedSteps {
		on := func() bool { return speed.Get() == step }
		label := speedLabel(step)
		b := s.buttonBase().Key("speed-step-"+label).Style(style.Height(k.tall(32, k.smallSize())), style.Padding(0, 10, 0, 10), style.Gap(10), style.Radius(k.radiusSm), style.Justify(style.Start), style.Align(style.Center), style.Cursor(style.CursorPointer),
			style.Pressed(style.Background(k.press)), s.hover(style.Background(k.hover))).Label(label).Role(ui.RoleMenuItemRadio).Checked(on).
			Disabled(locked)
		b.OnClick(func() {
			if !locked() {
				s.setSpeed(step)
				open.Set(false)
			}
		})
		b.Children(func() {
			ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true)).Children(func() {
				ui.Show(on, func() {
					ui.Icon(icon("check")).Style(style.FontSize(16), style.TextColor(k.accent))
				})
			})
			ui.Text(label).Style(style.FontSize(k.bodySize()), style.FontFeatures("tnum"), style.SingleLine(true))
			if step == 1 {
				ui.Text(k.sentence(locales.SpeedNormal())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
			}
		})
	}
	ui.Box().Style(style.Height(k.line), style.Margin(4, 6), style.Background(k.border))
	ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Padding(4, 10)).Children(func() {
		// The window's arrows keep seeking and setting the volume.
		s.stepSlider(speed, settings.MinSpeed, settings.MaxSpeed, settings.SpeedStep, style.Grow(1)).Key("speed-slider").KeepFocus().Disabled(locked).
			Style(style.Grow(1), style.MinWidth(0)).Label(title).
			Value(func() string { return speedLabel(settings.CleanSpeed(speed.Get())) }).OnChange(func() {
			set, _ := s.playingSpeed()
			if locked() {
				// Locked while a finger drags it: back to the speed set.
				speed.Set(*set)
				return
			}
			// Saved once it rests: a phone's window stood still for the
			// saves of each step it passed (#1749).
			*set = settings.CleanSpeed(speed.Peek())
			s.saveSoon("speed")
		})
		ui.Text(func() string { return speedLabel(speed.Get()) }).Style(style.FontSize(k.smallSize()), style.FontFeatures("tnum"), style.TextColor(k.muted), style.Width(k.wide(40)), style.TextAlign(style.End), style.SingleLine(true))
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
	s.submenu(m, speedTitle(podcasts), func(m *ui.Menu) {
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
