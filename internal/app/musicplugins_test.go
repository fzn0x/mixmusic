package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/sources"
	"github.com/fzn0x/mixmusic/locales"
)

// archive is the source of music of the tests' plugin, Archive Music.
var archive = media.PluginSource("archive-music", "archive")

// archiveID is the ID of the item native of archive.
func archiveID(native string) string { return media.ID(archive, native) }

// archiveTrack is the track native of archive.
func archiveTrack(native, title string) media.Track {
	return media.Track{ID: archiveID(native), Source: archive, Title: title, Artists: []media.Ref{{ID: archiveID("ar1"), Name: "Tam Reed"}},
		DurationMs: 2000}
}

// archiveSource is the tests' plugin's source of music, as the plugins'
// host adds it: it finds a song for "tide", fails for "broken" and waits
// for "slow" until it's given up; it has an album, an artist of it and a
// playlist. Its streams, which stream gives, are counted in asked.
func archiveSource(asked *atomic.Int32, stream func(id string) (sources.Stream, error)) PluginMusicSource {
	album := media.Album{ID: archiveID("al1"), Source: archive, Title: "Harbour", Artists: []media.Ref{{ID: archiveID("ar1"), Name: "Tam Reed"}},
		Tracks: []media.Track{archiveTrack("t1", "Low Tide"), archiveTrack("t2", "High Tide")}}
	s := PluginMusicSource{Plugin: "archive-music", PluginName: "Archive Music", ID: "archive", Name: "Archive", Icon: "<svg/>",
		Search: func(ctx context.Context, q string) (media.SearchResults, error) {
			switch q {
			case "broken":
				return media.SearchResults{}, errors.New("the service answered 401")
			case "slow":
				<-ctx.Done()
				return media.SearchResults{}, ctx.Err()
			}
			return media.SearchResults{Tracks: []media.Track{archiveTrack("t1", "Low Tide")}, Albums: []media.Album{{ID: album.ID, Source: archive, Title: album.Title}}}, nil
		},
		Album: func(_ context.Context, id string) (media.Album, error) {
			if id != "al1" {
				return media.Album{}, errors.New("no such album")
			}
			return album, nil
		},
		Artist: func(_ context.Context, id string) (media.Artist, error) {
			return media.Artist{ID: archiveID(id), Source: archive, Name: "Tam Reed", Albums: []media.Album{{ID: album.ID, Source: archive, Title: album.Title}}}, nil
		},
		Playlist: func(_ context.Context, id string) (media.Playlist, error) {
			return media.Playlist{ID: archiveID(id), Source: archive, Title: "Sea Songs", Tracks: album.Tracks}, nil
		},
	}
	if stream != nil {
		s.Stream = func(_ context.Context, id string, t media.Track) (sources.Stream, error) {
			asked.Add(1)
			if t.ID != archiveID(id) {
				return sources.Stream{}, errors.New("asked for another track than its ID")
			}
			return stream(id)
		}
	}
	return s
}

