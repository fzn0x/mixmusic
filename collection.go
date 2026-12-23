package main

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// headProps are what the head of an album, a playlist or an artist shows.
type headProps struct {
	// title is the collection's, which the top bar shows with its
	// artwork and its buttons once the page scrolled the head away; it
	// shows none for a head without.
	title       string
	art         []media.Image
	moving      bool // art plays when it's a GIF that moves (movingcover.go)
	round       bool
	source      media.Source
	facts       []fact
	description string
	playLabel   string
	play        func()
	shuffle     func()
	// keep is a save or follow toggle, with its labels; keeping is set
	// while its service answers.
	keep      *bool
	keepLabel string
	keptLabel string
	onKeep    func(on bool)
	keeping   bool
	// download downloads the collection, if set.
	download *downloadHead
	menu     func(m *ui.Menu)
}

// fact is one of the facts of a collection's head: a text, or artists,
// each a link to its page.
type fact struct {
	text    string
	artists []media.Ref
}

// texts are facts of texts alone.
func texts(ts ...string) []fact {
	out := make([]fact, len(ts))
	for i, t := range ts {
		out[i] = fact{text: t}
	}
	return out
}

// collectionHead pairs the artwork with the facts and the actions, and
// tells the top bar of them (headed).
func (s *shell) collectionHead(h headProps) {
	k := &s.lk
	size := float32(math.Round(float64(k.cover * 208 / 172)))
	if s.paneWidth() < 720 {
		size = float32(math.Round(float64(k.cover * 128 / 172)))
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	head := ui.Row().Style(style.Gap(24), style.Align(style.End)).Margin(0, 0, 32)
	if h.title != "" {
		s.headed(head, barHead{title: h.title, art: h.art, round: h.round, play: h.play, shuffle: h.shuffle,
			download: h.download, menu: h.menu})
	}
	head.Children(func() {
		if h.moving {
			s.movingCoverLarge("head-cover", h.art, size, true, locales.CollectionMovingCover(h.title))
		} else {
			s.coverLarge("head-cover", h.art, size, h.round)
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(12)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
				s.sourceMark(h.source, false)
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.RichText(func() {
					ui.Text(sourceName(h.source))
					for _, f := range h.facts {
						switch {
						case len(f.artists) > 0:
							ui.Text(" · ")
							for j, a := range f.artists {
								if j > 0 {
									ui.Text(", ")
								}
								if a.ID == "" {
									ui.Text(a.Name)
								} else {
									s.linkOf(a.Name, artistPath(a.ID))
								}
							}
						case f.text != "":
							ui.Text(" · " + f.text)
						}
					}
				}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
			if h.description != "" {
				d := h.description
				if len([]rune(d)) > 320 {
					d = string([]rune(d)[:320]) + "…"
				}
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(d).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(3), style.MaxWidth(640))
			}
			ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
				if h.play != nil {
					label := h.playLabel
					if label == "" {
						label = locales.LibraryPlay()
					}
					s.button("head-play", label, true).OnClick(func() {
						h.play()
					})
				}
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if h.shuffle != nil && s.button("head-shuffle", locales.LibraryShuffle(), false).Clicked() {
					h.shuffle()
				}
				if h.keep != nil {
					label := h.keepLabel
					if *h.keep {
						label = h.keptLabel
					}
					s.button("head-keep", label, *h.keep).Disabled(h.keeping).OnClick(func() {
						h.onKeep(!*h.keep)
					})
				}
				if h.download != nil && s.anyDownloadable(h.download.tracks) {
					s.downloadButton(h.download)
				}
				if h.menu != nil {
					s.roundButton("head-more", "more", locales.CollectionMore(), false, false).Menu(h.menu)
				}
			})
		})
	})
}

func total(tracks []media.Track) time.Duration {
	var d time.Duration
	for _, t := range tracks {
		d += ms(t.DurationMs)
	}
	return d
}

// lengthsKnown reports whether every track has a length, which a total
// needs to be one: a track a shelf listed without its length would leave
// the total short, as "2 tracks · 5 min" for a first track of 4:42
// (#1232).
func lengthsKnown(tracks []media.Track) bool {
	return !slices.ContainsFunc(tracks, func(t media.Track) bool { return t.DurationMs <= 0 })
}

// shuffled plays tracks shuffled, from one at random of those the user
// doesn't dislike.
func (s *shell) shuffled(tracks []media.Track) { s.p.PlayAll(tracks, true) }

