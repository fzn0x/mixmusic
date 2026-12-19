package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/grafana/sobek"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/sources"
)

// The sources of music plugins add with api.music.addSource (#918): a
// service MixMusic's own code leaves out, which the plugin reaches with
// its user's own keys. Its search, album, artist and playlist answer on
// the plugin's loop with MixMusic's shapes of them, by the service's own
// IDs, which the host prefixes with the source's (media.PluginSource), and
// its stream with the https address of a track's audio, with the headers
// to fetch it with, or null for one it gives none of, which plays from its
// recording on YouTube Music. The app routes the source's items to it
// (internal/app's musicplugins.go), and plays its audio in the engine.

const (
	// maxIcon bounds the SVG of a source's icon, in bytes.
	maxIcon = 64 << 10
	// maxFound bounds the items of a kind a search gives.
	maxFound = 100
	// maxNative bounds a service's own ID of an item, in bytes.
	maxNative = 512
)

// musicFuncs are the functions of a source of music: search, and those of
// album, artist, playlist and stream the source has.
type musicFuncs struct {
	search, album, artist, playlist, stream jsFunc
}

// addMusicSource adds the plugin's source of music id, named name, with
// the SVG of its icon, which fns answer for. It goes as the plugin stops,
// or as the function returned is called; the windows hear of it as it
// comes and goes.
func (pl *plugin) addMusicSource(id, name, icon string, fns musicFuncs) func() {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		panic(pl.vm.NewTypeError("the source's name is empty"))
	case utf8.RuneCountInString(name) > maxSourceName:
		panic(pl.vm.NewTypeError(fmt.Sprintf("the source's name is longer than %d characters", maxSourceName)))
	case len(icon) > maxIcon:
		panic(pl.vm.NewTypeError(fmt.Sprintf("the source's icon is larger than %d KB", maxIcon>>10)))
	}
	h := pl.h
	source := media.PluginSource(pl.id, id)
	shape := musicShape{source: source, albums: fns.album != nil, artists: fns.artist != nil, playlists: fns.playlist != nil}
	src := app.PluginMusicSource{Plugin: pl.id, PluginName: pl.name, ID: id, Name: name, Icon: icon,
		Search: func(ctx context.Context, q string) (media.SearchResults, error) {
			return ask(pl, ctx, fns.search, shape.results, q)
		}}
	if fns.album != nil {
		src.Album = func(ctx context.Context, native string) (media.Album, error) {
			return ask(pl, ctx, fns.album, shape.album, native)
		}
	}
	if fns.artist != nil {
		src.Artist = func(ctx context.Context, native string) (media.Artist, error) {
			return ask(pl, ctx, fns.artist, shape.artist, native)
		}
	}
	if fns.playlist != nil {
		src.Playlist = func(ctx context.Context, native string) (media.Playlist, error) {
			return ask(pl, ctx, fns.playlist, shape.playlist, native)
		}
	}
	if fns.stream != nil {
		src.Stream = func(ctx context.Context, native string, t media.Track) (sources.Stream, error) {
			return ask(pl, ctx, fns.stream, streamOf, native, t)
		}
	}
	remove := h.a.AddMusicSource(src)
	gone := func() {
		remove()
		h.changed()
	}
	stop := context.AfterFunc(pl.ctx, gone)
	h.changed()
	return func() {
		if stop() {
			gone()
		}
	}
}

// ask calls fn on the plugin's loop with args, as JavaScript sees them, the
// source as this, and waits for what it settles to, which read reads on
// the loop as JSON, for ctx to end, or for the plugin to stop. A call that
// ended before the loop came to it isn't made.
func ask[T any](pl *plugin, ctx context.Context, fn jsFunc, read func([]byte) (T, error), args ...any) (T, error) {
	type answer struct {
		v   T
		err error
	}
	var zero T
	answered := make(chan answer, 1)
	tell := func(v T, err error) {
		select {
		case answered <- answer{v, err}:
		default:
		}
	}
	asked := pl.loop.post(func() {
		if ctx.Err() != nil {
			return
		}
		if pl.stopping {
			tell(zero, errStopped)
			return
		}
		values := make([]sobek.Value, len(args))
		for i, a := range args {
			values[i] = pl.fromGo(a)
		}
		v, err := fn(sobek.Undefined(), values...)
		if err != nil {
			tell(zero, thrown(err))
			return
		}
		pl.await(v, func(v sobek.Value, err error) {
			if err != nil {
				tell(zero, err)
				return
			}
			data, err := pl.answerJSON(v)
			if err != nil {
				tell(zero, err)
				return
			}
			tell(read(data))
		})
	})
	if !asked {
		return zero, errStopped
	}
	select {
	case a := <-answered:
		return a.v, a.err
	case <-ctx.Done():
		return zero, ctx.Err()
	case <-pl.ctx.Done():
		return zero, errStopped
	}
}

