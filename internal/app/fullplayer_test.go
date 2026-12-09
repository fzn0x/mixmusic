package app

import "testing"

// TestTrayFullPlayer puts Full-screen player in the tray's menu, just
// before Mini player (#605).
func TestTrayFullPlayer(t *testing.T) {
	items := (&App{}).trayMenu()
	for i, it := range items {
		if it.Label != "Mini player" {
			continue
		}
		if i == 0 || items[i-1].Label != "Full-screen player" || items[i-1].Click == nil {
			t.Fatalf("the tray's menu has no Full-screen player before Mini player: %+v", items)
		}
		return
	}
	t.Fatal("the tray's menu has no Mini player")
}
