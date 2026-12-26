package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// tieredFetcher downloads the audio of every video as saver at data saver's
// quality, and as normal in any other, which it was found in as Normal.
type tieredFetcher struct{ normal, saver []byte }

func (f tieredFetcher) Download(ctx context.Context, video string, resume func(stream.Stream) (int64, error), w io.Writer, progress func(done, size int64)) (stream.Stream, error) {
	data, q, itag := f.normal, stream.QualityNormal, "251"
	if asked, _ := stream.QualityIn(ctx); asked == stream.QualitySaver {
		data, q, itag = f.saver, asked, "249"
	}
	s := stream.Stream{URL: "https://example.com/a?lmt=1&itag=" + itag, MimeType: "audio/webm", Size: int64(len(data)), Quality: q}
	from, err := resume(s)
	if err != nil {
		return s, err
	}
	_, err = w.Write(data[from:])
	return s, err
}

const againSong = "againaaaaaa"

// comes waits until a download came, as ok tells: they start 3 s apart, and a
// busy runner takes a while for each.
func comes(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); !ok(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s didn't come", what)
		}
	}
}

// newAgainApp is an app that holds the download of againSong, of data saver's
// quality.
func newAgainApp(t *testing.T, fn ...func(*settings.Settings)) (*App, tieredFetcher) {
	t.Helper()
	var f tieredFetcher
	for at, name := range map[*[]byte]string{&f.normal: "webm/testdata/stereo-cues-front.webm", &f.saver: "opus/testdata/fec-stereo-40.webm"} {
		data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		*at = data
	}
	a, _ := signedInYouTube(t, func(string) (int, any) { return http.StatusOK, map[string]any{} })
	a.settings = testSettings(t, fn...)
	a.resolver = stream.NewResolver(nil, "")
	a.resolver.Run = func(context.Context, ...string) ([]byte, error) { return nil, errors.New("no yt-dlp") }
	a.proxy = stream.NewProxy(a.resolver)
	a.downloads = downloads.Open(filepath.Join(t.TempDir(), "downloads"), downloads.Options{Fetcher: f, Playing: a.playsAudio})
	a.proxy.Kept = a.downloads
	t.Cleanup(a.downloads.Close)
	a.downloads.Add([]media.Track{ytTrack(againSong)}, "saver")
	a.downloads.Start()
	comes(t, "the download", func() bool { _, ok := a.downloads.Lookup("yt:" + againSong); return ok })
	return a, f
}

// TestDownloadAgainOffers offers a song downloaded in another quality than the
// settings now ask for (#1618), named as the one it comes in: High is Normal
// where MixMusic doesn't ask for it as the user's account.
func TestDownloadAgainOffers(t *testing.T) {
	asAccount := func(s *settings.Settings) { s.AudioAsAccount = true }
	for name, c := range map[string]struct {
		phone, signedOut bool
		set              func(*settings.Settings)
		want             settings.Quality
		same             bool
	}{
		"as the streams, High":     {set: asAccount, want: settings.QualityBest},
		"High, not as the account": {want: settings.QualityNormal},
		"High, signed out":         {set: asAccount, signedOut: true, want: settings.QualityNormal},
		"High, on a phone":         {set: asAccount, phone: true, want: settings.QualityNormal},
		"Normal":                   {set: func(s *settings.Settings) { asAccount(s); s.DownloadQuality = settings.DownloadNormal }, want: settings.QualityNormal},
		"the one it has":           {set: func(s *settings.Settings) { s.DownloadQuality = settings.DownloadSaver }, want: settings.QualitySaver, same: true},
	} {
		t.Run(name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = c.phone
			set := c.set
			if set == nil {
				set = func(*settings.Settings) {}
			}
			a, f := newAgainApp(t, set)
			if c.signedOut {
				a.youtube.SetCookies(nil)
			}
			d := &Downloads{a}
			o := d.AgainOffer()
			q, ok := d.AgainIn(ytTrack(againSong))
			if o.Quality != c.want || q != c.want || ok == c.same || (len(o.Tracks) == 1) == c.same {
				t.Fatalf("it offers %q of %d songs; %q, %v", o.Quality, len(o.Tracks), q, ok)
			}
			if !c.same && (o.Now != int64(len(f.saver)) || o.Size <= 0) {
				t.Errorf("it tells %d bytes, in place of %d", o.Size, o.Now)
			}
			if _, ok := d.AgainIn(ytTrack("notkeptaaaa")); ok {
				t.Error("a song not downloaded comes again")
			}
		})
	}
}

