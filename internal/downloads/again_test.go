package downloads

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// quietAudio is another short track of Opus in WebM than webmAudio.
var quietAudio = sync.OnceValue(func() []byte {
	data, err := os.ReadFile(filepath.Join("..", "..", "opus", "testdata", "fec-stereo-40.webm"))
	if err != nil {
		panic(err)
	}
	return data
})

// rated is the fake YouTube of downloads in each quality: webmAudio in Normal,
// quietAudio at data saver, and mp4Audio at its best, which it gives an account
// alone. It keeps what it was asked for, as "aaaaaaaaaaa saver".
type rated struct {
	signedOut bool
	mu        sync.Mutex
	calls     []string
	from      []int64 // where each download went on from
	// fail, if set, is why it gives none in the quality; hold holds those in
	// it halfway until they are canceled, or let is closed, telling holding.
	fail         map[string]error
	hold         string
	holding, let chan struct{}
	// tracks are the audio tracks it gives, by quality: the original for none.
	tracks map[string]string
	// ending, if set, keeps a canceled download from ending until it's closed.
	ending chan struct{}
}

func (f *rated) Download(ctx context.Context, video string, resume func(s stream.Stream) (int64, error), w io.Writer, progress func(done, size int64)) (stream.Stream, error) {
	asked, _ := stream.QualityIn(ctx)
	q := asked
	f.mu.Lock()
	f.calls = append(f.calls, video+" "+string(q))
	err, held := f.fail[string(q)], f.hold == string(q)
	f.mu.Unlock()
	if err != nil {
		return stream.Stream{}, err
	}
	if q == stream.QualityBest && f.signedOut {
		q = stream.QualityNormal
	}
	data, mime := webmAudio, "audio/webm"
	switch q {
	case stream.QualityBest:
		data, mime = mp4Audio, "audio/mp4"
	case stream.QualitySaver:
		data = quietAudio()
	}
	s := stream.Stream{URL: fmt.Sprintf("https://example.com/videoplayback?itag=%s&lmt=1&clen=%d", q, len(data)), MimeType: mime, Size: int64(len(data)), Quality: q, Track: f.tracks[string(q)]}
	from, err := resume(s)
	if err != nil {
		return s, err
	}
	f.mu.Lock()
	f.from = append(f.from, from)
	f.mu.Unlock()
	if held {
		half := max(from, s.Size/2)
		if _, err := w.Write(data[from:half]); err != nil {
			return s, err
		}
		progress(half, s.Size)
		f.holding <- struct{}{}
		select {
		case <-ctx.Done():
			if f.ending != nil {
				<-f.ending
			}
			return s, ctx.Err()
		case <-f.let:
		}
		from = half
	}
	_, err = w.Write(data[from:])
	progress(s.Size, s.Size)
	return s, err
}

