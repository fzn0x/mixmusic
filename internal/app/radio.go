package app

// Internet radio (#924): the streams of Icecast and Shoutcast stations,
// played in MixMusic's own engine, and Radio Browser, the directory the
// user finds stations in. A station's ID is "radio:" and its UUID in the
// directory, or "u." and the address of its stream in base64
// (media.StationOf). The stream of a station of the directory is asked of
// the directory as it starts, which counts the play, and falls back to the
// address kept with the saved station while the directory doesn't answer.
//
// What the station says is on air becomes the title of the track the
// player shows (media.Station.OnAir); the scrobbling services hear of it
// only while Scrobble radio is on (scrobbles.go). The directory's data is
// held in memory for the page that asked: nothing of it is kept.

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netdial"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/radio"
	"github.com/fzn0x/mixmusic/internal/radiobrowser"
	"github.com/fzn0x/mixmusic/internal/sysproxy"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The stream of a station is what the engine reads of one.
var _ audio.Radio = (*radio.Stream)(nil)

// radioPath is the start of the path of a station's stream, which the
// engine opens: /radio/ and the native part of its ID in base64.
const radioPath = "/radio/"

// directoryWait bounds how long a station that starts waits for the
// directory to tell its address.
const directoryWait = 8 * time.Second

func radioURL(native string) string {
	return schemeURL(streamScheme) + strings.TrimPrefix(radioPath, "/") + base64.RawURLEncoding.EncodeToString([]byte(native))
}

// radioOf reads the native part of a station's ID of the path of radioURL.
func radioOf(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, radioPath)
	if !ok {
		return "", false
	}
	b, err := base64.RawURLEncoding.DecodeString(rest)
	if err != nil || len(b) == 0 {
		return "", false
	}
	return string(b), true
}

// radioState is what the app keeps of the radio that plays.
type radioState struct {
	mu sync.Mutex
	// dir is the client of the directory, and client the one that reads
	// streams, made at first use.
	dir    *radiobrowser.Client
	client *http.Client
	// addr holds the address a station started from, by its native ID.
	addr map[string]string
	// now is the station that plays, by its native ID.
	now       media.Station
	nowNative string
	// known holds the stations the windows are about to play, by ID.
	known map[string]media.Station
	// lost is set while the station that plays is lost, and saved was told.
	lost bool
}

// directory returns the client of Radio Browser, as its documentation asks
// of one: the User-Agent names MixMusic.
func (a *App) directory() *radiobrowser.Client {
	a.radio.mu.Lock()
	defer a.radio.mu.Unlock()
	if a.radio.dir == nil {
		client := &http.Client{Timeout: 20 * time.Second}
		ua := a.userAgent()
		a.radio.dir = &radiobrowser.Client{UserAgent: ua, HTTP: client, Servers: func(ctx context.Context) ([]string, error) {
			return directoryServers(ctx, client, ua, radiobrowser.ServersURL)
		}}
	}
	return a.radio.dir
}

// radioClient returns the client that reads the streams: no timeout, which
// they would never reach the end of.
func (a *App) radioClient() *http.Client {
	a.radio.mu.Lock()
	defer a.radio.mu.Unlock()
	if a.radio.client == nil {
		a.radio.client = &http.Client{Transport: http.DefaultTransport.(*http.Transport).Clone()}
	}
	return a.radio.client
}

// stationOf returns the station a track of radio is: the one the user
// saved, else what the track says of it.
func (a *App) stationOf(t media.Track) media.Station {
	if a.library != nil {
		if st, ok := a.library.Station(t.ID); ok {
			return st
		}
	}
	a.radio.mu.Lock()
	known, ok := a.radio.known[t.ID]
	a.radio.mu.Unlock()
	if ok {
		return known
	}
	st := media.Station{ID: t.ID, Name: t.Title, Homepage: t.URL}
	if len(t.Artwork) > 0 {
		st.Logo = t.Artwork[0].URL
	}
	// What is on air stands where the name was: the station is the album,
	// or the artist of words that are no song.
	if t.Album != nil {
		st.Name = t.Album.Name
	} else if len(t.Artists) == 1 {
		st.Name = t.Artists[0].Name
	}
	return st
}

