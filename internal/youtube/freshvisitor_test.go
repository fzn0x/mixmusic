package youtube

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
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

// TestSignedOutExploreKeepsAndRelatedRadioOmitVisitor keeps sending and
// storing the cached visitor ID on signed-out Explore, while omitting it on
// signed-out Related (carrying next's visitorData to its browse call) and
// RadioOf without overwriting c.visitor.
func TestSignedOutExploreKeepsAndRelatedRadioOmitVisitor(t *testing.T) {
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
	want := []string{"PINNED-V", "", "REL-V", ""}
	if !slices.Equal(visitors, want) {
		t.Errorf("visitor headers = %q, want %q", visitors, want)
	}
	if got := c.visitorID(); got != "EXPLORE-V" {
		t.Errorf("c.visitor = %q, want EXPLORE-V", got)
	}
}

// TestVisitorClearedOnIdentityChange drops c.visitor when cookies, account,
// brand channel, or off state change, and ignores no-op updates.
func TestVisitorClearedOnIdentityChange(t *testing.T) {
	c := New()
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
}

// TestProbeAndAccountCallsSendCachedVisitor verifies that probe and account
// calls still send the cached X-Goog-Visitor-Id (signed in and out), while
// probe and alternate-account calls leave c.visitor untouched and Account
// updates it.
func TestProbeAndAccountCallsSendCachedVisitor(t *testing.T) {
	var (
		mu   sync.Mutex
		seen string
		resp string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = r.Header.Get("X-Goog-Visitor-Id")
		body := resp
		mu.Unlock()
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()

	acct := 1
	cases := []struct {
		name     string
		signedIn bool
		opts     callOptions
	}{
		{name: "signed-in probe", signedIn: true, opts: callOptions{probe: true}},
		{name: "signed-in account override", signedIn: true, opts: callOptions{account: &acct}},
		{name: "signed-in probe account override", signedIn: true, opts: callOptions{account: &acct, probe: true}},
		{name: "signed-out probe", signedIn: false, opts: callOptions{probe: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := New()
			c.BaseURL = srv.URL
			if tc.signedIn {
				c.SetCookies(session)
			}
			c.setVisitorID("V5")
			mu.Lock()
			seen = ""
			resp = `{"responseContext":{"visitorData":"PROBE-V"}}`
			mu.Unlock()
			if _, err := c.callWith(context.Background(), musicClient, "account/account_menu", map[string]any{}, nil, tc.opts); err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			gotSeen := seen
			mu.Unlock()
			if gotSeen != "V5" || c.visitorID() != "V5" {
				t.Errorf("sent %q and left c.visitor = %q, want V5 and V5", gotSeen, c.visitorID())
			}
		})
	}

	c := New()
	c.BaseURL = srv.URL
	c.SetCookies(session)
	c.setVisitorID("V5")
	mu.Lock()
	seen = ""
	resp = `{"responseContext":{"visitorData":"PROBE-V"},"actions":[{"openPopupAction":{"popup":{"multiPageMenuRenderer":{"header":{"activeAccountHeaderRenderer":{"accountName":{"simpleText":"Ada"}}}}}}}]}`
	mu.Unlock()
	if _, err := c.probeAccount(context.Background(), &acct); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	gotSeen := seen
	mu.Unlock()
	if gotSeen != "V5" || c.visitorID() != "V5" {
		t.Errorf("probeAccount sent %q and left c.visitor = %q, want V5 and V5", gotSeen, c.visitorID())
	}

	mu.Lock()
	seen = ""
	resp = `{"responseContext":{"visitorData":"ACCT-V"},"actions":[{"openPopupAction":{"popup":{"multiPageMenuRenderer":{"header":{"activeAccountHeaderRenderer":{"accountName":{"simpleText":"Ada"}}}}}}}]}`
	mu.Unlock()
	if _, err := c.Account(context.Background()); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	gotSeen = seen
	mu.Unlock()
	if gotSeen != "V5" || c.visitorID() != "ACCT-V" {
		t.Errorf("Account sent %q and left c.visitor = %q, want V5 and ACCT-V", gotSeen, c.visitorID())
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResponse(req *http.Request, body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}
}

// TestInFlightRequestDoesNotRestoreStaleVisitor ensures a request that started
// before an identity change cannot write the old identity's visitorData back
// after the switch, and cannot overwrite a newer identity's visitor ID.
func TestInFlightRequestDoesNotRestoreStaleVisitor(t *testing.T) {
	other := []*http.Cookie{{Name: "SAPISID", Value: "other-session-cookie"}}
	cases := []struct {
		name      string
		mutate    func(*Client)
		wantAfter string
	}{
		{
			name: "SetChannel same cookies",
			mutate: func(c *Client) {
				c.SetChannel("brand-2")
			},
			wantAfter: "",
		},
		{
			name: "SetChannel switch and back",
			mutate: func(c *Client) {
				c.SetChannel("brand-2")
				c.SetChannel("brand-1")
			},
			wantAfter: "",
		},
		{
			name: "SetAccount",
			mutate: func(c *Client) {
				c.SetAccount(1, "brand-2")
			},
			wantAfter: "",
		},
		{
			name: "SetAuthUser",
			mutate: func(c *Client) {
				c.SetAuthUser(2)
			},
			wantAfter: "",
		},
		{
			name: "SetCookies new session",
			mutate: func(c *Client) {
				c.SetCookies(other)
			},
			wantAfter: "",
		},
		{
			name: "SetCookies sign out",
			mutate: func(c *Client) {
				c.SetCookies(nil)
			},
			wantAfter: "",
		},
		{
			name: "SetOff",
			mutate: func(c *Client) {
				c.SetOff(true)
			},
			wantAfter: "",
		},
		{
			name: "no-op SetChannel keeps write",
			mutate: func(c *Client) {
				c.SetChannel("brand-1")
			},
			wantAfter: "STALE-V",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			started := make(chan string, 1)
			release := make(chan struct{})
			var seq atomic.Int32
			c := New()
			c.HTTP = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if seq.Add(1) == 1 {
					started <- r.Header.Get("X-Goog-Visitor-Id")
					<-release
					return jsonResponse(r, `{"responseContext":{"visitorData":"STALE-V"}}`), nil
				}
				return jsonResponse(r, `{"responseContext":{"visitorData":"NEW-V"}}`), nil
			})}
			c.SetCookies(session)
			c.SetChannel("brand-1")
			c.setVisitorID("OLD-V")

			done := make(chan error, 1)
			go func() {
				_, err := c.call(context.Background(), "browse", map[string]any{"browseId": "FEmusic_home"}, nil)
				done <- err
			}()

			if sent := <-started; sent != "OLD-V" {
				close(release)
				t.Fatalf("in-flight request sent %q, want OLD-V", sent)
			}
			tc.mutate(c)
			if tc.wantAfter == "" && c.visitorID() != "" {
				close(release)
				t.Fatalf("c.visitor immediately after switch = %q, want empty", c.visitorID())
			}
			close(release)
			if err := <-done; err != nil {
				t.Fatalf("in-flight call error: %v", err)
			}
			if got := c.visitorID(); got != tc.wantAfter {
				t.Errorf("c.visitor after stale response = %q, want %q", got, tc.wantAfter)
			}
			if tc.wantAfter == "" {
				if _, err := c.call(context.Background(), "browse", map[string]any{"browseId": "FEmusic_home"}, nil); err != nil {
					t.Fatalf("follow-up call error: %v", err)
				}
				if got := c.visitorID(); got != "NEW-V" {
					t.Errorf("c.visitor after follow-up = %q, want NEW-V", got)
				}
			}
		})
	}

	t.Run("stale response does not overwrite newer identity visitor", func(t *testing.T) {
		started := make(chan struct{})
		release := make(chan struct{})
		var seq atomic.Int32
		c := New()
		c.HTTP = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if seq.Add(1) == 1 {
				close(started)
				<-release
				return jsonResponse(r, `{"responseContext":{"visitorData":"STALE-V"}}`), nil
			}
			if got := r.Header.Get("X-Goog-Visitor-Id"); got != "" {
				t.Errorf("new identity request sent stale visitor %q", got)
			}
			return jsonResponse(r, `{"responseContext":{"visitorData":"NEW-V"}}`), nil
		})}
		c.SetCookies(session)
		c.SetChannel("brand-1")
		c.setVisitorID("OLD-V")

		done := make(chan error, 1)
		go func() {
			_, err := c.Home(context.Background())
			done <- err
		}()
		<-started
		c.SetChannel("brand-2")
		if _, err := c.Home(context.Background()); err != nil {
			close(release)
			t.Fatalf("new identity Home error: %v", err)
		}
		if got := c.visitorID(); got != "NEW-V" {
			close(release)
			t.Fatalf("c.visitor before stale release = %q, want NEW-V", got)
		}
		close(release)
		if err := <-done; err != nil {
			t.Fatalf("stale Home error: %v", err)
		}
		if got := c.visitorID(); got != "NEW-V" {
			t.Errorf("c.visitor after stale release = %q, want NEW-V", got)
		}
	})
}
