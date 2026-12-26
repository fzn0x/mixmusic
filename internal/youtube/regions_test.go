package youtube

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestRegions(t *testing.T) {
	if len(Regions) < 109 {
		t.Errorf("%d regions, want the 109 of i18nRegions or more", len(Regions))
	}
	if !slices.IsSorted(Regions) || len(slices.Compact(slices.Clone(Regions))) != len(Regions) {
		t.Error("Regions aren't sorted, once each: IsRegion searches them")
	}
	for _, code := range Regions {
		if len(code) != 2 || code[0] < 'A' || code[0] > 'Z' || code[1] < 'A' || code[1] > 'Z' {
			t.Errorf("region %q isn't a code of ISO 3166-1", code)
		}
	}
	if !IsRegion(DefaultRegion) || !IsRegion("ID") || IsRegion("id") || IsRegion("CN") || IsRegion("") {
		t.Error("IsRegion tells wrong")
	}
}

func TestRegionOf(t *testing.T) {
	for locale, want := range map[string]string{
		"id-ID":                   "ID",
		"en-GB-u-fw-mon-hc-h23":   "GB",
		"zh-Hant-TW":              "TW",
		"sr-Latn-RS":              "RS",
		"de_AT.UTF-8":             "AT",
		"en":                      "US",
		"":                        "US",
		"zh-CN":                   "US", // YouTube has no content region of China
		"es-419":                  "US",
		"US":                      "US",
		"ja-JP@calendar=japanese": "JP",
	} {
		if got := RegionOf(locale); got != want {
			t.Errorf("RegionOf(%q) = %q, want %q", locale, got, want)
		}
	}
}

// TestSetRegion sends the region chosen as gl, from the next request on,
// and the language as hl, English still.
func TestSetRegion(t *testing.T) {
	var asked [][2]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatal(err)
		}
		client := parseNode(payload).get("context", "client")
		asked = append(asked, [2]string{client.get("gl").str(), client.get("hl").str()})
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	c := New()
	c.BaseURL = srv.URL
	for _, region := range []string{"", "ID", "JP"} {
		if region != "" {
			c.SetRegion(region)
		}
		if _, err := c.call(context.Background(), "browse", map[string]any{"browseId": "FEmusic_charts"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	want := [][2]string{{"US", "en"}, {"ID", "en"}, {"JP", "en"}}
	if !slices.Equal(asked, want) {
		t.Errorf("gl and hl = %v, want %v", asked, want)
	}
}

// TestSearchHere names no region as it looks for what is to play, and the one
// chosen where YouTube Music isn't (#1760). A search that fails stays failed.
func TestSearchHere(t *testing.T) {
	recorded, err := os.ReadFile(filepath.Join("testdata", "search-songs.json"))
	if err != nil {
		t.Fatal(err)
	}
	type answer struct {
		status int
		body   string
	}
	found, none := answer{200, string(recorded)}, answer{200, "{}"}
	for _, c := range []struct {
		what          string
		answers       []answer
		want          []any // the gl of each request, nil for none
		items, failed bool
	}{
		{"found where the user is", []answer{found}, []any{nil}, true, false},
		{"nothing where the user is", []answer{none, found}, []any{nil, "JP"}, true, false},
		{"no YouTube Music where the user is", []answer{{400, "{}"}, found}, []any{nil, "JP"}, true, false},
		{"nothing in either", []answer{none, none}, []any{nil, "JP"}, false, false},
		{"refused", []answer{{403, "{}"}, found}, []any{nil}, false, true},
		{"down", []answer{{503, "{}"}, found}, []any{nil}, false, true},
	} {
		var asked []any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Context struct{ Client map[string]any }
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			a := c.answers[min(len(asked), len(c.answers)-1)]
			asked = append(asked, body.Context.Client["gl"])
			w.WriteHeader(a.status)
			w.Write([]byte(a.body))
		}))
		yt := New()
		yt.BaseURL = srv.URL
		yt.SetRegion("JP")
		items, err := Here{yt}.Search(context.Background(), "a song", FilterSongs)
		if err != nil != c.failed || len(items) > 0 != c.items || !slices.Equal(asked, c.want) {
			t.Errorf("%s: %d items, %v, asking for %v, not %v", c.what, len(items), err, asked, c.want)
		}
		srv.Close()
	}
}

// TestShelfThatFailsIsLeftOut leaves out of a page the shelf that fails
// to read, and keeps the others.
func TestShelfThatFailsIsLeftOut(t *testing.T) {
	page := fixture(t, "home")
	all := parseShelves(page)
	if len(all) < 2 {
		t.Fatalf("home holds %d shelves", len(all))
	}
	read := shelfItems
	defer func() { shelfItems = read }()
	calls := 0
	shelfItems = func(contents []node) []media.Item {
		if calls++; calls == 1 {
			panic("a shelf unlike those read before")
		}
		return read(contents)
	}
	got := parseShelves(page)
	if len(got) != len(all)-1 || got[0].Title != all[1].Title {
		t.Errorf("shelves = %d, the first left out of %d", len(got), len(all))
	}
}

// TestChartsOfRegion asks for the charts of the client's region by the
// form of their menu of countries, as gl alone leaves them those of the
// network's country.
func TestChartsOfRegion(t *testing.T) {
	charts, err := os.ReadFile(filepath.Join("testdata", "charts.json"))
	if err != nil {
		t.Fatal(err)
	}
	var forms []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatal(err)
		}
		n := parseNode(payload)
		if n.get("browseId").str() != "FEmusic_charts" {
			t.Errorf("browseId = %q", n.get("browseId").str())
		}
		forms = append(forms, n.get("formData", "selectedValues", 0).str()+"/"+n.get("context", "client", "gl").str())
		w.Write(charts)
	}))
	defer srv.Close()
	c := New()
	c.BaseURL = srv.URL
	c.SetRegion("JP")
	shelves, err := c.Charts(context.Background())
	if err != nil || len(shelves) == 0 {
		t.Fatalf("charts: %d shelves, %v", len(shelves), err)
	}
	if !slices.Equal(forms, []string{"JP/JP"}) {
		t.Errorf("charts asked as %q, want JP/JP", forms)
	}
}
