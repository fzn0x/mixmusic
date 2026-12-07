package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/lastfm"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/scrobble"
)

// TestLastfmTrack tells the scrobbler what plays: with the player's
// length, else the catalog's, and with none for a live stream, which the
// scrobbler then never scrobbles.
func TestLastfmTrack(t *testing.T) {
	track := &media.Track{ID: "yt:a", Title: "Song", Artists: []media.Ref{{Name: "Ann"}, {Name: "Bo"}},
		Album: &media.Ref{Name: "Album"}, DurationMs: 180000}
	for _, c := range []struct {
		name string
		np   NowPlaying
		want lastfm.Track
	}{
		{"the catalog's length", NowPlaying{Track: track}, lastfm.Track{Title: "Song", Artist: "Ann", Album: "Album", Duration: 3 * time.Minute}},
		{"the player's", NowPlaying{Track: track, DurationMs: 181500}, lastfm.Track{Title: "Song", Artist: "Ann", Album: "Album", Duration: 181500 * time.Millisecond}},
		{"live", NowPlaying{Track: track, Live: true, PositionMs: 3_600_000}, lastfm.Track{Title: "Song", Artist: "Ann", Album: "Album"}},
	} {
		if id, got := lastfmTrack(c.np); id != "yt:a" || got != c.want {
			t.Errorf("%s: %q, %+v; want %+v", c.name, id, got, c.want)
		}
	}
	if id, got := lastfmTrack(NowPlaying{}); id != "" || got != (lastfm.Track{}) {
		t.Errorf("nothing playing: %q, %+v", id, got)
	}

	// A live stream that played long is never scrobbled, where a track
	// is.
	for _, live := range []bool{false, true} {
		s := scrobble.New(nil, "a session", scrobble.Options{})
		id, t2 := lastfmTrack(NowPlaying{Track: track, Live: live})
		now := time.Now()
		for i := range 100 {
			at := time.Duration(i) * 2 * time.Second
			s.Observe(now.Add(at), id, t2, true, at, 1)
		}
		want := 1
		if live {
			want = 0
		}
		if n := len(s.Queue()); n != want {
			t.Errorf("live %v: %d scrobbles", live, n)
		}
	}
}

// TestSplitLastfmKeys cleans what is pasted for the API key and the
// shared secret: spaces, and the block Last.fm's page shows.
func TestSplitLastfmKeys(t *testing.T) {
	const key, secret = "0123456789abcdef0123456789abcdef", "fedcba9876543210fedcba9876543210"
	for _, c := range []struct {
		name, key, secret string
	}{
		{"two boxes", key, secret},
		{"spaces", "  " + key + " \n", "\t" + secret + " "},
		{"block in the key box", "API key: " + key + "\nShared secret: " + secret + "\nRegistered to: ann", ""},
		{"block, labels on their own lines", "API key\n" + key + "\nShared secret\n" + secret, ""},
		{"block in the secret box", "", "API Key  " + key + "  Shared Secret  " + secret},
	} {
		if k, s := SplitLastfmKeys(c.key, c.secret); k != key || s != secret {
			t.Errorf("%s: %q, %q", c.name, k, s)
		}
	}
	// A lone value is only trimmed, and its shape is judged later.
	if k, s := SplitLastfmKeys(" "+key, ""); k != key || s != "" {
		t.Errorf("lone key: %q, %q", k, s)
	}
}

// TestLastfmLoginShapes says what is wrong with a key or secret that is
// not 32 hexadecimal digits, before Last.fm is asked.
func TestLastfmLoginShapes(t *testing.T) {
	const good = "0123456789abcdef0123456789abcdef"
	acc := &Accounts{}
	for _, c := range []struct{ key, secret, want string }{
		{"abc", good, "API key is 32"},
		{good + "0", good, "API key is 32"},
		{good, "my secret", "shared secret is 32"},
		{"", good, "paste the API key"},
	} {
		_, err := acc.LastfmLogin(context.Background(), c.key, c.secret)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q, %q: %v, want %q", c.key, c.secret, err, c.want)
		}
	}
}
