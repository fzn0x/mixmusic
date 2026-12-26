package app

import (
	"context"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// inFormat is Normal, signed out, in the format f.
func inFormat(f settings.Format) func(*settings.Settings) {
	return func(s *settings.Settings) {
		quality(settings.QualityNormal, false)(s)
		s.StreamFormat = f
	}
}

// holdsIn reports the type of the copy the cache holds of key.
func (n *raisedApp) holdsIn(key string) string {
	_, mime, _ := n.cache.Find(key)
	return mime
}

// TestAACIsHeard plays a song the cache keeps in Opus in AAC, asked to play now
// or readied, once Format is AAC, and keeps it so (#1622). In Automatic again,
// that copy plays.
func TestAACIsHeard(t *testing.T) {
	n := newRaisedApp(t, stream.QualityNormal, inFormat(settings.FormatAuto))
	n.aac.Store(true)
	if src := n.prepares(t, true); !src.Cached {
		t.Fatalf("in Automatic it is prepared as %+v", src)
	}
	n.choose(t, inFormat(settings.FormatAAC))
	for _, now := range []bool{true, false} {
		if src := n.prepares(t, now); src.Cached || src.URL != streamURL(raisedSong) {
			t.Fatalf("in AAC, now %v, it is prepared as %+v", now, src)
		}
	}
	src := n.prepares(t, false)
	if got := n.plays(t, src); got != "a" {
		t.Errorf("it plays %q", got)
	}
	eventually(t, "the copy in AAC", func() bool { return n.holdsIn(raisedSong) == "audio/mp4" })
	for _, f := range []settings.Format{settings.FormatAAC, settings.FormatAuto} {
		n.choose(t, inFormat(f))
		if src := n.prepares(t, true); !src.Cached || n.plays(t, src) != "a" {
			t.Errorf("in %q the next play is prepared as %+v", f, src)
		}
	}
	if runs := n.runs.Load(); runs != 1 {
		t.Errorf("yt-dlp ran %d times", runs)
	}
}

// TestFetchAheadFollowsTheFormat fetches the songs ahead again, which the cache
// keeps in Opus, once Format is AAC, and those YouTube has no AAC of stay.
func TestFetchAheadFollowsTheFormat(t *testing.T) {
	for want, aac := range map[string]bool{"audio/mp4": true, "audio/webm": false} {
		n := newRaisedApp(t, "", inFormat(settings.FormatAuto))
		n.aac.Store(aac)
		keys := []string{"raisedbbbbb", "raisedccccc"}
		all := func(mime string) func() bool {
			return func() bool {
				return !slices.ContainsFunc(keys, func(k string) bool { return n.holdsIn(k) != mime })
			}
		}
		n.fetchAhead([]media.Track{ytTrack(keys[0]), ytTrack(keys[1])})
		eventually(t, "the songs in Opus", all("audio/webm"))
		n.settled(t)
		runs := n.runs.Load()
		n.choose(t, inFormat(settings.FormatAAC))
		eventually(t, "a look at the songs again", func() bool { return n.runs.Load() == runs+2 })
		eventually(t, "the songs in "+want, all(want))
		n.settled(t)
		if _, count := n.cache.Usage(); count != 2 || n.runs.Load() != runs+2 {
			t.Errorf("the cache tells of %d songs, and yt-dlp ran %d times more", count, n.runs.Load()-runs)
		}
	}
}

// TestDownloadsAskForTheFormat has the downloads told of the format from the
// start, and as it changes.
func TestDownloadsAskForTheFormat(t *testing.T) {
	n := newRaisedApp(t, "", inFormat(settings.FormatAAC))
	if !n.asksForAAC() {
		t.Error("with Format on AAC, the downloads take Opus")
	}
	n.aac.Store(true)
	if s, err := n.resolver.Resolve(context.Background(), raisedSong); err != nil || s.Codec != "mp4a.40.2" {
		t.Errorf("the stream found is in %s: %v", s.Codec, err)
	}
	n.choose(t, inFormat(settings.FormatAuto))
	if n.asksForAAC() {
		t.Error("with Format on Automatic, the downloads pass over Opus")
	}
}
