package app

import (
	"reflect"
	"testing"
	"time"
)

// TestOpenedFiles gathers the files opened with MixMusic within openWait
// of each other as one, each once, in the order of their names, numbers
// by value, and keeps those that came while no window took them for the
// window that opens next.
func TestOpenedFiles(t *testing.T) {
	wait := openWait
	openWait = 20 * time.Millisecond
	t.Cleanup(func() { openWait = wait })
	a := newQuietApp(t, nil)
	got := make(chan []string, 4)
	for _, p := range []string{"/m/Track 10.mp3", "/m/Track 2.mp3", "/m/Track 2.mp3", "/n/a.flac"} {
		a.gather(p, func(paths []string) { got <- paths })
	}
	var batch []string
	select {
	case batch = <-got:
	case <-time.After(10 * time.Second):
		t.Fatal("the files opened weren't handed over")
	}
	if want := []string{"/n/a.flac", "/m/Track 2.mp3", "/m/Track 10.mp3"}; !reflect.DeepEqual(batch, want) {
		t.Errorf("opened %q, want %q", batch, want)
	}
	select {
	case more := <-got:
		t.Errorf("a second batch %q", more)
	case <-time.After(100 * time.Millisecond):
	}

	// While MixMusic starts, no window takes them: the first does.
	a.takeOpened(batch)
	var played [][]string
	cancel := a.OnOpenFiles(func(paths []string) { played = append(played, paths) })
	a.takeOpened([]string{"/n/b.flac"})
	if want := [][]string{batch, {"/n/b.flac"}}; !reflect.DeepEqual(played, want) {
		t.Errorf("the window played %q, want %q", played, want)
	}
	cancel()
	a.takeOpened([]string{"/n/c.flac"})
	if len(played) != 2 || len(a.opened.waiting) != 1 {
		t.Errorf("a window closed played %q, and %d wait", played, len(a.opened.waiting))
	}
}
