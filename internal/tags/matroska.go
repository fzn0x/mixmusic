package tags

import (
	"io"
	"slices"

	"github.com/fzn0x/mixmusic/webm"
)

// The tags of a Matroska or WebM file, as .mka and .webm files are: the
// SimpleTags of its Tags, whose names the specification gives in upper
// case, each Tag of a level of what the file holds. TITLE and ARTIST are
// the album's of a Tag of an album's level (50), and the track's of a
// track's (30) or of one of no level, as ffmpeg writes the tags of the
// whole file; PART_NUMBER is the track's number of a track's level, and
// the disc's of a set's (60). ffmpeg writes the title in the Info
// instead, which is read when the Tags give none.

// matroskaKeys are the names of the SimpleTags the tags take, beside
// those of Vorbis comments, which ffmpeg and taggers write too.
var matroskaKeys = map[string]string{
	"PART_NUMBER": "track", "TRACK": "track", "DISC": "disc",
	"DATE_RELEASED": "year", "DATE_RECORDED": "year",
}

// The levels of a Tag: its TargetTypeValue.
const (
	levelTrack = 30
	levelAlbum = 50
	levelSet   = 60
)

// matroska reads the Tags of a Matroska or WebM file, of the file or of
// its tracks, the track's first, then the album's and the set's. Those
// of chapters and attachments, and of the parts of a track, below its
// level, as a movement's, are left out.
func (f *file) matroska(t *Tags) error {
	if _, err := f.r.Seek(0, io.SeekStart); err != nil {
		return err
	}
	r, err := webm.NewReader(f.r)
	if err != nil {
		return nil
	}
	tags, err := r.Tags()
	if err != nil {
		tags = nil
	}
	level := func(tag webm.Tag) int {
		if tag.Level == 0 {
			return levelTrack // ffmpeg's tags of the whole file
		}
		return tag.Level
	}
	slices.SortStableFunc(tags, func(a, b webm.Tag) int { return level(a) - level(b) })
	for _, tag := range tags {
		if tag.Other {
			continue
		}
		switch l := level(tag); {
		case l == levelTrack:
			for _, s := range tag.Simple {
				simpleTag(t, s)
			}
		case l == levelAlbum:
			for _, s := range tag.Simple {
				switch s.Name {
				case "TITLE":
					t.set("album", s.Value)
				case "ARTIST":
					t.set("albumartist", s.Value)
					t.set("artist", s.Value)
				case "PART_NUMBER", "TOTAL_PARTS":
				default:
					simpleTag(t, s)
				}
			}
		case l == levelSet:
			for _, s := range tag.Simple {
				if s.Name == "PART_NUMBER" {
					t.set("disc", s.Value)
				}
			}
		}
	}
	t.set("title", r.Title())
	return nil
}

// simpleTag takes a SimpleTag of a track's level.
func simpleTag(t *Tags, s webm.SimpleTag) {
	switch {
	case matroskaKeys[s.Name] != "":
		t.set(matroskaKeys[s.Name], s.Value)
	case vorbisKeys[s.Name] != "":
		t.set(vorbisKeys[s.Name], s.Value)
	case advisoryKeys[s.Name]:
		t.setAdvisory(s.Name, s.Value)
	case isLyricsKey(s.Name):
		t.setLyrics(s.Name, s.Value)
	}
}
