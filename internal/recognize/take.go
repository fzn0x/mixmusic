package recognize

import (
	"context"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/resample"
)

// Tries are how much sound a take has when it asks the service, each
// time with all the sound so far: the first try comes soon, and those
// after hear more of the song.
var Tries = []time.Duration{4 * time.Second, 8 * time.Second, 12 * time.Second}

// Longest is the most sound a take sends.
const Longest = 12 * time.Second

// late is how long past a try a take waits for its sound before it says
// the source stopped giving any.
const late = 6 * time.Second

// Recording is the sound a take heard, 16 kHz mono, which a source
// writes from its own goroutine as Listen reads it.
type Recording struct {
	mu      sync.Mutex
	samples []float32
	// level is the RMS of the last sound written, for a level meter.
	level float64
	// err is why the source stopped, once it did, and ended is set once
	// the source has no more sound to give.
	err   error
	ended bool
	// more wakes Listen as sound comes, or the source stops.
	more chan struct{}
	// conv turns what Write takes into 16 kHz mono, of rate and channels;
	// mono and out are its buffers.
	conv      *resample.Converter
	channels  int
	mono, out []float32
}

// NewRecording returns a recording of sound of rate and channels, which
// Write takes interleaved and turns into 16 kHz mono.
func NewRecording(rate, channels int) (*Recording, error) {
	r := &Recording{more: make(chan struct{}, 1), channels: max(channels, 1)}
	if rate != Rate {
		conv, err := resample.New(rate, Rate, 1)
		if err != nil {
			return nil, err
		}
		r.conv = conv
	}
	return r, nil
}

// Write adds frames, interleaved, to the recording: it keeps the last
// Longest of them. It doesn't block, but for a moment.
func (r *Recording) Write(frames []float32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ch := r.channels
	n := len(frames) / ch
	if cap(r.mono) < n {
		r.mono = make([]float32, n)
	}
	mono := r.mono[:n]
	for i := range mono {
		var sum float32
		for c := range ch {
			sum += frames[i*ch+c]
		}
		mono[i] = sum / float32(ch)
	}
	r.level = level(mono)
	if r.conv != nil {
		if want := r.conv.MaxOutput(n); cap(r.out) < want {
			r.out = make([]float32, want)
		}
		_, w := r.conv.Process(mono, r.out[:cap(r.out)])
		mono = r.out[:w]
	}
	r.samples = append(r.samples, mono...)
	if keep := int(Longest / time.Second * Rate); len(r.samples) > 2*keep {
		r.samples = append(r.samples[:0], r.samples[len(r.samples)-keep:]...)
	}
	r.poke()
}

// Fail tells the recording its source stopped, for err.
func (r *Recording) Fail(err error) {
	r.mu.Lock()
	if r.err == nil {
		r.err = err
	}
	r.mu.Unlock()
	r.poke()
}

// End tells the recording its source has no more sound to give, as
// MixMusic's own sound while nothing plays: the take asks with what it
// has, rather than wait for more.
func (r *Recording) End() {
	r.mu.Lock()
	r.ended = true
	r.mu.Unlock()
	r.poke()
}

// done returns whether the source ended.
func (r *Recording) done() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ended
}

func (r *Recording) poke() {
	select {
	case r.more <- struct{}{}:
	default:
	}
}

// Level returns the RMS of the sound written last, from 0 to 1.
func (r *Recording) Level() float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return min(r.level, 1)
}

// Heard returns how much sound the recording holds.
func (r *Recording) Heard() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	return time.Duration(len(r.samples)) * time.Second / Rate
}

// failed returns why the source stopped, nil while it gives sound.
func (r *Recording) failed() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.err
}

// Sound returns a copy of the last Longest of the sound, 16 kHz mono.
func (r *Recording) Sound() []float32 {
	s, _ := r.last()
	return s
}

// last returns a copy of the last Longest of the sound, and why the source
// stopped, if it did.
func (r *Recording) last() ([]float32, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.samples
	if keep := int(Longest / time.Second * Rate); len(s) > keep {
		s = s[len(s)-keep:]
	}
	return append([]float32(nil), s...), r.err
}

// Listen asks the service to name the song of the recording as its sound
// comes: at each of Tries, with all the sound so far, until it names it.
// Sound that came before Listen counts: a try that it reaches already
// goes at once, and those it went past go as one. It returns the song, or
// an *Error: Silence when every try was silent, NoMatch when the service
// knew no song of those that weren't, Capture when the source stopped or
// fell behind, or the error of the try that failed.
func (c *Client) Listen(ctx context.Context, r *Recording) (Song, error) {
	return c.listen(ctx, r, Tries)
}

func (c *Client) listen(ctx context.Context, r *Recording, tries []time.Duration) (Song, error) {
	start := c.now()
	heardAny := false
	// tried is how much sound the last try sent.
	var tried time.Duration
	for i, want := range tries {
		if i+1 < len(tries) && r.Heard() >= tries[i+1] {
			continue // the next try has more of it
		}
		ended := false
		for r.Heard() < want && !ended {
			if err := r.failed(); err != nil {
				return Song{}, &Error{Kind: Capture, Err: err}
			}
			if ended = r.done(); ended {
				break
			}
			wait := start.Add(want + late).Sub(c.now())
			if wait <= 0 {
				return Song{}, &Error{Kind: Capture}
			}
			t := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				t.Stop()
				return Song{}, ctx.Err()
			case <-r.more:
			case <-t.C:
			}
			t.Stop()
		}
		heard := r.Heard()
		if heard < minClip || heard <= tried {
			break // a source that ended with no more to send
		}
		tried = heard
		samples, _ := r.last()
		song, err := c.Identify(ctx, samples)
		switch KindOf(err) {
		case 0:
			if err == nil {
				return song, nil
			}
			return Song{}, err
		case Silence:
		case NoMatch:
			heardAny = true
		default:
			return Song{}, err
		}
		if ended {
			break
		}
	}
	if heardAny {
		return Song{}, &Error{Kind: NoMatch, Service: c.svc.Name()}
	}
	return Song{}, &Error{Kind: Silence}
}

// Clips asks the service to name the song of each clip, 16 kHz mono, in
// turn, until it names it, as of the parts of a file: it returns as
// Listen does.
func (c *Client) Clips(ctx context.Context, clips ...[]float32) (Song, error) {
	heardAny := false
	for _, clip := range clips {
		song, err := c.Identify(ctx, clip)
		switch KindOf(err) {
		case 0:
			if err == nil {
				return song, nil
			}
			return Song{}, err
		case Silence:
			continue
		case NoMatch:
			heardAny = true
			continue
		}
		return Song{}, err
	}
	if heardAny {
		return Song{}, &Error{Kind: NoMatch, Service: c.svc.Name()}
	}
	return Song{}, &Error{Kind: Silence}
}
