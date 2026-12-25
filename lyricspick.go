package main

// Pick the lyrics of the track that plays (#598). Above the lyrics, in the
// lyrics panel and on the now playing page, beside synced and plain text,
// and under "No lyrics found for this track.", a button names where the
// lyrics come from and opens the menu of every source that is on, each
// with what it answered (internal/app's lyricspick.go): picking one that
// found lyrics shows them at once, and one not asked yet asks it then.
// Automatic goes back to the lookup's choice. Search by title and artist…
// asks every source for another title and artist, and Edit lyrics…
// opens the lyrics shown as LRC, to correct them. A pick is kept for the
// track, and every window, the mini player and the notch's too, looks the
// lyrics up again as it changes, with their translation and romanization.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// lyricsPickView is what the dialogs of the lyrics' sources show.
type lyricsPickView struct {
	search lyricsSearch
	edit   lyricsEdit
}

type candidatePreview struct {
	loading bool
	done    bool
	lyrics  lyrics.Lyrics
	err     error
}

// lyricsSearch is the dialog of Search by title and artist…: of which
// track, and what the sources found, once they answered the latest search,
// seq. Whether it is open, the title and artist to ask for, whether it
// searches and the source filter are signals of the shell (state_lyrics2.go),
// and the dialog follows pickSearchVer as found, previews and expanded
// change.
type lyricsSearch struct {
	track    media.Track
	seq      int
	found    []app.LyricsChoice
	expanded map[string]bool
	previews map[string]*candidatePreview
}

// lyricsEdit is the dialog of Edit lyrics…: of which track, and the lyrics
// it started from, which give the edit their credit. Whether it is open, its
// text as it is edited, whether it saves and why it couldn't be kept are
// signals of the shell (state_lyrics2.go).
type lyricsEdit struct {
	track media.Track
	from  lyrics.Lyrics
}

// lyricsSourceItem is an item of the menu of the lyrics' sources: its ID
// and label, what its source answered under it, whether it's the one
// picked, and what choosing it picks.
type lyricsSourceItem struct {
	id, label, detail string
	on                bool
	pick              app.LyricsPick
}

// lyricsSourceItems are the items of the menu of the lyrics' sources ch
// tells of: Automatic, the edit or the result of a search picked, then
// each source that is on, in the user's order.
func lyricsSourceItems(ch app.LyricsChoices) []lyricsSourceItem {
	items := []lyricsSourceItem{{id: "automatic", label: locales.LyricsSourceAutomatic(), on: ch.Picked.IsZero()}}
	if ch.Picked.Edited != nil {
		items = append(items, lyricsSourceItem{id: "edited", label: locales.LyricsSourceEdited(), on: true, pick: ch.Picked})
	}
	if f := ch.Search; f != nil {
		items = append(items, lyricsSourceItem{id: "searched", on: true, pick: f.Pick, detail: lyricsStateText(*f),
			label: searchedChoiceLabel(*f)})
	}
	for _, f := range ch.Sources {
		items = append(items, lyricsSourceItem{id: "source-" + f.Pick.Source + "-" + f.Pick.Caption, label: lyricsChoiceName(f),
			detail: lyricsStateText(f), on: f.On, pick: f.Pick})
	}
	return items
}

func searchedChoiceLabel(f app.LyricsChoice) string {
	name := lyricsChoiceName(f)
	if f.Pick.Candidate != "" {
		return locales.LyricsSourceSearchedCandidate(name, f.Pick.Candidate)
	}
	return locales.LyricsSourceSearched(name, f.Pick.Title, f.Pick.Artist)
}

// lyricsChoiceName names the source of a choice: a plugin's as the app
// names it, and a caption track by its language.
func lyricsChoiceName(f app.LyricsChoice) string {
	name := f.Name
	if name == "" {
		name = lyricsSourceText()[f.Pick.Source].name
	}
	if f.Pick.Caption != "" {
		return locales.LyricsSourceCaptionTrack(name, captionLanguageName(f.Pick.Caption, f.CaptionName))
	}
	return name
}

// captionLanguageName is the name of the language of YouTube's code, as
// "pt-BR", in the language the window shows: that of the language, or of
// its own without its region, as Translate lyrics to names them; else the
// name YouTube gave its caption track, or else the code.
func captionLanguageName(code, youtube string) string {
	base, _, _ := strings.Cut(code, "-")
	for _, want := range []string{code, base} {
		for _, l := range translateLanguages {
			if strings.EqualFold(l.code, want) {
				return l.name()
			}
		}
	}
	if youtube != "" {
		return youtube
	}
	return code
}

