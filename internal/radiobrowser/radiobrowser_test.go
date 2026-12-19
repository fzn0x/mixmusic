package radiobrowser

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

const stationJSON = `[
 {"stationuuid":"960e57c5-0601-11e8-ae97-52543be04c81","name":" Jazz FM ","url":"http://jazz.example/list.pls","url_resolved":"http://jazz.example:8000/live","homepage":"http://jazz.example/","favicon":"http://jazz.example/logo.png","tags":"jazz, smooth ,,lounge","country":"France","countrycode":"FR","language":"french","codec":"MP3","bitrate":128,"votes":10,"clickcount":99,"lastcheckok":1,"hls":0},
 {"stationuuid":"11111111-2222-3333-4444-555555555555","name":"No address","url":"","url_resolved":"","lastcheckok":1},
 {"stationuuid":"","name":"No uuid","url":"http://x.example/"},
 {"stationuuid":"22222222-2222-3333-4444-555555555555","name":"Broken","url":"http://b.example/","lastcheckok":0,"hls":1}
]`

func testClient(t *testing.T, h http.Handler) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Client{UserAgent: "MixMusic/test", Servers: func(context.Context) ([]string, error) { return []string{srv.URL}, nil }}
}

func TestSearchAsksAsTheDirectoryDocuments(t *testing.T) {
	var got *http.Request
	c := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.Write([]byte(stationJSON))
	}))
	out, err := c.Search(context.Background(), Query{Name: " jazz ", CountryCode: "FR", Tag: "lounge", Codec: "MP3", Language: "french", Limit: 500, Offset: 30})
	if err != nil {
		t.Fatal(err)
	}
	if got.URL.Path != "/json/stations/search" {
		t.Errorf("path = %q", got.URL.Path)
	}
	if ua := got.Header.Get("User-Agent"); ua != "MixMusic/test" {
		t.Errorf("User-Agent = %q: the directory asks for the app's name", ua)
	}
	q := got.URL.Query()
	for k, want := range map[string]string{"name": "jazz", "countrycode": "FR", "tag": "lounge", "codec": "MP3", "language": "french",
		"limit": "100", "offset": "30", "hidebroken": "true", "order": "clickcount", "reverse": "true"} {
		if q.Get(k) != want {
			t.Errorf("%s = %q, want %q", k, q.Get(k), want)
		}
	}
	if q.Has("country") {
		t.Errorf("an empty filter was sent: %v", q)
	}
	// Those with no UUID, name or address are left out.
	if len(out) != 2 || out[0].UUID != "960e57c5-0601-11e8-ae97-52543be04c81" || out[1].Name != "Broken" {
		t.Fatalf("stations = %+v", out)
	}
	s := out[0]
	if s.Name != "Jazz FM" || s.Address() != "http://jazz.example:8000/live" || !slices.Equal(s.Tags, []string{"jazz", "smooth", "lounge"}) ||
		s.Codec != "MP3" || s.Bitrate != 128 || !s.Working || s.HLS || s.Favicon != "http://jazz.example/logo.png" || s.CountryCode != "FR" {
		t.Errorf("station = %+v", s)
	}
	if b := out[1]; b.Working || !b.HLS {
		t.Errorf("broken = %+v", b)
	}
}

func TestSearchByNameOrderAndDefaults(t *testing.T) {
	var q map[string][]string
	c := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q = r.URL.Query()
		w.Write([]byte("[]"))
	}))
	if _, err := c.Search(context.Background(), Query{ByName: true}); err != nil {
		t.Fatal(err)
	}
	if q["order"][0] != "name" || q["limit"][0] != "30" || len(q["reverse"]) != 0 {
		t.Errorf("query = %v", q)
	}
}

func TestStartCountsTheStationAndReturnsItsAddress(t *testing.T) {
	var path string
	c := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Write([]byte(`{"ok":true,"message":"retrieved station url","stationuuid":"960e57c5-0601-11e8-ae97-52543be04c81","name":"Jazz FM","url":"http://jazz.example:8000/live"}`))
	}))
	addr, err := c.Start(context.Background(), "960e57c5-0601-11e8-ae97-52543be04c81")
	if err != nil || addr != "http://jazz.example:8000/live" {
		t.Fatalf("Start = %q, %v", addr, err)
	}
	if path != "/json/url/960e57c5-0601-11e8-ae97-52543be04c81" {
		t.Errorf("path = %q", path)
	}
	// A UUID is hex and dashes: nothing else makes a path.
	for _, bad := range []string{"", "../../json/stations", "960e57c5-0601-11e8-ae97-52543be04c8?", "960e57c5060111e8ae9752543be04c81"} {
		if _, err := c.Start(context.Background(), bad); err == nil {
			t.Errorf("Start(%q) asked the directory", bad)
		}
	}
}

func TestStartRefusedStation(t *testing.T) {
	c := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ok":false,"message":"station not found","url":""}`))
	}))
	if _, err := c.Start(context.Background(), "960e57c5-0601-11e8-ae97-52543be04c81"); err == nil {
		t.Fatal("no error for a station the directory doesn't have")
	}
}

