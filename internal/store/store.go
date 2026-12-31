// Package store keeps values in JSON files. Writes are atomic: a file is
// either the old value or the new one, never half of each, even when the
// app is killed while it saves.
//
// A file opened with OpenWith may be edited by hand while the app runs:
// Reload takes in what was saved to it, and every write reads it first, so
// that it never saves over an edit it hasn't read. While the file doesn't
// decode, it stays as it was saved, and writes wait until it does.
//
// Such a file may save behind too (SaveBehind): a change of the value is
// there at once, for every reader, and a goroutine writes the file, however
// long the disk takes.
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
)

// File holds a value of type T, kept in a JSON file.
type File[T any] struct {
	path string
	// decode reads the file of a File OpenWith opened; nil for Open's.
	decode func([]byte) (T, error)
	// file is held while the file is read and written, and is taken before
	// mu, which guards the rest. mu is held meanwhile too, but by a File that
	// saves behind, whose readers never wait on the disk.
	file  sync.Mutex
	mu    sync.RWMutex
	value T
	// version counts the changes made to value, by this process or, for
	// a File OpenWith opened, read from the file. It changes under mu, and
	// is read without it, so that a reader never waits on a write's save.
	version atomic.Uint64
	// told is told of each change of the version (OnChange).
	told atomic.Pointer[func()]
	// Of a File OpenWith opened: disk is the file's bytes as this process
	// last read or wrote them, nil when it had none; synced is what they
	// last decoded to, the base that edits are merged from; held is why
	// the file doesn't decode, while writes wait for it to; aside is why
	// OpenWith kept the file aside.
	disk   []byte
	synced T
	held   error
	aside  error
	// Of a File that saves behind: saved is told how each save went; dirty
	// is set while the value waits to be saved, over whatever the file holds
	// while over is, and saving while a goroutine saves it.
	saved               func(Change[T], error)
	dirty, over, saving bool
	// overAt is the version of the Replace that over saves.
	overAt uint64
	// before is called before each write of the file, which fails with its
	// error: tests hold the disk back with it.
	before func() error
}

// errEdited is why a write gave up: the file was edited since it was read.
var errEdited = errors.New("store: the file was edited meanwhile")

// Open loads the value kept at path, or def when the file does not exist
// yet. A file that cannot be decoded is moved aside to path + ".broken",
// so a corrupt file never keeps the app from starting.
func Open[T any](path string, def T) (*File[T], error) {
	f := &File[T]{path: path, value: def}
	data, err := ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return f, nil
	case err != nil:
		return nil, err
	}
	if err := json.Unmarshal(data, &f.value); err != nil {
		f.value = def
		if err := os.Rename(path, path+".broken"); err != nil {
			return nil, fmt.Errorf("store: %s is corrupt and cannot be moved aside: %w", path, err)
		}
	}
	return f, nil
}

// OpenWith loads the value kept at path as decode reads it, or def when
// the file does not exist yet, for a file that may be edited while the app
// runs. A file decode can't read is kept aside as path + ".broken", and
// def is saved in its place; Aside tells why. A path that is a symbolic
// link stays one: writes go to the file it links to.
func OpenWith[T any](path string, def T, decode func([]byte) (T, error)) (*File[T], error) {
	f := &File[T]{path: path, decode: decode, value: def, synced: def}
	data, err := ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return f, nil
	case err != nil:
		return nil, err
	}
	v, err := decode(data)
	if err != nil {
		f.aside = err
		if err := f.moveAside(data); err != nil {
			return nil, err
		}
		return f, nil
	}
	f.value, f.synced, f.disk = v, v, data
	return f, nil
}

// Path returns the file the value is kept in.
func (f *File[T]) Path() string { return f.path }

// Get returns the value. Callers must not change what it references, such
// as slices and maps: change the value with Update.
func (f *File[T]) Get() T {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.value
}

// Held returns why the file doesn't decode, while the writes of a File
// OpenWith opened wait for it to; nil otherwise.
func (f *File[T]) Held() error {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.held
}

// Aside returns why OpenWith kept the file aside as path + ".broken", or
// nil when it didn't.
func (f *File[T]) Aside() error { return f.aside }