// lyricsStateText says what the source of a choice answered.
func lyricsStateText(f app.LyricsChoice) string {
	switch f.State {
	case app.LyricsNotAsked:
		return locales.LyricsSourceNotAsked()
	case app.LyricsNotFound:
		return locales.LyricsSourceNotFound()
	case app.LyricsUnreachable:
		return locales.LyricsSourceUnreachable()
	}
	l := f.Lyrics
	if l.Instrumental {
		return locales.LyricsSourceInstrumental()
	}
	timing := "plain"
	switch {
	case l.WordTimed():
		timing = "words"
	case l.Synced:
		timing = "lines"
	}
	shown := "no"
	if f.Showing {
		shown = "yes"
	}
	return locales.LyricsSourceFound(shown, timing, wordedLines(l))
}

// wordedLines counts the lines of lyrics with words.
func wordedLines(l lyrics.Lyrics) int {
	n := 0
	for _, line := range l.Lines {
		if strings.TrimSpace(line.Text) != "" {
			n++
		}
	}
	return n
}

// lyricsPickedName names what the lyrics of a track show from, as ch
// tells: Automatic (naming the active source when one is showing), the
// edit, or the source picked.
func lyricsPickedName(ch app.LyricsChoices, ly *lyrics.Lyrics) string {
	switch {
	case ch.Picked.IsZero():
		for _, f := range ch.Sources {
			if f.Showing {
				return locales.LyricsSourceAutomaticFrom(lyricsChoiceName(f))
			}
		}
		if ly != nil && ly.Source != "" {
			return locales.LyricsSourceAutomaticFrom(app.LyricsSourceName(ly.Source))
		}
		return locales.LyricsSourceAutomatic()
	case ch.Picked.Edited != nil:
		return locales.LyricsSourceEdited()
	case ch.Search != nil:
		return lyricsChoiceName(*ch.Search)
	}
	for _, f := range ch.Sources {
		if f.On {
			return lyricsChoiceName(f)
		}
	}
	return lyricsChoiceName(app.LyricsChoice{Pick: ch.Picked})
}

// lyricsSourceButton is the choice of where the lyrics of t come from,
// above them or under why there are none: its label, and a button naming
// the choice, which opens the menu of the sources. ly are the lyrics that
// show, nil for none, which Edit lyrics… starts from.
func (s *shell) lyricsSourceButton(t media.Track, ly *lyrics.Lyrics, where string) {
	if t.Source == media.SourceRadio {
		return // the lyrics of a song on air are looked up, not chosen (#924)
	}
	k := &s.lk
	name := lyricsPickedName(s.svc.Catalog.LyricsChoices(t), ly)
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		ui.Text(k.sentence(locales.LyricsSource())).Style(style.FontSize(k.smallSize()))
		look := style.Of(s.hover(style.Background(k.hover)), style.Pressed(style.Background(k.press)))
		if k.tonal {
			look = style.Of(style.Background(k.surface2), look)
		} else {
			look = style.Of(style.BorderWidth(2), style.BorderColor(k.outline), look)
		}
		b := s.buttonBase().Key("lyrics-pick-"+where).Style(style.Height(34), style.PaddingStart(14), style.PaddingEnd(10), style.Gap(4), style.Radius(k.round(34)), style.Cursor(style.CursorPointer), look).Label(locales.LyricsSourceLabel(name))
		b.Children(func() {
			ui.Text(name).Style(style.FontSize(k.smallSize()), style.NoWrap(true))
			ui.Icon(lineIcon("chevronDown")).Style(style.FontSize(14), style.TextColor(k.muted))
		})
		s.menuOn(b, func(m *ui.Menu) { s.lyricsSourceMenu(m, t, ly) })
	})
}