// pageLoading and pageProblem stand for a page whose data hasn't come.
func (s *shell) pageLoading(title string) {
	s.pageScroll(func() {
		s.pageHeader(title, nil, nil)
		s.loading()
	})
}

func (s *shell) pageProblem(title string, err error, key string) {
	s.pageScroll(func() {
		s.pageHeader(title, nil, nil)
		s.problem(err, func() { s.forget(key) })
	})
}

// signedIn reports whether the user is signed in to a service.
func (s *shell) signedIn(source media.Source) bool {
	st := s.accounts()
	switch source {
	case media.SourceSpotify:
		return st.Spotify.SignedIn
	case media.SourceYouTube:
		return st.YouTube.SignedIn
	}
	return false
}

// edit changes something on its service, then shows the page of key
// again.
func (s *shell) edit(key string, do func(ctx context.Context) error) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := do(ctx)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
			}
			s.forget(key)
		})
	}()
}

// keep saves or follows what the page of key shows, what, on its service:
// kept, the page's own, tells so at once, and goes back if the service
// refuses. Once it did, the library's list, of list, shows it.
func (s *shell) keep(key, list, what, label string, kept *bool, on bool, do func(ctx context.Context) error) {
	*kept = on
	s.keeping[key] = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := do(ctx)
		s.update(func() {
			delete(s.keeping, key)
			if err != nil {
				*kept = !on
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.forget(list)
			if on {
				s.notes = append(s.notes, notice(locales.LibrarySavedNotice(what)))
			} else {
				s.notes = append(s.notes, notice(locales.LibraryUnsavedNotice(what)))
			}
		})
	}()
}

func (s *shell) albumPage(page string) {
	// An album with versions shows the one chosen (versions.go).
	id, waiting := s.versionShown(page)
	if waiting {
		s.pageLoading(locales.CollectionKindAlbum())
		return
	}
	key := "album:" + id
	res := fetch(s, key, func(ctx context.Context) (media.Album, error) { return s.svc.Catalog.Album(ctx, id) })
	switch {
	case !res.done:
		s.pageLoading(locales.CollectionKindAlbum())
		return
	case res.err != nil:
		s.pageProblem(locales.CollectionKindAlbum(), res.err, key)
		return
	}
	a := res.value
	s.pageScroll(func() {
		s.pageHeader(a.Title, nil, nil)
		kind := string(a.Kind)
		if kind == "" {
			kind = locales.CollectionKindAlbum()
		}
		n := a.TrackCount
		if n == 0 {
			n = len(a.Tracks)
		}
		facts := []fact{{text: kind}, {text: a.Year}, {artists: a.Artists}, {text: locales.LibraryTrackCount(n)}}
		if len(a.Tracks) > 0 && lengthsKnown(a.Tracks) {
			facts = append(facts, fact{text: longDuration(total(a.Tracks))})
		}
		d := albumDownload(a)
		h := headProps{title: a.Title, art: a.Artwork, source: a.Source, facts: facts,
			play:     func() { s.p.PlayAllAs(a.Title, a.Tracks, false) },
			shuffle:  func() { s.shuffled(a.Tracks) },
			download: d,
			menu:     s.withDownload(s.withShare(s.collectionMenu(a.Title, a.Tracks, a.URL, a.Source, ""), albumShare(a)), d),
		}
		// A saved album pins to the top of the library, and the sidebar.
		if res.value.Saved || s.pinned(a.ID) {
			h.menu = s.withPin(h.menu, albumMark(a))
		}
		// It takes tags too, as an album on this computer does
		// (librarytags.go).
		if ids := s.albumIDs(a); res.value.Saved || a.Source == media.SourceFile || len(s.tagsOn(ids)) > 0 {
			h.menu = s.withTags(h.menu, albumMark(a), ids)
		}
		if s.signedIn(a.Source) {
			h.keep, h.keepLabel, h.keptLabel, h.keeping = &res.value.Saved, locales.LibrarySave(), locales.LibrarySaved(), s.keeping[key]
			h.onKeep = func(on bool) {
				s.keep(key, string(a.Source)+":albums", a.Title, "saved", &res.value.Saved, on, func(ctx context.Context) error {
					return s.svc.Collection.SetSaved(ctx, "album", a.ID, a.PlaylistID, on)
				})
			}
		}
		s.collectionHead(h)
		s.versionSwitch(page, id)
		s.trackList("album", a.Tracks, trackListOptions{})
	})
}

