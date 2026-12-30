package main

import "testing"

// TestMiniSize: the mini player's window opens at its shape's size at the
// zoom, with the least and largest every shape shares, the first time it
// opens, where it took its size at 100% and its cover became a strip at
// 125% (#717, #608).
func TestMiniSize(t *testing.T) {
	type size struct{ w, h, minW, minH, maxH int }
	for _, c := range []struct {
		shape string
		z     float64
		want  size
	}{
		{"bar", 1, size{420, 132, 200, 56, 0}},
		{"bar", 1.25, size{525, 165, 250, 70, 0}},
		{"bar", 2, size{840, 264, 400, 112, 0}},
		{"bar", 0.8, size{336, 106, 160, 45, 0}},
		{"bar", 0, size{420, 132, 200, 56, 0}},
		{"", 1, size{420, 132, 200, 56, 0}},
		{"strip", 1, size{360, 64, 200, 56, 0}},
		{"strip", 1.5, size{540, 96, 300, 84, 0}},
		{"card", 1, size{280, 436, 200, 56, 0}},
		{"card", 2, size{560, 872, 400, 112, 0}},
	} {
		var got size
		got.w, got.h, got.minW, got.minH, got.maxH = miniSize(c.shape, c.z)
		if got != c.want {
			t.Errorf("a %s at %v%% opens at %+v, want %+v", c.shape, c.z*100, got, c.want)
		}
	}
}
