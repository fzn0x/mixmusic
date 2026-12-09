package settings

import "testing"

// TestFullPlayerLyricsMove starts a new install at the size the window's
// width gives the full-screen player's lyrics, keeps a move in steps of 4
// points, as far either way as the bounds are apart, and takes a move
// typed into settings.json down to a step toward 0 (#605).
func TestFullPlayerLyricsMove(t *testing.T) {
	if got := Default().FullPlayerLyricsMove; got != 0 {
		t.Errorf("a new install moves the full-screen player's lyrics by %d points", got)
	}
	for _, c := range []struct{ in, want int }{
		{0, 0}, {4, 4}, {-12, -12}, {40, 40}, {-40, -40},
		{6, 4}, {-6, -4}, {3, 0}, {44, 40}, {-100, -40},
	} {
		s := Default()
		s.FullPlayerLyricsMove = c.in
		if got := s.Clean().FullPlayerLyricsMove; got != c.want {
			t.Errorf("Clean makes the move %d %d, not %d", c.in, got, c.want)
		}
	}
}
