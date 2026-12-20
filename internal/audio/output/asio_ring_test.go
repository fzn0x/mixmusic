package output

import "testing"

func TestASIOBufferFrames(t *testing.T) {
	for _, c := range []struct {
		name                                            string
		least, most, preferred, granularity, rate, want int
	}{
		// 10 ms or more: the driver's own choice.
		{"preferred", 64, 4096, 512, -1, 48000, 512},
		{"preferred long", 64, 8192, 4096, -1, 48000, 4096},
		{"preferred of 10 ms", 32, 2048, 441, 1, 44100, 441},
		// Shorter: the least of its sizes that lasts 10 ms.
		{"powers of two", 64, 4096, 128, -1, 48000, 512},
		{"powers of two from 48", 48, 6144, 96, -1, 48000, 768},
		{"steps", 32, 2048, 64, 32, 48000, 480},
		{"steps past", 30, 2048, 60, 32, 48000, 510},
		{"higher rate", 64, 4096, 256, -1, 192000, 2048},
		// None that long: its largest.
		{"too short", 64, 256, 128, -1, 48000, 256},
		{"steps too short", 32, 300, 64, 64, 48000, 288},
		// One size only.
		{"fixed", 256, 256, 256, 0, 48000, 256},
		// A preferred size out of its range.
		{"preferred above", 64, 1024, 9999, -1, 48000, 1024},
		{"no least", 0, 0, 0, 0, 48000, 1},
	} {
		if got := asioBufferFrames(c.least, c.most, c.preferred, c.granularity, c.rate); got != c.want {
			t.Errorf("%s: asioBufferFrames(%d, %d, %d, %d, %d) = %d, want %d",
				c.name, c.least, c.most, c.preferred, c.granularity, c.rate, got, c.want)
		}
	}
}

func TestASIOBlocks(t *testing.T) {
	for _, c := range []struct{ frames, rate, want int }{
		{480, 48000, 4},
		{512, 48000, 4},
		{2048, 48000, 2},
		{64, 48000, 30},
		{441, 44100, 4},
	} {
		if got := asioBlocks(c.frames, c.rate); got != c.want {
			t.Errorf("asioBlocks(%d, %d) = %d, want %d", c.frames, c.rate, got, c.want)
		}
	}
}

func TestBlockRing(t *testing.T) {
	r := newBlockRing(3, 2)
	if r.front() != nil || r.queued() != 0 {
		t.Fatal("a new ring isn't empty")
	}
	for i := range 3 {
		b := r.next()
		if b == nil {
			t.Fatalf("no room for block %d", i)
		}
		b[0], b[1] = byte(i), byte(i)
		r.push()
	}
	if r.next() != nil || r.queued() != 3 {
		t.Fatal("a full ring has room")
	}
	for i := range 5 {
		b := r.front()
		if b == nil || b[0] != byte(i) {
			t.Fatalf("block %d = %v", i, b)
		}
		r.pop()
		n := r.next()
		n[0] = byte(i + 3)
		r.push()
	}
}
