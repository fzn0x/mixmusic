package youtube

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// moreButton is the More button of a shelf's header, with the endpoint it
// opens.
func moreButton(text string, endpoint map[string]any) map[string]any {
	return map[string]any{"moreContentButton": map[string]any{"buttonRenderer": map[string]any{
		"text":               map[string]any{"runs": []any{map[string]any{"text": text}}},
		"navigationEndpoint": endpoint,
	}}}
}

// browseEndpoint is an endpoint that opens the page id, of the kind pt if
// set, with params if set.
func browseEndpoint(id, params, pt string) map[string]any {
	end := map[string]any{"browseId": id}
	if params != "" {
		end["params"] = params
	}
	if pt != "" {
		end["browseEndpointContextSupportedConfigs"] = map[string]any{"browseEndpointContextMusicConfig": map[string]any{"pageType": pt}}
	}
	return map[string]any{"browseEndpoint": end}
}

// The More button of a header tells the page it opens, with its
// parameters, what it says and the kind of page; a button that plays the
// shelf, and a header without one, open none.
func TestShelfMore(t *testing.T) {
	for _, c := range []struct {
		name                    string
		header                  map[string]any
		id, params, label, kind string
	}{
		{"a page of YouTube Music's own", moreButton("More", browseEndpoint("FEmusic_listen_again", "ggMCCAI%3D", "")),
			"FEmusic_listen_again", "ggMCCAI%3D", "More", ""},
		{"an artist", moreButton("More", browseEndpoint("UCdmrbmWDzVHOtrWyFSLDzLg", "", pageTypeArtist)),
			"UCdmrbmWDzVHOtrWyFSLDzLg", "", "More", pageTypeArtist},
		{"the user's recaps", moreButton("More", browseEndpoint("UC93x5w-V7qZ2vC1c0kuFWqQ", "", pageTypeChannel)),
			"UC93x5w-V7qZ2vC1c0kuFWqQ", "", "More", pageTypeChannel},
		{"the history", moreButton("History", browseEndpoint("FEmusic_history", "", "")),
			"FEmusic_history", "", "History", ""},
		{"Play all", moreButton("Play all", map[string]any{"watchEndpoint": map[string]any{"videoId": "tdS3ijuqxW4", "params": "Kgt0"}}),
			"", "", "", ""},
		{"no button", map[string]any{"title": map[string]any{"runs": []any{map[string]any{"text": "Quick picks"}}}},
			"", "", "", ""},
		{"title-linked artist spotlight", map[string]any{"title": map[string]any{"runs": []any{map[string]any{
			"text":               "RJ Pasin",
			"navigationEndpoint": browseEndpoint("UCQoj3J5ZmicxsBkHnYZgC3A", "", pageTypeArtist),
		}}}},
			"UCQoj3J5ZmicxsBkHnYZgC3A", "", "", pageTypeArtist},
	} {
		id, params, label, pt := shelfMore(node{c.header})
		if id != c.id || params != c.params || label != c.label || pt != c.kind {
			t.Errorf("%s: shelfMore = %q, %q, %q, %q, want %q, %q, %q, %q", c.name, id, params, label, pt, c.id, c.params, c.label, c.kind)
		}
	}
}

// The shelves of a page keep what their More buttons open, beside their
// keys: Long listening's opens a mood, and Quick picks' plays it.
func TestShelvesKeepMore(t *testing.T) {
	byTitle := map[string]media.Shelf{}
	for _, sh := range parseShelves(fixture(t, "home-shelf-keys")) {
		byTitle[sh.Title] = sh
	}
	long, ok := byTitle["Long listening"]
	if !ok {
		t.Fatalf("no Long listening among %d shelves", len(byTitle))
	}
	if long.MoreID != "FEmusic_moods_and_genres_category" || long.MoreParams != "ggMPOg1uX1JOQWZFeDByc2Jm" || long.MoreLabel != "More" || long.MorePageType != "" {
		t.Errorf("Long listening opens %q, %q, %q, %q", long.MoreID, long.MoreParams, long.MoreLabel, long.MorePageType)
	}
	if quick, ok := byTitle["Quick picks"]; !ok || quick.MoreID != "" || quick.MoreParams != "" || quick.MoreLabel != "" {
		t.Errorf("Quick picks, whose button plays it, opens %q, %q, %q (found %v)", quick.MoreID, quick.MoreParams, quick.MoreLabel, ok)
	}
}

// morePages answers browse requests as pages does, and keeps what each
// asked: a token it has no page for fails, as a page YouTube can't give.
func morePages(t *testing.T, byToken map[string]any) (*Client, func() []map[string]any) {
	t.Helper()
	var (
		mu    sync.Mutex
		asked []map[string]any
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var body map[string]any
		json.Unmarshal(data, &body)
		mu.Lock()
		asked = append(asked, body)
		mu.Unlock()
		token, _ := body["continuation"].(string)
		page, ok := byToken[token]
		if !ok {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		json.NewEncoder(w).Encode(page)
	}))
	t.Cleanup(srv.Close)
	c := New()
	c.BaseURL = srv.URL
	return c, func() []map[string]any {
		mu.Lock()
		defer mu.Unlock()
		return append([]map[string]any{}, asked...)
	}
}

