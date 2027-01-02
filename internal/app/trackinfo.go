package app

// Track info (#342): what MixMusic knows of a track and of how it plays,
// as the dialog of Track info in a track's menu shows it. It reads the
// file a track plays from, and what the resolver and the engine hold of
// it, and asks no service.

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/sysproxy"
	"github.com/fzn0x/mixmusic/internal/tags"
	"github.com/fzn0x/mixmusic/locales"
)

// TrackPlays is what plays a track.
type TrackPlays string

const (
	// PlaysEngine plays it in MixMusic's own audio engine.
	PlaysEngine TrackPlays = "engine"
	// PlaysSpotify plays it in Spotify's own player, in MixMusic.
	PlaysSpotify TrackPlays = "spotify"
	// PlaysConnect plays it on a Spotify Connect device.
	PlaysConnect TrackPlays = "connect"
)

// FileKind is what the file a track plays from is.
type FileKind string

const (
	// FileMusic is a track's own file, of the music on this computer.
	FileMusic FileKind = "music"
	// FileDownload is the audio of its recording, downloaded.
	FileDownload FileKind = "download"
	// FileCache is the audio of its recording, which the offline cache
	// kept once it played to its end.
	FileCache FileKind = "cache"
	// FileOwn is a file of the music on this computer that plays for a
	// track of a service in place of its stream (#680): the one the user
	// chose, or the one that stood in for a stream that failed.
	FileOwn FileKind = "own"
)

// TrackInfo is what MixMusic knows of a track, and of how it plays.
type TrackInfo struct {
	// Plays is what plays it: Spotify's tracks play in Spotify's own
	// player while the settings ask for it, which tells MixMusic nothing
	// of their audio, and the rest in MixMusic's engine.
	Plays TrackPlays
	// Playing is set for the track that plays.
	Playing bool
	// Recording is the track of YouTube Music that plays for a Spotify
	// track, once MixMusic found it, or that its download holds.
	Recording *media.Track
	// File is the file its audio plays from, when one holds it: its own,
	// its download, or the offline cache's copy.
	File *TrackFile
	// Stream is YouTube's stream of its audio, when it plays from none of
	// those and MixMusic holds the one it found last.
	Stream *TrackStream
	// Server is the user's music server, of a track of theirs there.
	Server *TrackServer
	// Plugin is the source of music a plugin adds, of a track of it
	// (#918).
	Plugin *TrackPlugin
	// Share is the file of a network share it is, which it plays from
	// unless File is the offline cache's copy of it.
	Share *TrackShare
	// Radio is set for a radio station.
	Radio bool
	// Surround is set when it plays YouTube's 5.1 surround audio, as the
	// settings ask.
	Surround bool
	// AudioTrack is the audio track of its video it plays in, of a video of
	// several, once MixMusic knows them (#663).
	AudioTrack *player.AudioTrack
	// Engine is what MixMusic's audio engine plays of the track playing,
	// once it loaded it.
	Engine *audio.Loaded
	// Exclusive is how the engine plays on the output device while
	// Exclusive mode is on, or an ASIO driver is chosen (exclusive.go):
	// nil while neither is.
	Exclusive *Exclusive
	// LKFS is how loud YouTube measured its audio, when Measured: of a
	// file on this computer, how loud it is as LoudnessFrom tells (#923).
	LKFS     float64
	Measured bool
	// LoudnessFrom is where a file's loudness comes from: its ReplayGain
	// tags, its R128 tags, or MixMusic's measure, as localfiles names
	// them; "" for YouTube's measure.
	LoudnessFrom string
	// AlbumLevel is set while the track plays within its album, at its
	// album's loudness, AlbumLKFS, which Trim is of (#923).
	AlbumLevel bool
	AlbumLKFS  float64
	// Measuring is set for a file whose loudness isn't known yet, which
	// MixMusic measures as the settings ask.
	Measuring bool
	// EvenLoudness and Levelling tell whether the settings have Even
	// loudness and Volume levelling on, and Trim is the gain, in dB, Even
	// loudness plays the track at: less than 0 for a loud one, more for a
	// quiet one, by 6 dB at most, at LoudnessLevel, in LKFS: the level the
	// settings have it bring tracks to.
	EvenLoudness, Levelling bool
	Trim, LoudnessLevel     float64
}

