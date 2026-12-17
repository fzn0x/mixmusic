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
func (s *shell) identifyButton(c *ui.Context) {
	if s.iconButton(c, "identify-open", "identify", locales.CmdIdentify(), s.identify.open, 18).Size(28, 28).Clicked() {
		s.openIdentify()
	}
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
func (s *shell) identifyDialogs(c *ui.Context) {
	s.identifySheet(c)
	v := &s.identify
	if !v.cardOpen {
		return
	}
	s.dialog(c, &v.cardOpen, dialogOptions{key: "identified-card", title: v.card.Song.Title, width: 560}, func() {
		s.identifiedCard(c, v.card, false)
	}, func() {
		if s.dialogButton(c, "identified-close", locales.TrackInfoClose(), true).AutoFocus().Clicked() {
			v.cardOpen = false
		}
	})
}

// identifySheet is the sheet of a take: the source picker, then the level
// meter while it listens, the card of the song it named, or why it named
// none.
func (s *shell) identifySheet(c *ui.Context) {
	v := &s.identify
	if !v.open {
		return
	}
	k := &s.lk
	t := s.a.IdentifyState()
	key := s.a.IdentifyKeyStatus()
	s.dialog(c, &v.open, dialogOptions{key: "identify", title: locales.IdentifyTitle(), width: 560}, func() {
		if key.Service == "" {
			ui.Text(c, locales.IdentifyErrorNoKey()).FontSize(k.bodySize())
			return
		}
		s.identifySources(c, t)
		switch {
		case t.Running:
			s.identifyListening(c, t)
		case t.Found != nil:
			s.identifiedCard(c, *t.Found, true)
		case t.Err != nil:
			ui.Text(c, app.IdentifyErrorText(t.Err, t.Source)).FontSize(k.bodySize()).TextColor(k.danger).Role(ui.RoleAlert)
		}
		ui.Text(c, locales.IdentifySends(app.IdentifyServiceName(key.Service))).FontSize(k.smallSize()).TextColor(k.muted)
	}, func() {
		switch {
		case key.Service == "":
			if s.dialogButton(c, "identify-settings", locales.ShellToastSettings(), true).AutoFocus().Clicked() {
				v.open = false
				s.navigate("/settings/playback")
			}
		case t.Running:
			if s.dialogButton(c, "identify-cancel", locales.ShortcutsCancel(), false).AutoFocus().Clicked() {
				s.a.IdentifyCancel()
			}
		case t.Err != nil || t.Found != nil:
			if app.IdentifyMicrophoneSettings(t.Err, t.Source) &&
				s.dialogButton(c, "identify-mic-settings", locales.IdentifyOpenSettings(), false).Clicked() {
				s.openMicrophoneSettings()
			}
			label := locales.WidgetsTryAgain()
			if t.Found != nil {
				label = locales.IdentifyAnother()
			}
			if t.Source != settings.IdentifyFile || t.File != "" {
				if s.dialogButton(c, "identify-again", label, t.Err != nil).Clicked() {
					s.startTake(t.Source, t.File)
				}
			}
		}
		// Close leads where no other button does.
		if !t.Running && s.dialogButton(c, "identify-close", locales.TrackInfoClose(), key.Service != "" && t.Err == nil).Clicked() {
			v.open = false
		}
	})
	if !v.open && t.Running {
		// Escape, or a click outside, cancels what listens.
		s.a.IdentifyCancel()
	}
	if t.Running {
		// The level meter moves.
		c.After(66 * time.Millisecond)
	}
}

// identifySources is the picker of the source a take hears, and what each
// one hears: choosing another starts a take of it. It's a drop-down, as
// the four sources' names side by side would be wider than the sheet in
// many languages. The microphone warns of what it does to a Bluetooth
// headset. A phone has no picker: it hears its microphone (#1305).
func (s *shell) identifySources(c *ui.Context, t app.IdentifyTake) {
	k := &s.lk
	if onPhone {
		ui.Text(c, locales.IdentifyAboutMicrophonePhone()).FontSize(k.smallSize()).TextColor(k.muted)
		ui.Text(c, locales.IdentifyMicrophoneBluetooth()).FontSize(k.smallSize()).TextColor(k.muted)
		return
	}
	var sources, labels []string
	for _, src := range settings.IdentifySources {
		sources, labels = append(sources, src), append(labels, identifySourceName(src))
	}
	chosen := identifySourceName(s.set.Identify.Source)
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, locales.TrackInfoSource()).FontSize(k.bodySize()).Shrink(0)
		sel := s.selectOf(c.Key("identify-source"), &chosen, labels).Label(locales.TrackInfoSource()).MinWidth(0).Shrink(1)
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
	ui.Text(c, about).FontSize(k.smallSize()).TextColor(k.muted)
	if s.set.Identify.Source == settings.IdentifyMicrophone {
		ui.Text(c, locales.IdentifyMicrophoneBluetooth()).FontSize(k.smallSize()).TextColor(k.muted)
	}
	if s.set.Identify.Source == settings.IdentifyFile {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			if s.button(c, "identify-choose", locales.IdentifyChooseFile(), s.identify.file == "").Disabled(t.Running).Clicked() {
				s.chooseIdentifyFile()
			}
			if f := s.identify.file; f != "" {
				ui.Text(c, filepath.Base(f)).FontSize(k.smallSize()).SingleLine().MinWidth(0).Shrink(1)
			}
		})
	}
}

