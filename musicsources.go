package main

// The sources of music plugins add (#918) in the windows: a section of
// each in search, as the music server has its own (librarysources.go),
// titled with the source's name and its icon. Their albums, artists and
// playlists open as any service's pages, and their tracks play, queue and
// keep as any track.

import (
	"context"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
)

// musicSourceResults are the sections of the plugins' sources of music in
// search, in the order they came.
func (s *shell) musicSourceResults(q, pivot string) {
	for _, src := range s.svc.Catalog.MusicSources() {
		s.musicSourceSection(src, q, pivot)
	}
}

// musicSourceSection is the section of a plugin's source of music in
// search: its songs, albums, artists and playlists, as it finds them. One
// that fails says why, naming it and its plugin, as a search of the
// services goes on.
func (s *shell) musicSourceSection(src app.PluginMusicSource, q, pivot string) {
	k := &s.lk
	source := src.Source()
	key := "searchplugin:" + string(source) + ":" + q
	res := fetch(s, key, func(ctx context.Context) (media.SearchResults, error) {
		return s.svc.Catalog.SourceSearch(ctx, source, q)
	})
	if !res.done {
		return
	}
	id := "plugin-" + string(source)
	title := func() {
		s.sectionHead(src.Name, func() {
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(s.svgOf(src.Icon)).Style(style.FontSize(20), style.TextColor(k.muted))
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if res.err != nil {
		if pivot == "all" || pivot == "songs" {
			title()
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Text(errorText(res.err)).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger)).Margin(0, 0, 48)
		}
		return
	}
	found := s.shownResults(res.value)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if tracks := found.Tracks; (pivot == "all" || pivot == "songs") && len(tracks) > 0 {
		if pivot == "all" {
			tracks = tracks[:min(len(tracks), 5)]
		}
		title()
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Column().Margin(0, 0, 48).Children(func() {
			s.trackList(id+"-results", tracks, trackListOptions{art: true, album: true})
		})
	}
	if (pivot == "all" || pivot == "albums") && len(found.Albums) > 0 {
		s.shelf(id+"-albums", src.Name, func() {
			for i, a := range found.Albums {
				s.albumTile(id+"-album-"+count(i), a)
			}
		})
	}
	if (pivot == "all" || pivot == "artists") && len(found.Artists) > 0 {
		s.shelf(id+"-artists", src.Name, func() {
			for i, a := range found.Artists {
				s.artistTile(id+"-artist-"+count(i), a)
			}
		})
	}
	if (pivot == "all" || pivot == "playlists") && len(found.Playlists) > 0 {
		s.shelf(id+"-playlists", src.Name, func() {
			for i, p := range found.Playlists {
				s.playlistTile(id+"-playlist-"+count(i), p)
			}
		})
	}
}

// pluginSourceName names a source of music a plugin adds, as the app that
// runs its plugins tells, for sourceName: as its plugin names it, or after
// its plugin while it is off.
func pluginSourceName(source media.Source) string {
	hosts.Lock()
	defer hosts.Unlock()
	for a := range hosts.m {
		if name := a.Services().Catalog.SourceName(source); name != "" {
			return name
		}
	}
	plugin, _, _ := source.Plugin()
	return plugin
}
