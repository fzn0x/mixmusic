package localfiles

import (
	"path/filepath"
	"strings"
)

// kinds are the kinds of files the library takes, by their extensions:
// those of the formats the engine plays, each with the codec such a file
// mostly holds, as internal/audio names it. This one list is the files a
// scan reads (Plays), those the Open dialog offers and MixMusic opens from
// its command line (Extensions), and the codec of a copy until its audio
// is read (guessFacts).
var kinds = []struct{ ext, codec string }{
	{".mp3", "MP3"},
	{".flac", "FLAC"},
	{".ape", "APE"},
	{".ogg", "Vorbis"}, {".oga", "Vorbis"}, {".opus", "Opus"},
	{".m4a", "AAC"}, {".m4b", "AAC"}, {".mp4", "AAC"}, {".3gp", "AAC"}, {".3ga", "AAC"}, {".aac", "AAC"},
	{".wav", "PCM"}, {".wave", "PCM"}, {".aif", "PCM"}, {".aiff", "PCM"}, {".aifc", "PCM"},
	{".webm", "Opus"}, {".weba", "Opus"}, {".mka", "Opus"},
}

// codecs are the codecs of kinds, by their extensions.
var codecs = func() map[string]string {
	m := make(map[string]string, len(kinds))
	for _, k := range kinds {
		m[k.ext] = k.codec
	}
	return m
}()

// Plays reports whether a file's name is of a kind the library takes.
func Plays(path string) bool { return codecs[strings.ToLower(filepath.Ext(path))] != "" }

// Extensions returns the extensions of the kinds of files the library
// takes, without their dots, as a dialog that opens files filters them.
func Extensions() []string {
	out := make([]string, len(kinds))
	for i, k := range kinds {
		out[i] = k.ext[1:]
	}
	return out
}
