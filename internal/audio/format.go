package audio

import (
	"io"
	"math"
	"time"

	"github.com/fzn0x/mixmusic/aac"
)

// Format is what a file of audio holds, as a deck reads it: Track info
// shows it of the file a track plays from, and of what the engine plays.
type Format struct {
	// Container is the kind of file: "MP4", "WebM", "Matroska", "Ogg",
	// "FLAC", "APE", "WAV", "AIFF", "MP3", or "ADTS" for a .aac file and
	// the packed audio of a live stream.
	Container string
	// Codec is the audio's: "AAC", "HE-AAC", "HE-AAC v2", "AC-3",
	// "E-AC-3", "ALAC", "Opus", "Vorbis", "FLAC", "APE" for Monkey's
	// Audio, "PCM" or "MP3".
	Codec string
	// SampleRate is the audio's own, in Hz, which the engine converts to
	// Rate. Opus codes at 48 kHz, whatever its file tells of what it was
	// made from.
	SampleRate int
	// BitDepth is the bits of a sample of FLAC, ALAC, APE, WAV and AIFF,
	// whose samples keep them; 0 for the other codecs, whose samples have
	// none. Float is set for a WAV or AIFF-C file of floating-point samples.
	BitDepth int
	Float    bool
	// Channels is how many channels the audio has: 1, 2, or 6 for 5.1
	// surround; 0 when the deck doesn't tell, as of an MP3 it plays, which
	// its decoder gives in stereo.
	Channels int
	// Duration is how long the audio plays, 0 when the file doesn't tell,
	// as a live stream's.
	Duration time.Duration
}

// Inspect reads the headers of a file of audio kept on a computer as a
// deck opens it, and returns what it holds, or why a deck can't play it,
// wrapping ErrCantPlay. As Probe does, it reads only the first frame of
// an MP3 file, where a deck reads the header of every frame.
func Inspect(src io.ReadSeeker) (Format, error) {
	src = onDisk{src}
	kind, err := sniff(src)
	if err != nil {
		return Format{}, err
	}
	if kind == mp3File {
		return inspectMP3(src)
	}
	tr, tm, err := openTrack(src)
	if err != nil {
		return Format{}, cantPlay(err)
	}
	f := describe(tr)
	f.Duration = max(0, tm.total-tm.delay)
	return f, nil
}

// inspectMP3 is Inspect of an MP3 file: its length as Probe reads it, and
// its rate and channels as its first frame's header tells them.
func inspectMP3(src io.ReadSeeker) (Format, error) {
	length, err := probeMP3(src)
	if err != nil {
		return Format{}, err
	}
	f := Format{Container: "MP3", Codec: "MP3", Duration: length}
	f.SampleRate, f.Channels = mp3Frame(src)
	return f, nil
}

// mp3Frame reads the header of an MP3 file's first frame, past its ID3v2
// tag, as readMP3Header finds it: the sample rate and the channels it
// tells, or zeros when there's no frame there.
func mp3Frame(src io.ReadSeeker) (rate, channels int) {
	var f [4]byte
	if _, err := readAt(src, mp3AudioStart(src), f[:]); err != nil || !mpegFrame(f[:]) {
		return 0, 0
	}
	// The rates of MPEG-1; MPEG-2 has half of each, and MPEG-2.5 a
	// quarter.
	rate = [3]int{44100, 48000, 32000}[f[2]>>2&3]
	switch f[1] >> 3 & 3 {
	case 2:
		rate /= 2
	case 0:
		rate /= 4
	}
	channels = 2
	if f[3]>>6 == 3 {
		channels = 1
	}
	return rate, channels
}

// describe tells what a track a deck opened holds: its file's kind, its
// codec, rate, bit depth and channels. It reads only what the track's
// headers told, before any packet: the deck's goroutine calls it as it
// opens the track.
func describe(tr track) Format {
	switch t := tr.(type) {
	case *mp4Track:
		mt := t.r.Track()
		f := Format{Container: "MP4", Codec: "AAC", SampleRate: int(t.rate), Channels: mt.Channels}
		if d, ok := t.dec.(*aac.Decoder); ok {
			f.Codec, f.Channels = aacCodec(d.Config(), mt.Channels)
		}
		switch mt.Codec {
		case "ac-3":
			f.Codec = "AC-3"
		case "ec-3":
			f.Codec = "E-AC-3"
		case "alac":
			f.Codec = "ALAC"
			if a, ok := t.dec.(*alacFrames); ok {
				f.BitDepth = a.bits
			}
		}
		return f
	case *packedTrack:
		return Format{Container: "ADTS", Codec: "AAC", SampleRate: t.cfg.SampleRate, Channels: t.cfg.Channels}
	case *opusTrack:
		f := Format{Container: containerOf(t.r), Codec: "Opus", SampleRate: Rate}
		if h, err := parseOpusHead(t.r.Track().CodecPrivate); err == nil {
			f.Channels = h.channels
		}
		return f
	case *oggOpusTrack:
		return Format{Container: "Ogg", Codec: "Opus", SampleRate: Rate, Channels: t.ch}
	case *pcmTrack:
		f := Format{SampleRate: int(t.conv.rate), Channels: t.in}
		switch c := t.codec.(type) {
		case *flacCodec:
			f.Container, f.Codec, f.BitDepth = "FLAC", "FLAC", c.r.Info().BitsPerSample
		case *apeCodec:
			f.Container, f.Codec, f.BitDepth = "APE", "APE", c.r.Info().BitsPerSample
		case *wavCodec:
			f.Container, f.Codec, f.BitDepth, f.Float = "WAV", "PCM", 8*c.size, c.float
			if c.aiff {
				f.Container = "AIFF"
			}
		case *vorbisCodec:
			f.Container, f.Codec = "Ogg", "Vorbis"
		case *mp3Codec:
			f.Container, f.Codec, f.Channels = "MP3", "MP3", 0
		case *adtsCodec:
			f.Container = "ADTS"
			f.Codec, f.Channels = aacCodec(c.dec.Config(), c.cfg.Channels)
		}
		return f
	}
	return Format{}
}

