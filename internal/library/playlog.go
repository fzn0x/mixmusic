package library

// The play log (#545): every play that counted, kept for the stats with
// no cap, in a file of its own beside library.json, plays.jsonl, a line
// of JSON a play, the oldest first. library.json keeps the last 1,000
// plays for History and Recently played: it is written whole on every
// change, so it is no place for what grows. The log is appended to as
// each play counts. A line a crash tore is skipped as the log is read, and
// the next append starts a line of its own; a play whose append failed is
// written with the next one. The log is read once, as the library opens,
// into memory, where a track is kept once however often it played.
//
// How long a play sounded (#544) is known as the play ends, after its line
// was written as it counted: a line of its own then amends it, a heard
// line, which the reader applies to the play it names, and a whole write
// folds into the play's own line.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/store"
)

// playLogName is the play log's file, in the library's folder.
const playLogName = "plays.jsonl"

// playLine is a play as a line of the log holds it: when it counted, and
// the track as the stats count it. Covers and the rest of a track stay
// out, which keeps a line near 200 bytes.
type playLine struct {
	// At is when the play counted, to the second, in local time.
	At string `json:"at"`
	// HeardMs is how long the play's audio sounded, in milliseconds, as
	// far as it was known when the line was written: a heard line after
	// it may tell more. 0 is unknown, as for the plays written before
	// MixMusic knew it, and the stats count the listed length.
	HeardMs int `json:"heardMs,omitempty"`
	trackLine
}

// trackLine is what a line holds of its track, after what it holds of the
// play: the same in each line of a track that didn't change.
type trackLine struct {
	ID      string       `json:"id"`
	Source  media.Source `json:"source,omitempty"`
	Title   string       `json:"title,omitempty"`
	Artists []media.Ref  `json:"artists,omitempty"`
	Album   *media.Ref   `json:"album,omitempty"`
	// Year is the year of the album, where the track tells it.
	Year string `json:"year,omitempty"`
	// DurationMs is the track's listed length.
	DurationMs int  `json:"durationMs,omitempty"`
	Video      bool `json:"video,omitempty"`
	// Episode is set for a podcast's episode, which the stats leave out
	// and the Plays sort counts.
	Episode bool `json:"episode,omitempty"`
}

// loggedPlay is a play of the log in memory.
type loggedPlay struct {
	// at is when the play counted, in Unix seconds.
	at      int64
	heardMs int32
	// track is the play's track, of the log's tracks.
	track int32
}

// loggedTrack is a track the log holds, as the stats see it.
type loggedTrack struct {
	media.Track
}

// heardLine is a line that amends a play written before with how long it
// sounded in all, as the play ended: the play of the track of ID at the
// time Heard, as the play's own line writes it.
type heardLine struct {
	Heard   string `json:"heard"`
	HeardMs int    `json:"heardMs"`
	ID      string `json:"id"`
}

// heardPrefix starts a heard line, which no play's line does.
var heardPrefix = []byte(`{"heard":`)

// heardReach is how many of the latest plays a heard line may amend: a
// play ends before many others count.
const heardReach = 64

// playLog is the log of the plays, in memory as in its file. Plays and
// tracks only grow, but for a clear or a retarget, which put new slices in
// their place: a view of them stays as it was.
//
// mu guards memory, and io the file, which a change locks before it
// unlocks mu: the file takes the changes in their order, while the stats
// read memory as the file is written.
type playLog struct {
	path string

	mu     sync.Mutex
	plays  []loggedPlay
	tracks []loggedTrack
	// byKey finds a track of tracks by what its lines hold.
	byKey map[string]int32
	// changes counts the changes to the plays, for what is made of them
	// to hold until they change.
	changes uint64
	// rewrites counts the changes to the plays that don't come with a
	// change to the history: of the tracks a retarget moved.
	rewrites uint64
	// told, if set, is told of each rewrite, once it is written.
	told func()

	io sync.Mutex
	// pending holds the lines whose append failed, which go with the next.
	pending []byte
	// torn is set when the file may end partway through a line, which a
	// line break then ends before the next is written.
	torn bool
	// whole is set when the file is to be written whole, rather than
	// appended to: it doesn't hold what memory holds.
	whole bool
}

