package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/export"
	"github.com/fzn0x/mixmusic/locales"
)

// TestPhoneExportsToThePicker exports on a phone (#1285): a mix's More
// menu and Liked songs offer the formats a computer's save dialog offers,
// and the system's save picker gets each file, named after what it holds:
// lists, the library, the equalizer's presets and the songs an import
// didn't find. The notices name the file, not a path in the app's own
// folder, and the temporary files go.
func TestPhoneExportsToThePicker(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	kept := t.TempDir()
	var temps, names []string
	defer func(was func(string, string) (string, error)) { saveCopy = was }(saveCopy)
	saveCopy = func(path, name string) (string, error) {
		temps, names = append(temps, path), append(names, name)
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		to := filepath.Join(kept, name)
		return to, os.WriteFile(to, data, 0o644)
	}
	defer func(was func(mygo.SaveDialogOptions) (string, error)) { saveFileDialog = was }(saveFileDialog)
	saveFileDialog = func(mygo.SaveDialogOptions) (string, error) {
		t.Error("the save dialog of computers is asked on a phone")
		return "", nil
	}
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 4000)
	mix, err := s.svc.Collection.CreatePlaylist("Sea Songs", "", importSongs["Harbour Lights Ola Brine"])
	if err != nil {
		t.Fatal(err)
	}
	if err := s.svc.Collection.SetLiked(context.Background(), importSongs["Salt Wind"][0], true); err != nil {
		t.Fatal(err)
	}
	holds := func(file, want string) {
		t.Helper()
		if data, err := os.ReadFile(filepath.Join(kept, file)); err != nil || !strings.Contains(string(data), want) {
			t.Errorf("%s holds %q, %v; want %q in it", file, data, err, want)
		}
	}

	show(s, tt, playlistPath(mix.ID))
	until(t, s, tt, "the mix", func() bool { return tt.HasText("Harbour Lights") })
	settle(tt)
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Export the list…", "M3U8 playlist"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	until(t, s, tt, "the mix's export", func() bool { return tt.HasText("Exported Sea Songs to Sea Songs.m3u8") })
	holds("Sea Songs.m3u8", "#PLAYLIST:Sea Songs\n#EXTINF:")

	show(s, tt, "/library/liked")
	until(t, s, tt, "Liked songs", func() bool { return tt.HasText("Salt Wind") })
	click(t, s, tt, "Export the list…")
	if err := tt.ChooseMenuItem("JSON"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	until(t, s, tt, "the export of Liked songs", func() bool { return tt.HasText("Exported Liked songs to Liked songs.json") })
	holds("Liked songs.json", "Salt Wind")

	s.exportLibrary()
	until(t, s, tt, "the library's export", func() bool { return tt.HasText("Exported MixMusic library to MixMusic library.csv") })
	holds("MixMusic library.csv", "Sea Songs,Harbour Lights")

	s.set.Equalizer.Save("Desk", -2)
	s.save()
	s.exportEqPresets("", s.set.Equalizer.Presets)
	until(t, s, tt, "the presets' export", func() bool { return tt.HasText("Exported 1 preset as Equalizer presets.json") })
	holds("Equalizer presets.json", "Desk")

	// An import of Sea Songs.csv whose North Pier YouTube Music hasn't, by
	// its title alone either.
	s.importsOf().UseServices(app.ImportServices{Search: &importYT{songs: importSongs}, Song: (&importYT{}).Song})
	csv := filepath.Join(t.TempDir(), "Sea Songs.csv")
	if err := os.WriteFile(csv, []byte("Title,Artist\nHarbour Lights,Ola Brine\nNorth Pier,Nobody Known\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.importsOf().Open([]string{csv}); err != nil {
		t.Fatal(err)
	}
	// The songs not found count those not looked for yet too: the look
	// ends once the list came and none of its songs is.
	until(t, s, tt, "the import's look", func() bool {
		lists := s.importsOf().Lists()
		for _, l := range lists {
			for _, r := range l.Rows {
				if r.State == app.ImportPending {
					return false
				}
			}
		}
		return len(lists) == 1
	})
	if m := s.importsOf().Misses(); len(m) != 1 || len(m[0].Rows) != 1 {
		t.Fatalf("the songs not found are %+v, want North Pier alone", m)
	}
	misses := export.Name(nil, locales.PlaylistImportMissesFile("Sea Songs")) + ".csv"
	s.saveImportMisses("Sea Songs")
	until(t, s, tt, "the songs not found", func() bool { return tt.HasText(locales.PlaylistImportMissesSaved(misses)) })
	holds(misses, "North Pier")

	if want := []string{"Sea Songs.m3u8", "Liked songs.json", "MixMusic library.csv", "Equalizer presets.json", misses}; !slices.Equal(names, want) {
		t.Errorf("the picker was handed %q, want %q", names, want)
	}
	for _, p := range temps {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("the temporary %s stays, or can't be looked at: %v", p, err)
		}
	}
}
