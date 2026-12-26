package stream

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// dubbedID is the video of testdata/visionos-player-dubbed.json and
// ytdlp-dubbed.json, dubbed in 23 languages: the player API's answer
// holds three of its tracks, the original English (US), Spanish and
// Hindi.
const dubbedID = "0e3GPea1Tyg"

func TestAudioKeys(t *testing.T) {
	if k := AudioKey(dubbedID, ""); k != dubbedID {
		t.Errorf("the original's key is %q", k)
	}
	k := AudioKey(dubbedID, "es-US")
	if id, track := SplitKey(k); k != dubbedID+".es-US" || id != dubbedID || track != "es-US" {
		t.Errorf("%q splits into %q and %q", k, id, track)
	}
	for key, valid := range map[string]bool{
		dubbedID: true, dubbedID + ".es": true, dubbedID + ".zh-Hans": true, dubbedID + ".en-US-desc": true,
		dubbedID + ".": false, dubbedID + ".5.1": false, dubbedID + ".e": false, dubbedID + ".es/../x": false,
		"short.es": false, "": false,
	} {
		if ValidKey(key) != valid {
			t.Errorf("ValidKey(%q) = %v", key, !valid)
		}
	}
}

func TestTrackMatch(t *testing.T) {
	for _, c := range []struct {
		want, id string
		rank     int
	}{
		{"es", "es", 2},
		{"es-US", "es-US", 2},
		{"es", "es-US", 1},
		{"es", "es-419", 1},
		{"es-419", "es", 1},
		{"en", "en-US", 1},
		{"EN-us", "en-US", 2},
		// An audio description never counts as its language's.
		{"en", "en-US-desc", 0},
		{"en-US-desc", "en-US-desc", 2},
		// YouTube's old codes.
		{"he", "iw", 1},
		{"id", "in", 1},
		{"fi", "fil", 0},
		{"tl", "fil", 1},
		{"es", "en", 0},
		{"", "en", 0},
		{"en", "", 0},
	} {
		if r := trackMatch(c.want, c.id); r != c.rank {
			t.Errorf("trackMatch(%q, %q) = %d, want %d", c.want, c.id, r, c.rank)
		}
	}
}

// TestDirectPicksTheTrackAskedFor finds the stream of the dubbed video in
// the track each key asks for, in each quality, with that track's
// loudness: a language of no track of it plays the original.
func TestDirectPicksTheTrackAskedFor(t *testing.T) {
	f := newFakeTube(t)
	f.answersWith("-dubbed")
	var ans playerAnswer
	if err := json.Unmarshal(f.recorded("-dubbed"), &ans); err != nil {
		t.Fatal(err)
	}
	length := time.Duration(ans.VideoDetails.LengthSeconds) * time.Second
	bitrate := func(itag int, track string) float64 {
		for _, af := range ans.StreamingData.AdaptiveFormats {
			if af.Itag == itag && af.trackID() == track && af.plain(length) && af.direct() {
				return float64(af.AverageBitrate) / 1000
			}
		}
		t.Fatalf("no %d of %s", itag, track)
		return 0
	}
	for _, c := range []struct {
		want, track, plays string // plays is the track's ID, Track is "" for the original
		loudness           float64
	}{
		{"", "", "en-US", -12.34},
		{"es", "es", "es", -14},
		{"es-419", "es", "es", -14},
		{"hi", "hi", "hi", -13.96},
		{"en", "", "en-US", -12.34},
		{"en-US", "", "en-US", -12.34},
		{"fr", "", "en-US", -12.34},
	} {
		for q, itag := range map[Quality]int{QualityBest: 251, QualitySaver: 249} {
			s, err := f.direct().Stream(context.Background(), AudioKey(dubbedID, c.want), q)
			if err != nil {
				t.Fatalf("%q, %s: %v", c.want, q, err)
			}
			if s.Track != c.track || s.Bitrate != bitrate(itag, c.plays) || !s.Measured || s.Loudness != c.loudness {
				t.Errorf("%q, %s: track %q at %v kbit/s, %v LKFS; want %q's %d at %v LKFS", c.want, q, s.Track, s.Bitrate,
					s.Loudness, c.plays, itag, c.loudness)
			}
			if s.AAC == nil || s.AAC.Track != c.track {
				t.Errorf("%q, %s: the AAC beside it is %+v", c.want, q, s.AAC)
			}
		}
	}
}

