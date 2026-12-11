package settings

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// TestWindowRoundTrip writes the arrangement of the player bar and the
// sidebar to settings.json and reads it back as it was, and a file from
// before it leaves everything as it comes.
func TestWindowRoundTrip(t *testing.T) {
	s := Default()
	s.PlayerBar = []Arranged{{Key: "queue"}, {Key: "lyrics", Hidden: true}, {Key: "like", Hidden: true}}
	s.SidebarPages = []Arranged{{Key: "library"}, {Key: "plugin:notes"}, {Key: "mixes", Hidden: true}}
	s.SwapSides, s.SidebarWidth, s.PanelWidth = true, 260, 400
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	read := Default()
	if err := json.Unmarshal(data, &read); err != nil {
		t.Fatal(err)
	}
	read = read.Clean()
	if !slices.Equal(read.PlayerBar, s.PlayerBar) || !slices.Equal(read.SidebarPages, s.SidebarPages) ||
		!read.SwapSides || read.SidebarWidth != 260 || read.PanelWidth != 400 {
		t.Errorf("read back as %+v %+v %v %d %d", read.PlayerBar, read.SidebarPages, read.SwapSides, read.SidebarWidth, read.PanelWidth)
	}

	before := Default()
	if err := json.Unmarshal([]byte(`{"skippedYtdlp": "2026.10.22"}`), &before); err != nil {
		t.Fatal(err)
	}
	if w := before.Clean().Window; w.PlayerBar == nil || len(w.PlayerBar) != 0 || len(w.SidebarPages) != 0 || w.SwapSides || w.SidebarWidth != 0 || w.PanelWidth != 0 {
		t.Errorf("a file of before reads as %#v", w)
	}
	if data, _ := json.Marshal(Default()); !strings.Contains(string(data), `"playerBar":[]`) || !strings.Contains(string(data), `"sidebarWidth":0`) {
		t.Errorf("a new install writes %s", data)
	}
}

// TestWindowClean keeps each button once and bounds the lists, and puts a
// width outside its limits back at the layout's.
func TestWindowClean(t *testing.T) {
	long := make([]Arranged, 0, maxPlayerBar+10)
	for i := range maxPlayerBar + 10 {
		long = append(long, Arranged{Key: "k" + string(rune('a'+i%26)) + string(rune('a'+i/26))})
	}
	w := Window{PlayerBar: append([]Arranged{{Key: "queue"}, {Key: "queue", Hidden: true}, {Key: ""}}, long...), SidebarWidth: MinSidebarWidth - 1, PanelWidth: MaxPanelWidth + 1}.clean()
	if len(w.PlayerBar) != maxPlayerBar || w.PlayerBar[0].Hidden || w.PlayerBar[1].Key == "queue" {
		t.Errorf("%d buttons kept, first %+v", len(w.PlayerBar), w.PlayerBar[:2])
	}
	if w.SidebarWidth != 0 || w.PanelWidth != 0 {
		t.Errorf("widths out of their limits stay at %d and %d", w.SidebarWidth, w.PanelWidth)
	}
	w = Window{SidebarWidth: MinSidebarWidth, PanelWidth: MaxPanelWidth}.clean()
	if w.SidebarWidth != MinSidebarWidth || w.PanelWidth != MaxPanelWidth {
		t.Errorf("widths at their limits became %d and %d", w.SidebarWidth, w.PanelWidth)
	}
}
