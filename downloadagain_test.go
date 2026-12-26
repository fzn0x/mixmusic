package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// newSaverShell is a test shell whose downloads hold keptTracks, which came in
// data saver's quality.
func newSaverShell(t *testing.T) (*shell, string) {
	t.Helper()
	dir := seedDownloadsIn(t, "saver", 51, keptTracks...)
	return newTestShellOf(t, func(o *app.Options) { o.DownloadsDir = dir }), dir
}

// TestDownloadAgainAll downloads every song again from Library › Downloads
// (#1618): the page tells the quality of each, and offers the one the settings
// ask for, with how many songs and how much it takes. Each stays downloaded,
// and keeps its file as the user stops it.
func TestDownloadAgainAll(t *testing.T) {
	s, dir := newSaverShell(t)
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, "/library/downloads")
	const offer = "download 2 tracks again in Normal"
	if !hasAll(t, tt, "Data saver", offer) {
		t.Fatalf("the page shows %q", tt.Texts())
	}
	click(t, s, tt, offer)
	o := s.svc.Downloads.AgainOffer()
	if want := locales.DownloadsAgainQuestion(byteSize(o.Size), byteSize(o.Now)); o.Size == 0 || o.Now == 0 || !tt.HasText(want) {
		t.Fatalf("the question isn't %q: %q", want, tt.Texts())
	}
	click(t, s, tt, locales.DownloadsConfirmOK())
	drain(s)
	tt.Frame()
	if !tt.HasText("Downloading 2 tracks") || tt.HasText(offer) {
		t.Errorf("downloading again, the window shows %q", tt.Texts())
	}
	for _, track := range keptTracks {
		if st, again := s.kept.Again(track.ID); !again || st.Kind == downloads.Failed || s.kept.State(track.ID).Kind != downloads.Done {
			t.Errorf("%s: again %v, %v; and %v", track.Title, again, st.Kind, s.kept.State(track.ID).Kind)
		}
	}
	// Its row under Downloading stops it, and leaves the file.
	click(t, s, tt, locales.DownloadsCancelOne("Angel"))
	drain(s)
	tt.Frame()
	if _, again := s.kept.Again("yt:bbbbbbbbbbb"); again || s.kept.State("yt:bbbbbbbbbbb").Kind != downloads.Done {
		t.Errorf("stopped, Angel is %v, again %v", s.kept.State("yt:bbbbbbbbbbb").Kind, again)
	}
	if _, err := os.Stat(filepath.Join(dir, "audio", "bbbbbbbbbbb.webm")); err != nil {
		t.Error(err)
	}
	if !tt.HasText("download 1 track again in Normal") {
		t.Errorf("with one stopped, the page shows %q", tt.Texts())
	}
}

// TestDownloadAgainOne downloads a song again from its menu, which then offers
// to stop that, and never while the song has the quality the settings ask for.
func TestDownloadAgainOne(t *testing.T) {
	s, _ := newSaverShell(t)
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, "/library/downloads")
	menu := func() []string {
		t.Helper()
		// In its row of the list: it is under Downloading too, as it does.
		if err := tt.RightClick("More for Teardrop"); err != nil {
			t.Fatal(err)
		}
		return tt.Menu()
	}
	const again = "Download again in Normal"
	choose := func(item string) {
		t.Helper()
		if items := menu(); !slices.Contains(items, "Remove download") {
			t.Fatalf("the menu holds %q", items)
		}
		if err := tt.ChooseMenuItem(item); err != nil {
			t.Fatalf("%v: the menu holds %q", err, tt.Menu())
		}
		drain(s)
		tt.Frame()
	}
	choose(again)
	if _, on := s.kept.Again("yt:aaaaaaaaaaa"); !on || !tt.HasText("Downloading Teardrop") {
		t.Fatalf("again %v; the window shows %q", on, tt.Texts())
	}
	choose("Cancel download")
	if _, on := s.kept.Again("yt:aaaaaaaaaaa"); on || s.kept.State("yt:aaaaaaaaaaa").Kind != downloads.Done {
		t.Errorf("stopped, it's %v, again %v", s.kept.State("yt:aaaaaaaaaaa").Kind, on)
	}
	s.set.DownloadQuality = settings.DownloadSaver
	s.save()
	drain(s)
	tt.Frame()
	if items := menu(); slices.ContainsFunc(items, func(i string) bool { return i == again || i == "Download again in Data saver" }) || tt.HasText("download 2 tracks again in Normal") {
		t.Errorf("in the quality it has, the menu holds %q, and the page shows %q", items, tt.Texts())
	}
}

