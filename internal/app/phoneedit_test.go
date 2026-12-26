package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/tags"
	"github.com/fzn0x/mixmusic/internal/tagwrite"
)

// fakeEdits is Android's leave to change the songs of other apps: Ask
// gives it as the user answers, and Replace writes the file as the system
// does.
type fakeEdits struct {
	answer   bool
	asked    [][]string
	replaced []string
	// stops says how a call of Replace goes, by its number from 0: "half"
	// writes half the file and fails, "wrong" writes other bytes and
	// succeeds, "fail" writes nothing and fails; others write the file.
	stops map[int]string
	calls int
}

func (f *fakeEdits) Ask(_ context.Context, paths []string) (bool, error) {
	f.asked = append(f.asked, paths)
	return f.answer, nil
}

func (f *fakeEdits) Replace(_ context.Context, path, from string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	f.replaced = append(f.replaced, path)
	n := f.calls
	f.calls++
	switch f.stops[n] {
	case "half":
		os.WriteFile(path, data[:len(data)/2], 0o644)
		return errors.New("the write stopped")
	case "wrong":
		return os.WriteFile(path, append(data[:len(data)-1:len(data)-1], data[len(data)-1]^1), 0o644)
	case "fail":
		return errors.New("the write failed")
	}
	return os.WriteFile(path, data, 0o644)
}

// phoneEditApp is a phone's app holding two songs of the shared storage,
// with the leave edits, nil for a phone without the module.
func phoneEditApp(t *testing.T, edits MediaEdits) (*LocalFiles, string) {
	t.Helper()
	// The copies of an edit go to a folder of the test's own: another run of
	// the tests on this computer has its own in the system's.
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, t.TempDir())
	}
	dir := t.TempDir()
	music := filepath.Join(dir, "Music")
	tagged(t, music, map[string]tagwrite.Tags{
		"One.flac": {Title: "One", Artists: []string{"Ann"}},
		"Two.flac": {Title: "Two", Artists: []string{"Ann"}},
	})
	a, err := New(Options{DataDir: filepath.Join(dir, "data"), CacheDir: filepath.Join(dir, "cache"), Builtin: builtin.FS, Version: "test",
		PhoneMusic: &PhoneMusicOptions{Dir: music}, PhoneEdits: edits})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	a.startLocalFiles()
	l := &LocalFiles{a}
	untilTitles(t, l, "One", "Two")
	return l, music
}

// TestPhoneEditAsksOnce changes the songs of other apps through the
// system's leave (#1237): one prompt for all the songs of an edit, the new
// file written from a copy and put in the song's place.
func TestPhoneEditAsksOnce(t *testing.T) {
	f := &fakeEdits{answer: true}
	l, music := phoneEditApp(t, f)
	ids := []string{trackNamed(t, l, "One").ID, trackNamed(t, l, "Two").ID}
	if err := l.Editable(ids); err != nil {
		t.Fatalf("Editable: %v", err)
	}
	if len(f.asked) != 0 {
		t.Fatalf("checking asked the user: %v", f.asked)
	}
	n, err := l.EditTags(ids, tagwrite.Tags{Album: "Shared"}, tagwrite.Album, nil)
	if err != nil || n != 2 {
		t.Fatalf("EditTags = %d, %v", n, err)
	}
	if len(f.asked) != 1 || len(f.asked[0]) != 2 || len(f.replaced) != 2 {
		t.Fatalf("asked %v, replaced %v: want one prompt for two songs", f.asked, f.replaced)
	}
	data, err := os.Open(filepath.Join(music, "One.flac"))
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	got, err := tags.Read(data)
	if err != nil || got.Album != "Shared" || got.Title != "One" {
		t.Fatalf("the song holds %+v, %v", got, err)
	}
	if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "edit-*")); len(left) != 0 {
		t.Fatalf("copies left behind: %v", left)
	}
}

