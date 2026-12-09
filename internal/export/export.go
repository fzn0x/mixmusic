// Package export writes copies of tracks to a folder the user chose, to
// take them to a phone or another player: named "Artist - Title", with
// their tags, cover and lyrics in each file, in the folder chosen or in
// folders by artist, album or playlist (Place). A copy made before, of
// the same name, title, artists and length, stays as it is. The files
// they're copied from stay as they are.
//
// A download's audio keeps its format: an M4A file gets its tags as
// internal/tagwrite writes them, and Opus in WebM, which carries no tags
// other players read, becomes Ogg Opus, packet for packet
// (tagwrite.RemuxWebM), but for the stretches Track.Leave leaves out. A
// file on this computer goes as it is, with its own tags and cover, as
// internal/tagwrite writes them when the user edits them. A copy of a
// download carries its lyrics, in its tags and, when asked, in a .lrc file
// beside it (Track.LRC).
package export

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // the covers' kinds, which turn to JPEG
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "golang.org/x/image/webp"

	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/tags"
	"github.com/fzn0x/mixmusic/internal/tagwrite"
)

// Track is a track to copy: its file, and what the copy is to tell of
// itself.
type Track struct {
	// Path is the file the copy is made of.
	Path string
	// Artists and Title name the copy.
	Artists []string
	Title   string
	// Tags are the copy's tags, Tags.Cover its cover, which Cover makes of
	// an image of any kind. They're written whole: an empty field leaves
	// the copy without it.
	Tags tagwrite.Tags
	// AsIs copies the file as it is, its tags too: a file on this
	// computer, whose tags are the user's.
	AsIs bool
	// Leave, when set, returns the stretches of the audio of a download
	// of Opus in WebM that the copy leaves out, of the length of its audio
	// (tagwrite.Remux): M4A copies keep theirs, as their sample tables
	// aren't written anew.
	Leave func(length time.Duration) []tagwrite.Cut
	// LRC writes beside the copy a .lrc file of Tags.Lyrics, named as the
	// copy is (#679), for apps and devices that read only such files: the
	// words' times, where the lyrics have them, go in it alone. The stretches
	// Leave leaves out are left out of it too. An .lrc file of that name
	// already there stays as it is. A file on this computer, copied as it is,
	// gets none.
	LRC bool
	// Folders are the folders in the one chosen that the copy goes in, as
	// Place gives them: none puts it in the folder chosen.
	Folders []string
	// Name, when set, is the copy's name without its extension, as Place
	// gives it, in place of Name's.
	Name string
	// Length is how long the track plays, and Probe tells how long a file
	// plays: with both, a file of the copy's very name whose tags tell its
	// title and artists, and which plays as long as the copy would, give
	// or take lengthSlack, less what Leave leaves out, is taken for a copy
	// made before, and stays as it is (#550). Without, a copy of its own is
	// written beside it.
	Length time.Duration
	Probe  func(io.ReadSeeker) (time.Duration, error)
}

// lengthSlack is how much longer or shorter than a copy a file of its name
// may play to be taken for it.
const lengthSlack = 2 * time.Second

// Copy is what Put made of a track: the file that holds it, and whether
// it was there already, of an export before.
type Copy struct {
	Path  string
	There bool
	// LRC is the .lrc file written beside the copy, "" for none, and LRCErr
	// why it couldn't be written: the copy is there all the same.
	LRC    string
	LRCErr error
}

// Write writes a copy of t to dir, as Put does, and returns its path.
func Write(dir string, t Track) (string, error) {
	c, err := Put(dir, t)
	return c.Path, err
}

// Put writes a copy of t to its folders in dir, named as Name names it,
// or t.Name, and numbered when a file of that name is there, unless that
// file is the copy, of an export before (Track.Length): it stays then. It
// writes the copy beside, under another name, and gives it its own once
// it's whole: a failure leaves nothing behind.
func Put(dir string, t Track) (Copy, error) {
	src, err := os.Open(t.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Copy{}, errors.New("its file isn't there any more")
		}
		return Copy{}, err
	}
	defer src.Close()
	var left []tagwrite.Cut // what the remux leaves out, which the lyrics follow
	if leave := t.Leave; leave != nil {
		t.Leave = func(length time.Duration) []tagwrite.Cut {
			left = leave(length)
			return left
		}
	}
	ext, write, err := how(src, t)
	if err != nil {
		return Copy{}, err
	}
	for _, f := range t.Folders {
		dir = filepath.Join(dir, safe(f))
	}
	if len(t.Folders) > 0 {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return Copy{}, err
		}
	}
	name := t.Name
	if name == "" {
		name = Name(t.Artists, t.Title)
	}
	if there := filepath.Join(dir, name+ext); t.made(there, ext == ".opus" && tagwrite.IsWebM(src)) {
		c := Copy{Path: there, There: true}
		c.LRC, c.LRCErr = t.writeLRC(there, left)
		return c, nil
	}
	path, err := claim(dir, name, ext)
	if err != nil {
		return Copy{}, err
	}
	err = store.Replace(path, 0o644, func(out *os.File) error {
		if _, err := src.Seek(0, io.SeekStart); err != nil {
			return err
		}
		return write(out, src)
	})
	if err != nil {
		os.Remove(path)
		return Copy{}, err
	}
	c := Copy{Path: path}
	c.LRC, c.LRCErr = t.writeLRC(path, left)
	return c, nil
}

