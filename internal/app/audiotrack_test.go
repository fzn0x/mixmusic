package app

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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// dubbedYTDLP is what yt-dlp prints of a video of an original English
// track and a Spanish dub, with selector, its -f: the dub when it asks for
// Spanish, else the original; one is "", a video of one track.
func dubbedYTDLP(selector string, one bool) []byte {
	expire := time.Now().Add(6 * time.Hour).Unix()
	if one {
		return fmt.Appendf(nil, `{"url": "https://example.com/audio?expire=%d", "ext": "webm", "acodec": "opus", "filesize": 1000}`, expire)
	}
	format := func(lang string, pref int) string {
		return fmt.Sprintf(`"format_id": "251-%s", "url": "https://example.com/%s?expire=%d", "ext": "webm", "protocol": "https",
			"acodec": "opus", "vcodec": "none", "abr": 130, "audio_channels": 2, "filesize": 1000, "language": %q,
			"language_preference": %d, "format_note": "%s, medium"`, lang, lang, expire, lang, pref, map[string]string{"en-US": "English (US) original (default)", "es": "Spanish"}[lang])
	}
	picked := format("en-US", 10)
	if strings.Contains(selector, "[language=es]") {
		picked = format("es", -1)
	}
	return fmt.Appendf(nil, `{%s, "formats": [{%s}, {%s}]}`, picked, format("en-US", 10), format("es", -1))
}