func TestDirectTracks(t *testing.T) {
	f := newFakeTube(t)
	f.answersWith("-dubbed")
	s, err := f.direct().Stream(context.Background(), dubbedID, QualityBest)
	if err != nil {
		t.Fatal(err)
	}
	want := []AudioTrack{
		{ID: "en-US", Kind: TrackOriginal, Name: "English (US) original"},
		{ID: "es", Kind: TrackDubbed, Name: "Spanish"},
		{ID: "hi", Kind: TrackDubbed, Name: "Hindi"},
	}
	if !slices.Equal(s.Tracks, want) {
		t.Errorf("tracks %+v, want %+v", s.Tracks, want)
	}

	// YouTube's own dubs, and an audio description, as its player API
	// tells them.
	opus := func(id, name string, def, auto bool) playerFormat {
		return playerFormat{Itag: 251, MimeType: `audio/webm; codecs="opus"`, URL: "https://media/a?itag=251&t=" + id,
			Bitrate: 150000, AudioTrack: &formatTrack{ID: id, DisplayName: name, AudioIsDefault: def, IsAutoDubbed: auto}}
	}
	formats := []playerFormat{
		opus("es-US.10", "Spanish (US)", false, true),
		opus("en.2", "English descriptive", false, false),
		opus("en.4", "English original", true, false),
		opus("iw.10", "Hebrew", false, true),
	}
	got := directTracks(formats, 0)
	want = []AudioTrack{
		{ID: "en", Kind: TrackOriginal, Name: "English original"},
		{ID: "es-US", Kind: TrackAutoDubbed, Name: "Spanish (US)"},
		{ID: "en-desc", Kind: TrackDescription, Name: "English descriptive"},
		{ID: "iw", Kind: TrackAutoDubbed, Name: "Hebrew"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("tracks %+v, want %+v", got, want)
	}
	for wanted, track := range map[string]string{"es": "es-US", "he": "iw", "en": "en", "en-desc": "en-desc", "de": "en"} {
		if got := chosenTrack(formats, 0, wanted); got != track {
			t.Errorf("%q chose %q, want %q", wanted, got, track)
		}
	}
	// A video of one track lists none.
	if got := directTracks([]playerFormat{{Itag: 251, MimeType: `audio/webm; codecs="opus"`, URL: "https://media/a"}}, 0); got != nil {
		t.Errorf("one track: %+v", got)
	}
}

func TestDirectLoudnessOfTrack(t *testing.T) {
	f := newFakeTube(t)
	f.answersWith("-dubbed")
	for key, want := range map[string]float64{dubbedID: -12.34, dubbedID + ".es": -14, dubbedID + ".hi": -13.96, dubbedID + ".fr": -12.34} {
		if v, err := f.direct().Loudness(context.Background(), key); err != nil || v != want {
			t.Errorf("%s: %v, %v; want %v", key, v, err, want)
		}
	}
	// The last fallback, a format's measure, is of the track asked for.
	var ans playerAnswer
	if err := json.Unmarshal([]byte(`{"streamingData": {"adaptiveFormats": [
		{"mimeType": "audio/webm", "trackAbsoluteLoudnessLkfs": -9, "audioTrack": {"id": "en.4", "displayName": "English original"}},
		{"mimeType": "audio/webm", "trackAbsoluteLoudnessLkfs": -17, "audioTrack": {"id": "fr.3", "displayName": "French"}}]}}`), &ans); err != nil {
		t.Fatal(err)
	}
	if v, ok := ans.loudness(nil, "fr"); !ok || v != -17 {
		t.Errorf("the French dub at %v, %v", v, ok)
	}
	if v, ok := ans.loudness(nil, "en"); !ok || v != -9 {
		t.Errorf("the original at %v, %v", v, ok)
	}
}

// TestYTDLPPicksTheTrackAskedFor runs the selectors of each language over
// the formats yt-dlp listed of the dubbed video: its French has Opus, its
// Vietnamese AAC-LC alone, and it has no Spanish.
func TestYTDLPPicksTheTrackAskedFor(t *testing.T) {
	formats := dubbedFormats(t)
	for _, c := range []struct {
		want, best, saver string
	}{
		{"", "251-23", "249-23"},
		{"fr", "250-0", "249-0"},
		{"fr-CA", "250-0", "249-0"},
		{"vi", "140-0", "140-0"},
		{"en", "251-23", "249-23"},
		{"en-US", "251-23", "249-23"},
		{"es", "251-23", "249-23"},
	} {
		if got := selectYTDLP(t, formatsFor(QualityBest, FormatAuto, c.want), formats); got != c.best {
			t.Errorf("%q: best picked %s, want %s", c.want, got, c.best)
		}
		if got := selectYTDLP(t, formatsFor(QualitySaver, FormatAuto, c.want), formats); got != c.saver {
			t.Errorf("%q: data saver picked %s, want %s", c.want, got, c.saver)
		}
	}
	// A region of the language asked for, never its audio description.
	regions := []ytFormat{
		{FormatID: "251-0", ACodec: "opus", ABR: 130, AudioChannels: 2, Language: "es-US-desc", LanguagePreference: -10},
		{FormatID: "251-1", ACodec: "opus", ABR: 120, AudioChannels: 2, Language: "es-US", LanguagePreference: -1},
		{FormatID: "251-2", ACodec: "opus", ABR: 110, AudioChannels: 2, Language: "en", LanguagePreference: 10},
	}
	if got := selectYTDLP(t, formatsFor(QualityBest, FormatAuto, "es"), regions); got != "251-1" {
		t.Errorf("Spanish picked %s, want es-US's 251-1", got)
	}
	if got := selectYTDLP(t, formatsFor(QualityBest, FormatAuto, "es-US-desc"), regions); got != "251-0" {
		t.Errorf("the description picked %s", got)
	}
}

// TestYTDLPTracks reads the tracks of the dubbed video, and the one the
// recorded run selected, of its French dub; a format of YouTube's HLS
// manifest tells a dub YouTube made.
func TestYTDLPTracks(t *testing.T) {
	raw, err := os.ReadFile("testdata/ytdlp-dubbed.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := parseInfo(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := []AudioTrack{
		{ID: "en-US", Kind: TrackOriginal, Name: "English (US) original"},
		{ID: "vi", Kind: TrackDubbed, Name: "Vietnamese"},
		{ID: "ml", Kind: TrackDubbed, Name: "Malayalam"},
		{ID: "fr", Kind: TrackDubbed, Name: "French"},
		{ID: "de", Kind: TrackDubbed, Name: "German"},
		{ID: "ru", Kind: TrackDubbed, Name: "Russian"},
	}
	if s.Track != "fr" || !slices.Equal(s.Tracks, want) {
		t.Errorf("track %q of %+v", s.Track, s.Tracks)
	}
	// The French dub has no AAC, and the original's is no AAC of it.
	if s.AAC != nil {
		t.Errorf("the AAC beside the French dub: %+v", s.AAC)
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["formats"] = append(doc["formats"].([]any), map[string]any{"format_id": "234-3", "format_note": "de - dubbed-auto",
		"language": "de", "protocol": "m3u8_native", "ext": "mp4", "vcodec": "none", "url": "https://manifest/de"})
	raw, _ = json.Marshal(doc)
	if s, err = parseInfo(raw); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(s.Tracks, func(t AudioTrack) bool { return t.ID == "de" })
	if i < 0 || s.Tracks[i].Kind != TrackAutoDubbed || len(s.Tracks) != len(want) {
		t.Errorf("tracks %+v", s.Tracks)
	}
}

// TestResolverKeepsTheTrackFound keeps a stream asked for in a language by
// the key of the track found too, which the proxy asks for: once, for
// either.
func TestResolverKeepsTheTrackFound(t *testing.T) {
	f := newFakeTube(t)
	f.answersWith("-dubbed")
	r := NewResolver(nil, "")
	r.Direct = f.direct()
	r.Run = func(context.Context, ...string) ([]byte, error) {
		t.Error("yt-dlp ran for streams the direct route finds")
		return nil, os.ErrNotExist
	}
	ctx := context.Background()
	s, err := r.Resolve(ctx, AudioKey(dubbedID, "es-419"))
	if err != nil || s.Track != "es" {
		t.Fatalf("track %q, %v", s.Track, err)
	}
	if !r.Fresh(AudioKey(dubbedID, "es")) {
		t.Error("the Spanish stream isn't kept by its own key")
	}
	if s, err := r.Resolve(ctx, AudioKey(dubbedID, "es")); err != nil || s.Track != "es" {
		t.Errorf("track %q, %v", s.Track, err)
	}
	if s, err := r.Resolve(ctx, AudioKey(dubbedID, "de")); err != nil || s.Track != "" {
		t.Errorf("German, of none: track %q, %v", s.Track, err)
	}
	if !r.Fresh(dubbedID) {
		t.Error("the original found for German isn't kept by the video's ID")
	}
	if n := len(f.players()); n != 2 {
		t.Errorf("%d player requests, want one for Spanish and one for German", n)
	}
	r.Forget(AudioKey(dubbedID, "es"))
	if r.Fresh(AudioKey(dubbedID, "es-419")) || r.Fresh(AudioKey(dubbedID, "es")) {
		t.Error("Forget kept the Spanish stream by another key")
	}
	if _, err := r.Resolve(ctx, "0e3GPea1Tyg.es/x"); err == nil {
		t.Error("a key that isn't one resolved")
	}
}

// TestProxyServesAndCachesATrack serves a dub at its audio key and keeps it
// in the cache apart from the original, where FindTrack finds it.
func TestProxyServesAndCachesATrack(t *testing.T) {
	f := newFakeTube(t)
	f.answersWith("-dubbed")
	r := NewResolver(nil, "")
	r.Direct = f.direct()
	r.Run = func(context.Context, ...string) ([]byte, error) { return nil, os.ErrNotExist }
	p := NewProxy(r)
	dir := t.TempDir()
	p.Cache = NewCache(dir, 1<<30)
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("GET", Path(AudioKey(dubbedID, "hi")), nil))
	if rec.Code != 200 || rec.Body.Len() == 0 {
		t.Fatalf("%d, %d bytes", rec.Code, rec.Body.Len())
	}
	if _, err := os.Stat(filepath.Join(dir, dubbedID+".hi.normal.webm")); err != nil || p.Cache.Has(dubbedID) {
		t.Fatalf("the Hindi dub isn't kept apart: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, dubbedID+".es-US.5.1.m4a"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for want, key := range map[string]string{"hi": dubbedID + ".hi", "hi-IN": dubbedID + ".hi", "es": "", "en": ""} {
		got, ok := p.Cache.FindTrack(dubbedID, want)
		if got != key || ok != (key != "") {
			t.Errorf("FindTrack(%q) = %q, %v; want %q", want, got, ok, key)
		}
	}
	if _, n := p.Cache.Usage(); n != 2 {
		t.Errorf("the cache counts %d tracks", n)
	}
}
