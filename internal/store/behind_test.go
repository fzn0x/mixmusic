package store

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// errDisk is why a save of these tests fails.
var errDisk = errors.New("the disk is full")

// disk is a disk whose writes wait for the test.
type disk struct {
	t     *testing.T
	asked chan struct{}
	let   chan error
	saved chan savedCfg
}

// savedCfg is how a save went.
type savedCfg struct {
	change Change[cfg]
	err    error
}

// behindDisk is the File of path, which saves behind to a disk that waits.
func behindDisk(t *testing.T, path string) (*File[cfg], *disk) {
	t.Helper()
	f := openCfg(t, path)
	d := &disk{t: t, asked: make(chan struct{}), let: make(chan error), saved: make(chan savedCfg, 16)}
	f.SaveBehind(func(c Change[cfg], err error) { d.saved <- savedCfg{c, err} }, func() error {
		d.asked <- struct{}{}
		return <-d.let
	})
	return f, d
}

// within fails the test where ch gives nothing for ten seconds.
func within[T any](t *testing.T, what string, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(10 * time.Second):
		t.Fatalf("%s didn't happen", what)
		panic("unreachable")
	}
}

// waits waits for a write to wait on the disk.
func (d *disk) waits() {
	d.t.Helper()
	within(d.t, "a write", d.asked)
}

// goes has the write that waits go on, or fail with err.
func (d *disk) goes(err error) {
	d.t.Helper()
	select {
	case d.let <- err:
	case <-time.After(10 * time.Second):
		d.t.Fatal("no write waits")
	}
}

// ends waits for the goroutine that saves to end, after a save that failed,
// which leaves the change waiting.
func (d *disk) ends(f *File[cfg]) {
	d.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		f.mu.RLock()
		saving := f.saving
		f.mu.RUnlock()
		if !saving {
			return
		}
		if time.Now().After(deadline) {
			d.t.Fatal("the goroutine that saves goes on")
		}
	}
}

// done returns how the save that ended went.
func (d *disk) done() savedCfg {
	d.t.Helper()
	return within(d.t, "the end of a save", d.saved)
}

// rests checks that nothing waits to be saved, and that no goroutine saves.
func (d *disk) rests(f *File[cfg]) {
	d.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		f.mu.RLock()
		saving, dirty := f.saving, f.dirty
		f.mu.RUnlock()
		if !saving {
			if dirty {
				d.t.Error("a change waits, and nothing saves it")
			}
			return
		}
		if time.Now().After(deadline) {
			d.t.Fatal("the goroutine that saves goes on")
		}
	}
}

func update(t *testing.T, f *File[cfg], fn func(*cfg) error) {
	t.Helper()
	if err := f.Update(fn); err != nil {
		t.Fatal(err)
	}
}

// TestSaveBehind changes the value while the disk holds a save back: each
// change is there at once, and told of, and only the last of them is saved
// once the disk goes on.
func TestSaveBehind(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	f, d := behindDisk(t, path)
	told := 0
	f.OnChange(func() { told++ })
	update(t, f, setTheme("one"))
	d.waits()
	for i, theme := range []string{"two", "three", "four"} {
		was := f.Version()
		update(t, f, setTheme(theme))
		if got := f.Get().Theme; got != theme {
			t.Errorf("Get while the disk waits = %q, want %q", got, theme)
		}
		if f.Version() == was || told != i+2 {
			t.Errorf("the change to %q wasn't told: version %d, told %d times", theme, f.Version(), told)
		}
	}
	update(t, f, setVolume(0.3))
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the file while the disk waits: %v", err)
	}
	d.goes(nil)
	if s := d.done(); s.err != nil || s.change.Changed || s.change.Data != nil {
		t.Errorf("the first save = %+v", s)
	}
	d.waits()
	if got := onDisk(t, path); got.Theme != "one" {
		t.Errorf("the first save holds %+v", got)
	}
	d.goes(nil)
	if s := d.done(); s.err != nil {
		t.Error(s.err)
	}
	d.rests(f)
	if got := onDisk(t, path); got.Theme != "four" || got.Volume != 0.3 {
		t.Errorf("the file holds %+v", got)
	}
}

