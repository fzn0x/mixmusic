package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestPhoneSearchTakesItsLine has the search of the mixes and that of a
// podcast's episodes take their line on a phone, with what doesn't fit
// beside them on the next, rather than shrink to let it in (#1225).
func TestPhoneSearchTakesItsLine(t *testing.T) {
	for _, w := range []int{360, 412, 430} {
		s := newTestShell(t)
		ids := makeMixes(t, s, "Walk", "Run")
		if len(ids) != 2 {
			t.Fatal("no mixes")
		}
		pod := media.Podcast{ID: "ytp:show", Title: "A show", Episodes: []media.Track{testTracks[0], testTracks[1]}}
		s.loads["podcast:"+pod.ID] = &loaded[media.Podcast]{done: true, value: pod}
		tt := testerOf(t, s, w, 900)
		for _, page := range []struct{ path, label string }{
			{"/library/mixes", locales.LibraryMixesSearchLabel()},
			{podcastPath(pod.ID), locales.PodcastsSearchEpisodes()},
		} {
			show(s, tt, page.path)
			settle(tt)
			in, ok := tt.AccessByRole(ui.RoleTextField, page.label)
			if !ok {
				t.Fatalf("%d wide, no search on %s: %q", w, page.path, tt.Texts())
			}
			// The box has 12 DIPs of its own after its text.
			if end := in.Bounds.X + in.Bounds.W + 12 + s.lk.gutter; math.Abs(float64(end)-float64(w)) > 3 {
				t.Errorf("%d wide, the search of %s ends at %v, %v wide", w, page.path, end, in.Bounds.W)
			}
		}
	}
}

// TestPhoneSettingsFillTheWidth has the search of the settings, and each
// line of the chips of their sections, reach as far as the settings under
// them on a phone (#1225), no name cut, and keep their own widths in a wide
// window.
func TestPhoneSettingsFillTheWidth(t *testing.T) {
	own := map[string]float32{}
	for _, w := range []int{1280, 360, 390, 430} {
		s := newTestShell(t)
		st := s.svc.Preferences.Get()
		st.Layout = settings.LayoutBlend
		if _, err := s.svc.Preferences.Set(st); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		tt := testerOf(t, s, w, 900)
		show(s, tt, "/settings/appearance")
		drain(s)
		tt.Frame()
		phone := w < phoneWidth
		gutter := s.lk.gutter
		in, ok := tt.AccessNamed(locales.SettingsSearchLabel())
		if !ok {
			t.Fatalf("%d wide, no search of the settings", w)
		}
		// The box has 12 DIPs of its own after its text.
		if end := in.Bounds.X + in.Bounds.W + 12 + gutter; (math.Abs(float64(end)-float64(w)) < 3) != phone {
			t.Errorf("%d wide, the search ends at %v", w, end)
		}
		// lines are the ends of the chips' lines, by their tops.
		lines := map[float32]float32{}
		for _, tab := range shownSettingsTabs(s.showsKeys()) {
			a, ok := tt.AccessNamed(settingsTabName(tab))
			if !ok {
				t.Fatalf("%d wide, no chip %s: %q", w, tab, tt.Texts())
			}
			if !phone {
				own[tab] = a.Bounds.W
			}
			if a.Bounds.W < own[tab]-0.5 {
				t.Errorf("%d wide, the chip %s is %v wide, less than its own %v", w, tab, a.Bounds.W, own[tab])
			}
			lines[a.Bounds.Y] = max(lines[a.Bounds.Y], a.Bounds.X+a.Bounds.W)
		}
		for y, end := range lines {
			if (math.Abs(float64(end+gutter)-float64(w)) < 1) != phone {
				t.Errorf("%d wide, the chips at %v end at %v", w, y, end)
			}
		}
		if !tt.HasText(locales.SettingsTitle()) {
			t.Errorf("%d wide, no title", w)
		}
	}
}
