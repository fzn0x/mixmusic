package audio

import (
	"context"
	"math"
	"strconv"
	"strings"
	"testing"
)

// albumSource is a memSource whose track's loudness, and its album's, are
// known.
type albumSource struct {
	memSource
	lkfs, album float64
}

func (a albumSource) Loudness() (float64, bool)      { return a.lkfs, true }
func (a albumSource) AlbumLoudness() (float64, bool) { return a.album, true }

// albumOpener opens files as fileOpener does, with the loudness of the
// track and of its album a URL tells after #, as "track.webm#-8,-12".
func albumOpener(ctx context.Context, url string, interrupted func() bool) (Source, error) {
	path, measures, measured := strings.Cut(url, "#")
	src, err := fileOpener(ctx, path, interrupted)
	if err != nil || !measured {
		return src, err
	}
	track, album, _ := strings.Cut(measures, ",")
	t, err1 := strconv.ParseFloat(track, 64)
	a, err2 := strconv.ParseFloat(album, 64)
	if err1 != nil || err2 != nil {
		return nil, err1
	}
	return albumSource{src.(memSource), t, a}, nil
}

// TestEngineAlbumLoudness brings a song played within its album to its
// level from its album's loudness, and one played alone from its own.
func TestEngineAlbumLoudness(t *testing.T) {
	want := reference(t, cuesFront)
	for _, c := range []struct {
		album bool
		lkfs  float64
		db    float64
	}{
		{true, -12, -2}, // its album's -12, not its own -8
		{false, -8, -6},
	} {
		dev := &fakeDevice{}
		e := NewEngine(albumOpener, dev.start, newRecorder())
		dev.e = e
		e.master = newSmoother(1, glide, Rate)
		unlimited(e)
		e.SetLoudness(true)
		t.Cleanup(e.Close)
		e.Load(cuesFront+"#-8,-12", Cue{Album: c.album})
		buffered(t, e, 0, ringFrames/2)
		if l := loadedOf(t, e); l.LKFS != c.lkfs || l.Album != c.album || l.Trim != c.db {
			t.Errorf("within its album %v: Loaded %v LKFS, album %v, trim %v; want %v, %v", c.album, l.LKFS, l.Album, l.Trim, c.lkfs, c.db)
		}
		e.Play()
		got := dev.play(t, len(want)/2)
		g := float32(math.Pow(10, c.db/20))
		for i := 2 * fadeFrames; i < len(want); i++ {
			if w := want[i] * g; got[i] != w {
				t.Fatalf("within its album %v: frame %d: %v, want %v", c.album, i/2, got[i], w)
			}
		}
	}
}

// TestEngineLateMeasure plays a track whose loudness isn't known at its
// own level, and glides it to its trim over seconds once a measure tells
// it, as a song that follows another of its album does.
func TestEngineLateMeasure(t *testing.T) {
	want := reference(t, cuesFront)
	e, dev := newMeasuredEngine(t)
	e.Load(cuesFront, Cue{})
	buffered(t, e, 0, ringFrames/2)
	e.Play()
	at := 40 * quantum // the measure comes at the next quantum's start
	if got := dev.play(t, at); got[2*(at-1)] != want[2*(at-1)] {
		t.Fatalf("before its measure: %v, want %v", got[2*(at-1)], want[2*(at-1)])
	}
	e.SetMeasure("nothing that plays", -30, math.NaN())
	e.SetMeasure(cuesFront, -8, math.NaN())
	if l := loadedOf(t, e); !l.Measured || l.LKFS != -8 || l.Trim != -6 || l.Album {
		t.Errorf("Loaded once measured: %+v", l)
	}
	n := min(len(want)/2-at, int(Rate))
	got := dev.play(t, n)
	target := math.Pow(10, -6.0/20)
	for f := range n {
		g := target + (1-target)*math.Exp(-float64(f+1)/(albumGlide*Rate))
		w := float64(want[2*(at+f)])
		if math.Abs(float64(got[2*f])-w*g) > 1e-5*math.Abs(w)+1e-7 {
			t.Fatalf("frame %d after its measure: %v, want %v (a gain of %.4f)", f, got[2*f], w*g, g)
		}
	}
}
