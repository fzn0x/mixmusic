package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/room/roomtest"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// TestAnotherQuality finds the audio of the song that plays in the quality, or
// the format, the user chooses meanwhile, which the engine then opens beside what it plays, and
// has a song play on that gains nothing by it (#1619).
func TestAnotherQuality(t *testing.T) {
	saver, normal := quality(settings.QualitySaver, false), quality(settings.QualityNormal, false)
	high, signedOut := quality(settings.QualityBest, true), quality(settings.QualityBest, false)
	inAAC, hasAAC := inFormat(settings.FormatAAC), func(_ *testing.T, n *raisedApp) { n.aac.Store(true) }
	for _, c := range []struct {
		name     string
		held     stream.Quality
		from, to func(*settings.Settings)
		turn     func(*testing.T, *raisedApp)
		// plays is what the song goes on in, at an address that tells mark,
		// "" for as it was.
		plays, mark string
		was         string // what it played before
		runs        int32  // of yt-dlp, once the quality is chosen
		err         error
	}{
		{name: "a stream, better", from: saver, to: normal, was: "s", plays: "n", runs: 1},
		{name: "a stream, High", from: normal, to: high, was: "n", plays: "B", mark: "?format=aac&quality=best", runs: 1},
		{name: "a stream, lower", from: normal, to: saver, was: "n", plays: "s", mark: "?quality=saver", runs: 1},
		{name: "in AAC", from: normal, to: inAAC, turn: hasAAC, was: "n", plays: "a", mark: "?format=aac", runs: 1},
		{name: "a copy, in AAC", held: stream.QualityNormal, from: normal, to: inAAC, turn: hasAAC, was: "n", plays: "a", mark: "?format=aac", runs: 1},
		{name: "in AAC, which YouTube has none of", from: normal, to: inAAC, runs: 1},
		{name: "a copy, better", held: stream.QualitySaver, from: saver, to: normal, was: "s", plays: "n", runs: 1},
		{name: "a copy as good", held: stream.QualityBest, from: high, to: saver},
		{name: "High, signed out", from: normal, to: signedOut, runs: 1},
		{name: "a copy, metered", held: stream.QualitySaver, from: saver, to: normal, turn: func(_ *testing.T, n *raisedApp) { n.metered.Store(true) }},
		{name: "a stream, metered", from: normal, to: saver, turn: func(_ *testing.T, n *raisedApp) { n.metered.Store(true) }, was: "n", plays: "s", mark: "?quality=saver", runs: 1},
		{name: "on a cast device", from: saver, to: normal, turn: func(_ *testing.T, n *raisedApp) { n.cast.remote.Store(true) }},
		{name: "downloaded meanwhile", from: saver, to: normal, turn: func(t *testing.T, n *raisedApp) {
			n.downloads.Close()
			n.downloads = downloads.Open(filepath.Join(t.TempDir(), "downloads"), downloads.Options{Fetcher: webmFetcher{webmOf(t)}})
			n.downloads.Add([]media.Track{ytTrack(raisedSong)}, "saver")
			n.downloads.Start()
			eventually(t, "the download", func() bool { return n.downloads.Snapshot().HasVideo(raisedSong) })
			n.begun.Store(0)
		}},
		{name: "offline", held: stream.QualitySaver, from: saver, to: normal, turn: func(t *testing.T, n *raisedApp) {
			n.lost.Store(true)
			n.online.Check(context.Background())
			eventually(t, "being offline", n.offline)
		}, err: player.ErrOffline},
	} {
		t.Run(c.name, func(t *testing.T) {
			n := newRaisedApp(t, c.held, c.from)
			n.holdAudio = c.held == "" // else the cache soon holds the song, whole
			src := n.prepares(t, true)
			song := n.opens(t, src)
			defer song.Close()
			if n.begun.Store(0); c.turn != nil {
				c.turn(t, n)
			}
			n.choose(t, c.to)
			was := playerSource(src)
			got, other, err := playerServices{n.App}.AnotherQuality(context.Background(), ytTrack(raisedSong), was)
			if !errors.Is(err, c.err) || other != (c.plays != "") || n.begun.Load() != c.runs {
				t.Fatalf("it finds another: %v, %v, after %d runs of yt-dlp", other, err, n.begun.Load())
			}
			if !other {
				if got.URL != was.URL || got.Cached != was.Cached {
					t.Errorf("it plays on from %+v, not %+v", got, was)
				}
				return
			}
			if got.URL != streamURL(raisedSong)+c.mark || got.Track.ID != was.Track.ID || got.Mode != player.ModeStream {
				t.Errorf("it goes on in %+v", got)
			}
			next := n.opens(t, PlaybackSource{URL: got.URL})
			defer next.Close()
			n.let()
			for _, s := range []struct {
				audio io.Reader
				plays string
			}{{next, c.plays}, {song, c.was}} {
				if data, err := io.ReadAll(s.audio); err != nil || strings.Trim(string(data), s.plays) != "" || len(data) == 0 {
					t.Errorf("the engine reads %d bytes, not all %q: %v", len(data), s.plays, err)
				}
			}
			if _, other, err := (playerServices{n.App}).AnotherQuality(context.Background(), ytTrack(raisedSong), got); other || err != nil {
				t.Errorf("chosen again, it finds another: %v, %v", other, err)
			}
		})
	}
}

