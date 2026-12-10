package affinity

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

var epoch = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

// clock is a profile's clock, which the test moves.
type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func (c *clock) add(d time.Duration) { c.at = c.at.Add(d) }

// newTest opens a profile in a folder of the test, at epoch.
func newTest(t *testing.T) (*Profile, *clock) {
	t.Helper()
	p, err := Open(filepath.Join(t.TempDir(), Name))
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{epoch}
	p.now = c.now
	p.pick = func(int) int { return 0 }
	return p, c
}

func tr(title, by string) media.Track {
	return media.Track{ID: "yt:" + title + by, Source: media.SourceYouTube, Title: title,
		Artists: []media.Ref{{ID: "UC" + by, Name: by}}, DurationMs: 200000}
}

// learn counts n plays of songs by artist by, ten minutes apart.
func learn(p *Profile, c *clock, by string, n int) []media.Track {
	var out []media.Track
	for i := 0; i < n; i++ {
		t := tr(fmt.Sprintf("%s %d", by, i), by)
		p.Counted(t)
		out = append(out, t)
		c.add(time.Minute)
	}
	return out
}

func TestScores(t *testing.T) {
	p, c := newTest(t)
	a := tr("A", "X")
	p.Counted(a)
	if got := p.Score(a); got != 1 {
		t.Errorf("a play: %v", got)
	}
	p.Finished(a)
	if got := p.Score(a); got != 3.5 {
		t.Errorf("a full listen: %v", got)
	}
	c.add(Repeat)
	p.Skipped(a)
	if got := p.Score(a); math.Abs(got-1) > 0.01 {
		t.Errorf("an early skip: %v", got)
	}
	b := tr("B", "Y")
	p.Liked(b, true)
	if got := p.Score(b); got != 5 {
		t.Errorf("a like: %v", got)
	}
	p.mu.Lock()
	artist := p.artists["y"].Score
	p.mu.Unlock()
	if artist != 4 {
		t.Errorf("a like's artist: %v", artist)
	}
	p.Liked(b, false)
	if got := p.Score(b); got != 0 {
		t.Errorf("a like taken back: %v", got)
	}
	// Between -8 and +8.
	for i := 0; i < 10; i++ {
		p.Liked(b, true)
	}
	if got := p.Score(b); got != MaxScore {
		t.Errorf("a score past the top: %v", got)
	}
	for i := 0; i < 20; i++ {
		c.add(Repeat)
		p.Skipped(a)
	}
	if got := p.Score(a); got < -MaxScore {
		t.Errorf("a score past the bottom: %v", got)
	}
}

func TestScoresHalve(t *testing.T) {
	p, c := newTest(t)
	a := tr("A", "X")
	p.Liked(a, true)
	c.add(HalfLife)
	if got := p.Score(a); got != 2.5 {
		t.Errorf("after 30 days: %v", got)
	}
	c.add(HalfLife)
	if got := p.Score(a); got != 1.25 {
		t.Errorf("after 60 days: %v", got)
	}
	// The artist stays familiar as its score fades.
	if !p.Known(a.Artists[0]) {
		t.Error("the artist is not familiar once its score faded")
	}
}

func TestRepeatsAddNothing(t *testing.T) {
	p, c := newTest(t)
	a := tr("A", "X")
	p.Counted(a)
	c.add(9 * time.Minute)
	p.Counted(a)
	p.Finished(a)
	c.add(time.Minute)
	p.Finished(a)
	if got, plays := p.Score(a), p.Plays(); got != 3.5 || plays != 1 {
		t.Errorf("repeats within ten minutes: score %v, %d plays", got, plays)
	}
	c.add(Repeat)
	p.Counted(a)
	if got := p.Score(a); got < 4 || p.Plays() != 2 {
		t.Errorf("a play after ten minutes: %v, %d plays", got, p.Plays())
	}
	// One song across its uploads.
	up := tr("A (Official Video)", "X")
	p.Skipped(up)
	if p.Score(a) >= 4 {
		t.Error("an upload's skip is another song's")
	}
}