// Update changes the value with fn and saves it. When fn returns an error,
// nothing changes and the error is returned.
//
// Of a File OpenWith opened, it reads the file first: an edit saved to it
// since it was last read is taken in, under what fn changed, before the
// value is saved. While the file doesn't decode, the value changes but
// nothing is saved, and Held tells why. Once it saves behind, all but the
// change of the value waits for the save.
func (f *File[T]) Update(fn func(v *T) error) error {
	defer f.tell(f.version.Load())
	if f.behind() {
		return f.change(fn)
	}
	f.file.Lock()
	defer f.file.Unlock()
	f.mu.Lock()
	defer f.mu.Unlock()
	var next T
	if err := clone(&next, f.value); err != nil {
		return err
	}
	if err := fn(&next); err != nil {
		return err
	}
	if f.decode != nil {
		from := f.value
		data, err := ReadFile(f.path)
		if err == nil && !f.unchanged(data) {
			if _, err := f.take(data, false); err != nil {
				return err
			}
			// What fn changed goes over the edit.
			if next, err = Merge(from, f.value, next); err != nil {
				return err
			}
		}
		// A file gone is saved again; one that doesn't decode, or that
		// can't be read for a moment while it doesn't, waits.
		if f.held != nil && !errors.Is(err, fs.ErrNotExist) {
			f.value = next
			f.version.Add(1)
			return nil
		}
	}
	return f.save(next)
}

// Version counts the changes made to the value since the file opened, so
// that what a reader made of the value can be kept until it changes. It
// takes no lock, so it never waits on a write while it saves: a write's
// new value comes with, or before, its new version.
func (f *File[T]) Version() uint64 {
	return f.version.Load()
}

// OnChange has fn told, once a change of the value is done, from the
// goroutine that made it: one fn, the last set.
func (f *File[T]) OnChange(fn func()) { f.told.Store(&fn) }

// tell tells OnChange's fn, if the version isn't was anymore.
func (f *File[T]) tell(was uint64) {
	if fn := f.told.Load(); fn != nil && f.version.Load() != was {
		(*fn)()
	}
}

// Set replaces the value and saves it.
func (f *File[T]) Set(v T) error {
	return f.Update(func(p *T) error { *p = v; return nil })
}

// Change is what Reload found in the file.
type Change[T any] struct {
	// Prev is the value before, and Value the value now.
	Prev, Value T
	// Data is the file's bytes, when Reload took them in; nil when the
	// file holds what this process last read or wrote, or is missing.
	Data []byte
	// Changed tells whether the value changed.
	Changed bool
}

// Reload takes in an edit of the file of a File OpenWith opened: its own
// writes, which the file still holds, are no edit. What the value changed
// since the file last decoded, while it didn't, is merged in under the
// edit, and saved with it. A file that doesn't decode stays as it is, and
// its error is returned, as Held returns it, until it decodes. A file gone
// changes nothing; the next write saves it again.
func (f *File[T]) Reload() (Change[T], error) {
	defer f.tell(f.version.Load())
	if f.decode == nil {
		v := f.Get()
		return Change[T]{Prev: v, Value: v}, nil
	}
	f.file.Lock()
	defer f.file.Unlock()
	data, err := ReadFile(f.path)
	c, unsaved, err := f.reload(data, err)
	if err == nil && unsaved {
		v, version := f.latest()
		err = f.write(v, version, nil)
	}
	return c, err
}

// reload is Reload of data, the file's bytes, or of why they can't be read,
// but for the save of what is unsaved.
func (f *File[T]) reload(data []byte, err error) (c Change[T], unsaved bool, _ error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c = Change[T]{Prev: f.value, Value: f.value}
	f.edited(data, err)
	switch {
	case f.over:
		return c, false, nil // the save goes over whatever the file holds
	case errors.Is(err, fs.ErrNotExist):
		f.disk, f.held = nil, nil
		return c, false, nil
	case err != nil:
		return c, false, err
	case f.unchanged(data):
		return c, false, f.held
	}
	// What waits for a save under way is newer than the edit.
	unsaved, err = f.take(data, f.waitsNewer())
	if err == nil && f.held != nil {
		f.dirty = false // the save would find it held
		return c, false, f.held
	}
	c.Value, c.Data = f.value, data
	c.Changed = !same(c.Prev, f.value)
	if err == nil && !unsaved {
		f.dirty = false // the file holds the value
	}
	if err == nil && unsaved && f.saved != nil {
		f.wait()
		unsaved = false
	}
	return c, unsaved, err
}

