package main

import (
	"cmp"
	"context"
	"errors"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/locales"
)

// hiddenTracks reports whether err is Spotify's refusal to show apps the
// tracks of p, a playlist of others, which it told the rest of, or to show
// apps anything of p, one of its own (#530).
func hiddenTracks(err error, p media.Playlist) bool {
	return errors.Is(err, spotify.ErrPlaylistUnavailable) && p.Title != "" || errors.Is(err, spotify.ErrPlaylistNotShown)
}

// tracksHidden reports whether p is a Spotify playlist of others, as the
// user's library lists those they follow, which Spotify shows apps no
// track of: its tile neither plays nor downloads it, and Home doesn't
// offer it as a shelf (#530).
func tracksHidden(p media.Playlist) bool {
	return p.Source == media.SourceSpotify && !p.Editable
}

func (s *shell) tracksHidden(p media.Playlist) bool {
	return !s.accounts().Spotify.WebSession && tracksHidden(p)
}

// hiddenTracksPage is the page of a Spotify playlist whose tracks Spotify
// shows apps none of: what it tells of the playlist, or for one of its
// own, which it tells nothing of, what the user's library does, with a way
// to open it on Spotify and to save it, rather than an error, and to copy
// it into a mix through a plugin that reads it (#654).
func (s *shell) hiddenTracksPage(key string, res *loaded[media.Playlist]) {
	p := res.value
	why := locales.HiddenWhyOthers()
	if errors.Is(res.err, spotify.ErrPlaylistNotShown) {
		why = locales.HiddenWhyOwn()
		if l, ok := s.loads["spotify:playlists"].(*loaded[[]media.Playlist]); ok {
			for _, known := range l.value {
				if known.ID == p.ID {
					p.Title, p.Owner, p.Artwork, p.Description = known.Title, known.Owner, known.Artwork, known.Description
				}
			}
		}
	}
	// The plugins that read playlists are asked of it with the name its
	// service or the library told, if any.
	q := app.PlaylistQueryOf(p)
	if p.Title == "" {
		p.Title = locales.HiddenSpotifyPlaylist()
	}
	s.pageScroll(func() {
		s.pageHeader(p.Title, nil, nil)
		facts := texts(p.Owner, collaborativeFact(p))
		if p.TrackCount > 0 {
			facts = append(facts, fact{text: locales.LibraryTrackCount(p.TrackCount)})
		}
		menu := s.collectionMenu(p.Title, nil, p.URL, p.Source, "")
		h := headProps{title: p.Title, art: p.Artwork, source: p.Source, facts: facts, description: p.Description,
			menu: func(m *ui.Menu) {
				// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
				if s.copying == "" && len(s.importsOf().PlaylistPlugins()) > 0 && m.Item(locales.CollectionCopyIntoMix()).Chosen() {
					s.copyPlaylist(q)
				}
				menu(m)
			}}
		if p.URL != "" {
			h.playLabel = locales.HiddenOpenOn(sourceName(p.Source))
			h.play = func() { s.openExternal(p.URL) }
		}
		if s.signedIn(p.Source) {
			h.keep, h.keepLabel, h.keptLabel, h.keeping = &res.value.Saved, "save", "saved", s.keeping[key]
			h.onKeep = func(on bool) {
				s.keep(key, string(p.Source)+":playlists", p.Title, "saved", &res.value.Saved, on, func(ctx context.Context) error {
					return s.svc.Collection.SetSaved(ctx, "playlist", p.ID, "", on)
				})
			}
		}
		s.collectionHead(h)
		s.emptyLine(why)
		s.copyOffer(q)
	})
}

// copyOffer offers to copy the playlist q names, of Spotify's, whose
// tracks Spotify shows apps none of, into a mix, naming the plugins that
// read it, and what they get; without one, it says a plugin is needed,
// with a way to the plugins of the marketplace.
func (s *shell) copyOffer(q app.PlaylistQuery) {
	k := &s.lk
	plugins := s.importsOf().PlaylistPlugins()
	ui.Column().Style(style.Gap(8)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(plugins) == 0 {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.PlaylistCopyNeedsPlugin()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.MaxWidth(720))
			if s.link("copy-get-plugins", locales.PluginSettingsGetPlugins()) {
				s.navigate("/marketplace/plugins")
			}
			return
		}
		label := locales.CollectionCopyIntoMix()
		if s.copying == q.ID {
			label = locales.PlaylistCopyReading()
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if s.button("copy-into-mix", label, false).Disabled(s.copying != "").Clicked() && s.copying == "" {
			s.copyPlaylist(q)
		}
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.PlaylistCopyBy(strings.Join(plugins, ", "))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(720))
	})
}

// copyPlaylist copies the playlist q names, someone else's on Spotify,
// into a mix, after asking when an import is under way, which it
// replaces: the plugins that read playlists read it, beside the main
// thread, and its songs come in as an import, whose page opens for the
// user to review them. While one is read, no other is.
func (s *shell) copyPlaylist(q app.PlaylistQuery) {
	if s.copying != "" {
		return
	}
	s.askNewImport(func() {
		s.copying = q.ID
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), wholeWait)
			defer cancel()
			read, err := s.importsOf().CopyPlaylist(ctx, q)
			s.update(func() {
				s.copying = ""
				if err != nil {
					title := cmp.Or(read.Title, q.Title, locales.HiddenSpotifyPlaylist())
					s.notes = append(s.notes, player.Notice{Message: locales.PlaylistCopyFailed(title, errorText(err)), Error: true})
					return
				}
				s.imports = importView{watching: s.imports.watching}
				s.openImport()
			})
		}()
	})
}
