package app

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/recognize"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// fakeRecognizer names songs as answer says, keeping the clips sent.
type fakeRecognizer struct {
	mu     sync.Mutex
	answer func(n int) (recognize.Song, error)
	clips  [][]byte
}

func (f *fakeRecognizer) Name() string { return "Fake" }
func (f *fakeRecognizer) Key() string  { return "k" }

func (f *fakeRecognizer) Identify(_ context.Context, clip []byte) (recognize.Song, error) {
	f.mu.Lock()
	f.clips = append(f.clips, clip)
	n := len(f.clips)
	f.mu.Unlock()
	return f.answer(n)
}

func (f *fakeRecognizer) sent() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.clips)
}

// fakeHearing is a capture that hears a tone, a tenth of a second at a
// time, as fast as it can.
type fakeHearing struct {
	stop chan struct{}
	done chan struct{}
}

func (h *fakeHearing) Stop() {
	close(h.stop)
	<-h.done
}

func (h *fakeHearing) Err() error { return nil }

func hearTone(write func([]float32)) (output.Hearing, error) {
	h := &fakeHearing{stop: make(chan struct{}), done: make(chan struct{})}
	chunk := make([]float32, 2*output.Rate/10)
	for i := 0; i < len(chunk); i += 2 {
		v := float32(0.3 * math.Sin(2*math.Pi*440*float64(i/2)/output.Rate))
		chunk[i], chunk[i+1] = v, v
	}
	go func() {
		defer close(h.done)
		for {
			select {
			case <-h.stop:
				return
			default:
			}
			write(chunk)
			time.Sleep(time.Millisecond)
		}
	}()
	return h, nil
}

// identifyApp is a quiet app with a key of a fake service, which never
// reaches the credential store, and whose captures hear a tone.
func identifyApp(t *testing.T, svc *fakeRecognizer) *App {
	t.Helper()
	a := newQuietApp(t, nil)
	st := a.identifier()
	st.keys = &secretStore{key: identifySecret, keep: newKeeper()}
	wasService, wasCapture := serviceOf, captureSystem
	serviceOf = func(IdentifyKey, string) recognize.Service { return svc }
	captureSystem = hearTone
	t.Cleanup(func() { serviceOf, captureSystem = wasService, wasCapture })
	if err := a.SetIdentifyKey(IdentifyKey{Service: IdentifyAudD, Token: "token-1234"}); err != nil {
		t.Fatal(err)
	}
	return a
}

// waitTake waits for the take that runs to end.
func waitTake(t *testing.T, a *App) IdentifyTake {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if tk := a.IdentifyState(); !tk.Running {
			return tk
		}
	}
	t.Fatal("the take didn't end")
	return IdentifyTake{}
}

// waitKept waits for the history to hold n songs, and returns it: a take
// ends before the song it named is kept, which writes identified.json.
func waitKept(t *testing.T, a *App, n int) []Identified {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if h := a.Identified(); len(h) >= n {
			return h
		}
	}
	h := a.Identified()
	t.Fatalf("the history holds %+v, not %d songs", h, n)
	return h
}

func TestIdentifyKeyCleaned(t *testing.T) {
	for _, c := range []struct {
		in   IdentifyKey
		want error
	}{
		{IdentifyKey{Service: IdentifyAudD, Token: "  "}, ErrNoIdentifyKey},
		{IdentifyKey{Service: IdentifyACRCloud, Host: "evil.example", AccessKey: "k", AccessSecret: "s"}, recognize.ErrHost},
		{IdentifyKey{Service: IdentifyACRCloud, Host: "identify-eu-west-1.acrcloud.com", AccessKey: "k"}, ErrNoIdentifyKey},
		{IdentifyKey{Service: "shazam", Token: "x"}, ErrNoIdentifyKey},
	} {
		if _, err := c.in.cleaned(); !errors.Is(err, c.want) {
			t.Errorf("%+v: got %v, want %v", c.in, err, c.want)
		}
	}
	got, err := IdentifyKey{Service: IdentifyACRCloud, Host: " https://identify-eu-west-1.acrcloud.com/ ", AccessKey: " k ", AccessSecret: "s", Token: "x"}.cleaned()
	if err != nil || got != (IdentifyKey{Service: IdentifyACRCloud, Host: "identify-eu-west-1.acrcloud.com", AccessKey: "k", AccessSecret: "s"}) {
		t.Errorf("got %+v, %v", got, err)
	}
}

// TestIdentifyKeyKept: the key goes to the credential store, and the
// settings show its service and its last characters alone.
func TestIdentifyKeyKept(t *testing.T) {
	a := identifyApp(t, &fakeRecognizer{})
	if got := a.IdentifyKeyStatus(); got != (IdentifyKeyStatus{Service: IdentifyAudD, Hint: "1234"}) {
		t.Errorf("status %+v", got)
	}
	keep := a.identifier().keys.keep.(*fakeKeeper)
	if _, ok := keep.kept[identifySecret]; !ok {
		t.Error("the key isn't in the credential store")
	}
	if err := a.ClearIdentifyKey(); err != nil {
		t.Fatal(err)
	}
	if got := a.IdentifyKeyStatus(); got.Service != "" {
		t.Errorf("status %+v once cleared", got)
	}
	if err := a.IdentifyStart(settings.IdentifyComputer, ""); !errors.Is(err, ErrNoIdentifyKey) {
		t.Errorf("a take without a key: %v", err)
	}
}