// TestRefusedChangeBehind saves nothing of a change that is refused.
func TestRefusedChangeBehind(t *testing.T) {
	f, d := behindDisk(t, filepath.Join(t.TempDir(), "settings.json"))
	err := f.Update(func(c *cfg) error { c.Theme = "no"; return errDisk })
	if !errors.Is(err, errDisk) || f.Get().Theme != "mix" || f.Version() != 0 {
		t.Errorf("Update = %v, Get = %+v", err, f.Get())
	}
	d.rests(f)
}

// TestFlushBehind quits, or makes a backup, while the disk holds a save back:
// both wait until the last change is saved.
func TestFlushBehind(t *testing.T) {
	for name, save := range map[string]func(*File[cfg]) error{"Flush": (*File[cfg]).Flush, "SaveWaiting": (*File[cfg]).SaveWaiting} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			f, d := behindDisk(t, path)
			update(t, f, setTheme("one"))
			d.waits()
			update(t, f, setTheme("two"))
			done := make(chan error, 1)
			go func() { done <- save(f) }()
			select {
			case err := <-done:
				t.Fatalf("it didn't wait for the disk: %v", err)
			case <-time.After(20 * time.Millisecond):
			}
			d.goes(nil)
			// The goroutine or the call saves the last change: one of them.
			d.waits()
			d.goes(nil)
			if err := within(t, name, done); err != nil {
				t.Fatal(err)
			}
			if got := onDisk(t, path); got.Theme != "two" {
				t.Errorf("the file holds %+v", got)
			}
			d.rests(f)
		})
	}
}

// TestFailedSaveBehind tells of a save that fails, whose change stays, and is
// saved with the next one.
func TestFailedSaveBehind(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeText(t, path, `{"theme": "aurora"}`)
	f, d := behindDisk(t, path)
	update(t, f, setTheme("one"))
	d.waits()
	d.goes(errDisk)
	if s := d.done(); !errors.Is(s.err, errDisk) {
		t.Errorf("the failed save = %+v", s)
	}
	if f.Get().Theme != "one" || readText(t, path) != `{"theme": "aurora"}` {
		t.Errorf("after a failed save, Get = %+v and the file holds %s", f.Get(), readText(t, path))
	}
	update(t, f, setVolume(0.3))
	d.waits()
	d.goes(nil)
	if s := d.done(); s.err != nil {
		t.Error(s.err)
	}
	d.rests(f)
	if got := onDisk(t, path); got.Theme != "one" || got.Volume != 0.3 {
		t.Errorf("the file holds %+v", got)
	}
}

// TestChangeDuringAFailedSave saves a change made while a save failed without
// waiting for another.
func TestChangeDuringAFailedSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	f, d := behindDisk(t, path)
	update(t, f, setTheme("one"))
	d.waits()
	update(t, f, setTheme("two"))
	d.goes(errDisk)
	d.waits()
	d.goes(nil)
	if s := d.done(); !errors.Is(s.err, errDisk) {
		t.Errorf("the failed save = %+v", s)
	}
	if s := d.done(); s.err != nil {
		t.Error(s.err)
	}
	d.rests(f)
	if got := onDisk(t, path); got.Theme != "two" {
		t.Errorf("the file holds %+v", got)
	}
}

// TestFlushAfterAFailedSave saves, as MixMusic quits, the change whose save
// failed, and tells when that fails too.
func TestFlushAfterAFailedSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	f, d := behindDisk(t, path)
	update(t, f, setTheme("one"))
	d.waits()
	d.goes(errDisk)
	d.done()
	for _, want := range []error{errDisk, nil} {
		done := make(chan error, 1)
		go func() { done <- f.Flush() }()
		d.waits()
		d.goes(want)
		if err := within(t, "Flush", done); !errors.Is(err, want) {
			t.Errorf("Flush = %v, want %v", err, want)
		}
	}
	if got := onDisk(t, path); got.Theme != "one" {
		t.Errorf("the file holds %+v", got)
	}
	d.rests(f)
}