// waitsNewer tells whether the value waits for a save under way, which makes
// its changes newer than an edit of the file: after a save that failed, which
// was told, an edit is what the user did since, and wins. Its caller holds mu.
func (f *File[T]) waitsNewer() bool { return f.dirty && f.saving }

// edited ends the save over the file that a Replace asked for, which failed,
// once data, the file's bytes, or why they can't be read, is an edit made
// since: what the user did since is taken in then. Its caller holds mu.
func (f *File[T]) edited(data []byte, err error) {
	if f.over && !f.saving && err == nil && !f.unchanged(data) {
		f.over = false
	}
}

// unchanged tells whether data, the file's bytes, are those this process
// last read or wrote: no edit. An empty file where there was none is one.
func (f *File[T]) unchanged(data []byte) bool {
	return f.disk != nil && bytes.Equal(data, f.disk)
}

// take takes in data, an edit of the file: when it decodes, what it
// changed goes over the value, or under what the value changed when that is
// newer, and unsaved tells whether the value differs from it then, with
// changes of its own made while the file didn't decode, or that wait to be
// saved; when it doesn't decode, writes are held.
func (f *File[T]) take(data []byte, newer bool) (unsaved bool, err error) {
	theirs, err := f.decode(data)
	if err != nil {
		f.disk, f.held = data, err
		return false, nil
	}
	a, b := f.value, theirs
	if newer {
		a, b = b, a
	}
	merged, err := Merge(f.synced, a, b)
	if err != nil {
		return false, err
	}
	f.disk, f.held, f.synced, f.value = data, nil, theirs, merged
	f.version.Add(1)
	return !same(merged, theirs), nil
}

// Create saves the value of a File OpenWith opened when its file is
// missing, as it is until the first write.
func (f *File[T]) Create() error {
	if f.decode == nil {
		return nil
	}
	f.file.Lock()
	defer f.file.Unlock()
	if _, err := os.Stat(f.path); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	v, version := f.latest()
	return f.write(v, version, nil)
}

// Flush saves the value of a File OpenWith opened where its file holds
// none: when it is missing, and when it doesn't decode, whose text is kept
// aside as path + ".broken" first. An edit not taken in yet is, first, as
// Reload takes it. What waits to be saved is saved before. Otherwise it
// writes nothing. It is meant for when the app quits.
func (f *File[T]) Flush() error {
	if f.decode == nil {
		return nil
	}
	f.file.Lock()
	defer f.file.Unlock()
	if _, err := f.saveWaiting(); err != nil {
		return err
	}
	data, err := ReadFile(f.path)
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return f.save(f.value)
	case err != nil:
		return err
	case !f.unchanged(data):
		unsaved, err := f.take(data, false)
		switch {
		case err != nil:
			return err
		case unsaved && f.held == nil:
			return f.save(f.value)
		}
	}
	if f.held == nil {
		return nil
	}
	return f.moveAside(data)
}

// Replace saves v over what the file of a File OpenWith opened holds,
// without taking an edit in: a file that doesn't decode is kept aside as
// path + ".broken" first. Of a File Open opened, it is Set.
func (f *File[T]) Replace(v T) error {
	if f.decode == nil {
		return f.Set(v)
	}
	if f.behind() {
		defer f.tell(f.version.Load())
		f.mu.Lock()
		defer f.mu.Unlock()
		f.value, f.over, f.held = v, true, nil
		f.overAt = f.version.Add(1)
		f.wait()
		return nil
	}
	f.file.Lock()
	defer f.file.Unlock()
	f.mu.Lock()
	defer f.mu.Unlock()
	if data, err := ReadFile(f.path); err == nil {
		if _, err := f.decode(data); err != nil {
			f.value = v
			return f.moveAside(data)
		}
	}
	return f.save(v)
}

// moveAside keeps data, the text of a file that doesn't decode, as path +
// ".broken", and saves the value in its place, through a link that path
// may be.
func (f *File[T]) moveAside(data []byte) error {
	if err := f.keepAside(data); err != nil {
		return err
	}
	return f.save(f.value)
}

// keepAside keeps data as path + ".broken".
func (f *File[T]) keepAside(data []byte) error {
	if err := WriteFile(f.path+".broken", data); err != nil {
		return fmt.Errorf("store: %s is corrupt and cannot be moved aside: %w", f.path, err)
	}
	return nil
}

