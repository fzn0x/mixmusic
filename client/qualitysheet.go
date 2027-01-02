package main

import (
	"math"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The Audio quality sheet (#1607), which the badge of the quality of what plays
// opens, and Audio quality in the command palette: what plays, what the output
// makes of it, and the choices its source has, which change the setting of the
// connection in use. It follows the song that plays, and the connection.

// The kinds of source, by the choices they have.
const (
	choicesYouTube = "youtube" // Data saver, Normal and High
	choicesServer  = "server"  // the user's music server's bitrates
	choicesFile    = "file"    // none: a file of the user's
	choicesSpotify = "spotify" // none here: Spotify's own player plays it
	choicesOther   = "other"   // none: a radio station, a plugin's source
)

// nowPlays is how the engine plays what plays. It is a variable for tests, which
// play none.
var nowPlays = func(s *shell) app.TrackInfo { return s.svc.Player.NowPlays() }

// qualitySheet shows the sheet over the window while qualityOpen is set.
func (s *shell) qualitySheet() {
	open := s.qualityOpen()
	c := ui.Current()
	ui.Watch(open.Get, func(on, was bool) {
		if on || !was {
			return
		}
		// MyGo gives the focus back to the button that had it, but not to one made
		// again since, as a choice makes the now playing page again.
		from := s.qualityFrom
		s.qualityFrom = badgeFrom{}
		if from.again {
			c.Post(func() {
				if from.now.Valid() && !open.Peek() {
					from.now.Focus(ui.FocusOptions{PreventScroll: true})
				}
			})
		}
	})
	s.dialog(open, dialogOptions{key: "quality-sheet", title: locales.AudioQualityTitle(), width: 520}, func() {
		s.qualityNow()
		s.qualityOutput()
		s.qualityChoices()
	}, func() {
		ui.DynamicOn(s.curEntry.Get, func(entryNow) {
			cur, ok := s.st.Current()
			if !ok {
				return
			}
			s.dialogButton("quality-sheet-info", locales.TrackInfoMenuItem(), false).OnClick(func() {
				s.qualityFrom = badgeFrom{}
				s.closeDialog(open)
				s.showTrackInfo(cur.Track)
			})
		})
		s.dialogButton("quality-sheet-settings", locales.PodcastsSettingsPlayback(), false).OnClick(func() {
			s.qualityFrom = badgeFrom{}
			s.closeDialog(open)
			// They close as another page shows, but it may be there, under them;
			// the full-screen lyrics stay over any page.
			s.phone.sheetSig().Set(false)
			s.closeFullPlayer()
			s.stageOpen().Set(false)
			s.revealGroup(settingsPath("playback", ""), locales.AudioQualityTitle())
		})
		s.dialogButton("quality-sheet-close", locales.TrackInfoClose(), true).AutoFocus().OnClick(func() { s.closeDialog(open) })
	})
}

// qualityPart is a part of the sheet under its heading.
func (s *shell) qualityPart(title string, fn func()) {
	k := &s.lk
	ui.Column().Style(style.Gap(8)).Children(func() {
		heading(ui.Text(title).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight()))), headSection)
		fn()
	})
}

// qualityLine is a muted line of the sheet.
func (s *shell) qualityLine(text string) {
	ui.Text(text).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted))
}

// qualityNow is what plays: its names, what its audio is, and where it comes
// from.
func (s *shell) qualityNow() {
	k := &s.lk
	type shown struct {
		entry   entryNow
		q       app.AudioQuality
		loading bool
	}
	s.qualityPart(locales.NowPlayingTitle(), func() {
		ui.DynamicOn(func() shown { return shown{s.curEntry.Get(), s.qualityPlaying(), s.play.Get().Loading} }, func(n shown) {
			cur, ok := s.st.Current()
			if !ok {
				s.qualityLine(locales.NowPlayingNothing())
				return
			}
			line := cur.Track.Title
			if by := names(cur.Track.Artists); by != "" {
				line += " · " + by
			}
			ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(2))
			if n.q == (app.AudioQuality{}) {
				// A queue kept from the last time opens nothing until it plays.
				if n.loading {
					s.qualityLine(locales.TrackInfoEngineOpening())
				}
				return
			}
			s.infoRows(qualityFacts(cur.Track, n.q))
		})
	})
}