func TestSkipsRestASong(t *testing.T) {
	p, c := newTest(t)
	a := tr("A", "X")
	p.Skipped(a)
	p.mu.Lock()
	rested := p.songs[songKey(a)].Rest
	p.mu.Unlock()
	if rested != 0 {
		t.Error("one skip rests the song")
	}
	c.add(2 * time.Minute)
	p.Skipped(a)
	p.mu.Lock()
	rested = p.songs[songKey(a)].Rest
	p.mu.Unlock()
	if want := c.at.Add(SkipRest).Unix(); rested != want {
		t.Errorf("two early skips rest it until %d, not %d", want, rested)
	}
	// The second, within ten minutes of the first, added nothing.
	if got := p.Score(a); got != SkipScore {
		t.Errorf("score %v", got)
	}
}

func TestOutcomes(t *testing.T) {
	s := time.Second
	for _, c := range []struct {
		heard, length time.Duration
		full, early   bool
	}{
		{170 * s, 200 * s, true, false},
		{159 * s, 200 * s, false, false},
		{5 * s, 200 * s, false, true},
		{19 * s, 200 * s, false, true},
		{19 * s, 60 * s, false, false}, // under 20 seconds, but over 20%
		{21 * s, 600 * s, false, false},
		{10 * s, 0, false, true}, // no length known
		{0, 200 * s, false, false},
		{0, 0, false, false},
	} {
		if got := IsFull(c.heard, c.length); got != c.full {
			t.Errorf("IsFull(%v, %v) = %v", c.heard, c.length, got)
		}
		if got := IsEarlySkip(c.heard, c.length); got != c.early {
			t.Errorf("IsEarlySkip(%v, %v) = %v", c.heard, c.length, got)
		}
	}
}

func TestEpisodesAndNamelessAreNotLearned(t *testing.T) {
	p, _ := newTest(t)
	ep := tr("Episode", "Show")
	ep.Episode = &media.Episode{}
	p.Counted(ep)
	p.Counted(media.Track{ID: "x"})
	if songs, artists, _ := p.Sizes(); songs != 0 || artists != 0 || p.Plays() != 0 {
		t.Errorf("learned %d songs, %d artists, %d plays", songs, artists, p.Plays())
	}
}

func TestCaps(t *testing.T) {
	p, c := newTest(t)
	p.mu.Lock()
	for i := 0; i < MaxSongs+300; i++ {
		t := tr(fmt.Sprintf("s%d", i), fmt.Sprintf("a%d", i))
		p.bump(t, float64(i%7)-3, 1, c.at)
		if i%50 == 0 {
			p.settle()
		}
	}
	p.settle()
	p.mu.Unlock()
	songs, artists, _ := p.Sizes()
	if songs > MaxSongs || artists > MaxArtists {
		t.Errorf("%d songs, %d artists past the caps", songs, artists)
	}
	if songs < MaxSongs*9/10 || artists < MaxArtists*9/10 {
		t.Errorf("%d songs, %d artists: the caps drop too much", songs, artists)
	}
	for i := 0; i < MaxHidden+10; i++ {
		p.Hide(tr(fmt.Sprintf("h%d", i), "z"))
	}
	if _, _, hidden := p.Sizes(); hidden != MaxHidden {
		t.Errorf("%d hidden songs, not %d", hidden, MaxHidden)
	}
	if p.Hidden(tr("h0", "z")) || !p.Hidden(tr(fmt.Sprintf("h%d", MaxHidden+9), "z")) {
		t.Error("the oldest hidden song is not the one let go")
	}
}