// SaveBehind has the changes of a File OpenWith opened saved by a goroutine
// from now on: Update and Replace change the value and return, whatever the
// disk does, and only the latest value is saved of several made meanwhile.
// saved is told how each save went, from that goroutine: with the edit of the
// file it took in, under the changes, if there was one; Held tells whether
// the file doesn't decode, which leaves the changes unsaved. After an error
// the value stays, and is saved with the next change, by SaveWaiting or by
// Flush. before, unless it is nil, is called before each write of the file,
// which fails with its error.
func (f *File[T]) SaveBehind(saved func(c Change[T], err error), before func() error) {
	f.file.Lock()
	defer f.file.Unlock()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saved, f.before = saved, before
}

// behind reports whether the File saves behind.
func (f *File[T]) behind() bool {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.saved != nil
}

// change is Update of a File that saves behind.
func (f *File[T]) change(fn func(v *T) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	var next T
	if err := clone(&next, f.value); err != nil {
		return err
	}
	if err := fn(&next); err != nil {
		return err
	}
	f.value = next
	f.version.Add(1)
	f.wait()
	return nil
}

// wait has the value saved behind. Its caller holds mu.
func (f *File[T]) wait() {
	f.dirty = true
	if !f.saving {
		f.saving = true
		go f.saveBehind()
	}
}

// saveBehind saves the value until none waits, or until a save fails.
func (f *File[T]) saveBehind() {
	for {
		was := f.version.Load()
		f.file.Lock()
		c, err := f.saveWaiting()
		f.file.Unlock()
		if c.Changed {
			f.tell(was)
		}
		f.mu.Lock()
		if err != nil && !f.dirty {
			err = nil // saved since, by SaveWaiting or Flush
		}
		f.mu.Unlock()
		f.saved(c, err)
		f.mu.Lock()
		if !f.dirty || err != nil && f.version.Load() == was {
			f.saving = false
			f.mu.Unlock()
			return
		}
		f.mu.Unlock()
	}
}

// SaveWaiting saves at once what waits to be saved behind, as before the file
// is read by its path. It returns once the file holds it. The edit it took in,
// if there was one, is told as SaveBehind has it.
func (f *File[T]) SaveWaiting() error {
	was := f.version.Load()
	f.file.Lock()
	c, err := f.saveWaiting()
	f.file.Unlock()
	if c.Data != nil {
		f.tell(was)
		f.saved(c, err)
	}
	return err
}

// saveWaiting saves the value if it waits to be, over the edits of the file
// it takes in first, which it returns. Its caller holds file, but not mu.
func (f *File[T]) saveWaiting() (Change[T], error) {
	v := f.Get()
	c := Change[T]{Prev: v, Value: v}
	for {
		// An edit saved while the disk took its time is taken in too.
		if err := f.saveOnce(&c); !errors.Is(err, errEdited) {
			return c, err
		}
	}
}

// saveOnce is saveWaiting up to an edit made as it writes, where it fails with
// errEdited. It adds the edit it took in to c.
func (f *File[T]) saveOnce(c *Change[T]) error {
	f.mu.RLock()
	dirty := f.dirty
	f.mu.RUnlock()
	if !dirty {
		return nil
	}
	data, err := ReadFile(f.path)
	f.mu.Lock()
	f.edited(data, err)
	switch {
	case f.over:
		v, version := f.value, f.version.Load()
		f.mu.Unlock()
		if err == nil {
			if _, err := f.decode(data); err != nil {
				if err := f.keepAside(data); err != nil {
					return err
				}
			}
		}
		return f.write(v, version, nil)
	case err == nil && !f.unchanged(data):
		prev := f.value
		if _, err := f.take(data, f.waitsNewer()); err != nil {
			f.mu.Unlock()
			return err
		}
		if f.held == nil {
			if c.Data == nil {
				c.Prev = prev
			}
			c.Value, c.Data = f.value, data
			c.Changed = !same(c.Prev, c.Value)
		}
	}
	if f.held != nil && !errors.Is(err, fs.ErrNotExist) {
		f.dirty = false // until it decodes, as Reload finds
		f.mu.Unlock()
		return nil
	}
	v, version := f.value, f.version.Load()
	f.mu.Unlock()
	return f.write(v, version, func() error {
		data, err := ReadFile(f.path)
		if err != nil {
			return nil // gone, or not to be read: saved over, as before
		}
		f.mu.RLock()
		defer f.mu.RUnlock()
		if !f.unchanged(data) {
			return errEdited
		}
		return nil
	})
}

