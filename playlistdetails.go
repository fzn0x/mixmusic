package main

// Renaming, describing and deleting the playlists of the user's on their
// services (#920). Rename… and Edit details…, in the More menu of a
// playlist of the user's on YouTube Music or Spotify, on its page and on
// its tile in the library, change its name and its description there;
// Delete from Spotify… unfollows a playlist of theirs on Spotify, as
// Spotify's apps do, once they agree. The page, the library's list, the
// pins, folders and tags follow a new name at once; a service that
// refuses tells why in a toast.

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/locales"
)

// The changes of playlists on their services that this asks for; tests
// answer for the services.
var (
	editDetailsOn = func(s *shell, ctx context.Context, id string, title, description *string) error {
		return s.svc.Collection.EditPlaylistDetails(ctx, id, title, description)
	}
	deleteOnSpotify = func(s *shell, ctx context.Context, id string) error {
		return s.svc.Collection.DeleteSpotifyPlaylist(ctx, id)
	}
)

// detailsEdit is the dialog that renames a playlist, and with details set
// also describes it.
type detailsEdit struct {
	open, details bool
	p             media.Playlist
	name, about   string
}

// editKey is the key of s.keeping that is set while a service changes the
// name or the description of the playlist id.
func editKey(id string) string { return "edit:" + id }

// editable reports whether p is a playlist of the user's on a service
// whose name and description MixMusic changes, with the user signed in.
func (s *shell) editable(p media.Playlist) bool {
	return p.Mine && (p.Source == media.SourceYouTube || p.Source == media.SourceSpotify) && s.signedIn(p.Source)
}

// editItems add Rename… and Edit details… to the menu of a playlist, when
// it's one of the user's on a service. They're greyed out while a change
// of it runs.
func (s *shell) editItems(m *ui.Menu, p media.Playlist) {
	if !s.editable(p) {
		return
	}
	m.Separator()
	busy := s.keeping[editKey(p.ID)]
	// TODO(mygo 1.0): this handler changes s.details, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	m.Item(locales.EditPlaylistRenameItem()).Disabled(busy).OnClick(func() {
		s.details = detailsEdit{open: true, p: p, name: p.Title}
	})
	m.Item(locales.EditPlaylistDetailsItem()).Disabled(busy).OnClick(func() {
		s.details = detailsEdit{open: true, details: true, p: p, name: p.Title, about: p.Description}
	})
}

// deleteSpotifyItem ends the menu of a playlist of the user's on Spotify
// with the item that deletes it. It's greyed out while the delete runs.
func (s *shell) deleteSpotifyItem(m *ui.Menu, p media.Playlist) {
	if !p.Mine || p.Source != media.SourceSpotify || !s.signedIn(media.SourceSpotify) {
		return
	}
	m.Separator()
	m.Item(locales.EditPlaylistDeleteSpotify()).Disabled(s.keeping["delete:"+p.ID]).OnClick(func() {
		s.deleteSpotifyPlaylist(p)
	})
}

// withEditItems is menu, the More menu of the page of p, with the items
// that rename and describe it, and delete it on Spotify, last.
func (s *shell) withEditItems(menu func(m *ui.Menu), p media.Playlist) func(m *ui.Menu) {
	if !s.editable(p) {
		return menu
	}
	return func(m *ui.Menu) {
		menu(m)
		s.editItems(m, p)
		s.deleteSpotifyItem(m, p)
	}
}

