package app

// When songs sing, for Automix's loop mixes (#653): synced lyrics tell it,
// and so do lyrics that mark a song instrumental, which sings nowhere;
// plain lyrics don't. Only httptest servers on 127.0.0.1 answer.

import (
	"context"
	"net/http"
	"testing"
)

func TestVocalsOfLyrics(t *testing.T) {
	for _, c := range []struct {
		name   string
		lrclib string
		known  bool
		spans  int
	}{
		{"synced", lrclibSynced, true, 2},
		{"instrumental", `{"instrumental":true}`, true, 0},
		{"plain", `{"plainLyrics":"Just words\nAnd more"}`, false, 0},
	} {
		ls := newLyricsSources(t)
		ls.lrclib = status(http.StatusOK, c.lrclib)
		v, err := playerServices{ls.c.a}.Vocals(context.Background(), aSong)
		if err != nil || v.Known != c.known || len(v.Spans) != c.spans {
			t.Errorf("%s: vocals %+v, %v", c.name, v, err)
		}
	}
}
