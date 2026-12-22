package usbaudio

import (
	"reflect"
	"slices"
	"testing"
)

func TestReadUnit(t *testing.T) {
	cs := func(b ...byte) []byte { return desc(typeCSInterface, b...) }
	for _, c := range []struct {
		name string
		v    Version
		d    []byte
		want []int
	}{
		{"mixer", V1, cs(0x04, 7, 2, 5, 6, 2, 3, 0, 0, 0, 0), []int{5, 6}},
		{"selector", V2, cs(0x05, 7, 2, 5, 6, 3, 0), []int{5, 6}},
		{"V1 processing", V1, cs(0x07, 7, 1, 0, 1, 5, 2, 3, 0, 0, 1, 1, 0), []int{5}},
		{"V1 extension", V1, cs(0x08, 7, 0, 0, 2, 5, 6, 2, 3, 0, 0, 1, 1, 0), []int{5, 6}},
		{"V2 effect", V2, cs(0x07, 7, 1, 0, 5, 0, 0, 0, 0, 0), []int{5}},
		{"V2 processing", V2, cs(0x08, 7, 1, 0, 1, 5, 2, 3, 0, 0, 0, 0, 0, 0), []int{5}},
		{"V2 extension", V2, cs(0x09, 7, 0, 0, 1, 5, 2, 3, 0, 0, 0, 0, 0), []int{5}},
		{"V2 rate converter", V2, cs(0x0D, 7, 5, 8, 9, 0), []int{5}},
		{"no pins", V2, cs(0x05, 7, 0, 0, 0), []int{}},
		{"V1 has no 0x09", V1, cs(0x09, 7, 0, 0, 1, 5, 2, 3, 0, 0, 0, 0, 0), nil},
		{"pins past its end", V2, cs(0x05, 7, 4, 5, 6), nil},
		{"a pin past its end", V2, cs(0x05, 7, 3, 5, 6), nil},
		{"no room for its pins", V2, cs(0x09, 7, 0), nil},
		{"no room for its source", V2, cs(0x07, 7, 0), nil},
		{"no ID", V2, cs(0x05), nil},
	} {
		u, ok := readUnit(c.v, c.d)
		if ok != (c.want != nil) || ok && (u.ID != 7 || !slices.Equal(u.Sources, c.want)) {
			t.Errorf("%s: %+v, %v; want sources %v", c.name, u, ok, c.want)
		}
	}
	// As Parse reads them: the ProDigy CUBE's selector, of what it records.
	if got, want := parsed(t, "prodigy-cube.txt").Configs[0].Functions[0].Units, []Unit{{11, []int{14, 5}}}; !reflect.DeepEqual(got, want) {
		t.Errorf("ProDigy CUBE: units %+v; want %+v", got, want)
	}
}
