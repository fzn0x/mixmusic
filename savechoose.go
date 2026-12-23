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
func (s *shell) choosePlaylistsDialog() {
	ch := s.choosing
	if ch == nil {
		return
	}
	open := true
	s.dialog(&open, dialogOptions{key: "save-choose", title: locales.SaveQueueChooseTitle()}, func() {
		s.filterBox("save-choose-search", locales.LibraryPlaylistsSearchPlaceholder(), locales.LibraryPlaylistsSearchLabel(),
			&ch.query, false, func() { ch.query = "" })
		words := strings.Fields(fold(ch.query))
		s.chooseGroup("mixes", locales.RailYourMixes(), s.svc.Collection.Playlists(), true, words)
		if s.signedIn(media.SourceYouTube) {
			own := s.youtubePlaylists()
			s.chooseGroup("youtube", sourceName(media.SourceYouTube), own.shown(), !own.waiting(), words)
		}
		if s.signedIn(media.SourceSpotify) {
			own := s.spotifyPlaylists()
			s.chooseGroup("spotify", sourceName(media.SourceSpotify), own.value, own.done, words)
		}
	}, func() {
		// TODO(mygo 1.0): this handler changes s.choosing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("save-choose-cancel", locales.ShortcutsCancel(), false).OnClick(func() {
			s.choosing = nil
		})
		some := len(ch.order) > 0
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if s.dialogButton("save-choose-save", locales.LibrarySave(), true).Disabled(!some).Clicked() && some {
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
func (s *shell) chooseGroup(key, title string, lists []media.Playlist, came bool, words []string) {
	k := &s.lk
	ch := s.choosing
	ui.Column().Key("save-choose-" + key).Style(style.Gap(8)).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(title)).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight())), style.TextColor(k.muted))
		if !came {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.ExploreLoadingPlaylists()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
			return
		}
		for _, p := range lists {
			if !p.Editable && p.Source != media.SourceLocal || !allIn(words, fold(p.Title)) {
				continue
			}
			on := ch.ticked[p.ID]
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if s.pointerKeys(ui.Checkbox(&on, playlistLabel(p)).Key("save-choose-" + p.ID)).Changed() {
				ch.tick(p, on)
			}
		}
	})
}