// sectionsPage is a browse page of sections, which go on from token if
// set.
func sectionsPage(sections []any, token string) map[string]any {
	list := map[string]any{"contents": sections}
	if token != "" {
		list["continuations"] = next(token)
	}
	return map[string]any{"contents": map[string]any{"singleColumnBrowseResultsRenderer": map[string]any{"tabs": []any{
		map[string]any{"tabRenderer": map[string]any{"content": map[string]any{"sectionListRenderer": list}}},
	}}}}
}

// The page of a shelf as Listen again is one grid, which comes in parts:
// they are one shelf, read for two parts more and no further.
func TestBrowseShelfMoreGrid(t *testing.T) {
	albums := carouselItems(t, fixture(t, "explore"), "New albums & singles")
	if len(albums) < 5 {
		t.Fatalf("the fixture has %d albums", len(albums))
	}
	grid := func(items []any, token string) map[string]any {
		return map[string]any{"items": items, "continuations": next(token)}
	}
	c, asked := morePages(t, map[string]any{
		"":   sectionsPage([]any{map[string]any{"gridRenderer": grid(albums[:2], "G1")}}, ""),
		"G1": map[string]any{"continuationContents": map[string]any{"gridContinuation": grid(albums[2:3], "G2")}},
		"G2": map[string]any{"continuationContents": map[string]any{"gridContinuation": grid(albums[3:4], "G3")}},
		"G3": map[string]any{"continuationContents": map[string]any{"gridContinuation": grid(albums[4:5], "G4")}},
	})
	shelves, err := c.BrowseShelfMore(context.Background(), "FEmusic_listen_again", "ggMCCAI%3D")
	if err != nil {
		t.Fatal(err)
	}
	if len(shelves) != 1 || len(shelves[0].Items) != 4 {
		t.Fatalf("read %d shelves, the first of %d items, want one of the 4 albums of three parts", len(shelves), firstItems(shelves))
	}
	for i, it := range shelves[0].Items {
		if it.Kind != media.ItemAlbum {
			t.Errorf("item %d is a %s, want an album", i, it.Kind)
		}
	}
	reqs := asked()
	if len(reqs) != 3 {
		t.Fatalf("asked %d times, want the page and %d parts more", len(reqs), maxMorePages)
	}
	if reqs[0]["browseId"] != "FEmusic_listen_again" || reqs[0]["params"] != "ggMCCAI%3D" {
		t.Errorf("asked for the page %v with params %v", reqs[0]["browseId"], reqs[0]["params"])
	}
	if reqs[1]["continuation"] != "G1" || reqs[2]["continuation"] != "G2" {
		t.Errorf("went on from %v then %v, want G1 then G2", reqs[1]["continuation"], reqs[2]["continuation"])
	}
}

// The page of an artist's or a mood's shelf has several shelves, which
// come a few at a time; a page asked for without parameters sends none.
func TestBrowseShelfMoreShelves(t *testing.T) {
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
	c, asked := morePages(t, map[string]any{
		"":   sectionsPage(carousels[:2], "S1"),
		"S1": map[string]any{"continuationContents": map[string]any{"sectionListContinuation": map[string]any{"contents": carousels[:1]}}},
	})
	shelves, err := c.BrowseShelfMore(context.Background(), "UCdmrbmWDzVHOtrWyFSLDzLg", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(shelves) != 3 {
		t.Fatalf("read %d shelves, want the 3 of two parts", len(shelves))
	}
	if shelves[0].Title != shelves[2].Title || shelves[0].Title == shelves[1].Title {
		t.Errorf("shelves %q, %q, %q are out of order", shelves[0].Title, shelves[1].Title, shelves[2].Title)
	}
	reqs := asked()
	if len(reqs) != 2 {
		t.Fatalf("asked %d times, want the page and the part after it", len(reqs))
	}
	if _, has := reqs[0]["params"]; has || reqs[0]["browseId"] != "UCdmrbmWDzVHOtrWyFSLDzLg" {
		t.Errorf("asked for the page %v, with params: %v", reqs[0]["browseId"], has)
	}
}

// A part that fails keeps what came before it, and a page that fails says
// so.
func TestBrowseShelfMoreFails(t *testing.T) {
	albums := carouselItems(t, fixture(t, "explore"), "New albums & singles")
	c, _ := morePages(t, map[string]any{
		"": sectionsPage([]any{map[string]any{"gridRenderer": map[string]any{"items": albums[:2], "continuations": next("gone")}}}, ""),
	})
	shelves, err := c.BrowseShelfMore(context.Background(), "FEmusic_new_releases_albums", "")
	if err != nil || len(shelves) != 1 || len(shelves[0].Items) != 2 {
		t.Errorf("a part that failed left %d shelves of %d items, %v, want the 2 albums of the page", len(shelves), firstItems(shelves), err)
	}
	down, _ := morePages(t, map[string]any{})
	if shelves, err := down.BrowseShelfMore(context.Background(), "FEmusic_new_releases_albums", ""); err == nil {
		t.Errorf("a page that failed gave %d shelves and no error", len(shelves))
	}
}

// firstItems is how many items the first of shelves holds.
func firstItems(shelves []media.Shelf) int {
	if len(shelves) == 0 {
		return 0
	}
	return len(shelves[0].Items)
}
