package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/localfiles"
)

// TestCopyFormatOfLosslessKinds names a copy of Apple Lossless as ALAC,
// and the PCM of an AIFF file as AIFF, by its file's name, as that of a
// WAV file is WAV.
func TestCopyFormatOfLosslessKinds(t *testing.T) {
	for _, c := range []struct {
		cp   localfiles.Copy
		want string
	}{
		{localfiles.Copy{Path: "/music/a.m4a", Facts: localfiles.Facts{Codec: "ALAC", SampleRate: 44100, BitDepth: 16}}, "ALAC · 16-bit · 44.1 kHz"},
		{localfiles.Copy{Path: "/music/a.ape", Facts: localfiles.Facts{Codec: "APE", SampleRate: 44100, BitDepth: 16}}, "APE · 16-bit · 44.1 kHz"},
		{localfiles.Copy{Path: "/music/a.AIFF", Facts: localfiles.Facts{Codec: "PCM", SampleRate: 96000, BitDepth: 24}}, "AIFF · 24-bit · 96 kHz"},
		{localfiles.Copy{Path: "/music/a.aif", Facts: localfiles.Facts{Codec: "PCM"}}, "AIFF"},
		{localfiles.Copy{Path: "/music/a.wav", Facts: localfiles.Facts{Codec: "PCM", SampleRate: 48000, BitDepth: 16}}, "WAV · 16-bit · 48 kHz"},
	} {
		if got := copyFormat(c.cp); got != c.want {
			t.Errorf("%s: %q, want %q", c.cp.Path, got, c.want)
		}
	}
}
