package stream

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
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
	for want, ids := range map[string][2]string{"": {"251-1", "251-1"}, "es": {"140-0", "251-0"}} {
		for i, f := range []Format{FormatAAC, FormatAuto} {
			if got := selectYTDLP(t, formatsFor(QualityNormal, f, want), tracks); got != ids[i] {
				t.Errorf("track %q in %q: %s, want %s", want, f, got, ids[i])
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
		r.SetFormat(f)
		want := formatsFor(QualityBest, r.Format(), "")
		if known := f == FormatAAC; (r.Format() == FormatAAC) != known {
			t.Errorf("asked for %q, it finds %q", f, r.Format())
		}
		resolve()
		resolve()
		if got := ran(); !slices.Equal(got, []string{want}) {
			t.Errorf("%q as the account: yt-dlp ran with %q", f, got)
		}
		r.SetFormat(f)
		if resolve(); len(ran()) != 0 {
			t.Errorf("%q asked for again finds the stream again", f)
		}
	}
	r.SetFormat(FormatAAC)
	r.SetAsAccount(false)
	for name, find := range map[string]func() error{
		"signed out": func() error { _, err := r.Resolve(context.Background(), testID); return err },
		"at the start": func() error {
			r.SetAsAccount(true)
			_, err := r.ResolveSignedOut(context.Background(), testID)
			return err
		},
	} {
		r.Forget(testID)
		if err := find(); err != nil {
			t.Fatal(err)
		}
		if got := ran(); len(got) != 1 || got[0] != formatsFor(QualityBest, FormatAAC, "") {
			t.Errorf("%s: yt-dlp ran with %q", name, got)
		}
	}
	r.SetAsAccount(false)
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