func (f *rated) asked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// files are the names in the audio folder of dir.
func files(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, "audio"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// played is what m serves of video, by whichever of its ways serve is.
func played(serve func(http.ResponseWriter, *http.Request, string) bool, video string) []byte {
	rec := httptest.NewRecorder()
	if !serve(rec, httptest.NewRequest(http.MethodGet, stream.Path(video), nil), video) {
		return nil
	}
	return rec.Body.Bytes()
}

// before serves of m the file replaced that is as long as data.
func before(m *Manager, data []byte) func(http.ResponseWriter, *http.Request, string) bool {
	return func(w http.ResponseWriter, r *http.Request, video string) bool {
		return m.ServeReplaced(w, r, video, int64(len(data)))
	}
}

// foundIn is the quality the file that a track plays from was found in: the
// tests' files are all of about Normal's bitrate, or less.
func foundIn(m *Manager, id string) string {
	k, _ := m.Lookup(id)
	return k.file.asked()
}

// TestDownloadsAgain downloads a track again in another quality: it plays from
// the file it has until the new one is whole, whose name is another, and keeps
// its lyrics (#1618).
func TestDownloadsAgain(t *testing.T) {
	dir := t.TempDir()
	f := &rated{hold: best, holding: make(chan struct{}, 9), let: make(chan struct{})}
	done := make(chan string, 9)
	m := open(t, dir, Options{Fetcher: f, Done: func(track media.Track, _ string) { done <- track.ID }})
	song := yt("aaaaaaaaaaa", "One")
	m.Add([]media.Track{song}, normal)
	m.Start()
	until(t, "the download", func() bool { return kind(m, song.ID) == Done })
	if k, _ := m.Lookup(song.ID); k.Quality() != normal {
		t.Errorf("it is in %q", k.Quality())
	}
	if ok, err := m.WriteLyrics("aaaaaaaaaaa", []byte("{}")); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if n := m.Again(best, song.ID, "yt:nosuchsong0"); n != 1 {
		t.Fatalf("%d tracks download again", n)
	}
	<-f.holding
	st, again := m.Snapshot().Again(song.ID)
	if !again || st.Kind != Downloading || st.Progress <= 0 || kind(m, song.ID) != Done || m.Snapshot().JobState(song.ID).Kind != Downloading {
		t.Errorf("meanwhile it is %+v, %v, and %v", st, again, kind(m, song.ID))
	}
	if got := played(m.Serve, "aaaaaaaaaaa"); !bytes.Equal(got, webmAudio) {
		t.Errorf("meanwhile it plays %d bytes", len(got))
	}
	if st := m.Status(); st.Tracks != 1 || st.Waiting != 1 || len(st.Jobs) != 1 || !st.Jobs[0].Again {
		t.Errorf("the status: %+v", st)
	}
	close(f.let)
	until(t, "the new file", func() bool { return foundIn(m, song.ID) == best })
	if got := played(m.Serve, "aaaaaaaaaaa"); !bytes.Equal(got, mp4Audio) {
		t.Errorf("then it plays %d bytes", len(got))
	}
	until(t, "the end", func() bool { return m.Status().Waiting == 0 })
	if got := files(t, dir); !slices.Equal(got, []string{"aaaaaaaaaaa.lyrics.json", "aaaaaaaaaaa.m4a"}) {
		t.Errorf("the folder holds %q", got)
	}
	// In the same container, the file has another name than the one before.
	m.Again(normal, song.ID)
	until(t, "Normal again", func() bool { return foundIn(m, song.ID) == normal })
	m.Again(saver, song.ID)
	until(t, "data saver", func() bool { return foundIn(m, song.ID) == saver })
	k, _ := m.Lookup(song.ID)
	if got := files(t, dir); !slices.Equal(got, []string{"aaaaaaaaaaa.2.webm", "aaaaaaaaaaa.lyrics.json"}) || filepath.Base(k.Path) != got[0] {
		t.Errorf("the folder holds %q, and it plays from %s", got, k.Path)
	}
	if !m.OwnsAudioFile("aaaaaaaaaaa.2.webm") || m.OwnsAudioFile("aaaaaaaaaaa.webm") {
		t.Error("the downloads own another file")
	}
	if p, ok := m.Snapshot().LyricsFile("aaaaaaaaaaa"); !ok || filepath.Base(p) != "aaaaaaaaaaa.lyrics.json" {
		t.Errorf("its lyrics are at %s", p)
	}
	until(t, "the end", func() bool { return m.Status().Waiting == 0 })
	if len(done) != 1 {
		t.Errorf("Done was told %d times", len(done))
	}
	m.Remove(song.ID)
	if got := files(t, dir); len(got) != 0 {
		t.Errorf("removed, it leaves %q", got)
	}
}

// TestAgainKeepsTheFile keeps the file of a track whose download again fails,
// is cancelled on its own or with all, or whose video is live by then, tells
// why it failed until it's tried again, and leaves no part.
func TestAgainKeepsTheFile(t *testing.T) {
	song := yt("aaaaaaaaaaa", "One")
	start := func(t *testing.T, f *rated) (*Manager, string) {
		dir := t.TempDir()
		m := open(t, dir, Options{Fetcher: f})
		m.Add([]media.Track{song}, normal)
		m.Start()
		until(t, "the download", func() bool { return kind(m, song.ID) == Done })
		return m, dir
	}
	plays := func(t *testing.T, m *Manager) {
		t.Helper()
		if got := played(m.Serve, "aaaaaaaaaaa"); kind(m, song.ID) != Done || !bytes.Equal(got, webmAudio) {
			t.Errorf("it is %v, and plays %d bytes", kind(m, song.ID), len(got))
		}
	}
	kept := func(t *testing.T, m *Manager, dir string) {
		t.Helper()
		plays(t, m)
		if got := files(t, dir); !slices.Equal(got, []string{"aaaaaaaaaaa.webm"}) {
			t.Errorf("the folder holds %q", got)
		}
	}
	t.Run("failed", func(t *testing.T) {
		f := &rated{fail: map[string]error{best: stream.ErrNoAudio}}
		m, _ := start(t, f)
		m.Again(best, song.ID)
		until(t, "the failure", func() bool { st, _ := m.Snapshot().Again(song.ID); return st.Kind == Failed })
		if st := m.Status(); st.Failed != 1 || st.Waiting != 0 || len(st.FailedJobs) != 1 || !st.FailedJobs[0].Again || st.FailedJobs[0].State.Reason != ReasonNoAudio {
			t.Errorf("the status: %+v", st)
		}
		plays(t, m)
		f.mu.Lock()
		f.fail = nil
		f.mu.Unlock()
		m.Retry(song.ID)
		until(t, "the new file", func() bool { return foundIn(m, song.ID) == best })
	})
	for name, cancel := range map[string]func(m *Manager){
		"cancelled":          func(m *Manager) { m.KeepAsIs(song.ID) },
		"cancelled with all": func(m *Manager) { m.CancelAll() },
	} {
		t.Run(name, func(t *testing.T) {
			f := &rated{hold: best, holding: make(chan struct{}, 9)}
			m, dir := start(t, f)
			m.Again(best, song.ID)
			<-f.holding
			cancel(m)
			until(t, "the end", func() bool { return m.Status().Waiting == 0 && len(files(t, dir)) == 1 })
			if _, again := m.Snapshot().Again(song.ID); again {
				t.Error("it downloads again still")
			}
			kept(t, m, dir)
			// As one that waits, with a part of before.
			m.SetPaused(true)
			m.Again(best, song.ID)
			if err := os.WriteFile(m.partPath("aaaaaaaaaaa"), []byte("part"), 0o644); err != nil {
				t.Fatal(err)
			}
			cancel(m)
			kept(t, m, dir)
		})
	}
	t.Run("live", func(t *testing.T) {
		m, dir := start(t, &rated{fail: map[string]error{best: stream.ErrLive}})
		m.Again(best, song.ID)
		until(t, "the end", func() bool { _, again := m.Snapshot().Again(song.ID); return !again })
		kept(t, m, dir)
	})
}

// TestAgainServesTheFileBefore serves a song that plays the file it started
// with, once another took its place, which goes at the next start.
func TestAgainServesTheFileBefore(t *testing.T) {
	dir := t.TempDir()
	song := yt("aaaaaaaaaaa", "One")
	m := Open(dir, Options{Fetcher: &rated{}, Playing: func(audio string) bool { return audio == "aaaaaaaaaaa" }})
	m.Add([]media.Track{song}, normal)
	m.Start()
	until(t, "the download", func() bool { return kind(m, song.ID) == Done })
	if got := played(before(m, webmAudio), "aaaaaaaaaaa"); got != nil {
		t.Errorf("%d bytes are served of no file before", len(got))
	}
	m.Again(best, song.ID)
	until(t, "the new file", func() bool { return foundIn(m, song.ID) == best })
	if got := played(before(m, webmAudio), "aaaaaaaaaaa"); !bytes.Equal(got, webmAudio) {
		t.Errorf("of the file before, %d bytes are served", len(got))
	}
	// A file that is still to go gives nothing its name, and stays the
	// downloads' own.
	m.Again(saver, song.ID)
	until(t, "data saver", func() bool { return foundIn(m, song.ID) == saver })
	if k, _ := m.Lookup(song.ID); filepath.Base(k.Path) != "aaaaaaaaaaa.2.webm" {
		t.Errorf("it plays from %s", k.Path)
	}
	for _, data := range [][]byte{webmAudio, mp4Audio} {
		if got := played(before(m, data), "aaaaaaaaaaa"); !bytes.Equal(got, data) {
			t.Errorf("of the two files before, the one of %d bytes is served as %d", len(data), len(got))
		}
	}
	for _, name := range []string{"aaaaaaaaaaa.webm", "aaaaaaaaaaa.m4a", "aaaaaaaaaaa.2.webm"} {
		if !m.OwnsAudioFile(name) {
			t.Errorf("%s isn't the downloads' own", name)
		}
	}
	until(t, "the end", func() bool { return len(m.Status().Jobs) == 0 })
	// They move with the song.
	to := filepath.Join(t.TempDir(), "new")
	if _, err := m.Move(t.Context(), to, true, nil); err != nil {
		t.Fatal(err)
	}
	if got := played(before(m, webmAudio), "aaaaaaaaaaa"); !bytes.Equal(got, webmAudio) {
		t.Errorf("moved, the file before is served as %d bytes", len(got))
	}
	dir = to
	m.Close()
	m = open(t, dir, Options{Fetcher: &rated{}})
	m.Start()
	until(t, "the files before gone", func() bool { return slices.Equal(files(t, dir), []string{"aaaaaaaaaaa.2.webm"}) })
	if kind(m, song.ID) != Done {
		t.Error("the song went with them")
	}
}

// TestAgainGoesAfterNewDownloads downloads what isn't here yet before what
// plays already, and goes on after a restart, each file once for the tracks
// that play it.
func TestAgainGoesAfterNewDownloads(t *testing.T) {
	dir := t.TempDir()
	one, two, twin := yt("aaaaaaaaaaa", "One"), yt("bbbbbbbbbbb", "Two"), sp("one", "One")
	o := Options{Fetcher: &rated{}, Matcher: &matcher{matches: map[string]media.Track{twin.ID: one}}}
	m := Open(dir, o)
	m.Add([]media.Track{one, twin}, normal)
	m.Start()
	until(t, "the downloads", func() bool { return m.Status().Tracks == 2 })
	m.SetPaused(true)
	if n := m.Again(best, one.ID, twin.ID); n != 2 {
		t.Fatalf("%d tracks download again", n)
	}
	m.Add([]media.Track{two}, normal)
	if jobs := m.Status().Jobs; len(jobs) != 3 || jobs[0].Track.ID != two.ID || jobs[0].Again {
		t.Errorf("they wait as %+v", jobs)
	}
	m.Close()
	f := &rated{}
	o.Fetcher = f
	m = open(t, dir, o)
	m.SetPaused(false)
	m.mu.Lock()
	j, _, _ := m.pick()
	delete(m.jobs, j.id)
	delete(m.busy, j.video)
	m.mu.Unlock()
	if j.id != two.ID || j.again {
		t.Errorf("%s goes first", j.id)
	}
	m.Start()
	until(t, "the end", func() bool { return m.Status().Waiting == 0 })
	got := f.asked()
	slices.Sort(got)
	if !slices.Equal(got, []string{"aaaaaaaaaaa best", "bbbbbbbbbbb normal"}) {
		t.Errorf("YouTube was asked for %q", got)
	}
	for _, id := range []string{one.ID, twin.ID} {
		if got := foundIn(m, id); got != best {
			t.Errorf("%s came in %q", id, got)
		}
	}
	m.Flush()
	var idx index
	data, _ := os.ReadFile(filepath.Join(dir, "index.json"))
	if err := json.Unmarshal(data, &idx); err != nil {
		t.Fatal(err)
	}
	if e := idx.Tracks[twin.ID]; e.Again != "" || e.Quality != best || idx.Files["aaaaaaaaaaa"].Found != best {
		t.Errorf("the index keeps %+v and %+v", e, idx.Files["aaaaaaaaaaa"])
	}
}

// TestGains tells which downloads another quality changes, as their files tell
// of the quality they are in.
func TestGains(t *testing.T) {
	for _, tt := range []struct {
		name  string
		f     file
		in    string
		gains []string // of saver, normal, and best, that alone upwards
	}{
		{"Normal", file{Quality: normal, Found: normal, Bitrate: 131}, normal, []string{saver, best}},
		{"a quiet song in Normal", file{Quality: normal, Found: normal, Bitrate: 80}, normal, []string{saver, best}},
		{"data saver", file{Quality: saver, Found: saver, Bitrate: 50}, saver, []string{normal, best}},
		{"data saver of a song with no less", file{Quality: saver, Found: saver, Bitrate: 129}, normal, []string{best}},
		{"High", file{Quality: best, Found: best, Bitrate: 257}, best, []string{saver, normal}},
		{"High, signed out", file{Quality: best, Found: normal, Bitrate: 131}, normal, []string{saver, best}},
		{"High of a quiet song", file{Quality: best, Found: best, Itag: 774, Bitrate: 150}, best, []string{saver, normal}},
		{"High as AAC", file{Quality: best, Itag: 141, Bitrate: 180}, best, []string{saver, normal}},
		{"High, of an account without Premium", file{Quality: best, Found: best, Bitrate: 131}, normal, []string{saver}},
		{"best, before", file{Quality: best, Bitrate: 131}, normal, []string{saver, best}},
		{"best, before, of a quiet song", file{Quality: best, Bitrate: 80}, normal, []string{saver, best}},
		{"best, before, as an account", file{Quality: best, Bitrate: 257}, best, []string{saver, normal}},
		{"data saver, before", file{Quality: saver, Bitrate: 50}, saver, []string{normal, best}},
		{"the cache's, at data saver", file{Quality: saver, Cached: true, Bitrate: 131}, normal, []string{saver, best}},
		{"the cache's low one", file{Quality: best, Cached: true, Bitrate: 50}, saver, []string{normal, best}},
		{"one that tells nothing", file{Quality: best, Cached: true}, "", nil},
	} {
		k := Kept{file: &tt.f}
		var gains []string
		for _, q := range []string{saver, normal, best} {
			if k.Gains(q, q == best) {
				gains = append(gains, q)
			}
		}
		if k.Quality() != tt.in || !slices.Equal(gains, tt.gains) {
			t.Errorf("%s: in %q, it gains in %q, want %q and %q", tt.name, k.Quality(), gains, tt.in, tt.gains)
		}
	}
	if k := (Kept{file: &file{Found: best, Bitrate: 257}}); k.Gains(normal, true) {
		t.Error("High goes down to Normal for having asked for High")
	}
	if k := (Kept{}); k.Gains(best, true) || k.Quality() != "" {
		t.Error("no file gains")
	}
}

// TestGaining lists a track for each file that another quality changes, but not
// those that download again already.
func TestGaining(t *testing.T) {
	one, two, twin := yt("aaaaaaaaaaa", "One"), yt("bbbbbbbbbbb", "Two"), sp("one", "One")
	m := open(t, t.TempDir(), Options{Fetcher: &rated{}, Matcher: &matcher{matches: map[string]media.Track{twin.ID: one}}})
	m.Add([]media.Track{one, two, twin}, normal)
	m.Start()
	until(t, "the downloads", func() bool { return m.Status().Tracks == 3 })
	ids := func(tracks []media.Track) (ids []string) {
		for _, t := range tracks {
			ids = append(ids, t.ID)
		}
		return ids
	}
	if tracks, size := m.Snapshot().Gaining(best, true, nil); !slices.Equal(ids(tracks), []string{twin.ID, two.ID}) || size != 2*int64(len(webmAudio)) {
		t.Errorf("%q gain, of %d bytes", ids(tracks), size)
	}
	if tracks, _ := m.Snapshot().Gaining(normal, false, nil); tracks != nil {
		t.Errorf("%q gain in the quality they have", ids(tracks))
	}
	// The file of one hidden, as itself or as its recording, isn't offered.
	hides := func(t media.Track) bool { return t.ID == one.ID }
	if tracks, _ := m.Snapshot().Gaining(best, true, hides); !slices.Equal(ids(tracks), []string{two.ID}) {
		t.Errorf("%q gain as one is hidden", ids(tracks))
	}
	m.SetPaused(true)
	m.Again(best, two.ID)
	if tracks, _ := m.Snapshot().Gaining(best, true, nil); !slices.Equal(ids(tracks), []string{twin.ID}) {
		t.Errorf("%q gain as the other waits", ids(tracks))
	}
	if n := m.Again(best, two.ID) + m.Again("lossless", one.ID); n != 0 {
		t.Errorf("%d more download again", n)
	}
	var none *Manager
	if tracks, _ := none.Snapshot().Gaining(best, true, nil); tracks != nil || none.Again(best, "x") != 0 {
		t.Error("no downloads gain")
	}
}

// TestAgainMergesOneFile has a folder that holds a track take in no other file
// of it from the downloads that move there.
func TestAgainMergesOneFile(t *testing.T) {
	with := func(path string) *index {
		x := newIndex()
		song := yt("aaaaaaaaaaa", "One")
		x.Tracks[song.ID] = &entry{Track: song, Pins: []string{pinTrack}, Seq: 1}
		x.Files["aaaaaaaaaaa"] = &file{Path: path}
		return x
	}
	x := merge(with("audio/aaaaaaaaaaa.webm"), with("audio/aaaaaaaaaaa.2.webm"))
	if got := x.Files["aaaaaaaaaaa"].Path; got != "audio/aaaaaaaaaaa.webm" || !slices.Equal(x.Pending, []string{"audio/aaaaaaaaaaa.2.webm"}) {
		t.Errorf("it plays from %s, and %q go", got, x.Pending)
	}
	if x = merge(with("audio/aaaaaaaaaaa.webm"), with("audio/aaaaaaaaaaa.webm")); len(x.Pending) != 0 {
		t.Errorf("%q go", x.Pending)
	}
}

// TestAgainStopped lists a download again no more once it's stopped, though it
// takes a while to end: a second press on its row must not remove the song.
func TestAgainStopped(t *testing.T) {
	song := yt("aaaaaaaaaaa", "One")
	f := &rated{hold: best, holding: make(chan struct{}, 9), ending: make(chan struct{})}
	m := open(t, t.TempDir(), Options{Fetcher: f})
	m.Add([]media.Track{song}, normal)
	m.Start()
	until(t, "the download", func() bool { return kind(m, song.ID) == Done })
	m.Again(best, song.ID)
	<-f.holding
	m.KeepAsIs(song.ID)
	if jobs := m.Status().Jobs; len(jobs) != 0 {
		t.Errorf("stopped, it's listed as %+v", jobs)
	}
	close(f.ending)
	until(t, "the end", func() bool { m.mu.Lock(); defer m.mu.Unlock(); return len(m.jobs) == 0 })
	if got := played(m.Serve, "aaaaaaaaaaa"); !bytes.Equal(got, webmAudio) {
		t.Errorf("it plays %d bytes", len(got))
	}
}

// TestAgainKeepsTheLanguage has a track downloaded in another language than its
// original keep that audio, where YouTube has the other quality in the original
// alone, and not be offered in it again.
func TestAgainKeepsTheLanguage(t *testing.T) {
	video := yt("aaaaaaaaaaa", "A talk")
	video.Video = true
	official, episode := video, yt("aaaaaaaaaaa", "An episode")
	official.VideoType = media.VideoOfficial
	episode.Episode = &media.Episode{}
	for _, c := range []struct {
		name   string
		track  media.Track
		tracks map[string]string
		before bool // downloaded by a MixMusic that kept no track
		cached bool // it came from the offline cache
		comes  bool
	}{
		{name: "the original alone", track: video, tracks: map[string]string{normal: "es"}},
		{name: "in the language too", track: video, tracks: map[string]string{normal: "es", best: "es"}, comes: true},
		{name: "a video with no other track", track: video, comes: true},
		{name: "a video, before", track: video, before: true},
		{name: "an episode, before", track: episode, before: true},
		{name: "an official music video, before", track: official, before: true, comes: true},
		{name: "a song of the cache", track: yt("aaaaaaaaaaa", "One"), cached: true},
		{name: "a song, before", track: yt("aaaaaaaaaaa", "One"), before: true, comes: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			o := Options{Fetcher: &rated{tracks: c.tracks}, Language: func() string { return "es" }}
			if c.cached {
				path := filepath.Join(t.TempDir(), "aaaaaaaaaaa.es.webm")
				if err := os.WriteFile(path, webmAudio, 0o644); err != nil {
					t.Fatal(err)
				}
				o.Cache = sharedCache{path}
			}
			m := open(t, dir, o)
			m.Add([]media.Track{c.track}, normal)
			m.Start()
			until(t, "the download", func() bool { return kind(m, c.track.ID) == Done })
			if k, _ := m.Lookup(c.track.ID); k.file.Cached != c.cached {
				t.Fatalf("it came from the cache: %v", k.file.Cached)
			}
			if c.before {
				m.mu.Lock()
				f := *m.idx.Files["aaaaaaaaaaa.es"]
				f.Track = ""
				m.idx.Files["aaaaaaaaaaa.es"] = &f
				m.mu.Unlock()
			}
			m.Again(best, c.track.ID)
			until(t, "the end", func() bool { return m.Status().Waiting == 0 && len(m.Status().Jobs) == 0 })
			want := webmAudio
			if c.comes {
				want = mp4Audio
			}
			if got := played(m.Serve, "aaaaaaaaaaa.es"); !bytes.Equal(got, want) {
				t.Errorf("it plays %d bytes, not %d", len(got), len(want))
			}
			k, _ := m.Lookup(c.track.ID)
			if k.Gains(best, true) || !c.comes && !k.Gains(saver, false) || m.Status().Failed != 0 || len(files(t, dir)) != 1 {
				t.Errorf("then it gains in High: %v, in data saver: %v; %d failed, and the folder holds %q", k.Gains(best, true), k.Gains(saver, false), m.Status().Failed, files(t, dir))
			}
		})
	}
}