// qualityFacts are the rows of the quality q of the track t, which plays.
func qualityFacts(t media.Track, q app.AudioQuality) []infoRow {
	source := infoRow{locales.TrackInfoSource(), qualitySource(t, q), false}
	if q.Device != "" || q.From == app.FromSpotify && q.Codec == "" {
		// The numbers are the device's own, or Spotify's.
		return []infoRow{{locales.PlaybackQuality(), q.Long(), false}, source}
	}
	var rows []infoRow
	if q.Codec != "" {
		rows = append(rows, infoRow{locales.TrackInfoFormat(), app.FormatName(q.Codec, q.Container), false})
	}
	if q.AtMost && q.Bitrate > 0 {
		rows = append(rows, infoRow{locales.PlaybackQuality(), locales.TrackInfoServerTranscode(int(math.Round(q.Bitrate))), false})
	}
	return append(append(rows, audioRows(q)...), source)
}

// qualitySource tells where the audio of q, of the track t, comes from.
func qualitySource(t media.Track, q app.AudioQuality) string {
	name := sourceName(t.Source)
	if q.YouTube {
		// A Spotify track's too, which plays from there.
		name = sourceName(media.SourceYouTube)
	}
	switch q.From {
	case app.FromDownload:
		return locales.TrackInfoDownloaded(name)
	case app.FromCache:
		return locales.QualityFromCache(name)
	case app.FromFile:
		if onPhone {
			return locales.TrackInfoFileSourceDevice()
		}
		return locales.TrackInfoFileSource()
	}
	return name
}

// qualityOutput is the output device, and what it makes of the samples, while
// MixMusic's own player plays.
func (s *shell) qualityOutput() {
	type shown struct {
		line string
		asio bool
	}
	ui.DynamicOn(func() shown {
		// The engine, the volume, and how the output takes the device.
		s.qualityVer.Get()
		s.viewVer.Get()
		s.play.Get()
		info := nowPlays(s)
		if info.Engine == nil || !info.Engine.Ready {
			return shown{}
		}
		set := s.prefs.Get()
		return shown{outputLine(info, set, s.play.Peek(), s.svc.Player.OutputFallback()), asioLine(info)}
	}, func(n shown) {
		if n.line == "" {
			return
		}
		s.qualityPart(locales.OutputDevice(), func() {
			ui.Text(n.line).Style(style.FontSize(s.lk.smallSize())).Selectable()
			if n.asio {
				// Steinberg's logo goes where ASIO is named (asio.go).
				asioLogo(64)
			}
		})
	})
}

// outputLine tells what the output of the settings set makes of the audio of
// info, which the engine plays: the device MixMusic has to itself, at its format,
// and whether it is bit-perfect, as Track info does (exclusiveLine), or "" until
// the output told how it has it; else the device shared with other apps, and what
// changes the samples of the track that plays as st tells. The device's own rate
// isn't told then: the system mixes at one MixMusic doesn't know. fallback is set
// while the system's default plays in the place of the one chosen.
func outputLine(info app.TrackInfo, set settings.Settings, st player.State, fallback bool) string {
	if info.Exclusive != nil {
		return exclusiveLine(info)
	}
	name := locales.OutputChoiceSystemDefault()
	if set.OutputDevice.ID != "" && !fallback {
		name = deviceName(set.OutputDevice)
	}
	e := info.Engine
	rate := e.Rate
	if rate == 0 {
		rate = audio.Rate
	}
	line := locales.QualityOutputShared(name)
	for _, change := range sharedChanges(*e, rate, set.Equalizer, st) {
		line = locales.TrackInfoListAnd(line, change)
	}
	return line
}

// sharedChanges lists what changes the samples of the track l plays, on a device
// other apps play on too, before the system mixes them: the engine converting its
// rate to rate, a mix down of its channels, the effects on, of q's, of the speed,
// the pitch and the sound mood st tells, and of an even loudness, and the volume
// below full.
func sharedChanges(l audio.Loaded, rate int, q settings.Equalizer, st player.State) []string {
	var out []string
	if r := l.Format.SampleRate; r > 0 && r != rate {
		out = append(out, locales.TrackInfoConvertedTo(kilohertz(rate)))
	}
	if c := l.Played.Channels; c > 0 && l.Format.Channels > c {
		out = append(out, locales.TrackInfoMixedDown())
	}
	paced := st.Speed > 0 && st.Speed != 1 || st.PitchHeard() != 0 || st.Mood.On()
	if !l.Exact && (q.Shapes() || paced || l.Levelling || l.Trim != 0) {
		out = append(out, locales.QualityOutputEffects())
	}
	if l.Gain != 1 {
		out = append(out, locales.TrackInfoVolumeAt(strconv.Itoa(int(math.Round(l.Volume*100)))))
	}
	return out
}

