package app

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/upnp"
	"github.com/fzn0x/mixmusic/internal/upnp/upnptest"
)

// dubbedFiles has r find every song in its original, English, of Os, and
// dubbed in the language dub, of Ds, unless dub is "".
func dubbedFiles(t *testing.T, r *stream.Resolver, dub string) {
	files := map[string][]byte{"/en-US": bytes.Repeat([]byte("O"), 5000), "/" + dub: bytes.Repeat([]byte("D"), 5000)}
	yt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(files[r.URL.Path]))
	}))
	t.Cleanup(yt.Close)
	format := func(lang, note string, preference int) string {
		return fmt.Sprintf(`"format_id": "774-%[1]s", "url": "%[2]s/%[1]s?itag=774&clen=5000&lmt=17&expire=%[3]d", "ext": "webm",
			"protocol": "https", "acodec": "opus", "vcodec": "none", "abr": 130, "audio_channels": 2, "filesize": 5000,
			"language": %[1]q, "language_preference": %[4]d, "format_note": %[5]q`,
			lang, yt.URL, time.Now().Add(6*time.Hour).Unix(), preference, note)
	}
	r.Direct = nil
	r.Run = func(_ context.Context, args ...string) ([]byte, error) {
		original := format("en-US", "English original (default)", 10)
		if dub == "" {
			return fmt.Appendf(nil, `{%[1]s, "formats": [{%[1]s}]}`, original), nil
		}
		dubbed, picked := format(dub, "Spanish", -1), original
		if strings.Contains(args[slices.Index(args, "-f")+1], "[language=es]") {
			picked = dubbed
		}
		return fmt.Appendf(nil, `{%s, "formats": [{%s}, {%s}]}`, picked, original, dubbed), nil
	}
}

// TestRendererGoesOnInTheLanguage has a renderer, handed the next song by the
// settings' Audio language before its audio is found, go on in it, whichever
// track MixMusic finds of it: the language's, one of a region of it, or the
// original of a song with none. So it does with the stream found signed out,
// which the song starts with while the account's is still looked for. Another
// track the user picks still loads (#1747).
func TestRendererGoesOnInTheLanguage(t *testing.T) {
	for _, tc := range []struct {
		name, dub, plays string
		account          bool
	}{
		{"a track in it", "es", "DDDD", false},
		{"a track of a region", "es-419", "DDDD", false},
		{"no track in it", "", "OOOO", false},
		{"a track in it, signed out", "es", "DDDD", true},
		{"a track of a region, signed out", "es-419", "DDDD", true},
		{"no track in it, signed out", "", "OOOO", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := upnptest.New(t, upnptest.Options{Name: "Kitchen TV"})
			ssdp := upnptest.NewResponder(t, fake.Location())
			a, _ := newFarApp(t, func(o *Options) {
				o.RendererSearch = func(ctx context.Context) ([]upnp.Renderer, error) {
					return upnp.Search(ctx, upnp.SearchOptions{To: ssdp.Addr(), From: "127.0.0.1:0", Wait: 200 * time.Millisecond})
				}
			})
			a.proxy.Kept = nil // the rig's own downloads
			a.loudness = nil   // it would measure the songs
			dubbedFiles(t, a.resolver, tc.dub)
			// b's audio is found once b is handed ahead, and the account's
			// takes longer than the test.
			run, handed := a.resolver.Run, make(chan struct{})
			a.resolver.Run = func(ctx context.Context, args ...string) ([]byte, error) {
				wait := handed
				switch {
				case slices.Contains(args, "--cookies"):
					wait = nil
				case !strings.Contains(strings.Join(args, " "), "bbbbbbbbbbb"):
					return run(ctx, args...)
				}
				select {
				case <-wait:
					return run(ctx, args...)
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			if tc.account {
				a.resolver.Tools = nil
				a.resolver.Session = func() []*http.Cookie {
					return []*http.Cookie{{Name: "LOGIN_INFO", Value: "made-up-login"}, {Name: "SAPISID", Value: "made-up-sapisid"}}
				}
				a.resolver.SetAsAccount(true)
			}
			st := a.settings.Get()
			st.AudioLanguage = "es"
			if err := a.settings.Set(st); err != nil {
				t.Fatal(err)
			}
			if tc.account {
				a.resolver.SetQuality(stream.QualityNormal)
			}
			engine := &quietStream{}
			p := player.New(playerServices{a}, engine, connectDevice{a}, player.Saved{})
			engine.p.Store(p)
			a.goPlayer.Store(p)
			t.Cleanup(func() { a.stopCasting(); p.Close(); p.Flush() })
			a.browseCast()
			p.PlayTracks(castTracks("a", "b", "c"), 0)
			waitPlayer(t, p, "a on the computer", func(s player.State) bool { return s.Playing && !s.Loading })
			if err := (&Player{a}).Cast(context.Background(), "upnp:"+fake.UDN()); err != nil {
				t.Fatal(err)
			}
			waitPlayer(t, p, "a on the renderer", func(s player.State) bool { return s.Remote && s.Playing && !s.Loading })

			next := fake.Wait(t, "SetNextAVTransportURI", 1).Args["NextURI"]
			if !strings.Contains(next, ".es.") {
				t.Fatalf("b was handed ahead at %q, not by the language", next)
			}
			close(handed)
			castPart(t, "b, fetched ahead", next, tc.plays)
			if tc.account {
				// What was found is forgotten, as when a metered connection
				// ends: b starts signed out.
				a.resolver.SetQuality(stream.QualityBest)
			}
			fake.Finish()
			b := castTracks("b")[0].ID
			waitPlayer(t, p, "b on the renderer", func(s player.State) bool {
				c, _ := s.Current()
				return c.Track.ID == b && s.Playing && !s.Loading
			})
			// c is handed ahead once b's load is done.
			fake.Wait(t, "SetNextAVTransportURI", 2)
			loads := 0
			for _, act := range fake.Actions() {
				if act.Name == "SetAVTransportURI" {
					loads++
				}
			}
			if _, uri, _ := fake.State(); uri != next || loads != 1 {
				t.Errorf("b started over: %d loads, the last at %q, not %q alone", loads, uri, next)
			}
			castPart(t, "b, as it plays", next, tc.plays)

			if src := p.State().Source.URL; strings.HasSuffix(src, stream.SignedOutSuffix) != tc.account {
				t.Errorf("b plays from %q", src)
			}
			if tc.dub == "" || tc.account {
				return
			}
			tracks := p.State().Source.AudioTracks
			at := slices.IndexFunc(tracks, func(t player.AudioTrack) bool { return t.Kind == player.TrackOriginal })
			if at < 0 {
				t.Fatalf("b has the audio tracks %+v, none of them its original", tracks)
			}
			p.SetAudioTrack(tracks[at])
			castPart(t, "b, in its original", fake.Wait(t, "SetAVTransportURI", 2).Args["CurrentURI"], "OOOO")
		})
	}
}
