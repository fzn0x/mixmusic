package youtube

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
)

// TestHomeUsesFreshVisitorWhenSignedOut omits the client's cached
// X-Goog-Visitor-Id on the first page of each signed-out Home call, carries
// the response's visitorData across that call's continuation pages, and leaves
// c.visitor undisturbed for other requests.
func TestHomeUsesFreshVisitorWhenSignedOut(t *testing.T) {
	sections := fixture(t, "home").get("contents", "singleColumnBrowseResultsRenderer", "tabs", 0, "tabRenderer", "content", "sectionListRenderer", "contents").v.([]any)
	var carousels []any
	for _, s := range sections {
		if _, ok := s.(map[string]any)["musicCarouselShelfRenderer"]; ok {
			carousels = append(carousels, s)
		}
	}
	if len(carousels) < 2 {
		t.Fatalf("the fixture has %d carousels", len(carousels))
	}

	type seen struct {
		browseID, continuation, visitor, auth, pageID string
	}
	var (
		mu       sync.Mutex
		requests []seen
		homeCall int
	)
	homePage := func(v string, token string) map[string]any {
		return map[string]any{
			"responseContext": map[string]any{"visitorData": v},
			"contents": map[string]any{"singleColumnBrowseResultsRenderer": map[string]any{"tabs": []any{
				map[string]any{"tabRenderer": map[string]any{"content": map[string]any{"sectionListRenderer": map[string]any{
					"contents": carousels[:1],
					"continuations": []any{
						map[string]any{"reloadContinuationData": map[string]any{"continuation": "RELOAD-IGNORED"}},
						map[string]any{"nextContinuationData": map[string]any{"continuation": token}},
					},
				}}}},
			}}},
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body struct {
			BrowseID     string `json:"browseId"`
			Continuation string `json:"continuation"`
		}
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		requests = append(requests, seen{
			browseID:     body.BrowseID,
			continuation: body.Continuation,
			visitor:      r.Header.Get("X-Goog-Visitor-Id"),
			auth:         r.Header.Get("Authorization"),
			pageID:       r.Header.Get("X-Goog-PageId"),
		})
		var resp any
		switch {
		case body.BrowseID == "FEmusic_home":
			homeCall++
			if homeCall == 1 {
				resp = homePage("HOME-V1", "H1")
			} else {
				resp = homePage("HOME-V2", "H2")
			}
		case body.Continuation == "H1":
			resp = map[string]any{
				"responseContext": map[string]any{"visitorData": "HOME-V1B"},
				"continuationContents": map[string]any{"sectionListContinuation": map[string]any{
					"contents":      carousels[1:2],
					"continuations": next("H1B"),
				}},
			}
		case body.Continuation == "H1B", body.Continuation == "H2":
			resp = map[string]any{
				"continuationContents": map[string]any{"sectionListContinuation": map[string]any{
					"contents": carousels[1:2],
				}},
			}
		default:
			resp = map[string]any{"responseContext": map[string]any{"visitorData": "SESSION-V"}}
		}
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	c := New()
	c.BaseURL = srv.URL
	if _, err := c.call(context.Background(), "search", map[string]any{"query": "q"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := c.visitorID(); got != "SESSION-V" {
		t.Fatalf("seeded visitor = %q, want SESSION-V", got)
	}

	first, err := c.Home(context.Background())
	if err != nil || len(first) != 3 {
		t.Fatalf("first Home = %d shelves, %v", len(first), err)
	}
	second, err := c.Home(context.Background())
	if err != nil || len(second) != 2 {
		t.Fatalf("second Home = %d shelves, %v", len(second), err)
	}
	if got := c.visitorID(); got != "SESSION-V" {
		t.Errorf("c.visitor after Home = %q, want SESSION-V", got)
	}

	wantVisitors := []string{"", "", "HOME-V1", "HOME-V1B", "", "HOME-V2"}
	var gotVisitors []string
	for _, req := range requests {
		gotVisitors = append(gotVisitors, req.visitor)
	}
	if !slices.Equal(gotVisitors, wantVisitors) {
		t.Errorf("visitor headers = %q, want %q", gotVisitors, wantVisitors)
	}
}

// TestSignedInFeedsKeepSessionVisitor verifies that signed-in Home, Explore,
// Related, and Radio requests keep sending the account session's persistent
// X-Goog-Visitor-Id instead of resetting into cold-start visitor buckets.
func TestSignedInFeedsKeepSessionVisitor(t *testing.T) {
	sections := fixture(t, "home").get("contents", "singleColumnBrowseResultsRenderer", "tabs", 0, "tabRenderer", "content", "sectionListRenderer", "contents").v.([]any)
	var carousels []any
	for _, s := range sections {
		if _, ok := s.(map[string]any)["musicCarouselShelfRenderer"]; ok {
			carousels = append(carousels, s)
		}
	}

	var (
		mu       sync.Mutex
		visitors []string
		auths    []string
		pageIDs  []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body struct {
			BrowseID     string `json:"browseId"`
			Continuation string `json:"continuation"`
			PlaylistID   string `json:"playlistId"`
		}
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		visitors = append(visitors, r.Header.Get("X-Goog-Visitor-Id"))
		auths = append(auths, r.Header.Get("Authorization"))
		pageIDs = append(pageIDs, r.Header.Get("X-Goog-PageId"))
		mu.Unlock()
		switch {
		case body.BrowseID == "FEmusic_home":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"responseContext": map[string]any{"visitorData": "SESSION-V"},
				"contents": map[string]any{"singleColumnBrowseResultsRenderer": map[string]any{"tabs": []any{
					map[string]any{"tabRenderer": map[string]any{"content": map[string]any{"sectionListRenderer": map[string]any{
						"contents":      carousels[:1],
						"continuations": next("H1"),
					}}}},
				}}},
			})
		case body.Continuation == "H1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"responseContext": map[string]any{"visitorData": "SESSION-V"},
				"continuationContents": map[string]any{"sectionListContinuation": map[string]any{
					"contents": carousels[1:2],
				}},
			})
		case body.BrowseID == "FEmusic_explore":
			_ = json.NewEncoder(w).Encode(map[string]any{"responseContext": map[string]any{"visitorData": "SESSION-V"}})
		case r.URL.Path == "/youtubei/v1/next" && body.PlaylistID != "":
			_ = json.NewEncoder(w).Encode(map[string]any{"responseContext": map[string]any{"visitorData": "SESSION-V"}})
		case r.URL.Path == "/youtubei/v1/next":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"responseContext": map[string]any{"visitorData": "SESSION-V"},
				"contents": map[string]any{"singleColumnMusicWatchNextResultsRenderer": map[string]any{
					"tabbedRenderer": map[string]any{"watchNextTabbedResultsRenderer": map[string]any{
						"tabs": []any{map[string]any{"tabRenderer": map[string]any{
							"endpoint": map[string]any{"browseEndpoint": map[string]any{"browseId": "MPTRt_test"}},
						}}},
					}},
				}},
			})
		case body.BrowseID == "MPTRt_test":
			_ = json.NewEncoder(w).Encode(map[string]any{"responseContext": map[string]any{"visitorData": "SESSION-V"}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"responseContext": map[string]any{"visitorData": "SESSION-V"}})
		}
	}))
	defer srv.Close()

	c := New()
	c.BaseURL = srv.URL
	c.SetCookies(session)
	c.SetChannel("brand-1")
	ctx := context.Background()
	if _, err := c.call(ctx, "search", map[string]any{"query": "q"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Home(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Explore(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Related(ctx, "vid1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Radio(ctx, "vid1"); err != nil {
		t.Fatal(err)
	}

	want := []string{"", "SESSION-V", "SESSION-V", "SESSION-V", "SESSION-V", "SESSION-V", "SESSION-V"}
	if !slices.Equal(visitors, want) {
		t.Errorf("signed-in visitor headers = %q, want %q", visitors, want)
	}
	for i := range visitors {
		if auths[i] == "" || pageIDs[i] != "brand-1" {
			t.Errorf("request %d lost signed-in headers: auth=%q pageID=%q", i, auths[i], pageIDs[i])
		}
	}
}

// TestExploreRelatedRadioUseFreshVisitor omits the cached visitor ID on
// Explore, Related (carrying next's visitorData to its browse call), and
// RadioOf without overwriting c.visitor.
func TestExploreRelatedRadioUseFreshVisitor(t *testing.T) {
	var (
		mu       sync.Mutex
		visitors []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body struct {
			BrowseID   string `json:"browseId"`
			PlaylistID string `json:"playlistId"`
		}
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		visitors = append(visitors, r.Header.Get("X-Goog-Visitor-Id"))
		mu.Unlock()
		switch {
		case r.URL.Path == "/youtubei/v1/browse" && body.BrowseID == "FEmusic_explore":
			_ = json.NewEncoder(w).Encode(map[string]any{"responseContext": map[string]any{"visitorData": "EXPLORE-V"}})
		case r.URL.Path == "/youtubei/v1/next" && body.PlaylistID != "":
			_ = json.NewEncoder(w).Encode(map[string]any{"responseContext": map[string]any{"visitorData": "RADIO-V"}})
		case r.URL.Path == "/youtubei/v1/next":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"responseContext": map[string]any{"visitorData": "REL-V"},
				"contents": map[string]any{"singleColumnMusicWatchNextResultsRenderer": map[string]any{
					"tabbedRenderer": map[string]any{"watchNextTabbedResultsRenderer": map[string]any{
						"tabs": []any{map[string]any{"tabRenderer": map[string]any{
							"endpoint": map[string]any{"browseEndpoint": map[string]any{"browseId": "MPTRt_test"}},
						}}},
					}},
				}},
			})
		case r.URL.Path == "/youtubei/v1/browse" && body.BrowseID == "MPTRt_test":
			_ = json.NewEncoder(w).Encode(map[string]any{"responseContext": map[string]any{"visitorData": "REL-V2"}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := New()
	c.BaseURL = srv.URL
	c.setVisitorID("PINNED-V")
	ctx := context.Background()
	if _, err := c.Explore(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Related(ctx, "vid1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Radio(ctx, "vid1"); err != nil {
		t.Fatal(err)
	}
	want := []string{"", "", "REL-V", ""}
	if !slices.Equal(visitors, want) {
		t.Errorf("visitor headers = %q, want %q", visitors, want)
	}
	if got := c.visitorID(); got != "PINNED-V" {
		t.Errorf("c.visitor = %q, want PINNED-V", got)
	}
}

// TestVisitorClearedOnIdentityChange drops c.visitor when cookies, account,
// brand channel, or off state change, and keeps account probes isolated from
// c.visitor.
func TestVisitorClearedOnIdentityChange(t *testing.T) {
	var seen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Get("X-Goog-Visitor-Id")
		_ = json.NewEncoder(w).Encode(map[string]any{"responseContext": map[string]any{"visitorData": "PROBE-V"}})
	}))
	defer srv.Close()

	c := New()
	c.BaseURL = srv.URL
	c.setVisitorID("V0")
	c.SetCookies(session)
	if c.visitorID() != "" {
		t.Errorf("SetCookies kept %q", c.visitorID())
	}

	c.setVisitorID("V1")
	c.SetChannel("") // no-op
	if c.visitorID() != "V1" {
		t.Errorf("no-op SetChannel dropped %q", c.visitorID())
	}
	c.SetChannel("brand-1")
	if c.visitorID() != "" {
		t.Errorf("SetChannel kept %q", c.visitorID())
	}

	c.setVisitorID("V2")
	c.SetAuthUser(0) // no-op
	if c.visitorID() != "V2" {
		t.Errorf("no-op SetAuthUser dropped %q", c.visitorID())
	}
	c.SetAuthUser(1)
	if c.visitorID() != "" {
		t.Errorf("SetAuthUser kept %q", c.visitorID())
	}

	c.setVisitorID("V3")
	c.SetAccount(1, "brand-1") // no-op
	if c.visitorID() != "V3" {
		t.Errorf("no-op SetAccount dropped %q", c.visitorID())
	}
	c.SetAccount(2, "")
	if c.visitorID() != "" {
		t.Errorf("SetAccount kept %q", c.visitorID())
	}

	c.setVisitorID("V4")
	c.SetOff(false) // no-op
	if c.visitorID() != "V4" {
		t.Errorf("no-op SetOff dropped %q", c.visitorID())
	}
	c.SetOff(true)
	if c.visitorID() != "" {
		t.Errorf("SetOff kept %q", c.visitorID())
	}
	c.SetOff(false)

	c.setVisitorID("V5")
	acct := 1
	if _, err := c.callWith(context.Background(), musicClient, "account/account_menu", map[string]any{}, nil, callOptions{account: &acct, probe: true}); err != nil {
		t.Fatal(err)
	}
	if seen != "" || c.visitorID() != "V5" {
		t.Errorf("probe sent %q and left c.visitor = %q, want \"\" and V5", seen, c.visitorID())
	}
}