// TestEditDuringASave edits the file while the disk holds a save back: the
// edit stays, but for what the changes changed too, which are newer.
func TestEditDuringASave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeText(t, path, `{"theme": "mix", "volume": 0.8, "keys": {}}`)
	f, d := behindDisk(t, path)
	update(t, f, setVolume(0.3))
	d.waits()
	const edit = `{"theme": "aurora", "volume": 0.5, "keys": {"play": 1}}`
	writeText(t, path, edit)
	d.goes(nil)
	d.waits() // again, over the edit
	if got := readText(t, path); got != edit {
		t.Errorf("the save went over the edit: %s", got)
	}
	if got := f.Get(); got.Theme != "aurora" || got.Volume != 0.3 {
		t.Errorf("Get = %+v", got)
	}
	d.goes(nil)
	s := d.done()
	if s.err != nil || !s.change.Changed || string(s.change.Data) != edit || s.change.Prev.Theme != "mix" || s.change.Value.Theme != "aurora" {
		t.Errorf("the save = %+v", s)
	}
	d.rests(f)
	if got := onDisk(t, path); got.Theme != "aurora" || got.Volume != 0.3 || got.Keys["play"] != 1 {
		t.Errorf("the file holds %+v", got)
	}
	if c, err := f.Reload(); err != nil || c.Data != nil || c.Changed {
		t.Errorf("Reload after = %+v, %v", c, err)
	}
}

// TestEditThroughALinkDuringASave keeps an edit of the file a link leads to,
// and the link.
func TestEditThroughALinkDuringASave(t *testing.T) {
	dir := t.TempDir()
	target, path := filepath.Join(dir, "dotfiles.json"), filepath.Join(dir, "settings.json")
	writeText(t, target, `{"theme": "mix"}`)
	if err := os.Symlink(target, path); err != nil {
		t.Skip("no links here:", err)
	}
	f, d := behindDisk(t, path)
	update(t, f, setVolume(0.3))
	d.waits()
	writeText(t, target, `{"theme": "aurora"}`)
	d.goes(nil)
	d.waits()
	d.goes(nil)
	if s := d.done(); s.err != nil || !s.change.Changed {
		t.Errorf("the save = %+v", s)
	}
	if got := onDisk(t, target); got.Theme != "aurora" || got.Volume != 0.3 {
		t.Errorf("the file holds %+v", got)
	}
	if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is gone: %v, %v", fi, err)
	}
}

// TestEditAfterAFailedSave reads an edit of the file made after a save failed,
// which was told: the edit is what the user did since, and wins over the
// change that wasn't saved, which is saved where the edit left it.
func TestEditAfterAFailedSave(t *testing.T) {
	for name, c := range map[string]struct {
		edit   string
		volume float64
		saved  bool
	}{
		"of the same key": {`{"theme": "aurora", "volume": 0.5}`, 0.5, false},
		"of another key":  {`{"theme": "aurora", "volume": 0.8}`, 0.3, true},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			writeText(t, path, `{"theme": "mix", "volume": 0.8}`)
			f, d := behindDisk(t, path)
			update(t, f, setVolume(0.3))
			d.waits()
			d.goes(errDisk)
			d.done()
			d.ends(f)
			writeText(t, path, c.edit)
			r, err := f.Reload() // which doesn't wait: no save is under way
			if err != nil || !r.Changed || r.Value.Theme != "aurora" || r.Value.Volume != c.volume {
				t.Errorf("Reload = %+v, %v", r, err)
			}
			if c.saved {
				d.waits()
				d.goes(nil)
				if s := d.done(); s.err != nil {
					t.Error(s.err)
				}
			}
			d.rests(f)
			if got := onDisk(t, path); got.Theme != "aurora" || got.Volume != c.volume || f.Get().Volume != c.volume {
				t.Errorf("the file holds %+v, and Get = %+v", got, f.Get())
			}
			if !c.saved && readText(t, path) != c.edit {
				t.Errorf("the edit was saved over: %s", readText(t, path))
			}
		})
	}
}

// TestReloadAsASaveWaitsItsTurn reads an edit of the file while a change waits
// for the save under way: the change is newer, and is saved over the edit.
func TestReloadAsASaveWaitsItsTurn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeText(t, path, `{"theme": "mix", "volume": 0.8}`)
	f, d := behindDisk(t, path)
	f.file.Lock() // as a save does, which the change waits for
	update(t, f, setVolume(0.3))
	writeText(t, path, `{"theme": "aurora", "volume": 0.5}`)
	data, err := ReadFile(path)
	c, unsaved, err := f.reload(data, err)
	f.file.Unlock()
	if err != nil || unsaved || !c.Changed || c.Value.Theme != "aurora" || c.Value.Volume != 0.3 {
		t.Errorf("the watch = %+v, %v, %v", c, unsaved, err)
	}
	d.waits()
	d.goes(nil)
	if s := d.done(); s.err != nil {
		t.Error(s.err)
	}
	d.rests(f)
	if got := onDisk(t, path); got.Theme != "aurora" || got.Volume != 0.3 {
		t.Errorf("the file holds %+v", got)
	}
}

