package stream

import (
	"io"
	"os"
	"path/filepath"

	"github.com/fzn0x/mixmusic/internal/store"
)

// SetAway tells that the storage of the folder root goes, as an SD card
// being ejected before the system unmounts it, or that it came back
// (#1440). Away, the cache neither serves nor keeps audio under root, and
// closes the files it has open there at once, as the system ends an app
// that keeps files open on storage it unmounts: the answers it serves
// end, and the audio it was keeping is dropped. Back, it does as before.
func (c *Cache) SetAway(root string, away bool) {
	if c == nil || root == "" {
		return
	}
	root = filepath.Clean(root)
	c.mu.Lock()
	if !away {
		if c.away == root {
			c.away = ""
		}
		c.invalidateLocked()
		c.mu.Unlock()
		return
	}
	c.away = root
	var closing []*os.File
	for f := range c.open {
		if underRoot(f.Name(), root) {
			closing = append(closing, f)
			delete(c.open, f)
		}
	}
	c.invalidateLocked()
	c.mu.Unlock()
	for _, f := range closing {
		f.Close()
	}
}

// awayAt reports whether path is under the folder whose storage is away.
func (c *Cache) awayAt(path string) bool {
	c.mu.Lock()
	away := c.away
	c.mu.Unlock()
	return away != "" && underRoot(path, away)
}

// keepOpen keeps f, a file the cache serves or writes, until forget: nil
// when its folder is away, and f isn't to be used.
func (c *Cache) keepOpen(f *os.File) (forget func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.away != "" && underRoot(f.Name(), c.away) {
		return nil
	}
	if c.open == nil {
		c.open = map[*os.File]struct{}{}
	}
	c.open[f] = struct{}{}
	return func() {
		c.mu.Lock()
		delete(c.open, f)
		c.mu.Unlock()
	}
}

// openFile opens the cached audio of a video, which closes once its
// folder goes (SetAway).
func (c *Cache) openFile(videoID string) (io.ReadSeekCloser, bool) {
	path, _, ok := c.find(videoID)
	if !ok {
		return nil, false
	}
	// Shared, so that a Source that reads it as it plays (sourcefile.go)
	// doesn't keep the cache from clearing it on Windows.
	f, err := store.OpenShared(path)
	if err != nil {
		return nil, false
	}
	forget := c.keepOpen(f)
	if forget == nil {
		f.Close()
		return nil, false
	}
	return &keptFile{File: f, forget: forget}, true
}

// keptFile is a file the cache keeps open, which it forgets as it closes.
type keptFile struct {
	*os.File
	forget func()
}

func (f *keptFile) Close() error {
	f.forget()
	return f.File.Close()
}

// underRoot reports whether path is root or in it, by their names alone:
// it asks nothing of storage that may be going.
func underRoot(path, root string) bool {
	return filepath.Clean(path) == root || insideDir(path, root)
}