// TestAnotherQualityKeepsSurround keeps the 5.1 surround audio that YouTube told
// of since the song started, but at data saver, which sets it aside.
func TestAnotherQualityKeepsSurround(t *testing.T) {
	for _, c := range []struct {
		to   settings.Quality
		want string
	}{{settings.QualityBest, surroundStreamURL(raisedSong)}, {settings.QualitySaver, ""}} {
		n := newRaisedApp(t, "", quality(settings.QualityNormal, false))
		n.holdAudio = true
		src := playerSource(n.prepares(t, true))
		song := n.opens(t, PlaybackSource{URL: src.URL})
		defer song.Close()
		src.SurroundURL = surroundStreamURL(raisedSong)
		n.choose(t, func(s *settings.Settings) { quality(c.to, true)(s); s.Surround = true })
		got, other, err := playerServices{n.App}.AnotherQuality(context.Background(), ytTrack(raisedSong), src)
		if err != nil || !other || got.SurroundURL != c.want {
			t.Errorf("in %s it goes on in %+v, %v, %v", c.to, got, other, err)
		}
		// A mix the cache holds plays at data saver too.
		n.keeps(stream.SurroundKey(raisedSong), []byte("a mix"), "")
		if got, other, err := (playerServices{n.App}).AnotherQuality(context.Background(), ytTrack(raisedSong), src); err != nil || !other || got.SurroundURL != surroundStreamURL(raisedSong) {
			t.Errorf("in %s, its mix kept, it goes on in %+v, %v, %v", c.to, got, other, err)
		}
	}
}

// TestAnotherQualityKeptMeanwhile has a song go on in the quality chosen though
// all of what it played reaches the cache as that is looked for; but over a
// metered connection, where that copy plays then.
func TestAnotherQualityKeptMeanwhile(t *testing.T) {
	for _, metered := range []bool{false, true} {
		n := newRaisedApp(t, "", quality(settings.QualityNormal, false))
		n.holdAudio, n.hold = true, "best"
		src := n.prepares(t, true)
		song := n.opens(t, src)
		defer song.Close()
		n.choose(t, quality(settings.QualityBest, true))
		type answer struct {
			src   player.Source
			other bool
			err   error
		}
		n.begun.Store(0)
		answers := make(chan answer, 1)
		go func() {
			got, other, err := playerServices{n.App}.AnotherQuality(context.Background(), ytTrack(raisedSong), playerSource(src))
			answers <- answer{got, other, err}
		}()
		eventually(t, "the search", func() bool { return n.begun.Load() > 0 })
		n.keeps(raisedSong, bytes.Repeat([]byte("n"), 5000), stream.QualityNormal)
		n.metered.Store(metered)
		n.let()
		got := <-answers
		if got.err != nil || got.other == metered {
			t.Errorf("metered %v: it finds another: %v, %v", metered, got.other, got.err)
		}
		if metered {
			continue
		}
		next := n.opens(t, PlaybackSource{URL: got.src.URL})
		defer next.Close()
		if data, err := io.ReadAll(next); err != nil || len(data) == 0 || strings.Trim(string(data), "B") != "" {
			t.Errorf("at %s the engine reads %d bytes, not all of High: %v", got.src.URL, len(data), err)
		}
	}
}

