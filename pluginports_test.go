package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestQuestionsWait asks one question at a time, in the order they came,
// and takes back one that waits or is asked.
func TestQuestionsWait(t *testing.T) {
	s := &shell{asking: ui.NewSignal[*question](nil)}
	a, b, c := &question{title: "a"}, &question{title: "b"}, &question{title: "c"}
	s.askLater(a)
	s.askLater(b)
	s.askLater(c)
	if s.asking.Peek() != a || len(s.queued) != 2 {
		t.Fatalf("asking %v with %d waiting, want a with 2", s.asking, len(s.queued))
	}
	s.withdraw(b)
	if len(s.queued) != 1 || s.queued[0] != c {
		t.Errorf("the queue is %v, want c alone", s.queued)
	}
	s.withdraw(a)
	if s.asking.Peek() != nil || len(s.queued) != 1 {
		t.Errorf("asking %v with %d waiting after a was withdrawn", s.asking, len(s.queued))
	}
}
