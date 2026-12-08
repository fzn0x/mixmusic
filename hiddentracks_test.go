package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/playlistio"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/locales"
)

// TestHiddenTracksPage shows a Spotify playlist of others, whose tracks
// Spotify shows apps none of, with what Spotify told of it, Save and a way
// to open it on Spotify, rather than an error to try again (#530).
func TestHiddenTracksPage(t *testing.T) {
	s := newTestShell(t)
	s.loads["accounts"] = signedInTo(false, true)
	p := media.Playlist{ID: "sp:kites", Source: media.SourceSpotify, Title: "Northern Kites radio", Owner: "Bo Fieldfare",
		Description: "Songs for a windy day.", Saved: true, URL: "https://open.spotify.com/playlist/kites"}
	s.loads["playlist:"+p.ID] = &loaded[media.Playlist]{done: true, value: p, err: spotify.ErrPlaylistUnavailable}
	tt := tester(t, s)
	show(s, tt, playlistPath(p.ID))
	until(t, s, tt, "the page of "+p.Title, func() bool { return tt.HasText("open on Spotify") })
	for _, want := range []string{"Spotify · Bo Fieldfare", p.Description, "saved",
		"Spotify shows apps the tracks of the playlists you own or collaborate on only: open this one on Spotify to play it."} {
		if !tt.HasText(want) {
			t.Errorf("the page lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("try again") || tt.HasText(spotify.ErrPlaylistUnavailable.Error()) {
		t.Errorf("the page shows an error: %q", tt.Texts())
	}
	if menu := pageMenu(t, tt); !slices.Contains(menu, "Open on Spotify") {
		t.Errorf("the menu is %q", menu)
	}

	// Another error is still one, with its way to try again.
	s.loads["playlist:"+p.ID] = &loaded[media.Playlist]{done: true, value: p, err: errors.New("spotify: HTTP 500")}
	tt.Frame()
	if !tt.HasText("try again") {
		t.Errorf("another error shows %q", tt.Texts())
	}
}

// TestHiddenTracksTile has the tile of a Spotify playlist of others, as
// the library lists those the user follows, neither play nor download it,
// and Home not offer it as a shelf (#530).
func TestHiddenTracksTile(t *testing.T) {
	s := newTestShell(t)
	s.loads["accounts"] = signedInTo(false, true)
	s.loads["spotify:playlists"] = &loaded[[]media.Playlist]{done: true, value: []media.Playlist{roadList, followedList}}
	s.loads["spotify:albums"] = &loaded[[]media.Album]{done: true}
	s.loads["spotify:artists"] = &loaded[[]media.Artist]{done: true}
	s.loads["spotify:liked"] = &loaded[app.TrackPage]{done: true}
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, "/library/spotify")
	for title, plays := range map[string]bool{roadList.Title: true, followedList.Title: false} {
		if err := tt.RightClick(title); err != nil {
			t.Fatal(err)
		}
		menu := tt.Menu()
		tt.CloseMenu()
		if !slices.Contains(menu, "Open") || slices.Contains(menu, "Play") != plays || slices.Contains(menu, "Download") != plays {
			t.Errorf("the menu of %s holds %q", title, menu)
		}
	}

	tt = homeWindow(t, s, nil)
	click(t, s, tt, "edit home")
	click(t, s, tt, "add a shelf")
	if err := tt.ChooseMenuItem("A Spotify playlist", followedList.Title); err == nil {
		t.Errorf("Home offers %s as a shelf", followedList.Title)
	}
	click(t, s, tt, "add a shelf")
	if err := tt.ChooseMenuItem("A Spotify playlist", "Spotify shows apps the tracks of your own and shared playlists only"); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Errorf("Home doesn't tell why: %v", err)
	}
	click(t, s, tt, "add a shelf")
	if err := tt.ChooseMenuItem("A Spotify playlist", roadList.Title); err != nil {
		t.Errorf("Home doesn't offer %s: %v", roadList.Title, err)
	}
}