// answerJSON is what a function of the plugin answered, as JSON: nil for
// null or undefined.
func (pl *plugin) answerJSON(v sobek.Value) ([]byte, error) {
	if v == nil || sobek.IsUndefined(v) || sobek.IsNull(v) {
		return nil, nil
	}
	s, err := pl.stringify(sobek.Undefined(), v)
	if err != nil {
		return nil, thrown(err)
	}
	if s == nil || sobek.IsUndefined(s) {
		return nil, fmt.Errorf("its answer is %s", pl.describe(v))
	}
	return []byte(s.String()), nil
}

// musicShape turns what a source of music answers into MixMusic's items
// of its source: IDs prefixed with the source's, links to albums, artists
// and playlists only where the source reads them, artwork and links at
// https addresses only, and items of no ID or no title left out.
type musicShape struct {
	source                     media.Source
	albums, artists, playlists bool
}

// decode reads data, a source's answer, into v: false for null.
func decode(data []byte, v any, what string) (bool, error) {
	if data == nil {
		return false, nil
	}
	if err := json.Unmarshal(data, v); err != nil {
		return false, fmt.Errorf("its answer isn't %s MixMusic takes: %v", what, err)
	}
	return true, nil
}

func (s musicShape) results(data []byte) (media.SearchResults, error) {
	var in struct {
		Tracks    []musicTrack    `json:"tracks"`
		Albums    []musicAlbum    `json:"albums"`
		Artists   []musicArtist   `json:"artists"`
		Playlists []musicPlaylist `json:"playlists"`
	}
	r := media.SearchResults{Tracks: []media.Track{}, Videos: []media.Track{}, Albums: []media.Album{}, Artists: []media.Artist{},
		Playlists: []media.Playlist{}}
	if ok, err := decode(data, &in, "search results"); !ok {
		return r, err
	}
	r.Tracks = s.tracks(in.Tracks, maxFound)
	if s.albums {
		for _, a := range in.Albums {
			if al, ok := s.album1(a); ok && len(r.Albums) < maxFound {
				r.Albums = append(r.Albums, al)
			}
		}
	}
	if s.artists {
		for _, a := range in.Artists {
			if ar, ok := s.artist1(a); ok && len(r.Artists) < maxFound {
				r.Artists = append(r.Artists, ar)
			}
		}
	}
	if s.playlists {
		for _, p := range in.Playlists {
			if pl, ok := s.playlist1(p); ok && len(r.Playlists) < maxFound {
				r.Playlists = append(r.Playlists, pl)
			}
		}
	}
	return r, nil
}

func (s musicShape) album(data []byte) (media.Album, error) {
	var in musicAlbum
	if ok, err := decode(data, &in, "an album"); !ok {
		return media.Album{}, orNull(err, "it has no such album")
	}
	a, ok := s.album1(in)
	if !ok {
		return media.Album{}, errors.New("its album has no id or no title")
	}
	return a, nil
}

func (s musicShape) artist(data []byte) (media.Artist, error) {
	var in musicArtist
	if ok, err := decode(data, &in, "an artist"); !ok {
		return media.Artist{}, orNull(err, "it has no such artist")
	}
	a, ok := s.artist1(in)
	if !ok {
		return media.Artist{}, errors.New("its artist has no id or no name")
	}
	return a, nil
}

func (s musicShape) playlist(data []byte) (media.Playlist, error) {
	var in musicPlaylist
	if ok, err := decode(data, &in, "a playlist"); !ok {
		return media.Playlist{}, orNull(err, "it has no such playlist")
	}
	p, ok := s.playlist1(in)
	if !ok {
		return media.Playlist{}, errors.New("its playlist has no id or no title")
	}
	return p, nil
}

// orNull is err, or, for an answer of null, why.
func orNull(err error, null string) error {
	if err != nil {
		return err
	}
	return errors.New(null)
}

// id is the ID of the item native of the source: "" for none.
func (s musicShape) id(native string) string {
	native = strings.TrimSpace(native)
	if native == "" || len(native) > maxNative {
		return ""
	}
	return media.ID(s.source, native)
}

// ref is a link to an artist or an album of the source, of an ID only
// where the source reads its kind.
func (s musicShape) ref(r musicRef, link bool) media.Ref {
	out := media.Ref{Name: strings.TrimSpace(r.Name)}
	if link {
		out.ID = s.id(r.ID)
	}
	return out
}

