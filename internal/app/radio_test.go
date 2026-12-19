package app

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/radiobrowser"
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

func TestPrepareRadioAsksTheDirectoryAndFallsBackToTheSavedAddress(t *testing.T) {
	up := true
	a := radioApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if r.URL.Path != "/json/url/"+radioUUID {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Write([]byte(`{"ok":true,"url":"http://fresh.example/live"}`))
	}))
	st := media.Station{ID: media.StationID(radioUUID), Name: "Jazz FM", URL: "http://saved.example/live"}
	if err := a.library.SetStationSaved(st, true); err != nil {
		t.Fatal(err)
	}
	p := &Player{a}
	src, err := p.Prepare(context.Background(), media.Track{ID: st.ID, Source: media.SourceRadio, Title: "Jazz FM"})
	if err != nil || !src.Live || src.Mode != PlaybackStream || src.Track.Title != "Jazz FM" {
		t.Fatalf("Prepare = %+v, %v", src, err)
	}
	if got := a.radio.addr[radioUUID]; got != "http://fresh.example/live" {
		t.Errorf("address = %q, want the directory's", got)
	}
	up = false
	if _, err := p.Prepare(context.Background(), media.Track{ID: st.ID, Source: media.SourceRadio, Title: "Jazz FM"}); err != nil {
		t.Fatal(err)
	}
	if got := a.radio.addr[radioUUID]; got != "http://saved.example/live" {
		t.Errorf("address = %q, want the saved one while the directory is down", got)
	}
	// An unsaved station the directory can't tell has nowhere to play from.
	other := media.StationID("11111111-2222-3333-4444-555555555555")
	if _, err := p.Prepare(context.Background(), media.Track{ID: other, Source: media.SourceRadio, Title: "X"}); err == nil {
		t.Error("a station with no address played")
	}
	// A station typed in by its address needs no directory.
	addr := media.AddressID("http://typed.example/live")
	src, err = p.Prepare(context.Background(), media.Track{ID: addr, Source: media.SourceRadio, Title: "typed.example"})
	if err != nil || a.radio.addr[strings.TrimPrefix(addr, "radio:")] != "http://typed.example/live" || !src.Live {
		t.Errorf("typed address: %+v, %v", src, err)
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
	if _, err := (&Player{a}).Prepare(context.Background(), media.Track{ID: id, Source: media.SourceRadio, Title: "127.0.0.1"}); err != nil {
		t.Fatal(err)
	}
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
	if _, err := (&Player{a}).Prepare(context.Background(), media.Track{ID: id, Source: media.SourceRadio, Title: "x"}); err != nil {
		t.Fatal(err)
	}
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
