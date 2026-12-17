package output

// The microphone of phones and tablets, apart from the system it sits on
// (#1305): hearing is internal/phoneaudio's Microphone, which hands over
// float32 mono samples in pieces of about 10 ms. This file has no build
// tag, so that a fake microphone tests it on any computer.

import (
	"encoding/binary"
	"errors"
	"math"
	"sync"

	"github.com/fzn0x/mixmusic/internal/phoneaudio"
)

// phoneMic is the part of phoneaudio.Microphone that hearing needs.
type phoneMic interface {
	Open(rate int, heard func(samples []byte)) error
	Close() error
}

// phoneHearing is a Hearing of a phone's microphone.
type phoneHearing struct {
	mic  phoneMic
	mu   sync.Mutex
	done bool
}

// hearPhone opens mic at Rate and passes what it hears to write as float32
// mono, which write must not block on.
func hearPhone(mic phoneMic, write func([]float32)) (Hearing, error) {
	h := &phoneHearing{mic: mic}
	err := mic.Open(Rate, func(b []byte) {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.done {
			return
		}
		out := make([]float32, len(b)/4)
		for i := range out {
			out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
		}
		write(out)
	})
	if err != nil {
		mic.Close()
		return nil, phoneMicError(err)
	}
	return h, nil
}

// Stop stops delivering samples, so that none reaches write once it
// returns, and closes the microphone.
func (h *phoneHearing) Stop() {
	h.mu.Lock()
	was := h.done
	h.done = true
	h.mu.Unlock()
	if !was {
		h.mic.Close()
	}
}

func (h *phoneHearing) Err() error { return nil }

// phoneMicError maps the module's errors to the microphone's own.
func phoneMicError(err error) error {
	switch {
	case errors.Is(err, phoneaudio.ErrMicrophoneRefused):
		return ErrMicrophoneRefused
	case errors.Is(err, phoneaudio.ErrMicrophoneBusy):
		return ErrMicrophoneBusy
	case errors.Is(err, phoneaudio.ErrNoMicrophone), errors.Is(err, errors.ErrUnsupported):
		return ErrNoMicrophone
	}
	return err
}