func TestTheNextServerAnswersWhenOneFails(t *testing.T) {
	var bad atomic.Int32
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bad.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer down.Close()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(stationJSON)) }))
	defer up.Close()
	c := &Client{Servers: func(context.Context) ([]string, error) { return []string{down.URL, up.URL}, nil }}
	for range 8 {
		out, err := c.Search(context.Background(), Query{})
		if err != nil || len(out) != 2 {
			t.Fatalf("Search = %d stations, %v", len(out), err)
		}
	}
}

func TestARefusedRequestIsNotRetriedOnAnotherServer(t *testing.T) {
	var n atomic.Int32
	mk := func() string {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { n.Add(1); w.WriteHeader(http.StatusBadRequest) }))
		t.Cleanup(s.Close)
		return s.URL
	}
	c := &Client{Servers: func(context.Context) ([]string, error) { return []string{mk(), mk()}, nil }}
	_, err := c.Search(context.Background(), Query{})
	var se *StatusError
	if !errors.As(err, &se) || se.Status != 400 || n.Load() != 1 {
		t.Fatalf("err = %v after %d requests", err, n.Load())
	}
}

func TestNamesListsTheMostUsedFirst(t *testing.T) {
	var q map[string][]string
	c := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q = r.URL.Query()
		if r.URL.Path != "/json/tags" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Write([]byte(`[{"name":"pop","stationcount":900},{"name":"rare","stationcount":2},{"name":"","stationcount":50}]`))
	}))
	out, err := c.Names(context.Background(), Tags, 50, 10)
	if err != nil || len(out) != 1 || out[0].Name != "pop" {
		t.Fatalf("Names = %+v, %v", out, err)
	}
	if q["order"][0] != "stationcount" || q["limit"][0] != "50" {
		t.Errorf("query = %v", q)
	}
	if _, err := c.Names(context.Background(), "../x", 1, 1); err == nil {
		t.Error("an unknown list was asked for")
	}
}

type fakeResolver struct {
	hosts []string
	names map[string][]string
}

func (f fakeResolver) LookupHost(_ context.Context, host string) ([]string, error) {
	if host != DNSName {
		return nil, errors.New("wrong name")
	}
	return f.hosts, nil
}

func (f fakeResolver) LookupAddr(_ context.Context, a string) ([]string, error) {
	if n, ok := f.names[a]; ok {
		return n, nil
	}
	return nil, errors.New("no name")
}

func TestLookupServersFindsTheDirectorysServersByDNS(t *testing.T) {
	r := fakeResolver{hosts: []string{"1.1.1.1", "2.2.2.2", "3.3.3.3", "4.4.4.4"}, names: map[string][]string{
		"1.1.1.1": {"de1.api.radio-browser.info."},
		"2.2.2.2": {"FR1.api.radio-browser.info."},
		"3.3.3.3": {"evil.example.com.", "evil.com/.api.radio-browser.info.", "a@b.api.radio-browser.info", ".api.radio-browser.info"},
		// 4.4.4.4 has no name.
	}}
	got, err := lookupServers(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"https://de1.api.radio-browser.info", "https://fr1.api.radio-browser.info"}
	if !slices.Equal(got, want) {
		t.Fatalf("servers = %v, want %v: other names than the directory's are not asked", got, want)
	}
	if _, err := lookupServers(context.Background(), fakeResolver{hosts: []string{"3.3.3.3"}, names: r.names}); !errors.Is(err, ErrNoServers) {
		t.Errorf("err = %v, want ErrNoServers", err)
	}
	for _, g := range got {
		if !strings.HasPrefix(g, "https://") {
			t.Errorf("%q is not https", g)
		}
	}
}

func TestServersOverHTTPTakesOnlyTheDirectorysNames(t *testing.T) {
	var ua string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua = r.Header.Get("User-Agent")
		w.Write([]byte(`[{"ip":"1.1.1.1","name":"de1.api.radio-browser.info"},{"ip":"2.2.2.2","name":"EVIL.example.com"},{"ip":"3.3.3.3","name":"fr1.api.radio-browser.info."},{"name":"evil.com/.api.radio-browser.info"},{"name":"x:80@evil.com#.api.radio-browser.info"},{"ip":"1.1.1.1","name":"de1.api.radio-browser.info"}]`))
	}))
	defer srv.Close()
	got, err := ServersOverHTTP(context.Background(), srv.Client(), srv.URL, "MixMusic/test")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"https://de1.api.radio-browser.info", "https://fr1.api.radio-browser.info"}
	if !slices.Equal(got, want) || ua != "MixMusic/test" {
		t.Errorf("servers %v, User-Agent %q", got, ua)
	}
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`[]`)) }))
	defer empty.Close()
	if _, err := ServersOverHTTP(context.Background(), empty.Client(), empty.URL, "x"); !errors.Is(err, ErrNoServers) {
		t.Errorf("err = %v", err)
	}
}
