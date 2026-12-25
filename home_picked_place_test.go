package main

import (
	"context"
	"fmt"
	"testing"

	"github.com/fzn0x/mixmusic/internal/affinity"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestHomeKeepsPickedForYousPlace opens Home once the taste profile is
// ready, while Picked for you's songs are still asked for: the services'
// shelves show at once, and Picked for you keeps its place above them, so
// that they don't move as its songs come (#1380). Its place takes no
// click, and plays nothing. So in every layout, on a computer's window and
// on a phone's, 400 wide. An answer with no songs gives the place up: the
// shelves after it move up, once.
func TestHomeKeepsPickedForYousPlace(t *testing.T) {
	pick := media.Track{ID: "yt:pick0000001", Source: media.SourceYouTube, Title: "Picked Song", Artists: []media.Ref{{Name: "Band"}}}
	songs := []app.Pick{{Track: pick, Reason: app.PickLike}, {Track: pick, Reason: app.PickHistory}}
	for _, phone := range []bool{false, true} {
		for _, layout := range settings.Layouts {
			t.Run(fmt.Sprintf("phone %v, %s", phone, layout), func(t *testing.T) {
				width := 1280
				if phone {
					width = 400
					asDevice(t, "android", width, 2400)
				}
				pickedHeldPlace(t, layout, width, songs)
			})
		}
	}
	t.Run("no songs", func(t *testing.T) {
		pickedHeldPlace(t, settings.LayoutBlend, 1280, []app.Pick{})
	})
}

// pickedHeldPlace is TestHomeKeepsPickedForYousPlace in layout, in a
// window width wide, where Picked for you's answer is answer.
func pickedHeldPlace(t *testing.T, layout settings.Layout, width int, answer []app.Pick) {
	s := newTestShell(t)
	st := s.svc.Preferences.Get()
	st.Layout = layout
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	for i := range affinity.MinPlays {
		song := media.Track{ID: fmt.Sprintf("yt:song%07d", i), Source: media.SourceYouTube, Title: fmt.Sprintf("Song %d", i),
			Artists: []media.Ref{{Name: fmt.Sprintf("Artist %d", i)}}, DurationMs: 180000}
		if err := s.svc.Collection.RecordPlay(song); err != nil {
			t.Fatal(err)
		}
	}
	if !s.svc.Collection.PickedReady() {
		t.Fatal("the taste profile isn't ready")
	}
	held := make(chan struct{})
	defer func(was func(*shell, context.Context) ([]app.Pick, error)) { pickedOf = was }(pickedOf)
	pickedOf = func(*shell, context.Context) ([]app.Pick, error) {
		<-held
		return answer, nil
	}
	defer func() {
		select {
		case <-held:
		default:
			close(held)
		}
	}()
	s.loads["releases"] = &loaded[[]media.Release]{done: true}
	tt := testerOf(t, s, width, 2400)
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(2, 3)}
	show(s, tt, "/")
	tt.Frame()
	first := func() float32 {
		t.Helper()
		r, ok := tt.Find("Scroll Shelf 0 on")
		if !ok {
			t.Fatalf("YouTube Music's first shelf doesn't show: %q", tt.Texts())
		}
		return r.Y
	}
	before := first()
	if !tt.HasText("Loading") {
		t.Error("Picked for you's place doesn't read as loading")
	}
	if tt.HasText("Picked Song") {
		t.Fatal("Picked for you's song shows before it came")
	}
	r, ok := tt.Find("Play Picked for you")
	if !ok {
		t.Fatal("Picked for you's place doesn't draw its shelf's buttons")
	}
	if tt.Click("Play Picked for you") == nil {
		t.Error("Picked for you's place takes a click")
	}
	tt.ClickAt(pt(r.X+r.W/2, r.Y+r.H/2))
	drain(s)
	tt.Frame()
	if _, playing := s.st.Current(); playing {
		t.Error("a click on Picked for you's place played something")
	}

	close(held)
	if len(answer) == 0 {
		until(t, s, tt, "Picked for you's place to go", func() bool { return !tt.HasText("Loading") })
		if tt.HasText("Picked for you") {
			t.Error("Picked for you's title stays with no songs")
		}
		after := first()
		if after >= before {
			t.Errorf("YouTube Music's first shelf stays at %v, from %v, as Picked for you's place went", after, before)
		}
		for range 3 {
			drain(s)
			tt.Frame()
		}
		if again := first(); max(again-after, after-again) > 0.01 {
			t.Errorf("YouTube Music's first shelf moved again, from %v to %v", after, again)
		}
		return
	}
	until(t, s, tt, "Picked for you's songs", func() bool { return tt.HasText("Picked Song") })
	// But for what a Mac rounds apart.
	if after := first(); max(after-before, before-after) > 0.01 {
		t.Errorf("YouTube Music's first shelf moved from %v to %v as Picked for you came", before, after)
	}
	if tt.HasText("Loading") {
		t.Error("Home still reads as loading once Picked for you came")
	}
}
