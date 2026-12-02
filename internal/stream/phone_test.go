package stream

import (
	"context"
	"errors"
	"testing"

	"github.com/fzn0x/mixmusic/internal/tools"
)

// TestResolveOnPhone finds streams through YouTube's player API alone on a
// phone, which runs no yt-dlp (#887): a song plays, and a video made for
// children, which only yt-dlp would find, fails with tools.ErrPhone, with
// no yt-dlp run nor installed.
func TestResolveOnPhone(t *testing.T) {
	f := newFakeTube(t)
	m := tools.New(t.TempDir())
	m.Phone = true
	r := NewResolver(m, "")
	r.Direct = f.direct()
	s, err := r.Resolve(context.Background(), songID)
	if err != nil || s.Route != RoutePlayerAPI {
		t.Fatalf("a song on a phone: %+v, %v", s, err)
	}
	f.answersWith("-unplayable")
	_, err = r.Resolve(context.Background(), "XqZsoesa55w")
	if !errors.Is(err, tools.ErrPhone) {
		t.Errorf("made for children, on a phone: %v, want tools.ErrPhone", err)
	}
}