func (s *shell) playlistPage(id string) {
	key := "playlist:" + id
	res := fetch(s, key, s.bringingBack(key, id, func(ctx context.Context) (media.Playlist, error) { return s.svc.Catalog.PlaylistStart(ctx, id) }))
	switch {
	case !res.done:
		s.pageLoading(locales.CollectionKindPlaylist())
		return
	case hiddenTracks(res.err, res.value):
		s.hiddenTracksPage(key, res)
		return
	case res.err != nil:
		s.pageProblem(locales.CollectionKindPlaylist(), res.err, key)
		return
	}
	p := res.value
	// The first page shows at once, and the rest as they come. What takes
	// the whole playlist waits for it: Play and Shuffle, and the menu's and
	// the download's, which aren't offered until then.
	r := s.readOn(key, res)
	tracks, whole := r.p.Tracks, p
	// Those of others leave out what the settings hide (explicit.go).
	tracks = s.shownPlaylist(key, p, tracks)
	whole.Tracks = tracks
	if r.reading {
		whole.Tracks = nil
	}
	local := p.Source == media.SourceLocal
	s.pageScroll(func() {
		s.pageHeader(p.Title, nil, nil)
		owner := p.Owner
		if local {
			owner = locales.CollectionYourMix()
		}
		n := r.p.TrackCount
		if n == 0 {
			n = len(tracks)
		}
		facts := texts(owner, collaborativeFact(p), s.mixLinkFact(p), locales.LibraryTrackCount(n))
		if !r.reading && r.err == nil && r.length > 0 {
			facts = append(facts, fact{text: longDuration(r.length)})
		}
		menu := s.withShare(s.collectionMenu(p.Title, whole.Tracks, p.URL, p.Source, p.ID), s.mixShare(p, whole.Tracks))
		// A mix, and a playlist of the user's library, pins to the top of
		// the library, and the sidebar.
		if local || p.Saved || p.Editable || p.Collaborative || s.pinned(p.ID) {
			menu = s.withPin(menu, playlistMark(p))
		}
		// It goes in a folder of the sidebar too (railfolders.go), and
		// takes tags (librarytags.go).
		if local || p.Saved || p.Editable || p.Collaborative || s.svc.Collection.FolderOf(p.ID) != "" {
			menu = s.withFolders(menu, playlistMark(p))
		}
		if local || p.Saved || p.Editable || p.Collaborative || len(s.svc.Collection.TagsOf(p.ID)) > 0 {
			menu = s.withTags(menu, playlistMark(p), []string{p.ID})
		}
		menu = s.withMixSync(menu, p, whole.Tracks)
		if local {
			base := menu
			menu = func(m *ui.Menu) {
				base(m)
				m.Separator()
				// TODO(mygo 1.0): this handler changes s.renaming, s.renameTo, s.renameID, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				m.Item(locales.LibraryRenameItem()).OnClick(func() {
					s.renaming, s.renameTo, s.renameID = true, p.Title, p.ID
				})
				s.changeCoverItem(m, p)
				// TODO(mygo 1.0): this handler changes s.deleting, s.deleteID, s.deleteTitle, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				m.Item(locales.LibraryDeleteItem()).OnClick(func() {
					s.deleting, s.deleteID, s.deleteTitle = true, p.ID, p.Title
				})
			}
		}
		// The download goes before the delete, which ends the menu.
		d := playlistDownload(whole)
		menu = s.withDownload(menu, d)
		menu = s.withCollab(menu, &res.value)
		menu = s.withEditItems(menu, p)
		if p.Deletable && p.Source == media.SourceYouTube {
			base := menu
			menu = func(m *ui.Menu) {
				base(m)
				s.deleteYouTubeItem(m, p)
			}
		}
		h := headProps{title: p.Title, art: p.Artwork, source: p.Source, facts: facts, description: p.Description, download: d, menu: menu}
		h.moving = local
		if len(tracks) > 0 {
			h.play = func() { s.whenRead(r, "plays", func(t []media.Track) { s.p.PlayAllAs(p.Title, t, false) }) }
			h.shuffle = func() { s.whenRead(r, "shuffles", s.shuffled) }
		}
		if !local && !p.Editable && s.signedIn(p.Source) {
			h.keep, h.keepLabel, h.keptLabel, h.keeping = &res.value.Saved, locales.LibrarySave(), locales.LibrarySaved(), s.keeping[key]
			h.onKeep = func(on bool) {
				s.keep(key, string(p.Source)+":playlists", p.Title, "saved", &res.value.Saved, on, func(ctx context.Context) error {
					return s.svc.Collection.SetSaved(ctx, "playlist", p.ID, "", on)
				})
			}
		}
		s.collectionHead(h)
		noun := locales.CollectionKindPlaylist()
		if local {
			noun = locales.CollectionKindMix()
		}
		s.readLine(r, noun)
		s.gapLine(r, tracks, noun)
		view := s.trackTools(key, noun, tracks)
		empty := locales.CollectionPlaylistEmpty()
		switch {
		case s.searching(key) != "" && local:
			empty = locales.CollectionMixNoMatch(s.searching(key))
		case s.searching(key) != "":
			empty = locales.CollectionPlaylistNoMatch(s.searching(key))
		case local:
			empty = locales.CollectionMixEmpty()
		}
		o := trackListOptions{art: true, album: true, empty: empty}
		switch {
		case local:
			o.menu = func(m *ui.Menu, i int, t media.Track) {
				m.Separator()
				// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				m.Item(locales.CollectionRemoveFromMix()).OnClick(func() {
					// The list shown may be sorted or searched: the mix's own
					// place of the track is what goes.
					if err := s.svc.Collection.RemoveFromPlaylist(p.ID, view.indices[i]); err != nil {
						s.notes = append(s.notes, noticeOf(err))
					}
					s.forget(key)
				})
			}
		case p.Source == media.SourceYouTube && p.Editable && s.signedIn(media.SourceYouTube):
			o.menu = func(m *ui.Menu, i int, t media.Track) {
				// A collaborator takes out the tracks they added alone.
				if p.Collaborative && !p.Mine && !t.Removable {
					return
				}
				m.Separator()
				m.Item(locales.CollectionRemoveFromPlaylist()).OnClick(func() {
					s.edit(key, func(ctx context.Context) error {
						if err := s.svc.Collection.RemoveFromYouTubePlaylist(ctx, p.ID, t); err != nil {
							return err
						}
						s.update(func() { s.notes = append(s.notes, notice(locales.CollectionRemovedFrom(t.Title, p.Title))) })
						return nil
					})
				})
			}
		}
		o.move = s.playlistMove(key, r, p)
		// A playlist whose first page was empty may have more: the line
		// above says they load.
		if len(tracks) > 0 || !r.reading {
			s.trackList("playlist", view.tracks, o)
		}
		s.playlistSuggestions(key, p)
	})
	s.mixDialogs(key)
}

