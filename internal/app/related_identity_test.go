package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// TestRelatedAskedAcrossASwitchIsNotKept holds YouTube Music's answer to
// Related while the identity changes, which clears the memo (#1369): the
// answer, made for the identity before, still goes to the page that asked,
// but isn't kept, so the next Related asks again.
func TestRelatedAskedAcrossASwitchIsNotKept(t *testing.T) {
	var calls atomic.Int32
	asked, answer := make(chan struct{}, 1), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/youtubei/v1/next" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"contents": map[string]any{"singleColumnMusicWatchNextResultsRenderer": map[string]any{
					"tabbedRenderer": map[string]any{"watchNextTabbedResultsRenderer": map[string]any{
						"tabs": []any{map[string]any{"tabRenderer": map[string]any{
							"endpoint": map[string]any{"browseEndpoint": map[string]any{"browseId": "MPTRt_1"}},
						}}},
					}},
				}},
			})
			return
		}
		title := "Shelf of the identity before"
		if calls.Add(1) == 1 {
			asked <- struct{}{}
			<-answer
		} else {
			title = "Shelf of the identity now"
		}
		_ = json.NewEncoder(w).Encode(relatedResponse(title))
	}))
	defer srv.Close()

	yt := youtube.New()
	yt.BaseURL = srv.URL
	a := &App{youtube: yt, matcher: match.New(yt, nil), related: newMemo[[]media.Shelf](4)}
	c := &Catalog{a: a}
	ctx := context.Background()
	track := media.Track{ID: "yt:seed1", Source: media.SourceYouTube, Title: "Seed"}

	type result struct {
		shelves []media.Shelf
		err     error
	}
	first := make(chan result, 1)
	go func() {
		shelves, err := c.Related(ctx, track)
		first <- result{shelves, err}
	}()
	<-asked
	// As a switch of account does, after it changed who asks.
	a.related.clear()
	close(answer)
	got := <-first
	if got.err != nil || len(got.shelves) != 1 || got.shelves[0].Title != "Shelf of the identity before" {
		t.Fatalf("Related asked across the switch = %+v, %v", got.shelves, got.err)
	}

	shelves, err := c.Related(ctx, track)
	if err != nil || len(shelves) != 1 || shelves[0].Title != "Shelf of the identity now" {
		t.Fatalf("Related after the switch = %+v, %v; want the shelf of the identity now", shelves, err)
	}
	if n := calls.Load(); n != 2 {
		t.Fatalf("YouTube Music asked for Related %d times, want 2", n)
	}
	// The answer made after the switch is kept.
	if _, err := c.Related(ctx, track); err != nil || calls.Load() != 2 {
		t.Fatalf("Related again asked YouTube Music (calls=%d), %v", calls.Load(), err)
	}
}

// TestYouTubeOffForgetsRelated turns YouTube Music off and on again (#1369):
// each turn changes who asks, signed in or a visitor, and forgets the
// shelves of Related asked as the other; settings applied that leave it as
// it was keep them.
func TestYouTubeOffForgetsRelated(t *testing.T) {
	a := newQuietApp(t, nil)
	shelves := []media.Shelf{{Title: "Signed in pick"}}
	setOn := func(on bool) {
		t.Helper()
		if err := a.settings.Update(func(s *settings.Settings) error {
			s.YouTubeMusicOn = on
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		a.apply(a.settings.Get())
	}
	kept := func() bool {
		_, ok := a.related.get("yt:seed1")
		return ok
	}

	setOn(true)
	a.related.put("yt:seed1", shelves)
	setOn(true)
	if !kept() {
		t.Fatal("settings that left YouTube Music on forgot Related")
	}
	setOn(false)
	if kept() {
		t.Fatal("turning YouTube Music off kept the signed-in shelves of Related")
	}
	a.related.put("yt:seed1", shelves)
	setOn(true)
	if kept() {
		t.Fatal("turning YouTube Music on kept the visitor's shelves of Related")
	}
}