// aacCodec names the AAC of cfg, of channels: HE-AAC for SBR, HE-AAC v2
// for parametric stereo, which makes a mono core stereo.
func aacCodec(cfg aac.Config, channels int) (string, int) {
	switch {
	case cfg.PS:
		return "HE-AAC v2", 2
	case cfg.SBR:
		return "HE-AAC", channels
	}
	return "AAC", channels
}

// format returns what the deck's track holds, and whether the deck read
// its headers yet.
func (d *deck) format() (Format, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.holds, d.ready
}

// Loaded is what the engine's active deck plays: the track it loaded,
// what its file holds, and how loud it plays it.
type Loaded struct {
	// URL is the address the deck loaded, as Load or Crossfade had it.
	URL string
	// Format is what the track's file holds, once Ready: the deck read
	// its headers.
	Format Format
	Ready  bool
	// LKFS is the track's loudness, when Measured: its source told it, or
	// a measure since (SetMeasure).
	LKFS     float64
	Measured bool
	// Album is set when LKFS is the loudness of the track's album, which
	// it plays within (Cue.Album).
	Album bool
	// EvenLoudness and Levelling tell whether Even loudness and Volume
	// levelling are on.
	EvenLoudness, Levelling bool
	// Level is the level, in LKFS, that Even loudness brings tracks to.
	Level float64
	// Trim is the gain, in dB, that Even loudness plays the track at: less
	// than 0 for a track louder than its level, more for a quieter one, by
	// 6 dB at most. It is 0 while Even loudness is off, or the track's
	// loudness is unknown.
	Trim float64
	// Exact is set while the engine plays the tracks' samples as they
	// are, as SetExact asks (exact.go).
	Exact bool
	// Played is what the output that plays told it plays: the zero
	// Played while no output plays, or it told nothing.
	Played Played
	// Rate is the rate the engine plays at, while an output plays: Rate,
	// or, while Exact, the one the output plays the track at (#657).
	Rate int
	// Volume is the volume's position, from 0 to 1.
	Volume float64
	// Gain is the gain the engine plays the volume at: 1 while the device
	// plays it.
	Gain float64
	// Mixing is set while two tracks sound at once, as a crossfade has
	// them.
	Mixing bool
}

// Loaded returns what the active deck plays, and false while no deck
// does.
func (e *Engine) Loaded() (Loaded, bool) {
	e.mu.Lock()
	d := e.decks[e.active]
	level := e.level
	l := Loaded{EvenLoudness: e.loudness && !e.exact, Levelling: e.normalize && !e.exact, Exact: e.exact,
		Level: e.level, Volume: e.vol, Gain: e.masterGain(), Mixing: e.fading && e.decks[1-e.active] != nil}
	if e.out != nil {
		l.Played, l.Rate = e.played, e.rate
	}
	e.mu.Unlock()
	if d == nil {
		return Loaded{}, false
	}
	l.URL = d.url
	l.Format, l.Ready = d.format()
	if lkfs := d.loudness(); !math.IsNaN(lkfs) {
		l.LKFS, l.Measured = lkfs, true
		l.Album = d.album.Load() && !math.IsNaN(math.Float64frombits(d.albumLKFS.Load()))
		if l.EvenLoudness {
			l.Trim = loudnessTrim(lkfs, level)
		}
	}
	return l, true
}

// LoudnessTrim returns the gain, in dB, that Even loudness plays a track
// of lkfs at, as YouTube measured it, when it brings tracks to level, in
// LKFS: less than 0 for a track louder than the level, more for a quieter
// one, by 6 dB at most.
func LoudnessTrim(lkfs, level float64) float64 { return loudnessTrim(lkfs, level) }