// TestAgainMatchedAnew leaves nothing of the recording a track played from,
// once it's matched to another as it downloads again.
func TestAgainMatchedAnew(t *testing.T) {
	one, two, twin := yt("aaaaaaaaaaa", "One"), yt("bbbbbbbbbbb", "Two"), sp("one", "One")
	mt := &matcher{matches: map[string]media.Track{twin.ID: one}}
	f := &rated{hold: best, holding: make(chan struct{}, 9)}
	dir := t.TempDir()
	m := open(t, dir, Options{Fetcher: f, Matcher: mt})
	m.Add([]media.Track{twin}, normal)
	m.Start()
	until(t, "the download", func() bool { return kind(m, twin.ID) == Done })
	m.Again(best, twin.ID)
	<-f.holding
	mt.mu.Lock()
	mt.matches[twin.ID] = two
	mt.mu.Unlock()
	f.mu.Lock()
	f.hold = ""
	f.mu.Unlock()
	m.Rematch(twin.ID)
	until(t, "the other recording", func() bool { return kind(m, twin.ID) == Done && len(m.Status().Jobs) == 0 })
	if got := files(t, dir); len(got) != 1 || audioVideoStem(got[0]) != "bbbbbbbbbbb" {
		t.Errorf("the folder holds %q", got)
	}
}

