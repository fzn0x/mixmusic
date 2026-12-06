package main

// Choose playlists… (#640), at the foot of the queue's Save menu and of
// the menu of the entries selected in Up next: a dialog lists the user's
// mixes, and the playlists of YouTube Music and Spotify they may change,
// while they're signed in there, each with a check box, under a box that
// searches them by name. One save fills every one ticked, as each would
// alone (savequeue.go).

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// playlistChoice is the dialog of Choose playlists…: the tracks it saves,
// what its box searches, and the mixes and playlists ticked, by their IDs,
// in the order they were ticked.
type playlistChoice struct {
	tracks []media.Track
	query  string
	ticked map[string]bool
	order  []media.Playlist
}

// chooseToSave opens the dialog that saves tracks to the mixes and
// playlists the user ticks.
func (s *shell) chooseToSave(tracks []media.Track) {
	s.choosing = &playlistChoice{tracks: tracks, ticked: map[string]bool{}}
}

// tick ticks p, or lets it go.
func (ch *playlistChoice) tick(p media.Playlist, on bool) {
	if ch.ticked[p.ID] == on {
		return
	}
	ch.ticked[p.ID] = on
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
func (s *shell) choosePlaylistsDialog(c *ui.Context) {
	ch := s.choosing
	if ch == nil {
		return
	}
	open := true
	s.dialog(c, &open, dialogOptions{key: "save-choose", title: locales.SaveQueueChooseTitle()}, func() {
		s.filterBox(c, "save-choose-search", locales.LibraryPlaylistsSearchPlaceholder(), locales.LibraryPlaylistsSearchLabel(),
			&ch.query, false, func() { ch.query = "" })
		words := strings.Fields(fold(ch.query))
		s.chooseGroup(c, "mixes", locales.RailYourMixes(), s.svc.Collection.Playlists(), true, words)
		if s.signedIn(media.SourceYouTube) {
			own := s.youtubePlaylists()
			s.chooseGroup(c, "youtube", sourceName(media.SourceYouTube), own.shown(), !own.waiting(), words)
		}
		if s.signedIn(media.SourceSpotify) {
			own := s.spotifyPlaylists()
			s.chooseGroup(c, "spotify", sourceName(media.SourceSpotify), own.value, own.done, words)
		}
	}, func() {
		if s.dialogButton(c, "save-choose-cancel", locales.ShortcutsCancel(), false).Clicked() {
			s.choosing = nil
		}
		some := len(ch.order) > 0
		if s.dialogButton(c, "save-choose-save", locales.LibrarySave(), true).Disabled(!some).Clicked() && some {
			s.choosing = nil
			for _, p := range ch.order {
				s.saveTo(saveTarget{playlist: p}, ch.tracks)
			}
		}
	})
	if !open {
		s.choosing = nil
	}
}

// chooseGroup is a group of the dialog, titled title: the playlists of
// lists the user may change, whose names hold every word of words, each
// with its check box; or that they're still loading, until came.
func (s *shell) chooseGroup(c *ui.Context, key, title string, lists []media.Playlist, came bool, words []string) {
	k := &s.lk
	ch := s.choosing
	ui.Column(c.Key("save-choose-" + key)).Gap(8).Children(func() {
		ui.Text(c, k.words(title)).FontSize(k.smallSize()).FontWeight(k.leadWeight()).TextColor(k.muted)
		if !came {
			ui.Text(c, locales.ExploreLoadingPlaylists()).FontSize(k.bodySize()).TextColor(k.muted)
			return
		}
		for _, p := range lists {
			if !p.Editable && p.Source != media.SourceLocal || !allIn(words, fold(p.Title)) {
				continue
			}
			on := ch.ticked[p.ID]
			if s.pointerKeys(ui.Checkbox(c.Key("save-choose-"+p.ID), &on, playlistLabel(p))).Changed() {
				ch.tick(p, on)
			}
		}
	})
}
