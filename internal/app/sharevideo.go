package app

import (
	"context"
	"errors"
	"io"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/sharevideo"
	"github.com/fzn0x/mixmusic/internal/store"
)

// ErrNoSongAudio is returned for a song whose audio MixMusic has no way to
// cut stretches of: one of a plugin's, or a Spotify song it found no
// YouTube Music match of yet.
var ErrNoSongAudio = errors.New("app: no audio of this song to cut")

// LyricsVideoAudio writes the stretches of the audio of t, back to back,
// to w as a WAV (sharevideo.WriteAudio), for a video of its lyrics
// (#1378): a file on this computer as it is, else the YouTube Music song
// of t or of its match, from its download when it has one, else from
// YouTube, reading only the stretches.
func (p *Player) LyricsVideoAudio(ctx context.Context, t media.Track, stretches []sharevideo.Stretch, w io.WriteSeeker) error {
	src, err := p.a.songAudio(ctx, t)
	if err != nil {
		return err
	}
	defer src.Close()
	s, err := audio.OpenStretches(src)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	return sharevideo.WriteAudio(w, s, audio.Rate, stretches)
}

// FFmpeg returns the path of the ffmpeg that makes videos of lyrics: the
// user's own, the one MixMusic downloaded, or the system's.
func (a *App) FFmpeg() (string, error) { return a.tools.FFmpeg() }

// songAudio opens the audio of the song t: its file, or its YouTube Music
// song's, as LyricsVideoAudio says.
func (a *App) songAudio(ctx context.Context, t media.Track) (io.ReadSeekCloser, error) {
	if t.Source == media.SourceFile {
		path, ok := localfiles.PathOf(t.ID)
		if !ok {
			return nil, ErrNoSongAudio
		}
		return store.OpenShared(path)
	}
	yt, ok := a.matcher.Matched(t)
	if !ok || yt.Source != media.SourceYouTube || a.proxy == nil {
		return nil, ErrNoSongAudio
	}
	_, videoID, err := media.ParseID(yt.ID)
	if err != nil {
		return nil, ErrNoSongAudio
	}
	if f, err := a.proxy.Downloaded(videoID); err == nil {
		return f, nil
	}
	return a.proxy.OpenRanges(ctx, videoID)
}

// InstallFFmpeg downloads the ffmpeg that makes videos of lyrics, telling
// progress how far its download went.
func (a *App) InstallFFmpeg(ctx context.Context, progress func(done, total int64)) error {
	return a.tools.InstallFFmpeg(ctx, progress)
}

// FFmpegDownload tells the site InstallFFmpeg downloads ffmpeg from, and
// its size in bytes; false on a computer it has no build for.
func (a *App) FFmpegDownload() (site string, size int64, ok bool) { return a.tools.FFmpegDownload() }
