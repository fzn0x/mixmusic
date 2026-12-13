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
	"github.com/fzn0x/mixmusic/internal/youtube"
)

func relatedResponse(title string) map[string]any {
	return map[string]any{
		"contents": map[string]any{"sectionListRenderer": map[string]any{
			"contents": []any{map[string]any{"musicCarouselShelfRenderer": map[string]any{
				"header": map[string]any{"musicCarouselShelfBasicHeaderRenderer": map[string]any{
					"title": map[string]any{"runs": []any{map[string]any{"text": title}}},
				}},
				"contents": []any{map[string]any{"musicResponsiveListItemRenderer": map[string]any{
					"playlistItemData": map[string]any{"videoId": "rel1"},
					"flexColumns": []any{map[string]any{"musicResponsiveListItemFlexColumnRenderer": map[string]any{
						"text": map[string]any{"runs": []any{map[string]any{"text": "Song A"}}},
					}}},
				}}},
			}}},
		}},
	}
}

// TestRefreshRelatedBypassesMemo caches Related across normal reads, fetches
// again on RefreshRelated, updates the memo on success, and keeps the previous
// entry when a refresh fails.
func TestRefreshRelatedBypassesMemo(t *testing.T) {
	var (
		calls atomic.Int32
		fail  atomic.Bool
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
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
		n := calls.Add(1)
		title := "First pick"
		if n >= 2 {
			title = "Second pick"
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

	got, err := c.Related(ctx, track)
	if err != nil || len(got) != 1 || got[0].Title != "First pick" {
		t.Fatalf("first Related = %+v, %v", got, err)
	}
	// Normal read hits the memo.
	got, err = c.Related(ctx, track)
	if err != nil || calls.Load() != 1 || got[0].Title != "First pick" {
		t.Fatalf("cached Related = %+v (calls=%d), %v", got, calls.Load(), err)
	}
	// Failed refresh leaves the memo intact.
	fail.Store(true)
	if _, err := c.RefreshRelated(ctx, track); err == nil {
		t.Fatal("failed RefreshRelated returned nil error")
	}
	fail.Store(false)
	got, err = c.Related(ctx, track)
	if err != nil || calls.Load() != 1 || got[0].Title != "First pick" {
		t.Fatalf("after failed refresh, Related = %+v (calls=%d), %v", got, calls.Load(), err)
	}
	// Successful refresh fetches again and updates the memo.
	got, err = c.RefreshRelated(ctx, track)
	if err != nil || calls.Load() != 2 || len(got) != 1 || got[0].Title != "Second pick" {
		t.Fatalf("RefreshRelated = %+v (calls=%d), %v", got, calls.Load(), err)
	}
	got, err = c.Related(ctx, track)
	if err != nil || calls.Load() != 2 || got[0].Title != "Second pick" {
		t.Fatalf("memo after RefreshRelated = %+v (calls=%d), %v", got, calls.Load(), err)
	}
}