// choicesOf is the kind of the source of t, which plays with the quality q, not
// known yet while it is zero: by its audio, else by the track. spotify is set
// while the settings have Spotify play its tracks itself.
func choicesOf(t media.Track, q app.AudioQuality, spotify bool) string {
	switch {
	case q.YouTube:
		return choicesYouTube
	case q.From == app.FromSpotify:
		return choicesSpotify
	case q.From == app.FromFile:
		return choicesFile
	case t.Source == media.SourceFile:
		return choicesFile
	case t.Source == media.SourceServer:
		return choicesServer
	case t.Source == media.SourceRadio, t.Source.FromPlugin():
		return choicesOther
	case t.Source == media.SourceSpotify && spotify:
		return choicesSpotify
	}
	return choicesYouTube
}

// qualityChoices are the choices the source of what plays has, as radio buttons,
// which set the setting of the connection in use, named over them; or why there
// are none. With nothing to play, they are YouTube Music's.
func (s *shell) qualityChoices() {
	kept := func() bool {
		from := s.qualityPlaying().From
		return from == app.FromDownload || from == app.FromCache
	}
	// follows tells that a choice changes the song that plays, as
	// AnotherQuality finds it (internal/app/anotherquality.go).
	follows := func() bool {
		q, st := s.qualityPlaying(), s.play.Get()
		_, plays := st.Current()
		s.roomsVer().Get() // guests come and go
		return plays && !st.Live && q.From != app.FromDownload && q.Device == "" && !s.a.Rooms().Listening()
	}
	// Not the choice made, nor what it brings: made again for them, the radio
	// buttons would lose the focus.
	type shown struct {
		kind                      string
		metered, high             bool
		connect, soloist, playing bool
	}
	s.qualityPart(locales.PlaybackQuality(), func() {
		ui.DynamicOn(func() shown {
			st, set := s.play.Get(), s.prefs.Get()
			n := shown{kind: choicesYouTube, metered: s.metered.Get(), high: !onPhone && set.YouTubeMusicOn}
			cur, ok := st.Current()
			if !ok {
				return n
			}
			n.playing = true
			n.connect = s.spotifyPlaysOf(set) == settings.SpotifyPlaybackConnect
			n.soloist = s.spotifyPlaysOf(set) == settings.SpotifyPlaybackSoloist
			if src := st.Source; src != nil {
				n.connect = src.Mode == player.ModeConnect
			}
			n.kind = choicesOf(cur.Track, s.qualityPlaying(), s.spotifyPlaysOf(set) != settings.SpotifyPlaybackMatch)
			return n
		}, func(n shown) {
			now := follows
			switch n.kind {
			case choicesFile:
				s.qualityLine(locales.QualitySheetFile())
				return
			case choicesSpotify:
				switch {
				case n.connect:
					s.qualityLine(locales.QualitySheetConnect())
				case n.soloist:
					s.qualityLine(locales.QualitySheetSoloist())
				default:
					s.qualityLine(locales.TrackInfoQualitySpotify())
				}
				return
			case choicesOther:
				s.qualityLine(locales.QualitySheetSource())
				return
			case choicesServer:
				s.serverQualityChoices(n.metered)
				now = func() bool { return false }
			default:
				s.streamQualityChoices(n.metered)
			}
			ui.Show(kept, func() { s.qualityLine(locales.QualitySheetKept()) })
			ui.Show(now, func() { s.qualityLine(locales.QualitySheetNow()) })
			ui.Show(func() bool { return !now() }, func() { s.qualityLine(locales.QualitySheetNext()) })
		})
	})
	if !onPhone {
		ui.Show(func() bool { return hasSurround(s.play.Get()) }, func() { s.qualitySurround() })
	}
}