// TestAgainRemovedWithATwin leaves no part once the track that downloads again
// is removed, while another plays the file it had.
func TestAgainRemovedWithATwin(t *testing.T) {
	one, twin := yt("aaaaaaaaaaa", "One"), sp("one", "One")
	f := &rated{hold: best, holding: make(chan struct{}, 9)}
	dir := t.TempDir()
	m := open(t, dir, Options{Fetcher: f, Matcher: &matcher{matches: map[string]media.Track{twin.ID: one}}})
	m.Add([]media.Track{one, twin}, normal)
	m.Start()
	until(t, "the downloads", func() bool { return m.Status().Tracks == 2 })
	m.Again(best, twin.ID)
	<-f.holding
	m.Remove(twin.ID)
	until(t, "the end", func() bool { return slices.Equal(files(t, dir), []string{"aaaaaaaaaaa.webm"}) })
	if kind(m, one.ID) != Done {
		t.Error("the other track went too")
	}
}

// sharedCache is an offline cache in the downloads' folder, of the file at path.
type sharedCache struct{ path string }

func (c sharedCache) Find(string) (string, string, bool) {
	_, err := os.Stat(c.path)
	return c.path, "audio/webm", err == nil
}

func (c sharedCache) Take(_, dst string) (bool, error) {
	if c.path == dst {
		return true, nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false, err
	}
	return true, os.Rename(c.path, dst)
}

