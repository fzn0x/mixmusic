package app

// Audio tracks (#663): a video with several audio tracks, as dubs, plays
// in the one the user chose for the entry that plays, or else in the
// settings' Audio language when it has one in it, else in its original.
// Its address, and so what the proxy serves, the cache keeps and the
// engine opens, is the audio key of the track that plays
// (stream.AudioKey): the video's ID for its original, as every track's
// was before.

import (
	"context"
	"net/url"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// wantedTrack returns the audio track a video plays in, as the context of
// Prepare asks: the one the user chose for the entry
// (player.ChosenAudioTrack), "" for its original, else the settings'
// Audio language.
func (a *App) wantedTrack(ctx context.Context) string {
	if want, ok := player.ChosenAudioTrack(ctx); ok {
		return want
	}
	return a.audioLanguage()
}

// audioLanguage is the settings' Audio language, which downloads take as
// they are added: "" while the app has no settings, as in tests.
func (a *App) audioLanguage() string {
	if a.settings == nil {
		return ""
	}
	return a.settings.Get().AudioLanguage
}

// downloadPlays reports whether a track's download, of the audio key key,
// plays for it: but in another audio track than the one the user chose for
// the entry, while the network answers, which plays from what else holds
// it, or its stream.
func (a *App) downloadPlays(ctx context.Context, key string) bool {
	want, chosen := player.ChosenAudioTrack(ctx)
	if !chosen || a.offline() {
		return true
	}
	_, track := stream.SplitKey(key)
	return track == want
}

// heldKey returns the audio key a video plays in when want, a track or a
// language, is asked for, as MixMusic knows it without the network: of
// the track the resolver found of it, while it holds that stream, else of
// one a download or the cache holds, else its original, when that is what the
// resolver found; false when it knows none.
func (a *App) heldKey(videoID, want string) (string, bool) {
	wantKey := stream.AudioKey(videoID, want)
	s, known := a.resolver.Known(wantKey)
	if known && s.Track != "" {
		return stream.AudioKey(videoID, s.Track), true
	}
	if a.downloads.Snapshot().HasVideo(wantKey) {
		return wantKey, true
	}
	if key, ok := a.cache.FindTrack(videoID, want); ok {
		return key, true
	}
	return videoID, known
}

// trackKey returns the audio key a video plays in when want is asked for:
// what heldKey knows, else, while the network answers, of the track
// YouTube has, asked for up to surroundWait when the video's original
// audio is held, which plays if the answer doesn't come by then, as with
// 5.1 audio. A video with no track in want plays its original, at its ID.
// Of one held, and nothing else, the key asked for is the answer: the
// stream found of it tells the very track.
func (a *App) trackKey(ctx context.Context, videoID, want string) string {
	if key, ok := a.heldKey(videoID, want); ok {
		return key
	}
	held := a.downloads.Snapshot().HasVideo(videoID) || a.cache.Has(videoID) || a.cache.Has(stream.SurroundKey(videoID))
	switch {
	case a.offline():
		return videoID
	case held:
		ask, cancel := context.WithTimeout(ctx, surroundWait)
		defer cancel()
		if s, err := a.resolveStream(ask, stream.AudioKey(videoID, want)); err == nil {
			return stream.AudioKey(videoID, s.Track)
		}
		return videoID
	}
	return stream.AudioKey(videoID, want)
}

// withTracks gives src the audio tracks of the video of s, a stream found
// of it, when it has several, and the one that plays.
func withTracks(src *PlaybackSource, s stream.Stream) {
	if len(s.Tracks) < 2 {
		return
	}
	src.AudioTracks = make([]player.AudioTrack, len(s.Tracks))
	for i, t := range s.Tracks {
		src.AudioTracks[i] = player.AudioTrack{ID: t.ID, Kind: string(t.Kind), Name: t.Name}
	}
	// The original comes first.
	src.AudioTrack = s.Track
	if src.AudioTrack == "" {
		src.AudioTrack = s.Tracks[0].ID
	}
}

// audioKeyOf returns the audio key of what plays of video for t, as Track
// info reads it: of the track that plays, as now's address tells, else of
// its download, else of the video's original audio.
func (a *App) audioKeyOf(t media.Track, now *player.Source, video string) string {
	if now != nil {
		if u, err := url.Parse(now.URL); err == nil {
			key, _ := strings.CutPrefix(u.Path, stream.Path(""))
			key, _, _ = strings.Cut(key, "/")
			if id, _ := stream.SplitKey(key); id == video && stream.ValidKey(key) {
				return key
			}
		}
		return video
	}
	if k, ok := a.downloads.Lookup(t.ID); ok && k.Video == video {
		return k.Audio
	}
	return video
}

// audioTrackOf returns the audio track of the audio of key that plays, as
// now tells, or else as the resolver holds its stream: nil of a video of
// one, or whose tracks MixMusic doesn't know.
func (a *App) audioTrackOf(now *player.Source, key string) *player.AudioTrack {
	var src PlaybackSource
	switch {
	case now != nil:
		src.AudioTracks, src.AudioTrack = now.AudioTracks, now.AudioTrack
	default:
		a.knownTracks(&src, key)
	}
	for _, t := range src.AudioTracks {
		if t.ID == src.AudioTrack && len(src.AudioTracks) > 1 {
			return &t
		}
	}
	return nil
}

// knownTracks gives src the audio tracks of the video of key, as
// withTracks does, when the resolver holds its stream.
func (a *App) knownTracks(src *PlaybackSource, key string) {
	if s, ok := a.resolver.Known(key); ok {
		withTracks(src, s)
	}
}
