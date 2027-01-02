package soloist

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// soloistEvents are events as Soloist's API reference shows them.
const (
	signedOut    = `{"type":"auth_state","logged_in":false,"is_active":false,"device_name":"MixMusic"}`
	signedIn     = `{"type":"auth_state","logged_in":true,"is_active":true,"device_name":"MixMusic"}`
	playbackSnap = `{"type":"playback_state","status":"playing","audio_quality":{"tier":"lossless","source_bit_depth":24},
		"item":{"uri":"spotify:track:2JRo0gjbX4GrCqBYdRohoo","entity_type":"track","decorations":{"identity":{"name":"My Song"},"playback":{"duration_ms":210000,"content_ratings":[]},
			"creators":[{"entity":{"uri":"spotify:artist:1","entity_type":"artist","decorations":{"identity":{"name":"An Artist"}}}},{"entity":{"uri":"spotify:artist:2","entity_type":"artist","decorations":{"identity":{"name":"Another"}}}}]}},
		"position":{"position_ms":45000,"timestamp_ms":1747654321000,"speed":1.0},"volume":65,"is_active":true,
		"options":{"shuffle":false,"repeat":"off","playback_speed":1.0,"modes":{}},"available_actions":{"pause":{},"seek":{}}}`
)

// fakeSoloist serves Soloist's API: it greets with hello, then answers each
// command the client sends with what answer returns, if anything.
func fakeSoloist(t *testing.T, hello []string, answer func(cmd map[string]any) []string) string {
	t.Helper()
	s := newWSServer(t, nil, func(p *wsPeer) {
		for _, m := range hello {
			p.send(true, opText, []byte(m))
		}
		for {
			op, payload, err := p.read()
			if err != nil || op == opClose {
				return
			}
			var cmd map[string]any
			if json.Unmarshal(payload, &cmd) != nil || cmd["type"] != "command" {
				p.send(true, opText, []byte(`{"type":"error","message":"unknown message type"}`))
				continue
			}
			for _, m := range answer(cmd) {
				p.send(true, opText, []byte(m))
			}
		}
	})
	return s.addr()
}

func connected(t *testing.T, addr string) *Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := Connect(ctx, addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

// TestClientState keeps what Soloist tells: signed in, what plays, where,
// its volume and quality, and each change after it.
func TestClientState(t *testing.T) {
	addr := fakeSoloist(t, []string{signedIn, playbackSnap}, func(cmd map[string]any) []string {
		if cmd["command"] == "pause" {
			return []string{`{"type":"command_result","command":"pause"}`, `{"type":"playback_changed","status":"paused"}`,
				`{"type":"position_sync","position":{"position_ms":46000,"timestamp_ms":1747654322000,"speed":0}}`}
		}
		return nil
	})
	c := connected(t, addr)
	// The snapshot may come a moment after the auth_state.
	deadline := time.After(5 * time.Second)
	for !c.State().Known {
		select {
		case <-c.Changed():
		case <-deadline:
			t.Fatal("no playback_state")
		}
	}
	st := c.State()
	want := State{SignedIn: true, Active: true, Known: true, Status: "playing", URI: "spotify:track:2JRo0gjbX4GrCqBYdRohoo", Name: "My Song", Artist: "An Artist",
		Duration: 210 * time.Second, Position: 45 * time.Second, At: time.UnixMilli(1747654321000), Speed: 1, Volume: 65, Quality: "lossless", BitDepth: 24}
	if st != want {
		t.Errorf("state %+v\nwant %+v", st, want)
	}
	if got := st.PositionAt(time.UnixMilli(1747654323500)); got != 47500*time.Millisecond {
		t.Errorf("2.5 s on: %v", got)
	}
	if got := st.PositionAt(time.UnixMilli(1747654321000).Add(time.Hour)); got != 210*time.Second {
		t.Errorf("an hour on, past its end: %v", got)
	}
	changed := c.Changed()
	if err := c.Command(context.Background(), "pause", nil); err != nil {
		t.Fatal(err)
	}
	for c.State().Speed != 0 {
		select {
		case <-changed:
			changed = c.Changed()
		case <-time.After(5 * time.Second):
			t.Fatalf("still moving: %+v", c.State())
		}
	}
	if st := c.State(); st.Status != "paused" || st.Position != 46*time.Second || st.PositionAt(time.Now()) != 46*time.Second {
		t.Errorf("paused: %+v", st)
	}
}

// TestClientQualityOfATrack forgets the quality of the track before as
// another starts, until a snapshot tells the new one's; the same track
// told again keeps it.
func TestClientQualityOfATrack(t *testing.T) {
	again := `{"type":"track_changed","item":{"uri":"spotify:track:2JRo0gjbX4GrCqBYdRohoo","entity_type":"track","decorations":{"identity":{"name":"My Song"},"playback":{"duration_ms":210000}}}}`
	next := `{"type":"track_changed","item":{"uri":"spotify:track:next","entity_type":"track","decorations":{"identity":{"name":"Next"},"playback":{"duration_ms":180000}}}}`
	high := `{"type":"playback_state","status":"playing","audio_quality":{"tier":"high"},"item":{"uri":"spotify:track:next","entity_type":"track","decorations":{"identity":{"name":"Next"},"playback":{"duration_ms":180000}}}}`
	steps := map[string][]string{"again": {again}, "next": {next}, "high": {high}}
	addr := fakeSoloist(t, []string{signedIn, playbackSnap}, func(cmd map[string]any) []string {
		if cmd["command"] == "get_queue" {
			id, _ := cmd["say"].(string)
			return steps[id]
		}
		return nil
	})
	c := connected(t, addr)
	wait := func(what string, ok func(State) bool) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for changed := c.Changed(); !ok(c.State()); changed = c.Changed() {
			select {
			case <-changed:
			case <-deadline:
				t.Fatalf("%s: %+v", what, c.State())
			}
		}
	}
	wait("the snapshot", func(st State) bool { return st.Known })
	say := func(id string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		_ = c.Command(ctx, "get_queue", map[string]any{"say": id})
	}
	say("again")
	wait("the same track again", func(st State) bool { return st.Position == 0 })
	if st := c.State(); st.Quality != "lossless" || st.BitDepth != 24 {
		t.Errorf("the same track told again: %q, %d bits", st.Quality, st.BitDepth)
	}
	say("next")
	wait("the next track", func(st State) bool { return st.URI == "spotify:track:next" })
	if st := c.State(); st.Quality != "" || st.BitDepth != 0 {
		t.Errorf("the next track, before its snapshot: %q, %d bits", st.Quality, st.BitDepth)
	}
	say("high")
	wait("its snapshot", func(st State) bool { return st.Quality != "" })
	if st := c.State(); st.Quality != "high" || st.BitDepth != 0 {
		t.Errorf("its snapshot: %q, %d bits", st.Quality, st.BitDepth)
	}
}