// TestNotShownPage shows a playlist of Spotify's own, which Spotify tells
// apps nothing of, by what the user's library tells of it, or by its
// address alone, with a way to open it on Spotify (#530).
func TestNotShownPage(t *testing.T) {
	s := newTestShell(t)
	s.loads["accounts"] = signedInTo(false, true)
	daily := media.Playlist{ID: "sp:daily", Source: media.SourceSpotify, Title: "Daily Mix 1", Owner: "Spotify"}
	s.loads["spotify:playlists"] = &loaded[[]media.Playlist]{done: true, value: []media.Playlist{roadList, daily}}
	for id, title := range map[string]string{daily.ID: "Daily Mix 1", "sp:gone": "Spotify playlist"} {
		p := media.Playlist{ID: id, Source: media.SourceSpotify, URL: "https://open.spotify.com/playlist/" + id[3:]}
		s.loads["playlist:"+id] = &loaded[media.Playlist]{done: true, value: p, err: spotify.ErrPlaylistNotShown}
		tt := tester(t, s)
		show(s, tt, playlistPath(id))
		until(t, s, tt, "the page of "+title, func() bool { return tt.HasText("open on Spotify") })
		for _, want := range []string{strings.ToLower(title), "Spotify shows apps nothing of its own playlists, nor of those deleted or made private: open this one on Spotify to play it."} {
			if !tt.HasText(want) {
				t.Errorf("the page of %s lacks %q: %q", id, want, tt.Texts())
			}
		}
		if tt.HasText("try again") {
			t.Errorf("the page of %s shows an error: %q", id, tt.Texts())
		}
	}
}

// TestWebSessionUnlocksFollowedPlaylists verifies that when signed in with an
// sp_dc web session, third-party Spotify playlists offer Play, Download, and
// Home-shelf pinning just like owned playlists.
func TestWebSessionUnlocksFollowedPlaylists(t *testing.T) {
	s := newTestShell(t)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{
		Spotify: app.SpotifyAccount{SignedIn: true, WebSession: true},
	}}
	s.loads["spotify:playlists"] = &loaded[[]media.Playlist]{done: true, value: []media.Playlist{roadList, followedList}}
	s.loads["spotify:albums"] = &loaded[[]media.Album]{done: true}
	s.loads["spotify:artists"] = &loaded[[]media.Artist]{done: true}
	s.loads["spotify:liked"] = &loaded[app.TrackPage]{done: true}
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, "/library/spotify")
	if err := tt.RightClick(followedList.Title); err != nil {
		t.Fatal(err)
	}
	menu := tt.Menu()
	tt.CloseMenu()
	if !slices.Contains(menu, "Play") || !slices.Contains(menu, "Download") {
		t.Errorf("followed playlist menu with web session = %q, want Play and Download", menu)
	}

	tt = homeWindow(t, s, nil)
	click(t, s, tt, "edit home")
	click(t, s, tt, "add a shelf")
	if err := tt.ChooseMenuItem("A Spotify playlist", followedList.Title); err != nil {
		t.Errorf("Home doesn't offer %s with web session: %v", followedList.Title, err)
	}
}