// TestMusicSourceCatalog searches a plugin's source of music, and opens its
// album, its artist and its playlist, by their IDs, which carry the
// source; what it fails with names it and its plugin, and once the plugin
// stops, its items tell to turn it on.
func TestMusicSourceCatalog(t *testing.T) {
	a := newQuietApp(t, nil)
	remove := a.AddMusicSource(archiveSource(nil, nil))
	cat := &Catalog{a}
	ctx := context.Background()
	if !cat.Sourced(archive) || cat.SourceName(archive) != "Archive" {
		t.Errorf("Sourced = %v, SourceName = %q", cat.Sourced(archive), cat.SourceName(archive))
	}
	if list := cat.MusicSources(); len(list) != 1 || list[0].Source() != archive || list[0].Icon != "<svg/>" {
		t.Errorf("MusicSources = %+v", list)
	}
	res, err := cat.SourceSearch(ctx, archive, "tide")
	if err != nil || len(res.Tracks) != 1 || res.Tracks[0].ID != "archive-music.archive:t1" || len(res.Albums) != 1 {
		t.Fatalf("SourceSearch = %+v, %v", res, err)
	}
	if al, err := cat.Album(ctx, res.Albums[0].ID); err != nil || len(al.Tracks) != 2 {
		t.Errorf("Album = %+v, %v", al, err)
	}
	if ar, err := cat.Artist(ctx, archiveID("ar1")); err != nil || ar.Name != "Tam Reed" {
		t.Errorf("Artist = %+v, %v", ar, err)
	}
	if songs, err := cat.ArtistSongs(ctx, archiveID("ar1"), nil); err != nil || len(songs) != 2 {
		t.Errorf("ArtistSongs = %d, %v", len(songs), err)
	}
	if p, err := cat.Playlist(ctx, archiveID("pl1")); err != nil || p.Title != "Sea Songs" || len(p.Tracks) != 2 {
		t.Errorf("Playlist = %+v, %v", p, err)
	}

	named := locales.LyricsSourcePluginName("Archive", "Archive Music")
	_, err = cat.SourceSearch(ctx, archive, "broken")
	if got := ErrorWords(err); got != locales.MusicSourceFailed(named, "the service answered 401") {
		t.Errorf("a failure says %q", got)
	}
	wait := pluginSourceWait
	pluginSourceWait = 20 * time.Millisecond
	t.Cleanup(func() { pluginSourceWait = wait })
	_, err = cat.SourceSearch(ctx, archive, "slow")
	if got := ErrorWords(err); got != locales.MusicSourceFailed(named, locales.LyricsTranslatorTooLong()) {
		t.Errorf("no answer says %q", got)
	}

	remove()
	_, err = cat.Album(ctx, archiveID("al1"))
	if !errors.Is(err, errPluginSourceOff) || ErrorWords(err) != locales.MusicSourceOff("archive-music") {
		t.Errorf("an album of a plugin that stopped: %v (%q)", err, ErrorWords(err))
	}
	if cat.Sourced(archive) || cat.SourceName(archive) != "archive-music" {
		t.Errorf("once the plugin stopped: Sourced = %v, SourceName = %q", cat.Sourced(archive), cat.SourceName(archive))
	}
}

// pcmWAV is a WAV file of a 440 Hz tone, of 16 bits at 44.1 kHz in
// stereo, of length.
func pcmWAV(length time.Duration) []byte {
	const rate = 44100
	frames := int(length.Seconds() * rate)
	pcm := make([]byte, 0, 4*frames)
	for i := range frames {
		v := int16(8000 * math.Sin(2*math.Pi*440*float64(i)/rate))
		pcm = binary.LittleEndian.AppendUint16(pcm, uint16(v))
		pcm = binary.LittleEndian.AppendUint16(pcm, uint16(v))
	}
	b := []byte("RIFF")
	b = binary.LittleEndian.AppendUint32(b, uint32(36+len(pcm)))
	b = append(b, "WAVEfmt "...)
	b = binary.LittleEndian.AppendUint32(b, 16)
	b = binary.LittleEndian.AppendUint16(b, 1) // PCM
	b = binary.LittleEndian.AppendUint16(b, 2)
	b = binary.LittleEndian.AppendUint32(b, rate)
	b = binary.LittleEndian.AppendUint32(b, rate*4)
	b = binary.LittleEndian.AppendUint16(b, 4)
	b = binary.LittleEndian.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(pcm)))
	return append(b, pcm...)
}

// engineHeard are the events of an engine of a test, which keeps the errors.
type engineHeard struct {
	mu     sync.Mutex
	errors []error
}

func (h *engineHeard) Time(time.Duration, time.Duration) {}
func (h *engineHeard) Ended()                            {}
func (h *engineHeard) Playing(bool)                      {}
func (h *engineHeard) Buffering(bool)                    {}
func (h *engineHeard) Error(err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.errors = append(h.errors, err)
}

