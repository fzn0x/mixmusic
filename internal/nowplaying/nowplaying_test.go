package nowplaying

import (
	"bytes"
	"image"
	"image/png"
	"sync"
	"testing"
	"time"
)

func TestPosition(t *testing.T) {
	at := time.Unix(1000, 0)
	i := Info{Duration: 60 * time.Second, Position: 10 * time.Second, At: at, Playing: true}
	if got := i.position(at.Add(5 * time.Second)); got != 15*time.Second {
		t.Errorf("playing: %v, want 15s", got)
	}
	if got := i.position(at.Add(time.Hour)); got != 60*time.Second {
		t.Errorf("past the end: %v, want the duration", got)
	}
	i.Playing = false
	if got := i.position(at.Add(5 * time.Second)); got != 10*time.Second {
		t.Errorf("paused: %v, want 10s", got)
	}
	i.Duration, i.Playing = 0, true
	if got := i.position(at.Add(time.Hour)); got != time.Hour+10*time.Second {
		t.Errorf("without a duration: %v", got)
	}
}

// TestPositionAtRate moves the position on at the rate the track plays
// at.
func TestPositionAtRate(t *testing.T) {
	at := time.Unix(1000, 0)
	i := Info{Duration: 60 * time.Second, Position: 10 * time.Second, At: at, Playing: true, Rate: 2}
	if got := i.position(at.Add(5 * time.Second)); got != 20*time.Second {
		t.Errorf("at 2×: %v, want 20s", got)
	}
	i.Rate = 0.5
	if got := i.position(at.Add(5 * time.Second)); got != 12500*time.Millisecond {
		t.Errorf("at 0.5×: %v, want 12.5s", got)
	}
	i.Playing = false
	if got := i.position(at.Add(5 * time.Second)); got != 10*time.Second {
		t.Errorf("paused: %v, want 10s", got)
	}
}

// TestDiffAtRate takes a position as far on as the rate puts it for no
// seek, and another rate for a change.
func TestDiffAtRate(t *testing.T) {
	at := time.Unix(1000, 0)
	base := &Info{ID: "yt:a", Title: "A", Duration: time.Minute, Position: 10 * time.Second, At: at, Playing: true, Rate: 2}
	next := *base
	next.Position, next.At = 12*time.Second, at.Add(time.Second)
	if c := diff(base, &next); c.any() {
		t.Errorf("a second on at 2×: %+v", c)
	}
	next.Position = 11 * time.Second
	if c := diff(base, &next); c != (change{}) {
		t.Errorf("a second on at 2×, 1 s of the track: %+v, want no seek", c)
	}
	next.Position = 15 * time.Second
	if c := diff(base, &next); !c.seeked {
		t.Errorf("a second on at 2×, 5 s of the track: %+v, want a seek", c)
	}
	faster := *base
	faster.Rate = 3
	if c := diff(base, &faster); c != (change{rate: true}) {
		t.Errorf("another rate: %+v", c)
	}
	own := *base
	own.Rate = 0
	if c := diff(&own, &Info{ID: "yt:a", Title: "A", Duration: time.Minute, Position: 10 * time.Second, At: at, Playing: true, Rate: 1}); c.any() {
		t.Errorf("a rate of 1 and none: %+v", c)
	}
}

