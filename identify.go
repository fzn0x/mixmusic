package main

// Song recognition in the windows (#637): Identify a song…, in the command
// palette, on Ctrl+Shift+I (Cmd+Shift+I on macOS) and as a button in the
// search box, which a phone has too (#1305), opens its sheet, which starts listening to the source heard
// last: a picker of the source, a level meter and Cancel, then the card
// of the song named, or why none was, with Try again, and Open settings
// for a microphone refused or silent (#638). A phone hears its own
// microphone alone, with no picker of the source. The card plays,
// queues and likes the song's closest track, keeps it in a playlist,
// searches, shares and copies it, opens it on the service, and fills the
// tags of a file on this computer. Library › Identified keeps the songs
// named (identify_history.go), and Settings › Playback the key and the
// switches (settings_identify.go). The app runs the takes
// (internal/app/identify.go).

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/recognize"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// identifyView is song recognition's in the window: whether its sheet is
// open, the file chosen for a take, the card of a song named and whether
// it shows, and the Library's tab: its search and whether Clear asks.
type identifyView struct {
	open bool
	file string
	// card is the song the card shows, cardOpen whether it shows over the
	// window, apart from the sheet.
	card     app.Identified
	cardOpen bool
	query    string
	clearing bool
}

// identifyCommands are song recognition's command.
func (s *shell) identifyCommands() []command {
	return []command{{"identify.song", locales.CmdIdentify(), "Mod+Shift+I", locales.CmdGroupPlayback(), s.openIdentify}}
}

// openIdentify opens the sheet and starts listening to the source heard
// last: a file waits for the user to choose one.
func (s *shell) openIdentify() {
	v := &s.identify
	v.open, v.cardOpen = true, false
	if t := s.a.IdentifyState(); t.Running {
		return
	}
	src := s.set.Identify.Source
	if onPhone {
		// A phone hears its microphone alone (#1305).
		src = settings.IdentifyMicrophone
	}
	if src != settings.IdentifyFile {
		s.startTake(src, "")
	}
}

// startTake starts a take of source, of the file at path for a file.
func (s *shell) startTake(source, path string) {
	if err := s.a.IdentifyStart(source, path); err != nil && !errors.Is(err, app.ErrNoIdentifyKey) {
		s.notes = append(s.notes, noticeOf(err))
	}
	s.set.Identify.Source = source
}

// chooseIdentifyFile asks for a file, beside the main thread, and starts a
// take of it.
func (s *shell) chooseIdentifyFile() {
	go func() {
		path, err := s.a.ChooseIdentifyFile(s.win)
		s.update(func() {
			switch {
			case err != nil:
				s.notes = append(s.notes, noticeOf(err))
			case path != "":
				s.identify.file = path
				s.startTake(settings.IdentifyFile, path)
			}
		})
	}()
}

// openMicrophoneSettings opens the system's settings of the microphone's
// permission, beside the main thread, which Windows' shell runs on.
func (s *shell) openMicrophoneSettings() {
	go func() {
		if err := s.a.OpenMicrophoneSettings(); err != nil {
			s.update(func() { s.notes = append(s.notes, noticeOf(err)) })
		}
	}()
}

// identifyButton is the button in the search box that opens the sheet.
func (s *shell) identifyButton() {
	s.iconButton("identify-open", "identify", locales.CmdIdentify(), s.identify.open, 18).Style(style.Width(28), style.Height(28)).OnClick(func() {
		s.openIdentify()
	})
}

// openIdentified opens what the app's pages of song recognition name, as
// a notification's click asks: the sheet, or a song's card. It reports
// whether target was one of them.
func (s *shell) openIdentified(target string) bool {
	rest, ok := strings.CutPrefix(target, app.IdentifyPage)
	if !ok || rest != "" && !strings.HasPrefix(rest, "/") {
		return false
	}
	id := strings.TrimPrefix(rest, "/")
	if id == "" {
		s.identify.open = true
		return true
	}
	if t := s.a.IdentifyState(); t.Found != nil && t.Found.ID == id {
		s.showCard(*t.Found)
		return true
	}
	for _, e := range s.a.Identified() {
		if e.ID == id {
			s.showCard(e)
			break
		}
	}
	return true
}

// showCard shows the card of a song named.
func (s *shell) showCard(e app.Identified) {
	s.identify.card, s.identify.cardOpen = e, true
}

// identifyDialogs are the sheet and the card, over the window.
func (s *shell) identifyDialogs() {
	s.identifySheet()
	v := &s.identify
	if !v.cardOpen {
		return
	}
	s.dialog(&v.cardOpen, dialogOptions{key: "identified-card", title: v.card.Song.Title, width: 560}, func() {
		s.identifiedCard(v.card, false)
	}, func() {
		// TODO(mygo 1.0): this handler changes v.cardOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("identified-close", locales.TrackInfoClose(), true).AutoFocus().OnClick(func() {
			v.cardOpen = false
		})
	})
}