// TestAnotherQualityNotFound tells that a song goes on as it is where YouTube
// gives the account no better audio than everyone, or has it in another audio
// track only.
func TestAnotherQualityNotFound(t *testing.T) {
	high := quality(settings.QualityBest, true)
	t.Run("the account refused", func(t *testing.T) {
		n := newRaisedApp(t, "", quality(settings.QualityNormal, false))
		n.holdAudio = true
		src := n.prepares(t, true)
		song := n.opens(t, src)
		defer song.Close()
		run := n.resolver.Run
		n.resolver.Run = func(ctx context.Context, args ...string) ([]byte, error) {
			if slices.Contains(args, "--cookies") {
				return nil, errors.New("ERROR: [youtube] raisedaaaaa: refused")
			}
			return run(ctx, args...)
		}
		n.choose(t, high)
		if got, other, err := (playerServices{n.App}).AnotherQuality(context.Background(), ytTrack(raisedSong), playerSource(src)); other || err == nil {
			t.Errorf("it goes on in %+v, %v, %v", got, other, err)
		}
	})
	t.Run("the account's refused as it's opened", func(t *testing.T) {
		n := newRaisedApp(t, "", quality(settings.QualityNormal, false))
		n.holdAudio = true
		src := n.prepares(t, true)
		song := n.opens(t, src)
		defer song.Close()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
		defer srv.Close()
		run := n.resolver.Run
		n.resolver.Run = func(ctx context.Context, args ...string) ([]byte, error) {
			out, err := run(ctx, args...)
			if slices.Contains(args, "--cookies") {
				u := regexp.MustCompile(`http://[^/]+/`)
				out = u.ReplaceAll(out, []byte(srv.URL+"/"))
			}
			return out, err
		}
		n.choose(t, high)
		for _, kept := range []bool{false, true} { // chosen again, once the song is kept
			if kept {
				n.keeps(raisedSong, bytes.Repeat([]byte("n"), 5000), stream.QualityNormal)
			}
			if got, other, err := (playerServices{n.App}).AnotherQuality(context.Background(), ytTrack(raisedSong), playerSource(src)); other || !errors.Is(err, errNoBetter) {
				t.Errorf("kept %v, it goes on in %+v, %v, %v", kept, got, other, err)
			}
		}
	})
	// One in High stays in it too, though everyone's is found in the format chosen
	// since; one at data saver goes on in everyone's, which is better.
	for _, c := range []struct {
		plays     string
		from, to  func(*settings.Settings)
		want      string
		wantOther bool
		wantErr   error
	}{
		{"High", high, func(s *settings.Settings) { high(s); s.StreamFormat = settings.FormatAAC }, "?format=aac&quality=best", false, errNoBetter},
		{"data saver", quality(settings.QualitySaver, true), high, "", true, nil},
	} {
		t.Run("the account's refused after "+c.plays, func(t *testing.T) {
			n := newRaisedApp(t, "", c.from)
			n.holdAudio = true
			n.aac.Store(c.wantErr != nil)
			src := n.prepares(t, false)
			song := n.opens(t, src)
			defer song.Close()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
			defer srv.Close()
			run := n.resolver.Run
			n.resolver.Run = func(ctx context.Context, args ...string) ([]byte, error) {
				out, err := run(ctx, args...)
				if slices.Contains(args, "--cookies") {
					// Another file than the one that plays, of another size.
					out = regexp.MustCompile(`http://[^/]+/`).ReplaceAll(out, []byte(srv.URL+"/"))
					out = regexp.MustCompile(`"filesize": 6000`).ReplaceAll(out, []byte(`"filesize": 6100`))
				}
				return out, err
			}
			n.choose(t, c.to)
			got, other, err := (playerServices{n.App}).AnotherQuality(context.Background(), ytTrack(raisedSong), playerSource(src))
			if other != c.wantOther || !errors.Is(err, c.wantErr) || got.URL != streamURL(raisedSong)+c.want {
				t.Errorf("from %s it goes on in %s, %v, %v", src.URL, got.URL, other, err)
			}
		})
	}
	t.Run("the original of a dub", func(t *testing.T) {
		n := newRaisedApp(t, "", quality(settings.QualityNormal, false))
		plays := playerSource(PlaybackSource{Mode: PlaybackStream, URL: streamURL(stream.AudioKey(raisedSong, "es")), Track: ytTrack(raisedSong)})
		n.choose(t, func(s *settings.Settings) { high(s); s.AudioLanguage = "es" })
		if got, other, err := (playerServices{n.App}).AnotherQuality(context.Background(), ytTrack(raisedSong), plays); other || err == nil {
			t.Errorf("it goes on in %+v, %v, %v", got, other, err)
		}
	})
}

