package webm

import (
	"math"
	"strings"
)

// maxSimpleTags bounds the SimpleTags Tags reads.
const maxSimpleTags = 1024

// Tag is a Tag of a file's Tags: the SimpleTags of what its Targets name.
type Tag struct {
	// Level is the TargetTypeValue of its Targets, as 50 for an album or
	// 30 for a track, or 0 when they give none, which the specification
	// takes as 50, and ffmpeg writes for the tags of the whole file.
	Level int
	// Tracks is set for a tag of particular tracks, by their UIDs, and
	// Other for one of particular chapters, editions or attachments.
	Tracks, Other bool
	// Simple are its SimpleTags, in their order.
	Simple []SimpleTag
}

// SimpleTag is a SimpleTag of a Tag: its name, in upper case, as the
// specification has them, as "TITLE" or "ARTIST", and its value as a
// string.
type SimpleTag struct {
	Name, Value string
}

// Tags reads the Tags of the file, found before its first Cluster or
// where its SeekHeads point, as ffmpeg writes them after the clusters:
// none when it has none. The SimpleTags within a SimpleTag, and those of
// binary values, are left out. It leaves the Reader where it was.
func (r *Reader) Tags() ([]Tag, error) {
	resume := r.src.offset()
	defer r.src.seekTo(resume)
	at := r.tagsAt
	if at < 0 {
		off, err := r.lookup(idTags)
		if err != nil {
			return nil, err
		}
		at = off
	}
	if at < 0 {
		return nil, nil
	}
	b, err := r.loadElement(at, idTags)
	if err != nil {
		return nil, err
	}
	var tags []Tag
	count := 0
	err = eachChild(b, func(id uint32, data []byte) error {
		if id != idTag {
			return nil
		}
		var t Tag
		err := eachChild(data, func(id uint32, data []byte) error {
			switch id {
			case idTargets:
				return parseTargets(data, &t)
			case idSimpleTag:
				if count >= maxSimpleTags {
					return nil
				}
				var st SimpleTag
				err := eachChild(data, func(id uint32, data []byte) error {
					switch id {
					case idTagName:
						st.Name = strings.ToUpper(readString(data))
					case idTagString:
						st.Value = readString(data)
					}
					return nil
				})
				if err == nil && st.Name != "" {
					t.Simple = append(t.Simple, st)
					count++
				}
				return err
			}
			return nil
		})
		if err != nil {
			return err
		}
		tags = append(tags, t)
		return nil
	})
	return tags, err
}

// parseTargets reads the Targets of a Tag: its level, and what it names.
// A UID of 0 names every track, as the whole file.
func parseTargets(b []byte, t *Tag) error {
	return eachChild(b, func(id uint32, data []byte) error {
		var err error
		var v uint64
		switch id {
		case idTargetTypeValue:
			v, err = readUint(data)
			t.Level = int(min(v, math.MaxInt32))
		case idTagTrackUID:
			v, err = readUint(data)
			t.Tracks = t.Tracks || v != 0
		case idTagEditionUID, idTagChapterUID, idTagAttachmentUID:
			v, err = readUint(data)
			t.Other = t.Other || v != 0
		}
		return err
	})
}