// lyricsSourceMenu is the menu of the sources of the lyrics of t, which ly
// are when they show.
func (s *shell) lyricsSourceMenu(m *ui.Menu, t media.Track, ly *lyrics.Lyrics) {
	for _, it := range lyricsSourceItems(s.svc.Catalog.LyricsChoices(t)) {
		item := m.Item(it.label).ID(it.id).Radio(it.on).OnClick(func() {
			if !it.on {
				s.pickLyrics(t, it.pick, nil)
			}
		})
		s.menuWords(item, it.label, it.detail, "", false)
	}
	m.Separator()
	m.Item(locales.LyricsSourceSearch()).ID("search").OnClick(func() {
		s.openLyricsSearch(t)
	})
	m.Item(locales.LyricsSourceEdit()).ID("edit").OnClick(func() {
		var from lyrics.Lyrics
		if ly != nil {
			from = *ly
		}
		s.lyricsView.pick.edit = lyricsEdit{track: t, from: from}
		s.pickEditText().Set(from.LRC())
		s.pickEditProblem().Set("")
		s.pickEditSaving().Set(false)
		s.pickEditOpen().Set(true)
	})
}

// pickLyrics keeps pick for the lyrics of t, beside the main thread: the
// windows hear of it (followLyricsPicks). found are the lyrics the pick's
// source found, which then show at once.
func (s *shell) pickLyrics(t media.Track, pick app.LyricsPick, found *lyrics.Lyrics) {
	go func() {
		if err := s.svc.Catalog.PickLyrics(t, pick, found); err != nil {
			s.update(func() { s.tell(noticeOf(err)) })
		}
	}()
}

// followLyricsPicks has the lyrics of a track looked up again as the
// listener picks them, in this window or another, until it closes.
func (s *shell) followLyricsPicks() func() {
	return s.a.OnLyricsPicked(func(id string, ready bool) { s.update(func() { s.lyricsRepicked(id, ready) }) })
}

// lyricsRepicked looks the lyrics of the track id up again, their
// translation and romanization too: those shown stay until the new ones
// come when they are ready, as lyrics a source found are. The lines
// chosen to share go.
func (s *shell) lyricsRepicked(id string, ready bool) {
	key := "lyrics:" + id
	if ready {
		s.refetch(key)
	} else {
		s.forget(key)
	}
	for k := range s.loads {
		if strings.HasPrefix(k, "lyrics-translation:"+id+":") || k == "lyrics-romaji:"+id || strings.HasPrefix(k, "lyrics-romanized:"+id+":") {
			delete(s.loads, k)
		}
	}
	if s.lyricPick.track == id {
		s.lyricPick = lyricsPick{}
		s.touch()
	}
	if s.lyricsView.track == id {
		s.lyricsView.track = ""
	}
}

// openLyricsSearch opens Search by title and artist… for t, with the title
// and artist its lyrics are looked up by, which it asks for at once.
func (s *shell) openLyricsSearch(t media.Track) {
	v := &s.lyricsView.pick.search
	title, artist := s.svc.Catalog.LyricsSearchQuery(t)
	*v = lyricsSearch{track: t, seq: v.seq}
	s.pickSearchTitle().Set(title)
	s.pickSearchArtist().Set(artist)
	s.pickSearchOpen().Set(true)
	s.searchLyrics()
}

// searchLyrics asks every source for the title and artist of the dialog,
// beside the main thread, unless one is missing.
func (s *shell) searchLyrics() {
	v := &s.lyricsView.pick.search
	title, artist := s.pickSearchTitle().Peek(), s.pickSearchArtist().Peek()
	if strings.TrimSpace(title) == "" || strings.TrimSpace(artist) == "" {
		return
	}
	v.seq++
	seq, t := v.seq, v.track
	v.found = nil
	v.expanded, v.previews = map[string]bool{}, map[string]*candidatePreview{}
	s.pickSearching().Set(true)
	s.pickSearchFilter().Set("")
	s.pickSearchChanged()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		found := s.svc.Catalog.SearchLyrics(ctx, t, title, artist)
		s.update(func() {
			if v := &s.lyricsView.pick.search; v.seq == seq && s.pickSearchOpen().Peek() {
				v.found = found
				s.pickSearching().Set(false)
				s.pickSearchChanged()
			}
		})
	}()
}

