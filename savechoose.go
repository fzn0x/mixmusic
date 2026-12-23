package main

// Choose playlists… (#640), at the foot of the queue's Save menu and of
// the menu of the entries selected in Up next: a dialog lists the user's
// mixes, and the playlists of YouTube Music and Spotify they may change,
// while they're signed in there, each with a check box, under a box that
// searches them by name. One save fills every one ticked, as each would
// alone (savequeue.go).

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// playlistChoice is the dialog of Choose playlists…: the tracks it saves,
// what its box searches, and the mixes and playlists ticked, by their IDs,
// in the order they were ticked; some is whether any is, which Save follows.
type playlistChoice struct {
	tracks []media.Track
	query  *ui.Signal[string]
	ticked map[string]bool
	order  []media.Playlist
	some   *ui.Signal[bool]
}

// chooseToSave opens the dialog that saves tracks to the mixes and
// playlists the user ticks.
func (s *shell) chooseToSave(tracks []media.Track) {
	s.chooseSubject().Set(&playlistChoice{tracks: tracks, query: ui.NewSignal(""), ticked: map[string]bool{}, some: ui.NewSignal(false)})
}

// tick ticks p, or lets it go.
func (ch *playlistChoice) tick(p media.Playlist, on bool) {
	if ch.ticked[p.ID] == on {
		return
	}
	ch.ticked[p.ID] = on
	defer func() { ch.some.Set(len(ch.order) > 0) }()
	if on {
		ch.order = append(ch.order, p)
		return
	}
	for i, x := range ch.order {
		if x.ID == p.ID {
			ch.order = append(ch.order[:i:i], ch.order[i+1:]...)
			break
		}
	}
}

// choosePlaylistsDialog is the dialog of Choose playlists…, while it's
// open.
func (s *shell) choosePlaylistsDialog() {
	dialogOf(s.chooseSubject(), func(ch *playlistChoice, open *ui.Signal[bool]) {
		s.dialog(open, dialogOptions{key: "save-choose", title: locales.SaveQueueChooseTitle()}, func() {
			s.filterBox("save-choose-search", locales.LibraryPlaylistsSearchPlaceholder(), locales.LibraryPlaylistsSearchLabel(),
				ch.query, false, func() { ch.query.Set("") })
			s.chooseGroup(ch, "mixes", locales.RailYourMixes(), func() ([]media.Playlist, bool) {
				return s.svc.Collection.Playlists(), true
			})
			ui.Show(func() bool { return s.signedIn(media.SourceYouTube) }, func() {
				s.chooseGroup(ch, "youtube", sourceName(media.SourceYouTube), func() ([]media.Playlist, bool) {
					own := s.youtubePlaylists()
					return own.shown(), !own.waiting()
				})
			})
			ui.Show(func() bool { return s.signedIn(media.SourceSpotify) }, func() {
				s.chooseGroup(ch, "spotify", sourceName(media.SourceSpotify), func() ([]media.Playlist, bool) {
					own := s.spotifyPlaylists()
					return own.value, own.done
				})
			})
		}, func() {
			s.dialogButton("save-choose-cancel", locales.ShortcutsCancel(), false).OnClick(func() { s.closeDialog(open) })
			s.dialogButton("save-choose-save", locales.LibrarySave(), true).Disabled(func() bool { return !ch.some.Get() }).OnClick(func() {
				s.closeDialog(open)
				for _, p := range ch.order {
					s.saveTo(saveTarget{playlist: p}, ch.tracks)
				}
			})
		})
	})
}

// chooseGroup is a group of the dialog of ch, titled title: the playlists
// lists gives that the user may change, whose names hold every word the
// box searches, each with its check box; or that they're still loading,
// until lists tells that they came.
func (s *shell) chooseGroup(ch *playlistChoice, key, title string, lists func() (all []media.Playlist, came bool)) {
	k := &s.lk
	ui.Column().Key("save-choose-" + key).Style(style.Gap(8)).Children(func() {
		ui.Text(k.words(title)).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight())), style.TextColor(k.muted))
		ui.Show(func() bool { _, came := lists(); return came }, func() {
			ui.For(func() []media.Playlist {
				all, _ := lists()
				words := strings.Fields(fold(ch.query.Get()))
				var found []media.Playlist
				for _, p := range all {
					if (p.Editable || p.Source == media.SourceLocal) && allIn(words, fold(p.Title)) {
						found = append(found, p)
					}
				}
				return found
			}, func(p media.Playlist) string { return p.ID }, func(p media.Playlist) {
				on := ui.NewSignal(ch.ticked[p.ID])
				s.pointerKeys(ui.Checkbox(on, playlistLabel(p)).Key("save-choose-" + p.ID)).OnChange(func() { ch.tick(p, on.Peek()) })
			})
		}, func() {
			ui.Text(locales.ExploreLoadingPlaylists()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
		})
	})
}
