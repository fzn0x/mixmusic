package app

import (
	"sync"
	"time"
)

// sight tells whether MixMusic can be seen, on a phone: MyGo tells its
// going to the background, and its return, as a computer's sleep and wake
// (online.go). A computer's is always in sight here: asleep, it runs
// nothing.
type sight struct {
	mu sync.Mutex
	// back is closed as MixMusic is seen again; nil while it is.
	back chan struct{}
}

// lost takes in that MixMusic went to the background.
func (s *sight) lost() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.back == nil {
		s.back = make(chan struct{})
	}
}

// found takes in that MixMusic is seen again.
func (s *sight) found() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.back != nil {
		close(s.back)
		s.back = nil
	}
}

// wait returns once MixMusic can be seen, at once while it is.
func (s *sight) wait() {
	s.mu.Lock()
	back := s.back
	s.mu.Unlock()
	if back != nil {
		<-back
	}
}

// lookEvery has look look for devices on the network, for the windows to
// list, a moment after start, then every castBrowseEvery while MixMusic is
// in sight. A phone's in the background shows no list: it looks for
// nothing there, which kept its Wi-Fi and its CPU awake for as long as it
// ran, and looks as it is seen again (#1776). What needs a device there
// looks for it itself, as a room's guest that dropped off (comeBack).
func (a *App) lookEvery(look func()) {
	time.Sleep(castFirstBrowse)
	for {
		a.sight.wait()
		look()
		time.Sleep(castBrowseEvery)
	}
}
