package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestHomeSpotifyTilePivotAndDismiss hides the Add Spotify tile on non-Spotify
// pivots (Yours and YouTube Music), lets the user dismiss it directly on Home,
// and remembers the dismissal across restarts.
func TestHomeSpotifyTilePivotAndDismiss(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/")
	if _, ok := tt.Find(locales.HomeAddSpotify()); !ok {
		t.Fatalf("Add Spotify missing on Everything pivot: %q", tt.Texts())
	}

	// Filtering to YouTube Music hides Add Spotify immediately.
	s.homePivot().Set(3)
	redraw(s)
	if _, ok := tt.Find(locales.HomeAddSpotify()); ok {
		t.Error("Add Spotify shown on YouTube Music pivot")
	}

	// Filtering to Yours also hides Add Spotify.
	s.homePivot().Set(1)
	redraw(s)
	if _, ok := tt.Find(locales.HomeAddSpotify()); ok {
		t.Error("Add Spotify shown on Yours pivot")
	}

	// Dismissing on Everything hides it permanently without navigating away.
	s.homePivot().Set(0)
	redraw(s)
	click(t, s, tt, locales.HomeEditHide(locales.HomeAddSpotify()))
	if s.router.Path() != "/" {
		t.Errorf("dismissing Add Spotify navigated to %q", s.router.Path())
	}
	if !s.svc.Preferences.Get().HideSpotifyTile {
		t.Error("HideSpotifyTile was not saved")
	}
	if _, ok := tt.Find(locales.HomeAddSpotify()); ok {
		t.Error("Add Spotify still shown after dismiss")
	}
}

// TestHomeHideTopTiles toggles the top Home shortcut tiles off and back on
// from Edit home using the dedicated Top tiles label (not Jump back in, even
// for a new user whose first tile is Start here), and confirms Reset home
// mentions them in its prompt and restores both tile flags.
func TestHomeHideTopTiles(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/")
	if !tt.HasText(s.lk.words(locales.HomeStartHere())) {
		t.Fatalf("new user first tile is not Start here: %q", tt.Texts())
	}
	if _, ok := tt.Find(locales.RailLikedSongs()); !ok {
		t.Fatalf("top tiles missing initially: %q", tt.Texts())
	}

	click(t, s, tt, locales.HomeEditButton())
	if !tt.HasText(locales.HomeEditTopTiles()) {
		t.Fatalf("Edit home missing Top tiles row: %q", tt.Texts())
	}
	if tt.HasText(locales.HomeJumpBack()) {
		t.Errorf("Edit home names Top tiles row after Jump back in: %q", tt.Texts())
	}
	if _, ok := tt.Find(locales.HomeEditHide(locales.HomeJumpBack())); ok {
		t.Error("Edit home still labels hide button after Jump back in")
	}

	click(t, s, tt, locales.HomeEditHide(locales.HomeEditTopTiles()))
	if !s.svc.Preferences.Get().HideHomeTiles {
		t.Fatal("HideHomeTiles was not saved")
	}
	if !tt.HasText(s.lk.words(locales.HomeEditHidden())) {
		t.Errorf("Hidden heading missing after hiding Top tiles: %q", tt.Texts())
	}
	if _, ok := tt.Find(locales.HomeEditHide(locales.HomeAddSpotify())); ok {
		t.Error("Hide Add Spotify shown while Top tiles are hidden")
	}
	if _, ok := tt.Find(locales.HomeEditShowTitle(locales.HomeAddSpotify())); ok {
		t.Error("Show Add Spotify shown while Top tiles are hidden")
	}
	click(t, s, tt, locales.HomeEditDone())
	if _, ok := tt.Find("tile-liked"); ok || tt.HasText(locales.HomeTrackCount(0)) {
		t.Errorf("top tiles still shown when HideHomeTiles=true: %q", tt.Texts())
	}

	// Show again from Edit home.
	click(t, s, tt, locales.HomeEditButton())
	click(t, s, tt, locales.HomeEditShowTitle(locales.HomeEditTopTiles()))
	if s.svc.Preferences.Get().HideHomeTiles {
		t.Fatal("HideHomeTiles was not cleared")
	}
	click(t, s, tt, locales.HomeEditDone())
	if !tt.HasText(locales.HomeTrackCount(0)) {
		t.Errorf("top tiles did not come back: %q", tt.Texts())
	}

	// Hide both Add Spotify and top tiles, then confirm Reset home describes
	// and clears both.
	click(t, s, tt, locales.HomeEditHide(locales.HomeAddSpotify()))
	click(t, s, tt, locales.HomeEditButton())
	click(t, s, tt, locales.HomeEditHide(locales.HomeEditTopTiles()))
	click(t, s, tt, locales.HomeEditReset())
	if !tt.HasText(locales.HomeEditResetBody()) {
		t.Errorf("Reset home confirmation missing updated body: %q", tt.Texts())
	}
	click(t, s, tt, locales.HomeEditResetButton())
	if s.svc.Preferences.Get().HideHomeTiles || s.svc.Preferences.Get().HideSpotifyTile {
		t.Errorf("Reset home did not clear tile flags: hideTiles=%v hideSpotify=%v",
			s.svc.Preferences.Get().HideHomeTiles, s.svc.Preferences.Get().HideSpotifyTile)
	}
}