// streamQualityChoices are the qualities of the streams, over a metered
// connection or another, and what High waits for.
func (s *shell) streamQualityChoices(metered bool) {
	title := locales.AudioQualityStreaming()
	switch {
	case metered && onPhone:
		title = locales.AudioQualityMobile()
	case metered:
		title = locales.AudioQualityMetered()
	}
	now := func() settings.Quality { return s.shownQuality(s.prefs.Get().StreamsIn(metered)) }
	s.qualityGroup(title, func() {
		for _, q := range s.streamQualities() {
			s.qualityChoice("quality-"+string(q), qualityName(q), qualityAbout(q, s.set.StreamFormat), func() bool { return now() == q }, func() {
				if metered {
					s.set.SetOnMetered(q)
				} else {
					s.set.Quality = q
				}
				s.save()
			})
		}
	})
	ui.Show(func() bool {
		s.loadsVer.Get()
		return now() == settings.QualityBest && s.highWaits()
	}, func() {
		s.qualityLine(locales.QualitySheetHighWaits(audioAsAccountTitle(), locales.AudioAsAccountEvery()))
	})
}

// serverQualityChoices are the bitrates of the user's music server, over a
// metered connection or another. The metered one's first is Same as Server
// quality, as in the settings: it has no Original of its own.
func (s *shell) serverQualityChoices(metered bool) {
	title, names := locales.ServerSettingsQuality(), serverQualityLabels()
	of := func(st *settings.Settings) *int { return &st.ServerQuality }
	if metered {
		title, _ = meteredServerQualityWords()
		names[0] = locales.ServerSettingsQualitySame()
		of = func(st *settings.Settings) *int { return &st.ServerQualityOnMetered }
	}
	s.qualityGroup(title, func() {
		for i, q := range settings.ServerQualities {
			s.qualityChoice("server-quality-"+strconv.Itoa(q), names[i], "", func() bool {
				set := s.prefs.Get()
				return *of(&set) == q
			}, func() {
				*of(&s.set) = q
				s.save()
			})
		}
	})
}

// qualityGroup is a group of radio buttons under title, the setting they set.
func (s *shell) qualityGroup(title string, choices func()) {
	s.qualityLine(title)
	s.asChoices(ui.Column().Style(style.Gap(4)), title, ui.Vertical).Children(choices)
}

// qualityChoice is a radio button of the sheet: its name, what it is, and a ring
// at its start, under the lines over it, filled while on. choose makes it the
// choice, unless it is.
func (s *shell) qualityChoice(key, name, about string, on func() bool, choose func()) {
	k := &s.lk
	b := s.buttonBase().Key(key).Label(name).Description(about).Style(style.Justify(style.Start), style.Align(style.Start), style.Gap(12), style.Padding(10, 12),
		style.MarginX(-12), style.MinHeight(44), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer), s.hover(style.Background(k.hover)), style.Pressed(style.Background(k.press)))
	s.asChoice(b, on, func() {
		if !ui.Untrack(on) {
			choose()
		}
	})
	b.Children(func() {
		ring := ui.Box().Style(style.Width(18), style.Height(18), style.NoShrink(true), style.Radius(9), style.BorderWidth(2), style.Margin(1, 0, 0),
			style.BorderColor(k.muted), style.When(on, style.BorderColor(k.accent)), style.Align(style.Center), style.Justify(style.Center))
		ring.Children(func() {
			ui.Show(on, func() { ui.Box().Style(style.Width(8), style.Height(8), style.Radius(4), style.Background(k.accent)) })
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(name).Style(style.FontSize(k.smallSize()))
			if about != "" {
				ui.Text(about).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted))
			}
		})
	})
}

// qualitySurround is the switch of 5.1 surround, for a song that has it, and
// that data saver, chosen for the connection in use, sets it aside.
func (s *shell) qualitySurround() {
	ui.Column().Style(style.Gap(8)).Children(func() {
		ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
			ui.Text(locales.SurroundTitle()).Style(style.FontSize(s.lk.smallSize()), style.Grow(1), style.Shrink(1), style.MinWidth(0))
			s.toggle(func(st *settings.Settings) *bool { return &st.Surround }, locales.SurroundTitle()).Key("quality-surround")
		})
		ui.Show(func() bool {
			set := s.prefs.Get()
			return set.Surround && set.StreamsIn(s.metered.Get()) == settings.QualitySaver
		}, func() { s.qualityLine(locales.SurroundDataSaver()) })
	})
}
