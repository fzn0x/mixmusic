package app

import (
	"math"
	"strconv"
	"strings"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/soloist"
	"github.com/fzn0x/mixmusic/locales"
)

// The quality of an audio, in the words MixMusic tells it by everywhere
// (#1605): Track info, the Discord status, and what shows of the track
// that plays (nowquality.go). No logo of a format or a maker is in them:
// those take a licence.

// AudioFrom is where an audio comes from.
type AudioFrom string

const (
	// FromStream is YouTube's stream.
	FromStream AudioFrom = "stream"
	// FromDownload is a track's download, and FromCache the offline
	// cache's copy.
	FromDownload AudioFrom = "download"
	FromCache    AudioFrom = "cache"
	// FromFile is a file of the music on this computer, or of a network
	// share.
	FromFile AudioFrom = "file"
	// FromServer is the user's music server, FromPlugin a plugin's source
	// of music, and FromRadio a radio station.
	FromServer AudioFrom = "server"
	FromPlugin AudioFrom = "plugin"
	FromRadio  AudioFrom = "radio"
	// FromSpotify is Spotify, which plays it itself.
	FromSpotify AudioFrom = "spotify"
)

// AudioTier is a quality a service names, without its numbers.
type AudioTier string

const (
	TierLow      AudioTier = "low"
	TierNormal   AudioTier = "normal"
	TierHigh     AudioTier = "high"
	TierVeryHigh AudioTier = "veryHigh"
	TierLossless AudioTier = "lossless"
)

// SpotifyHeard is what Spotify's own player tells of the audio it plays, as
// Spotify Soloist does (#1951): its tier, and the bits of a lossless
// source. Zero, it tells nothing, as Spotify's web player doesn't.
type SpotifyHeard struct {
	Tier     AudioTier
	BitDepth int
}

// heardOf is what Soloist tells, in st, of the audio it plays: the tier it
// names, and its bits when lossless.
func heardOf(st soloist.State) SpotifyHeard {
	tiers := map[string]AudioTier{"low": TierLow, "normal": TierNormal, "high": TierHigh, "very_high": TierVeryHigh, "lossless": TierLossless}
	h := SpotifyHeard{Tier: tiers[st.Quality]}
	if h.Tier == TierLossless {
		h.BitDepth = st.BitDepth
	}
	return h
}

// AudioQuality is what an audio is: each part is zero while unknown.
type AudioQuality struct {
	From AudioFrom
	// Codec and Container name what it is, as audio.Format does: "Opus" in
	// "WebM", "FLAC" in "FLAC".
	Codec, Container string
	// Bitrate is in kbit/s: as the source tells it, or, with Average, the
	// file's size over its length, its tags and pictures among it, or,
	// with AtMost, the most a music server was asked for.
	Bitrate         float64
	Average, AtMost bool
	// SampleRate is in Hz. BitDepth is the bits of a sample of the codecs
	// that keep them, floating-point ones with Float.
	SampleRate, BitDepth int
	Float                bool
	// Channels is 2 for stereo, 6 for 5.1 surround.
	Channels int
	// YouTube is set for YouTube's audio, streamed or a copy of it.
	YouTube bool
	// Smaller is set for a copy a music server made smaller.
	Smaller bool
	// Tier is what a service names it, when it tells no more.
	Tier AudioTier
	// Device is the cast device that plays it, which chooses what it is.
	Device string
	// Output is how the output plays it, as it told, and OutputRate the
	// rate, in Hz, the engine plays at: of the track that plays only.
	Output     audio.Played
	OutputRate int
}

// QualityOf is what the audio of info is.
func QualityOf(info TrackInfo) AudioQuality {
	if info.Plays != PlaysEngine {
		return AudioQuality{From: FromSpotify, Tier: info.Heard.Tier, BitDepth: info.Heard.BitDepth}
	}
	st, sv, pl, file := info.Stream, info.Server, info.Plugin, info.File
	found, streamed := sv != nil && sv.Found, pl != nil && pl.Found
	q := AudioQuality{From: fromOf(info)}
	f, ok := FormatOf(info)
	switch {
	case ok:
		q.Codec, q.Container, q.SampleRate = f.Codec, f.Container, f.SampleRate
		q.BitDepth, q.Float, q.Channels = f.BitDepth, f.Float, f.Channels
	case st != nil:
		q.Codec, q.Container = st.Codec, st.Container
	case found && file == nil:
		q.Codec = strings.ToUpper(sv.Format)
	case streamed && file == nil:
		q.Codec = strings.ToUpper(pl.Format)
	}
	switch {
	case st != nil && st.Bitrate > 0:
		q.Bitrate = st.Bitrate
	case file != nil && file.Bitrate() > 0:
		q.Bitrate, q.Average = file.Bitrate(), true
	case info.Share != nil && averageBitrate(info.Share.Size, f.Duration) > 0:
		q.Bitrate, q.Average = averageBitrate(info.Share.Size, f.Duration), true
	case found && sv.Bitrate > 0:
		q.Bitrate, q.AtMost = float64(sv.Bitrate), !sv.Original
	case streamed && pl.Bitrate > 0:
		q.Bitrate = float64(pl.Bitrate)
	}
	switch {
	case q.SampleRate > 0:
	case found && sv.Original:
		q.SampleRate = sv.SampleRate
	case streamed:
		q.SampleRate = pl.SampleRate
	}
	q.YouTube = sv == nil && pl == nil && info.Share == nil && !info.Radio && q.From != FromFile
	q.Smaller = found && !sv.Original
	if e := info.Engine; e != nil {
		q.Output, q.OutputRate = e.Played, e.Rate
	}
	return q
}

