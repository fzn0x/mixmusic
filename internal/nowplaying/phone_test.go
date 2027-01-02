package nowplaying

import (
	"io"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/phoneaudio"
)

// fakeSession is a phone's media session, as internal/phoneaudio's: it
// keeps what it was shown, and asks as the test tells it.
type fakeSession struct {
	mu      sync.Mutex
	ask     func(phoneaudio.Command, time.Duration)
	shown   []phoneaudio.NowPlaying
	clears  int
	closed  bool
	stopped bool // the subscription closed
	// words are those it was told, and said how many of them by each Show.
	words []Words
	said  []int
}

func (f *fakeSession) SetWords(w Words) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.words = append(f.words, w)
}

func (f *fakeSession) Listen(ask func(phoneaudio.Command, time.Duration)) io.Closer {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ask = ask
	return closerFunc(func() error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.stopped = true
		f.ask = nil
		return nil
	})
}

func (f *fakeSession) Show(info phoneaudio.NowPlaying) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.shown = append(f.shown, info)
	f.said = append(f.said, len(f.words))
	return nil
}

func (f *fakeSession) Clear() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clears++
}

func (f *fakeSession) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}

// press has the phone's controls ask command.
func (f *fakeSession) press(command phoneaudio.Command, position time.Duration) {
	f.mu.Lock()
	ask := f.ask
	f.mu.Unlock()
	if ask != nil {
		ask(command, position)
	}
}

type closerFunc func() error

func (f closerFunc) Close() error { return f() }

// TestPhoneControls passes on to the player what the phone's controls
// ask, a seek with its position, and nothing of what it doesn't know.
func TestPhoneControls(t *testing.T) {
	f := &fakeSession{}
	var got []Request
	c := openPhone(f, func(r Request) { got = append(got, r) })
	for _, cmd := range []phoneaudio.Command{
		phoneaudio.CommandPlay, phoneaudio.CommandPause, phoneaudio.CommandToggle,
		phoneaudio.CommandNext, phoneaudio.CommandPrevious, "rewind",
	} {
		f.press(cmd, 0)
	}
	f.press(phoneaudio.CommandSeek, 83*time.Second)
	want := []Request{{Command: Play}, {Command: Pause}, {Command: Toggle}, {Command: Next}, {Command: Previous},
		{Command: Seek, Position: 83 * time.Second}}
	if !slices.Equal(got, want) {
		t.Errorf("asked %+v, want %+v", got, want)
	}
	c.close()
	if !f.stopped || !f.closed || f.clears != 1 {
		t.Errorf("closed: subscription %v, session %v, cleared %d times, want all once", f.stopped, f.closed, f.clears)
	}
	f.press(phoneaudio.CommandPlay, 0)
	if len(got) != len(want) {
		t.Error("asked after the controls closed")
	}
}