// playsView is the log as it was at a moment, which no change alters
// after.
type playsView struct {
	plays  []loggedPlay
	tracks []loggedTrack
	// changes is the log's count of changes then.
	changes uint64
}

// view returns the log as it is.
func (g *playLog) view() playsView {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.viewLocked()
}

// viewLocked returns the log as it is, while mu is locked.
func (g *playLog) viewLocked() playsView {
	return playsView{plays: g.plays[:len(g.plays):len(g.plays)], tracks: g.tracks[:len(g.tracks):len(g.tracks)],
		changes: g.changes}
}

// write takes the file's lock, and gives up memory's, which a change
// locked, for the change to reach the file: v is memory then, and done
// unlocks the file.
func (g *playLog) write() (v playsView, done func()) {
	v = g.viewLocked()
	g.io.Lock()
	g.mu.Unlock()
	return v, g.io.Unlock
}

// openPlayLog reads the play log kept at path; found tells whether the
// file was there.
func openPlayLog(path string) (g *playLog, found bool, err error) {
	g = &playLog{path: path, byKey: map[string]int32{}}
	f, err := store.OpenShared(path)
	if errors.Is(err, fs.ErrNotExist) {
		return g, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	// A line at a time, the file never whole in memory.
	r := bufio.NewReaderSize(f, 64<<10)
	var long []byte
	skipped := 0
	for {
		chunk, err := r.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			long = append(long, chunk...)
			continue
		}
		line := chunk
		if long != nil {
			line, long = append(long, chunk...), nil
		}
		if len(line) > 0 {
			g.torn = line[len(line)-1] != '\n'
		}
		if line = bytes.TrimSpace(line); len(line) > 0 && !g.read(line) {
			skipped++
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, false, err
		}
	}
	if skipped > 0 {
		log.Printf("mixmusic: %s: skipped %d lines that don't read, as one a crash cut short", path, skipped)
	}
	return g, true, nil
}

// read takes in a line of the file, and reports whether it read. A play
// that is the one before it again, as one written again after its append
// failed partway, counts once.
func (g *playLog) read(line []byte) bool {
	if bytes.HasPrefix(line, heardPrefix) {
		return g.readHeard(line)
	}
	at, heardMs, track, split := splitLine(line)
	i, known := g.byKey[string(track)]
	if !split || !known {
		var l playLine
		if err := json.Unmarshal(line, &l); err != nil || l.ID == "" {
			return false
		}
		t, err := time.Parse(time.RFC3339, l.At)
		if err != nil {
			return false
		}
		key := string(track)
		if !split {
			key = l.key()
		}
		at, heardMs, i = t.Unix(), l.HeardMs, g.internAs(key, l.trackLine)
	}
	p := loggedPlay{at: at, heardMs: clampMs(heardMs), track: i}
	if n := len(g.plays); n > 0 && g.plays[n-1] == p {
		return true
	}
	g.plays = append(g.plays, p)
	return true
}

// readHeard takes in a heard line, and reports whether it read: one whose
// play isn't among the latest plays amends nothing.
func (g *playLog) readHeard(line []byte) bool {
	var h heardLine
	if err := json.Unmarshal(line, &h); err != nil || h.ID == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, h.Heard)
	if err != nil {
		return false
	}
	if i := g.latest(h.ID, t.Unix()); i >= 0 {
		g.plays[i].heardMs = max(g.plays[i].heardMs, clampMs(h.HeardMs))
	}
	return true
}

// latest returns the index of the latest play of the track of id among
// the last heardReach plays, at at unless at is 0, or -1.
func (g *playLog) latest(id string, at int64) int {
	for i := len(g.plays) - 1; i >= max(0, len(g.plays)-heardReach); i-- {
		if p := g.plays[i]; g.tracks[p.track].ID == id && (at == 0 || p.at == at) {
			return i
		}
	}
	return -1
}

// clampMs returns ms as a play holds it.
func clampMs(ms int) int32 { return int32(min(max(ms, 0), math.MaxInt32)) }

