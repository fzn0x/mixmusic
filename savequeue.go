package main

// Saving the queue (#640). Save, in Up next's head and in the mini
// player's queue, opens a menu that saves the whole queue in the order it
// plays, the tracks played too: as a new mix, named from today's date, or
// into a mix of the user's; while they're signed in, as a new playlist on
// YouTube Music or Spotify, private, or into one of theirs they may
// change; or, with Choose playlists…, into several at once
// (savechoose.go). The palette's Save the queue as a mix does the first.
// The entries the queue passes over stay out, and a track queued twice
// goes in once. The bar of the entries selected in Up next saves those
// alike (queueselect.go).

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// queueToSave are the tracks of the queue q, whose current entry is at,
// that a save takes: each entry's in the order the queue plays them, but
// those it passes over, as skipped, made with AI or hidden by the
// settings, which the current one isn't; a track queued twice, once.
func queueToSave(q []player.Item, at int) []media.Track {
	out := make([]media.Track, 0, len(q))
	seen := make(map[string]bool, len(q))
	for i, it := range q {
		if it.Skip != "" && i != at || seen[it.Track.ID] {
			continue
		}
		seen[it.Track.ID] = true
		out = append(out, it.Track)
	}
	return out
}

// saveQueueButton is Save, while the queue holds a track: it opens the
// menu that saves the queue.
func (s *shell) saveQueueButton(key string) {
	if len(s.st.Queue) == 0 {
		return
	}
	k := &s.lk
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	save := s.buttonBase().Label(locales.SaveQueueButtonLabel()).Tooltip(locales.SaveQueueButtonLabel()).Style(style.Cursor(style.CursorPointer))
	save.Menu(s.saveQueueMenu)
	save.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(locales.SaveQueueButton())).Style(style.FontSize(k.smallSize()), style.TextColor(k.accent))
	})
}

// saveQueueMenu is the menu of Save: what it takes, then where it goes.
func (s *shell) saveQueueMenu(m *ui.Menu) {
	tracks := queueToSave(s.st.Queue, s.st.Index)
	m.Item(locales.SaveQueueWhole(len(tracks))).Disabled(true)
	m.Separator()
	m.Item(locales.ExploreNewMixItem()).OnClick(func() {
		s.askSaveName(locales.RailNewMix(), saveTarget{create: media.SourceLocal}, tracks)
	})
	for _, p := range s.svc.Collection.Playlists() {
		item := m.Item(p.Title)
		if s.pinned(p.ID) {
			item.Icon(pinMenuIcon())
		}
		if item.Chosen() {
			s.saveTo(saveTarget{playlist: p}, tracks)
		}
	}
	if s.signedIn(media.SourceYouTube) || s.signedIn(media.SourceSpotify) {
		m.Separator()
	}
	s.servicePlaylistMenus(m, tracks)
}

// servicePlaylistMenus are the submenus that save tracks to a playlist of
// YouTube Music and of Spotify, a new one or one of the user's they may
// change, while they're signed in there; then Choose playlists….
func (s *shell) servicePlaylistMenus(m *ui.Menu, tracks []media.Track) {
	if s.signedIn(media.SourceYouTube) {
		m.Submenu(sourceName(media.SourceYouTube), func(m *ui.Menu) {
			m.Item(locales.ExploreNewPlaylist()).OnClick(func() {
				s.askSaveName(locales.ExploreNewYouTubePlaylist(), saveTarget{create: media.SourceYouTube}, tracks)
			})
			s.youtubePlaylistItems(m, func(p media.Playlist) { s.saveTo(saveTarget{playlist: p}, tracks) })
		})
	}
	if s.signedIn(media.SourceSpotify) {
		m.Submenu(sourceName(media.SourceSpotify), func(m *ui.Menu) {
			// Spotify's playlists hold its own tracks alone.
			n := 0
			for _, t := range tracks {
				if t.Source == media.SourceSpotify {
					n++
				}
			}
			m.Item(locales.SaveQueueSpotifyOnly(n)).Disabled(true)
			m.Item(locales.ExploreNewPlaylist()).Disabled(n == 0).OnClick(func() {
				s.askSaveName(locales.SaveQueueNewSpotify(), saveTarget{create: media.SourceSpotify}, tracks)
			})
			m.Separator()
			s.spotifyPlaylistItems(m, func(p media.Playlist) { s.saveTo(saveTarget{playlist: p}, tracks) })
		})
	}
	m.Separator()
	m.Item(locales.SaveQueueChoose()).OnClick(func() {
		s.chooseToSave(tracks)
	})
}