// previewCandidate fetches an unloaded candidate's lyrics on demand.
func (s *shell) previewCandidate(candKey string, pick app.LyricsPick) {
	v := &s.lyricsView.pick.search
	if v.previews == nil {
		v.previews = map[string]*candidatePreview{}
	}
	if p := v.previews[candKey]; p != nil && (p.loading || (p.done && (p.err == nil || errors.Is(p.err, lyrics.ErrNotFound)))) {
		return
	}
	seq, t := v.seq, v.track
	v.previews[candKey] = &candidatePreview{loading: true}
	s.pickSearchChanged()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		l, err := s.svc.Catalog.PreviewLyricsCandidate(ctx, t, pick)
		s.update(func() {
			v := &s.lyricsView.pick.search
			if v.seq != seq {
				return
			}
			v.previews[candKey] = &candidatePreview{done: true, lyrics: l, err: err}
			s.pickSearchChanged()
		})
	}()
}

// lyricsPickDialogs shows Search by title and artist… and Edit lyrics…
// while they are open.
func (s *shell) lyricsPickDialogs() {
	s.lyricsSearchDialog()
	s.lyricsEditDialog()
}

// lyricsSearchDialog shows Search by title and artist…: the title and
// artist to ask for, source filter pills, and every candidate returned.
func (s *shell) lyricsSearchDialog() {
	v := &s.lyricsView.pick.search
	open := s.pickSearchOpen()
	ui.Watch(open.Get, func(on, was bool) {
		if !on && was {
			v.found, v.previews, v.expanded = nil, nil, nil
			s.pickSearching().Set(false)
			s.pickSearchChanged()
		}
	})
	k := &s.lk
	title, artist, filter := s.pickSearchTitle(), s.pickSearchArtist(), s.pickSearchFilter()
	s.dialog(open, dialogOptions{key: "lyrics-search", title: locales.LyricsSearchTitle(), width: 680}, func() {
		ui.Text(locales.LyricsSearchAbout()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
		ui.Column().Style(style.Gap(12)).Children(func() {
			field := func(key, label string, value *ui.Signal[string], focus bool) {
				ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
					ui.Text(label).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Width(96), style.NoShrink(true))
					in := s.keyboard(ui.TextInput(value).OnSubmit(s.searchLyrics), fieldFind).Key("lyrics-search-"+key).Label(label).Style(style.Grow(1), style.MinWidth(0))
					if focus {
						in.AutoFocus()
					}
				})
			}
			field("title", locales.LyricsSearchSongTitle(), title, true)
			field("artist", locales.LyricsSearchArtist(), artist, false)
		})
		ui.Show(s.pickSearching().Get, func() {
			ui.Text(locales.LyricsSearchLooking()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		}, func() {
			ui.Dynamic(func() {
				s.pickSearchVer().Get()
				if len(v.found) > 0 {
					s.lyricsSearchFilterPills(v)
				}
			})
			ui.Column().Style(style.Gap(8)).Children(func() {
				ui.Dynamic(func() {
					s.pickSearchVer().Get()
					at := filter.Get()
					for idx, f := range v.found {
						if at != "" && f.Pick.Source != at {
							continue
						}
						s.lyricsFoundRow(idx, f)
					}
				})
			})
		})
	}, func() {
		s.dialogButton("lyrics-search-cancel", locales.LibraryCancel(), false).OnClick(func() {
			s.closeDialog(open)
		})
		empty := func(in *ui.Signal[string]) bool { return strings.TrimSpace(in.Get()) == "" }
		s.dialogButton("lyrics-search-go", locales.LyricsSearchGo(), true).Disabled(func() bool { return empty(title) || empty(artist) }).OnClick(s.searchLyrics)
	})
}

func (s *shell) lyricsSearchFilterPills(v *lyricsSearch) {
	k := &s.lk
	filter := s.pickSearchFilter()
	type srcCount struct {
		key   string
		name  string
		found int
	}
	var sources []srcCount
	seen := map[string]int{}
	totalFound := 0
	for _, f := range v.found {
		idx, ok := seen[f.Pick.Source]
		if !ok {
			idx = len(sources)
			seen[f.Pick.Source] = idx
			sources = append(sources, srcCount{key: f.Pick.Source, name: lyricsChoiceName(f)})
		}
		if f.State == app.LyricsFound {
			sources[idx].found++
			totalFound++
		}
	}
	pill := func(key, label string) {
		value := key
		if key == "all" {
			value = ""
		}
		active := func() bool { return filter.Get() == value }
		b := s.buttonBase().Key("lyrics-filter-"+key).Style(style.Height(28), style.Padding(0, 12, 0, 12), style.Radius(k.round(28)), style.Cursor(style.CursorPointer),
			style.Background(k.surface2), style.TextColor(k.text), s.hover(style.Background(k.hover)),
			style.When(active, style.Background(k.accent), style.TextColor(k.accentText)), s.hoverWhile(active, style.Background(k.accent))).Label(label)
		b.Children(func() {
			ui.Text(label).Style(style.FontSize(k.smallSize()), style.SingleLine(true))
		})
		b.OnClick(func() { filter.Set(value) })
	}
	ui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
		pill("all", locales.LyricsSearchFilterAll(totalFound))
		for _, sc := range sources {
			label := sc.name
			if sc.found > 0 {
				label = locales.LyricsSearchFilterSource(sc.name, sc.found)
			}
			pill(sc.key, label)
		}
	})
}