// splitLine splits a line as the log writes it into the play's time, how
// long it was heard, and the rest, which tells the track: alike in each
// line of a track that didn't change, so that the line of a track read
// before needs no decoding, and the log reads fast. split is false for a
// line written otherwise.
func splitLine(line []byte) (at int64, heardMs int, track []byte, split bool) {
	rest, ok := bytes.CutPrefix(line, []byte(`{"at":"`))
	if !ok {
		return 0, 0, nil, false
	}
	stamp, rest, ok := bytes.Cut(rest, []byte{'"'})
	if !ok {
		return 0, 0, nil, false
	}
	if r, ok := bytes.CutPrefix(rest, []byte(`,"heardMs":`)); ok {
		i := bytes.IndexByte(r, ',')
		if i < 0 {
			return 0, 0, nil, false
		}
		n, err := strconv.Atoi(string(r[:i]))
		if err != nil {
			return 0, 0, nil, false
		}
		heardMs, rest = n, r[i:]
	}
	track, ok = bytes.CutPrefix(rest, []byte{','})
	if !ok {
		return 0, 0, nil, false
	}
	t, err := time.Parse(time.RFC3339, string(stamp))
	if err != nil {
		return 0, 0, nil, false
	}
	return t.Unix(), heardMs, track, true
}

// intern returns the track of a line, which tracks keeps once.
func (g *playLog) intern(l trackLine) int32 { return g.internAs(l.key(), l) }

// internAs returns the track of a line, found by key, what the line holds
// of it as the log writes it.
func (g *playLog) internAs(key string, l trackLine) int32 {
	if i, ok := g.byKey[key]; ok {
		return i
	}
	i := int32(len(g.tracks))
	g.tracks = append(g.tracks, l.track())
	g.byKey[key] = i
	return i
}

// track returns the track of a line, as the stats see it.
func (l trackLine) track() loggedTrack {
	t := loggedTrack{Track: media.Track{ID: l.ID, Source: l.Source, Title: l.Title, Artists: l.Artists, Album: l.Album,
		DurationMs: l.DurationMs, Video: l.Video, Year: l.Year}}
	if t.Artists == nil {
		t.Artists = []media.Ref{}
	}
	if l.Episode {
		t.Episode = &media.Episode{}
	}
	return t
}

// key is what a line holds of its track, as the log writes it: the end
// of the line, from the track's ID on.
func (l trackLine) key() string {
	b, err := json.Marshal(l)
	if err != nil || len(b) == 0 {
		return "" // strings, numbers and booleans always marshal
	}
	return string(b[1:])
}

// lineOf returns the line of a play of t at at.
func lineOf(at time.Time, heardMs int, t loggedTrack) playLine {
	l := playLine{At: at.Format(time.RFC3339), HeardMs: heardMs, trackLine: trackLine{ID: t.ID, Source: t.Source,
		Title: t.Title, Artists: t.Artists, Album: t.Album, Year: t.Year, DurationMs: t.DurationMs, Video: t.Video,
		Episode: t.IsEpisode()}}
	if l.Album != nil && l.Album.ID == "" && l.Album.Name == "" {
		l.Album = nil
	}
	return l
}

// encode returns a line as the file holds it, its line break too.
func (l playLine) encode() []byte {
	b, err := json.Marshal(l)
	if err != nil {
		return nil // a line of strings, numbers and booleans always marshals
	}
	return append(b, '\n')
}

// encode returns a heard line as the file holds it, its line break too.
func (h heardLine) encode() []byte {
	b, err := json.Marshal(h)
	if err != nil {
		return nil // strings and numbers always marshal
	}
	return append(b, '\n')
}

// add logs a play of t at at, heard for heardMs so far, 0 when unknown:
// in memory at once, and in the file.
func (g *playLog) add(at time.Time, t media.Track, heardMs int) error {
	g.mu.Lock()
	l := lineOf(at, heardMs, loggedTrack{Track: t})
	g.plays = append(g.plays, loggedPlay{at: at.Unix(), heardMs: clampMs(heardMs), track: g.intern(l.trackLine)})
	g.changes++
	v, done := g.write()
	defer done()
	g.pending = append(g.pending, l.encode()...)
	return g.flush(v)
}