// TestClientCommands waits for Soloist to take each command, or refuse it: a
// query until its event, a control command signed out as ErrNotSignedIn,
// one unanswered until its time, and one as the connection ends.
func TestClientCommands(t *testing.T) {
	saved := commandAnswer
	commandAnswer = 300 * time.Millisecond
	t.Cleanup(func() { commandAnswer = saved })
	sent := make(chan map[string]any, 10)
	addr := fakeSoloist(t, []string{signedOut}, func(cmd map[string]any) []string {
		sent <- cmd
		switch cmd["command"] {
		case "get_state":
			return []string{`{"type":"playback_state","status":"idle","volume":40}`}
		case "play":
			return []string{`{"type":"error","message":"command requires authentication"}`}
		case "seek":
			return []string{`{"type":"error","message":"seek failed"}`}
		case "set_volume":
			return nil // never answered
		}
		return []string{`{"type":"command_result","command":"` + cmd["command"].(string) + `"}`}
	})
	c := connected(t, addr)
	if c.State().SignedIn {
		t.Error("signed in, as Soloist said it isn't")
	}
	ctx := context.Background()
	if err := c.Command(ctx, "get_state", nil); err != nil || c.State().Volume != 40 || c.State().Status != "idle" {
		t.Errorf("get_state: %v, %+v", err, c.State())
	}
	if err := c.Command(ctx, "play", map[string]any{"uri": "spotify:track:x"}); !errors.Is(err, ErrNotSignedIn) {
		t.Errorf("play signed out: %v", err)
	}
	if got := <-sent; got["command"] != "get_state" {
		t.Errorf("first sent %v", got)
	}
	if got := <-sent; got["uri"] != "spotify:track:x" {
		t.Errorf("play sent %v", got)
	}
	if err := c.Command(ctx, "seek", map[string]any{"position_ms": 1000}); err == nil || err.Error() != "soloist: seek failed" {
		t.Errorf("a seek refused: %v", err)
	}
	if err := c.Command(ctx, "set_volume", map[string]any{"volume": 10}); err == nil {
		t.Error("an unanswered command returned no error")
	}
	// The next command is answered as ever.
	if err := c.Command(ctx, "pause", nil); err != nil {
		t.Errorf("pause after one unanswered: %v", err)
	}
	if got := <-sent; got["command"] != "seek" {
		t.Errorf("sent %v", got)
	}
	<-sent // set_volume
	<-sent // pause
	// One no longer wanted as its turn comes isn't sent.
	over, cancel := context.WithCancel(ctx)
	cancel()
	if err := c.Command(over, "play", map[string]any{"uri": "spotify:track:y"}); !errors.Is(err, context.Canceled) {
		t.Errorf("a play no longer wanted: %v", err)
	}
	if err := c.Command(ctx, "get_state", nil); err != nil {
		t.Fatal(err)
	}
	if got := <-sent; got["command"] != "get_state" {
		t.Errorf("a play no longer wanted was sent: %v", got)
	}

	gone := fakeSoloist(t, []string{signedIn}, func(cmd map[string]any) []string { return nil })
	c = connected(t, gone)
	done := make(chan error, 1)
	go func() { done <- c.Command(ctx, "skip_next", nil) }()
	time.Sleep(50 * time.Millisecond)
	c.Close()
	if err := <-done; err == nil {
		t.Error("a command as the connection closed returned no error")
	}
	if !errors.Is(c.Err(), ErrClosed) {
		t.Errorf("closed: %v", c.Err())
	}
}