// TestCopyHiddenPlaylist copies a Spotify playlist of others into a mix
// through a plugin that reads it (#654): without one, its page says a
// plugin is needed, with a way to the marketplace's plugins; with one, it
// names the plugin, and Copy into a mix you can extend, on the page and in
// its menu, has it read the playlist, whose songs open in the import to
// review, or says why it couldn't.
func TestCopyHiddenPlaylist(t *testing.T) {
	s := newTestShell(t)
	s.loads["accounts"] = signedInTo(false, true)
	p := media.Playlist{ID: "sp:0kitesPlaylist00000001", Source: media.SourceSpotify, Title: "Northern Kites radio",
		Owner: "Bo Fieldfare", TrackCount: 3, URL: "https://open.spotify.com/playlist/0kitesPlaylist00000001"}
	s.loads["playlist:"+p.ID] = &loaded[media.Playlist]{done: true, value: p, err: spotify.ErrPlaylistUnavailable}
	tt := tester(t, s)
	show(s, tt, playlistPath(p.ID))
	until(t, s, tt, "the page of "+p.Title, func() bool { return tt.HasText("open on Spotify") })
	if !tt.HasText(locales.PlaylistCopyNeedsPlugin()) || tt.HasText(locales.CollectionCopyIntoMix()) {
		t.Errorf("without a plugin, the page shows %q", tt.Texts())
	}
	if menu := pageMenu(t, tt); slices.Contains(menu, locales.CollectionCopyIntoMix()) {
		t.Errorf("without a plugin, the menu is %q", menu)
	}
	click(t, s, tt, locales.PluginSettingsGetPlugins())
	if got := s.router.Location(); got != "/marketplace/plugins" {
		t.Errorf("get plugins went to %q", got)
	}

	// The plugin tells what it's asked, then reads once released: it
	// fails the first time.
	asked := make(chan app.PlaylistQuery, 2)
	release := make(chan struct{})
	fail := errors.New("its page changed")
	reads := 0
	s.a.AddPlaylistSource(app.PluginPlaylistSource{Plugin: "kites", PluginName: "Kite Reader", ID: "spotify",
		Read: func(ctx context.Context, q app.PlaylistQuery) (app.PluginPlaylist, error) {
			asked <- q
			select {
			case <-release:
			case <-ctx.Done():
				return app.PluginPlaylist{}, ctx.Err()
			}
			if reads++; reads == 1 {
				return app.PluginPlaylist{}, fail
			}
			return app.PluginPlaylist{Total: 3, Songs: []playlistio.Entry{
				{Title: "Tailwind", Artists: []string{"Bo Fieldfare"}, SpotifyID: "0tailwindKite000000001"},
				{Title: "Updraft", Artists: []string{"Bo Fieldfare"}, SpotifyID: "0updraftKite0000000001"},
			}}, nil
		}})
	show(s, tt, playlistPath(p.ID))
	until(t, s, tt, "the offer to copy", func() bool { return tt.HasText(locales.CollectionCopyIntoMix()) })
	if want := locales.PlaylistCopyBy("Kite Reader"); !tt.HasText(want) || tt.HasText(locales.PlaylistCopyNeedsPlugin()) {
		t.Errorf("the page doesn't say %q: %q", want, tt.Texts())
	}
	click(t, s, tt, locales.CollectionCopyIntoMix())
	until(t, s, tt, "the plugin to read", func() bool { return tt.HasText(locales.PlaylistCopyReading()) })
	if q := <-asked; q != app.PlaylistQueryOf(p) {
		t.Errorf("the plugin was asked %+v", q)
	}
	release <- struct{}{}
	want := locales.PlaylistCopyFailed(p.Title, locales.PlaylistCopyPluginFailed("Kite Reader", fail.Error()))
	until(t, s, tt, "the toast", func() bool { return tt.HasText(want) })
	if got := s.router.Path(); got != playlistPath(p.ID) || !tt.HasText(locales.CollectionCopyIntoMix()) {
		t.Errorf("after a failure, the window is at %q, showing %q", got, tt.Texts())
	}

	choosePage(t, s, tt, locales.CollectionCopyIntoMix())
	<-asked
	release <- struct{}{}
	until(t, s, tt, "the import's review", func() bool {
		return s.router.Path() == importPagePath && tt.HasText(locales.PlaylistImportReadOf(2, 3, 1))
	})
	if lists := s.importsOf().Lists(); len(lists) != 1 || lists[0].Name != p.Title || len(lists[0].Rows) != 2 {
		t.Errorf("the import is %+v", lists)
	}
}

// TestCopyLinkedPlaylist offers, signed out of Spotify, to copy the
// playlist of a pasted link into a mix through the plugins that read
// playlists, in place of the toast that asks to sign in (#654).
func TestCopyLinkedPlaylist(t *testing.T) {
	s := newTestShell(t)
	var asked []app.PlaylistQuery
	s.a.AddPlaylistSource(app.PluginPlaylistSource{Plugin: "kites", PluginName: "Kite Reader", ID: "spotify",
		Read: func(_ context.Context, q app.PlaylistQuery) (app.PluginPlaylist, error) {
			asked = append(asked, q)
			return app.PluginPlaylist{Title: "Northern Kites radio", Songs: []playlistio.Entry{
				{Title: "Tailwind", Artists: []string{"Bo Fieldfare"}, SpotifyID: "0tailwindKite000000001"},
			}}, nil
		}})
	tt := tester(t, s)
	link := "https://open.spotify.com/playlist/0kitesPlaylist00000001?si=x"
	pasteInSearch(t, s, tt, link)
	tt.Key(0, ui.KeyEnter)
	waitLink(t, s, link)
	s.followLink()
	if n := len(s.actionToasts); n != 1 {
		t.Fatalf("%d toasts with a button", n)
	}
	toast := s.actionToasts[0]
	if toast.message != locales.TopbarLinkSpotifyCopy("Kite Reader") || toast.action != locales.PlaylistCopyAction() {
		t.Errorf("the toast says %q, its button %q", toast.message, toast.action)
	}
	toast.run()
	until(t, s, tt, "the import", func() bool { return s.router.Path() == importPagePath })
	want := app.PlaylistQuery{ID: "sp:0kitesPlaylist00000001", Source: media.SourceSpotify,
		URL: "https://open.spotify.com/playlist/0kitesPlaylist00000001"}
	if len(asked) != 1 || asked[0] != want {
		t.Errorf("the plugin was asked %+v", asked)
	}
	if lists := s.importsOf().Lists(); len(lists) != 1 || lists[0].Name != "Northern Kites radio" {
		t.Errorf("the import is %+v", lists)
	}
}
