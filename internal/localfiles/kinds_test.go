package localfiles

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestKinds takes the files of each kind the engine plays, 20 extensions
// of any case, and offers them to the Open dialog without their dots; it
// leaves the others.
func TestKinds(t *testing.T) {
	takes := []string{"a.mp3", "a.flac", "a.APE", "a.ogg", "a.oga", "a.opus", "a.m4a", "a.M4B", "a.mp4", "a.3gp", "a.3ga", "a.aac",
		"a.wav", "a.wave", "a.aif", "a.AIFF", "a.aifc", "a.webm", "a.weba", "a.mka"}
	for _, path := range takes {
		if !Plays(path) {
			t.Errorf("%s isn't taken", path)
		}
	}
	for _, path := range []string{"a.wma", "a.mkv", "a.txt", "a", "a.mp3.part"} {
		if Plays(path) {
			t.Errorf("%s is taken", path)
		}
	}
	exts := Extensions()
	if len(exts) != len(takes) {
		t.Errorf("%d extensions: %q", len(exts), exts)
	}
	seen := map[string]bool{}
	for _, e := range exts {
		if strings.HasPrefix(e, ".") || !Plays("a."+e) || seen[e] {
			t.Errorf("the extension %q", e)
		}
		seen[e] = true
	}
}

// TestLosslessKinds takes Apple Lossless, AIFF and Monkey's Audio as
// lossless, as FLAC and WAV: a song's best copy is one of them, before a
// lossy one of a higher bitrate, as their extensions tell until their
// audio is read.
func TestLosslessKinds(t *testing.T) {
	for path, want := range map[string]Facts{"a.aif": {Codec: "PCM"}, "a.aiff": {Codec: "PCM"}, "a.AIFC": {Codec: "PCM"},
		"a.ape": {Codec: "APE"}, "a.aac": {Codec: "AAC"}, "a.m4b": {Codec: "AAC"}, "a.3gp": {Codec: "AAC"}, "a.webm": {Codec: "Opus"}, "a.mka": {Codec: "Opus"}} {
		if got := guessFacts(path); got != want {
			t.Errorf("%s: %+v, want %+v", path, got, want)
		}
	}
	alac := Copy{Path: "/music/b.m4a", Facts: Facts{Codec: "ALAC", SampleRate: 44100, BitDepth: 16}, Bitrate: 700}
	aiff := Copy{Path: "/music/c.aiff", Facts: Facts{Codec: "PCM", SampleRate: 44100, BitDepth: 16}, Bitrate: 1411}
	aac := Copy{Path: "/music/a.m4a", Facts: Facts{Codec: "AAC", SampleRate: 48000}, Bitrate: 1500}
	ape := Copy{Path: "/music/d.ape", Facts: Facts{Codec: "APE", SampleRate: 44100, BitDepth: 16}, Bitrate: 600}
	if !alac.Lossless() || !aiff.Lossless() || !ape.Lossless() || aac.Lossless() {
		t.Error("ALAC, AIFF and Monkey's Audio aren't lossless, or AAC is")
	}
	got := []Copy{aac, ape, alac, aiff}
	slices.SortFunc(got, compareCopies)
	if got[0].Path != aiff.Path || got[1].Path != alac.Path || got[2].Path != ape.Path {
		t.Errorf("the order is %v", paths(got))
	}
}

// TestScanMoreKinds reads the files of the kinds the library took in
// 0.5.14, beside those it took before.
func TestScanMoreKinds(t *testing.T) {
	ti := newIndex(t)
	names := []string{"old.mp3", "lossless.m4a", "book.m4b", "voice.3gp", "memo.3ga", "radio.aac", "studio.aif", "studio2.aiff",
		"studio3.aifc", "clip.webm", "clip.weba", "live.mka", "skip.mkv", "skip.wma"}
	for i, name := range names {
		ti.write(t, name, strings.TrimSuffix(name, filepath.Ext(name))+"|Someone|||"+string(rune('1'+i%9)), time.Hour)
	}
	if n := ti.scan(t); n != len(names)-2 {
		t.Errorf("read %d files, want %d", n, len(names)-2)
	}
	if st := ti.Status(); st.Tracks != len(names)-2 {
		t.Errorf("status %+v", st)
	}
}