// TrackShare is a file of a network share.
type TrackShare struct {
	// Size is its size, in bytes, as the last scan found it.
	Size int64
}

// TrackFile is a file a track plays from.
type TrackFile struct {
	Kind FileKind
	Path string
	// Size is its size, in bytes.
	Size int64
	// Quality is the quality a download came in, "" for another file, or
	// when it isn't known.
	Quality settings.Quality
	// Format is what it holds, as the engine reads it, unless Problem
	// tells why it can't.
	Format  audio.Format
	Problem string
	// Tags are the tags of a file of the music on this computer, without
	// its picture: of a track of a cue sheet, what the sheet tells.
	Tags *tags.Tags
	// Whole is how long the whole file plays, of a track that plays a part
	// of it, as one of a cue sheet: Format tells the track's length. 0 for
	// another track, or when the file doesn't tell.
	Whole time.Duration
}

// Bitrate is how many kbit/s the file holds in each second of its audio,
// on average, its tags and pictures among them: 0 when its length is
// unknown.
func (f TrackFile) Bitrate() float64 {
	return averageBitrate(f.Size, max(f.Whole, f.Format.Duration))
}

// averageBitrate is the kbit/s of size bytes that last d, 0 when d is unknown.
func averageBitrate(size int64, d time.Duration) float64 {
	if d <= 0 {
		return 0
	}
	return float64(size) * 8 / 1000 / d.Seconds()
}

// TrackStream is YouTube's stream of a track's audio.
type TrackStream struct {
	// Codec and Container name what it is, as people know them: "Opus"
	// and "WebM".
	Codec, Container string
	// Bitrate is in kbit/s, as YouTube tells it.
	Bitrate float64
	// Size is in bytes, 0 when unknown, as of a live stream.
	Size     int64
	Duration time.Duration
	Live     bool
	// Route is how MixMusic found it, and Command, of a run of yt-dlp, the
	// arguments it ran with, as yt-dlp's command line, without the file of
	// the user's session, tokens, or their home folder (stream.ShownArgs).
	Route   stream.Route
	Command string
	// AsAccount is set when it was asked for as the user's YouTube Music
	// account, and not signed out.
	AsAccount bool
	// URL is the address of the audio, which the engine plays through its
	// proxy. It stops working after a few hours, it is tied to the network
	// that asked for it, and it may carry that network's IP address: it is
	// never logged, and only shown to the user who copies it.
	URL string
	// Proxy is the proxy its audio comes through (#660), its scheme, host
	// and port without its sign-in; "" directly.
	Proxy string
}

// engineLoaded returns what MixMusic's audio engine plays, while the
// player plays in it: tests replace it.
var engineLoaded = func(a *App) (audio.Loaded, bool) {
	if a.goPlayer.Load() == nil || a.cast.remote.Load() {
		return audio.Loaded{}, false
	}
	e := a.nativeEngine()
	if e == nil {
		return audio.Loaded{}, false
	}
	return e.Loaded()
}

// TrackInfo tells what MixMusic knows of a track, and of how it plays:
// now is how it plays when it's the track that plays, nil otherwise. It
// reads the file the track plays from, and asks no service: of a track
// that didn't play, it may know no more than where it comes from.
func (p *Player) TrackInfo(ctx context.Context, t media.Track, now *player.Source) (TrackInfo, error) {
	return p.a.trackInfo(ctx, t, now, readTrackFile)
}

// fileReader tells of the file at path, which a track plays from, with its
// tags, when withTags: readTrackFile reads it, and sizedTrackFile, of what
// plays now, doesn't.
type fileReader func(kind FileKind, path string, withTags bool) *TrackFile