// mixDialogs rename and delete mixes.
func (s *shell) mixDialogs(key string) {
	var in ui.Element
	s.dialog(&s.renaming, dialogOptions{key: "rename", title: locales.CollectionRenameMix()}, func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep s.renameTo in a *ui.Signal and pass it
		in = keyboard(ui.TextInput(&s.renameTo).Key("rename"), fieldName).AutoFocus().Label(locales.RailName()).Style(style.Width(360))
	}, func() {
		// TODO(mygo 1.0): this handler changes s.renaming, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("rename-cancel", locales.LibraryCancel(), false).OnClick(func() {
			s.renaming = false
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		if s.dialogButton("rename-ok", locales.LibraryRename(), true).Clicked() || in.Submitted() {
			if t := strings.TrimSpace(s.renameTo); t != "" {
				if err := s.svc.Collection.UpdatePlaylist(s.renameID, t, ""); err != nil {
					s.notes = append(s.notes, noticeOf(err))
				}
				s.forget(key)
			}
			s.renaming = false
		}
	})
	if chosen, also := s.confirmMixDelete(); chosen {
		if err := s.svc.Collection.DeletePlaylist(s.deleteID); err != nil {
			s.notes = append(s.notes, noticeOf(err))
		} else {
			s.notes = append(s.notes, player.Notice{Message: locales.LibraryDeleted(s.deleteTitle)})
			also()
			s.navigate("/library/mixes")
		}
	}
}