// TestAgainThenAnew keeps, at the next start, the file of a track that was
// downloaded again as it played, removed, and downloaded anew, from a cache in
// the same folder, which had the file before.
func TestAgainThenAnew(t *testing.T) {
	song := yt("aaaaaaaaaaa", "One")
	dir := t.TempDir()
	path := filepath.Join(dir, "audio", "aaaaaaaaaaa.webm")
	m := Open(dir, Options{Fetcher: &rated{}, Cache: sharedCache{path}, Playing: func(string) bool { return true }})
	m.Add([]media.Track{song}, normal)
	m.Start()
	until(t, "the download", func() bool { return kind(m, song.ID) == Done })
	m.Again(saver, song.ID)
	until(t, "data saver", func() bool { return foundIn(m, song.ID) == saver && len(m.Status().Jobs) == 0 })
	m.Remove(song.ID)
	if got := files(t, dir); len(got) != 0 {
		t.Errorf("removed, it leaves %q", got)
	}
	// As a file that couldn't be deleted, which the cache then finds. An older
	// MixMusic also had a download take the name of one.
	goes := func(p string) {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.idx.Pending = append(m.idx.Pending, p)
		m.changed()
	}
	goes("audio/aaaaaaaaaaa.webm")
	if err := os.WriteFile(path, webmAudio, 0o644); err != nil {
		t.Fatal(err)
	}
	m.Add([]media.Track{song}, normal)
	until(t, "the download anew", func() bool { return kind(m, song.ID) == Done })
	goes("audio/aaaaaaaaaaa.2.webm")
	m.Close()
	m = open(t, dir, Options{Fetcher: &rated{}})
	m.check()
	if got := files(t, dir); kind(m, song.ID) != Done || !slices.Equal(got, []string{"aaaaaaaaaaa.2.webm"}) || len(m.idx.Pending) != 0 {
		t.Errorf("at the next start it's %v; the folder holds %q, and %q go", kind(m, song.ID), got, m.idx.Pending)
	}
}