// detailsDialog shows the dialog that renames or describes a playlist,
// while it's open.
func (s *shell) detailsDialog() {
	e := &s.details
	title := locales.EditPlaylistRenameTitle()
	if e.details {
		title = locales.EditPlaylistDetailsTitle()
	}
	var in ui.Element
	s.dialog(&e.open, dialogOptions{key: "edit-details", title: title}, func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep e.name in a *ui.Signal and pass it
		in = keyboard(ui.TextInput(&e.name).Key("edit-name"), fieldName).AutoFocus().Label(locales.RailName()).Style(style.Width(360))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if e.details {
			// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep e.about in a *ui.Signal and pass it
			about := keyboard(ui.TextArea(&e.about).Key("edit-about"), fieldName).Style(style.Height(120), style.Width(360)).Label(locales.EditPlaylistDescription())
			// Spotify holds 300 characters of it, and stops the field there.
			if e.p.Source == media.SourceSpotify {
				about.MaxLength(spotify.MaxDescription)
			}
		}
	}, func() {
		// TODO(mygo 1.0): this handler changes e.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("edit-cancel", locales.LibraryCancel(), false).OnClick(func() {
			e.open = false
		})
		ok := locales.LibraryRename()
		if e.details {
			ok = locales.LibrarySave()
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		if s.dialogButton("edit-ok", ok, true).Clicked() || in.Submitted() {
			if strings.TrimSpace(e.name) != "" {
				s.changeDetails(e.p, e.name, e.about, e.details)
				e.open = false
			}
		}
	})
}

// changeDetails gives the playlist p its new name, and its description
// too when details is set, on its service, and then in the pages and
// lists that show it. Only what changed goes to the service.
func (s *shell) changeDetails(p media.Playlist, name, about string, details bool) {
	name, about = strings.TrimSpace(name), strings.TrimSpace(about)
	if p.Source == media.SourceSpotify && utf8.RuneCountInString(about) > spotify.MaxDescription {
		about = strings.TrimSpace(string([]rune(about)[:spotify.MaxDescription]))
	}
	var newName, newAbout *string
	if name != p.Title {
		newName = &name
	}
	if details && about != p.Description {
		newAbout = &about
	}
	if newName == nil && newAbout == nil {
		return
	}
	key := editKey(p.ID)
	s.keeping[key] = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := editDetailsOn(s, ctx, p.ID, newName, newAbout)
		s.update(func() {
			delete(s.keeping, key)
			if err != nil {
				s.notes = append(s.notes, player.Notice{Message: locales.EditPlaylistFailed(p.Title, errorText(err)), Error: true})
				return
			}
			s.retitle(p, newName, newAbout)
			s.notes = append(s.notes, notice(locales.EditPlaylistSaved(name)))
		})
	}()
}

// retitle shows the name and the description a service took for p, where
// the page and the library's list of its service hold the playlist, rather
// than read them again, which YouTube may answer as they were a moment
// before.
func (s *shell) retitle(p media.Playlist, name, about *string) {
	set := func(q *media.Playlist) {
		if name != nil {
			q.Title = *name
		}
		if about != nil {
			q.Description = *about
		}
	}
	if l, ok := s.loads["playlist:"+p.ID].(*loaded[media.Playlist]); ok && l.done {
		set(&l.value)
	}
	if l, ok := s.loads[string(p.Source)+":playlists"].(*loaded[[]media.Playlist]); ok && l.done {
		l.value = slices.Clone(l.value)
		for i := range l.value {
			if l.value[i].ID == p.ID {
				set(&l.value[i])
			}
		}
	}
}

// deleteSpotifyPlaylist asks, then deletes a playlist the user made on
// Spotify. Once Spotify did, the library shows it gone, and Library ›
// Spotify takes the place of its page, if it shows. Refused, the library
// reads its playlists again, in case it went from another device.
func (s *shell) deleteSpotifyPlaylist(p media.Playlist) {
	s.ask(locales.CollectionDeletePlaylist(), locales.EditPlaylistDeleteSpotifyQuestion(p.Title), locales.LibraryDelete(), func() {
		key := "delete:" + p.ID
		s.keeping[key] = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			err := deleteOnSpotify(s, ctx, p.ID)
			s.update(func() {
				delete(s.keeping, key)
				if err != nil {
					s.notes = append(s.notes, player.Notice{Message: locales.CollectionDeleteFailed(p.Title, errorText(err)), Error: true})
					s.refetch("spotify:playlists")
					return
				}
				s.dropPlaylist("spotify:playlists", p.ID)
				s.forget("playlist:" + p.ID)
				s.notes = append(s.notes, notice(locales.EditPlaylistDeletedSpotify(p.Title)))
				if s.router.Path() == playlistPath(p.ID) {
					s.router.Replace("/library/spotify")
				}
			})
		}()
	})
}
