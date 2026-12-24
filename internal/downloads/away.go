package downloads

// A folder that goes and comes back, as on an SD card taken out of a
// phone, ejected, or not mounted yet as the phone starts (#1440): the
// downloads hold while it's away, and nothing in it is deleted. The
// manager forgets what the folder holds, as Open does of a folder it
// can't reach, so that no track plays from a file that isn't there; the
// tracks asked for meanwhile wait, and join the folder's once it's back.

import (
	"errors"
	"io"
	"log"
	"os"
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/internal/store"
)

// errAway is why the folder can't be used while SetAway holds it.
var errAway = errors.New("the folder of the downloads is away")

// SetAway tells that the folder's storage goes, as an SD card being
// ejected, before the system unmounts it, or that it came back. Away, the
// downloads hold, those under way stop, and the files served from the
// folder close at once, as the system ends an app that keeps files open
// on storage it unmounts: it reads and writes nothing there first, and
// what changed since the index was last written is written once the
// folder is back. Reach doesn't bring them back until SetAway says so.
// Back, Reach checks the folder.
func (m *Manager) SetAway(away bool) {
	m.setAway(away, false, 0)
}

// Aways counts the calls of SetAway(true), those of a folder away already
// too, for BackAfter.
func (m *Manager) Aways() uint64 {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.aways
}

// BackAfter tells that the folder came back, as SetAway(false), unless it
// went again since Aways counted aways: as of a card ejected again while
// its mount was handled, which keeps its hold.
func (m *Manager) BackAfter(aways uint64) {
	m.setAway(false, true, aways)
}

// setAway is SetAway, and BackAfter once checked is set.
func (m *Manager) setAway(away, checked bool, aways uint64) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if away {
		m.aways++
	}
	if checked && m.aways != aways {
		m.mu.Unlock()
		return
	}
	if m.away == away {
		m.mu.Unlock()
		return
	}
	m.away = away
	// A folder held already keeps what was asked for meanwhile; one that
	// moves is left by the move, once it ends (Move).
	if away && m.err == nil && m.holds[holdMoving].why == "" {
		m.leave(errAway)
	}
	m.mu.Unlock()
	if away {
		m.closeServed()
		m.tell()
		return
	}
	m.Reach()
}

// Reach checks that the folder can be reached: it holds the downloads, as
// SetAway does, once it can't, and takes them back once it can again, as
// when an SD card is back in, or mounts after MixMusic started. The
// folder's index is read again, and joined by the tracks asked for while
// it was away; then the files that went missing download again, as at a
// start. A move under way, or SetAway's hold, leaves it as it is.
func (m *Manager) Reach() {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.away || m.holds[holdMoving].why != "" {
		m.mu.Unlock()
		return
	}
	dir, wasErr, unsaved := m.dir, m.err, m.unsaved
	m.mu.Unlock()

	gone := reachable(dir)
	var theirs *index
	var unreadable error
	if gone == nil && wasErr != nil {
		theirs, _, unreadable = readIndex(dir)
		// What changed as it went, written now that it's back, over an
		// index this MixMusic reads: one it can't, as a later version's,
		// stays as it is.
		if unreadable == nil && unsaved != nil {
			if err := unsaved.write(dir); err != nil {
				log.Printf("mixmusic: keeping the index of the downloads: %v", err)
			}
			theirs, _, unreadable = readIndex(dir)
		}
	}

	m.mu.Lock()
	if m.away || m.holds[holdMoving].why != "" || m.dir != dir || (m.err == nil) != (wasErr == nil) {
		m.mu.Unlock()
		return // the folder changed meanwhile
	}
	switch {
	case gone != nil && m.err == nil:
		m.leave(gone)
		m.mu.Unlock()
		m.closeServed()
		m.tell()
		return
	case gone != nil, m.err == nil:
		m.mu.Unlock()
		return // still away, or reached as it was
	case unreadable != nil:
		// Back, but its index can't be read, as Open tells it.
		m.err = unreadable
		m.setHold(holdFolder, true, "The downloads in "+dir+" can't be read: "+unreadable.Error(), time.Time{}, unreadableArgs(dir, unreadable)...)
		m.publish()
		m.mu.Unlock()
		m.tell()
		return
	}
	if m.unsaved == unsaved {
		m.unsaved = nil
	}
	m.back(theirs)
	start := m.started
	if start {
		m.wg.Add(1)
	}
	m.mu.Unlock()
	if start {
		go func() {
			defer m.wg.Done()
			m.check()
		}()
	}
	m.tell()
}