func TestDiff(t *testing.T) {
	at := time.Unix(1000, 0)
	base := &Info{ID: "yt:a", Title: "A", Artists: []string{"X"}, Artwork: "https://example.com/a.jpg", Duration: time.Minute,
		Position: 10 * time.Second, At: at, Playing: true, Volume: 1}
	with := func(f func(*Info)) *Info {
		i := *base
		i.Artists = append([]string(nil), base.Artists...)
		f(&i)
		return &i
	}
	for _, c := range []struct {
		name string
		next *Info
		want change
	}{
		{"a second on", with(func(i *Info) { i.Position, i.At = 11*time.Second, at.Add(time.Second) }), change{}},
		{"a second on, a little late", with(func(i *Info) { i.Position, i.At = 10200*time.Millisecond, at.Add(time.Second) }), change{}},
		{"a seek ahead", with(func(i *Info) { i.Position, i.At = 40*time.Second, at.Add(time.Second) }), change{seeked: true}},
		{"a seek back", with(func(i *Info) { i.Position, i.At = 2*time.Second, at.Add(time.Second) }), change{seeked: true}},
		{"a stall", with(func(i *Info) { i.At = at.Add(3 * time.Second) }), change{seeked: true}},
		{"paused", with(func(i *Info) {
			i.Playing, i.Position, i.At = false, 10500*time.Millisecond, at.Add(500*time.Millisecond)
		}), change{playing: true}},
		{"another track", with(func(i *Info) { i.ID, i.Position = "yt:b", 0 }), change{track: true}},
		{"another artist", with(func(i *Info) { i.Artists = []string{"X", "Y"} }), change{track: true}},
		{"its artwork", with(func(i *Info) { i.Artwork = "https://example.com/b.jpg" }), change{track: true}},
		{"its cover", with(func(i *Info) { i.Cover = []byte("jpeg") }), change{track: true}},
		{"its cover's file", with(func(i *Info) { i.CoverFile = "/cache/a.jpg" }), change{track: true}},
		{"its duration", with(func(i *Info) { i.Duration = 2 * time.Minute }), change{track: true}},
		{"the volume", with(func(i *Info) { i.Volume = 0.5 }), change{volume: true}},
	} {
		if got := diff(base, c.next); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	if c := diff(nil, base); !c.track || !c.playing {
		t.Errorf("from nothing: %+v", c)
	}
}

// fakePlatform keeps what it was asked to show.
type fakePlatform struct {
	mu     sync.Mutex
	shown  []*Info
	closed bool
	// wait holds show until closed, when set.
	wait chan struct{}
}

func (f *fakePlatform) show(i *Info) {
	if f.wait != nil {
		<-f.wait
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.shown = append(f.shown, i)
}

func (f *fakePlatform) close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
}

func (f *fakePlatform) calls() []*Info {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*Info(nil), f.shown...)
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); {
		if time.Now().After(deadline) {
			t.Fatalf("%s didn't happen", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// testCover is a cover, a PNG of 32×32 pixels.
func testCover() []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 32, 32)))
	return b.Bytes()
}

func request(t *testing.T, got <-chan Request) Request {
	t.Helper()
	select {
	case r := <-got:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("no request")
	}
	return Request{}
}

func TestControls(t *testing.T) {
	f := &fakePlatform{wait: make(chan struct{})}
	got := make(chan Request, requests)
	c := newControls()
	c.start(f, func(r Request) { got <- r })

	// Shows while the system is busy come down to the last.
	artists := []string{"X"}
	c.Show(&Info{ID: "1", Title: "One\xff", Artists: artists})
	time.Sleep(20 * time.Millisecond) // the first show waits on f
	c.Show(&Info{ID: "2", Title: "Two"})
	c.Show(&Info{ID: "3", Title: "Three"})
	artists[0] = "changed" // Show copied it
	close(f.wait)
	eventually(t, "showing the last", func() bool {
		calls := f.calls()
		return len(calls) > 0 && calls[len(calls)-1] != nil && calls[len(calls)-1].ID == "3"
	})
	calls := f.calls()
	if len(calls) != 2 || calls[0].ID != "1" || calls[0].Artists[0] != "X" {
		t.Fatalf("shown: %d calls, the first %+v", len(calls), calls[0])
	}
	if calls[0].Title != "One�" {
		t.Errorf("a title that isn't UTF-8 showed as %q", calls[0].Title)
	}

	c.ask(Request{Command: Seek, Position: time.Second})
	if r := <-got; r.Command != Seek || r.Position != time.Second {
		t.Errorf("the handler got %+v", r)
	}

	c.Show(nil)
	eventually(t, "showing nothing", func() bool {
		calls := f.calls()
		return calls[len(calls)-1] == nil
	})
	c.Show(nil) // nothing shows already
	c.Close()
	if calls := f.calls(); len(calls) != 3 || !f.closed {
		t.Errorf("after close: %d calls, closed %v", len(calls), f.closed)
	}
	// What the system asks after Close goes nowhere, and doesn't block.
	for range requests + 1 {
		c.ask(Request{Command: Play})
	}
}

func TestCloseShowsNothing(t *testing.T) {
	f := &fakePlatform{}
	c := newControls()
	c.start(f, func(Request) {})
	c.Show(&Info{ID: "1"})
	eventually(t, "showing", func() bool { return len(f.calls()) == 1 })
	c.Close()
	if calls := f.calls(); len(calls) != 2 || calls[1] != nil || !f.closed {
		t.Errorf("closing what shows: %d calls, closed %v", len(calls), f.closed)
	}
}

// In a Flatpak, the player takes a name under the Flatpak's ID, the only
// names its sandbox lets it own, and gives the Flatpak's desktop entry.
func TestMPRISNames(t *testing.T) {
	for _, c := range []struct{ id, bus, entry string }{
		{"", "org.mpris.MediaPlayer2.mixmusic", "mixmusic"},
		{"io.github.fzn0x.mixmusic", "org.mpris.MediaPlayer2.io.github.fzn0x.mixmusic", "io.github.fzn0x.mixmusic"},
	} {
		if bus, entry := mprisNames(c.id); bus != c.bus || entry != c.entry {
			t.Errorf("mprisNames(%q) = %q, %q, want %q, %q", c.id, bus, entry, c.bus, c.entry)
		}
	}
}