// identifyListening is the take while it listens: what it does, its level
// meter, and that MixMusic paused what it played for it.
func (s *shell) identifyListening(c *ui.Context, t app.IdentifyTake) {
	k := &s.lk
	doing := locales.IdentifyListening()
	if t.Source == settings.IdentifyFile {
		doing = locales.IdentifyReading()
	}
	ui.Text(c.Key("identify-doing"), doing).FontSize(k.bodySize()).FontWeight(k.leadWeight()).Role(ui.RoleStatus)
	if t.Source != settings.IdentifyFile {
		// The level in decibels, from -60.
		db := -60.0
		if t.Level > 0 {
			db = max(-60, 20*math.Log10(t.Level))
		}
		ui.Meter(c.Key("identify-meter"), db, -60, 0, nil).Label(locales.IdentifyLevel()).Height(8)
	}
	if t.Paused {
		ui.Text(c, locales.IdentifyPaused()).FontSize(k.smallSize()).TextColor(k.muted)
	}
}

// identifiedCard is the card of a song named: its cover, title, artist and
// facts, and what to do with it. The title shows unless the dialog's
// title is the song's.
func (s *shell) identifiedCard(c *ui.Context, e app.Identified, titled bool) {
	k := &s.lk
	song := e.Song
	ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
		var art []media.Image
		if song.Cover != "" {
			art = []media.Image{{URL: song.Cover, Width: 600, Height: 600}}
		}
		s.cover(c, "identified-cover-"+e.ID, art, 96, false)
		ui.Column(c).Gap(4).Grow(1).MinWidth(0).Children(func() {
			if titled {
				ui.Text(c, song.Title).FontSize(k.size(1.25)).FontWeight(k.titleWeight()).Selectable()
			}
			if song.Artist != "" {
				ui.Text(c, song.Artist).FontSize(k.bodySize()).Selectable()
			}
			ui.Text(c, identifiedFrom(e)).FontSize(k.smallSize()).TextColor(k.muted)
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
		s.infoRows(c, rows)
	}
	s.identifiedActions(c, e)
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
func (s *shell) identifiedActions(c *ui.Context, e app.Identified) {
	k := &s.lk
	l := s.identifiedTrack(e)
	t, found := l.value, l.done && l.err == nil
	if l.done && l.err != nil {
		text := locales.IdentifyNoTrack()
		if !errors.Is(l.err, app.ErrNoIdentifiedTrack) {
			text = errorText(l.err)
		}
		ui.Text(c, text).FontSize(k.smallSize()).TextColor(k.muted)
	}
	ui.Row(c.Key("identified-actions")).Gap(8).Wrap().Children(func() {
		if s.button(c, "identified-play", locales.LibraryPlay(), true).Disabled(!found).Clicked() {
			s.p.PlayTracks([]media.Track{t}, 0)
		}
		if s.button(c, "identified-next", strings.ToLower(locales.PanelPlayNext()), false).Disabled(!found).Clicked() {
			s.playNextTrack(t)
		}
		if s.button(c, "identified-queue", strings.ToLower(locales.PanelAddToQueue()), false).Disabled(!found).Clicked() {
			s.queueTrack(t)
		}
		liked := found && s.a.IsLiked(t.ID)
		label := locales.PanelLike()
		if liked {
			label = locales.PanelUnlike()
		}
		if s.button(c, "identified-like", strings.ToLower(label), false).Disabled(!found).Clicked() {
			s.setLiked(t, !liked)
		}
		if found {
			s.button(c, "identified-add", locales.IdentifyAddTo(), false).Menu(func(m *ui.Menu) { s.addToMenus(m, []media.Track{t}) })
		}
		if s.button(c, "identified-search", locales.LyricsSearchGo(), !found && l.done).Clicked() {
			s.identify.open, s.identify.cardOpen = false, false
			s.open(searchPath(strings.TrimSpace(e.Song.Title + " " + e.Song.Artist)))
		}
		card := s.identifiedShareTrack(e, t, found)
		s.iconButton(c, "identified-more", "more", locales.CompactHeadMore(e.Song.Title), false, 18).Menu(func(m *ui.Menu) {
			s.shareItem(m, s.identifiedShare(e, t, found))
			s.copySongItems(m, card)
			if u := e.Song.Link; u != "" && m.Item(locales.PanelOpenIn(e.Song.LinkName)).Chosen() {
				go s.svc.System.OpenExternal(u)
			}
		})
		if e.Source == settings.IdentifyFile && s.identify.file != "" && filepath.Base(s.identify.file) == e.File {
			if s.button(c, "identified-tags", locales.IdentifyFillTags(), false).Clicked() {
				s.fillTags(s.identify.file, e.Song)
			}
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