// TestPhoneEditDenied leaves the songs as they were when the user says no,
// and says why in words.
func TestPhoneEditDenied(t *testing.T) {
	f := &fakeEdits{}
	l, music := phoneEditApp(t, f)
	before, _ := os.ReadFile(filepath.Join(music, "One.flac"))
	n, err := l.EditTags([]string{trackNamed(t, l, "One").ID}, tagwrite.Tags{Title: "Changed"}, tagwrite.Title, nil)
	if n != 0 || !errors.Is(err, tagwrite.ErrNotAllowed) || len(f.replaced) != 0 {
		t.Fatalf("EditTags = %d, %v; replaced %v", n, err, f.replaced)
	}
	after, _ := os.ReadFile(filepath.Join(music, "One.flac"))
	if string(before) != string(after) {
		t.Fatal("the song changed without the user's leave")
	}
}

// TestPhoneEditWithoutModule tells before the dialog opens that a song of
// another app can't be changed, where the system has no leave to ask.
func TestPhoneEditWithoutModule(t *testing.T) {
	l, _ := phoneEditApp(t, nil)
	_, err := l.EditableTags(trackNamed(t, l, "One").ID)
	if !errors.Is(err, tagwrite.ErrNotAllowed) {
		t.Fatalf("EditableTags = %v, want ErrNotAllowed", err)
	}
	if err := l.Editable([]string{trackNamed(t, l, "Two").ID}); !errors.Is(err, tagwrite.ErrNotAllowed) {
		t.Fatalf("Editable = %v, want ErrNotAllowed", err)
	}
}

// TestPhoneEditHalfWrite puts the song back as it was when a write stops
// halfway, and leaves no backup behind.
func TestPhoneEditHalfWrite(t *testing.T) {
	f := &fakeEdits{answer: true, stops: map[int]string{0: "half"}}
	l, music := phoneEditApp(t, f)
	before, _ := os.ReadFile(filepath.Join(music, "One.flac"))
	n, err := l.EditTags([]string{trackNamed(t, l, "One").ID}, tagwrite.Tags{Title: "Changed"}, tagwrite.Title, nil)
	if n != 0 || err == nil {
		t.Fatalf("EditTags = %d, %v", n, err)
	}
	after, _ := os.ReadFile(filepath.Join(music, "One.flac"))
	if !bytes.Equal(before, after) || len(f.replaced) != 2 {
		t.Fatalf("the song isn't as it was (%d of %d bytes), or wasn't put back (%d writes)", len(after), len(before), len(f.replaced))
	}
	if left, _ := filepath.Glob(filepath.Join(l.a.opts.CacheDir, "song-backups", "*")); len(left) != 0 {
		t.Fatalf("backups left behind: %v", left)
	}
}

// TestPhoneEditMismatch puts the song back when what's on the disk isn't
// what was written, though the write said it went well.
func TestPhoneEditMismatch(t *testing.T) {
	f := &fakeEdits{answer: true, stops: map[int]string{0: "wrong"}}
	l, music := phoneEditApp(t, f)
	before, _ := os.ReadFile(filepath.Join(music, "One.flac"))
	if n, err := l.EditTags([]string{trackNamed(t, l, "One").ID}, tagwrite.Tags{Title: "Changed"}, tagwrite.Title, nil); n != 0 || err == nil {
		t.Fatalf("EditTags = %d, %v", n, err)
	}
	after, _ := os.ReadFile(filepath.Join(music, "One.flac"))
	if !bytes.Equal(before, after) {
		t.Fatal("the song isn't as it was")
	}
}

// TestPhoneEditKeepsBackup keeps the original, and says where, when it
// can't be put back either.
func TestPhoneEditKeepsBackup(t *testing.T) {
	f := &fakeEdits{answer: true, stops: map[int]string{0: "half", 1: "fail"}}
	l, music := phoneEditApp(t, f)
	before, _ := os.ReadFile(filepath.Join(music, "One.flac"))
	_, err := l.EditTags([]string{trackNamed(t, l, "One").ID}, tagwrite.Tags{Title: "Changed"}, tagwrite.Title, nil)
	left, _ := filepath.Glob(filepath.Join(l.a.opts.CacheDir, "song-backups", "*"))
	if err == nil || len(left) != 1 || !strings.Contains(err.Error(), left[0]) {
		t.Fatalf("error %v, backups %v", err, left)
	}
	if kept, _ := os.ReadFile(left[0]); !bytes.Equal(kept, before) {
		t.Fatal("the backup isn't the original")
	}
}
