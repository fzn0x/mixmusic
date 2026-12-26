package stream

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestAACPicks picks, with AAC asked for, AAC-LC before Opus in Normal and
// High, of the audio track that comes first whatever its codec, and Opus where
// a video has no AAC, at data saver, and as before in FormatAuto (#1622).
func TestAACPicks(t *testing.T) {
	opus := []ytdlpFormat{{"249", "opus", 55, 2}, {"251", "opus", 138, 2}}
	aac := []ytdlpFormat{{"139", "mp4a.40.5", 49, 2}, {"140-drc", "mp4a.40.2", 130, 2}, {"140", "mp4a.40.2", 129, 2}}
	premium := []ytdlpFormat{{"774", "opus", 262, 2}, {"141", "mp4a.40.2", 256, 2}}
	for _, c := range []struct {
		name                string
		formats             []ytdlpFormat
		normal, best, saver string
	}{
		{"everyone's", slices.Concat(opus, aac), "140", "140", "249"},
		{"Premium's too", slices.Concat(opus, aac, premium), "140", "141", "249"},
		{"Opus alone", opus, "251", "251", "249"},
		{"live", []ytdlpFormat{{"233", "", 0, 0}, {"234", "", 0, 0}}, "234", "234", "233"},
	} {
		for q, want := range map[Quality]string{QualityNormal: c.normal, QualityBest: c.best, QualitySaver: c.saver} {
			if got := selectFormat(t, formatsFor(q, FormatAAC, ""), c.formats); got != want {
				t.Errorf("%s: %s is %s, want %s", c.name, q, got, want)
			}
		}
	}
	tracks := []ytFormat{
		{FormatID: "140-0", ACodec: "mp4a.40.2", ABR: 129, AudioChannels: 2, Language: "es", LanguagePreference: -1},
		{FormatID: "251-0", ACodec: "opus", ABR: 130, AudioChannels: 2, Language: "es", LanguagePreference: -1},
		{FormatID: "251-1", ACodec: "opus", ABR: 130, AudioChannels: 2, Language: "en", LanguagePreference: 10},
	}
	both := append(slices.Clone(tracks), ytFormat{FormatID: "140-1", ACodec: "mp4a.40.2", ABR: 129, AudioChannels: 2, Language: "en", LanguagePreference: 10})
	for _, c := range []struct {
		formats   []ytFormat
		want      string // the track asked for
		aac, auto string
	}{
		{tracks, "", "251-1", "251-1"},
		{tracks, "es", "140-0", "251-0"},
		{both, "", "140-1", "251-1"},
		{both, "fr", "140-1", "251-1"}, // it has none: the original
	} {
		for f, want := range map[Format]string{FormatAAC: c.aac, FormatAuto: c.auto} {
			if got := selectYTDLP(t, formatsFor(QualityNormal, f, c.want), c.formats); got != want {
				t.Errorf("track %q in %q: %s, want %s", c.want, f, got, want)
			}
		}
	}
	for q := range picks {
		if formatsFor(q, FormatAuto, "") != formats[q] || !strings.HasPrefix(formats[q], picks[q]+"[acodec=opus]") {
			t.Errorf("%s in no format asked for is %s", q, formats[q])
		}
	}
}

// TestPickAudioInAAC picks the AAC-LC the direct route can play, of YouTube's
// answer, and what FormatAuto does where there is none, or at data saver.
func TestPickAudioInAAC(t *testing.T) {
	aac := playerFormat{Itag: 140, MimeType: `audio/mp4; codecs="mp4a.40.2"`, URL: "https://media/a?itag=140", Bitrate: 130000}
	heAAC := playerFormat{Itag: 139, MimeType: `audio/mp4; codecs="mp4a.40.5"`, URL: "https://media/a?itag=139", Bitrate: 50000}
	opus := playerFormat{Itag: 251, MimeType: `audio/webm; codecs="opus"`, URL: "https://media/a?itag=251", Bitrate: 150000}
	ciphered := playerFormat{Itag: 140, MimeType: `audio/mp4; codecs="mp4a.40.2"`, SignatureCipher: "s=AAAA&sp=sig&url=x"}
	for _, c := range []struct {
		name    string
		formats []playerFormat
		q       Quality
		want    int
	}{
		{"both", []playerFormat{heAAC, opus, aac}, QualityNormal, 140},
		{"both, High", []playerFormat{heAAC, opus, aac}, QualityBest, 140},
		{"both, data saver", []playerFormat{heAAC, opus, aac}, QualitySaver, 251},
		{"no AAC-LC", []playerFormat{heAAC, opus}, QualityNormal, 251},
		{"AAC that needs yt-dlp", []playerFormat{opus, ciphered}, QualityNormal, 251},
	} {
		if got, err := pickAudio(c.formats, c.q, FormatAAC, 0, ""); err != nil || got.Itag != c.want {
			t.Errorf("%s: %d, %v; want %d", c.name, got.Itag, err, c.want)
		}
	}
}

