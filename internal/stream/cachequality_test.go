package stream

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// keep commits data into c as the audio of key, found in the quality q.
func keep(t *testing.T, c *Cache, key, mime string, q Quality, data []byte) {
	t.Helper()
	cp := c.BeginIn(key, mime, int64(len(data)), q)
	if cp == nil {
		t.Fatalf("the cache refused %s in %q", key, q)
	}
	cp.Write(data)
	cp.Commit()
}

// namesIn lists the files of a folder.
func namesIn(t *testing.T, dir string) (names []string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestCutQuality(t *testing.T) {
	for stem, want := range map[string]keptAs{
		testID + ".normal":   {name: testID, quality: QualityNormal},
		testID + ".es.best":  {name: testID + ".es", quality: QualityBest},
		testID:               {name: testID},
		testID + ".es":       {name: testID + ".es"},
		testID + ".5.1":      {name: testID + ".5.1"},
		testID + ".aac":      {name: testID + ".aac"},
		testID + ".lossless": {name: testID + ".lossless"},
		"track.best":         {name: "track.best"}, // no video's
	} {
		if key, q := cutQuality(stem); key != want.name || q != want.quality {
			t.Errorf("%s reads as %q in %q", stem, key, q)
		}
	}
}

// TestCacheNamesTellTheQuality keeps the audio of a video by the same key in
// any quality, which its file's name tells: whoever asks for the track finds
// it, and it counts and goes as one, even while two copies are there.
func TestCacheNamesTellTheQuality(t *testing.T) {
	dir := t.TempDir()
	c := NewCache(dir, 1<<20)
	defer c.Close()
	keep(t, c, testID, `audio/webm; codecs="opus"`, QualityNormal, []byte("normal"))
	keep(t, c, testID+".es", "audio/mp4", QualityBest, []byte("spanish"))
	if got := namesIn(t, dir); !slices.Equal(got, []string{testID + ".es.best.m4a", testID + ".normal.webm"}) {
		t.Fatalf("the cache keeps %q", got)
	}
	if q := c.QualityOf(testID); !c.Has(testID) || q != QualityNormal {
		t.Errorf("the copy is of %q", q)
	}
	if key, ok := c.FindTrack(testID, "es"); !ok || key != testID+".es" {
		t.Errorf("the track in Spanish: %q, %v", key, ok)
	}

	// One of before, which something held open as the better one came.
	if err := os.WriteFile(filepath.Join(dir, testID+".saver.webm"), []byte("saver"), 0o644); err != nil {
		t.Fatal(err)
	}
	if path, _, ok := c.Find(testID); !ok || filepath.Base(path) != testID+".normal.webm" {
		t.Errorf("of two copies it finds %q", path)
	}
	if size, tracks := c.Usage(); size != int64(len("normal")+len("spanish")+len("saver")) || tracks != 2 {
		t.Errorf("two songs are told as %d, of %d bytes", tracks, size)
	}
	c.Remove(testID)
	if got := namesIn(t, dir); !slices.Equal(got, []string{testID + ".es.best.m4a"}) || c.Has(testID) {
		t.Errorf("with the song removed the cache keeps %q", got)
	}
}

// TestCacheReadsTheQualityOfOldCopies tells the quality of a file kept before
// names told it from its bitrate, and none of what isn't audio.
func TestCacheReadsTheQualityOfOldCopies(t *testing.T) {
	c := NewCache(t.TempDir(), 1<<30)
	defer c.Close()
	for _, file := range []struct{ path, mime string }{
		{"../../webm/testdata/stereo-cues-front.webm", "audio/webm"},
		{"../../mp4/testdata/faststart.m4a", "audio/mp4"},
	} {
		data, err := os.ReadFile(file.path)
		if err != nil {
			t.Fatal(err)
		}
		length := lengthOf(bytes.NewReader(data), file.mime)
		if length <= 0 {
			t.Fatalf("%s tells no length", file.path)
		}
		for kbit, want := range map[int]Quality{50: QualitySaver, 130: QualityNormal, 256: QualityBest} {
			// The bytes a file of that bitrate has, past those it's read by.
			size := int(length.Seconds() * float64(kbit) * 1000 / 8)
			if size < len(data) {
				if kbit > 50 {
					t.Fatalf("%s has %d bytes, over %d kbit/s", file.path, len(data), kbit)
				}
				continue
			}
			if !c.Put(testID, file.mime, append(slices.Clone(data), make([]byte, size-len(data))...)) {
				t.Fatal("the cache took no file")
			}
			if got := c.QualityOf(testID); got != want {
				t.Errorf("%s at %d kbit/s is of %q", file.path, kbit, got)
			}
			c.Remove(testID)
		}
	}
	c.Put(testID, "audio/webm", []byte("no audio"))
	if got := c.QualityOf(testID); got != "" || c.Gains(testID, QualityBest, "audio/webm") {
		t.Errorf("what isn't audio is of %q", got)
	}
}

// TestCacheKeepsTheBetterCopy has a better copy take the place of a lower one,
// and never the other way.
func TestCacheKeepsTheBetterCopy(t *testing.T) {
	dir := t.TempDir()
	c := NewCache(dir, 1<<20)
	defer c.Close()
	for _, step := range []struct {
		q     Quality
		gains bool
		keeps string
	}{
		{QualitySaver, true, testID + ".saver.webm"},
		{QualityBest, true, testID + ".best.webm"},
		{QualityBest, false, testID + ".best.webm"},
		{QualityNormal, false, testID + ".best.webm"},
		{QualitySaver, false, testID + ".best.webm"},
	} {
		if got := c.Gains(testID, step.q, "audio/webm"); got != step.gains {
			t.Errorf("audio in %q is worth keeping: %v", step.q, got)
		}
		keep(t, c, testID, "audio/webm", step.q, []byte(step.q))
		if got := namesIn(t, dir); !slices.Equal(got, []string{step.keeps}) {
			t.Fatalf("after audio in %q the cache keeps %q", step.q, got)
		}
	}
	// Audio that downloads own, in a folder the two share, stays theirs.
	c.SetProtected(func(_, name string) bool { return name == testID+".webm" })
	c.Remove(testID)
	keep(t, c, testID, "audio/webm", QualityBest, []byte("best"))
	if got := namesIn(t, dir); len(got) != 0 {
		t.Errorf("beside a download the cache keeps %q", got)
	}
}

// raised is a proxy whose yt-dlp finds another file of a video at data saver,
// at Normal and as the user's account, over a cache that may hold one.
type raised struct {
	*Proxy
	files map[Quality][]byte
	// down has YouTube refuse the audio, and metered a better one wait. runs
	// counts yt-dlp's.
	down, metered atomic.Bool
	runs          atomic.Int32
	// silent is how many requests of the audio YouTube leaves unanswered, and
	// asked counts them all. halfway has it wait as long once half of the audio
	// was sent, before before any is, and later is how long after a search it
	// serves what that found.
	silent, asked   atomic.Int32
	silenced        func() // runs as a request is left so, if set
	halfway, before time.Duration
	later           time.Duration
}

func raisedTo(t *testing.T, q Quality) *raised {
	t.Helper()
	p := &raised{files: map[Quality][]byte{
		QualitySaver:  bytes.Repeat([]byte("s"), 4000),
		QualityNormal: bytes.Repeat([]byte("n"), 5000),
		QualityBest:   bytes.Repeat([]byte("B"), 6000),
	}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p.down.Load() {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if p.asked.Add(1); p.silent.Add(-1) >= 0 {
			if p.silenced != nil {
				p.silenced()
			}
			<-r.Context().Done()
			return
		}
		data := p.files[Quality(strings.TrimPrefix(r.URL.Path, "/"))]
		time.Sleep(p.before)
		if p.halfway > 0 {
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			w.Write(data[:len(data)/2])
			w.(http.Flusher).Flush()
			time.Sleep(p.halfway)
			w.Write(data[len(data)/2:])
			return
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(srv.Close)
	r := NewResolver(nil, "")
	r.SetQuality(q)
	r.Session = func() []*http.Cookie {
		return []*http.Cookie{{Name: "LOGIN_INFO", Value: "made-up-login"}, {Name: "SAPISID", Value: "made-up-sapisid"}}
	}
	r.Run = func(_ context.Context, args ...string) ([]byte, error) {
		p.runs.Add(1)
		file := QualityNormal
		switch {
		case r.Quality() == QualitySaver:
			file = QualitySaver
		case slices.Contains(args, "--cookies"):
			file = QualityBest
		}
		return fmt.Appendf(nil, `{"url": "%s/%s?expire=%d", "ext": "webm", "acodec": "opus", "filesize": %d, "available_at": %d}`,
			srv.URL, file, time.Now().Add(6*time.Hour).Unix(), len(p.files[file]), time.Now().Add(p.later).Unix()), nil
	}
	p.Proxy = NewProxy(r)
	p.Cache = NewCache(t.TempDir(), 1<<20)
	t.Cleanup(p.Cache.Close)
	p.Upgrades = func() bool { return !p.metered.Load() }
	return p
}

// holds has the cache hold the video's audio in the quality q.
func (p *raised) holds(t *testing.T, q Quality) {
	t.Helper()
	keep(t, p.Cache, testID, "audio/webm", q, p.files[q])
}

// resolves finds the video's stream, as a track that is to play does.
func (p *raised) resolves(t *testing.T) {
	t.Helper()
	if _, err := p.Resolver.Resolve(context.Background(), testID); err != nil {
		t.Fatal(err)
	}
}

// plays tells the quality of the audio the proxy gives of the video.
func (p *raised) plays(t *testing.T) Quality {
	t.Helper()
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, Path(testID), nil))
	for q, file := range p.files {
		if rec.Code == http.StatusOK && bytes.Equal(rec.Body.Bytes(), file) {
			return q
		}
	}
	t.Fatalf("the proxy answers %d, with %d bytes", rec.Code, rec.Body.Len())
	return ""
}

// TestProxyPlaysTheBetterStream plays a song the cache holds at a lower
// quality in the one now asked for, as chosen, once its stream is found, and
// keeps that in the copy's place (#1606).
func TestProxyPlaysTheBetterStream(t *testing.T) {
	for _, tt := range []struct {
		name       string
		asks, held Quality
		asAccount  bool
		// notFound leaves the stream to be found, and theCopy chooses that.
		notFound, theCopy, metered, unset bool
		want                              Quality
	}{
		{name: "raised to Normal", asks: QualityNormal, held: QualitySaver, want: QualityNormal},
		{name: "raised to High, signed out", asks: QualityBest, held: QualitySaver, want: QualityNormal},
		{name: "raised to High, as the account", asks: QualityBest, held: QualitySaver, asAccount: true, want: QualityBest},
		{name: "Normal, as the account since", asks: QualityBest, held: QualityNormal, asAccount: true, want: QualityBest},
		{name: "Normal, signed out, is as good as it gets", asks: QualityBest, held: QualityNormal, want: QualityNormal},
		{name: "no stream found yet", asks: QualityNormal, held: QualitySaver, notFound: true, want: QualitySaver},
		{name: "the copy chosen", asks: QualityNormal, held: QualitySaver, theCopy: true, want: QualitySaver},
		{name: "over a metered connection", asks: QualityNormal, held: QualitySaver, metered: true, want: QualitySaver},
		{name: "a proxy that upgrades nothing", asks: QualityNormal, held: QualitySaver, unset: true, want: QualitySaver},
		{name: "lowered to data saver", asks: QualitySaver, held: QualityNormal, want: QualityNormal},
		{name: "lowered to Normal", asks: QualityNormal, held: QualityBest, asAccount: true, want: QualityBest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := raisedTo(t, tt.asks)
			p.Resolver.SetAsAccount(tt.asAccount)
			p.holds(t, tt.held)
			p.metered.Store(tt.metered)
			if tt.unset {
				p.Upgrades = nil
			}
			if !tt.notFound {
				p.resolves(t)
			}
			p.PlayBetter(testID, true)
			if tt.theCopy {
				p.PlayBetter(testID, false)
			}
			if _, copied := p.Copy(testID); copied != (tt.want == tt.held) {
				t.Errorf("it plays from the cache's copy: %v", copied)
			}
			if got := p.plays(t); got != tt.want {
				t.Errorf("it plays in %q", got)
			}
			if got := namesIn(t, p.Cache.Folder()); !slices.Equal(got, []string{testID + "." + string(tt.want) + ".webm"}) {
				t.Errorf("the cache then keeps %q", got)
			}
			// What it plays from then on is the copy.
			if got := p.plays(t); got != tt.want {
				t.Errorf("it plays in %q the next time", got)
			}
		})
	}
}

// TestProxyFallsBackToTheCopy plays the lower copy when YouTube refuses the
// better audio, without another search.
func TestProxyFallsBackToTheCopy(t *testing.T) {
	p := raisedTo(t, QualityNormal)
	p.holds(t, QualitySaver)
	p.resolves(t)
	p.PlayBetter(testID, true)
	p.down.Store(true)
	if got := p.plays(t); got != QualitySaver {
		t.Errorf("it plays in %q", got)
	}
	if runs := p.runs.Load(); runs != 1 {
		t.Errorf("yt-dlp ran %d times", runs)
	}
	if q := p.Cache.QualityOf(testID); q != QualitySaver {
		t.Errorf("the cache then holds %q", q)
	}
}

// soonCopied has the copy play after d without a word from YouTube.
func soonCopied(t *testing.T, d time.Duration) {
	was := copyAfter
	copyAfter = d
	t.Cleanup(func() { copyAfter = was })
}

// TestSilentYouTubeLeavesTheCopy plays the lower copy when YouTube doesn't
// start to send the better audio, and as any song does when that copy went
// meanwhile. Audio that started comes in its own time.
func TestSilentYouTubeLeavesTheCopy(t *testing.T) {
	for _, tt := range []struct {
		name string
		// after is copyAfter, long where YouTube is to answer in time.
		after time.Duration
		turn  func(*raised)
		want  Quality
	}{
		{"silent", 100 * time.Millisecond, func(p *raised) { p.silent.Store(1000) }, QualitySaver},
		{"the copy gone meanwhile", 2 * time.Second, func(p *raised) {
			p.silent.Store(1)
			p.silenced = func() { p.Cache.Clear() }
		}, QualityNormal},
		{"slow", 2 * time.Second, func(p *raised) { p.halfway = 5 * copyAfter / 4 }, QualityNormal},
	} {
		t.Run(tt.name, func(t *testing.T) {
			soonCopied(t, tt.after)
			p := raisedTo(t, QualityNormal)
			p.holds(t, QualitySaver)
			p.resolves(t)
			p.PlayBetter(testID, true)
			tt.turn(p)
			if got := p.plays(t); got != tt.want {
				t.Errorf("it plays in %q", got)
			}
			if q, runs := p.Cache.QualityOf(testID), p.runs.Load(); q != tt.want || runs != 1 {
				t.Errorf("the cache then holds %q, and yt-dlp ran %d times", q, runs)
			}
			if err := p.Fault(testID); err != nil {
				t.Errorf("it's told to fail: %v", err)
			}
		})
	}
}

// TestSlowStartWithoutACopy waits for YouTube where no copy could play instead:
// of a song the cache holds no more, and in what follows of one that started
// with the better audio.
func TestSlowStartWithoutACopy(t *testing.T) {
	for _, started := range []bool{false, true} {
		t.Run(fmt.Sprintf("started %v", started), func(t *testing.T) {
			p := raisedTo(t, QualityNormal)
			p.holds(t, QualitySaver)
			p.resolves(t)
			p.PlayBetter(testID, true)
			h := NewHeld()
			part := func(from int) {
				t.Helper()
				p.asked.Store(0)
				rec, req := httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, Path(testID), nil)
				req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, from+999))
				p.ServeHTTP(h.Writer(rec), req)
				if got := rec.Body.Bytes(); rec.Code != http.StatusPartialContent || !bytes.Equal(got, p.files[QualityNormal][from:from+1000]) {
					t.Errorf("the part from %d answers %d, with %d bytes", from, rec.Code, len(got))
				}
				if asked := p.asked.Load(); asked != 1 {
					t.Errorf("YouTube was asked %d times for the part from %d", asked, from)
				}
			}
			if started {
				part(0)
			} else {
				p.Cache.Clear()
			}
			soonCopied(t, 50*time.Millisecond)
			p.before = 4 * copyAfter
			part(2000)
		})
	}
}