func TestPersists(t *testing.T) {
	p, c := newTest(t)
	learn(p, c, "X", 3)
	p.Hide(tr("Gone", "Y"))
	if err := p.Flush(); err != nil {
		t.Fatal(err)
	}
	again, err := Open(p.path)
	if err != nil {
		t.Fatal(err)
	}
	if again.Plays() != 3 || !again.Hidden(tr("Gone", "Y")) || !again.Known(media.Ref{Name: "X"}) {
		t.Errorf("a reopened profile: %d plays", again.Plays())
	}
	if songs, _, _ := again.Sizes(); songs != 3 {
		t.Errorf("%d songs", songs)
	}
	// A file that doesn't read is kept aside, and the profile starts empty.
	if err := os.WriteFile(p.path, []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	broken, err := Open(p.path)
	if err != nil || broken.Plays() != 0 {
		t.Fatalf("a broken file: %v, %d plays", err, broken.Plays())
	}
	if _, err := os.Stat(p.path + ".broken"); err != nil {
		t.Error("the broken file was not kept aside")
	}
}

func TestWritesOnATimer(t *testing.T) {
	old := saveAfter
	saveAfter = 20 * time.Millisecond
	defer func() { saveAfter = old }()
	p, _ := newTest(t)
	p.Counted(tr("A", "X"))
	for i := 0; i < 100 && !fileExists(p.path); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if !fileExists(p.path) {
		t.Error("the profile was not written after it rested")
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestSeedOnce(t *testing.T) {
	p, _ := newTest(t)
	plays := func(yield func(Play) bool) {
		for i := 0; i < 30; i++ {
			a := tr(fmt.Sprintf("s%d", i%10), "X")
			if !yield(Play{At: epoch.Add(-time.Duration(30-i) * time.Hour), Track: a, Heard: 190 * time.Second}) {
				return
			}
		}
	}
	p.Seed(plays)
	if p.Plays() != 30 || !p.Ready() || !p.Seeded() {
		t.Errorf("seeded: %d plays, ready %v", p.Plays(), p.Ready())
	}
	// Played three times and heard in full each time: 3 plays, 3 full
	// listens, a few hours apart.
	if got := p.Score(tr("s0", "X")); got < 8*0.9 || got > MaxScore {
		t.Errorf("a seeded song's score %v", got)
	}
	p.Seed(plays)
	if p.Plays() != 30 {
		t.Errorf("seeded twice: %d plays", p.Plays())
	}
	p.mu.Lock()
	finished := len(p.finished)
	p.mu.Unlock()
	if finished != 0 {
		t.Error("the plays of the log moved the share of new artists")
	}
}

func TestClearKeepsHidden(t *testing.T) {
	p, c := newTest(t)
	learn(p, c, "X", 25)
	p.Hide(tr("Gone", "Y"))
	p.Clear()
	if p.Plays() != 0 || p.Ready() {
		t.Error("a cleared profile still has plays")
	}
	if songs, artists, hidden := p.Sizes(); songs != 0 || artists != 0 || hidden != 1 {
		t.Errorf("%d songs, %d artists, %d hidden", songs, artists, hidden)
	}
	// Cleared, it is not seeded again from a log that was cleared too.
	p.Seed(func(yield func(Play) bool) { yield(Play{At: epoch, Track: tr("A", "X")}) })
	if p.Plays() != 0 {
		t.Error("a cleared profile was seeded again")
	}
	if n := p.BringBack(); n != 1 || p.Hidden(tr("Gone", "Y")) {
		t.Errorf("BringBack returned %d", n)
	}
}

func TestMerge(t *testing.T) {
	dir := t.TempDir()
	a, ca := newTest(t)
	a.path = filepath.Join(dir, "here.json")
	b, _ := newTest(t)
	b.path = filepath.Join(dir, "theirs.json")
	learn(a, ca, "X", 3)
	cb := &clock{epoch.Add(time.Hour)}
	b.now = cb.now
	learn(b, cb, "Y", 30)
	b.Hide(tr("Gone", "Z"))
	shared := tr("Shared", "Q")
	a.Liked(shared, true)
	b.Skipped(shared)
	for _, p := range []*Profile{a, b} {
		if err := p.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "out.json")
	if err := Merge(a.path, b.path, out); err != nil {
		t.Fatal(err)
	}
	m, err := Open(out)
	if err != nil {
		t.Fatal(err)
	}
	m.now = (&clock{epoch.Add(2 * time.Hour)}).now
	if songs, _, hidden := m.Sizes(); songs != 3+30+1 || hidden != 1 {
		t.Errorf("%d songs, %d hidden", songs, hidden)
	}
	if m.Plays() != 30 {
		t.Errorf("%d plays", m.Plays())
	}
	// The later of the two scores of a song.
	if got := m.Score(shared); got >= 0 {
		t.Errorf("the shared song: %v", got)
	}
	// Either file may be missing.
	if err := Merge(filepath.Join(dir, "none.json"), b.path, filepath.Join(dir, "out2.json")); err != nil {
		t.Error(err)
	}
	if err := Merge(filepath.Join(dir, "none.json"), filepath.Join(dir, "none2.json"), filepath.Join(dir, "out3.json")); err != nil {
		t.Error(err)
	}
}