// TestMusicSourcePlays plays a track of a plugin's source in the engine,
// from the https address and the headers its source gives, found once:
// it joins the offline cache once it came whole, and plays from there
// next, also once the plugin stopped, which has the queue pass over the
// source's tracks the cache doesn't hold. Track info tells the source and
// the stream.
func TestMusicSourcePlays(t *testing.T) {
	wav := pcmWAV(2 * time.Second)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer users-own-key" {
			http.Error(w, "who are you", http.StatusUnauthorized)
			return
		}
		http.ServeContent(w, r, "t1.wav", time.Time{}, bytes.NewReader(wav))
	}))
	t.Cleanup(srv.Close)
	a := newQuietApp(t, nil)
	st := a.settings.Get()
	if st.CacheSizeMB == 0 {
		st.CacheSizeMB = 512
		if err := a.settings.Set(st); err != nil {
			t.Fatal(err)
		}
	}
	if a.cache == nil {
		t.Fatal("expected app cache to be initialized")
	}
	var asked atomic.Int32
	remove := a.AddMusicSource(archiveSource(&asked, func(id string) (sources.Stream, error) {
		key := "users-own-key"
		if id == "refused" {
			key = "another"
		}
		return sources.Stream{URL: srv.URL + "/" + id + ".wav", Authorize: func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+key) },
			Format: "wav", Bitrate: 1411, SampleRate: 44100}, nil
	}))
	p := &Player{a}
	ctx := context.Background()
	lowTide := archiveTrack("t1", "Low Tide")
	src, err := p.Prepare(ctx, lowTide)
	if err != nil || src.Mode != PlaybackStream || src.Cached || !strings.Contains(src.URL, "/src/archive-music.archive/") ||
		strings.Contains(src.URL, srv.URL) {
		t.Fatalf("Prepare = %+v, %v", src, err)
	}

	events := &engineHeard{}
	e := audio.NewEngine(a.openNative, startSilent, events)
	t.Cleanup(e.Close)
	if err := e.Load(src.URL, audio.Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the track to play", func() bool { return e.Position() > 100*time.Millisecond })
	if l, ok := e.Loaded(); !ok || !l.Ready || l.Format.Codec != "PCM" || l.Format.SampleRate != 44100 || l.Format.Channels != 2 {
		t.Errorf("the engine plays %+v", l)
	}
	waitFor(t, "the offline cache to hold the track", func() bool { return a.pluginOffline(lowTide) })
	if n := asked.Load(); n != 1 {
		t.Errorf("the source was asked for %d streams, not 1", n)
	}
	info, err := p.TrackInfo(ctx, lowTide, nil)
	if err != nil || info.Plugin == nil || info.Plugin.Source != "Archive" || info.Plugin.Plugin != "Archive Music" || !info.Plugin.Found ||
		info.Plugin.Format != "wav" || info.Plugin.SampleRate != 44100 || info.File == nil || info.File.Kind != FileCache {
		t.Errorf("TrackInfo = %+v (%+v), %v", info, info.Plugin, err)
	}
	if src, err := p.Prepare(ctx, lowTide); err != nil || !src.Cached {
		t.Errorf("Prepare from the cache = %+v, %v", src, err)
	}

	// A stream the service refuses says so, naming the source.
	refused := archiveTrack("refused", "Rip Tide")
	src, err = p.Prepare(ctx, refused)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.openNative(ctx, src.URL, func() bool { return false }); ErrorWords(err) !=
		locales.MusicSourceFailed(locales.LyricsSourcePluginName("Archive", "Archive Music"), "the server answered HTTP 401") {
		t.Errorf("a refused stream: %v (%q)", err, ErrorWords(err))
	}

	// The plugin stops: what the cache holds plays still.
	remove()
	if src, err := p.Prepare(ctx, lowTide); err != nil || !src.Cached {
		t.Errorf("Prepare from the cache, the plugin off = %+v, %v", src, err)
	}
	_, err = p.Prepare(ctx, archiveTrack("t2", "High Tide"))
	var down *player.SourceDown
	if !errors.As(err, &down) || down.Message != locales.MusicSourceOff("archive-music") || down.Down(lowTide) ||
		!down.Down(archiveTrack("t3", "Ebb")) || down.Down(media.Track{ID: "yt:abcdefghijk", Source: media.SourceYouTube}) {
		t.Errorf("Prepare with the plugin off = %v", err)
	}
	events.mu.Lock()
	defer events.mu.Unlock()
	if len(events.errors) > 0 {
		t.Errorf("the engine failed: %v", events.errors)
	}
}