// trackInfo is TrackInfo, which tells of a file as read does.
func (a *App) trackInfo(ctx context.Context, t media.Track, now *player.Source, read fileReader) (TrackInfo, error) {
	st := a.settings.Get()
	info := TrackInfo{Plays: PlaysEngine, Playing: now != nil, EvenLoudness: st.Loudness, Levelling: st.Normalize,
		LoudnessLevel: float64(st.LoudnessLevel), Radio: t.Source == media.SourceRadio}
	if t.Source == media.SourceFile && localfiles.IsShareTrack(t.ID) {
		// A file of a network share streams from it, unless the offline
		// cache holds it (#925).
		e, known := a.shareEntry(t.ID)
		if known && a.cache != nil {
			if p, _, ok := a.cache.Find(shareCacheKey(e)); ok {
				info.File = read(FileCache, p, true)
			}
		}
		info.Share = &TrackShare{Size: e.Size}
		info.engine(a, now)
		return info, ctx.Err()
	}
	if path, n, ok := localfiles.PartOf(t.ID); ok {
		info.File = a.partFile(path, n, read)
		info.fileLoudness(a, path)
		info.engine(a, now)
		return info, ctx.Err()
	}
	if t.Source == media.SourceFile {
		path, ok := a.localFiles.FileOf(t.ID)
		if !ok {
			return TrackInfo{}, wordedLater("not a file of this computer: "+t.ID, locales.TrackInfoFileNotFound, nil)
		}
		info.File = read(FileMusic, path, true)
		info.fileLoudness(a, path)
		info.engine(a, now)
		return info, ctx.Err()
	}
	if t.Source.FromPlugin() && a.pluginTrackInfo(t, now, &info, read) {
		return info, ctx.Err()
	}
	if t.Source == media.SourceServer {
		return a.sourcedTrackInfo(t, now, info, read), ctx.Err()
	}
	if path, ok := a.ownPath(t, now); ok {
		info.File = read(FileOwn, path, true)
		info.fileLoudness(a, path)
		info.engine(a, now)
		return info, ctx.Err()
	}
	if plays, ok := spotifyPlayer(t, a.sessionSettings(st), now); ok {
		info.Plays = plays
		return info, nil
	}
	rec, video := recordingOf(a, t, now)
	if rec.ID != "" && rec.ID != t.ID {
		info.Recording = &rec
	}
	if video == "" {
		return info, nil
	}
	info.Surround = now != nil && st.Surround && now.SurroundURL != ""
	if _, surround, ok := enginePlays(a, now); ok {
		// It plays its stereo audio until its 5.1 is ready, and when that
		// fails.
		info.Surround = surround
	}
	// Of the audio track it plays in, at its audio key (#663).
	plays := a.audioKeyOf(t, now, video)
	info.AudioTrack = a.audioTrackOf(now, plays)
	key := plays
	if info.Surround {
		key = stream.SurroundKey(plays)
	}
	// What plays of a video, as the proxy serves it: its download, which
	// holds its stereo audio, else the cache's copy, else its stream. A
	// track that started with the stream found signed out plays that to
	// its end, from YouTube (#955).
	signedOut := now != nil && strings.HasSuffix(now.URL, stream.SignedOutSuffix)
	if path, ok := a.downloads.Snapshot().VideoFile(plays); ok && !info.Surround && !signedOut {
		info.File = read(FileDownload, path, false)
		if k, ok := a.downloads.Lookup(t.ID); ok && k.Path == path && info.File != nil {
			info.File.Quality = settings.Quality(k.Quality())
		}
	} else if path, ok := a.copyOf(key, info.Surround); ok && !signedOut {
		info.File = read(FileCache, path, false)
	} else {
		known := a.resolver.Known
		switch {
		case signedOut:
			known = a.resolver.KnownSignedOut
		case info.Surround:
			known = a.resolver.KnownSurround
		}
		if s, ok := known(plays); ok {
			info.Stream = trackStream(s)
		}
	}
	if lkfs, ok := a.loudness.lkfs(plays); ok {
		info.LKFS, info.Measured = lkfs, true
		if info.EvenLoudness {
			info.Trim = audio.LoudnessTrim(lkfs, info.LoudnessLevel)
		}
	}
	info.engine(a, now)
	return info, ctx.Err()
}