// paused downloads track again in High, halfway, and pauses.
func (f *rated) paused(t *testing.T, m *Manager, id string) {
	t.Helper()
	m.Again(best, id)
	<-f.holding
	m.SetPaused(true)
	until(t, "the pause", func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return len(m.jobs) == 0
	})
	f.mu.Lock()
	f.hold = ""
	f.mu.Unlock()
}

// TestAgainGoesOnFromItsPart goes on with a download made again from what came
// of it, after a pause, a restart and a move.
func TestAgainGoesOnFromItsPart(t *testing.T) {
	song := yt("aaaaaaaaaaa", "One")
	for _, turn := range []string{"a pause", "a restart", "a move"} {
		t.Run(turn, func(t *testing.T) {
			dir := t.TempDir()
			f := &rated{hold: best, holding: make(chan struct{}, 9)}
			m := Open(dir, Options{Fetcher: f})
			defer func() { m.Close() }()
			m.Add([]media.Track{song}, normal)
			m.Start()
			until(t, "the download", func() bool { return kind(m, song.ID) == Done && len(m.Status().Jobs) == 0 })
			f.paused(t, m, song.ID)
			switch turn {
			case "a restart":
				m.Close()
				m = Open(dir, Options{Fetcher: f})
				m.Start()
			case "a move":
				dir = filepath.Join(t.TempDir(), "new")
				if _, err := m.Move(context.Background(), dir, true, nil); err != nil {
					t.Fatal(err)
				}
			}
			if got := played(m.Serve, "aaaaaaaaaaa"); !bytes.Equal(got, webmAudio) {
				t.Errorf("meanwhile it plays %d bytes", len(got))
			}
			m.SetPaused(false)
			until(t, "High", func() bool { return foundIn(m, song.ID) == best && len(m.Status().Jobs) == 0 })
			f.mu.Lock()
			defer f.mu.Unlock()
			if want := []int64{0, 0, int64(len(mp4Audio) / 2)}; !slices.Equal(f.from, want) {
				t.Errorf("the downloads came from %v, not %v", f.from, want)
			}
		})
	}
}