// lyricsFoundRow is a source's answer or candidate in the search dialog:
// its credit, candidate metadata, timing/preview, and action buttons.
func (s *shell) lyricsFoundRow(idx int, f app.LyricsChoice) {
	k := &s.lk
	v := &s.lyricsView.pick.search
	found := f.State == app.LyricsFound
	candKey := fmt.Sprintf("%s\x00%s", f.Pick.Source, f.Pick.CandidateID)

	ly := f.Lyrics
	loaded := f.Loaded
	var previewErr error
	loadingPreview := false
	if found && !loaded && v.previews != nil {
		if p := v.previews[candKey]; p != nil {
			loadingPreview = p.loading
			if p.done {
				previewErr = p.err
				if p.err == nil {
					ly = p.lyrics
					loaded = true
				}
			}
		}
	}
	display := f
	display.Lyrics = ly

	rowKey := fmt.Sprintf("lyrics-found-%d-%s-%s", idx, f.Pick.Source, f.Pick.CandidateID)
	ui.Column().Key(rowKey).Style(style.Gap(4), style.Padding(12, 16), style.Radius(k.radiusSm), style.Background(k.surface2)).Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				if found && loaded && ly.Source != "" {
					ui.RichText(func() { s.creditParts(ly) }).Style(style.FontSize(k.bodySize()))
				} else {
					ui.Text(lyricsChoiceName(f)).Style(style.FontSize(k.bodySize()))
				}
				if f.TrackTitle != "" {
					meta := locales.LyricsSearchCandidate(f.TrackTitle, f.TrackArtist)
					if f.Album != "" {
						meta = locales.LyricsSearchCandidateAlbum(f.TrackTitle, f.TrackArtist, f.Album)
					}
					if f.Duration > 0 {
						meta += " · " + formatCandDuration(f.Duration, v.track.DurationMs)
					}
					ui.Text(meta).Style(style.FontSize(k.smallSize()), style.SingleLine(true), style.MinWidth(0))
				}
				notFoundPreview := previewErr != nil && errors.Is(previewErr, lyrics.ErrNotFound)
				statusText := lyricsStateText(display)
				switch {
				case !found:
				case loadingPreview:
					statusText = locales.LyricsSearchPreviewLoading()
				case notFoundPreview:
					statusText = locales.LyricsSourceNotFound()
				case previewErr != nil:
					statusText = locales.LyricsSearchPreviewFailed()
				case !loaded:
					statusText = lyricsHintText(f.SyncHint)
				}
				ui.Text(statusText).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
			if found && !(previewErr != nil && errors.Is(previewErr, lyrics.ErrNotFound)) && !(loaded && ly.Instrumental) {
				ui.Row().Style(style.NoShrink(true), style.Gap(8), style.Align(style.Center)).Children(func() {
					if !loaded {
						s.dialogButton(fmt.Sprintf("lyrics-found-preview-%d", idx), locales.LyricsSearchPreview(), false).
							Disabled(loadingPreview).OnClick(func() {
							if !loadingPreview {
								s.previewCandidate(candKey, f.Pick)
							}
						})
					} else if wordedLines(ly) > 3 {
						expanded := v.expanded != nil && v.expanded[candKey]
						lbl := locales.LyricsSearchPreview()
						if expanded {
							lbl = locales.LyricsSearchPreviewLess()
						}
						s.dialogButton(fmt.Sprintf("lyrics-found-expand-%d", idx), lbl, false).OnClick(func() {
							if v.expanded == nil {
								v.expanded = map[string]bool{}
							}
							v.expanded[candKey] = !expanded
							s.pickSearchChanged()
						})
					}
					useLabel := locales.LyricsSearchUseFrom(lyricsChoiceName(f))
					if f.TrackTitle != "" {
						useLabel = locales.LyricsSearchUseCandidate(lyricsChoiceName(f), f.TrackTitle)
					}
					use := s.dialogButton(fmt.Sprintf("lyrics-found-use-%d", idx), locales.LyricsSearchUse(), false).
						Label(useLabel)
					use.OnClick(func() {
						s.closeDialog(s.pickSearchOpen())
						if loaded {
							l := ly
							s.pickLyrics(v.track, f.Pick, &l)
						} else {
							s.pickLyrics(v.track, f.Pick, nil)
						}
					})
				})
			}
		})
		if !found || !loaded {
			return
		}
		limit := 3
		if v.expanded != nil && v.expanded[candKey] {
			limit = 12
		}
		n := 0
		for _, line := range ly.Lines {
			if n == limit {
				break
			}
			if text := strings.TrimSpace(line.Text); text != "" {
				ui.Text(text).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
				n++
			}
		}
	})
}

