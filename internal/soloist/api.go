package soloist

// Soloist's local API (#1629), over the WebSocket it serves: what it tells
// of itself and of what it plays, kept as State as each event comes, and
// its commands, one at a time, each waiting for Soloist to take it. Soloist
// answers a connection with its auth_state, then, once somebody signed it in
// from a Spotify app, a playback_state, and tells each change as it happens,
// so nothing asks it what it plays again and again.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"
)

// ErrNotSignedIn is what a command returns while Soloist has no Spotify
// Connect session: nobody chose it in a Spotify app yet (pairing).
var ErrNotSignedIn = errors.New("soloist: nobody signed it in from a Spotify app yet")

// State is what Soloist last told.
type State struct {
	// SignedIn tells that it has a Spotify Connect session, and Active that
	// it is the account's active device.
	SignedIn, Active bool
	// Known tells that it told what it plays: a playback_state came.
	Known bool
	// Status is idle, playing, paused or buffering.
	Status string
	// URI, Name, Artist, the first of its artists, and Duration are those of
	// what it plays: Soloist may tell its name and artist only after its URI.
	URI, Name, Artist string
	Duration          time.Duration
	// Position is where it was at At, moving at Speed: 0 where it stands.
	Position time.Duration
	At       time.Time
	Speed    float64
	// Volume is from 0 to 100.
	Volume int
	// Quality is the tier it streams: low, normal, high, very_high,
	// lossless or unknown; BitDepth a lossless source's, 0 unknown.
	Quality  string
	BitDepth int
}

// PositionAt is where what plays is at now, moved on from the last position
// Soloist told.
func (s State) PositionAt(now time.Time) time.Duration {
	p := s.Position
	if s.Speed > 0 && !s.At.IsZero() {
		p += time.Duration(float64(now.Sub(s.At)) * s.Speed)
	}
	if s.Duration > 0 {
		p = min(p, s.Duration)
	}
	return max(p, 0)
}

// Client is a connection to Soloist's API.
type Client struct {
	conn *Conn

	mu      sync.Mutex
	state   State
	changed chan struct{}
	// waiting is the command that waits for its answer, if any.
	waiting *pending

	// one is held by the command under way.
	one  sync.Mutex
	done chan struct{}
	err  error
}

// pending is a command waiting for Soloist's answer: the command's name, or
// the event a query is answered with.
type pending struct {
	answersTo string
	answer    chan error
}

// commandAnswer is how long a command may wait for Soloist to take it.
var commandAnswer = 10 * time.Second

// Connect connects to Soloist's API at addr, and returns once Soloist told
// whether it is signed in. ctx bounds it.
func Connect(ctx context.Context, addr string) (*Client, error) {
	conn, err := Dial(ctx, addr)
	if err != nil {
		return nil, err
	}
	c := &Client{conn: conn, changed: make(chan struct{}), done: make(chan struct{})}
	told := make(chan struct{})
	go c.read(told)
	select {
	case <-told:
		return c, nil
	case <-c.done:
		return nil, c.err
	case <-ctx.Done():
		conn.Close()
		return nil, context.Cause(ctx)
	}
}

// State returns what Soloist last told.
func (c *Client) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

// Changed returns a channel that closes at the next change of the state.
func (c *Client) Changed() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.changed
}

// Done closes once the connection ended, and Err tells why.
func (c *Client) Done() <-chan struct{} { return c.done }

// Err is why the connection ended, once Done closed.
func (c *Client) Err() error {
	<-c.done
	return c.err
}

// Close ends the connection.
func (c *Client) Close() { c.conn.Close() }

// read reads Soloist's events until the connection ends, closing told at the
// first auth_state.
func (c *Client) read(told chan struct{}) {
	var once sync.Once
	defer close(c.done)
	for {
		msg, err := c.conn.Read()
		if err != nil {
			c.mu.Lock()
			c.err = err
			if c.waiting != nil {
				c.waiting.answer <- err
				c.waiting = nil
			}
			c.mu.Unlock()
			return
		}
		if c.event(msg) == "auth_state" {
			once.Do(func() { close(told) })
		}
	}
}

// The shapes of Soloist's events.
type (
	entity struct {
		URI         string `json:"uri"`
		Decorations struct {
			Identity struct {
				Name string `json:"name"`
			} `json:"identity"`
			Creators []struct {
				Entity struct {
					Decorations struct {
						Identity struct {
							Name string `json:"name"`
						} `json:"identity"`
					} `json:"decorations"`
				} `json:"entity"`
			} `json:"creators"`
			Playback struct {
				DurationMs int64 `json:"duration_ms"`
			} `json:"playback"`
		} `json:"decorations"`
	}
	position struct {
		PositionMs  int64   `json:"position_ms"`
		TimestampMs int64   `json:"timestamp_ms"`
		Speed       float64 `json:"speed"`
	}
	event struct {
		Type     string    `json:"type"`
		LoggedIn *bool     `json:"logged_in"`
		IsActive *bool     `json:"is_active"`
		Status   string    `json:"status"`
		Item     *entity   `json:"item"`
		Position *position `json:"position"`
		Volume   *int      `json:"volume"`
		Quality  *struct {
			Tier     string `json:"tier"`
			BitDepth *int   `json:"source_bit_depth"`
		} `json:"audio_quality"`
		Command string `json:"command"`
		Message string `json:"message"`
	}
)

