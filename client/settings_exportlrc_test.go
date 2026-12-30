package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestExportLRCSetting shows Also write .lrc files in Settings › Playback ›
// Downloads, off at first, and turns it on.
func TestExportLRCSetting(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	show(s, tt, "/settings/playback")
	if !reveal(tt, "Also write .lrc files") {
		t.Fatalf("the row doesn't come into view: %q", tt.Texts())
	}
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "Also write .lrc files")
	if !ok || sw.Checked {
		t.Fatalf("no switch, or on at first: %+v", sw)
	}
	tt.ClickAt(pt(sw.Bounds.X+sw.Bounds.W/2, sw.Bounds.Y+sw.Bounds.H/2))
	drain(s)
	tt.Frame()
	if !s.svc.Preferences.Get().ExportLRC {
		t.Fatal("the switch didn't turn it on")
	}
}