func lyricsHintText(hint string) string {
	switch hint {
	case "words":
		return locales.LyricsSearchHintWords()
	case "lines":
		return locales.LyricsSearchHintLines()
	case "plain":
		return locales.LyricsSearchHintPlain()
	default:
		return locales.LyricsSearchHintUnknown()
	}
}

func formatCandDuration(d time.Duration, trackMs int) string {
	sec := int(math.Round(d.Seconds()))
	base := fmt.Sprintf("%d:%02d", sec/60, sec%60)
	if trackMs <= 0 {
		return base
	}
	delta := int(math.Round((d - time.Duration(trackMs)*time.Millisecond).Seconds()))
	if delta == 0 {
		return base
	}
	return fmt.Sprintf("%s (%+ds)", base, delta)
}

// lyricsEditDialog shows Edit lyrics…: the lyrics as LRC, in a box to
// correct them, kept for the track with Save.
func (s *shell) lyricsEditDialog() {
	open, text, problem, saving := s.pickEditOpen(), s.pickEditText(), s.pickEditProblem(), s.pickEditSaving()
	ui.Watch(open.Get, func(on, was bool) {
		if !on && was {
			s.lyricsView.pick.edit = lyricsEdit{}
			text.Set("")
			problem.Set("")
		}
	})
	k := &s.lk
	s.dialog(open, dialogOptions{key: "lyrics-edit", title: locales.LyricsEditTitle(), width: 640, busy: saving.Peek}, func() {
		ui.Text(locales.LyricsEditAbout()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
		remoteLeavesText(ui.TextArea(text)).Key("lyrics-edit-text").Style(style.Height(320)).Label(locales.LyricsEditLabel()).AutoFocus()
		ui.Show(func() bool { return problem.Get() != "" }, func() {
			ui.Text(problem.Get).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
		})
	}, func() {
		s.dialogButton("lyrics-edit-cancel", locales.LibraryCancel(), false).Disabled(saving.Get).OnClick(func() {
			s.closeDialog(open)
		})
		s.dialogButton("lyrics-edit-save", locales.LibrarySave(), true).Disabled(saving.Get).OnClick(func() {
			s.saveLyricsEdit()
		})
	})
}

// saveLyricsEdit keeps the lyrics edited for their track, beside the main
// thread, and closes the dialog; lyrics of no words stay in it, saying
// why.
func (s *shell) saveLyricsEdit() {
	e := &s.lyricsView.pick.edit
	s.pickEditSaving().Set(true)
	s.pickEditProblem().Set("")
	t, text, from := e.track, s.pickEditText().Peek(), e.from
	go func() {
		_, err := s.svc.Catalog.EditLyrics(t, text, from)
		s.update(func() {
			if s.lyricsView.pick.edit.track.ID != t.ID {
				return
			}
			s.pickEditSaving().Set(false)
			switch {
			case errors.Is(err, app.ErrLyricsEmpty):
				s.pickEditProblem().Set(locales.LyricsEditEmpty())
			case err != nil:
				s.pickEditProblem().Set(errorText(err))
			default:
				s.pickEditOpen().Set(false)
			}
		})
	}()
}