// TestDownloadAgainLeavesOutHidden offers no song that is hidden as explicit,
// which doesn't download.
func TestDownloadAgainLeavesOutHidden(t *testing.T) {
	a, _ := newAgainApp(t)
	d, song := &Downloads{a}, ytTrack("explicitaaa")
	song.Explicit = true
	a.downloads.Add([]media.Track{song}, "saver")
	comes(t, "the other download", func() bool { _, ok := a.downloads.Lookup(song.ID); return ok })
	for _, hide := range []bool{false, true} {
		s := a.settings.Get()
		s.HideExplicit = hide
		if err := a.settings.Set(s); err != nil {
			t.Fatal(err)
		}
		if _, ok := d.AgainIn(song); ok == hide || (len(d.AgainOffer().Tracks) == 1) != hide {
			t.Errorf("hidden %v, it's offered %v, among %d", hide, ok, len(d.AgainOffer().Tracks))
		}
	}
}

// TestDownloadAgainAsItPlays has a song that plays, here or on a cast device,
// go on in the file it started with, once its download is made again; the next
// one plays the new file.
func TestDownloadAgainAsItPlays(t *testing.T) {
	for _, plays := range []string{"nowhere", "here", "on a cast device"} {
		t.Run(plays, func(t *testing.T) {
			t.Parallel()
			a, f := newAgainApp(t, func(s *settings.Settings) { s.DownloadQuality = settings.DownloadNormal })
			d := &Downloads{a}
			old, _ := a.downloads.File(againSong)
			held, path := stream.NewHeld(), stream.Path(againSong)
			switch plays {
			case "here":
				src, err := a.proxy.Open(context.Background(), againSong, nil)
				if err != nil {
					t.Fatal(err)
				}
				defer src.Close()
			case "on a cast device":
				c := &castServer{held: map[string]*stream.Held{"/1" + path: held}}
				a.cast.mu.Lock()
				a.cast.active = &casting{server: c}
				a.cast.mu.Unlock()
				if a.playsAudio("another11aa") {
					t.Error("the device plays a song it wasn't given")
				}
			}
			part := func(h *stream.Held) []byte {
				rec := httptest.NewRecorder()
				a.proxy.ServeHTTP(h.Writer(rec), httptest.NewRequest(http.MethodGet, path, nil))
				return rec.Body.Bytes()
			}
			if got := part(held); !bytes.Equal(got, f.saver) {
				t.Fatalf("at first it plays %d bytes", len(got))
			}
			if n := d.Again(d.AgainOffer().Quality, d.AgainOffer().Tracks); n != 1 {
				t.Fatalf("%d songs download again", n)
			}
			comes(t, "the new file", func() bool { now, _ := a.downloads.File(againSong); return now != old })
			if got := part(stream.NewHeld()); !bytes.Equal(got, f.normal) {
				t.Errorf("then a song plays %d bytes, not the new file's %d", len(got), len(f.normal))
			}
			if _, err := os.Stat(old); (err == nil) != (plays != "nowhere") {
				t.Errorf("the file it had: %v", err)
			}
			if plays != "nowhere" {
				if got := part(held); !bytes.Equal(got, f.saver) {
					t.Errorf("the song goes on in %d bytes, not in the %d it started with", len(got), len(f.saver))
				}
			}
			// Track info names the quality it has now.
			info, err := (&Player{a}).TrackInfo(context.Background(), ytTrack(againSong), nil)
			if err != nil || info.File == nil || info.File.Quality != settings.QualityNormal {
				t.Errorf("Track info tells %+v, %v", info.File, err)
			}
			if o := d.AgainOffer(); len(o.Tracks) != 0 {
				t.Errorf("then it offers %d songs", len(o.Tracks))
			}
		})
	}
}