// spotifyPlayer tells whether Spotify's own player plays a track, and
// which: the track playing, as now tells, or else a track of Spotify,
// while the settings ask for Spotify to play its tracks.
func spotifyPlayer(t media.Track, st settings.Settings, now *player.Source) (TrackPlays, bool) {
	if now != nil {
		switch now.Mode {
		case player.ModeConnect:
			return PlaysConnect, true
		case player.ModeSpotify:
			return PlaysSpotify, true
		}
		return "", false
	}
	if t.Source != media.SourceSpotify {
		return "", false
	}
	switch {
	case st.SpotifyPlays() == settings.SpotifyPlaybackConnect:
		return PlaysConnect, true
	case st.SpotifyPlays() == settings.SpotifyPlaybackHere && spotifyPlaysHere,
		st.SpotifyPlays() == settings.SpotifyPlaybackSoloist && soloistRunsHere():
		return PlaysSpotify, true
	}
	return "", false
}

// recordingOf returns the track of YouTube Music that plays for t, and
// its video's ID, when MixMusic knows it: the one that plays, as now
// tells, else the one its download holds, else of a Spotify track, the
// one found for it before.
func recordingOf(a *App, t media.Track, now *player.Source) (media.Track, string) {
	rec := t
	switch k, ok := a.downloads.Lookup(t.ID); {
	case now != nil && now.Track.ID != "":
		rec = now.Track
	case ok:
		rec = k.Track
	case t.Source == media.SourceSpotify:
		found, ok := a.matcher.Matched(t)
		if !ok {
			return media.Track{}, ""
		}
		rec = found
	}
	source, video, err := media.ParseID(rec.ID)
	if err != nil || source != media.SourceYouTube || !stream.ValidVideoID(video) {
		return media.Track{}, ""
	}
	return rec, video
}

// enginePlays returns what the engine plays of the track playing, as now
// tells it plays, and whether that is its 5.1 surround audio: ok is false
// while the engine has another track, or none.
func enginePlays(a *App, now *player.Source) (l audio.Loaded, surround, ok bool) {
	if now == nil || now.Mode != player.ModeStream {
		return audio.Loaded{}, false, false
	}
	if l, ok = engineLoaded(a); !ok {
		return audio.Loaded{}, false, false
	}
	surround, ok = now.PlaysAs(l.URL)
	return l, surround, ok
}

// engine adds what the engine plays of the track playing, as now tells
// it plays: its loudness as the engine plays it too.
func (info *TrackInfo) engine(a *App, now *player.Source) {
	l, surround, ok := enginePlays(a, now)
	if !ok {
		return
	}
	info.Engine = &l
	if x := (&Player{a}).Exclusive(); x.On {
		info.Exclusive = &x
	}
	info.Surround = surround
	info.EvenLoudness, info.Levelling, info.LoudnessLevel = l.EvenLoudness, l.Levelling, l.Level
	switch {
	case l.Album:
		// The track's own loudness stays as the index tells it.
		info.AlbumLevel, info.AlbumLKFS = true, l.LKFS
	case l.Measured:
		info.LKFS, info.Measured = l.LKFS, true
	default:
		info.Measured = false
	}
	if info.Measured {
		info.Measuring = false
	}
	info.Trim = l.Trim
}

// fileLoudness adds how loud the file at path is, a file on this computer
// the track plays from, as the index knows it (fileloudness.go), and the
// trim Even loudness plays it at, from its own loudness.
func (info *TrackInfo) fileLoudness(a *App, path string) {
	l, ok, measuring := a.fileLoudnessOf(path)
	info.Measuring = measuring
	if !ok {
		return
	}
	info.LKFS, info.Measured, info.LoudnessFrom = l.Track, true, l.From
	if info.EvenLoudness {
		info.Trim = audio.LoudnessTrim(l.Track, info.LoudnessLevel)
	}
}

