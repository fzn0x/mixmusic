package app

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/soloist"
)

// TestAudioQualityWords tells every kind of audio in a few words, and in
// full (#1605).
func TestAudioQualityWords(t *testing.T) {
	engine := func(f audio.Format) *audio.Loaded { return &audio.Loaded{Ready: true, Format: f} }
	opus := audio.Format{Container: "WebM", Codec: "Opus", SampleRate: 48000, Channels: 2}
	aac := audio.Format{Container: "MP4", Codec: "AAC", SampleRate: 44100, Channels: 2}
	// file is a file of the size kbps makes of 100 seconds.
	file := func(kind FileKind, kbps int64, f audio.Format) *TrackFile {
		f.Duration = 100 * time.Second
		return &TrackFile{Kind: kind, Size: kbps * 1000 / 8 * 100, Format: f}
	}
	cases := []struct {
		name        string
		info        TrackInfo
		from        AudioFrom
		short, long string
	}{
		{"nothing known", TrackInfo{Plays: PlaysEngine}, FromStream, "", ""},
		{"YouTube Music, Opus", TrackInfo{Plays: PlaysEngine, Stream: &TrackStream{Codec: "Opus", Container: "WebM", Bitrate: 131.2}, Engine: engine(opus)},
			FromStream, "Opus 130 kbit/s", "Opus, 131 kbit/s, 48 kHz, stereo"},
		{"YouTube Music, Opus, not opened yet", TrackInfo{Plays: PlaysEngine, Stream: &TrackStream{Codec: "Opus", Container: "WebM", Bitrate: 131.2}},
			FromStream, "Opus 130 kbit/s", "Opus, 131 kbit/s"},
		{"YouTube Music, AAC", TrackInfo{Plays: PlaysEngine, Stream: &TrackStream{Codec: "AAC", Container: "MP4", Bitrate: 129.5}, Engine: engine(aac)},
			FromStream, "AAC 130 kbit/s", "AAC, 130 kbit/s, 44.1 kHz, stereo"},
		{"YouTube, 5.1", TrackInfo{Plays: PlaysEngine, Surround: true, Stream: &TrackStream{Codec: "E-AC-3", Container: "MP4", Bitrate: 384},
			Engine: engine(audio.Format{Container: "MP4", Codec: "E-AC-3", SampleRate: 48000, Channels: 6})},
			FromStream, "5.1 E-AC-3", "5.1 surround, E-AC-3, 384 kbit/s"},
		{"a download", TrackInfo{Plays: PlaysEngine, File: file(FileDownload, 128, opus)},
			FromDownload, "Opus 130 kbit/s", "Opus, 128 kbit/s, 48 kHz, stereo"},
		{"the offline cache", TrackInfo{Plays: PlaysEngine, File: file(FileCache, 52, opus)},
			FromCache, "Opus 50 kbit/s", "Opus, 52 kbit/s, 48 kHz, stereo"},
		{"FLAC", TrackInfo{Plays: PlaysEngine, File: file(FileMusic, 900, audio.Format{Container: "FLAC", Codec: "FLAC", SampleRate: 44100, BitDepth: 16, Channels: 2})},
			FromFile, "Lossless", "FLAC, 16-bit, 44.1 kHz"},
		{"ALAC at 48 kHz", TrackInfo{Plays: PlaysEngine, File: file(FileMusic, 1500, audio.Format{Container: "MP4", Codec: "ALAC", SampleRate: 48000, BitDepth: 24, Channels: 2})},
			FromFile, "Lossless", "ALAC, 24-bit, 48 kHz"},
		{"FLAC at 96 kHz", TrackInfo{Plays: PlaysEngine, File: file(FileMusic, 3000, audio.Format{Container: "FLAC", Codec: "FLAC", SampleRate: 96000, BitDepth: 24, Channels: 2})},
			FromFile, "Lossless 24/96", "FLAC, 24-bit, 96 kHz"},
		{"WAV of floating point", TrackInfo{Plays: PlaysEngine, File: file(FileMusic, 11000, audio.Format{Container: "WAV", Codec: "PCM", SampleRate: 176400, BitDepth: 32, Float: true, Channels: 2})},
			FromFile, "Lossless 32/176.4", "PCM, 32-bit floating point, 176.4 kHz"},
		{"MP3 with a picture in its tags", TrackInfo{Plays: PlaysEngine, File: file(FileMusic, 324, audio.Format{Container: "MP3", Codec: "MP3", SampleRate: 44100, Channels: 2})},
			FromFile, "MP3 320 kbit/s", "MP3, 324 kbit/s, 44.1 kHz, stereo"},
		{"MP3 of a bitrate that changes", TrackInfo{Plays: PlaysEngine, File: file(FileMusic, 243, audio.Format{Container: "MP3", Codec: "MP3", SampleRate: 44100, Channels: 1})},
			FromFile, "MP3 240 kbit/s", "MP3, 243 kbit/s, 44.1 kHz, mono"},
		{"a file of this computer for a stream", TrackInfo{Plays: PlaysEngine, File: file(FileOwn, 128, audio.Format{Container: "MP3", Codec: "MP3", SampleRate: 44100, Channels: 2})},
			FromFile, "MP3 128 kbit/s", "MP3, 128 kbit/s, 44.1 kHz, stereo"},
		{"a file of a network share", TrackInfo{Plays: PlaysEngine, Share: &TrackShare{Size: 324 * 1000 / 8 * 100},
			Engine: engine(audio.Format{Container: "MP3", Codec: "MP3", SampleRate: 44100, Channels: 2, Duration: 100 * time.Second})},
			FromFile, "MP3 320 kbit/s", "MP3, 324 kbit/s, 44.1 kHz, stereo"},
		{"a file of a network share, not opened yet", TrackInfo{Plays: PlaysEngine, Share: &TrackShare{Size: 4_000_000}}, FromFile, "", ""},
		{"a share's MP3 from the offline cache", TrackInfo{Plays: PlaysEngine, File: file(FileCache, 128, audio.Format{Container: "MP3", Codec: "MP3", SampleRate: 44100, Channels: 2})},
			FromCache, "MP3 128 kbit/s", "MP3, 128 kbit/s, 44.1 kHz, stereo"},
		{"a share's AAC from the offline cache", TrackInfo{Plays: PlaysEngine, Share: &TrackShare{Size: 1}, File: file(FileCache, 260, aac)},
			FromCache, "AAC 256 kbit/s", "AAC, 260 kbit/s, 44.1 kHz, stereo"},
		{"a server's AAC from the offline cache", TrackInfo{Plays: PlaysEngine, Server: &TrackServer{Found: true, Original: true}, File: file(FileCache, 260, aac)},
			FromCache, "AAC 256 kbit/s", "AAC, 260 kbit/s, 44.1 kHz, stereo"},
		{"YouTube Music's AAC from the offline cache", TrackInfo{Plays: PlaysEngine, File: file(FileCache, 129, aac)},
			FromCache, "AAC 130 kbit/s", "AAC, 129 kbit/s, 44.1 kHz, stereo"},
		{"a radio station", TrackInfo{Plays: PlaysEngine, Radio: true, Engine: engine(audio.Format{Container: "ADTS", Codec: "AAC", SampleRate: 44100, Channels: 2})},
			FromRadio, "AAC", "AAC, 44.1 kHz, stereo"},
		{"a server's file", TrackInfo{Plays: PlaysEngine, Server: &TrackServer{Found: true, Original: true, Format: "flac", Bitrate: 912, SampleRate: 44100}},
			FromServer, "Lossless", "FLAC, 44.1 kHz"},
		{"a server's smaller copy", TrackInfo{Plays: PlaysEngine, Server: &TrackServer{Found: true, Format: "opus", Bitrate: 128}, Engine: engine(opus)},
			FromServer, "Opus 128 kbit/s", "Opus, 128 kbit/s, 48 kHz, stereo, a smaller copy from your server"},
		{"a plugin's source", TrackInfo{Plays: PlaysEngine, Plugin: &TrackPlugin{Found: true, Format: "mp3", Bitrate: 192, SampleRate: 44100}},
			FromPlugin, "MP3 192 kbit/s", "MP3, 192 kbit/s, 44.1 kHz"},
		{"Spotify's web player", TrackInfo{Plays: PlaysSpotify, Stream: &TrackStream{Codec: "Opus", Bitrate: 160}},
			FromSpotify, "Spotify", "Spotify tells MixMusic nothing of its audio"},
		{"a Spotify device", TrackInfo{Plays: PlaysConnect},
			FromSpotify, "Spotify", "Spotify tells MixMusic nothing of its audio"},
		{"Spotify Soloist, lossless", TrackInfo{Plays: PlaysSpotify, Heard: SpotifyHeard{Tier: TierLossless, BitDepth: 24}},
			FromSpotify, "Lossless", "Lossless, 24-bit"},
		{"Spotify Soloist, high", TrackInfo{Plays: PlaysSpotify, Heard: SpotifyHeard{Tier: TierHigh}},
			FromSpotify, "High", "High"},
	}
	for _, c := range cases {
		q := QualityOf(c.info)
		if q.From != c.from || q.Short() != c.short || q.Long() != c.long {
			t.Errorf("%s: from %s, %q, %q, want %s, %q, %q", c.name, q.From, q.Short(), q.Long(), c.from, c.short, c.long)
		}
	}
	for _, c := range []struct {
		name        string
		q           AudioQuality
		short, long string
	}{
		{"a cast device", AudioQuality{Device: "Kitchen"}, "On Kitchen", "Kitchen chooses the quality"},
		{"Low, of Spotify", AudioQuality{From: FromSpotify, Tier: TierLow}, "Low", "Low"},
		{"Normal, of Spotify", AudioQuality{From: FromSpotify, Tier: TierNormal}, "Normal", "Normal"},
		{"High, of Spotify", AudioQuality{From: FromSpotify, Tier: TierHigh}, "High", "High"},
		{"Very high, of Spotify", AudioQuality{From: FromSpotify, Tier: TierVeryHigh}, "Very high", "Very high"},
		{"Lossless, of Spotify", AudioQuality{From: FromSpotify, Tier: TierLossless, BitDepth: 24}, "Lossless", "Lossless, 24-bit"},
	} {
		if c.q.Short() != c.short || c.q.Long() != c.long {
			t.Errorf("%s: %q, %q, want %q, %q", c.name, c.q.Short(), c.q.Long(), c.short, c.long)
		}
	}
}

// TestHeardOf reads the tier Spotify Soloist names, and the bits of a
// lossless source alone: a tier it names that MixMusic doesn't know, or
// "unknown", tells nothing (#1951).
func TestHeardOf(t *testing.T) {
	for _, c := range []struct {
		quality string
		bits    int
		want    SpotifyHeard
	}{
		{"low", 0, SpotifyHeard{Tier: TierLow}},
		{"normal", 0, SpotifyHeard{Tier: TierNormal}},
		{"high", 16, SpotifyHeard{Tier: TierHigh}},
		{"very_high", 0, SpotifyHeard{Tier: TierVeryHigh}},
		{"lossless", 24, SpotifyHeard{Tier: TierLossless, BitDepth: 24}},
		{"lossless", 0, SpotifyHeard{Tier: TierLossless}},
		{"unknown", 16, SpotifyHeard{}},
		{"", 0, SpotifyHeard{}},
		{"hifi", 24, SpotifyHeard{}},
	} {
		if got := heardOf(soloist.State{Quality: c.quality, BitDepth: c.bits}); got != c.want {
			t.Errorf("%q, %d bits: %+v, want %+v", c.quality, c.bits, got, c.want)
		}
	}
}