// deleteOnYouTube and unsaveOnYouTube delete a playlist of the user's on
// YouTube Music and take one they saved out of their library; tests
// answer for YouTube.
var (
	deleteOnYouTube = func(s *shell, ctx context.Context, id string) error {
		return s.svc.Collection.DeleteYouTubePlaylist(ctx, id)
	}
	unsaveOnYouTube = func(s *shell, ctx context.Context, id string) error {
		return s.svc.Collection.SetSaved(ctx, "playlist", id, "", false)
	}
)

// deleteYouTubeItem ends a menu of a playlist the user made on YouTube
// Music, which YouTube offers to delete, with the item that does, when
// they're signed in. It's greyed out while the delete runs.
func (s *shell) deleteYouTubeItem(m *ui.Menu, p media.Playlist) {
	if !p.Deletable || p.Source != media.SourceYouTube || !s.signedIn(media.SourceYouTube) {
		return
	}
	m.Separator()
	m.Item(locales.CollectionDeleteYouTube()).Disabled(s.keeping["delete:"+p.ID]).OnClick(func() {
		s.deleteYouTubePlaylist(p)
	})
}

// youtubeLibraryItems end the menu of a playlist's tile in the library of
// YouTube Music: deleting it, for one the user made, or taking it out of
// the library, for one they saved.
func (s *shell) youtubeLibraryItems(m *ui.Menu, p media.Playlist) {
	switch {
	case p.Deletable:
		s.deleteYouTubeItem(m, p)
	case p.Saved && p.Source == media.SourceYouTube && s.signedIn(media.SourceYouTube):
		m.Separator()
		m.Item(locales.LibraryRemoveFromLibrary()).Disabled(s.keeping["remove:"+p.ID]).OnClick(func() {
			s.removeYouTubePlaylist(p)
		})
	}
}

// deleteYouTubePlaylist asks, then deletes a playlist the user made on
// YouTube Music. Once YouTube did, the library and the menus that list
// the user's playlists show it gone, and Library › youtube music takes the
// place of its page, if it shows: Back leads to no playlist that's gone.
// Refused, the library reads its playlists again, in case it went from
// another device.
func (s *shell) deleteYouTubePlaylist(p media.Playlist) {
	s.ask(locales.CollectionDeletePlaylist(), locales.CollectionDeleteYouTubeQuestion(p.Title), locales.LibraryDelete(), func() {
		key := "delete:" + p.ID
		s.keeping[key] = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			err := deleteOnYouTube(s, ctx, p.ID)
			s.update(func() {
				delete(s.keeping, key)
				if err != nil {
					s.notes = append(s.notes, player.Notice{Message: locales.CollectionDeleteFailed(p.Title, errorText(err)), Error: true})
					s.refetch("youtube:playlists")
					return
				}
				s.dropPlaylist("youtube:playlists", p.ID)
				s.forget("playlist:" + p.ID)
				s.notes = append(s.notes, notice(locales.CollectionDeletedYouTube(p.Title)))
				if s.router.Path() == playlistPath(p.ID) {
					s.router.Replace("/library/youtube")
				}
			})
		}()
	})
}

// removeYouTubePlaylist takes a playlist the user saved out of their
// library on YouTube Music, without asking: saving it again undoes it.
func (s *shell) removeYouTubePlaylist(p media.Playlist) {
	key := "remove:" + p.ID
	s.keeping[key] = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := unsaveOnYouTube(s, ctx, p.ID)
		s.update(func() {
			delete(s.keeping, key)
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.dropPlaylist("youtube:playlists", p.ID)
			s.forget("playlist:" + p.ID)
			s.notes = append(s.notes, notice(locales.LibraryUnsavedNotice(p.Title)))
		})
	}()
}

// dropPlaylist takes a playlist out of the list fetched for key, where it
// shows, rather than read the list again, which YouTube may answer as it
// was a moment before. A list still on its way is asked for again, once
// it's needed: the answer coming may be older.
func (s *shell) dropPlaylist(key, id string) {
	l, ok := s.loads[key].(*loaded[[]media.Playlist])
	switch {
	case !ok:
	case !l.done:
		s.refetch(key)
	default:
		l.value = slices.DeleteFunc(slices.Clone(l.value), func(p media.Playlist) bool { return p.ID == id })
	}
}

// keepPlaylist puts a playlist the user just made first in the list
// fetched for key, where the library and the track menus show it at once,
// rather than read the list again, which YouTube may answer as it was a
// moment before, as for dropPlaylist. A list still on its way, or one that
// failed, is asked for again; one that came in part takes it too.
func (s *shell) keepPlaylist(key string, p media.Playlist) {
	l, ok := s.loads[key].(*loaded[[]media.Playlist])
	switch {
	case !ok:
	case !l.done, !listCame(l.err):
		s.refetch(key)
	default:
		l.value = slices.Insert(slices.Clone(l.value), 0, p)
	}
}

