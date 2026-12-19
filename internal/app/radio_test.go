package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netdial"
	"github.com/fzn0x/mixmusic/internal/radiobrowser"
	"github.com/fzn0x/mixmusic/internal/sysproxy"
	"github.com/fzn0x/mixmusic/lyrics"
)

const radioUUID = "960e57c5-0601-11e8-ae97-52543be04c81"

func TestRadioPathRoundTrips(t *testing.T) {
	native := "u." + "aHR0cDovL2EuZXhhbXBsZTo4MDAwL2xpdmU"
	u := radioURL(native)
	i := strings.Index(u, "/radio/")
	if i < 0 {
		t.Fatalf("url = %q", u)
	}
	got, ok := radioOf(u[i:])
	if !ok || got != native {
		t.Errorf("radioOf = %q, %v", got, ok)
	}
	for _, bad := range []string{"/radio/", "/radio/!!!", "/file/x", "/src/server/x"} {
		if _, ok := radioOf(bad); ok {
			t.Errorf("radioOf(%q) is a station", bad)
		}
	}
}

func TestRadioScrobbleOnlyTheSongsOnAirWhenAsked(t *testing.T) {
	st := media.Station{ID: media.StationID(radioUUID), Name: "Jazz FM"}
	song := NowPlaying{Track: ptr(st.OnAir("Miles Davis - So What")), Playing: true, Live: true, PositionMs: 5000}
	words := NowPlaying{Track: ptr(st.OnAir("The news at nine")), Playing: true, Live: true}
	bare := NowPlaying{Track: ptr(st.Track()), Playing: true, Live: true}
	file := NowPlaying{Track: &media.Track{ID: "yt:abc", Source: media.SourceYouTube, Title: "T"}, Playing: true}

	if got, kind := radioPlay(file, false); kind != radioNone || got.Track != file.Track {
		t.Errorf("a song of another source: %v", kind)
	}
	for name, np := range map[string]NowPlaying{"song, off": song, "words": words, "bare": bare} {
		got, kind := radioPlay(np, name != "song, off")
		if kind != radioOff || got.Track != nil {
			t.Errorf("%s: kind %v track %v: nothing may reach the services", name, kind, got.Track)
		}
	}
	got, kind := radioPlay(song, true)
	if kind != radioSong || got.Live || got.DurationMs != int(radioNominal/time.Millisecond) || got.PositionMs != 0 || got.Track.Title != "So What" {
		t.Errorf("a song, on: %v %+v", kind, got)
	}
	// What lastfmTrack makes of it counts, each song as a play of its own.
	id, tr := lastfmTrack(got)
	if id == "" || tr.Artist != "Miles Davis" || tr.Title != "So What" || tr.Duration != radioNominal {
		t.Errorf("track = %q %+v", id, tr)
	}
	// While a station's words aren't a song, nothing plays, to a scrobbler.
	off, _ := radioPlay(words, true)
	if id, _ := scrobbleTrack(off); id != "" {
		t.Errorf("words scrobbled as %q", id)
	}
}

func TestRadioStationOfAddress(t *testing.T) {
	r := &Radio{&App{}}
	st, ok := r.AddressStation("  http://radio.example:8000/live.mp3 ")
	if !ok || st.URL != "http://radio.example:8000/live.mp3" || st.Name != "radio.example" || !strings.HasPrefix(st.ID, "radio:u.") {
		t.Errorf("station = %+v, %v", st, ok)
	}
	for _, bad := range []string{"", "radio.example", "ftp://a.example/x", "file:///c:/x.mp3", "http://"} {
		if _, ok := r.AddressStation(bad); ok {
			t.Errorf("%q is a station", bad)
		}
	}
}

