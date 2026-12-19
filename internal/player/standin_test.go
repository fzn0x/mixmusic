package player

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// standServices are the fake services whose app knows a file of this
// computer for some tracks, by ID, which stands in for their streams.
type standServices struct {
	netServices
	mu    sync.Mutex
	files map[string]bool
	asked []string
}

func (s *standServices) StandIn(t media.Track) (Source, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, t.ID)
	if !s.files[t.ID] {
		return Source{}, false
	}
	return Source{Mode: ModeStream, URL: "file:" + t.ID, Track: t, File: true}, true
}

func newStandHarness(t *testing.T, net *fakeNet, setup func(*fakeServices), files ...string) (*harness, *standServices) {
	t.Helper()
	var s *standServices
	if setup == nil {
		setup = func(*fakeServices) {}
	}
	h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
		s = &standServices{netServices: netServices{f, net}, files: map[string]bool{}}
		for _, id := range files {
			s.files["yt:"+id] = true
		}
		return s
	}, setup)
	return h, s
}

// TestStandInAtOnce plays the file that is the song when the stream
// can't be found, and says so; a track without one fails as it did.
func TestStandInAtOnce(t *testing.T) {
	h, _ := newStandHarness(t, newNet(true), func(f *fakeServices) {
		f.prepare = func(media.Track) (Source, error) { return Source{}, errors.New("YouTube refused it") }
	}, "a")
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a playing", playing("a"))
	if got := h.stream.lastLoad(); got != "load file:yt:a 0s true" {
		t.Errorf("loaded %q", got)
	}
	if n := h.notices(); len(n) != 1 || n[0].Error || !strings.Contains(n[0].Message, "Song a") {
		t.Errorf("notices %+v", n)
	}
	h.p.PlayTracks(tracks("b"), 0)
	h.wait("b fails", func(p *Player) bool { return p.s.Error != "" })
	if h.stream.count("load file:yt:b") != 0 {
		t.Error("a track with no file played one")
	}
}

// TestStandInOffline plays the file that is the song while the network is
// gone, where the track would wait for it.
func TestStandInOffline(t *testing.T) {
	h, _ := newStandHarness(t, newNet(false), nil, "a")
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	if got := h.stream.lastLoad(); got != "load file:yt:a 0s true" {
		t.Errorf("loaded %q", got)
	}
	h.p.Next()
	h.wait("b waits", func(p *Player) bool { return p.s.Waiting })
}

// TestStandInStreamFails plays the file where the stream broke off, once
// its tries ran out, and not again for a file that breaks off.
func TestStandInStreamFails(t *testing.T) {
	h, s := newStandHarness(t, newNet(true), nil, "a")
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a playing", playing("a"))
	h.p.Time(42*time.Second, 200*time.Second)
	h.p.Playing(false)
	useRetries(t, h, "a", 0)
	h.p.Error(errors.New("the stream failed"))
	h.wait("the file plays", func(p *Player) bool { return p.loaded && p.s.Source != nil && p.s.Source.File })
	if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load file:yt:a 42") {
		t.Errorf("loaded %q", got)
	}
	// The file breaks off: no other file stands in for it.
	s.mu.Lock()
	s.asked = nil
	s.mu.Unlock()
	h.p.Error(errors.New("Can't read the file"))
	h.wait("a fails", func(p *Player) bool { return p.s.Error != "" })
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.asked) != 0 {
		t.Errorf("asked again for %q", s.asked)
	}
}

// TestStandInNetworkGone plays the file on from where the stream stopped
// as the network went, instead of waiting for it.
func TestStandInNetworkGone(t *testing.T) {
	net := newNet(true)
	h, _ := newStandHarness(t, net, nil, "a")
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a playing", playing("a"))
	h.p.Time(42*time.Second, 200*time.Second)
	h.p.Playing(false)
	net.set(false)
	h.p.Error(errors.New("the network failed while loading the audio"))
	h.wait("the file plays", func(p *Player) bool { return p.loaded && p.s.Source != nil && p.s.Source.File })
	if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load file:yt:a 42") {
		t.Errorf("loaded %q", got)
	}
}

// TestStandInNoteNamesTheDevice has the notice of a file in place of a
// stream say this device on Android and iOS, and this computer elsewhere
// (#1401).
func TestStandInNoteNamesTheDevice(t *testing.T) {
	for goos, device := range map[string]bool{"android": true, "ios": true, "windows": false, "linux": false, "darwin": false} {
		got := standInNote(goos, "Paper Kites")
		if device != strings.Contains(got, "this device") || device == strings.Contains(got, "this computer") {
			t.Errorf("%s says %q", goos, got)
		}
	}
}

// TestStandInSaysTheDevice has standIn itself say this device on Android,
// as the notice of a computer says this computer (#1401).
func TestStandInSaysTheDevice(t *testing.T) {
	defer func(was string) { hostOS = was }(hostOS)
	for goos, device := range map[string]bool{"android": true, "windows": false} {
		hostOS = goos
		h, _ := newStandHarness(t, newNet(true), func(f *fakeServices) {
			f.prepare = func(media.Track) (Source, error) { return Source{}, errors.New("YouTube refused it") }
		}, "a")
		h.p.PlayTracks(tracks("a"), 0)
		h.wait("a playing", playing("a"))
		n := h.notices()
		if len(n) != 1 || strings.Contains(n[0].Message, "this device") != device || strings.Contains(n[0].Message, "this computer") == device {
			t.Errorf("%s: notices %+v", goos, n)
		}
	}
}