// identifySheet is the sheet of a take: the source picker, then the level
// meter while it listens, the card of the song it named, or why it named
// none.
func (s *shell) identifySheet() {
	c := ui.Current()
	v := &s.identify
	if !v.open {
		return
	}
	k := &s.lk
	t := s.a.IdentifyState()
	key := s.a.IdentifyKeyStatus()
	s.dialog(&v.open, dialogOptions{key: "identify", title: locales.IdentifyTitle(), width: 560}, func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if key.Service == "" {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.IdentifyErrorNoKey()).Style(style.FontSize(k.bodySize()))
			return
		}
		s.identifySources(t)
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case t.Running:
			s.identifyListening(t)
		case t.Found != nil:
			s.identifiedCard(*t.Found, true)
		case t.Err != nil:
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(app.IdentifyErrorText(t.Err, t.Source)).Style(style.FontSize(k.bodySize()), style.TextColor(k.danger)).Role(ui.RoleAlert)
		}
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.IdentifySends(app.IdentifyServiceName(key.Service))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}, func() {
		switch {
		case key.Service == "":
			// TODO(mygo 1.0): this handler changes v.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.dialogButton("identify-settings", locales.ShellToastSettings(), true).AutoFocus().OnClick(func() {
				v.open = false
				s.navigate("/settings/playback")
			})
		case t.Running:
			s.dialogButton("identify-cancel", locales.ShortcutsCancel(), false).AutoFocus().OnClick(func() {
				s.a.IdentifyCancel()
			})
		case t.Err != nil || t.Found != nil:
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if app.IdentifyMicrophoneSettings(t.Err, t.Source) &&
				s.dialogButton("identify-mic-settings", locales.IdentifyOpenSettings(), false).Clicked() {
				s.openMicrophoneSettings()
			}
			label := locales.WidgetsTryAgain()
			if t.Found != nil {
				label = locales.IdentifyAnother()
			}
			if t.Source != settings.IdentifyFile || t.File != "" {
				s.dialogButton("identify-again", label, t.Err != nil).OnClick(func() {
					s.startTake(t.Source, t.File)
				})
			}
		}
		// Close leads where no other button does.
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if !t.Running && s.dialogButton("identify-close", locales.TrackInfoClose(), key.Service != "" && t.Err == nil).Clicked() {
			v.open = false
		}
	})
	if !v.open && t.Running {
		// Escape, or a click outside, cancels what listens.
		s.a.IdentifyCancel()
	}
	if t.Running {
		// The level meter moves.
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(66 * time.Millisecond)
	}
}

// identifySources is the picker of the source a take hears, and what each
// one hears: choosing another starts a take of it. It's a drop-down, as
// the four sources' names side by side would be wider than the sheet in
// many languages. The microphone warns of what it does to a Bluetooth
// headset. A phone has no picker: it hears its microphone (#1305).
func (s *shell) identifySources(t app.IdentifyTake) {
	k := &s.lk
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if onPhone {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.IdentifyAboutMicrophonePhone()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.IdentifyMicrophoneBluetooth()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		return
	}
	var sources, labels []string
	for _, src := range settings.IdentifySources {
		sources, labels = append(sources, src), append(labels, identifySourceName(src))
	}
	chosen := identifySourceName(s.set.Identify.Source)
	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.TrackInfoSource()).Style(style.FontSize(k.bodySize()), style.NoShrink(true))
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		sel := s.selectOf(&chosen, labels).Label(locales.TrackInfoSource()).Style(style.MinWidth(0), style.Shrink(1))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if at := slices.Index(labels, chosen); sel.Changed() && at >= 0 {
			switch src := sources[at]; src {
			case settings.IdentifyFile:
				s.set.Identify.Source = src
				s.a.IdentifyCancel()
				s.chooseIdentifyFile()
			default:
				s.startTake(src, "")
			}
		}
	})
	about := locales.IdentifyAboutComputer()
	switch s.set.Identify.Source {
	case settings.IdentifyMicrophone:
		about = locales.IdentifyAboutMicrophone()
	case settings.IdentifyMixMusic:
		about = locales.IdentifyAboutMixMusic()
	case settings.IdentifyFile:
		about = locales.IdentifyAboutFile()
	}
	// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.set.Identify.Source == settings.IdentifyMicrophone {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.IdentifyMicrophoneBluetooth()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.set.Identify.Source == settings.IdentifyFile {
		ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Wrap(true)).Children(func() {
			s.button("identify-choose", locales.IdentifyChooseFile(), s.identify.file == "").Disabled(t.Running).OnClick(func() {
				s.chooseIdentifyFile()
			})
			if f := s.identify.file; f != "" {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(filepath.Base(f)).Style(style.FontSize(k.smallSize()), style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
			}
		})
	}
}