// prepareRadio finds how a station plays. It has no effect on the station
// that plays now: the next of a queue is prepared while another sounds. A
// station of the directory is asked for its address as it opens.
func (a *App) prepareRadio(_ context.Context, track media.Track) (PlaybackSource, error) {
	_, native, err := media.ParseID(track.ID)
	if err != nil {
		return PlaybackSource{}, err
	}
	if _, _, ok := media.StationOf(native); !ok {
		return PlaybackSource{}, media.ErrBadID
	}
	if a.offline() {
		return PlaybackSource{}, player.ErrOffline
	}
	st := a.stationOf(track)
	a.radio.mu.Lock()
	if _, ok := a.radio.known[st.ID]; !ok && st.Name != "" {
		// What the track says of the station, for it to open as itself.
		if a.radio.known == nil {
			a.radio.known = map[string]media.Station{}
		}
		a.radio.known[st.ID] = st
	}
	a.radio.mu.Unlock()
	return PlaybackSource{Mode: PlaybackStream, URL: radioURL(native), Track: st.Track(), Live: true}, nil
}

// errRadioNoAddress is why a station with no address can't play.
var errRadioNoAddress = errors.New("the station has no address")

// maxName bounds the name of a station, which its server or the directory
// tells: it shows in the player and in notices.
const maxName = 200

// capName is name, cut to maxName characters.
func capName(name string) string {
	if r := []rune(strings.TrimSpace(name)); len(r) > maxName {
		return string(r[:maxName])
	}
	return strings.TrimSpace(name)
}

// stationOfNative returns the station whose ID's native part is native:
// the one saved, or about to play, else what its address tells.
func (a *App) stationOfNative(native string) media.Station {
	id := media.ID(media.SourceRadio, native)
	if a.library != nil {
		if st, ok := a.library.Station(id); ok {
			return st
		}
	}
	a.radio.mu.Lock()
	known, ok := a.radio.known[id]
	a.radio.mu.Unlock()
	if ok {
		return known
	}
	st := media.Station{ID: id}
	if _, address, ok := media.StationOf(native); ok && address != "" {
		st.Name, st.URL = hostOf(address), address
	}
	return st
}

// openRadio opens, for the engine, the stream of a station: of a station of
// the directory, as the directory tells now, which counts the play, else as
// the user saved it. It makes the station the one that plays, which what is
// on air and the drops are told of.
func (a *App) openRadio(ctx context.Context, native string, interrupted func() bool) (audio.Source, error) {
	st := a.stationOfNative(native)
	uuid, address, _ := media.StationOf(native)
	if uuid != "" {
		ask, cancel := context.WithTimeout(ctx, directoryWait)
		got, err := a.directory().Start(ask, uuid)
		cancel()
		switch {
		case err == nil:
			address = got
		case ctx.Err() != nil:
			return nil, ctx.Err()
		default:
			// The directory is the user's way to find stations, not the
			// station's way to play: a saved one plays without it.
			address = st.URL
		}
		if address != "" {
			st.URL = address
		}
	}
	if address == "" {
		return nil, a.radioWords(a.stationLabel(st, native), errRadioNoAddress)
	}
	a.radio.mu.Lock()
	if a.radio.addr == nil {
		a.radio.addr = map[string]string{}
	}
	a.radio.addr[native] = address
	a.radio.now, a.radio.nowNative, a.radio.lost = st, native, false
	a.radio.mu.Unlock()
	s, err := radio.Open(ctx, address, radio.Options{
		Client:      a.radioClient(),
		Dial:        netdial.Default.DialContext,
		Proxy:       sysproxy.Proxy,
		UserAgent:   a.userAgent(),
		Interrupted: interrupted,
		OnTitle:     func(m radio.Meta) { a.radioOnAir(native, m.Title) },
		OnState:     func(state radio.State) { a.radioState(native, state) },
	})
	if err != nil {
		return nil, a.radioWords(a.stationLabel(st, native), err)
	}
	// A station typed in by its address is named as it names itself.
	if name := capName(s.Info().Name); name != "" && st.Name == hostOf(address) {
		a.radio.mu.Lock()
		if a.radio.nowNative == native {
			a.radio.now.Name = name
		}
		a.radio.mu.Unlock()
		a.radioOnAir(native, "")
	}
	return s, nil
}

