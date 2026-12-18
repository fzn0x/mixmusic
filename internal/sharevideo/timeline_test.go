package sharevideo

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/lyrics"
)

const s = time.Second

// synced is lyrics of lines at the times given, in seconds.
func synced(at ...float64) lyrics.Lyrics {
	ly := lyrics.Lyrics{Synced: true}
	for _, a := range at {
		ly.Lines = append(ly.Lines, lyrics.Line{TimeMs: int(a * 1000), Text: "line"})
	}
	return ly
}

func TestOf(t *testing.T) {
	timed := synced(10, 13, 30)
	timed.Lines[1].Words = []lyrics.Word{{Text: "line", StartMs: 13000, EndMs: 15000}}
	glitch := synced(10, 13, 13.2, 16, 20)
	every50 := synced(0, 50, 100, 150, 200, 250)
	cases := []struct {
		name   string
		ly     lyrics.Lyrics
		picked []int
		shift  time.Duration
		length time.Duration
		want   Timeline
	}{
		{
			name: "lines that follow one another make one stretch", ly: synced(10, 13, 16, 20), picked: []int{2, 0, 1},
			want: Timeline{
				Stretches: []Stretch{{10 * s, 20 * s}},
				Lit:       []Lit{{0, 0, 3 * s}, {1, 3 * s, 6 * s}, {2, 6 * s, 10 * s}},
			},
		},
		{
			name: "lines apart are cut out and joined", ly: synced(10, 13, 16, 20), picked: []int{0, 2},
			want: Timeline{
				Stretches: []Stretch{{10 * s, 13 * s}, {16 * s, 20 * s}},
				Lit:       []Lit{{0, 0, 3 * s}, {2, 3 * s, 7 * s}},
			},
		},
		{
			name: "a glitch's time goes to the line before", ly: glitch, picked: []int{0, 1, 2},
			want: Timeline{
				Stretches: []Stretch{{10 * s, 16 * s}},
				Lit:       []Lit{{0, 0, 3200 * time.Millisecond}, {2, 3200 * time.Millisecond, 6 * s}},
			},
		},
		{
			name: "a glitch first is left out", ly: glitch, picked: []int{1, 2},
			want: Timeline{
				Stretches: []Stretch{{13200 * time.Millisecond, 16 * s}},
				Lit:       []Lit{{2, 0, 2800 * time.Millisecond}},
			},
		},
		{
			name: "the video lasts 180 s at most", ly: every50, picked: []int{0, 1, 2, 3, 4},
			want: Timeline{
				Stretches: []Stretch{{0, 180 * s}},
				Lit:       []Lit{{0, 0, 50 * s}, {1, 50 * s, 100 * s}, {2, 100 * s, 150 * s}, {3, 150 * s, 180 * s}},
			},
		},
		{
			name: "times move by the lyrics' shift", ly: synced(10, 13, 16), picked: []int{0, 1}, shift: 500 * time.Millisecond,
			want: Timeline{
				Stretches: []Stretch{{9500 * time.Millisecond, 15500 * time.Millisecond}},
				Lit:       []Lit{{0, 0, 3 * s}, {1, 3 * s, 6 * s}},
			},
		},
		{
			name: "a break after a line's words ends it", ly: timed, picked: []int{1, 2}, length: 40 * s,
			want: Timeline{
				Stretches: []Stretch{{13 * s, 16 * s}, {30 * s, 40 * s}},
				Lit:       []Lit{{1, 0, 3 * s}, {2, 3 * s, 13 * s}},
			},
		},
		{
			name: "the last line lasts a while when nothing tells", ly: synced(10, 13), picked: []int{1},
			want: Timeline{
				Stretches: []Stretch{{13 * s, 19 * s}},
				Lit:       []Lit{{1, 0, 6 * s}},
			},
		},
		{
			name: "lines past the track's end are cut", ly: synced(10, 13), picked: []int{0, 1}, length: 15 * s,
			want: Timeline{
				Stretches: []Stretch{{10 * s, 15 * s}},
				Lit:       []Lit{{0, 0, 3 * s}, {1, 3 * s, 5 * s}},
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Of(c.ly, c.picked, c.shift, c.length)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got  %+v\nwant %+v", got, c.want)
			}
			if got.Length() != got.Lit[len(got.Lit)-1].To {
				t.Fatalf("the video lasts %v, its last line ends at %v", got.Length(), got.Lit[len(got.Lit)-1].To)
			}
		})
	}
}

func TestOfRefuses(t *testing.T) {
	plain := synced(10, 13)
	plain.Synced = false
	if _, err := Of(plain, []int{0}, 0, 0); !errors.Is(err, ErrNotSynced) {
		t.Errorf("plain lyrics: %v", err)
	}
	if _, err := Of(synced(10, 12.9, 13), []int{1}, 0, 0); !errors.Is(err, ErrNoLines) {
		t.Errorf("a glitch alone: %v", err)
	}
	if _, err := Of(synced(10, 13), []int{5, -1}, 0, 0); !errors.Is(err, ErrNoLines) {
		t.Errorf("lines it hasn't: %v", err)
	}
}

func TestLitAt(t *testing.T) {
	tl, err := Of(synced(10, 13, 16, 20), []int{0, 2}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		at   time.Duration
		want int
	}{{-s, 0}, {0, 0}, {2999 * time.Millisecond, 0}, {3 * s, 1}, {6 * s, 1}, {7 * s, 1}, {time.Hour, 1}} {
		if got := tl.LitAt(c.at); got != c.want {
			t.Errorf("LitAt(%v) = %d, want %d", c.at, got, c.want)
		}
	}
	if (Timeline{}).LitAt(0) != -1 {
		t.Error("an empty timeline lights a line")
	}
}

func TestVideoAt(t *testing.T) {
	tl, err := Of(synced(10, 13, 16, 20), []int{0, 2}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		pos  time.Duration
		want time.Duration
		ok   bool
	}{{9 * s, 0, false}, {10 * s, 0, true}, {12 * s, 2 * s, true}, {14 * s, 0, false}, {17 * s, 4 * s, true}, {20 * s, 0, false}} {
		got, ok := tl.VideoAt(c.pos)
		if got != c.want || ok != c.ok {
			t.Errorf("VideoAt(%v) = %v, %v; want %v, %v", c.pos, got, ok, c.want, c.ok)
		}
	}
}