// TestLineShown puts the line sung in the place of the artist or of the
// title, and leaves both as they are while there is none.
func TestLineShown(t *testing.T) {
	info := Info{Title: "Song", Artists: []string{"Ann", "Bo"}}
	if info.shownTitle() != "Song" || info.shownArtist() != "Ann, Bo" {
		t.Errorf("no line: %q by %q", info.shownTitle(), info.shownArtist())
	}
	info.Line = "Paper kites"
	if info.shownTitle() != "Song" || info.shownArtist() != "Paper kites" {
		t.Errorf("in place of the artist: %q by %q", info.shownTitle(), info.shownArtist())
	}
	info.LineIn = LineInTitle
	if info.shownTitle() != "Paper kites" || info.shownArtist() != "Ann, Bo" {
		t.Errorf("in place of the title: %q by %q", info.shownTitle(), info.shownArtist())
	}
}

// TestDiffLine tells a new line from a new track: only text changed, so
// the cover stays.
func TestDiffLine(t *testing.T) {
	at := time.Unix(1000, 0)
	a := &Info{ID: "1", Title: "Song", Artists: []string{"Ann"}, Playing: true, At: at}
	b := *a
	b.Line = "Paper kites"
	if c := diff(a, &b); !c.line || !c.onlyLine() || c.track {
		t.Errorf("a line: %+v", c)
	}
	c2 := b
	c2.LineIn = LineInTitle
	if c := diff(&b, &c2); !c.onlyLine() {
		t.Errorf("another field: %+v", c)
	}
	c3 := b
	c3.Lyrics = "Paper kites\nover town"
	if c := diff(&b, &c3); !c.onlyLine() {
		t.Errorf("the lyrics: %+v", c)
	}
	if c := diff(&b, &b); c.any() {
		t.Errorf("nothing changed: %+v", c)
	}
	d := b
	d.ID = "2"
	if c := diff(&b, &d); c.onlyLine() || !c.track {
		t.Errorf("another track: %+v", c)
	}
}

// TestLineRate shows a line at once, and the lines that follow it no
// sooner than the gap, only the latest of them, while other changes show
// at once.
func TestLineRate(t *testing.T) {
	f := &fakePlatform{}
	c := newControls()
	c.lineGap = 150 * time.Millisecond
	c.start(f, func(Request) {})
	defer c.Close()
	base := Info{ID: "1", Title: "Song", Artists: []string{"Ann"}, Playing: true, At: time.Now()}
	show := func(line string) {
		i := base
		i.Line = line
		c.Show(&i)
	}
	lineOf := func(i int) string { return f.calls()[i].Line }

	c.Show(&base)
	eventually(t, "the track", func() bool { return len(f.calls()) == 1 })
	start := time.Now()
	show("one")
	eventually(t, "the first line, at once", func() bool { return len(f.calls()) == 2 })
	if time.Since(start) > 100*time.Millisecond {
		t.Errorf("the first line took %v", time.Since(start))
	}
	show("two")
	show("three")
	time.Sleep(50 * time.Millisecond)
	if n := len(f.calls()); n != 2 {
		t.Fatalf("lines inside the gap showed: %d calls", n)
	}
	eventually(t, "the latest line after the gap", func() bool { return len(f.calls()) == 3 })
	if lineOf(2) != "three" || time.Since(start) < 150*time.Millisecond {
		t.Errorf("showed %q after %v", lineOf(2), time.Since(start))
	}
	// A pause shows at once, and with the line that waits.
	show("four")
	paused := base
	paused.Playing, paused.Line = false, "four"
	c.Show(&paused)
	eventually(t, "the pause", func() bool { return len(f.calls()) >= 4 })
	time.Sleep(200 * time.Millisecond) // the line that waited doesn't show again
	if n := len(f.calls()); n != 4 {
		t.Fatalf("%d calls after the pause", n)
	}
	if got := f.calls()[3]; got.Playing || got.Line != "four" {
		t.Errorf("the pause showed %+v", got)
	}
	// Taking the line back is a line too, and waits as one.
	back := paused
	back.Line = ""
	c.Show(&back)
	eventually(t, "the plain text again", func() bool { return len(f.calls()) == 5 })
	if lineOf(4) != "" {
		t.Errorf("the line stayed: %q", lineOf(4))
	}
}

func TestLineGapOfSystems(t *testing.T) {
	for goos, want := range map[string]time.Duration{
		"windows": time.Second, "darwin": time.Second, "linux": 500 * time.Millisecond, "android": time.Second, "ios": time.Second,
	} {
		if got := LineGap(goos); got != want {
			t.Errorf("%s: %v, want %v", goos, got, want)
		}
	}
}