// TestPhoneControlsShow shows the track on the phone with where it is now,
// its cover and its rate, and again only as what the phone shows changes:
// not for a second's progress, which the phone moves on by itself, nor the
// volume. Nothing clears it.
func TestPhoneControlsShow(t *testing.T) {
	f := &fakeSession{}
	c := openPhone(f, func(Request) {})
	at := time.Now().Add(-2 * time.Second)
	info := &Info{ID: "a", Title: "Song", Artists: []string{"One", "Two"}, Album: "Album", Artwork: "https://x/a.jpg",
		Cover: []byte("jpeg"), Duration: 3 * time.Minute, Position: 10 * time.Second, At: at, Playing: true, Volume: 0.5}
	c.show(info)
	if len(f.shown) != 1 {
		t.Fatalf("shown %d times, want once", len(f.shown))
	}
	s := f.shown[0]
	if s.Title != "Song" || !slices.Equal(s.Artists, []string{"One", "Two"}) || s.Album != "Album" ||
		string(s.Cover) != "jpeg" || s.Duration != 3*time.Minute || !s.Playing || s.Rate != 1 {
		t.Errorf("shown %+v", s)
	}
	if s.Position < 12*time.Second || s.Position > 13*time.Second {
		t.Errorf("position %v, want about 12s: 10s two seconds ago", s.Position)
	}

	// A second on, and another volume: nothing new for the phone.
	next := *info
	next.Position, next.At, next.Volume = 13*time.Second, at.Add(3*time.Second), 0.8
	c.show(&next)
	if len(f.shown) != 1 {
		t.Errorf("shown again for a second's progress and the volume: %+v", f.shown[1:])
	}
	// Paused, then at another speed, then sought: each shows.
	paused := next
	paused.Playing = false
	c.show(&paused)
	faster := paused
	faster.Rate = 1.5
	c.show(&faster)
	sought := faster
	sought.Position = time.Minute
	c.show(&sought)
	if len(f.shown) != 4 {
		t.Fatalf("shown %d times, want 4: paused, faster and sought", len(f.shown))
	}
	if f.shown[1].Playing || f.shown[2].Rate != 1.5 || f.shown[3].Position != time.Minute {
		t.Errorf("shown %+v", f.shown[1:])
	}
	c.show(nil)
	if f.clears != 1 {
		t.Errorf("cleared %d times for nothing playing, want once", f.clears)
	}
	// After it, the same track shows again.
	c.show(&sought)
	if len(f.shown) != 5 {
		t.Error("the track didn't show again after nothing played")
	}
}

// TestPhoneControlsWaiting shows a track that comes to wait for the network,
// as Android stays in the foreground for it (#1590), and one paused while it
// waited, which it doesn't: neither plays.
func TestPhoneControlsWaiting(t *testing.T) {
	f := &fakeSession{}
	c := openPhone(f, func(Request) {})
	info := &Info{ID: "a", Title: "Song", Duration: 3 * time.Minute, Position: 10 * time.Second, At: time.Now(), Playing: true}
	c.show(info)
	waiting := *info
	waiting.Playing, waiting.Waiting = false, true
	c.show(&waiting)
	paused := waiting
	paused.Waiting = false
	c.show(&paused)
	if len(f.shown) != 3 {
		t.Fatalf("shown %d times, want 3: playing, waiting and paused", len(f.shown))
	}
	if s := f.shown[1]; s.Playing || !s.Waiting {
		t.Errorf("waiting: playing %v, waiting %v", s.Playing, s.Waiting)
	}
	if s := f.shown[2]; s.Playing || s.Waiting {
		t.Errorf("paused: playing %v, waiting %v", s.Playing, s.Waiting)
	}
}

// TestPhoneControlsLine shows the line sung in the place of the artist or
// of the title, or beside both, with the cover as it was, and the plain text
// again when there is no line.
func TestPhoneControlsLine(t *testing.T) {
	f := &fakeSession{}
	c := openPhone(f, func(Request) {})
	cover := []byte{1, 2, 3}
	info := Info{ID: "1", Title: "Song", Artists: []string{"Ann"}, Album: "Album", Artwork: "https://i/1", Cover: cover,
		Duration: time.Minute, At: time.Now(), Playing: true}
	c.show(&info)
	line := info
	line.Line = "Paper kites"
	c.show(&line)
	title := line
	title.LineIn = LineInTitle
	c.show(&title)
	same := title
	c.show(&same) // nothing new
	apart := line
	apart.LineIn = LineApart
	c.show(&apart)
	next := apart
	next.Line = "Over the quay"
	c.show(&next)
	gap := apart
	gap.Line = ""
	c.show(&gap)
	if len(f.shown) != 6 {
		t.Fatalf("%d shows, want 6", len(f.shown))
	}
	for i, want := range []struct {
		title   string
		artists []string
		line    string
	}{
		{"Song", []string{"Ann"}, ""}, {"Song", []string{"Paper kites"}, ""}, {"Paper kites", []string{"Ann"}, ""},
		// Beside them, both stay the song's (#1814).
		{"Song", []string{"Ann"}, "Paper kites"}, {"Song", []string{"Ann"}, "Over the quay"}, {"Song", []string{"Ann"}, ""},
	} {
		got := f.shown[i]
		if got.Title != want.title || !slices.Equal(got.Artists, want.artists) || got.Line != want.line || got.Album != "Album" || !slices.Equal(got.Cover, cover) {
			t.Errorf("show %d: %q by %q, the line %q, album %q, cover %v", i, got.Title, got.Artists, got.Line, got.Album, got.Cover)
		}
	}
}

