package main

import (
	"fmt"
	"strconv"
	"strings"
)

// A segment of a path, in the path's own units: a move to a new shape, a
// line or a cubic Bézier curve to its last point, or the close of its shape.
type segment struct {
	op  byte // 'M', 'L', 'C' or 'Z'
	pts []float64
}

// A pather draws a path's segments: vector.Rasterizer is one.
type pather interface {
	MoveTo(x, y float32)
	LineTo(x, y float32)
	CubeTo(x1, y1, x2, y2, x, y float32)
	ClosePath()
}

// trace draws segs into p, each point scaled by scale.
func trace(p pather, segs []segment, scale float64) {
	at := func(v float64) float32 { return float32(v * scale) }
	open := false
	for _, s := range segs {
		switch s.op {
		case 'M':
			if open {
				p.ClosePath()
			}
			p.MoveTo(at(s.pts[0]), at(s.pts[1]))
			open = true
		case 'L':
			p.LineTo(at(s.pts[0]), at(s.pts[1]))
		case 'C':
			p.CubeTo(at(s.pts[0]), at(s.pts[1]), at(s.pts[2]), at(s.pts[3]), at(s.pts[4]), at(s.pts[5]))
		case 'Z':
			p.ClosePath()
			open = false
		}
	}
	if open {
		p.ClosePath()
	}
}

// parsePath reads the data of an SVG path, as Simple Icons writes it, into
// absolute segments: the commands M, L, H, V, C, S and Z, each in capitals,
// absolute, or small, relative to the point before. A command's numbers may
// repeat it, as after a move they draw lines. Quadratic curves and arcs, which
// the icons don't have, are an error.
func parsePath(d string) ([]segment, error) {
	var (
		segs         []segment
		cmd          byte
		x, y, sx, sy float64 // the point now, and the start of the shape
		cx, cy       float64 // the second control point of the curve before
		curved       bool    // whether the segment before is a curve
	)
	r := pathReader{s: d}
	for {
		r.skip()
		if r.done() {
			break
		}
		if c := r.s[r.i]; strings.IndexByte("MmLlHhVvCcSsZz", c) >= 0 {
			cmd = c
			r.i++
		} else if c >= 'A' && c <= 'z' && (c <= 'Z' || c >= 'a') {
			return nil, fmt.Errorf("path command %q at %d isn't drawn", c, r.i)
		} else if cmd == 0 || cmd == 'Z' || cmd == 'z' {
			return nil, fmt.Errorf("a number at %d follows no command", r.i)
		}
		rel := cmd >= 'a'
		dx, dy := 0.0, 0.0
		if rel {
			dx, dy = x, y
		}
		switch cmd | 0x20 {
		case 'z':
			segs = append(segs, segment{op: 'Z'})
			x, y, curved = sx, sy, false
			continue
		case 'm':
			n, err := r.numbers(2)
			if err != nil {
				return nil, err
			}
			x, y = n[0]+dx, n[1]+dy
			sx, sy, curved = x, y, false
			segs = append(segs, segment{op: 'M', pts: []float64{x, y}})
			// Numbers after a move's draw lines.
			cmd = 'L' | (cmd & 0x20)
		case 'l', 'h', 'v':
			want := 2
			if cmd|0x20 != 'l' {
				want = 1
			}
			n, err := r.numbers(want)
			if err != nil {
				return nil, err
			}
			switch cmd | 0x20 {
			case 'l':
				x, y = n[0]+dx, n[1]+dy
			case 'h':
				x = n[0] + dx
			case 'v':
				y = n[0] + dy
			}
			curved = false
			segs = append(segs, segment{op: 'L', pts: []float64{x, y}})
		case 'c', 's':
			want := 6
			if cmd|0x20 == 's' {
				want = 4
			}
			n, err := r.numbers(want)
			if err != nil {
				return nil, err
			}
			var x1, y1 float64
			if cmd|0x20 == 'c' {
				x1, y1, n = n[0]+dx, n[1]+dy, n[2:]
			} else if x1, y1 = x, y; curved {
				// The first control point mirrors the curve before's second.
				x1, y1 = 2*x-cx, 2*y-cy
			}
			cx, cy = n[0]+dx, n[1]+dy
			x, y, curved = n[2]+dx, n[3]+dy, true
			segs = append(segs, segment{op: 'C', pts: []float64{x1, y1, cx, cy, x, y}})
		}
	}
	return segs, nil
}

// pathReader reads the numbers of an SVG path's data.
type pathReader struct {
	s string
	i int
}

func (r *pathReader) done() bool { return r.i >= len(r.s) }

// skip passes the spaces and commas before the next command or number.
func (r *pathReader) skip() {
	for r.i < len(r.s) && strings.IndexByte(" \t\r\n,", r.s[r.i]) >= 0 {
		r.i++
	}
}

// numbers reads n numbers. A number ends where one can't go on: at a sign
// that isn't its exponent's, or at a second point, so "-.5.5-1" is three.
func (r *pathReader) numbers(n int) ([]float64, error) {
	out := make([]float64, 0, n)
	for range n {
		r.skip()
		start, dot, exp := r.i, false, false
		if r.i < len(r.s) && (r.s[r.i] == '-' || r.s[r.i] == '+') {
			r.i++
		}
	scan:
		for r.i < len(r.s) {
			switch c := r.s[r.i]; {
			case c >= '0' && c <= '9':
			case c == '.' && !dot && !exp:
				dot = true
			case (c == 'e' || c == 'E') && !exp && r.i > start:
				exp = true
				if r.i+1 < len(r.s) && (r.s[r.i+1] == '-' || r.s[r.i+1] == '+') {
					r.i++
				}
			default:
				break scan
			}
			r.i++
		}
		v, err := strconv.ParseFloat(r.s[start:r.i], 64)
		if err != nil {
			return nil, fmt.Errorf("path number at %d: %w", start, err)
		}
		out = append(out, v)
	}
	return out, nil
}