// fromOf is where the audio of info, which the engine plays, comes from.
func fromOf(info TrackInfo) AudioFrom {
	if f := info.File; f != nil {
		switch f.Kind {
		case FileDownload:
			return FromDownload
		case FileCache:
			return FromCache
		}
		return FromFile
	}
	switch {
	case info.Radio:
		return FromRadio
	case info.Share != nil:
		return FromFile
	case info.Server != nil:
		return FromServer
	case info.Plugin != nil && info.Plugin.Found:
		return FromPlugin
	}
	return FromStream
}

// Lossless reports whether the audio's file keeps every sample: it says
// nothing of what the file was made from.
func (q AudioQuality) Lossless() bool {
	switch q.Codec {
	case "FLAC", "ALAC", "APE", "PCM", "WAV", "AIFF": // the last two of a server's file
		return true
	}
	return q.Tier == TierLossless
}

// Short tells the quality in a few words, for a badge: "Opus 130 kbit/s",
// "Lossless 24/96", "5.1 E-AC-3". It is "" while nothing is known.
func (q AudioQuality) Short() string {
	switch {
	case q.Device != "":
		return locales.QualityOnDevice(q.Device)
	case q.Codec == "" && q.Tier != "":
		return q.Tier.word()
	case q.From == FromSpotify:
		return "Spotify"
	case q.Channels == 6 && q.Codec != "":
		return "5.1 " + q.Codec
	case q.Lossless() && q.SampleRate > 48000 && q.BitDepth > 0:
		return locales.QualityLossless() + " " + strconv.Itoa(q.BitDepth) + "/" + kilo(q.SampleRate)
	case q.Lossless():
		return locales.QualityLossless()
	case q.Codec == "" || q.Bitrate <= 0:
		return q.Codec
	}
	return q.Codec + " " + locales.TrackInfoBitrateValue(q.shortBitrate())
}

// Long tells all that is known of the quality, for a screen reader or a
// line of its own: "Opus, 131 kbit/s, 48 kHz, stereo".
func (q AudioQuality) Long() string {
	switch {
	case q.Device != "":
		return locales.QualityDeviceChooses(q.Device)
	case q.Codec == "" && q.Tier == "" && q.From == FromSpotify:
		return locales.QualitySpotify()
	}
	var parts []string
	add := func(s string) {
		if s != "" {
			parts = append(parts, s)
		}
	}
	if q.Channels == 6 {
		add(locales.TrackInfoSurround())
	}
	add(q.Tier.word())
	add(q.Codec)
	if q.BitDepth > 0 {
		add(BitDepthName(q.BitDepth, q.Float))
	}
	if q.Bitrate > 0 && !q.Lossless() {
		add(locales.TrackInfoBitrateValue(int(math.Round(q.Bitrate))))
	}
	if q.SampleRate > 0 && q.Channels != 6 {
		add(Kilohertz(q.SampleRate))
	}
	if !q.Lossless() {
		switch q.Channels {
		case 1:
			add(locales.QualityMono())
		case 2:
			add(locales.QualityStereo())
		}
	}
	if q.Smaller {
		add(locales.QualitySmaller())
	}
	return strings.Join(parts, ", ")
}

// word names the tier.
func (t AudioTier) word() string {
	switch t {
	case TierLow:
		return locales.QualityLow()
	case TierNormal:
		return locales.QualityNormal()
	case TierHigh:
		return locales.QualityHigh()
	case TierVeryHigh:
		return locales.QualityVeryHigh()
	case TierLossless:
		return locales.QualityLossless()
	}
	return ""
}

// madeAt are the bitrates, in kbit/s, people make files at.
var madeAt = []float64{32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}

// shortBitrate is the bitrate, in kbit/s, for a badge: in tens, as Opus's
// changes from song to song, but as a server or a plugin tells it. A file's
// average, its tags among it, is the one its MP3 or AAC was made at when it
// is within 2% of that; a copy of YouTube's AAC is told as its stream is.
func (q AudioQuality) shortBitrate() int {
	if !q.Average && q.From != FromStream || q.Bitrate < 10 {
		return int(math.Round(q.Bitrate))
	}
	if q.Average && (q.Codec == "MP3" || q.Codec == "AAC" && !q.YouTube) {
		for _, made := range madeAt {
			if math.Abs(q.Bitrate-made) <= made/50 {
				return int(made)
			}
		}
	}
	return int(math.Round(q.Bitrate/10)) * 10
}

// kilo writes a sample rate in kHz: "44.1".
func kilo(hz int) string { return strconv.FormatFloat(float64(hz)/1000, 'f', -1, 64) }

// Kilohertz writes a sample rate as "44.1 kHz".
func Kilohertz(hz int) string { return locales.FormatKilohertz(kilo(hz)) }

// BitDepthName names the bits of a sample: "16-bit", or "32-bit floating
// point".
func BitDepthName(bits int, float bool) string {
	if float {
		return locales.TrackInfoBitDepthFloat(bits)
	}
	return locales.TrackInfoBitDepth(bits)
}