// TestIdentifyComputer: a take of this computer names the song, keeps it
// in the history, and keeps the source as the last one.
func TestIdentifyComputer(t *testing.T) {
	svc := &fakeRecognizer{answer: func(n int) (recognize.Song, error) {
		if n == 1 {
			return recognize.Song{}, &recognize.Error{Kind: recognize.NoMatch, Service: "Fake"}
		}
		return recognize.Song{Title: "Hello", Artist: "Adele"}, nil
	}}
	a := identifyApp(t, svc)
	if err := a.IdentifyStart(settings.IdentifyComputer, ""); err != nil {
		t.Fatal(err)
	}
	tk := waitTake(t, a)
	if tk.Err != nil || tk.Found == nil || tk.Found.Song.Title != "Hello" || tk.Found.Song.Service != "Fake" ||
		tk.Found.Source != settings.IdentifyComputer {
		t.Fatalf("took %+v", tk)
	}
	if svc.sent() != 2 {
		t.Errorf("sent %d clips", svc.sent())
	}
	h := waitKept(t, a, 1)
	if len(h) != 1 || h[0].ID != tk.Found.ID {
		t.Fatalf("history %+v", h)
	}
	if got := a.settings.Get().Identify.Source; got != settings.IdentifyComputer {
		t.Errorf("the source kept is %q", got)
	}
	// The history survives a new run.
	data, err := os.ReadFile(filepath.Join(a.opts.DataDir, "identified.json"))
	if err != nil || len(data) == 0 {
		t.Errorf("identified.json: %v", err)
	}
}

// TestIdentifyNoHistory: with Keep a history off, a song named isn't kept.
func TestIdentifyNoHistory(t *testing.T) {
	svc := &fakeRecognizer{answer: func(int) (recognize.Song, error) { return recognize.Song{Title: "Hello"}, nil }}
	a := identifyApp(t, svc)
	if _, err := (&Preferences{a}).Update(func(s *settings.Settings) { s.Identify.History = false }); err != nil {
		t.Fatal(err)
	}
	a.IdentifyStart(settings.IdentifyComputer, "")
	if tk := waitTake(t, a); tk.Found == nil || len(a.Identified()) != 0 {
		t.Errorf("took %+v, kept %d", tk, len(a.Identified()))
	}
}

// TestIdentifyCancel: a take cancelled tells no error.
func TestIdentifyCancel(t *testing.T) {
	svc := &fakeRecognizer{}
	a := identifyApp(t, svc)
	// A capture that hears nothing yet.
	captureSystem = func(write func([]float32)) (output.Hearing, error) {
		h := &fakeHearing{stop: make(chan struct{}), done: make(chan struct{})}
		go func() {
			<-h.stop
			close(h.done)
		}()
		return h, nil
	}
	a.IdentifyStart(settings.IdentifyComputer, "")
	a.IdentifyCancel()
	if tk := waitTake(t, a); tk.Err != nil || tk.Found != nil || svc.sent() != 0 {
		t.Errorf("took %+v after %d clips", tk, svc.sent())
	}
}

// TestIdentifyCaptureFails: a capture that can't start says why.
func TestIdentifyCaptureFails(t *testing.T) {
	a := identifyApp(t, &fakeRecognizer{})
	captureSystem = func(func([]float32)) (output.Hearing, error) { return nil, output.ErrNoSoundServer }
	a.IdentifyStart(settings.IdentifyComputer, "")
	tk := waitTake(t, a)
	if !errors.Is(tk.Err, output.ErrNoSoundServer) || recognize.KindOf(tk.Err) != recognize.Capture {
		t.Fatalf("took %+v", tk)
	}
	if IdentifyErrorText(tk.Err, tk.Source) == "" {
		t.Error("no words say why")
	}
}

