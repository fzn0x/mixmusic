package app

// The streams of the tracks a cast device queues ahead of their turn
// (castqueue.go), found without the network, as the player would play them
// (PrepareStream): their addresses are the cast server's, as the track
// cast's is, and their audio is found only as the device fetches it, so
// that a queued track can't expire.

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// castMatchTimeout bounds finding the recording on YouTube Music of a
// Spotify track queued ahead.
const castMatchTimeout = 30 * time.Second

// castAhead returns how out finds the address of the stream of a track its
// device queues ahead, as the player plays it: a song on this computer
// from its file; a YouTube Music track, or a Spotify track from its
// recording there, from the proxy, in 5.1 where the settings ask for it
// and it's known to have some; and a track of the user's music server once
// the server told of its file (castSourcedAhead). A live stream, a Spotify
// episode, and a Spotify track whose recording isn't found yet don't cast
// ahead: the recording is looked for then, and the device's queue brought in
// line once it's found. Nor does a track that can't play while the network
// is gone.
func (a *App) castAhead(out *castOut) func(t media.Track) (string, bool) {
	look := &castLook{failed: map[string]time.Time{}}
	var mu sync.Mutex
	looking := map[string]bool{}
	return func(t media.Track) (string, bool) {
		switch t.Source {
		case media.SourceFile:
			return a.castFileAhead(t)
		case media.SourceServer:
			return a.castSourcedAhead(out, look, t)
		case media.SourceYouTube, media.SourceSpotify:
		default:
			return "", false
		}
		if t.IsEpisode() && t.Source == media.SourceSpotify || a.offline() && !a.playsOffline(t) {
			return "", false
		}
		if k, ok := a.downloads.Lookup(t.ID); ok {
			// A download plays in stereo.
			return streamURL(k.Audio), true
		}
		yt, ok := playerServices{a}.KnownRecording(t)
		if !ok {
			mu.Lock()
			look := !looking[t.ID] && !a.offline() && a.matcher != nil
			looking[t.ID] = true
			mu.Unlock()
			if look {
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), castMatchTimeout)
					defer cancel()
					if _, err := a.matcher.Match(ctx, t); err == nil {
						out.syncSoon()
					}
				}()
			}
			return "", false
		}
		_, videoID, err := media.ParseID(yt.ID)
		if err != nil || !stream.ValidVideoID(videoID) {
			return "", false
		}
		// In the settings' Audio language: the track held or found of it,
		// else the stream the proxy finds in it.
		key := videoID
		if want := a.audioLanguage(); want != "" {
			if key, ok = a.heldKey(videoID, want); !ok {
				key = stream.AudioKey(videoID, want)
			}
		}
		fresh := a.resolver.Fresh(key)
		if fresh && a.resolver.Live(key) {
			return "", false
		}
		if a.settings.Get().Surround && a.knownSurround(key, fresh) {
			return schemeURL(streamScheme) + strings.TrimPrefix(stream.SurroundPath(key), "/"), true
		}
		return streamURL(key), true
	}
}

// castSame reports whether the stream at rawURL, as the player plays it, is
// the one castAhead gave as handed, by the settings' Audio language, when its
// track wasn't found yet: one in the language, of a region of it, as es-419,
// or the original of a video with none. The stream found signed out, which a
// track starts with while the account's is still looked for, is one as well.
func (a *App) castSame(handed, rawURL string) bool {
	videoID, want := stream.SplitKey(castKey(handed))
	if want == "" {
		return false
	}
	if strings.HasSuffix(streamKey(rawURL), stream.SignedOutSuffix) {
		s, ok := a.resolver.KnownSignedOut(castKey(handed))
		return ok && stream.AudioKey(videoID, s.Track) == castKey(rawURL)
	}
	key, ok := a.heldKey(videoID, want)
	return ok && key == castKey(rawURL)
}

// knownSurround reports whether MixMusic knows, without the network, that
// YouTube has 5.1 audio of the video to play: it holds some, or found its
// stream, fresh, with some, which data saver sets aside.
func (a *App) knownSurround(videoID string, fresh bool) bool {
	if a.cache.Has(stream.SurroundKey(videoID)) {
		return true
	}
	if !fresh || a.surroundAside(a.settings.Get()) {
		return false
	}
	// Resolve gives what it found at once.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	s, err := a.resolver.Resolve(ctx, videoID)
	return err == nil && s.Surround != nil
}

// castFileAhead returns the address of the file of t, a song on this
// computer, as prepareFile gives it, while the index holds it.
func (a *App) castFileAhead(t media.Track) (string, bool) {
	if a.localFiles == nil {
		return "", false
	}
	path, ok := a.localFiles.FileOf(t.ID)
	if !ok {
		return "", false
	}
	_, native, err := media.ParseID(localfiles.TrackID(path))
	if err != nil {
		return "", false
	}
	return schemeURL(streamScheme) + "file/" + native, true
}