// TestMusicSourceRecording plays a track its source gives no audio of
// from its recording on YouTube Music, as a Spotify track: one of a source
// of no streams at all, without asking it, and one its source answers none
// for, asked once.
func TestMusicSourceRecording(t *testing.T) {
	a := newQuietApp(t, nil)
	a.matcher = match.New(noSearch{}, nil)
	var asked atomic.Int32
	a.AddMusicSource(archiveSource(&asked, func(string) (sources.Stream, error) { return sources.Stream{}, ErrNoStream }))
	p := &Player{a}
	ctx := context.Background()
	highTide := archiveTrack("t2", "High Tide")
	recording := func(err error) bool { return errors.Is(err, match.ErrNoMatch) || errors.Is(err, player.ErrOffline) }
	if _, err := p.Prepare(ctx, highTide); !recording(err) || asked.Load() != 1 {
		t.Errorf("Prepare = %v, the source asked %d times", err, asked.Load())
	}
	if !a.playsRecording(highTide) {
		t.Error("the track doesn't play from its recording")
	}
	if info, err := p.TrackInfo(ctx, highTide, nil); err != nil || info.Plugin == nil || info.Plugin.Source != "Archive" || info.Plugin.Found {
		t.Errorf("TrackInfo = %+v, %v", info.Plugin, err)
	}

	// A source of no streams at all isn't asked.
	a.AddMusicSource(archiveSource(&asked, nil))
	if _, err := p.Prepare(ctx, archiveTrack("t4", "Neap Tide")); !recording(err) || asked.Load() != 1 {
		t.Errorf("Prepare of a source of no streams = %v, the source asked %d times", err, asked.Load())
	}
}

