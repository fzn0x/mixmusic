package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// keysIn returns the keys of layout, each after a minus if hidden.
func keysIn(layout []settings.Arranged) []string {
	out := make([]string, len(layout))
	for i, e := range layout {
		out[i] = e.Key
		if e.Hidden {
			out[i] = "-" + e.Key
		}
	}
	return out
}

// TestArrangedInDefault puts a part the arrangement doesn't name beside
// the part before it in the default order, wherever the user moved that,
// or first, and keeps the keys no part has where they are.
func TestArrangedInDefault(t *testing.T) {
	defaults := []string{"a", "b", "c", "d"}
	for _, c := range []struct {
		name   string
		layout []settings.Arranged
		want   []string
	}{
		{"none", nil, []string{"a", "b", "c", "d"}},
		{"all named", []settings.Arranged{{Key: "d"}, {Key: "a"}, {Key: "c", Hidden: true}, {Key: "b"}}, []string{"d", "a", "-c", "b"}},
		{"new after its neighbour", []settings.Arranged{{Key: "c"}, {Key: "a"}, {Key: "d"}}, []string{"c", "a", "b", "d"}},
		{"new after a neighbour that moved", []settings.Arranged{{Key: "b"}, {Key: "a"}, {Key: "d"}}, []string{"b", "c", "a", "d"}},
		{"new first", []settings.Arranged{{Key: "b"}, {Key: "c"}, {Key: "d"}}, []string{"a", "b", "c", "d"}},
		{"new at the end", []settings.Arranged{{Key: "d"}, {Key: "b"}, {Key: "a"}, {Key: "c"}}, []string{"d", "b", "a", "c"}},
		{"two new", []settings.Arranged{{Key: "d"}, {Key: "a"}}, []string{"d", "a", "b", "c"}},
		{"unknown keys stay", []settings.Arranged{{Key: "plugin:gone"}, {Key: "c"}, {Key: "later", Hidden: true}}, []string{"a", "b", "plugin:gone", "c", "d", "-later"}},
	} {
		if got := keysIn(arrangedInDefault(c.layout, defaults, nil)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	layout := []settings.Arranged{{Key: "b"}}
	arrangedInDefault(layout, defaults, nil)
	if len(layout) != 1 {
		t.Error("the layout given changed")
	}
	// A part that is off comes hidden, until the layout says it shows.
	off := []string{"a", "c"}
	for _, c := range []struct {
		layout []settings.Arranged
		want   []string
	}{
		{nil, []string{"-a", "b", "-c", "d"}},
		{[]settings.Arranged{{Key: "c"}, {Key: "b", Hidden: true}}, []string{"-a", "c", "d", "-b"}},
	} {
		if got := keysIn(arrangedInDefault(c.layout, defaults, off)); !slices.Equal(got, c.want) {
			t.Errorf("with a and c off, %q, want %q", got, c.want)
		}
	}
}

// TestWindowFull lists the parts of the editor in the user's order, with
// their titles, a part kept never hidden, and gives the keys of parts
// gone back to the arrangement that keeps them.
func TestWindowFull(t *testing.T) {
	parts := []windowPart{{key: "a", title: "A"}, {key: "b", title: "B", keep: true}, {key: "c", title: "C", fixed: true}}
	stored := []settings.Arranged{{Key: "gone"}, {Key: "b", Hidden: true}, {Key: "a", Hidden: true}}
	full := windowFull(stored, parts)
	if got, want := keysIn(full), []string{"b", "c", "-a"}; !slices.Equal(got, want) {
		t.Errorf("listed %q, want %q", got, want)
	}
	if full[0].Title != "B" {
		t.Errorf("the title is %q", full[0].Title)
	}
	if got, want := keysIn(windowKept(stored, full, parts)), []string{"b", "c", "-a", "gone"}; !slices.Equal(got, want) {
		t.Errorf("kept %q, want %q", got, want)
	}
	for _, e := range windowKept(stored, full, parts) {
		if e.Title != "" {
			t.Errorf("the file keeps the title %q of %s", e.Title, e.Key)
		}
	}
	// One left out in their midst stays after the entry it followed.
	stored = []settings.Arranged{{Key: "a"}, {Key: "gone", Hidden: true}, {Key: "later"}, {Key: "b"}, {Key: "c"}}
	if got, want := keysIn(windowKept(stored, []settings.Arranged{{Key: "b"}, {Key: "a", Hidden: true}, {Key: "c"}}, parts)), []string{"b", "-a", "-gone", "later", "c"}; !slices.Equal(got, want) {
		t.Errorf("kept %q, want %q", got, want)
	}
	if got, want := windowShown(full, parts), []string{"b"}; !slices.Equal(got, want) {
		t.Errorf("shown %q, want %q", got, want)
	}
	if atDefault(full, parts) {
		t.Error("a part hidden is the default")
	}
	if !atDefault(windowFull(nil, parts), parts) || !atDefault(windowFull([]settings.Arranged{{Key: "c", Hidden: false}}, parts), parts) {
		t.Error("the parts as they come aren't the default")
	}
	if atDefault(windowFull([]settings.Arranged{{Key: "b"}, {Key: "a"}}, parts), parts) {
		t.Error("a moved part is the default")
	}
}

// TestPlaceAmong tells where a row moved to among those the list shows.
func TestPlaceAmong(t *testing.T) {
	layout := []settings.Arranged{{Key: "x"}, {Key: "b"}, {Key: "a"}, {Key: "c"}}
	among := []settings.Arranged{{Key: "a"}, {Key: "b"}, {Key: "c"}}
	if place, total := placeAmong(layout, among, "a"); place != 2 || total != 3 {
		t.Errorf("a is %d of %d", place, total)
	}
}

// TestFitWidths gives up the width the user added to the sidebar and the
// panel, the panel's first, as the window narrows, so that the main pane
// keeps 560 where it can, and never below the layout's own widths.
func TestFitWidths(t *testing.T) {
	const margin = 0
	for _, c := range []struct {
		name                     string
		w, rail, railBase, panel float32
		shown                    bool
		want                     paneWidths
	}{
		{"room for all", 1600, 300, 248, 440, true, paneWidths{300, 440}},
		{"the panel's added width goes first", 1250, 300, 248, 440, true, paneWidths{300, 390}},
		{"then the sidebar's", 1100, 300, 248, 440, true, paneWidths{248, 340}},
		{"no panel, no room taken", 1000, 300, 248, 440, false, paneWidths{300, 300}},
		{"defaults give nothing", 1000, 248, 248, 340, true, paneWidths{248, 300}},
		{"narrow window cuts the panel to 300", 1050, 248, 248, 480, true, paneWidths{248, 300}},
		{"a narrower panel stays", 1050, 248, 248, 220, true, paneWidths{248, 220}},
		{"before a frame, nothing is fit", 0, 300, 248, 440, true, paneWidths{300, 440}},
		{"the main pane keeps 560 exactly", 1300, 300, 248, 440, true, paneWidths{300, 440}},
	} {
		if got := fitWidths(c.w, c.rail, c.railBase, c.panel, 340, c.shown, margin); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	// A floating panel's margin takes room too.
	if got, want := fitWidths(1250, 300, 248, 440, 340, true, floatMargin), (paneWidths{300, 378}); got != want {
		t.Errorf("floating: %+v, want %+v", got, want)
	}
}

// TestEdgeWidth keeps a width within its limits, and the layout's own as
// nothing.
func TestEdgeWidth(t *testing.T) {
	e := sizeEdge{lo: settings.MinPanelWidth, hi: settings.MaxPanelWidth, def: settings.DefaultPanelWidth}
	for _, c := range []struct {
		v    float32
		want int
	}{{100, 220}, {219.6, 220}, {340.4, 0}, {339.6, 0}, {341, 341}, {900, 480}} {
		if got := e.width(c.v); got != c.want {
			t.Errorf("width(%v) = %d, want %d", c.v, got, c.want)
		}
	}
}