// stationLabel names a station for the words of an error: its name, else
// its address's host, else what its ID holds.
func (a *App) stationLabel(st media.Station, native string) string {
	if st.Name != "" {
		return st.Name
	}
	if st.URL != "" {
		return hostOf(st.URL)
	}
	return native
}

// radioOnAir tells the player what the station that plays says is on air.
func (a *App) radioOnAir(native, on string) {
	a.radio.mu.Lock()
	st, now := a.radio.now, a.radio.nowNative
	a.radio.mu.Unlock()
	if now != native || st.ID == "" {
		return
	}
	if p := a.goPlayer.Load(); p != nil {
		p.Retagged([]media.Track{st.OnAir(on)})
	}
}

// radioState tells the user that the station that plays dropped, and that
// it is back, once for each time.
func (a *App) radioState(native string, state radio.State) {
	a.radio.mu.Lock()
	st := a.radio.now
	if a.radio.nowNative != native || a.radio.lost == state.Dropped {
		a.radio.mu.Unlock()
		return
	}
	a.radio.lost = state.Dropped
	a.radio.mu.Unlock()
	name := st.Name
	msg := locales.RadioBack(name)
	if state.Dropped {
		msg = locales.RadioReconnecting(name)
	}
	if p := a.goPlayer.Load(); p != nil {
		p.Tell(player.Notice{Message: msg})
	}
}

// radioWords words why a station can't play, in the windows' words.
func (a *App) radioWords(name string, err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return err
	case errors.Is(err, radio.ErrNotStream), errors.Is(err, radio.ErrHLS):
		return worded(err.Error(), locales.RadioNotAStream(), err)
	}
	text := fmt.Sprintf("can't reach %s (%v)", name, err)
	return wordedLater(text, func() string { return locales.RadioUnreachable(name) }, err)
}

// hostOf is the host of an address, as the name of a station that has none.
func hostOf(address string) string {
	if u, err := url.Parse(address); err == nil && u.Host != "" {
		return u.Hostname()
	}
	return address
}

// Radio is the app's internet radio, for the windows.
type Radio struct{ a *App }

// fromDirectory is a station of Radio Browser as MixMusic keeps one.
func fromDirectory(s radiobrowser.Station) media.Station {
	return media.Station{ID: media.StationID(s.UUID), Name: capName(s.Name), URL: s.Address(), Homepage: s.Homepage, Logo: s.Favicon,
		Country: s.Country, Language: s.Language, Codec: s.Codec, Bitrate: s.Bitrate, Tags: s.Tags}
}

// Search finds stations in Radio Browser. The stations of HLS streams,
// which MixMusic doesn't play as radio, are left out. Nothing of what it
// finds is kept.
func (r *Radio) Search(ctx context.Context, q radiobrowser.Query) ([]media.Station, error) {
	if r.a.offline() {
		return nil, player.ErrOffline
	}
	found, err := r.a.directory().Search(ctx, q)
	if err != nil {
		return nil, worded("can't reach Radio Browser: "+err.Error(), locales.RadioDirectoryDown(), err)
	}
	out := make([]media.Station, 0, len(found))
	for _, s := range found {
		if !s.HLS {
			out = append(out, fromDirectory(s))
		}
	}
	return out, nil
}

// Names lists the countries, languages, tags or codecs of the directory
// that have stations, the most used first.
func (r *Radio) Names(ctx context.Context, kind string) ([]radiobrowser.Name, error) {
	if r.a.offline() {
		return nil, player.ErrOffline
	}
	return r.a.directory().Names(ctx, kind, 200, 5)
}

// AddressStation is the station at the address of a stream, which the
// user typed or pasted: false for what is no address of the web.
func (r *Radio) AddressStation(address string) (media.Station, bool) {
	address = strings.TrimSpace(address)
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return media.Station{}, false
	}
	return media.Station{ID: media.AddressID(address), Name: u.Hostname(), URL: address}, true
}

// Stations returns the stations the user saved, the last saved first.
func (r *Radio) Stations() []media.Station { return r.a.library.Stations() }

// Saved reports whether the station id is saved.
func (r *Radio) Saved(id string) bool { return r.a.library.SavedStation(id) }

// Save saves a station, or takes it out of the library and the sidebar.
func (r *Radio) Save(st media.Station, saved bool) error {
	// Its page stays for the window that shows it, saved or not.
	r.Known(st)
	return r.a.library.SetStationSaved(st, saved)
}