// item keeps what e, the item Soloist plays, tells of it.
func (st *State) item(e entity) {
	st.URI, st.Name, st.Duration = e.URI, e.Decorations.Identity.Name, time.Duration(e.Decorations.Playback.DurationMs)*time.Millisecond
	st.Artist = ""
	if len(e.Decorations.Creators) > 0 {
		st.Artist = e.Decorations.Creators[0].Entity.Decorations.Identity.Name
	}
}

// event keeps what msg, an event, tells, and returns its type.
func (c *Client) event(msg []byte) string {
	var e event
	if err := json.Unmarshal(msg, &e); err != nil {
		log.Printf("mixmusic: Spotify Soloist said what can't be read: %v", err)
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.state
	switch e.Type {
	case "auth_state":
		if e.LoggedIn != nil {
			st.SignedIn = *e.LoggedIn
		}
		if e.IsActive != nil {
			st.Active = *e.IsActive
		}
		if !st.SignedIn {
			st.Known = false
		}
	case "playback_state":
		st = State{SignedIn: st.SignedIn, Active: st.Active, Known: true, Status: e.Status, Volume: st.Volume}
		if e.IsActive != nil {
			st.Active = *e.IsActive
		}
		if e.Item != nil {
			st.item(*e.Item)
		}
		if e.Position != nil {
			st.Position, st.At, st.Speed = anchor(*e.Position)
		}
		if e.Volume != nil {
			st.Volume = *e.Volume
		}
		if q := e.Quality; q != nil {
			st.Quality = q.Tier
			if q.BitDepth != nil {
				st.BitDepth = *q.BitDepth
			}
		}
	case "track_changed":
		if e.Item != nil {
			if e.Item.URI != st.URI {
				// Another track's quality is its own, which the snapshot
				// after it tells.
				st.Quality, st.BitDepth = "", 0
			}
			st.item(*e.Item)
			st.Position, st.At = 0, time.Now()
			// It told what it plays, as a snapshot would.
			st.Known = true
		}
	case "playback_changed":
		st.Status = e.Status
	case "position_sync":
		if e.Position != nil {
			st.Position, st.At, st.Speed = anchor(*e.Position)
		}
	case "volume_changed":
		if e.Volume != nil {
			st.Volume = *e.Volume
		}
	case "device_changed":
		if e.IsActive != nil {
			st.Active = *e.IsActive
		}
	case "command_result", "error":
		if w := c.waiting; w != nil && (e.Type == "error" || w.answersTo == e.Command) {
			var err error
			if e.Type == "error" {
				err = commandError(e.Message)
			}
			w.answer <- err
			c.waiting = nil
		} else if e.Type == "error" {
			log.Printf("mixmusic: Spotify Soloist: %s", e.Message)
		}
		return e.Type
	}
	// A query waits for the event it is answered with.
	if w := c.waiting; w != nil && w.answersTo == e.Type {
		w.answer <- nil
		c.waiting = nil
	}
	if st != c.state {
		c.state = st
		close(c.changed)
		c.changed = make(chan struct{})
	}
	return e.Type
}

// anchor is a position Soloist told: where, when, and how fast it moves.
func anchor(p position) (time.Duration, time.Time, float64) {
	at := time.Now()
	if p.TimestampMs > 0 {
		at = time.UnixMilli(p.TimestampMs)
	}
	return time.Duration(p.PositionMs) * time.Millisecond, at, p.Speed
}

// commandError is the error of Soloist's answer msg.
func commandError(msg string) error {
	if msg == "command requires authentication" {
		return ErrNotSignedIn
	}
	return fmt.Errorf("soloist: %s", msg)
}

// queries are the commands Soloist answers with an event, by that event.
var queries = map[string]string{"get_state": "playback_state", "get_auth_state": "auth_state", "get_queue": "queue_changed"}

// Command sends Soloist a command with its fields, and waits until Soloist
// took it, or refused it: for a query, until the event it answers with
// came. Commands go one at a time, as Soloist's answers say nothing of which
// command they answer. ctx bounds the wait, with commandAnswer.
func (c *Client) Command(ctx context.Context, name string, fields map[string]any) error {
	ctx, cancel := context.WithTimeout(ctx, commandAnswer)
	defer cancel()
	c.one.Lock()
	defer c.one.Unlock()
	// One no longer wanted while it waited its turn isn't sent.
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("soloist: %s unsent: %w", name, context.Cause(ctx))
	}
	msg := map[string]any{"type": "command", "command": name}
	for k, v := range fields {
		msg[k] = v
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	answersTo := name
	if q, ok := queries[name]; ok {
		answersTo = q
	}
	p := &pending{answersTo: answersTo, answer: make(chan error, 1)}
	c.mu.Lock()
	if c.err != nil {
		c.mu.Unlock()
		return c.err
	}
	c.waiting = p
	c.mu.Unlock()
	if err := c.conn.Write(data); err != nil {
		c.forget(p)
		return err
	}
	select {
	case err := <-p.answer:
		return err
	case <-ctx.Done():
		c.forget(p)
		return fmt.Errorf("soloist: %s unanswered: %w", name, context.Cause(ctx))
	}
}

// forget stops waiting for p's answer.
func (c *Client) forget(p *pending) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.waiting == p {
		c.waiting = nil
	}
}