// selectorOf is the format selector yt-dlp ran with.
func selectorOf(args []string) string {
	if i := slices.Index(args, "-f"); i >= 0 && i+1 < len(args) {
		return args[i+1]
	}
	return ""
}

// TestEveryWayTakesTheFormat finds the streams in AAC once it is asked for,
// whichever way finds them: yt-dlp as the account and signed out, for a track
// to start with, for a download in another quality, and YouTube's player API.
// What was found before is found again.
func TestEveryWayTakesTheFormat(t *testing.T) {
	answer := func(context.Context) ([]byte, error) {
		return codecAnswer("webm", "opus", time.Now().Add(6*time.Hour).Unix()), nil
	}
	y := &accountYTDLP{asAccount: answer, signedOut: answer}
	r := accountResolver(t, y)
	ran := func() (selectors []string) {
		y.mu.Lock()
		defer y.mu.Unlock()
		for _, args := range y.calls {
			selectors = append(selectors, selectorOf(args))
		}
		y.calls = nil
		return selectors
	}
	resolve := func() {
		t.Helper()
		if _, err := r.Resolve(context.Background(), testID); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []Format{FormatAuto, FormatAAC, "flac"} {
		finds := FormatAuto // and for one it doesn't know
		if f == FormatAAC {
			finds = FormatAAC
		}
		r.SetFormat(f)
		if got := r.Format(); got != finds {
			t.Errorf("asked for %q, it finds %q", f, got)
		}
		resolve()
		resolve()
		if got := ran(); !slices.Equal(got, []string{formatsFor(QualityBest, finds, "")}) {
			t.Errorf("%q as the account: yt-dlp ran with %q", f, got)
		}
		r.SetFormat(f)
		if resolve(); len(ran()) != 0 {
			t.Errorf("%q asked for again finds the stream again", f)
		}
	}
	// The stream a track started with signed out is found again too.
	for _, f := range []Format{FormatAuto, FormatAAC} {
		r.SetFormat(f)
		if _, err := r.ResolveSignedOut(context.Background(), testID); err != nil {
			t.Fatal(err)
		}
		if got := ran(); !slices.Equal(got, []string{formatsFor(QualityBest, f, "")}) {
			t.Errorf("%q at the start: yt-dlp ran with %q", f, got)
		}
	}
	r.SetAsAccount(false)
	resolve()
	if got := ran(); !slices.Equal(got, []string{formatsFor(QualityBest, FormatAAC, "")}) {
		t.Errorf("signed out: yt-dlp ran with %q", got)
	}
	// yt-dlp's full run, once its quick one failed.
	var runs atomic.Int32
	y.signedOut = func(ctx context.Context) ([]byte, error) {
		if runs.Add(1) == 1 {
			return nil, errors.New("yt-dlp: exit status 1")
		}
		return answer(ctx)
	}
	r.Forget(testID)
	resolve()
	if got := ran(); len(got) != 2 || got[1] != formatsFor(QualityBest, FormatAAC, "") {
		t.Errorf("signed out, in full: yt-dlp ran with %q", got)
	}
	y.signedOut = answer
	for q, f := range map[Quality]Format{QualityNormal: FormatAAC, QualitySaver: FormatAuto} {
		if _, err := r.resolveIn(InQuality(context.Background(), q), testID); err != nil {
			t.Fatal(err)
		}
		if got := ran(); len(got) != 1 || got[0] != formatsFor(q, f, "") {
			t.Errorf("a download in %q: yt-dlp ran with %q", q, got)
		}
	}

	tube := newFakeTube(t)
	tube.answers(func(playerRequest) []byte { return tube.recorded("") })
	r = NewResolver(nil, "")
	r.Direct = tube.direct()
	for f, codec := range map[Format]string{FormatAAC: "mp4a.40.2", FormatAuto: "opus"} {
		r.SetFormat(f)
		if s, err := r.Resolve(context.Background(), songID); err != nil || s.Codec != codec {
			t.Errorf("%q from YouTube's player API: %s, %v", f, s.Codec, err)
		}
	}
}

// TestCachePutsAACFirst has a copy in AAC take the place of one in Opus of any
// quality while AAC is asked for, and never the other way. In FormatAuto their
// qualities alone count.
func TestCachePutsAACFirst(t *testing.T) {
	dir := t.TempDir()
	c := NewCache(dir, 1<<20)
	defer c.Close()
	for _, step := range []struct {
		f     Format
		q     Quality
		mime  string
		gains bool
		keeps string
	}{
		{FormatAuto, QualityNormal, "audio/webm", true, ".normal.webm"},
		{FormatAuto, QualityNormal, "audio/mp4", false, ""},
		{FormatAAC, QualityBest, "audio/webm; codecs=opus", true, ".best.webm"},
		{FormatAAC, QualityNormal, "audio/mp4; codecs=mp4a.40.2", true, ".normal.m4a"},
		{FormatAAC, QualityBest, "audio/webm", false, ".normal.m4a"},
		{FormatAAC, QualityBest, "audio/mp4", true, ".best.m4a"},
		{FormatAAC, QualityNormal, "audio/mp4", false, ".best.m4a"},
		{FormatAuto, QualityBest, "audio/webm", false, ""},
		{FormatAuto, QualityNormal, "audio/webm", false, ".best.m4a"},
	} {
		c.SetFormat(step.f)
		if got := c.Gains(testID, step.q, step.mime); got != step.gains {
			t.Errorf("%s in %q is worth keeping in %q: %v", step.mime, step.q, step.f, got)
		}
		if step.keeps == "" {
			continue // as good as the copy, it isn't fetched
		}
		keep(t, c, testID, step.mime, step.q, []byte(step.q))
		if got := namesIn(t, dir); !slices.Equal(got, []string{testID + step.keeps}) {
			t.Fatalf("after %s in %q the cache keeps %q", step.mime, step.q, got)
		}
	}
	// Nor does one of an unknown quality go for another in AAC.
	c.SetFormat(FormatAAC)
	c.Remove(testID)
	if c.Put(testID, "audio/mp4", []byte("no audio")); !c.Has(testID) || c.Gains(testID, QualityBest, "audio/mp4") {
		t.Error("a copy of an unknown quality gives way")
	}
}

// TestCacheFindsAACFirst plays the copy in AAC, once that is asked for, while
// one in Opus couldn't go, as when Windows has it open.
func TestCacheFindsAACFirst(t *testing.T) {
	for _, names := range [][2]string{{".normal.webm", ".normal.m4a"}, {".best.webm", ".normal.m4a"}, {".webm", ".m4a"}, {".normal.webm", ".saver.m4a"}} {
		dir := t.TempDir()
		c := NewCache(dir, 1<<20)
		defer c.Close()
		for _, n := range names {
			if err := os.WriteFile(filepath.Join(dir, testID+n), []byte("audio"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		c.SetFormat(FormatAAC)
		if path, mime, ok := c.Find(testID); !ok || mime != "audio/mp4" || filepath.Base(path) != testID+names[1] {
			t.Errorf("of %q, in AAC, it finds %q, of %q", names, path, mime)
		}
	}
	// In Automatic, the better copy plays, whatever it is in.
	dir := t.TempDir()
	c := NewCache(dir, 1<<20)
	defer c.Close()
	for _, n := range []string{".best.webm", ".normal.m4a"} {
		if err := os.WriteFile(filepath.Join(dir, testID+n), []byte("audio"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if path, _, _ := c.Find(testID); filepath.Base(path) != testID+".best.webm" {
		t.Errorf("in Automatic it finds %q", path)
	}
}

// inAAC has YouTube give the video in AAC too, to who asks for that first.
func inAAC(t *testing.T, p *raised) {
	t.Helper()
	p.files["aac"] = bytes.Repeat([]byte("a"), 5500)
	opus := p.Resolver.Run
	p.Resolver.Run = func(ctx context.Context, args ...string) ([]byte, error) {
		out, err := opus(ctx, args...)
		if s := selectorOf(args); strings.Index(s, "mp4a.40.2") < strings.Index(s, "opus") {
			out = []byte(strings.NewReplacer("/normal?", "/aac?", `"webm"`, `"m4a"`, `"opus"`, `"mp4a.40.2"`, `"filesize": 5000`, `"filesize": 5500`).Replace(string(out)))
		}
		return out, err
	}
}

// TestProxyPlaysAACOverAnOpusCopy plays a song the cache holds in Opus in AAC
// once that is asked for, whose file takes the copy's place, and goes on with
// the copy at data saver and of a song YouTube has no AAC of, which it looks for
// once.
func TestProxyPlaysAACOverAnOpusCopy(t *testing.T) {
	for _, tt := range []struct {
		name      string
		q         Quality
		aac       bool // YouTube has the song in AAC
		low, once bool // the copy is low, before and after a search
		want      Quality
		keeps     string
	}{
		{"in AAC", QualityNormal, true, true, true, "aac", ".normal.m4a"},
		{"no AAC", QualityNormal, false, true, false, QualityNormal, ".normal.webm"},
		{"data saver", QualitySaver, true, false, false, QualityNormal, ".normal.webm"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := raisedTo(t, tt.q)
			if tt.aac {
				inAAC(t, p)
			}
			p.holds(t, QualityNormal)
			if p.Low(testID) {
				t.Error("in no format asked for, the copy is low")
			}
			p.SetFormat(FormatAAC)
			if low := p.Low(testID); low != tt.low {
				t.Errorf("the copy is low: %v", low)
			}
			if gains := p.GainsAtOnce(testID); !gains {
				t.Error("what YouTube gives at once isn't worth the wait")
			}
			p.resolves(t)
			if low := p.Low(testID); low != tt.once {
				t.Errorf("with its stream found, the copy is low: %v", low)
			}
			p.PlayBetter(testID, true)
			if got := p.plays(t); got != tt.want {
				t.Errorf("it plays %q", got)
			}
			if got := namesIn(t, p.Cache.Folder()); !slices.Equal(got, []string{testID + tt.keeps}) {
				t.Errorf("the cache then keeps %q", got)
			}
			// The next time, and in FormatAuto again, the copy plays.
			for _, f := range []Format{FormatAAC, FormatAuto} {
				p.SetFormat(f)
				if tt.aac && p.Low(testID) {
					t.Errorf("in %q the copy it kept is low", f)
				}
				if got := p.plays(t); got != tt.want {
					t.Errorf("in %q it plays %q the next time", f, got)
				}
			}
			if runs := p.runs.Load(); runs != 1 {
				t.Errorf("yt-dlp ran %d times", runs)
			}
		})
	}
}

// TestAACLeavesAnUnknownCopy plays on a copy whose quality nothing tells, which
// no stream takes the place of, without a search for its AAC at each play.
func TestAACLeavesAnUnknownCopy(t *testing.T) {
	p := raisedTo(t, QualityNormal)
	inAAC(t, p)
	p.SetFormat(FormatAAC)
	if !p.Cache.Put(testID, "audio/webm", []byte("no audio")) || p.Low(testID) {
		t.Error("a copy of an unknown quality is low")
	}
}

// TestStreamInAACIsNotTheCopy tells a song that plays in AAC from the stream
// from the cache's copy in Opus beside it, once Automatic is chosen as it
// plays too.
func TestStreamInAACIsNotTheCopy(t *testing.T) {
	p := raisedTo(t, QualityNormal)
	inAAC(t, p)
	p.holds(t, QualityNormal)
	p.SetFormat(FormatAAC)
	p.resolves(t)
	p.PlayBetter(testID, true)
	// Half of the audio comes, so that the copy stays.
	p.halfway = 500 * time.Millisecond
	song, err := p.Open(context.Background(), testID, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	defer song.Close()
	first := make([]byte, 1)
	if _, err := io.ReadFull(song, first); err != nil || first[0] != 'a' {
		t.Fatalf("it plays %q: %v", first, err)
	}
	for _, f := range []Format{FormatAAC, FormatAuto} {
		p.SetFormat(f)
		if path, copied := p.Copy(testID); copied {
			t.Errorf("in %q it's told to play from %s", f, path)
		}
	}
}