// TestAnotherQualityInARoom has a choice count from the next song while guests
// listen, for whom the song would stop as it loads again.
func TestAnotherQualityInARoom(t *testing.T) {
	net := roomtest.New()
	host, guest := newRoomApp(t, net, "Desk"), newRoomApp(t, net, "Lap")
	host.GoPlayer().PlayTracks(tracksOf("a"), 0)
	waitPlayer(t, host.GoPlayer(), "a playing", func(s player.State) bool { return s.Playing })
	if err := host.Rooms().Start(); err != nil {
		t.Fatal(err)
	}
	if host.Rooms().Listening() {
		t.Error("a room without guests has listeners")
	}
	joinRoom(t, guest, host)
	eventually(t, "the guest", host.Rooms().Listening)
	plays := player.Source{Mode: player.ModeStream, URL: streamURL(raisedSong), Track: ytTrack(raisedSong)}
	if got, other, err := (playerServices{host.App}).AnotherQuality(context.Background(), plays.Track, plays); other || err != nil || got.URL != plays.URL {
		t.Errorf("it goes on in %+v, %v, %v", got, other, err)
	}
}

// TestAddressTellsTheQuality has a song at one address as it streams and once
// the cache keeps it, whole, so that the engine plays on from what it loaded
// ahead, and at another in another quality.
func TestAddressTellsTheQuality(t *testing.T) {
	for q, mark := range map[settings.Quality]string{settings.QualitySaver: "?quality=saver", settings.QualityNormal: "", settings.QualityBest: "?format=aac&quality=best"} {
		n := newRaisedApp(t, "", quality(q, true))
		want := streamURL(raisedSong) + mark
		src := n.prepares(t, false)
		if src.URL != want || src.Cached {
			t.Errorf("in %s it streams from %s", q, src.URL)
		}
		n.plays(t, src)
		eventually(t, "the copy", func() bool { return n.cache.Has(raisedSong) })
		if src := n.prepares(t, false); src.URL != want || !src.Cached {
			t.Errorf("in %s it plays from the cache at %s", q, src.URL)
		}
	}
}

// TestAnotherQualityLeft ends the search once the player has no use for it any
// more, and waits for YouTube to serve what it found.
func TestAnotherQualityLeft(t *testing.T) {
	for _, c := range []struct {
		name string
		hold string
		late time.Duration
	}{{"as it's searched for", "best", 0}, {"as YouTube holds it back", "", time.Hour}} {
		t.Run(c.name, func(t *testing.T) {
			n := newRaisedApp(t, "", quality(settings.QualityNormal, false))
			src := playerSource(n.prepares(t, true))
			song := n.opens(t, PlaybackSource{URL: src.URL})
			defer song.Close()
			n.hold, n.later = c.hold, c.late
			n.choose(t, quality(settings.QualityBest, true))
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
			defer cancel()
			if got, other, err := (playerServices{n.App}).AnotherQuality(ctx, ytTrack(raisedSong), src); other || !errors.Is(err, context.DeadlineExceeded) || got.URL != src.URL {
				t.Errorf("it finds %+v, %v, %v", got, other, err)
			}
			if data, err := io.ReadAll(song); err != nil || len(data) == 0 || data[0] != 'n' {
				t.Errorf("the song plays %d bytes on: %v", len(data), err)
			}
		})
	}
}