// TestHomeEditSpotifyTilePreservesShelves brings back a dismissed Add Spotify
// tile from Edit home (and hides it there too) without resetting a customized
// shelf order, and keeps its hidden state separate when Top tiles are toggled.
func TestHomeEditSpotifyTilePreservesShelves(t *testing.T) {
	s := newTestShell(t)
	arrangeHome(s,
		settings.HomeShelf{Key: "youtube:title:Shelf 1", Title: "Shelf 1"},
		settings.HomeShelf{Key: "youtube:title:Shelf 0", Title: "Shelf 0", Hidden: true})
	wantOrder := []string{"youtube:title:Shelf 1", "-youtube:title:Shelf 0"}
	tt := homeWindow(t, s, shelves(2, 2))

	// Dismiss Add Spotify directly on Home.
	click(t, s, tt, locales.HomeEditHide(locales.HomeAddSpotify()))
	if !s.svc.Preferences.Get().HideSpotifyTile {
		t.Fatal("HideSpotifyTile was not saved")
	}

	// Open Edit home and bring Add Spotify back alone.
	openHomeEdit(t, s, tt, "Shelf 1")
	if _, ok := tt.Find(locales.HomeEditHide(locales.HomeAddSpotify())); ok {
		t.Error("Hide Add Spotify shown while dismissed")
	}
	click(t, s, tt, locales.HomeEditShowTitle(locales.HomeAddSpotify()))
	if s.svc.Preferences.Get().HideSpotifyTile {
		t.Fatal("HideSpotifyTile was not cleared")
	}
	if s.svc.Preferences.Get().HideHomeTiles {
		t.Error("showing Add Spotify changed HideHomeTiles")
	}
	if got := keysOf(homeKept(t, s)); !slices.Equal(got, wantOrder) {
		t.Errorf("showing Add Spotify changed HomeShelves to %q, want %q", got, wantOrder)
	}

	// Hide Add Spotify from Edit home, then hide and restore Top tiles: Add
	// Spotify stays hidden until shown on its own, and shelves stay untouched.
	click(t, s, tt, locales.HomeEditHide(locales.HomeAddSpotify()))
	if !s.svc.Preferences.Get().HideSpotifyTile || s.svc.Preferences.Get().HideHomeTiles {
		t.Fatalf("unexpected flags after hiding Add Spotify in Edit home: hideTiles=%v hideSpotify=%v",
			s.svc.Preferences.Get().HideHomeTiles, s.svc.Preferences.Get().HideSpotifyTile)
	}
	click(t, s, tt, locales.HomeEditHide(locales.HomeEditTopTiles()))
	if _, ok := tt.Find(locales.HomeEditShowTitle(locales.HomeAddSpotify())); ok {
		t.Error("Show Add Spotify shown while Top tiles are hidden")
	}
	click(t, s, tt, locales.HomeEditShowTitle(locales.HomeEditTopTiles()))
	if !s.svc.Preferences.Get().HideSpotifyTile {
		t.Error("showing Top tiles unexpectedly cleared HideSpotifyTile")
	}
	click(t, s, tt, locales.HomeEditShowTitle(locales.HomeAddSpotify()))
	if got := keysOf(homeKept(t, s)); !slices.Equal(got, wantOrder) {
		t.Errorf("toggling tiles changed HomeShelves to %q, want %q", got, wantOrder)
	}

	click(t, s, tt, locales.HomeEditDone())
	if _, ok := tt.Find(locales.HomeAddSpotify()); !ok {
		t.Errorf("Add Spotify did not return to Home: %q", tt.Texts())
	}
	if got, want := homeShelfOrder(tt, "Shelf 0", "Shelf 1"), []string{"Shelf 1"}; !slices.Equal(got, want) {
		t.Errorf("Home shelves became %q, want %q", got, want)
	}
}