// radioApp is an app that plays radio from the directory and the stations
// the tests serve, and keeps its library in a scratch folder.
func radioApp(t *testing.T, directory http.Handler) *App {
	t.Helper()
	lib, err := library.Open(filepath.Join(t.TempDir(), "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := &App{library: lib}
	srv := httptest.NewServer(directory)
	t.Cleanup(srv.Close)
	a.radio.dir = &radiobrowser.Client{UserAgent: "MixMusic/test", Servers: func(context.Context) ([]string, error) { return []string{srv.URL}, nil }}
	return a
}

// streamServer serves a stream of bytes at each path of the names, which
// the tests open as stations, counting the requests.
func streamServer(t *testing.T, hits *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("icy-name", "From "+r.URL.Path)
		w.Write(bytes.Repeat([]byte{1}, 64))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestOpenRadioAsksTheDirectoryAndFallsBackToTheSavedAddress(t *testing.T) {
	var hits atomic.Int32
	stations := streamServer(t, &hits)
	up := true
	a := radioApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if r.URL.Path != "/json/url/"+radioUUID {
			t.Errorf("path = %q", r.URL.Path)
		}
		fmt.Fprintf(w, `{"ok":true,"url":%q}`, stations.URL+"/fresh")
	}))
	st := media.Station{ID: media.StationID(radioUUID), Name: "Jazz FM", URL: stations.URL + "/saved"}
	if err := a.library.SetStationSaved(st, true); err != nil {
		t.Fatal(err)
	}
	p := &Player{a}
	src, err := p.Prepare(context.Background(), media.Track{ID: st.ID, Source: media.SourceRadio, Title: "Jazz FM"})
	if err != nil || !src.Live || src.Mode != PlaybackStream || src.Track.Title != "Jazz FM" {
		t.Fatalf("Prepare = %+v, %v", src, err)
	}
	if len(a.radio.addr) != 0 || a.radio.nowNative != "" {
		t.Error("preparing a station changed what plays")
	}
	open := func() string {
		s, err := a.openRadio(context.Background(), radioUUID, func() bool { return false })
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		return a.radio.addr[radioUUID]
	}
	if got := open(); got != stations.URL+"/fresh" {
		t.Errorf("address = %q, want the directory's", got)
	}
	up = false
	if got := open(); got != stations.URL+"/saved" {
		t.Errorf("address = %q, want the saved one while the directory is down", got)
	}
	// An unsaved station the directory can't tell has nowhere to play from.
	other := "11111111-2222-3333-4444-555555555555"
	if _, err := a.openRadio(context.Background(), other, func() bool { return false }); err == nil {
		t.Error("a station with no address played")
	}
	// A station typed in by its address needs no directory.
	addr := media.AddressID(stations.URL + "/typed")
	_, native, _ := media.ParseID(addr)
	s, err := a.openRadio(context.Background(), native, func() bool { return false })
	if err != nil || a.radio.addr[native] != stations.URL+"/typed" {
		t.Errorf("typed address: %v, %v", a.radio.addr[native], err)
	}
	if s != nil {
		s.Close()
	}
}

// TestPreparingTheNextStationLeavesTheOneThatPlays has a station prepared
// while another sounds, as the next of a queue is, change nothing of what
// the playing one says: its titles and drops are still its own.
func TestPreparingTheNextStationLeavesTheOneThatPlays(t *testing.T) {
	var hits atomic.Int32
	srv := streamServer(t, &hits)
	a := radioApp(t, http.NotFoundHandler())
	idA, idB := media.AddressID(srv.URL+"/a"), media.AddressID(srv.URL+"/b")
	_, nativeA, _ := media.ParseID(idA)
	if _, err := (&Player{a}).Prepare(context.Background(), media.Track{ID: idA, Source: media.SourceRadio, Title: "A"}); err != nil {
		t.Fatal(err)
	}
	src, err := a.openRadio(context.Background(), nativeA, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	before := hits.Load()
	if _, err := (&Player{a}).Prepare(context.Background(), media.Track{ID: idB, Source: media.SourceRadio, Title: "B"}); err != nil {
		t.Fatal(err)
	}
	if a.radio.nowNative != nativeA || a.radio.now.ID != idA {
		t.Errorf("the station that plays is %q, %q after B was prepared", a.radio.nowNative, a.radio.now.ID)
	}
	if hits.Load() != before {
		t.Error("preparing a station asked its server")
	}
}

// TestAStationNotSavedStillHasItsPage has Radio.Station tell a station the
// user found or took out of their library, which they opened.
func TestAStationNotSavedStillHasItsPage(t *testing.T) {
	a := radioApp(t, http.NotFoundHandler())
	r := &Radio{a}
	st := media.Station{ID: media.StationID(radioUUID), Name: "Radio Nord", URL: "http://n.example/live"}
	if _, ok := r.Station(st.ID); ok {
		t.Fatal("a station nobody knows has a page")
	}
	r.Known(st)
	if got, ok := r.Station(st.ID); !ok || got.Name != "Radio Nord" {
		t.Errorf("Station = %+v, %v", got, ok)
	}
	// Taken out of the library, it stays for the page that shows.
	r.Save(st, true)
	r.Save(st, false)
	if _, ok := r.Station(st.ID); !ok {
		t.Error("a station removed from the library has no page")
	}
}

func TestOpenRadioTellsWhatIsOnAirAndTheStationsOwnName(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/live", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("icy-name", "Typed FM")
		w.Write(bytes.Repeat([]byte{1}, 64))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	a := radioApp(t, http.NotFoundHandler())
	id := media.AddressID(srv.URL + "/live")
	_, native, _ := media.ParseID(id)
	src, err := a.openRadio(context.Background(), native, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	if st, ok := (&Radio{a}).Playing(id); !ok || st.Name != "Typed FM" {
		t.Errorf("playing = %+v, %v: a station typed in is named as it names itself", st, ok)
	}
}

func TestOpenRadioWordsWhyItCannotPlay(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<html>"))
	}))
	defer srv.Close()
	a := radioApp(t, http.NotFoundHandler())
	id := media.AddressID(srv.URL + "/page")
	_, native, _ := media.ParseID(id)
	_, err := a.openRadio(context.Background(), native, func() bool { return false })
	if err == nil || ErrorWords(err) == "" || errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestStationsAreExportedWithTheirStreams(t *testing.T) {
	a := radioApp(t, http.NotFoundHandler())
	a.library.SetStationSaved(media.Station{ID: media.StationID(radioUUID), Name: "Jazz FM", URL: "http://j.example/live"}, true)
	l := (&Radio{a}).ExportList()
	if len(l.Tracks) != 1 || l.Tracks[0].URL != "http://j.example/live" || l.Tracks[0].Title != "Jazz FM" {
		t.Fatalf("list = %+v", l)
	}
	row := a.exportRow(l.Tracks[0])
	if row.URL != "http://j.example/live" || row.Service != "Radio" {
		t.Errorf("row = %+v", row)
	}
}