// latest is the value to write, and its version.
func (f *File[T]) latest() (T, uint64) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.value, f.version.Load()
}

// write writes v, the value at version, which the file then holds: it may
// have changed again since; ready is writeFile's. Its caller holds file, but
// not mu, which it doesn't take while the disk works.
func (f *File[T]) write(v T, version uint64, ready func() error) error {
	data, err := marshal(v)
	if err != nil {
		return err
	}
	if err := f.writeData(data, ready); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.disk, f.synced, f.held = data, v, nil
	// The Replace goes over the file until its own value, or a later one, is
	// written: a change made after it is saved as any other, and one made
	// meanwhile is saved next.
	if f.over && version >= f.overAt {
		f.over = false
	}
	if f.version.Load() == version {
		f.dirty = false
	}
	return nil
}

// save writes v and makes it the value, which the file then holds. Its caller
// holds file and mu.
func (f *File[T]) save(v T) error {
	data, err := marshal(v)
	if err != nil {
		return err
	}
	if err := f.writeData(data, nil); err != nil {
		return err
	}
	f.value = v
	f.version.Add(1)
	if f.decode != nil {
		f.disk, f.synced, f.held = data, v, nil
	}
	return nil
}

// writeData writes data to the file. Of a File OpenWith opened, a path that is
// a symbolic link stays one: data goes to the file it links to, unless
// that can't be written, as in a folder that is read-only, where data
// takes the link's place. ready is writeFile's.
func (f *File[T]) writeData(data []byte, ready func() error) error {
	if f.before != nil {
		if err := f.before(); err != nil {
			return err
		}
	}
	if f.decode != nil {
		if target, err := filepath.EvalSymlinks(f.path); err == nil && target != filepath.Clean(f.path) {
			err := writeFile(target, data, ready)
			if err == nil || errors.Is(err, errEdited) {
				return err
			}
			log.Printf("mixmusic: %s links to %s, which can't be written (%v): saving over the link", f.path, target, err)
		}
	}
	return writeFile(f.path, data, ready)
}

// Merge returns a, with what b changed of base: a merge of the JSON
// objects the values marshal to, by their top-level members, where b
// wins. A member a and b both changed takes b's whole value, as a map of
// b's in place of a's.
func Merge[T any](base, a, b T) (T, error) {
	var out T
	baseMembers, err := members(base)
	if err != nil {
		return out, err
	}
	aMembers, err := members(a)
	if err != nil {
		return out, err
	}
	bMembers, err := members(b)
	if err != nil {
		return out, err
	}
	for key, v := range bMembers {
		if was, ok := baseMembers[key]; !ok || !bytes.Equal(was, v) {
			aMembers[key] = v
		}
	}
	for key := range baseMembers {
		if _, ok := bMembers[key]; !ok {
			delete(aMembers, key)
		}
	}
	data, err := json.Marshal(aMembers)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(data, &out)
	return out, err
}

// members are the top-level members of the JSON object v marshals to.
func members(v any) (map[string]json.RawMessage, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	m := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("store: merging a value that isn't a JSON object: %w", err)
	}
	return m, nil
}

// same tells whether a and b marshal to the same JSON.
func same[T any](a, b T) bool {
	x, err := json.Marshal(a)
	if err != nil {
		return false
	}
	y, err := json.Marshal(b)
	return err == nil && bytes.Equal(x, y)
}

// clone deep-copies src into dst through JSON, so that fn in Update may
// change slices and maps without touching the value readers hold.
func clone[T any](dst *T, src T) error {
	data, err := json.Marshal(src)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

// marshal is v as the file keeps it.
func marshal(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// WriteFile writes data to path atomically, creating its directory. On
// Windows, it waits a moment for a program that has the file open, such as
// an editor, to close it.
func WriteFile(path string, data []byte) error { return writeFile(path, data, nil) }

// writeFile is WriteFile, which asks ready, unless it is nil, once all is
// written but the last step, where data takes the place of what path holds:
// an error of it leaves that as it is, and is returned.
func writeFile(path string, data []byte, ready func() error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if ready != nil {
		if err := ready(); err != nil {
			return err
		}
	}
	return rename(tmp.Name(), path)
}