// identifyListening is the take while it listens: what it does, its level
// meter, and that MixMusic paused what it played for it.
func (s *shell) identifyListening(t app.IdentifyTake) {
	k := &s.lk
	doing := locales.IdentifyListening()
	if t.Source == settings.IdentifyFile {
		doing = locales.IdentifyReading()
	}
	// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(doing).Key("identify-doing").Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight()))).Role(ui.RoleStatus)
	if t.Source != settings.IdentifyFile {
		// The level in decibels, from -60.
		db := -60.0
		if t.Level > 0 {
			db = max(-60, 20*math.Log10(t.Level))
		}
		ui.Meter(db, -60, 0, nil).Key("identify-meter").Label(locales.IdentifyLevel()).Style(style.Height(8))
	}
	if t.Paused {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.IdentifyPaused()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}
}

// identifiedCard is the card of a song named: its cover, title, artist and
// facts, and what to do with it. The title shows unless the dialog's
// title is the song's.
func (s *shell) identifiedCard(e app.Identified, titled bool) {
	k := &s.lk
	song := e.Song
	ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
		var art []media.Image
		if song.Cover != "" {
			art = []media.Image{{URL: song.Cover, Width: 600, Height: 600}}
		}
		s.cover("identified-cover-"+e.ID, art, 96, false)
		ui.Column().Style(style.Gap(4), style.Grow(1), style.MinWidth(0)).Children(func() {
			if titled {
				// TODO(mygo 1.0): .FontSize(k.size(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(song.Title).Style(style.FontSize(k.size(1.25)), style.FontWeight(style.Weight(k.titleWeight()))).Selectable()
			}
			if song.Artist != "" {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(song.Artist).Style(style.FontSize(k.bodySize())).Selectable()
			}
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(identifiedFrom(e)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		})
	})
	var rows []infoRow
	for _, f := range []struct{ label, value string }{
		{locales.LocalTagsAlbum(), song.Album}, {locales.LocalTagsGenre(), song.Genre},
		{locales.IdentifyReleased(), song.Released}, {locales.IdentifyLabel(), song.Label},
		{locales.PlaylistImportFieldIsrc(), song.ISRC}, {locales.IdentifyNamedBy(), song.Service},
	} {
		if f.value != "" {
			rows = append(rows, infoRow{label: f.label, value: f.value})
		}
	}
	if len(rows) > 0 {
		s.infoRows(rows)
	}
	s.identifiedActions(e)
}

// identifiedFrom says what the take of e heard, and when.
func identifiedFrom(e app.Identified) string {
	from := identifySourceName(e.Source)
	if e.Source == settings.IdentifyFile {
		from = e.File
	}
	return from + " · " + dateIn(e.At, "yMMMdjm")
}

// identifySourceName names a source as the picker does.
func identifySourceName(source string) string {
	switch source {
	case settings.IdentifyMicrophone:
		return locales.IdentifySourceMicrophone()
	case settings.IdentifyMixMusic:
		return locales.IdentifySourceMixMusic()
	case settings.IdentifyFile:
		return locales.IdentifySourceFile()
	}
	return locales.IdentifySourceComputer()
}

// identifiedTrackKey is the key of what fetch finds of the track of e.
func identifiedTrackKey(e app.Identified) string { return "identified-track:" + e.ID }

// identifiedTrack is the track the card's actions play, as it's found.
func (s *shell) identifiedTrack(e app.Identified) *loaded[media.Track] {
	return fetch(s, identifiedTrackKey(e), func(ctx context.Context) (media.Track, error) {
		return s.a.IdentifiedTrack(ctx, e.Song)
	})
}