// TestEditAfterAFailedReplace reads an edit of the file made after the save of
// a Replace failed: it is taken in over what Replace set, rather than saved
// over as the Replace would have been.
func TestEditAfterAFailedReplace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeText(t, path, `{"theme": "mix", "volume": 0.5}`)
	f, d := behindDisk(t, path)
	next := defCfg
	next.Theme = "new"
	if err := f.Replace(next); err != nil {
		t.Fatal(err)
	}
	d.waits()
	d.goes(errDisk)
	d.done()
	d.ends(f)
	writeText(t, path, `{"theme": "aurora", "volume": 0.5}`)
	if r, err := f.Reload(); err != nil || r.Value.Theme != "aurora" || r.Value.Volume != next.Volume {
		t.Errorf("Reload = %+v, %v", r, err)
	}
	d.waits()
	d.goes(nil)
	if s := d.done(); s.err != nil {
		t.Error(s.err)
	}
	d.rests(f)
	if got := onDisk(t, path); got.Theme != "aurora" || got.Volume != next.Volume {
		t.Errorf("the file holds %+v", got)
	}
}

// TestReplaceDuringAnOlderSave replaces the value while the disk holds the save
// of a change made before: once that is written, the Replace still goes over
// the file, an edit made meanwhile included.
func TestReplaceDuringAnOlderSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeText(t, path, `{"theme": "mix"}`)
	f, d := behindDisk(t, path)
	update(t, f, setTheme("one"))
	d.waits()
	next := defCfg
	next.Theme, next.Volume = "new", 0.2
	if err := f.Replace(next); err != nil {
		t.Fatal(err)
	}
	d.goes(nil) // the change before
	if s := d.done(); s.err != nil {
		t.Error(s.err)
	}
	d.waits() // the Replace
	writeText(t, path, `{"theme": "edited", "volume": 0.9}`)
	d.goes(nil)
	if s := d.done(); s.err != nil {
		t.Error(s.err)
	}
	d.rests(f)
	if got := onDisk(t, path); got.Theme != "new" || got.Volume != 0.2 {
		t.Errorf("the file holds %+v", got)
	}
}

// TestMistakeDuringASave saves a mistake to the file while the disk holds a
// save back: the file stays as it is, Held tells, and the changes are saved
// once it is put right.
func TestMistakeDuringASave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeText(t, path, `{"theme": "mix"}`)
	f, d := behindDisk(t, path)
	update(t, f, setVolume(0.3))
	d.waits()
	writeText(t, path, `{"theme": "aurora",`)
	d.goes(nil)
	if s := d.done(); s.err != nil || s.change.Changed {
		t.Errorf("the save = %+v", s)
	}
	d.rests(f)
	if f.Held() == nil || readText(t, path) != `{"theme": "aurora",` {
		t.Errorf("Held = %v, and the file holds %s", f.Held(), readText(t, path))
	}
	update(t, f, setTheme("one"))
	if s := d.done(); s.err != nil {
		t.Error(s.err)
	}
	d.rests(f)
	writeText(t, path, `{"theme": "aurora", "keys": {"play": 1}}`)
	c, err := f.Reload()
	if err != nil || c.Value.Volume != 0.3 || c.Value.Keys["play"] != 1 || f.Held() != nil {
		t.Errorf("Reload = %+v, %v; Held = %v", c, err, f.Held())
	}
	d.waits()
	d.goes(nil)
	d.done()
	d.rests(f)
	if got := onDisk(t, path); got.Volume != 0.3 || got.Keys["play"] != 1 {
		t.Errorf("the file holds %+v", got)
	}
}