// saveQueueAsMix is the palette's Save the queue as a mix: it asks for
// the mix's name, and makes it of the queue.
func (s *shell) saveQueueAsMix() {
	if len(s.st.Queue) == 0 {
		s.notes = append(s.notes, notice(locales.PanelQueueStart()))
		return
	}
	s.askSaveName(locales.RailNewMix(), saveTarget{create: media.SourceLocal}, queueToSave(s.st.Queue, s.st.Index))
}

// saveTarget is where a save of tracks goes: playlist, a mix of the
// user's or a playlist of theirs on a service; or, when create is set, a
// new one named title, a mix for media.SourceLocal, else a playlist of
// that service.
type saveTarget struct {
	playlist media.Playlist
	create   media.Source
	title    string
	// made, when set, runs with a new playlist of a service once it's
	// made, in place of opening its page.
	made func(p media.Playlist)
}

// saveNow is the time a new mix of the queue is named after; tests set
// it.
var saveNow = time.Now

// askSaveName asks, titled title, for the name of a new mix or playlist
// of tracks, the queue's of today to start with, and saves them to it.
func (s *shell) askSaveName(title string, to saveTarget, tracks []media.Track) {
	s.promptName(title, locales.RailName(), locales.SaveQueueMixName(saveNow()), locales.RailCreate(), func(name string) {
		to.title = name
		s.saveTo(to, tracks)
	})
}

// saveTo saves tracks to to, beside the window, and tells what it came
// to: a mix holds every track, but those it holds already, which the
// toast offers to add anyway (toldMixAdd), and a playlist of a service
// what it can hold (saveOnService).
func (s *shell) saveTo(to saveTarget, tracks []media.Track) {
	switch {
	case to.create == media.SourceLocal:
		s.saveNewMix(to.title, tracks)
	case to.create == "" && to.playlist.Source == media.SourceLocal:
		s.addToMix(to.playlist, tracks)
	default:
		s.saveOnService(to, tracks, app.SaveOptions{})
	}
}

// saveNewMix makes a mix named name of tracks, in one write of the
// library, beside the window, and tells so, with Open.
func (s *shell) saveNewMix(name string, tracks []media.Track) {
	go func() {
		p, err := s.svc.Collection.CreatePlaylist(name, "", tracks)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.actionToasts = append(s.actionToasts, actionToast{
				message: locales.SaveQueueCreated(p.Title, len(tracks)),
				action:  locales.PlaylistImportOpen(),
				run:     func() { s.navigate(playlistPath(p.ID)) },
			})
		})
	}()
}

// saveOn saves tracks to the playlist of a service to names, as o says;
// tests answer for the services.
var saveOn = func(s *shell, ctx context.Context, to saveTarget, tracks []media.Track, o app.SaveOptions) (app.Saved, error) {
	col := s.svc.Collection
	switch {
	case to.create == media.SourceYouTube:
		return col.SaveToNewYouTubePlaylist(ctx, to.title, tracks, o)
	case to.create == media.SourceSpotify:
		return col.SaveToNewSpotifyPlaylist(ctx, to.title, tracks, o)
	case to.playlist.Source == media.SourceSpotify:
		return col.SaveToSpotifyPlaylist(ctx, to.playlist.ID, tracks, o)
	}
	return col.SaveToYouTubePlaylist(ctx, to.playlist.ID, tracks, o)
}

// saveWait is how long a save of n tracks to a service waits for it: the
// Spotify tracks of a save to YouTube Music are looked for there first,
// which takes a while for each, so the wait grows with them.
func saveWait(n int) time.Duration { return 2*time.Minute + time.Duration(n)*3*time.Second }

// saves numbers the toasts of the saves to services.
var saves atomic.Int64

// saveOnService saves tracks to the playlist of a service to names, as o
// says, beside the window. Its toast tells how far the looking for the
// Spotify tracks on YouTube Music is, then what the save came to; a new
// playlist opens once made.
func (s *shell) saveOnService(to saveTarget, tracks []media.Track, o app.SaveOptions) {
	id := saveToast()
	o.Finding = s.findingToast(id)
	if (to.create == media.SourceYouTube || to.create == "" && to.playlist.Source == media.SourceYouTube) && findsOnYouTube(tracks) {
		s.keyedToasts = append(s.keyedToasts, ui.Toast{ID: id, Title: locales.ExploreFinding(), Timeout: -1})
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), saveWait(len(tracks)))
		defer cancel()
		saved, err := saveOn(s, ctx, to, tracks, o)
		s.update(func() { s.toldSave(id, to, saved, err) })
	}()
}