// heard tells that the latest play of the track of id, among the last
// heardReach, sounded for heardMs in all: a heard line amends it, unless
// it is known to have sounded as long already. The plays change in a
// copy, as views of them stay as they were.
func (g *playLog) heard(id string, heardMs int) error {
	g.mu.Lock()
	i := g.latest(id, 0)
	if i < 0 || g.plays[i].heardMs >= clampMs(heardMs) {
		g.mu.Unlock()
		return nil
	}
	plays := slices.Clone(g.plays)
	plays[i].heardMs = clampMs(heardMs)
	g.plays = plays
	g.changes++
	p := plays[i]
	v, done := g.write()
	defer done()
	g.pending = append(g.pending, heardLine{Heard: time.Unix(p.at, 0).Format(time.RFC3339), HeardMs: int(p.heardMs), ID: id}.encode()...)
	return g.flush(v)
}

// remove forgets every play of the track of id, and writes the log anew,
// whole; it returns how many it forgot. Nothing is written when the log
// holds none.
func (g *playLog) remove(id string) (int, error) {
	g.mu.Lock()
	keep := make([]loggedPlay, 0, len(g.plays))
	for _, p := range g.plays {
		if g.tracks[p.track].ID != id {
			keep = append(keep, p)
		}
	}
	gone := len(g.plays) - len(keep)
	if gone == 0 {
		g.mu.Unlock()
		return 0, nil
	}
	g.plays = keep
	g.changes++
	g.rewrites++
	defer g.tell()
	v, done := g.write()
	defer done()
	g.whole = true
	return gone, g.flush(v)
}

// fill makes a new log hold the plays of the history, which is the latest
// first, and writes it whole: once, as the log is made, so that the plays
// counted before there was a log still count, each once. While the file
// can't be written, the next play tries again.
func (g *playLog) fill(history []Play) error {
	g.mu.Lock()
	for _, p := range slices.Backward(history) {
		l := lineOf(p.PlayedAt, 0, loggedTrack{Track: p.Track})
		g.plays = append(g.plays, loggedPlay{at: p.PlayedAt.Unix(), track: g.intern(l.trackLine)})
	}
	g.changes++
	v, done := g.write()
	defer done()
	g.whole = true
	return g.flush(v)
}

// clear forgets every play. While the file can't be written, the next
// play writes it anew, holding only what played since.
func (g *playLog) clear() error {
	g.mu.Lock()
	g.plays, g.tracks, g.byKey = nil, nil, map[string]int32{}
	g.changes++
	v, done := g.write()
	defer done()
	g.pending, g.torn, g.whole = nil, false, true
	return g.flush(v)
}

// flush writes what the file doesn't hold yet: the lines pending, or the
// whole log, as v holds it.
func (g *playLog) flush(v playsView) error {
	if g.whole {
		if err := g.writeWhole(v.plays, v.tracks); err != nil {
			return err
		}
		g.whole, g.pending, g.torn = false, nil, false
		return nil
	}
	if len(g.pending) == 0 {
		return nil
	}
	var start []byte
	if g.torn {
		start = []byte{'\n'}
	}
	n, err := appendFile(g.path, append(start, g.pending...))
	g.wrote(n-len(start), n >= len(start))
	return err
}

// wrote notes that the first n bytes of the lines pending reached the
// file, after the line break that ended a torn line when ended is set. A
// line cut short stays pending, to be written again after a line break.
func (g *playLog) wrote(n int, ended bool) {
	if !ended {
		return
	}
	n = max(0, min(n, len(g.pending)))
	done := bytes.LastIndexByte(g.pending[:n], '\n') + 1
	g.pending = append([]byte(nil), g.pending[done:]...)
	g.torn = n > done
}

// appendFile appends data to the file at path, and returns how much of it
// was written.
func appendFile(path string, data []byte) (int, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n, err := f.Write(data)
	if err == nil {
		// What was written stays written: a sync that fails loses it only
		// if the system goes down too, and the reader allows for that.
		f.Sync()
	}
	return n, err
}

// writeWhole writes the file anew, holding plays: the old file or the new
// one, whole, whatever happens meanwhile.
func (g *playLog) writeWhole(plays []loggedPlay, tracks []loggedTrack) error {
	if err := os.MkdirAll(filepath.Dir(g.path), 0o755); err != nil {
		return err
	}
	return store.Replace(g.path, 0o600, func(f *os.File) error {
		w := bufio.NewWriter(f)
		for _, p := range plays {
			w.Write(lineOf(time.Unix(p.at, 0), int(p.heardMs), tracks[p.track]).encode())
		}
		return w.Flush()
	})
}