// TestAgainPausedLeavesNoPart leaves no part of a download made again that
// waits, once its track keeps its file, is removed, or is matched to another
// recording, while another track plays that file: also when it's canceled as the
// downloads move to another drive, before its part's turn there or after.
func TestAgainPausedLeavesNoPart(t *testing.T) {
	one, two, twin := yt("aaaaaaaaaaa", "One"), yt("bbbbbbbbbbb", "Two"), sp("one", "One")
	for _, c := range []struct {
		name string
		do   func(t *testing.T, m *Manager, mt *matcher)
		want []string
	}{
		{"kept", func(_ *testing.T, m *Manager, _ *matcher) { m.KeepAsIs(twin.ID) }, []string{"aaaaaaaaaaa.webm"}},
		{"removed", func(_ *testing.T, m *Manager, _ *matcher) { m.Remove(twin.ID) }, []string{"aaaaaaaaaaa.webm"}},
		{"matched anew", func(_ *testing.T, m *Manager, mt *matcher) {
			mt.mu.Lock()
			mt.matches[twin.ID] = two
			mt.mu.Unlock()
			m.Rematch(twin.ID)
			m.SetPaused(false)
		}, []string{"aaaaaaaaaaa.webm", "bbbbbbbbbbb.m4a"}},
		{"canceled before it moves", func(t *testing.T, m *Manager, _ *matcher) { moveCanceling(t, m, twin.ID, 1) }, []string{"aaaaaaaaaaa.webm"}},
		{"canceled once it moved", func(t *testing.T, m *Manager, _ *matcher) { moveCanceling(t, m, twin.ID, 2) }, []string{"aaaaaaaaaaa.webm"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			mt := &matcher{matches: map[string]media.Track{twin.ID: one}}
			f := &rated{hold: best, holding: make(chan struct{}, 9)}
			m := open(t, t.TempDir(), Options{Fetcher: f, Matcher: mt})
			m.Add([]media.Track{one, twin}, normal)
			m.Start()
			until(t, "the downloads", func() bool { return m.Status().Tracks == 2 && len(m.Status().Jobs) == 0 })
			f.paused(t, m, twin.ID)
			c.do(t, m, mt)
			until(t, "the end", func() bool {
				return len(m.Status().Jobs) == 0 && (kind(m, twin.ID) == Done || kind(m, twin.ID) == None)
			})
			if got := files(t, m.Folder()); !slices.Equal(got, c.want) {
				t.Errorf("the folder holds %q", got)
			}
			if kind(m, one.ID) != Done {
				t.Error("the other track went too")
			}
		})
	}
}