// findsOnYouTube reports whether a save of tracks to YouTube Music looks
// for some of them there first: those of Spotify, which take a while
// each. Its toast says so from the start, before it can count them.
func findsOnYouTube(tracks []media.Track) bool {
	return slices.ContainsFunc(tracks, func(t media.Track) bool { return t.Source == media.SourceSpotify })
}

// saveToast is the ID of the toast of a new save.
func saveToast() string { return "save-" + count(int(saves.Add(1))) }

// findingToast is what tells, in the toast of id, how far a save to
// YouTube Music is in looking for its Spotify tracks there: SaveOptions'
// Finding, which a long save needs, as 1,000 tracks take minutes.
func (s *shell) findingToast(id string) func(done, of int) {
	return func(done, of int) {
		s.update(func() {
			s.keyedToasts = append(s.keyedToasts, ui.Toast{ID: id, Title: locales.SaveQueueFinding(done, of), Timeout: -1})
		})
	}
}

// toldSave tells, in the toast of id, what a save to to came to: how many
// tracks went in, and why the others didn't; those the playlist held
// already, with Add anyway. A new playlist joins its service's list, and
// opens.
func (s *shell) toldSave(id string, to saveTarget, saved app.Saved, err error) {
	made := to.create != "" && saved.Playlist.ID != ""
	p := to.playlist
	if made {
		p = saved.Playlist
	}
	title := p.Title
	if to.create != "" && !made {
		title = to.title
	}
	toast := ui.Toast{ID: id}
	why := saveReasons(saved, err)
	switch {
	case to.create != "" && !made:
		toast.Title, toast.Type = locales.ExploreCouldntCreate(title, errorText(err)), "error"
	case !made && err != nil && saved.Added == 0 && len(saved.Held) == 0:
		toast.Title, toast.Type = errorText(err), "error"
	case made && saved.Asked == 0:
		// An empty playlist, as Library's New playlist on YouTube Music
		// makes.
		toast.Title = locales.ExploreCreatedOnYouTube(title)
	case made && why == "":
		toast.Title = locales.SaveQueueCreated(title, saved.Added)
	case made:
		toast.Title = locales.SaveQueueCreatedSome(title, saved.Added, saved.Asked, why)
	case why == "":
		toast.Title = locales.AlreadyInAdded(locales.AlreadyInTracks(saved.Added), title)
	case saved.Added == 0 && len(saved.Held) == saved.Asked:
		toast.Title = locales.AlreadyInMessage(title)
	default:
		toast.Title = locales.SaveQueueAddedSome(saved.Added, saved.Asked, title, why)
	}
	if held := saved.Held; len(held) > 0 && p.ID != "" {
		toast.Action = locales.AlreadyInAddAnyway()
		toast.OnAction = func() { s.saveOnService(saveTarget{playlist: p}, held, app.SaveOptions{Anyway: true}) }
	}
	s.keyedToasts = append(s.keyedToasts, toast)
	switch {
	case !made:
		if p.ID != "" {
			s.forget("playlist:" + p.ID)
		}
		return
	case p.Source == media.SourceSpotify:
		s.keepPlaylist("spotify:playlists", p)
	default:
		s.keepPlaylist("youtube:playlists", p)
	}
	if to.made != nil {
		to.made(p)
	} else {
		s.navigate(playlistPath(p.ID))
	}
}

// saveReasons is why tracks of a save stayed out, as its toast tells it,
// "9 not found on YouTube Music, 4 files on this computer", and the error
// that stopped it, if any; or "" when none did.
func saveReasons(saved app.Saved, err error) string {
	var why []string
	if saved.NotFound > 0 {
		why = append(why, locales.SaveQueueWhyNotFound(saved.NotFound))
	}
	if saved.Files > 0 {
		if onPhone {
			why = append(why, locales.SaveQueueWhyFilesDevice(saved.Files))
		} else {
			why = append(why, locales.SaveQueueWhyFiles(saved.Files))
		}
	}
	if saved.Others > 0 {
		why = append(why, locales.SaveQueueWhyOthers(saved.Others))
	}
	if len(saved.Held) > 0 {
		why = append(why, locales.SaveQueueWhyHeld(len(saved.Held)))
	}
	if err != nil {
		why = append(why, errorText(err))
	}
	return strings.Join(why, locales.SaveQueueWhySeparator())
}