// identifiedActions are the card's actions: on the closest track, once
// found, Play now, Play next, Add to queue, Like and Add to playlist; then
// Search; Share, Copy and Open on the service in a menu; and Fill tags for
// a file on this computer.
func (s *shell) identifiedActions(e app.Identified) {
	k := &s.lk
	l := s.identifiedTrack(e)
	t, found := l.value, l.done && l.err == nil
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if l.done && l.err != nil {
		text := locales.IdentifyNoTrack()
		if !errors.Is(l.err, app.ErrNoIdentifiedTrack) {
			text = errorText(l.err)
		}
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}
	ui.Row().Key("identified-actions").Style(style.Gap(8), style.Wrap(true)).Children(func() {
		s.button("identified-play", locales.LibraryPlay(), true).Disabled(!found).OnClick(func() {
			s.p.PlayTracks([]media.Track{t}, 0)
		})
		s.button("identified-next", strings.ToLower(locales.PanelPlayNext()), false).Disabled(!found).OnClick(func() {
			s.playNextTrack(t)
		})
		s.button("identified-queue", strings.ToLower(locales.PanelAddToQueue()), false).Disabled(!found).OnClick(func() {
			s.queueTrack(t)
		})
		liked := found && s.a.IsLiked(t.ID)
		label := locales.PanelLike()
		if liked {
			label = locales.PanelUnlike()
		}
		s.button("identified-like", strings.ToLower(label), false).Disabled(!found).OnClick(func() {
			s.setLiked(t, !liked)
		})
		if found {
			s.button("identified-add", locales.IdentifyAddTo(), false).Menu(func(m *ui.Menu) { s.addToMenus(m, []media.Track{t}) })
		}
		// TODO(mygo 1.0): this handler changes s.identify.open, s.identify.cardOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("identified-search", locales.LyricsSearchGo(), !found && l.done).OnClick(func() {
			s.identify.open, s.identify.cardOpen = false, false
			s.open(searchPath(strings.TrimSpace(e.Song.Title + " " + e.Song.Artist)))
		})
		card := s.identifiedShareTrack(e, t, found)
		s.iconButton("identified-more", "more", locales.CompactHeadMore(e.Song.Title), false, 18).Menu(func(m *ui.Menu) {
			s.shareItem(m, s.identifiedShare(e, t, found))
			s.copySongItems(m, card)
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
			if u := e.Song.Link; u != "" && m.Item(locales.PanelOpenIn(e.Song.LinkName)).Chosen() {
				s.openExternal(u)
			}
		})
		if e.Source == settings.IdentifyFile && s.identify.file != "" && filepath.Base(s.identify.file) == e.File {
			s.button("identified-tags", locales.IdentifyFillTags(), false).OnClick(func() {
				s.fillTags(s.identify.file, e.Song)
			})
		}
	})
}

// identifiedShareTrack is the song as a track, for Copy: the track found,
// else the song as the service named it, with its link.
func (s *shell) identifiedShareTrack(e app.Identified, t media.Track, found bool) media.Track {
	if found {
		return t
	}
	out := media.Track{Title: e.Song.Title, URL: e.Song.Link}
	if e.Song.Artist != "" {
		out.Artists = []media.Ref{{Name: e.Song.Artist}}
	}
	return out
}

// identifiedShare is what Share offers of the song: the service's link,
// and the track's found.
func (s *shell) identifiedShare(e app.Identified, t media.Track, found bool) shareTarget {
	target := shareTarget{kind: locales.ShareKindSong(), title: e.Song.Title, subtitle: e.Song.Artist}
	if e.Song.Cover != "" {
		target.art = []media.Image{{URL: e.Song.Cover, Width: 600, Height: 600}}
	}
	if found {
		target = s.songShare(t)
	}
	if e.Song.Link != "" && !strings.EqualFold(e.Song.LinkName, sourceName(t.Source)) {
		target.links = append(target.links, shareLink{e.Song.LinkName, e.Song.Link})
	}
	return target
}

// fillTags opens Edit info… of the file at path, its fields filled with
// what the service told of the song: saving writes those that differ.
func (s *shell) fillTags(path string, song recognize.Song) {
	go func() {
		opened := s.svc.LocalFiles.Open([]string{path})
		if len(opened.Tracks) == 0 {
			s.update(func() { s.notes = append(s.notes, notice(locales.ComputerCantPlayFile())) })
			return
		}
		t := opened.Tracks[0]
		ft, err := s.svc.LocalFiles.EditableTags(t.ID)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.tagDialogs.seq++
			was := formOf(ft.Tags)
			form := was
			form.title, form.artists = keep(song.Title, form.title), keep(song.Artist, form.artists)
			form.album, form.genre = keep(song.Album, form.album), keep(song.Genre, form.genre)
			if y, _, ok := strings.Cut(song.Released, "-"); ok && len(y) == 4 {
				form.year = y
			}
			s.identify.open, s.identify.cardOpen = false, false
			s.tagDialogs.edit = tagEditor{open: true, ids: []string{t.ID}, name: t.Title, form: form, was: was,
				cover: ft.Tags.Cover, coverURL: ft.CoverURL, seq: s.tagDialogs.seq}
		})
	}()
}

// keep returns v, or was where v is empty.
func keep(v, was string) string {
	if v == "" {
		return was
	}
	return v
}
