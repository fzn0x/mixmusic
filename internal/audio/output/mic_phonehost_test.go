package output

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"

	"github.com/fzn0x/mixmusic/internal/phoneaudio"
)

// fakePhoneMic is a phone's microphone that hands over what a test feeds.
type fakePhoneMic struct {
	rate   int
	heard  func([]byte)
	err    error
	closed int
}

func (f *fakePhoneMic) Open(rate int, heard func([]byte)) error {
	f.rate, f.heard = rate, heard
	return f.err
}

func (f *fakePhoneMic) Close() error { f.closed++; return nil }

func samples(v ...float32) []byte {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(x))
	}
	return b
}

// TestHearPhone: the microphone opens at Rate, its bytes come as float32
// mono, and none comes once Stop returned, which closes it once.
func TestHearPhone(t *testing.T) {
	m := &fakePhoneMic{}
	var got []float32
	h, err := hearPhone(m, func(f []float32) { got = append(got, f...) })
	if err != nil {
		t.Fatal(err)
	}
	if m.rate != Rate {
		t.Errorf("rate %d, want %d", m.rate, Rate)
	}
	m.heard(samples(0.5, -0.25))
	h.Stop()
	h.Stop()
	m.heard(samples(1))
	if len(got) != 2 || got[0] != 0.5 || got[1] != -0.25 {
		t.Errorf("heard %v", got)
	}
	if m.closed != 1 {
		t.Errorf("closed %d times, want 1", m.closed)
	}
}

// TestHearPhoneErrors: the module's errors are the microphone's own.
func TestHearPhoneErrors(t *testing.T) {
	for _, c := range []struct{ in, want error }{
		{phoneaudio.ErrMicrophoneRefused, ErrMicrophoneRefused},
		{phoneaudio.ErrMicrophoneBusy, ErrMicrophoneBusy},
		{phoneaudio.ErrNoMicrophone, ErrNoMicrophone},
		{errors.ErrUnsupported, ErrNoMicrophone},
	} {
		m := &fakePhoneMic{err: c.in}
		if _, err := hearPhone(m, func([]float32) {}); !errors.Is(err, c.want) || !microphoneError(err) {
			t.Errorf("%v: got %v, want %v", c.in, err, c.want)
		}
		if m.closed != 1 {
			t.Errorf("%v: microphone left open", c.in)
		}
	}
	other := errors.New("other")
	if _, err := hearPhone(&fakePhoneMic{err: other}, nil); microphoneError(err) {
		t.Errorf("got %v", err)
	}
}
