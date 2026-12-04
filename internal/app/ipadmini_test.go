package app

import (
	"testing"

	"github.com/egoist/mygo"
)

// TestIPadShowsTheMini opens the mini player on a phone or tablet only
// where Options.MiniOnPhone says it shows one, as an iPad does (#913).
func TestIPadShowsTheMini(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	for _, c := range []struct {
		name    string
		onPhone func() bool
		opens   int
	}{
		{"none said", nil, 0},
		{"a phone", func() bool { return false }, 0},
		{"an iPad", func() bool { return true }, 1},
	} {
		opened := 0
		a := newQuietApp(t, func(o *Options) {
			o.MiniOnPhone = c.onPhone
			// No window opens in the tests: showMini takes none.
			o.Mini = func(*App) *mygo.Window { opened++; return nil }
		})
		a.showMini()
		if opened != c.opens {
			t.Errorf("%s: the mini player opened %d times, not %d", c.name, opened, c.opens)
		}
	}
}