// TestIdentifyFile: a take of a file sends 12 seconds from 30 seconds in,
// then from its middle.
func TestIdentifyFile(t *testing.T) {
	svc := &fakeRecognizer{answer: func(int) (recognize.Song, error) {
		return recognize.Song{}, &recognize.Error{Kind: recognize.NoMatch, Service: "Fake"}
	}}
	a := identifyApp(t, svc)
	path := filepath.Join(t.TempDir(), "song.wav")
	if err := os.WriteFile(path, toneWAV(100), 0o644); err != nil {
		t.Fatal(err)
	}
	a.IdentifyStart(settings.IdentifyFile, path)
	tk := waitTake(t, a)
	if recognize.KindOf(tk.Err) != recognize.NoMatch || svc.sent() != 2 {
		t.Fatalf("took %+v after %d clips", tk, svc.sent())
	}
	// 12 seconds, but for the moment the resampler holds back.
	for _, clip := range svc.clips {
		if n := len(clip) - 44; n > 2*12*recognize.Rate || n < 2*12*recognize.Rate*99/100 {
			t.Errorf("a clip of %d bytes of sound", n)
		}
	}
	// A file that isn't audio says so.
	bad := filepath.Join(t.TempDir(), "notes.mp3")
	os.WriteFile(bad, []byte("not audio at all"), 0o644)
	a.IdentifyStart(settings.IdentifyFile, bad)
	if tk := waitTake(t, a); recognize.KindOf(tk.Err) != recognize.Capture {
		t.Errorf("took %+v", tk)
	}
}

// toneWAV is a WAV file of seconds of a tone, 48 kHz mono.
func toneWAV(seconds int) []byte {
	n := seconds * 48000
	b := make([]byte, 44+2*n)
	copy(b, "RIFF")
	put32 := func(at int, v uint32) {
		b[at], b[at+1], b[at+2], b[at+3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
	}
	put16 := func(at int, v uint16) { b[at], b[at+1] = byte(v), byte(v>>8) }
	put32(4, uint32(36+2*n))
	copy(b[8:], "WAVEfmt ")
	put32(16, 16)
	put16(20, 1)
	put16(22, 1)
	put32(24, 48000)
	put32(28, 48000*2)
	put16(32, 2)
	put16(34, 16)
	copy(b[36:], "data")
	put32(40, uint32(2*n))
	for i := range n {
		put16(44+2*i, uint16(int16(8000*math.Sin(2*math.Pi*440*float64(i)/48000))))
	}
	return b
}

func TestFileParts(t *testing.T) {
	s := time.Second
	for _, c := range []struct {
		length time.Duration
		want   []time.Duration
	}{
		{0, []time.Duration{30 * s}},
		{60 * s, []time.Duration{30 * s}},           // the middle is the same part, near enough
		{240 * s, []time.Duration{30 * s, 114 * s}}, // then the middle
		{20 * s, []time.Duration{8 * s}},            // the last 12 seconds
		{5 * s, []time.Duration{0}},
	} {
		got := fileParts(c.length)
		if len(got) != len(c.want) {
			t.Errorf("%v: got %v, want %v", c.length, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%v: got %v, want %v", c.length, got, c.want)
			}
		}
	}
}

// TestIdentifiedHistory deletes a song, then clears them.
func TestIdentifiedHistory(t *testing.T) {
	a := identifyApp(t, &fakeRecognizer{})
	h := a.identifier().history
	h.Update(func(v *[]Identified) error {
		*v = []Identified{{ID: "b", Song: recognize.Song{Title: "B"}}, {ID: "a", Song: recognize.Song{Title: "A"}}}
		return nil
	})
	if err := a.DeleteIdentified("b"); err != nil {
		t.Fatal(err)
	}
	if got := a.Identified(); len(got) != 1 || got[0].ID != "a" {
		t.Errorf("after the delete: %+v", got)
	}
	if err := a.ClearIdentified(); err != nil {
		t.Fatal(err)
	}
	if got := a.Identified(); len(got) != 0 {
		t.Errorf("after the clear: %+v", got)
	}
}

// TestIdentifyErrorText says each kind of failure in words of its own.
func TestIdentifyErrorText(t *testing.T) {
	seen := map[string]bool{}
	for _, err := range []error{
		ErrNoIdentifyKey,
		&recognize.Error{Kind: recognize.Capture, Err: output.ErrRefused},
		&recognize.Error{Kind: recognize.Capture, Err: output.ErrNoSoundServer},
		&recognize.Error{Kind: recognize.Capture, Err: output.ErrNoLoopback},
		&recognize.Error{Kind: recognize.Capture, Err: errors.New("device gone")},
		&recognize.Error{Kind: recognize.Capture},
		&recognize.Error{Kind: recognize.NoMatch},
		&recognize.Error{Kind: recognize.Silence},
		&recognize.Error{Kind: recognize.Busy, Service: "AudD"},
		&recognize.Error{Kind: recognize.Offline, Service: "AudD"},
		&recognize.Error{Kind: recognize.Refused, Service: "AudD"},
		&recognize.Error{Kind: recognize.Limit, Service: "AudD"},
		&recognize.Error{Kind: recognize.Unreadable, Service: "AudD"},
	} {
		text := IdentifyErrorText(err, settings.IdentifyComputer)
		if text == "" || seen[text] {
			t.Errorf("%v: %q", err, text)
		}
		seen[text] = true
	}
	silent := &recognize.Error{Kind: recognize.Silence}
	if IdentifyErrorText(silent, settings.IdentifyMixMusic) == IdentifyErrorText(silent, settings.IdentifyComputer) {
		t.Error("silence says the same of every source")
	}
}