// Pin pins a saved station to the sidebar, or unpins it.
func (r *Radio) Pin(st media.Station, pinned bool) error {
	return r.a.library.SetPinned(library.Mark{ID: st.ID, Kind: library.MarkStation, Title: st.Name}, pinned)
}

// Playing returns the station that plays, as it names itself, and whether
// one does.
func (r *Radio) Playing(id string) (media.Station, bool) {
	r.a.radio.mu.Lock()
	defer r.a.radio.mu.Unlock()
	if r.a.radio.now.ID != id || id == "" {
		return media.Station{}, false
	}
	return r.a.radio.now, true
}

// Station returns the saved station id, or the one that plays.
func (r *Radio) Station(id string) (media.Station, bool) {
	if st, ok := r.a.library.Station(id); ok {
		return st, true
	}
	// One the user found and didn't save, which they opened or took out of
	// their library.
	r.a.radio.mu.Lock()
	known, ok := r.a.radio.known[id]
	r.a.radio.mu.Unlock()
	if ok {
		return known, true
	}
	return r.Playing(id)
}

// Known tells the app what the user knows of a station they are about to
// play, as a search found it: its saved address is what it plays from while
// the directory doesn't answer.
func (r *Radio) Known(st media.Station) {
	r.a.radio.mu.Lock()
	defer r.a.radio.mu.Unlock()
	if r.a.radio.known == nil {
		r.a.radio.known = map[string]media.Station{}
	}
	r.a.radio.known[st.ID] = st
}

// ExportList is the saved stations as a list to export, each with its
// stream's address (Imports.Library).
func (r *Radio) ExportList() ExportList { return r.a.stationList() }

// stationList is the saved stations as a list to export.
func (a *App) stationList() ExportList {
	l := ExportList{Name: locales.RadioTitle()}
	for _, st := range a.library.Stations() {
		t := st.Track()
		t.URL = st.URL
		l.Tracks = append(l.Tracks, t)
	}
	return l
}

// lyricsID is what the lyrics of a track are asked and kept by: its ID,
// and, for a station, the song on air too, as its ID stays the same while
// its songs change (#924).
func lyricsID(t media.Track) string {
	if t.Source == media.SourceRadio {
		return t.ID + "\x00" + t.ArtistNames() + " - " + t.Title
	}
	return t.ID
}

// radioLyrics is the lyrics of the song a station says is on air, which
// are looked up once it says "Artist - Title", and nothing before: the
// station's name or its words are no song. The station plays on from where
// it is, not from the start of the song, so the lyrics show with no times.
func (c *Catalog) radioLyrics(ctx context.Context, track media.Track) (lyrics.Lyrics, error) {
	if track.Album == nil || len(track.Artists) != 1 || track.Title == "" {
		return lyrics.Lyrics{}, lyricsError{locales.LyricsNotFound(), lyrics.ErrNotFound}
	}
	l, err := c.onlineLyrics(ctx, track, c.askedOf(track, c.a.settings.Get().Lyrics))
	if err != nil {
		return l, err
	}
	l.Synced, l.Note = false, ""
	lines := make([]lyrics.Line, len(l.Lines))
	for i, ln := range l.Lines {
		lines[i] = lyrics.Line{Text: ln.Text}
	}
	l.Lines = lines
	return l, nil
}

// directoryServers finds the servers of Radio Browser: by the DNS lookup its
// documentation asks, unless the settings send MixMusic's requests through a
// proxy or resolve names by DNS over HTTPS, which that lookup would go
// around: then, and when the lookup fails, by the page that lists them, which
// the client asks as it asks the rest.
func directoryServers(ctx context.Context, client *http.Client, userAgent, serversURL string) ([]string, error) {
	_, doh := netdial.CurrentDoH()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, radiobrowser.ServersURL, nil) // the host the proxy is chosen for
	proxied := false
	if p, err := sysproxy.Proxy(req); err == nil && p != nil {
		proxied = true
	}
	if !doh && !proxied {
		if servers, err := radiobrowser.LookupServers(ctx); err == nil {
			return servers, nil
		}
	}
	return radiobrowser.ServersOverHTTP(ctx, client, serversURL, userAgent)
}
