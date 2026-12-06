package app

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/player"
)

// TestRoomStreamForwards has the stream the app's player gets,
// roomStream over engineStream, take every optional part of the player's
// stream engineStream takes (#1064): roomStream embeds the player.Stream
// interface, so a method of the engine's stream beyond it reaches the
// player only as roomStream forwards it.
func TestRoomStreamForwards(t *testing.T) {
	var room, engine player.Stream = roomStream{engineStream{}, nil}, engineStream{}
	for name, has := range map[string]func(player.Stream) bool{
		"Skipper": func(s player.Stream) bool { _, ok := s.(player.Skipper); return ok },
		"Fader":   func(s player.Stream) bool { _, ok := s.(player.Fader); return ok },
		"Joiner":  func(s player.Stream) bool { _, ok := s.(player.Joiner); return ok },
	} {
		if has(engine) && !has(room) {
			t.Errorf("the engine's stream is a player.%s, the player's isn't", name)
		}
	}
}

// skipsStream is a player.Stream that keeps the parts it's told to skip.
type skipsStream struct {
	player.Stream
	url   string
	skips []audio.Skip
}

func (s *skipsStream) SetSkips(url string, skips []audio.Skip) { s.url, s.skips = url, skips }

// TestRoomStreamSkips passes the parts to skip on to the stream it wraps.
func TestRoomStreamSkips(t *testing.T) {
	inner := &skipsStream{}
	room := roomStream{inner, nil}
	sk, ok := player.Stream(room).(player.Skipper)
	if !ok {
		t.Fatal("roomStream isn't a player.Skipper")
	}
	skips := []audio.Skip{{From: 10 * time.Second, To: 25 * time.Second}}
	sk.SetSkips("https://example.com/a", skips)
	if inner.url != "https://example.com/a" || len(inner.skips) != 1 || inner.skips[0] != skips[0] {
		t.Errorf("the stream wrapped got %q %v", inner.url, inner.skips)
	}
}