// collectionMenu is the menu of an album or a playlist: play it, queue
// it, save it as a mix or a playlist, open it on its service or copy its
// link there.
//
// id is the ID of the playlist the menu is of, or "": a service's, which
// the menu copies into a mix, or a mix, which Save as a YouTube Music
// playlist can keep in step with the playlist it makes (mixsync.go).
func (s *shell) collectionMenu(title string, tracks []media.Track, rawURL string, source media.Source, id string) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		if len(tracks) > 0 {
			m.Item(locales.QueuesPlayInNew()).OnClick(func() {
				s.p.PlayAllInNewQueue(title, tracks, false)
			})
			// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			m.Item(locales.LibraryPlayNext()).OnClick(func() {
				s.p.PlayNext(tracks)
				s.notes = append(s.notes, player.Notice{Message: locales.LibraryPlaysNext(title)})
			})
			m.Item(locales.LibraryAddToQueue()).OnClick(func() {
				s.addToQueue(tracks, locales.LibraryAddedToQueue(title), locales.QueueButtonPlaying(title))
			})
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
			if !media.Owned(source) && m.Item(locales.LibraryStartRadio()).Chosen() {
				s.startRadio(tracks[0])
			}
			m.Item(locales.CollectionSaveAsMix()).OnClick(func() {
				s.promptName(locales.RailNewMix(), locales.RailName(), title, locales.RailCreate(), func(name string) {
					p, err := s.svc.Collection.CreatePlaylist(name, "", tracks)
					if err != nil {
						s.notes = append(s.notes, noticeOf(err))
						return
					}
					s.notes = append(s.notes, notice(locales.LibraryCreated(p.Title)))
				})
			})
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
			if s.accounts().YouTube.SignedIn && !media.Owned(source) && m.Item(locales.CollectionSaveAsYouTube()).Chosen() {
				s.promptName(locales.LibraryNewYouTubePlaylist(), locales.RailName(), title, locales.RailCreate(), func(name string) {
					s.createYouTubePlaylist(name, tracks, func(p media.Playlist) { s.navigate(playlistPath(p.ID)) })
				})
				s.offerKeepInStep(media.Playlist{ID: id, Title: title}, tracks, media.Private)
			}
			s.editAlbumOf(m, source, tracks)
			if tracks[0].Album != nil {
				s.albumLoudnessTagsItem(m, source, tracks[0].Album.ID, title)
			}
			s.exportListItem(m, title, tracks)
		}
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if id != "" && source != media.SourceLocal && m.Item(locales.CollectionCopyIntoMix()).Chosen() {
			s.importPlaylist(id)
		}
		if rawURL != "" {
			m.Item(locales.LibraryOpenOn(sourceName(source))).OnClick(func() {
				s.openExternal(rawURL)
			})
			s.copyLinkItem(m, rawURL)
		}
	}
}

// importPlaylist copies a service's playlist into a mix, which tracks of
// any service can join, and opens it.
func (s *shell) importPlaylist(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), wholeWait)
		defer cancel()
		p, err := s.svc.Collection.ImportPlaylist(ctx, id)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.notes = append(s.notes, notice(locales.LibraryCopiedInto(p.Title)))
			s.navigate(playlistPath(p.ID))
		})
	}()
}