// foundServices are playerServices of an App without a queue, history or
// account, which count the times the player asks for another quality.
type foundServices struct {
	playerServices
	asked *atomic.Int32
}

func (s foundServices) AnotherQuality(ctx context.Context, t media.Track, plays player.Source) (player.Source, bool, error) {
	s.asked.Add(1)
	return s.playerServices.AnotherQuality(ctx, t, plays)
}

func (foundServices) Queues() player.SavedQueues                 { return player.SavedQueues{} }
func (foundServices) SaveQueue(player.Saved)                     {}
func (foundServices) SaveQueues(player.SavedQueues)              {}
func (foundServices) RecordPlay(media.Track)                     {}
func (foundServices) RecordPlayHeard(media.Track, time.Duration) {}
func (foundServices) Heard(media.Track, time.Duration)           {}

// loadsStream is a quietStream that tells what it's given to play.
type loadsStream struct {
	quietStream
	loads chan string
}

func (s *loadsStream) Load(url string, cue audio.Cue) error {
	s.loads <- fmt.Sprintf("%s at %v, playing %v", url, cue.Start.Round(time.Second), cue.Autoplay)
	return s.quietStream.Load(url, cue)
}

// TestQualityChosenAsItPlays has the song that plays go on in a quality the user
// chooses, from where it is, and not in one that comes with another connection.
func TestQualityChosenAsItPlays(t *testing.T) {
	n := newRaisedApp(t, "", func(s *settings.Settings) {
		quality(settings.QualityNormal, false)(s)
		s.SetOnMetered(settings.QualitySaver)
		s.Autoplay = false
	})
	n.holdAudio = true
	engine, asked := &loadsStream{loads: make(chan string, 9)}, new(atomic.Int32)
	p := player.New(foundServices{playerServices{n.App}, asked}, engine, connectDevice{n.App}, player.Saved{})
	engine.p.Store(p)
	n.goPlayer.Store(p)
	t.Cleanup(func() { p.Close(); p.Flush() })
	loaded := func(want string) {
		t.Helper()
		select {
		case got := <-engine.loads:
			if want = streamURL(raisedSong) + want; got != want {
				t.Fatalf("the engine loads %s, not %s", got, want)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("the engine never loads %s", want)
		}
	}
	p.PlayTracks([]media.Track{ytTrack(raisedSong)}, 0)
	loaded(" at 0s, playing true")
	waitPlayer(t, p, "the song", func(s player.State) bool { return s.Playing && !s.Loading })
	song := n.opens(t, PlaybackSource{URL: streamURL(raisedSong)})
	defer song.Close()
	p.Time(42*time.Second, 200*time.Second)

	n.setMetered(true)
	n.setMetered(false)
	time.Sleep(time.Second) // past how long the player waits for another choice
	if asked.Load() != 0 {
		t.Error("another connection changes what the song plays from")
	}
	n.choose(t, quality(settings.QualityBest, true))
	loaded("?format=aac&quality=best at 42s, playing true")
	if asked.Load() != 1 {
		t.Errorf("the player asked %d times", asked.Load())
	}

	// The system interrupts the engine, as when a USB DAC is unplugged: the song
	// waits, whatever it loads.
	waitPlayer(t, p, "the song in High", func(s player.State) bool { return s.Playing })
	events := engineEvents{n.App}
	events.Playing(false)
	events.Interrupted()
	n.choose(t, quality(settings.QualitySaver, false))
	loaded("?quality=saver at 42s, playing false")
}