// moveCanceling moves the downloads of m to another drive, where files are
// copied, and has the track id keep its file as the nth of them starts. The
// next start then looks at the folder.
func moveCanceling(t *testing.T, m *Manager, id string, nth int) {
	t.Helper()
	was := rename
	defer func() { rename = was }()
	n := 0
	rename = func(string, string) error {
		if n++; n == nth {
			m.KeepAsIs(id)
		}
		return errors.New("another drive")
	}
	if _, err := m.Move(context.Background(), filepath.Join(t.TempDir(), "new"), true, nil); err != nil {
		t.Fatal(err)
	}
	if n < 2 {
		t.Errorf("%d files moved", n)
	}
	m.check()
}

// TestWentAlone tells a file that was deleted from one on a drive taken out,
// which a move may not pass over.
func TestWentAlone(t *testing.T) {
	dir := t.TempDir()
	here := filepath.Join(dir, "here.webm")
	if err := os.WriteFile(here, webmAudio, 0o644); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{here: false, filepath.Join(dir, "deleted.webm"): true, filepath.Join(dir, "out", "one.webm"): false} {
		if got := wentAlone(path); got != want {
			t.Errorf("%s went alone: %v", filepath.Base(path), got)
		}
	}
}

// TestAgainThenGone downloads a track whose file went missing in the quality it
// was to come again in.
func TestAgainThenGone(t *testing.T) {
	song := yt("aaaaaaaaaaa", "One")
	dir := t.TempDir()
	m := Open(dir, Options{Fetcher: &rated{}})
	m.Add([]media.Track{song}, normal)
	m.Start()
	until(t, "the download", func() bool { return kind(m, song.ID) == Done && len(m.Status().Jobs) == 0 })
	m.SetPaused(true)
	m.Again(best, song.ID)
	m.Close()
	if err := os.Remove(filepath.Join(dir, "audio", "aaaaaaaaaaa.webm")); err != nil {
		t.Fatal(err)
	}
	m = open(t, dir, Options{Fetcher: &rated{}})
	m.Start()
	until(t, "the check", func() bool { return kind(m, song.ID) == Waiting })
	m.SetPaused(false)
	until(t, "the file", func() bool { return kind(m, song.ID) == Done && len(m.Status().Jobs) == 0 })
	if got := foundIn(m, song.ID); got != best {
		t.Errorf("it came in %q", got)
	}
}

// TestAgainAsTheFilesAreLookedAt keeps the file that came again while the start,
// or an SD card that is back, had those there were looked at.
func TestAgainAsTheFilesAreLookedAt(t *testing.T) {
	song := yt("aaaaaaaaaaa", "One")
	dir := t.TempDir()
	m := open(t, dir, Options{Fetcher: &rated{}})
	m.Add([]media.Track{song}, normal)
	m.Start()
	until(t, "the download", func() bool { return kind(m, song.ID) == Done && len(m.Status().Jobs) == 0 })
	m.Again(best, song.ID)
	until(t, "High", func() bool { return foundIn(m, song.ID) == best && len(m.Status().Jobs) == 0 })
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.missing("aaaaaaaaaaa", "audio/aaaaaaaaaaa.webm"); m.idx.Files["aaaaaaaaaaa"] == nil {
		t.Error("the new file is forgotten")
	}
}

// TestAgainFailedThenGone downloads a track whose file went missing, though it
// had failed to come in another quality.
func TestAgainFailedThenGone(t *testing.T) {
	song := yt("aaaaaaaaaaa", "One")
	dir := t.TempDir()
	m := Open(dir, Options{Fetcher: &rated{fail: map[string]error{best: stream.ErrNoAudio}}})
	m.Add([]media.Track{song}, normal)
	m.Start()
	until(t, "the download", func() bool { return kind(m, song.ID) == Done })
	m.Again(best, song.ID)
	until(t, "the failure", func() bool { st, _ := m.Snapshot().Again(song.ID); return st.Kind == Failed })
	m.Close()
	if err := os.Remove(filepath.Join(dir, "audio", "aaaaaaaaaaa.webm")); err != nil {
		t.Fatal(err)
	}
	m = open(t, dir, Options{Fetcher: &rated{}})
	m.Start()
	until(t, "the file", func() bool { return slices.Equal(files(t, dir), []string{"aaaaaaaaaaa.webm"}) })
}
