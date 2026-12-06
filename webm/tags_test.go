package webm

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

// tagEl is a Tag of targets, of SimpleTags of names and values in turn.
func tagEl(targets []byte, pairs ...string) []byte {
	children := [][]byte{targets}
	for i := 0; i < len(pairs); i += 2 {
		children = append(children, el(idSimpleTag, strEl(idTagName, pairs[i]), strEl(idTagString, pairs[i+1])))
	}
	return el(idTag, children...)
}

// tagsEl are the Tags of the test files: of the file, of an album, of a
// track and of a chapter, with a nested SimpleTag and a binary one.
var tagsEl = el(idTags,
	tagEl(el(idTargets), "title", "A Song", "ARTIST", "Someone"),
	tagEl(el(idTargets, uintEl(idTargetTypeValue, 50)), "TITLE", "An Album"),
	el(idTag, el(idTargets, uintEl(idTargetTypeValue, 30), uintEl(idTagTrackUID, 7)),
		el(idSimpleTag, strEl(idTagName, "LYRICS"), strEl(idTagString, "la la\nla"),
			el(idSimpleTag, strEl(idTagName, "NESTED"), strEl(idTagString, "x"))),
		el(idSimpleTag, strEl(idTagName, "COVER"), el(0x4485, []byte{1, 2, 3}))),
	tagEl(el(idTargets, uintEl(idTagChapterUID, 3), uintEl(idTagTrackUID, 0)), "TITLE", "Chapter one"),
)

var wantTags = []Tag{
	{Simple: []SimpleTag{{"TITLE", "A Song"}, {"ARTIST", "Someone"}}},
	{Level: 50, Simple: []SimpleTag{{"TITLE", "An Album"}}},
	{Level: 30, Tracks: true, Simple: []SimpleTag{{"LYRICS", "la la\nla"}, {"COVER", ""}}},
	{Other: true, Simple: []SimpleTag{{"TITLE", "Chapter one"}}},
}

// taggedFile is a Matroska file of an Opus track, of two clusters, with
// the Tags tags before the clusters, or after them, where its SeekHead
// points, as ffmpeg writes them.
func taggedFile(front bool, tags []byte) ([]byte, []Packet) {
	var want []Packet
	var clusters [][]byte
	for c := range 2 {
		f := frame(c, 0)
		clusters = append(clusters, el(idCluster, uintEl(idTimestamp, uint64(c*20)), el(idSimpleBlock, block(1, 0, 0x80, f))))
		want = append(want, Packet{Data: f, Time: time.Duration(c) * 20 * time.Millisecond, Keyframe: true})
	}
	info := el(idInfo, uintEl(idTimestampScale, 1_000_000), floatEl(idDuration, 40), strEl(idTitle, "The Info's title"))
	tracks := el(idTracks, opusTrack(1))
	if front {
		return slices.Concat(ebmlHeader("matroska"), el(idSegment, slices.Concat(info, tracks, tags, slices.Concat(clusters...)))), want
	}
	children := [][]byte{seekHead(idInfo, 0, idTracks, 0, idTags, 0), info, tracks}
	children = append(children, clusters...)
	children = append(children, tags)
	offs := offsets(children...)
	children[0] = seekHead(idInfo, offs[1], idTracks, offs[2], idTags, offs[len(offs)-1])
	return slices.Concat(ebmlHeader("matroska"), el(idSegment, children...)), want
}

// TestTags reads the Tags of a file, before its clusters or after them,
// and its DocType and title, as it reads its packets: before, between or
// after them.
func TestTags(t *testing.T) {
	for _, front := range []bool{true, false} {
		file, want := taggedFile(front, tagsEl)
		for at := range len(want) + 1 {
			r, err := NewReader(bytes.NewReader(file))
			if err != nil {
				t.Fatal(err)
			}
			if r.DocType() != "matroska" || r.Title() != "The Info's title" {
				t.Errorf("DocType %q, title %q", r.DocType(), r.Title())
			}
			var got []Packet
			for range at {
				p, err := r.ReadPacket()
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, p)
			}
			tags, err := r.Tags()
			if err != nil || !reflect.DeepEqual(tags, wantTags) {
				t.Errorf("front %v, after %d packets: %+v, %v", front, at, tags, err)
			}
			for {
				p, err := r.ReadPacket()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, p)
			}
			checkPackets(t, got, want)
		}
	}
}

// TestNoTags reads none of a file without Tags, or whose SeekHead points
// at none, and fails Tags that can't be read.
func TestNoTags(t *testing.T) {
	file, _ := testFile(layout{frames: 10, perCluster: 5})
	r, err := NewReader(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if tags, err := r.Tags(); tags != nil || err != nil || r.DocType() != "webm" {
		t.Errorf("%+v, %v, DocType %q", tags, err, r.DocType())
	}
	for _, front := range []bool{true, false} {
		broken, _ := taggedFile(front, el(idTags, []byte{0x73, 0x73, 0x8F, 0x63}))
		r, err = NewReader(bytes.NewReader(broken))
		if err != nil {
			t.Fatal(err)
		}
		if tags, err := r.Tags(); err == nil {
			t.Errorf("front %v: broken Tags read as %+v", front, tags)
		}
	}
}

// TestFFmpegTags reads the tags ffmpeg writes in a Matroska and a WebM
// file, after their clusters, and the title it writes in their Info.
func TestFFmpegTags(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg isn't on the PATH")
	}
	dir := t.TempDir()
	for _, name := range []string{"tagged.mka", "tagged.webm"} {
		path := filepath.Join(dir, name)
		out, err := exec.Command("ffmpeg", "-v", "error", "-nostdin", "-f", "lavfi", "-i", "sine=frequency=440:duration=1:sample_rate=48000",
			"-c:a", "libopus", "-metadata", "title=A made-up title", "-metadata", "artist=Someone", "-metadata", "lyrics=la la", path).CombinedOutput()
		if err != nil {
			t.Fatalf("ffmpeg: %v\n%s", err, out)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		r, err := NewReader(f)
		if err != nil {
			t.Fatal(err)
		}
		tags, err := r.Tags()
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]string{}
		for _, tag := range tags {
			if tag.Tracks || tag.Other {
				continue
			}
			for _, s := range tag.Simple {
				found[s.Name] = s.Value
			}
		}
		// The title goes in the Info.
		if r.Title() != "A made-up title" || found["ARTIST"] != "Someone" || found["LYRICS"] != "la la" {
			t.Errorf("%s: %q, %+v", name, r.Title(), tags)
		}
		want := map[string]string{"tagged.mka": "matroska", "tagged.webm": "webm"}[name]
		if r.DocType() != want {
			t.Errorf("%s: DocType %q", name, r.DocType())
		}
	}
}