// TestMusicSourceHLSNoCache plays a fragmented MP4 AAC VOD HLS stream with
// NoCache set through the audio engine and confirms nothing is written to the
// offline cache or offline-tracks records, and TrackInfo reports no cache file.
func TestMusicSourceHLSNoCache(t *testing.T) {
	raw, err := os.ReadFile("../../mp4/testdata/fragmented.m4a")
	if err != nil {
		t.Fatal(err)
	}
	var init []byte
	var segs [][]byte
	for off, initEnd := 0, 0; off+8 <= len(raw); {
		sz := int(binary.BigEndian.Uint32(raw[off : off+4]))
		typ := string(raw[off+4 : off+8])
		if sz < 8 || off+sz > len(raw) {
			t.Fatalf("bad box %q size %d at %d", typ, sz, off)
		}
		end := off + sz
		if initEnd == 0 {
			if typ == "moov" {
				initEnd = end
				init = raw[:initEnd]
			}
			off = end
			continue
		}
		if typ == "moof" {
			segEnd := end
			if segEnd+8 <= len(raw) && string(raw[segEnd+4:segEnd+8]) == "mdat" {
				mdatSz := int(binary.BigEndian.Uint32(raw[segEnd : segEnd+4]))
				if mdatSz >= 8 && segEnd+mdatSz <= len(raw) {
					segEnd += mdatSz
				}
			}
			segs = append(segs, raw[off:segEnd])
			off = segEnd
			continue
		}
		off = end
	}
	if len(init) == 0 || len(segs) < 2 {
		t.Fatalf("fragmented.m4a split: init=%d segs=%d", len(init), len(segs))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/playlist.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			var b strings.Builder
			b.WriteString("#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-TARGETDURATION:1\n#EXT-X-MAP:URI=\"init.mp4\"\n")
			for i := range segs {
				fmt.Fprintf(&b, "#EXTINF:0.5,\nseg-%d.m4s\n", i)
			}
			b.WriteString("#EXT-X-ENDLIST\n")
			io.WriteString(w, b.String())
		case r.URL.Path == "/init.mp4":
			w.Write(init)
		case strings.HasPrefix(r.URL.Path, "/seg-") && strings.HasSuffix(r.URL.Path, ".m4s"):
			var idx int
			if _, err := fmt.Sscanf(r.URL.Path, "/seg-%d.m4s", &idx); err != nil || idx < 0 || idx >= len(segs) {
				http.NotFound(w, r)
				return
			}
			w.Write(segs[idx])
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	a := newQuietApp(t, nil)
	st := a.settings.Get()
	if st.CacheSizeMB == 0 {
		st.CacheSizeMB = 512
		if err := a.settings.Set(st); err != nil {
			t.Fatal(err)
		}
	}
	if a.cache == nil {
		t.Fatal("expected app cache to be initialized")
	}
	var asked atomic.Int32
	a.AddMusicSource(archiveSource(&asked, func(id string) (sources.Stream, error) {
		return sources.Stream{URL: srv.URL + "/playlist.m3u8", Format: "hls", Bitrate: 160, NoCache: true}, nil
	}))
	p := &Player{a}
	ctx := context.Background()
	track := archiveTrack("hls1", "HLS Track")
	src, err := p.Prepare(ctx, track)
	if err != nil || src.Cached {
		t.Fatalf("Prepare = %+v, %v", src, err)
	}
	a.noteCached(track, src, nil)
	a.keptOffline.noting.Wait()

	events := &engineHeard{}
	e := audio.NewEngine(a.openNative, startSilent, events)
	var closeEngine sync.Once
	stopEngine := func() { closeEngine.Do(e.Close) }
	t.Cleanup(stopEngine)
	if err := e.Load(src.URL, audio.Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the HLS track to play", func() bool { return e.Position() > 100*time.Millisecond })
	// Read the stream to EOF and close it so any Keep callback would have completed.
	rawSrc, err := a.openNative(ctx, src.URL, func() bool { return false })
	if err != nil {
		t.Fatalf("openNative: %v", err)
	}
	if _, err := io.ReadAll(rawSrc); err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	rawSrc.Close()
	stopEngine()
	a.keptOffline.noting.Wait()

	if a.pluginOffline(track) {
		t.Error("NoCache track reported as playing offline")
	}
	key := pluginCacheKey(archive, "hls1")
	if _, _, ok := a.cache.Find(key); ok {
		t.Error("NoCache track was written to the offline cache")
	}
	if _, ok := a.record(key); ok {
		t.Error("NoCache track was written to offline-tracks records")
	}
	if _, ck := a.trackCacheKeys(track, nil, nil, a.settings.Get()); ck != "" {
		t.Errorf("trackCacheKeys returned %q for NoCache track", ck)
	}
	info, err := p.TrackInfo(ctx, track, nil)
	if err != nil || info.Plugin == nil || !info.Plugin.Found || info.File != nil {
		t.Errorf("TrackInfo = %+v (plugin=%+v, file=%+v), %v", info, info.Plugin, info.File, err)
	}
	events.mu.Lock()
	defer events.mu.Unlock()
	if len(events.errors) > 0 {
		t.Errorf("the engine failed: %v", events.errors)
	}
}

// TestMusicSourceNoCacheEvictsAndSurvivesForget verifies that NoCache evicts
// pre-existing cache entries and offline-tracks records, filters cachedTracks
// while known NoCache, and prevents noteCached from writing a record even
// after m.found is cleared.
func TestMusicSourceNoCacheEvictsAndSurvivesForget(t *testing.T) {
	wav := pcmWAV(500 * time.Millisecond)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(wav)
	}))
	t.Cleanup(srv.Close)

	a := newQuietApp(t, nil)
	st := a.settings.Get()
	if st.CacheSizeMB == 0 {
		st.CacheSizeMB = 512
		if err := a.settings.Set(st); err != nil {
			t.Fatal(err)
		}
	}
	if a.cache == nil {
		t.Fatal("expected app cache to be initialized")
	}
	var asked atomic.Int32
	a.AddMusicSource(archiveSource(&asked, func(id string) (sources.Stream, error) {
		return sources.Stream{URL: srv.URL + "/" + id + ".wav", Format: "wav", NoCache: true}, nil
	}))
	p := &Player{a}
	ctx := context.Background()

	// Seed a stale cache file + offline-tracks record for evict1.
	evict1 := archiveTrack("evict1", "Evict One")
	key1 := pluginCacheKey(archive, "evict1")
	if !a.cache.Put(key1, "audio/wav", wav) {
		t.Fatal("failed to seed cache")
	}
	a.recordCached(key1, evict1)

	// Mark evict1 as NoCache in m.found before eviction runs: cachedTracks must hide it.
	a.musicPlugins.keep(evict1, "evict1", sources.Stream{URL: srv.URL + "/evict1.wav", Format: "wav", NoCache: true}, false)
	for _, tr := range a.cachedTracks() {
		if tr.ID == evict1.ID {
			t.Errorf("cachedTracks listed NoCache track %s", tr.ID)
		}
	}

	// Prepare calls Stream (because pluginNoCache skips the cached shortcut) and evicts cache + record.
	src, err := p.Prepare(ctx, evict1)
	if err != nil || src.Cached || !src.NoCache {
		t.Fatalf("Prepare = %+v, %v; want !Cached and NoCache", src, err)
	}
	// Clear m.found to simulate eviction / reload / restart.
	a.musicPlugins.mu.Lock()
	a.musicPlugins.forget(archive)
	a.musicPlugins.mu.Unlock()

	// noteCached uses src.NoCache and must not recreate the record even after m.found is cleared.
	a.noteCached(evict1, src, nil)
	a.keptOffline.noting.Wait()

	if _, _, ok := a.cache.Find(key1); ok {
		t.Error("cache file survived NoCache eviction")
	}
	if _, ok := a.record(key1); ok {
		t.Error("offline-tracks record survived NoCache eviction or was recreated by noteCached")
	}
	for _, tr := range a.cachedTracks() {
		if tr.ID == evict1.ID {
			t.Errorf("cachedTracks listed evicted track %s after forget", tr.ID)
		}
	}
	if a.pluginOffline(evict1) {
		t.Error("evict1 still reported offline after forget")
	}
	if src2, err := p.Prepare(ctx, evict1); err != nil || src2.Cached {
		t.Fatalf("Prepare after forget = %+v, %v; want !Cached", src2, err)
	}

	// Also verify openPluginTrack evicts a stale cache entry directly.
	evict2 := archiveTrack("evict2", "Evict Two")
	key2 := pluginCacheKey(archive, "evict2")
	if !a.cache.Put(key2, "audio/wav", wav) {
		t.Fatal("failed to seed cache for evict2")
	}
	a.recordCached(key2, evict2)
	a.musicPlugins.keep(evict2, "evict2", sources.Stream{URL: srv.URL + "/evict2.wav", Format: "wav", NoCache: true}, false)
	rawSrc, err := a.openPluginTrack(ctx, archive, "evict2", func() bool { return false })
	if err != nil {
		t.Fatalf("openPluginTrack: %v", err)
	}
	if _, err := io.ReadAll(rawSrc); err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	rawSrc.Close()
	a.musicPlugins.mu.Lock()
	a.musicPlugins.forget(archive)
	a.musicPlugins.mu.Unlock()
	if _, _, ok := a.cache.Find(key2); ok {
		t.Error("cache file for evict2 survived openPluginTrack NoCache eviction")
	}
	if _, ok := a.record(key2); ok {
		t.Error("offline-tracks record for evict2 survived openPluginTrack NoCache eviction")
	}
}