// TestCopyChosenSince has a song readied with its better stream, which YouTube
// doesn't serve yet, start from the copy at once when that is chosen since, as
// it's asked to play now.
func TestCopyChosenSince(t *testing.T) {
	p := raisedTo(t, QualityNormal)
	p.holds(t, QualitySaver)
	p.later = time.Hour
	p.resolves(t)
	p.PlayBetter(testID, true)
	if _, copied := p.Copy(testID); copied {
		t.Error("it isn't to play from the better stream")
	}
	// Meanwhile it's readied once more, which changes nothing, then asked for.
	var asked atomic.Bool
	time.AfterFunc(50*time.Millisecond, func() { p.PlayBetter(testID, true) })
	time.AfterFunc(150*time.Millisecond, func() { asked.Store(true); p.PlayBetter(testID, false) })
	song, err := p.Open(context.Background(), testID, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	defer song.Close()
	if !asked.Load() {
		t.Error("it started before it was asked for")
	}
	if data, err := io.ReadAll(song); err != nil || !bytes.Equal(data, p.files[QualitySaver]) {
		t.Errorf("it plays %d bytes: %v", len(data), err)
	}
	if p.asked.Load() != 0 {
		t.Error("YouTube was asked for the better audio")
	}
}

// TestCopyStaysWhereItPlaysMeanwhile leaves the copy in its place once better
// audio may take it no more, as with casting begun while that played.
func TestCopyStaysWhereItPlaysMeanwhile(t *testing.T) {
	p := raisedTo(t, QualityNormal)
	p.holds(t, QualitySaver)
	p.resolves(t)
	p.PlayBetter(testID, true)
	var asked atomic.Int32
	p.Upgrades = func() bool { return asked.Add(1) == 1 }
	song, err := p.Open(context.Background(), testID, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	defer song.Close()
	if data, err := io.ReadAll(song); err != nil || !bytes.Equal(data, p.files[QualityNormal]) {
		t.Errorf("it plays %d bytes: %v", len(data), err)
	}
	if path, copied := p.Copy(testID); copied {
		t.Errorf("as it plays it's told as %s", path)
	}
	// The song is read before the proxy is done with it.
	song.Close()
	var got []string
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if got = namesIn(t, p.Cache.Folder()); asked.Load() > 1 && len(got) == 1 || time.Now().After(deadline) {
			break
		}
	}
	if !slices.Equal(got, []string{testID + ".saver.webm"}) {
		t.Errorf("the cache then keeps %q", got)
	}
}

// TestBetterStreamOfAnotherTrack doesn't take the place of a copy in another
// audio track, as when a search finds a video's original alone.
func TestBetterStreamOfAnotherTrack(t *testing.T) {
	p := raisedTo(t, QualityNormal)
	keep(t, p.Cache, testID+".es", "audio/webm", QualitySaver, p.files[QualitySaver])
	for track, want := range map[string]bool{"es": true, "": false, "fr": false} {
		if got := p.Beats(testID+".es", Stream{Track: track, Quality: QualityNormal}); got != want {
			t.Errorf("a stream of the track %q takes its place: %v", track, got)
		}
	}
}

// TestSongGoesOnInItsCopy has a song that started from the cache's copy go on
// in it, as the better stream is found: in the parts a cast device asks for,
// and in what the engine reads.
func TestSongGoesOnInItsCopy(t *testing.T) {
	q := twoQualities(t)
	q.Cache = NewCache(t.TempDir(), 1<<30)
	t.Cleanup(q.Cache.Close)
	q.Upgrades = func() bool { return true }
	keep(t, q.Cache, testID, "audio/webm", QualitySaver, q.saver)

	h, s := NewHeld(), q.openIt(t)
	first := make([]byte, 1000)
	if _, err := io.ReadFull(s, first); err != nil || !bytes.Equal(first, q.saver[:1000]) {
		t.Fatalf("the engine starts with another file than the copy: %v", err)
	}
	part := func(h *Held, from int) []byte {
		data, err := io.ReadAll(q.part(t, h, from).Body)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if !bytes.Equal(part(h, 0), q.saver[:1000]) {
		t.Fatal("the device starts with another file than the copy")
	}
	if _, err := q.Resolver.Resolve(context.Background(), testID); err != nil {
		t.Fatal(err)
	}
	q.PlayBetter(testID, true)
	if _, copied := q.Copy(testID); !copied {
		t.Error("what the engine plays isn't told as the copy")
	}
	if !bytes.Equal(part(h, farAhead), q.saver[farAhead:farAhead+1000]) {
		t.Error("the device goes on in another file than the copy")
	}
	if got, err := readFar(t, s); err != nil || !bytes.Equal(got, q.saver[farAhead:farAhead+1000]) {
		t.Errorf("the engine goes on in another file than the copy: %v", err)
	}
	// Another play of it takes the better one.
	if !bytes.Equal(part(NewHeld(), 0), q.best[:1000]) {
		t.Error("the next play isn't the better one")
	}
}

// TestWantsBest tells that a video is to play in better audio than everyone's
// where the account may ask for it, though YouTube refused it that one.
func TestWantsBest(t *testing.T) {
	r := accountResolver(t, &accountYTDLP{})
	want := func(what string, best bool) {
		t.Helper()
		if r.WantsBest(songID) != best {
			t.Errorf("%s: %v", what, !best)
		}
	}
	r.SetQuality(QualityNormal)
	want("at Normal", false)
	r.SetQuality(QualityBest)
	want("at High", true)
	r.mark(songID)
	want("at High, refused before", true)
	r.SetAsAccount(false)
	want("at High, never asked as the account", false)
	r.SetAsAccount(true)
	r.Session = nil
	want("at High, signed out", false)
}