// TestPrepareStreamInTheAudioLanguage plays a video in the settings' Audio
// language when it has a track in it, at the audio key of that track, and
// tells its tracks; a video of one track, or none in it, at its ID. A
// track the user chose for the entry beats the settings, the original
// too. A video held in its original asks YouTube which track it has, for
// a while, and one held in the language plays it without the network.
func TestPrepareStreamInTheAudioLanguage(t *testing.T) {
	n := newNetTest(t)
	n.net.Store(true)
	n.p.a.resolver.Run = func(_ context.Context, args ...string) ([]byte, error) {
		n.runs.Add(1)
		id := args[len(args)-1][len(args[len(args)-1])-11:]
		return dubbedYTDLP(args[slices.Index(args, "-f")+1], id == "ooooooooooo"), nil
	}
	n.p.a.settings = testSettings(t, func(s *settings.Settings) { s.AudioLanguage = "es" })
	ctx := context.Background()
	src, err := n.p.PrepareStream(ctx, ytTrack("ddddddddddd"))
	want := []player.AudioTrack{{ID: "en-US", Kind: "original", Name: "English (US) original"}, {ID: "es", Kind: "dubbed", Name: "Spanish"}}
	if err != nil || !strings.HasSuffix(src.URL, "/yt/ddddddddddd.es") || src.AudioTrack != "es" || !slices.Equal(src.AudioTracks, want) {
		t.Errorf("in Spanish: %+v, %v", src, err)
	}
	if src, err := n.p.PrepareStream(ctx, ytTrack("ooooooooooo")); err != nil || !strings.HasSuffix(src.URL, "/yt/ooooooooooo") ||
		src.AudioTracks != nil {
		t.Errorf("of one track: %+v, %v", src, err)
	}
	// The original, chosen for the entry.
	if src, err := n.p.PrepareStream(player.ChooseAudioTrack(ctx, ""), ytTrack("ddddddddddd")); err != nil ||
		!strings.HasSuffix(src.URL, "/yt/ddddddddddd") || src.AudioTrack != "en-US" {
		t.Errorf("the original chosen: %+v, %v", src, err)
	}
	// Found before: no run.
	runs := n.runs.Load()
	if src, err := n.p.PrepareStream(ctx, ytTrack("ddddddddddd")); err != nil || !strings.HasSuffix(src.URL, "/yt/ddddddddddd.es") ||
		n.runs.Load() != runs {
		t.Errorf("found before: %+v, %v, %d runs", src, err, n.runs.Load()-runs)
	}

	// Held in the original: YouTube is asked, and the dub streams.
	audio := filepath.Join(n.dir, "audio")
	if err := os.MkdirAll(audio, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name string) {
		if err := os.WriteFile(filepath.Join(audio, name), []byte("audio"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("eeeeeeeeeee.webm")
	if src, err := n.p.PrepareStream(ctx, ytTrack("eeeeeeeeeee")); err != nil || !strings.HasSuffix(src.URL, "/yt/eeeeeeeeeee.es") || src.Cached {
		t.Errorf("held in the original: %+v, %v", src, err)
	}
	// Held in the language: it plays from the cache, without asking.
	write("fffffffffff.es.webm")
	runs = n.runs.Load()
	if src, err := n.p.PrepareStream(ctx, ytTrack("fffffffffff")); err != nil || !strings.HasSuffix(src.URL, "/yt/fffffffffff.es") ||
		!src.Cached || n.runs.Load() != runs {
		t.Errorf("held in Spanish: %+v, %v, %d runs", src, err, n.runs.Load()-runs)
	}
	// Offline, held in the original: the original plays.
	write("ggggggggggg.webm")
	n.net.Store(false)
	n.p.a.online.Check(ctx)
	if src, err := n.p.PrepareStream(ctx, ytTrack("ggggggggggg")); err != nil || !strings.HasSuffix(src.URL, "/yt/ggggggggggg") || !src.Cached {
		t.Errorf("offline, held in the original: %+v, %v", src, err)
	}
}

// TestTrackInfoTellsTheAudioTrack tells the audio track of the video that
// plays, of a video of several.
func TestTrackInfoTellsTheAudioTrack(t *testing.T) {
	n := newNetTest(t)
	now := &player.Source{Mode: player.ModeStream, URL: streamURL("ddddddddddd.es"), Track: ytTrack("ddddddddddd"),
		AudioTracks: []player.AudioTrack{{ID: "en-US", Kind: "original"}, {ID: "es", Kind: "dubbed", Name: "Spanish"}}, AudioTrack: "es"}
	if got := n.p.a.audioKeyOf(now.Track, now, "ddddddddddd"); got != "ddddddddddd.es" {
		t.Errorf("the audio key of what plays: %q", got)
	}
	if got := n.p.a.audioTrackOf(now, "ddddddddddd.es"); got == nil || got.ID != "es" || got.Name != "Spanish" {
		t.Errorf("the track: %+v", got)
	}
	now.AudioTracks, now.AudioTrack = nil, ""
	if got := n.p.a.audioTrackOf(now, "ddddddddddd"); got != nil {
		t.Errorf("of one track: %+v", got)
	}
}

// TestSignedOutStreamOfAnAudioTrack starts a video the account finds
// slowly in the settings' Audio language with the stream found signed
// out (#955), from the path of the audio key of its track, and the engine
// opens it there.
func TestSignedOutStreamOfAnAudioTrack(t *testing.T) {
	audio := bytes.Repeat([]byte("dubbed audio "), 4096)
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "audio.webm", time.Time{}, bytes.NewReader(audio))
	}))
	t.Cleanup(cdn.Close)
	a := newQuietApp(t, nil)
	a.settings = testSettings(t, func(s *settings.Settings) { s.AudioLanguage = "es" })
	a.resolver.Direct = nil
	a.resolver.Tools = nil
	a.resolver.Session = func() []*http.Cookie {
		return []*http.Cookie{{Name: "LOGIN_INFO", Value: "made-up-login"}, {Name: "SAPISID", Value: "made-up-sapisid"}}
	}
	a.resolver.SetAsAccount(true)
	ch := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(ch) }) }
	t.Cleanup(release)
	a.resolver.Run = func(ctx context.Context, args ...string) ([]byte, error) {
		if slices.Contains(args, "--cookies") {
			select {
			case <-ch:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		out := dubbedYTDLP(args[slices.Index(args, "-f")+1], false)
		return bytes.ReplaceAll(out, []byte("https://example.com"), []byte(cdn.URL)), nil
	}
	p := &Player{a}
	ctx := context.Background()
	src, err := p.PrepareStream(player.PlayingNow(ctx), ytTrack("ddddddddddd"))
	if err != nil || src.URL != signedOutURL("ddddddddddd.es") || src.AudioTrack != "es" {
		t.Fatalf("played now: %+v, %v", src, err)
	}
	r, err := a.openNative(ctx, src.URL, func() bool { return false })
	if err != nil {
		t.Fatalf("the engine opens the stream found signed out of the track: %v", err)
	}
	head := make([]byte, 12)
	_, err = io.ReadFull(r, head)
	r.Close()
	if err != nil || string(head) != "dubbed audio" {
		t.Errorf("the engine read %q: %v", head, err)
	}
	if _, err := a.openNative(ctx, signedOutURL("ddddddddddd.es")+stream.SurroundSuffix, func() bool { return false }); err == nil {
		t.Error("opened the stream found signed out in 5.1")
	}
}