func TestRadioIsNoSongToLikeOrCount(t *testing.T) {
	a := radioApp(t, http.NotFoundHandler())
	tr := media.Station{ID: media.StationID(radioUUID), Name: "Jazz FM"}.Track()
	c := &Collection{a}
	if err := c.RecordPlay(tr); err != nil || len(a.library.History(10)) != 0 {
		t.Errorf("a station counted as a play: %v", err)
	}
	if err := c.SetLiked(context.Background(), tr, true); err != nil || a.library.IsLiked(tr.ID) {
		t.Errorf("a station was liked: %v", err)
	}
	if n := len(withoutRadio([]media.Track{tr, {ID: "yt:a", Source: media.SourceYouTube}})); n != 1 {
		t.Errorf("withoutRadio kept %d", n)
	}
}

// TestRadioLyricsFollowTheSongOnAir has the lyrics of a station be those of
// the song it says is on air, looked up as "Artist - Title" and kept by
// that song, shown with no times; the station's own words look up nothing.
func TestRadioLyricsFollowTheSongOnAir(t *testing.T) {
	a := radioApp(t, http.NotFoundHandler())
	a.settings = testSettings(t)
	a.lyricsMemo = newMemo[lyrics.Lyrics](10)
	st := media.Station{ID: media.StationID(radioUUID), Name: "Jazz FM"}
	songA, songB := st.OnAir("Miles Davis - So What"), st.OnAir("John Coltrane - Naima")
	if lyricsID(songA) == lyricsID(songB) || lyricsID(songA) == lyricsID(st.Track()) {
		t.Fatalf("the songs of one station share a key: %q %q", lyricsID(songA), lyricsID(songB))
	}
	if q := lyricsQuery(songA); q.Artist != "Miles Davis" || q.Title != "So What" || q.Album != "" {
		t.Errorf("the query is %+v, want the artist and the title on air", q)
	}
	// A song whose lyrics were found, synced, shows without their times.
	kept := lyrics.Lyrics{Synced: true, Source: "test", Lines: []lyrics.Line{{TimeMs: 1000, Text: "one", Words: []lyrics.Word{{Text: "one"}}}, {TimeMs: 5000, Text: "two"}}}
	a.lyricsMemo.put(lyricsID(songA)+" "+a.lyricsSetup(a.settings.Get().Lyrics), kept)
	got, err := (&Catalog{a}).Lyrics(context.Background(), songA)
	if err != nil || got.Synced || len(got.Lines) != 2 || got.Lines[1].TimeMs != 0 || got.Lines[0].Words != nil || got.Lines[1].Text != "two" {
		t.Errorf("lyrics = %+v, %v: want the lines with no times", got, err)
	}
	for _, words := range []media.Track{st.Track(), st.OnAir("The news at nine")} {
		if _, err := (&Catalog{a}).Lyrics(context.Background(), words); err == nil {
			t.Errorf("lyrics of %q were found without a song", words.Title)
		}
	}
}

// TestDirectoryServersGoByTheProxyAndDoH has the servers of the directory
// found through the client, not by a DNS lookup of the system's, while the
// settings choose a proxy or DNS over HTTPS: the lookup would go around
// them.
func TestDirectoryServersGoByTheProxyAndDoH(t *testing.T) {
	var asked atomic.Int32
	list := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.Write([]byte(`[{"name":"de1.api.radio-browser.info"}]`))
	}))
	defer list.Close()
	proxy, _ := url.Parse("http://proxy.example:3128")
	t.Run("proxy", func(t *testing.T) {
		sysproxy.Choose(sysproxy.Choice{Mode: sysproxy.Manual, Proxy: proxy})
		defer sysproxy.Choose(sysproxy.Choice{Mode: sysproxy.System})
		got, err := directoryServers(context.Background(), list.Client(), "MixMusic/test", list.URL)
		if err != nil || len(got) != 1 || got[0] != "https://de1.api.radio-browser.info" {
			t.Errorf("servers %v, %v", got, err)
		}
	})
	t.Run("doh", func(t *testing.T) {
		netdial.SetDoH(&netdial.DoH{URL: "https://dns.example/dns-query"})
		defer netdial.SetDoH(nil)
		before := asked.Load()
		if _, err := directoryServers(context.Background(), list.Client(), "MixMusic/test", list.URL); err != nil {
			t.Fatal(err)
		}
		if asked.Load() != before+1 {
			t.Error("the list wasn't asked with DNS over HTTPS set")
		}
	})
}