// TestPhoneControlsWords tells the phone the words of its controls before
// what plays, and again as they change, with something shown or not (#1921).
func TestPhoneControlsWords(t *testing.T) {
	f := &fakeSession{}
	c := OpenPhone(f, func(Request) {})
	en := Words{Channel: "Playback", Previous: "Previous", Play: "Play", Pause: "Pause", Next: "Next"}
	id := Words{Channel: "Pemutaran", Previous: "Sebelumnya", Play: "Putar", Pause: "Jeda", Next: "Berikutnya"}
	until := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
			f.mu.Lock()
			done := ok()
			f.mu.Unlock()
			if done {
				return
			}
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		t.Fatalf("%s: told %+v, shown %+v", what, f.words, f.shown)
	}
	c.SetWords(en)
	c.Show(&Info{ID: "a", Title: "Song", Playing: true})
	until("a song", func() bool { return len(f.shown) == 1 })
	if !slices.Equal(f.words, []Words{en}) || f.said[0] != 1 {
		t.Errorf("told %+v, %d of them by the song", f.words, f.said[0])
	}
	c.SetWords(id)
	until("another language", func() bool { return slices.Equal(f.words, []Words{en, id}) })
	c.SetWords(id) // nothing new
	c.Show(nil)
	until("nothing plays", func() bool { return f.clears == 1 })
	c.SetWords(en)
	until("a language chosen with nothing shown", func() bool { return slices.Equal(f.words, []Words{en, id, en}) })
	c.Close()
	if len(f.shown) != 1 {
		t.Errorf("shown %d times, want once", len(f.shown))
	}
}

// TestPhoneWidget hands the phone's session what Android's home screen widget
// draws (#1924): the song, its cover once it comes, paused, kept by a private
// session, and nothing once none is loaded. A second's progress hands it
// nothing.
func TestPhoneWidget(t *testing.T) {
	f := &fakeSession{}
	c := openPhone(f, func(Request) {})
	song := Info{ID: "a", Title: "Song", Artists: []string{"One", "Two"}, Duration: 3 * time.Minute, At: time.Now(), Playing: true}
	c.show(&song)
	covered := song
	covered.Artwork, covered.Cover = "https://x/a.jpg", []byte("jpeg")
	c.show(&covered)
	later := covered
	later.Position, later.At = covered.Position+time.Second, covered.At.Add(time.Second)
	c.show(&later)
	paused := later
	paused.Playing = false
	c.show(&paused)
	private := paused
	private.NotKept = true
	c.show(&private)

	want := []struct {
		cover            string
		playing, notKept bool
	}{{"", true, false}, {"jpeg", true, false}, {"jpeg", false, false}, {"jpeg", false, true}}
	if len(f.shown) != len(want) {
		t.Fatalf("shown %d times, want %d: the song, its cover, paused and private", len(f.shown), len(want))
	}
	for i, w := range want {
		s := f.shown[i]
		if s.Title != "Song" || !slices.Equal(s.Artists, song.Artists) || string(s.Cover) != w.cover ||
			s.Playing != w.playing || s.NotKept != w.notKept {
			t.Errorf("shown %d: %+v, want %+v", i, s, w)
		}
	}
	c.show(nil)
	if f.clears != 1 {
		t.Errorf("cleared %d times with nothing loaded, want once", f.clears)
	}
}