// partFile is the file at path, as read reads it, that track n of its cue
// sheet plays a part of: with the track's length, and what the sheet tells
// for its tags.
func (a *App) partFile(path string, n int, read fileReader) *TrackFile {
	f := read(FileMusic, path, true)
	id := localfiles.PartID(path, n)
	t, ok := a.localFiles.PartTrack(id)
	if !ok {
		return f
	}
	e, _ := a.localFiles.EntryOf(path)
	f.Whole = time.Duration(e.DurationMs) * time.Millisecond
	if f.Format.Duration > 0 {
		f.Whole = f.Format.Duration
	}
	f.Format.Duration = time.Duration(t.DurationMs) * time.Millisecond
	if f.Tags != nil {
		tg := tags.Tags{Title: t.Title, Track: t.TrackNumber, Disc: t.DiscNumber, AlbumArtists: e.AlbumArtists,
			Year: e.Year, Genre: cmp.Or(e.Genre, f.Tags.Genre), Explicit: t.Explicit, Gain: f.Tags.Gain}
		for _, ar := range t.Artists {
			tg.Artists = append(tg.Artists, ar.Name)
		}
		if t.Album != nil {
			tg.Album = t.Album.Name
		}
		f.Tags = &tg
	}
	return f
}

// readTrackFile reads a file a track plays from: its size, what it holds,
// and its tags, when withTags.
func readTrackFile(kind FileKind, path string, withTags bool) *TrackFile {
	tf := &TrackFile{Kind: kind, Path: path}
	f, err := os.Open(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		tf.Problem = locales.TrackInfoFileNotFound()
		return tf
	case err != nil:
		tf.Problem = locales.TrackInfoCantRead()
		return tf
	}
	defer f.Close()
	if fi, err := f.Stat(); err == nil {
		tf.Size = fi.Size()
	}
	if tf.Format, err = audio.Inspect(f); err != nil {
		tf.Problem = locales.TrackInfoCantPlay()
		if !errors.Is(err, audio.ErrCantPlay) {
			tf.Problem = locales.TrackInfoCantRead()
		}
	}
	if withTags {
		if tg, err := tags.Read(f); err == nil {
			tg.Picture = nil
			tf.Tags = &tg
		}
	}
	return tf
}

// trackStream is what Track info tells of a stream, in the words people
// know its codec and its file by.
func trackStream(s stream.Stream) *TrackStream {
	ts := &TrackStream{Codec: codecName(s.Codec), Container: containerName(s.MimeType), Bitrate: s.Bitrate,
		Size: s.Size, Duration: s.Duration, Live: s.Live, Route: s.Route, AsAccount: s.AsAccount, URL: s.URL}
	if s.URL != "" {
		ts.Proxy = sysproxy.Through(s.URL)
	}
	if len(s.Args) > 0 {
		ts.Command = shellLine(append([]string{"yt-dlp"}, stream.ShownArgs(s.Args)...))
	}
	if s.Live && ts.Container == "" {
		// The packed audio of HLS.
		ts.Codec, ts.Container = "AAC", "ADTS"
	}
	return ts
}

// shellLine writes words as a command line: those with a space, a
// semicolon or a quote in double quotes.
func shellLine(words []string) string {
	parts := make([]string, len(words))
	for i, w := range words {
		if w == "" || strings.ContainsAny(w, " \t;&|<>\"'") {
			w = `"` + strings.ReplaceAll(w, `"`, `\"`) + `"`
		}
		parts[i] = w
	}
	return strings.Join(parts, " ")
}

// codecName names a codec as yt-dlp and YouTube's player API name it, as
// "opus" or "mp4a.40.2": "Opus" or "AAC".
func codecName(c string) string {
	switch {
	case c == "opus":
		return "Opus"
	case c == "ac-3":
		return "AC-3"
	case c == "ec-3":
		return "E-AC-3"
	case strings.HasPrefix(c, "mp4a"):
		return "AAC"
	}
	return c
}

// containerName names the kind of file of a content type, as
// `audio/webm; codecs="opus"`: "WebM", or "MP4".
func containerName(mime string) string {
	switch {
	case strings.HasPrefix(mime, "audio/webm"):
		return "WebM"
	case strings.HasPrefix(mime, "audio/mp4"):
		return "MP4"
	}
	return ""
}
