package app

// A quality the user chooses, or a format (#1622), changes the song that plays
// too (#1619): the player has the song's audio found in it while the song plays
// on, and goes on with that from where the song is. One that plays from its
// download, or from a copy as good as the choice, plays on as it is, and so does
// one on a cast device, from the user's music server, or in a room that guests
// listen in, where it would stop for all of them: there the choice counts from
// the next song. So does a change MixMusic makes itself, as Wi-Fi gives way to
// mobile data.

import (
	"context"
	"errors"
	"net/url"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/stream"
)

var _ player.Qualities = playerServices{}

// streamIn is streamURL of audio of the quality q and the type mime. The address
// tells both, unless they are Normal and Opus: other audio is another file, which
// the engine loads anew. The proxy goes by the address's path alone.
func streamIn(key string, q stream.Quality, mime string) string {
	tells := url.Values{}
	if q != "" && q != stream.QualityNormal {
		tells.Set("quality", string(q))
	}
	if stream.IsAAC(mime) {
		tells.Set("format", "aac")
	}
	if len(tells) == 0 {
		return streamURL(key)
	}
	return streamURL(key) + "?" + tells.Encode()
}

// errNoBetter is why a song goes on as it is once High was chosen: YouTube gave
// the account nothing, and everyone's audio is what plays, or worse than that.
var errNoBetter = errors.New("YouTube gave no better audio of it")

// AnotherQuality finds the audio of t, which plays as plays tells, in the
// quality the settings now ask for, as player.Qualities.
func (s playerServices) AnotherQuality(ctx context.Context, t media.Track, plays player.Source) (player.Source, bool, error) {
	a := s.a
	key, _, err := videoOf(plays.URL)
	if err != nil {
		return plays, false, nil
	}
	// stays is looked at again once the audio is found: the song may be kept by
	// then, or play elsewhere.
	stays := func() (bool, error) {
		held := a.cache.Has(key)
		switch {
		case a.cast.remote.Load(), a.Rooms().Listening(), a.downloads.Snapshot().HasVideo(key):
			return true, nil
		case held && !a.proxy.Low(key):
			// Everyone's audio, as YouTube refused the account's before.
			if a.cache.QualityOf(key) == stream.QualityNormal && a.resolver.WantsBest(key) {
				return true, errNoBetter
			}
			return true, nil
		case a.offline():
			return true, player.ErrOffline
		}
		return held && !a.playsBetter(), nil // over a metered connection the copy plays
	}
	if on, err := stays(); on {
		return plays, false, err
	}
	u, err := url.Parse(plays.URL)
	if err != nil {
		return plays, false, err
	}
	best := a.resolver.WantsBest(key)
	var found stream.Stream
	other := false
	for range 2 { // found again, past the way YouTube refused, as the proxy does
		if found, err = a.resolveStream(ctx, key); err != nil {
			return plays, false, err
		}
		if other, err = a.proxy.Another(ctx, u.Path, key, found); !errors.Is(err, stream.ErrRefused) {
			break
		}
	}
	switch {
	case err != nil:
		return plays, false, err
	case best && found.Quality != stream.QualityBest && !found.Live && (!other || u.Query().Get("quality") == string(stream.QualityBest)):
		return plays, false, errNoBetter
	case !other:
		return plays, false, nil
	}
	if on, err := stays(); on {
		return plays, false, err
	}
	videoID, _ := stream.SplitKey(key)
	src := playerSource((&Player{a}).found(PlaybackSource{Mode: PlaybackStream, Track: plays.Track}, videoID, found, false))
	switch {
	case a.cache.Has(stream.SurroundKey(key)):
		src.SurroundURL = surroundStreamURL(key) // data saver plays it too
	case src.SurroundURL == "" && !a.surroundAside(a.settings.Get()):
		src.SurroundURL = plays.SurroundURL // YouTube told of it since the song started
	}
	// In place of a copy too: one of what played may land any moment.
	a.proxy.PlayBetter(key, true)
	return src, true, nil
}