// writeLRC writes the .lrc file of t's lyrics beside the copy at path, as
// Track.LRC asks, with the stretches left out of them, unless one is there,
// and returns its path: "" for none.
func (t Track) writeLRC(path string, left []tagwrite.Cut) (string, error) {
	if !t.LRC || t.AsIs || t.Tags.Lyrics == nil {
		return "", nil
	}
	text := t.Tags.Lyrics.Without(tagwrite.Spans(left)).FileLRC()
	if text == "" {
		return "", nil
	}
	lrc := strings.TrimSuffix(path, filepath.Ext(path)) + ".lrc"
	if _, err := os.Lstat(lrc); err == nil {
		return "", nil
	}
	if err := store.WriteFile(lrc, []byte(text)); err != nil {
		return "", err
	}
	return lrc, nil
}

// made reports whether the file at path is the copy of t, of an export
// before: its tags tell t's title and artists, and it plays as long as
// the copy would, give or take lengthSlack, less what Leave leaves out of
// a remux of WebM.
func (t Track) made(path string, remux bool) bool {
	if t.Length <= 0 || t.Probe == nil {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	tg, err := tags.Read(f)
	if err != nil || !sameWords(tg.Title, t.Title) || !sameArtists(tg.Artists, t.Artists) {
		return false
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return false
	}
	length, err := t.Probe(f)
	if err != nil || length <= 0 {
		return false
	}
	want := t.Length
	if remux && t.Leave != nil {
		for _, c := range t.Leave(t.Length) {
			want -= c.To - c.From
		}
	}
	return (length - want).Abs() <= lengthSlack
}

// sameWords reports whether a and b say the same, whatever their case and
// the spaces around them.
func sameWords(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

// sameArtists reports whether a file's artists are a track's: the same
// names, in the same order, or the same names joined in one, as some
// taggers write them.
func sameArtists(file, track []string) bool {
	clean := func(names []string) []string {
		var out []string
		for _, n := range names {
			if n = strings.TrimSpace(n); n != "" {
				out = append(out, n)
			}
		}
		return out
	}
	file, track = clean(file), clean(track)
	if len(file) == len(track) {
		same := true
		for i := range file {
			same = same && sameWords(file[i], track[i])
		}
		if same {
			return true
		}
	}
	return len(track) > 0 && sameWords(strings.Join(file, ", "), strings.Join(track, ", "))
}

// how tells how t's file src is copied: the extension of the copy, and
// what writes it.
func how(src io.ReadSeeker, t Track) (string, func(w io.Writer, src io.ReadSeeker) error, error) {
	asIs := func(w io.Writer, src io.ReadSeeker) error {
		_, err := io.Copy(w, src)
		return err
	}
	own := strings.ToLower(filepath.Ext(t.Path))
	if t.AsIs {
		return own, asIs, nil
	}
	if tagwrite.IsWebM(src) {
		return ".opus", func(w io.Writer, src io.ReadSeeker) error {
			return tagwrite.RemuxWebMWith(w, src, t.Tags, tagwrite.All|tagwrite.Lyrics, tagwrite.Remux{Leave: t.Leave})
		}, nil
	}
	kind, err := tagwrite.KindOf(src)
	switch {
	case errors.Is(err, tagwrite.ErrUnsupported):
		return own, asIs, nil
	case err != nil:
		return "", nil, err
	}
	ext := map[tagwrite.Kind]string{tagwrite.MP3: ".mp3", tagwrite.AAC: ".aac", tagwrite.FLAC: ".flac", tagwrite.Opus: ".opus",
		tagwrite.Vorbis: ".ogg", tagwrite.MP4: ".m4a"}[kind]
	if kind == tagwrite.MP4 && (own == ".mp4" || own == ".m4b") {
		ext = own
	}
	return ext, func(w io.Writer, src io.ReadSeeker) error {
		return tagwrite.Rewrite(w, src, t.Tags, tagwrite.All|tagwrite.Lyrics)
	}, nil
}

// Cover makes the cover of a copy of an image: as it is when it's a JPEG
// or PNG image that tagwrite takes, else, as the downloads keep WebP
// covers, as a JPEG image of it. An image it can't read is an error.
func Cover(data []byte) (*tagwrite.Picture, error) {
	if mime, err := tagwrite.CoverType(data); err == nil {
		return &tagwrite.Picture{MIME: mime, Data: data}, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("a cover MixMusic can't read: %w", err)
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 90}); err != nil {
		return nil, err
	}
	if b.Len() > tagwrite.MaxCover {
		return nil, tagwrite.ErrCover
	}
	return &tagwrite.Picture{MIME: "image/jpeg", Data: b.Bytes()}, nil
}
