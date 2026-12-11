package main

// The sources of music plugins add (#918) in the windows: a section of
// each in search, as the music server has its own (librarysources.go),
// titled with the source's name and its icon. Their albums, artists and
// playlists open as any service's pages, and their tracks play, queue and
// keep as any track.

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
)

// musicSourceResults are the sections of the plugins' sources of music in
// search, in the order they came.
func (s *shell) musicSourceResults(c *ui.Context, q, pivot string) {
	for _, src := range s.svc.Catalog.MusicSources() {
		s.musicSourceSection(c, src, q, pivot)
	}
}

// musicSourceSection is the section of a plugin's source of music in
// search: its songs, albums, artists and playlists, as it finds them. One
// that fails says why, naming it and its plugin, as a search of the
// services goes on.
func (s *shell) musicSourceSection(c *ui.Context, src app.PluginMusicSource, q, pivot string) {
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
		s.sectionHead(c, src.Name, func() { ui.Icon(c, s.svgOf(src.Icon)).FontSize(20).TextColor(k.muted) })
	}
	if res.err != nil {
		if pivot == "all" || pivot == "songs" {
			title()
			ui.Text(c, errorText(res.err)).FontSize(k.smallSize()).TextColor(k.danger).Margin(0, 0, 48)
		}
		return
	}
	found := s.shownResults(res.value)
	if tracks := found.Tracks; (pivot == "all" || pivot == "songs") && len(tracks) > 0 {
		if pivot == "all" {
			tracks = tracks[:min(len(tracks), 5)]
		}
		title()
		ui.Column(c).Margin(0, 0, 48).Children(func() {
			s.trackList(c, id+"-results", tracks, trackListOptions{art: true, album: true})
		})
	}
	if (pivot == "all" || pivot == "albums") && len(found.Albums) > 0 {
		s.shelf(c, id+"-albums", src.Name, func() {
			for i, a := range found.Albums {
				s.albumTile(c, id+"-album-"+count(i), a)
			}
		})
	}
	if (pivot == "all" || pivot == "artists") && len(found.Artists) > 0 {
		s.shelf(c, id+"-artists", src.Name, func() {
			for i, a := range found.Artists {
				s.artistTile(c, id+"-artist-"+count(i), a)
			}
		})
	}
	if (pivot == "all" || pivot == "playlists") && len(found.Playlists) > 0 {
		s.shelf(c, id+"-playlists", src.Name, func() {
			for i, p := range found.Playlists {
				s.playlistTile(c, id+"-playlist-"+count(i), p)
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
