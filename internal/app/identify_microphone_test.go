package app

import (
	"context"
	"errors"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/recognize"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// fakeMicrophone stands in for the system's microphone: each capture
// writes level's tone, mono, a tenth of a second at a time, as fast as it
// can, and it counts the captures opened and stopped.
type fakeMicrophone struct {
	level           float32
	opened, stopped atomic.Int32
	// asked counts the checks of the permission, which refused refuses.
	asked   atomic.Int32
	refused error
}

func (m *fakeMicrophone) open(write func([]float32)) (output.Hearing, error) {
	m.opened.Add(1)
	h := &fakeHearing{stop: make(chan struct{}), done: make(chan struct{})}
	chunk := make([]float32, output.Rate/10)
	for i := range chunk {
		chunk[i] = m.level * float32(math.Sin(2*math.Pi*440*float64(i)/output.Rate))
	}
	go func() {
		defer close(h.done)
		defer m.stopped.Add(1)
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

func (m *fakeMicrophone) allowed(context.Context) error {
	m.asked.Add(1)
	return m.refused
}

// microphoneApp is identifyApp whose microphone is mic.
func microphoneApp(t *testing.T, svc *fakeRecognizer, mic *fakeMicrophone) *App {
	t.Helper()
	a := identifyApp(t, svc)
	wasCapture, wasAllowed := captureMicrophone, microphoneAllowed
	captureMicrophone, microphoneAllowed = mic.open, mic.allowed
	t.Cleanup(func() { captureMicrophone, microphoneAllowed = wasCapture, wasAllowed })
	return a
}

// TestIdentifyMicrophone: a take of the microphone asks for the
// permission, hears the room, names the song, keeps the microphone as the
// source, and closes the microphone once it named it.
func TestIdentifyMicrophone(t *testing.T) {
	svc := &fakeRecognizer{answer: func(int) (recognize.Song, error) {
		return recognize.Song{Title: "Hello", Artist: "Adele"}, nil
	}}
	mic := &fakeMicrophone{level: 0.3}
	a := microphoneApp(t, svc, mic)
	if err := a.IdentifyStart(settings.IdentifyMicrophone, ""); err != nil {
		t.Fatal(err)
	}
	tk := waitTake(t, a)
	if tk.Err != nil || tk.Found == nil || tk.Found.Song.Title != "Hello" || tk.Found.Source != settings.IdentifyMicrophone {
		t.Fatalf("took %+v", tk)
	}
	if mic.asked.Load() != 1 || mic.opened.Load() != 1 || mic.stopped.Load() != 1 {
		t.Errorf("asked %d, opened %d, stopped %d", mic.asked.Load(), mic.opened.Load(), mic.stopped.Load())
	}
	if got := a.settings.Get().Identify.Source; got != settings.IdentifyMicrophone {
		t.Errorf("the source kept is %q", got)
	}
	if h := waitKept(t, a, 1); len(h) != 1 || h[0].Source != settings.IdentifyMicrophone {
		t.Errorf("history %+v", h)
	}
	// About 4 seconds of the mono sound, 16 kHz.
	if n := len(svc.clips[0]) - 44; n < 2*4*recognize.Rate*9/10 || n > 2*int(recognize.Longest/time.Second)*recognize.Rate {
		t.Errorf("a clip of %d bytes of sound", n)
	}
}

// TestIdentifyMicrophoneRefused: a microphone the system keeps from
// MixMusic never opens, and the sheet says so, with Open settings where
// the system has a page of it.
func TestIdentifyMicrophoneRefused(t *testing.T) {
	svc := &fakeRecognizer{}
	mic := &fakeMicrophone{level: 0.3, refused: output.ErrMicrophoneRefused}
	a := microphoneApp(t, svc, mic)
	a.IdentifyStart(settings.IdentifyMicrophone, "")
	tk := waitTake(t, a)
	if !errors.Is(tk.Err, output.ErrMicrophoneRefused) || mic.opened.Load() != 0 || svc.sent() != 0 {
		t.Fatalf("took %+v, opened %d, sent %d", tk, mic.opened.Load(), svc.sent())
	}
	if got := IdentifyMicrophoneSettings(tk.Err, tk.Source); got != microphonePage {
		t.Errorf("Open settings offered: %v", got)
	}
	if IdentifyMicrophoneSettings(tk.Err, settings.IdentifyComputer) {
		t.Error("Open settings offered for this computer's sound")
	}
}

// TestIdentifyMicrophoneCancel: Cancel closes the microphone, and tells
// no error.
func TestIdentifyMicrophoneCancel(t *testing.T) {
	svc := &fakeRecognizer{}
	// The take waits for sound that never comes.
	mic := &fakeMicrophone{}
	a := microphoneApp(t, svc, mic)
	captureMicrophone = func(func([]float32)) (output.Hearing, error) {
		mic.opened.Add(1)
		h := &fakeHearing{stop: make(chan struct{}), done: make(chan struct{})}
		go func() {
			<-h.stop
			mic.stopped.Add(1)
			close(h.done)
		}()
		return h, nil
	}
	a.IdentifyStart(settings.IdentifyMicrophone, "")
	for deadline := time.Now().Add(10 * time.Second); mic.opened.Load() == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the microphone never opened")
		}
	}
	a.IdentifyCancel()
	tk := waitTake(t, a)
	if tk.Err != nil || tk.Found != nil || svc.sent() != 0 || mic.stopped.Load() != 1 {
		t.Errorf("took %+v after %d clips, stopped %d", tk, svc.sent(), mic.stopped.Load())
	}
}

// TestIdentifyMicrophoneSilent: a microphone that hears nothing, as one
// muted, says it may be muted or blocked, with Open settings where the
// system has a page of it.
func TestIdentifyMicrophoneSilent(t *testing.T) {
	svc := &fakeRecognizer{}
	mic := &fakeMicrophone{}
	a := microphoneApp(t, svc, mic)
	a.IdentifyStart(settings.IdentifyMicrophone, "")
	tk := waitTake(t, a)
	if recognize.KindOf(tk.Err) != recognize.Silence || svc.sent() != 0 || mic.stopped.Load() != 1 {
		t.Fatalf("took %+v after %d clips", tk, svc.sent())
	}
	text := IdentifyErrorText(tk.Err, tk.Source)
	if text == IdentifyErrorText(tk.Err, settings.IdentifyComputer) {
		t.Errorf("a silent microphone says what this computer's silence does: %q", text)
	}
	if got := IdentifyMicrophoneSettings(tk.Err, tk.Source); got != microphonePage {
		t.Errorf("Open settings offered: %v", got)
	}
}

// TestIdentifyMicrophoneErrors: no microphone, one another app holds, and
// one refused each say so in words of their own, and offer no Open
// settings but for the refused one.
func TestIdentifyMicrophoneErrors(t *testing.T) {
	seen := map[string]bool{IdentifyErrorText(&recognize.Error{Kind: recognize.Capture, Err: errors.New("device gone")}, settings.IdentifyMicrophone): true}
	for _, err := range []error{output.ErrNoMicrophone, output.ErrMicrophoneBusy, output.ErrMicrophoneRefused} {
		wrapped := &recognize.Error{Kind: recognize.Capture, Err: err}
		text := IdentifyErrorText(wrapped, settings.IdentifyMicrophone)
		if text == "" || seen[text] {
			t.Errorf("%v: %q", err, text)
		}
		seen[text] = true
		if want := err == output.ErrMicrophoneRefused && microphonePage; IdentifyMicrophoneSettings(wrapped, settings.IdentifyMicrophone) != want {
			t.Errorf("%v: Open settings offered: %v", err, !want)
		}
	}
	// A capture that fails to open says why.
	svc := &fakeRecognizer{}
	a := microphoneApp(t, svc, &fakeMicrophone{})
	captureMicrophone = func(func([]float32)) (output.Hearing, error) { return nil, output.ErrMicrophoneBusy }
	a.IdentifyStart(settings.IdentifyMicrophone, "")
	if tk := waitTake(t, a); !errors.Is(tk.Err, output.ErrMicrophoneBusy) || recognize.KindOf(tk.Err) != recognize.Capture {
		t.Errorf("took %+v", tk)
	}
}

// TestIdentifyMicrophoneBackground: a take that hears the microphone ends
// as the app goes to the background, with no error and the microphone
// closed; one that waits for the permission's dialog goes on, and a take
// of another source is left alone.
func TestIdentifyMicrophoneBackground(t *testing.T) {
	svc := &fakeRecognizer{}
	mic := &fakeMicrophone{}
	a := microphoneApp(t, svc, mic)
	captureMicrophone = func(func([]float32)) (output.Hearing, error) {
		mic.opened.Add(1)
		h := &fakeHearing{stop: make(chan struct{}), done: make(chan struct{})}
		go func() {
			<-h.stop
			mic.stopped.Add(1)
			close(h.done)
		}()
		return h, nil
	}
	// The permission's dialog is open: the app is in the background.
	asking := make(chan struct{})
	release := make(chan struct{})
	microphoneAllowed = func(context.Context) error {
		close(asking)
		<-release
		return nil
	}
	a.IdentifyStart(settings.IdentifyMicrophone, "")
	<-asking
	a.suspended()
	if !a.IdentifyState().Running {
		t.Fatal("the take ended while the permission's dialog was open")
	}
	close(release)
	for deadline := time.Now().Add(10 * time.Second); mic.opened.Load() == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the microphone never opened")
		}
	}
	a.suspended()
	tk := waitTake(t, a)
	if tk.Err != nil || tk.Found != nil || svc.sent() != 0 || mic.stopped.Load() != 1 {
		t.Errorf("took %+v after %d clips, stopped %d", tk, svc.sent(), mic.stopped.Load())
	}
}

// TestIdentifyMicrophoneRefusedPhone: a phone says the microphone is the
// phone's to allow, not a computer's setting.
func TestIdentifyMicrophoneRefusedPhone(t *testing.T) {
	err := &recognize.Error{Kind: recognize.Capture, Err: output.ErrMicrophoneRefused}
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	computer := IdentifyErrorText(err, settings.IdentifyMicrophone)
	onPhone = true
	if phone := IdentifyErrorText(err, settings.IdentifyMicrophone); phone == "" || phone == computer {
		t.Errorf("a phone says %q, a computer %q", phone, computer)
	}
}