// TestHomeEditSpotifyTileEligibility lists the Add Spotify row in Edit home
// only when Spotify is turned on and the user is not signed in.
func TestHomeEditSpotifyTileEligibility(t *testing.T) {
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) {
		st.HideSpotifyTile = true
		st.SpotifyOn = false
	})
	s.save()
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/")

	click(t, s, tt, locales.HomeEditButton())
	if _, ok := tt.Find(locales.HomeEditHide(locales.HomeAddSpotify())); ok {
		t.Error("Hide Add Spotify shown while Spotify is turned off")
	}
	if _, ok := tt.Find(locales.HomeEditShowTitle(locales.HomeAddSpotify())); ok {
		t.Error("Show Add Spotify shown while Spotify is turned off")
	}

	// Turning Spotify on while signed in also omits the row.
	s.setPref(func(st *settings.Settings) { st.SpotifyOn = true })
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{Spotify: app.SpotifyAccount{SignedIn: true}}}
	redraw(s)
	if _, ok := tt.Find(locales.HomeEditHide(locales.HomeAddSpotify())); ok {
		t.Error("Hide Add Spotify shown while signed in to Spotify")
	}
	if _, ok := tt.Find(locales.HomeEditShowTitle(locales.HomeAddSpotify())); ok {
		t.Error("Show Add Spotify shown while signed in to Spotify")
	}
}

// TestPhoneHomeTilesHoldNoGap shows the tiles of a phone's Home as tall as
// what they hold, in each layout, where a tile of two rows was mostly empty
// (#1224): Jump back in with and without a cover, then Add Spotify on a row
// of its own, then the two others side by side. A computer's keep their
// rows of 150.
func TestPhoneHomeTilesHoldNoGap(t *testing.T) {
	for _, layout := range settings.Layouts {
		for _, art := range []bool{false, true} {
			s := newTestShell(t)
			track := testTracks[0]
			if art {
				track.Artwork = []media.Image{{URL: "https://example.test/cover.jpg", Width: 300, Height: 300}}
			}
			if err := s.svc.Collection.RecordPlay(track); err != nil {
				t.Fatal(err)
			}
			st := s.svc.Preferences.Get()
			st.Layout = layout
			if _, err := s.svc.Preferences.Set(st); err != nil {
				t.Fatal(err)
			}
			s.refresh()
			tiles := func(w, h int) [4]ui.Rect {
				tt := testerOf(t, s, w, h)
				show(s, tt, "/")
				drain(s)
				settle(tt)
				var out [4]ui.Rect
				for i, name := range []string{locales.HomePlayAgain(track.Title), locales.HomeAddSpotify(), locales.RailLikedSongs(), locales.RailYourMixes()} {
					// The tile, not the sidebar's row of the same name.
					for _, a := range tt.AccessAll() {
						if a.Role == ui.RoleButton && a.Name == name && a.Bounds.H > out[i].H {
							out[i] = a.Bounds
						}
					}
					if out[i].H == 0 {
						t.Fatalf("%s, cover %v, %d wide: no %q: %q", layout, art, w, name, tt.Texts())
					}
				}
				return out
			}
			p := tiles(390, 1200)
			most := [4]float32{100, 90, 70, 70}
			if !s.lk.cards {
				most = [4]float32{150.5, 104.5, 104.5, 104.5}
			}
			for i, r := range p {
				if r.H > most[i] || r.H < 60 {
					t.Errorf("%s, cover %v: tile %d is %v high on a phone, not up to %v", layout, art, i, r.H, most[i])
				}
			}
			if p[0].W != p[1].W || p[1].Y < p[0].Y+p[0].H || p[2].Y < p[1].Y+p[1].H || p[2].Y != p[3].Y || p[3].X < p[2].X+p[2].W {
				t.Errorf("%s, cover %v: the tiles aren't two rows, then a pair: %+v", layout, art, p)
			}
			if c := tiles(1280, 1200); c[0].H < 290 || c[1].H < 290 || c[2].H < 145 {
				t.Errorf("%s, cover %v: a computer's tiles are %+v", layout, art, c)
			}
			// Jump back in stands alone in its two rows in two columns.
			if c := tiles(700, 1200); c[0].H < 290 {
				t.Errorf("%s, cover %v: a tablet's tiles are %+v", layout, art, c)
			}
		}
	}
}

// TestPhoneHomeTilesHoldTheirTitles shows the titles of a phone's cards
// whole, on as many lines as they need, in a language whose words are long:
// "Leuk gevonden nummers" beside another card on a small phone.
func TestPhoneHomeTilesHoldTheirTitles(t *testing.T) {
	s := newTestShell(t)
	st := s.svc.Preferences.Get()
	st.Layout = settings.LayoutBlend
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt := testerOf(t, s, 360, 1200)
	tt.SetLocale("nl")
	t.Cleanup(func() { tt.SetLocale("") })
	show(s, tt, "/")
	drain(s)
	settle(tt)
	card, ok := tt.Find(s.lk.words(locales.RailLikedSongs()))
	if !ok {
		t.Fatalf("no liked songs: %q", tt.Texts())
	}
	// Three lines of title and one of caption, 99 high or more by the font;
	// with two of title, it is 86 at most.
	if card.W > 170 || card.H < 95 {
		t.Errorf("the card of %q is %+v: its title is cut", locales.RailLikedSongs(), card)
	}
}