func (s musicShape) refs(in []musicRef, link bool) []media.Ref {
	out := []media.Ref{}
	for _, r := range in {
		if ref := s.ref(r, link); ref.Name != "" {
			out = append(out, ref)
		}
	}
	return out
}

func (s musicShape) track(in musicTrack) (media.Track, bool) {
	t := media.Track{ID: s.id(in.ID), Source: s.source, Title: strings.TrimSpace(in.Title), Artists: s.refs(in.Artists, s.artists),
		DurationMs: whole(in.DurationMs), Artwork: images(in.Artwork), Explicit: in.Explicit, URL: https(in.URL),
		ISRC: strings.TrimSpace(in.ISRC), TrackNumber: whole(in.TrackNumber), DiscNumber: whole(in.DiscNumber),
		Year: string(in.Year)}
	if in.Album != nil {
		if r := s.ref(*in.Album, s.albums); r.Name != "" {
			t.Album = &r
		}
	}
	return t, t.ID != "" && t.Title != ""
}

// tracks are the tracks of in, n at most.
func (s musicShape) tracks(in []musicTrack, n int) []media.Track {
	out := []media.Track{}
	for _, t := range in {
		if tr, ok := s.track(t); ok && len(out) < n {
			out = append(out, tr)
		}
	}
	return out
}

func (s musicShape) album1(in musicAlbum) (media.Album, bool) {
	a := media.Album{ID: s.id(in.ID), Source: s.source, Title: strings.TrimSpace(in.Title), Artists: s.refs(in.Artists, s.artists),
		Year: string(in.Year), Artwork: images(in.Artwork), TrackCount: whole(in.TrackCount),
		Tracks: s.tracks(in.Tracks, media.MaxTracks), URL: https(in.URL), Explicit: in.Explicit}
	switch k := media.AlbumKind(in.Kind); k {
	case media.AlbumKindAlbum, media.AlbumKindSingle, media.AlbumKindEP:
		a.Kind = k
	}
	return a, a.ID != "" && a.Title != ""
}

func (s musicShape) albums1(in []musicAlbum) []media.Album {
	out := []media.Album{}
	if !s.albums {
		return out
	}
	for _, a := range in {
		if al, ok := s.album1(a); ok {
			out = append(out, al)
		}
	}
	return out
}

func (s musicShape) artist1(in musicArtist) (media.Artist, bool) {
	a := media.Artist{ID: s.id(in.ID), Source: s.source, Name: strings.TrimSpace(in.Name), Artwork: images(in.Artwork),
		Subtitle: strings.TrimSpace(in.Subtitle), Description: strings.TrimSpace(in.Description), TopTracks: s.tracks(in.TopTracks, maxFound),
		Albums: s.albums1(in.Albums), Singles: s.albums1(in.Singles), Related: []media.Ref{}, URL: https(in.URL)}
	return a, a.ID != "" && a.Name != ""
}

func (s musicShape) playlist1(in musicPlaylist) (media.Playlist, bool) {
	p := media.Playlist{ID: s.id(in.ID), Source: s.source, Title: strings.TrimSpace(in.Title), Description: strings.TrimSpace(in.Description),
		Owner: strings.TrimSpace(in.Owner), Artwork: images(in.Artwork), TrackCount: whole(in.TrackCount),
		Tracks: s.tracks(in.Tracks, media.MaxTracks), URL: https(in.URL)}
	return p, p.ID != "" && p.Title != ""
}

// whole is v, a number a plugin gives, as a whole number, 0 or more.
func whole(v float64) int { return max(wholeMs(v), 0) }

// https is u when it is an https address, else "".
func https(u string) string {
	parsed, err := url.Parse(strings.TrimSpace(u))
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return ""
	}
	return parsed.String()
}

// images are the artwork of in at https addresses, its sizes in whole
// pixels.
func images(in musicArtwork) []media.Image {
	out := []media.Image{}
	for _, img := range in {
		if u := https(img.URL); u != "" {
			out = append(out, media.Image{URL: u, Width: whole(img.Width), Height: whole(img.Height)})
		}
	}
	return out
}

// The shapes a source of music answers with, the SDK's MusicTrack,
// MusicAlbum, MusicArtist and MusicPlaylist: of the service's own IDs, and
// numbers of any kind.

// musicRef is a link to an artist or an album, or its name alone.
type musicRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (r *musicRef) UnmarshalJSON(data []byte) error {
	var name string
	if json.Unmarshal(data, &name) == nil {
		*r = musicRef{Name: name}
		return nil
	}
	type plain musicRef
	return json.Unmarshal(data, (*plain)(r))
}