// TestCancelAsTheDownloadCame keeps a song whose row under Downloading still
// shows as its download ends, when its X is pressed then.
func TestCancelAsTheDownloadCame(t *testing.T) {
	s, _ := newSaverShell(t)
	track := keptTracks[0]
	tt := partTester(t, s, func() {
		s.jobRow(downloads.Job{Track: track, State: downloads.TrackState{Kind: downloads.Downloading}})
	}, 600, 100)
	tt.Frame()
	click(t, s, tt, locales.DownloadsCancelOne(track.Title))
	drain(s)
	if got := s.svc.Downloads.Snapshot().State(track.ID).Kind; got != downloads.Done {
		t.Errorf("%s is %v", track.Title, got)
	}
}

// TestDownloadedInPhone tells a song's quality after its artists in a phone's
// row, which has no room for another column.
func TestDownloadedInPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s, _ := newSaverShell(t)
	tt := testerOf(t, s, 390, 2400)
	show(s, tt, "/library/downloads")
	if !tt.HasText("Data saver") || !tt.HasText("·") {
		t.Errorf("the page shows %q", tt.Texts())
	}
}

// TestDownloadQualityRow chooses the quality of the downloads, in Settings ›
// Playback › Downloads: as the streams, or any of theirs, with High's hint
// while it waits for the account, and no High on a phone.
func TestDownloadQualityRow(t *testing.T) {
	title, same := locales.DownloadQualityTitle(), locales.AudioQualitySame()
	saver, normal, high := qualityName(settings.QualitySaver), qualityName(settings.QualityNormal), qualityName(settings.QualityBest)
	waits := locales.QualitySheetHighWaits(audioAsAccountTitle(), locales.AudioAsAccountEvery())
	for _, phone := range []bool{false, true} {
		func() {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = phone
			s := newTestShell(t)
			tt := testerOf(t, s, map[bool]int{true: 390, false: 1280}[phone], 6000)
			show(s, tt, settingsPath("playback", ""))
			if got := qualityChosen(tt, title); got != same {
				t.Fatalf("phone %v: at first, %q", phone, got)
			}
			choices := []struct {
				label string
				want  settings.DownloadQuality
			}{{saver, settings.DownloadSaver}, {normal, settings.DownloadNormal}, {high, settings.DownloadBest}, {same, settings.DownloadFollow}}
			for _, c := range choices {
				clickRole(t, s, tt, ui.RolePopUpButton, title)
				if phone && c.label == high {
					if tt.HasText(high) {
						t.Errorf("a phone offers %q", high)
					}
					tt.Key(0, ui.KeyEscape)
					tt.Frame()
					continue
				}
				click(t, s, tt, c.label)
				drain(s)
				tt.Frame()
				if got := s.svc.Preferences.Get().DownloadQuality; got != c.want || qualityChosen(tt, title) != c.label {
					t.Errorf("phone %v: %q saved %q, and shows %q", phone, c.label, got, qualityChosen(tt, title))
				}
				if got := tt.HasText(waits); got != (c.want == settings.DownloadBest) {
					t.Errorf("phone %v: %q tells what High waits for: %v", phone, c.label, got)
				}
			}
			// High of before, on a phone, is Normal by another name.
			if phone {
				s.setPref(func(st *settings.Settings) { st.DownloadQuality = settings.DownloadBest })
				drain(s)
				tt.Frame()
				if got := qualityChosen(tt, title); got != normal || tt.HasText(waits) {
					t.Errorf("a phone shows %q for High: %q", got, tt.Texts())
				}
			}
		}()
	}
}

// TestTrackInfoTellsTheDownloadsQuality has Track info name the quality of a
// song downloaded.
func TestTrackInfoTellsTheDownloadsQuality(t *testing.T) {
	of := func(q settings.Quality) []infoRow {
		return trackFacts(keptTracks[0], app.TrackInfo{Plays: app.PlaysEngine, File: &app.TrackFile{Kind: app.FileDownload, Path: "x", Quality: q}})
	}
	want := infoRow{locales.PlaybackQuality(), "Data saver", false}
	if rows := of(settings.QualitySaver); !slices.Contains(rows, want) {
		t.Errorf("the facts are %v", rows)
	}
	if rows := of(""); slices.ContainsFunc(rows, func(r infoRow) bool { return r.label == want.label }) {
		t.Errorf("of a quality unknown, the facts are %v", rows)
	}
}