// TestReplaceBehind puts the value back over a file with a mistake, which is
// kept aside: one read before, one read as the save waits its turn, and one
// made while the disk holds a save back.
func TestReplaceBehind(t *testing.T) {
	const mistake = `{"theme": "aurora",`
	next := defCfg
	next.Theme = "new"
	replace := func(t *testing.T, f *File[cfg]) {
		t.Helper()
		if err := f.Replace(next); err != nil {
			t.Fatal(err)
		}
		if f.Held() != nil || f.Get().Theme != "new" {
			t.Errorf("after Replace, Held = %v and Get = %+v", f.Held(), f.Get())
		}
	}
	for name, before := range map[string]func(t *testing.T, f *File[cfg], d *disk, path string){
		"read before": func(t *testing.T, f *File[cfg], d *disk, path string) {
			writeText(t, path, mistake)
			if _, err := f.Reload(); err == nil || f.Held() == nil {
				t.Fatal("the mistake isn't told")
			}
			replace(t, f)
			d.waits()
		},
		"read as the save waits its turn": func(t *testing.T, f *File[cfg], d *disk, path string) {
			writeText(t, path, mistake)
			f.file.Lock()
			replace(t, f)
			data, err := ReadFile(path)
			if c, unsaved, err := f.reload(data, err); err != nil || c.Changed || unsaved || f.Held() != nil {
				t.Errorf("the watch before the save = %+v, %v; Held = %v", c, err, f.Held())
			}
			f.file.Unlock()
			d.waits()
		},
		"made during a save": func(t *testing.T, f *File[cfg], d *disk, path string) {
			update(t, f, setTheme("one"))
			d.waits()
			writeText(t, path, mistake)
			replace(t, f)
			d.goes(nil)
			d.waits()
		},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			writeText(t, path, `{"theme": "mix"}`)
			f, d := behindDisk(t, path)
			before(t, f, d, path)
			d.goes(nil)
			if s := d.done(); s.err != nil || s.change.Changed {
				t.Errorf("the save = %+v", s)
			}
			d.rests(f)
			if got := onDisk(t, path); got.Theme != "new" || f.Get().Theme != "new" || f.Held() != nil {
				t.Errorf("the file holds %+v, and Get = %+v", got, f.Get())
			}
			if got := readText(t, path+".broken"); got != mistake {
				t.Errorf("kept aside: %s", got)
			}
		})
	}
}

// TestChangeDuringAReplaceSave changes the value while the disk holds the
// save of a Replace back: once the Replace is written, the change is saved as
// any other, over an edit made meanwhile that it takes in first.
func TestChangeDuringAReplaceSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeText(t, path, `{"theme": "mix"}`)
	f, d := behindDisk(t, path)
	next := defCfg
	next.Theme = "new"
	if err := f.Replace(next); err != nil {
		t.Fatal(err)
	}
	d.waits()
	update(t, f, setVolume(0.4))
	d.goes(nil) // the Replace
	if s := d.done(); s.err != nil {
		t.Error(s.err)
	}
	d.waits() // the change
	writeText(t, path, `{"theme": "edited", "volume": 0.8}`)
	d.goes(nil)
	d.waits() // once more, with the edit
	d.goes(nil)
	if s := d.done(); s.err != nil || !s.change.Changed || s.change.Value.Theme != "edited" {
		t.Errorf("the save = %+v", s)
	}
	d.rests(f)
	if got := onDisk(t, path); got.Theme != "edited" || got.Volume != 0.4 {
		t.Errorf("the file holds %+v", got)
	}
}

// TestManyChangesBehind changes the value from several goroutines, each its
// own key, while the file is saved: none is lost.
func TestManyChangesBehind(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	f := openCfg(t, path)
	f.SaveBehind(func(_ Change[cfg], err error) {
		if err != nil {
			t.Error(err)
		}
	}, nil)
	var wg sync.WaitGroup
	keys := []string{"a", "b", "c", "d"}
	for _, key := range keys {
		wg.Go(func() {
			for i := range 50 {
				if err := f.Update(func(c *cfg) error { c.Keys[key] = i; return nil }); err != nil {
					t.Error(err)
				}
				f.Get()
			}
		})
	}
	wg.Wait()
	if err := f.Flush(); err != nil {
		t.Fatal(err)
	}
	(&disk{t: t}).rests(f)
	got := onDisk(t, path)
	for _, key := range keys {
		if got.Keys[key] != 49 {
			t.Errorf("the file holds %+v", got)
		}
	}
}