// musicArtwork is artwork at sizes, or an address alone.
type musicArtwork []struct {
	URL    string  `json:"url"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

func (a *musicArtwork) UnmarshalJSON(data []byte) error {
	var u string
	if json.Unmarshal(data, &u) == nil {
		*a = musicArtwork{{URL: u}}
		return nil
	}
	type plain musicArtwork
	return json.Unmarshal(data, (*plain)(a))
}

// year is a year, as a string or a number.
type year string

func (y *year) UnmarshalJSON(data []byte) error {
	var n float64
	if json.Unmarshal(data, &n) == nil {
		*y = year(strconv.Itoa(wholeMs(n)))
		return nil
	}
	var s string
	err := json.Unmarshal(data, &s)
	*y = year(strings.TrimSpace(s))
	return err
}

type musicTrack struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Artists     []musicRef   `json:"artists"`
	Album       *musicRef    `json:"album"`
	DurationMs  float64      `json:"durationMs"`
	Artwork     musicArtwork `json:"artwork"`
	Explicit    bool         `json:"explicit"`
	URL         string       `json:"url"`
	ISRC        string       `json:"isrc"`
	TrackNumber float64      `json:"trackNumber"`
	DiscNumber  float64      `json:"discNumber"`
	Year        year         `json:"year"`
}

type musicAlbum struct {
	ID         string       `json:"id"`
	Title      string       `json:"title"`
	Artists    []musicRef   `json:"artists"`
	Kind       string       `json:"kind"`
	Year       year         `json:"year"`
	Artwork    musicArtwork `json:"artwork"`
	TrackCount float64      `json:"trackCount"`
	Tracks     []musicTrack `json:"tracks"`
	URL        string       `json:"url"`
	Explicit   bool         `json:"explicit"`
}

type musicArtist struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Artwork     musicArtwork `json:"artwork"`
	Subtitle    string       `json:"subtitle"`
	Description string       `json:"description"`
	TopTracks   []musicTrack `json:"topTracks"`
	Albums      []musicAlbum `json:"albums"`
	Singles     []musicAlbum `json:"singles"`
	URL         string       `json:"url"`
}

type musicPlaylist struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Owner       string       `json:"owner"`
	Artwork     musicArtwork `json:"artwork"`
	TrackCount  float64      `json:"trackCount"`
	Tracks      []musicTrack `json:"tracks"`
	URL         string       `json:"url"`
}

// streamOf reads what a source's stream answered: the https address of a
// track's audio, with the headers to fetch it with, and what the source
// tells of it; null, app.ErrNoStream.
func streamOf(data []byte) (sources.Stream, error) {
	var in struct {
		URL        string            `json:"url"`
		Headers    map[string]string `json:"headers"`
		Format     string            `json:"format"`
		Bitrate    float64           `json:"bitrate"`
		SampleRate float64           `json:"sampleRate"`
		NoCache    bool              `json:"noCache"`
	}
	if ok, err := decode(data, &in, "a stream"); !ok {
		if err == nil {
			err = app.ErrNoStream
		}
		return sources.Stream{}, err
	}
	u := https(in.URL)
	if u == "" {
		return sources.Stream{}, fmt.Errorf("its stream's url %q isn't an https address", in.URL)
	}
	headers := http.Header{}
	for k, v := range in.Headers {
		if !headerName(k) || strings.ContainsAny(v, "\r\n\x00") {
			return sources.Stream{}, fmt.Errorf("its stream's header %q isn't one a request takes", k)
		}
		if !reservedHeader(k) {
			headers.Set(k, v)
		}
	}
	s := sources.Stream{URL: u, Format: strings.ToLower(strings.TrimPrefix(strings.TrimSpace(in.Format), ".")),
		Bitrate: whole(in.Bitrate), SampleRate: whole(in.SampleRate), NoCache: in.NoCache}
	if len(headers) > 0 {
		s.Authorize = func(req *http.Request) {
			for k, vs := range headers {
				req.Header[k] = vs
			}
		}
	}
	return s, nil
}

// headerName reports whether name is a header's name: a token of HTTP.
func headerName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if r > 0x7e || r <= ' ' || strings.ContainsRune(`"(),/:;<=>?@[\]{}`, r) {
			return false
		}
	}
	return true
}

// reservedHeader reports whether the header name is one the engine's
// requests set themselves: a range, and how the audio comes.
func reservedHeader(name string) bool {
	switch http.CanonicalHeaderKey(name) {
	case "Range", "Host", "Connection", "Content-Length", "Transfer-Encoding", "Accept-Encoding", "Te", "Upgrade":
		return true
	}
	return false
}