// leave holds the downloads on a folder that went, for err, and forgets
// what it held: its index stays in it, and nothing there is deleted, and
// what changed since it was written waits to be, once it's back. The
// pause stays. It reads and writes nothing, as of an SD card that ejects.
// Its caller holds mu.
func (m *Manager) leave(err error) {
	if m.saveTimer != nil {
		m.saveTimer.Stop()
		m.saveTimer = nil
	}
	if m.dirty && m.err == nil {
		m.unsaved = m.idx
	}
	m.err = err
	paused := m.idx.Paused
	m.idx = newIndex()
	m.idx.Paused = paused
	m.dirty = false
	m.setHold(holdFolder, true, "The folder of your downloads can't be reached: "+m.dir, time.Time{}, m.dir)
	m.publish()
}

// back takes the folder back, with theirs, the index it holds, joined by
// the tracks asked for while it was away, and paused as the user last
// chose. Its caller holds mu.
func (m *Manager) back(theirs *index) {
	ours := m.idx
	x := joined(theirs, ours)
	m.idx, m.err = x, nil
	m.setHold(holdFolder, false, "", time.Time{})
	m.setHold(holdPaused, x.Paused, "Paused", time.Time{})
	// What was asked for meanwhile is written to the folder's index, which
	// takes it over from the device's file once it is.
	if len(ours.Tracks) > 0 || len(ours.Collections) > 0 || ours.PausedSet {
		m.changed()
	} else {
		m.publish()
		// Nothing asked for meanwhile: no file of it stays.
		m.dropPending()
	}
	m.wake()
}

// reachable reports why dir can't be used as the folder of the downloads,
// or nil when it can: a folder the user chose isn't made again (Open).
func reachable(dir string) error {
	info, err := os.Stat(dir)
	if err == nil && !info.IsDir() {
		err = errors.New("not a folder")
	}
	return err
}

// openServed keeps f, a file Serve has open, until done: nil when the
// folder is away, and the file isn't to be served.
func (m *Manager) openServed(f *os.File) (done func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil || m.away {
		return nil
	}
	m.serving = append(m.serving, f)
	return func() {
		m.mu.Lock()
		m.serving = slices.DeleteFunc(m.serving, func(x *os.File) bool { return x == f })
		m.mu.Unlock()
	}
}

// OpenFile opens the downloaded audio of a video, as stream.Opener, for
// Automix to measure it (#551): its file closes once the folder goes, as
// those Serve has open do.
func (m *Manager) OpenFile(videoID string) (io.ReadSeekCloser, bool) {
	if m == nil {
		return nil, false
	}
	path, ok := m.Snapshot().files[videoID]
	if !ok {
		return nil, false
	}
	// Shared, so that a Source that reads it as it plays doesn't keep its
	// removal from deleting it on Windows.
	f, err := store.OpenShared(path)
	if err != nil {
		return nil, false
	}
	done := m.openServed(f)
	if done == nil {
		f.Close()
		return nil, false
	}
	return &servedFile{File: f, done: done}, true
}

// servedFile is a file OpenFile opened, which forgets it as it closes.
type servedFile struct {
	*os.File
	done func()
}

func (f *servedFile) Close() error {
	f.done()
	return f.File.Close()
}

// closeServed closes the files Serve has open: their answers end, and the
// player asks again, for the stream.
func (m *Manager) closeServed() {
	m.mu.Lock()
	open := m.serving
	m.serving = nil
	m.mu.Unlock()
	for _, f := range open {
		f.Close()
	}
}