func (s *shell) artistPage(id string) {
	key := "artist:" + id
	res := fetch(s, key, func(ctx context.Context) (media.Artist, error) { return s.svc.Catalog.Artist(ctx, id) })
	switch {
	case !res.done:
		s.pageLoading(locales.CollectionKindArtist())
		return
	case res.err != nil:
		s.pageProblem(locales.CollectionKindArtist(), res.err, key)
		return
	}
	a := s.shownArtist(res.value)
	s.pageScroll(func() {
		if s.artistOf != id {
			s.artistOf, s.artistPivot = id, 0
		}
		sections := []string{"songs"}
		for _, p := range []struct {
			name  string
			shows bool
		}{{"albums", len(a.Albums) > 0}, {"singles", len(a.Singles) > 0}, {"related", len(a.Related) > 0}} {
			if p.shows {
				sections = append(sections, p.name)
			}
		}
		pivots := make([]string, len(sections))
		for i, name := range sections {
			pivots[i] = artistPivotLabel(name)
		}
		before := s.artistPivot
		s.pageHeader(a.Name, pivots, &s.artistPivot)
		// A pivot goes to its section, in the frame it is chosen.
		jump := ""
		if s.artistPivot != before {
			jump = sections[s.artistPivot]
		}
		section := func(name string, content func()) {
			if el := ui.Column().Key("artist-" + name).Children(content); name == jump {
				// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
				el.ScrollIntoView()
			}
		}
		h := headProps{title: a.Name, art: a.Artwork, round: true, source: a.Source, facts: texts(a.Subtitle), description: a.Description,
			playLabel: locales.CollectionPlayTopSongs(),
			menu: func(m *ui.Menu) {
				s.followItem(m, a)
				s.blockItem(m, a)
				if s.pinned(a.ID) || s.followsArtist(a) {
					s.pinItem(m, artistMark(a))
				}
				// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
				if len(a.TopTracks) > 0 && !media.Owned(a.Source) && m.Item(locales.LibraryStartRadio()).Chosen() {
					s.startRadio(a.TopTracks[0])
				}
				// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
				if a.URL != "" && m.Item(locales.LibraryOpenOn(sourceName(a.Source))).Chosen() {
					s.openExternal(a.URL)
				}
				s.copyLinkItem(m, a.URL)
			},
		}
		if len(a.TopTracks) > 0 {
			h.play = func() { s.p.PlayAll(a.TopTracks, false) }
		}
		s.artistPlay(&h, a)
		// Signed out of the artist's service, they're followed in MixMusic.
		// An artist of the user's own music, on this computer or their
		// server, has no releases to follow.
		following := s.followsArtist(a)
		if !media.Owned(a.Source) {
			h.keep, h.keepLabel, h.keptLabel, h.keeping = &following, locales.CollectionFollow(), locales.CollectionFollowing(), s.keeping[key]
			h.onKeep = func(on bool) { s.followArtist(a, on) }
		}
		s.collectionHead(h)
		section("songs", func() {
			s.topSongsTitle(a)
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Column().Margin(0, 0, 48).Children(func() {
				s.trackList("top", a.TopTracks, trackListOptions{art: true, album: true, plays: anyPlays(a.TopTracks), empty: locales.CollectionNoArtistSongs()})
			})
		})
		if len(a.Albums) > 0 {
			section("albums", func() {
				s.shelf("albums", locales.LibraryAlbums(), func() { s.albumTiles("album", a.Albums) })
			})
		}
		if len(a.Singles) > 0 {
			section("singles", func() {
				s.shelf("singles", locales.CollectionSinglesShelf(), func() { s.albumTiles("single", a.Singles) })
			})
		}
		if len(a.Related) > 0 {
			section("related", func() { s.relatedArtists(a.Related) })
		}
	})
}

// artistPivotLabel is the label of an artist's pivot, which is named by its section.
func artistPivotLabel(section string) string {
	switch section {
	case "albums":
		return locales.CollectionPivotAlbums()
	case "singles":
		return locales.CollectionPivotSingles()
	case "related":
		return locales.CollectionPivotRelated()
	}
	return locales.CollectionPivotSongs()
}

// relatedArtists are chips of the artists the fans of one also like.
func (s *shell) relatedArtists(related []media.Ref) {
	s.sectionTitle(locales.CollectionFansAlsoLike())
	ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
		for i, r := range related {
			if r.ID == "" {
				continue
			}
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): .Radius(s.lk.round(34)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			chip := s.buttonBase().Style(style.Height(34), style.Padding(0, 14, 0, 14), style.Radius(s.lk.round(34)), style.Cursor(style.CursorPointer)).Label(r.Name)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case s.lk.tonal && chip.Hovered():
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				chip.Background(s.lk.surface3)
			case s.lk.tonal:
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				chip.Background(s.lk.surface2)
			case chip.Hovered():
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				chip.Background(s.lk.hover).Border(2, s.lk.outline)
			default:
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				chip.Border(2, s.lk.outline)
			}
			chip.OnClick(func() {
				s.navigate(artistPath(r.ID))
			})
			chip.Children(func() {
				// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(r.Name).Style(style.FontSize(s.lk.smallSize()), style.SingleLine(true))
			})
		}
	})
}
