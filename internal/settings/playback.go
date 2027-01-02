package settings

import (
	"math"
	"regexp"
	"runtime"
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/internal/volume"
)

// SpotifyPlayback chooses how Spotify tracks play.
type SpotifyPlayback string

const (
	// SpotifyPlaybackMatch plays Spotify tracks through MixMusic's own
	// player, from their recording on YouTube Music.
	SpotifyPlaybackMatch SpotifyPlayback = "match"
	// SpotifyPlaybackConnect plays Spotify tracks on a Spotify Connect
	// device, which needs Spotify Premium.
	SpotifyPlaybackConnect SpotifyPlayback = "connect"
	// SpotifyPlaybackHere plays Spotify tracks in MixMusic, which Spotify's
	// Web Playback SDK makes a Spotify Connect device of its own. It needs
	// Spotify Premium, and no Spotify app.
	SpotifyPlaybackHere SpotifyPlayback = "here"
	// SpotifyPlaybackSoloist plays Spotify tracks in MixMusic through
	// Spotify Soloist, Spotify's own player without a window, which MixMusic
	// runs (#1629): on Linux too. It needs Spotify Premium, a Soloist key,
	// and Soloist chosen once in a Spotify app, which signs it in.
	SpotifyPlaybackSoloist SpotifyPlayback = "soloist"
)

// Quality chooses how many bits the streams of YouTube Music take.
type Quality string

const (
	// QualityBest is High: YouTube Music Premium's audio, of about 256
	// kbit/s, which it gives only to a request made as a Premium account
	// (AudioAsAccount), where this device can have it, else QualityNormal.
	// A MixMusic of before QualityNormal takes that for it too.
	QualityBest Quality = "best"
	// QualityNormal is the best YouTube Music gives everyone, of about 130
	// kbit/s (#1604).
	QualityNormal Quality = "normal"
	// QualitySaver is data saver, the smallest, of about 50 kbit/s.
	QualitySaver Quality = "saver"
)

// Format chooses the codec of the streams of YouTube Music.
type Format string

const (
	// FormatAuto is Automatic: Opus, else AAC for a song without it.
	FormatAuto Format = ""
	// FormatAAC is AAC, else Opus for a song without it, and with data
	// saver, whose quality YouTube Music has in Opus alone.
	FormatAAC Format = "aac"
)

// Playback is how MixMusic plays: the Spotify tracks, the sound, the speed,
// the music videos and the equalizer of Settings › Playback, and the
// volume.
type Playback struct {
	// SpotifyPlayback is how Spotify tracks play.
	SpotifyPlayback SpotifyPlayback `json:"spotifyPlayback"`
	// SpotifyDevice is the Spotify Connect device to play on; the active
	// one when empty.
	SpotifyDevice string `json:"spotifyDevice"`
	// Quality is how many bits the streams of YouTube Music take:
	// Streaming, of Audio quality.
	Quality Quality `json:"quality"`
	// QualityOnMetered is Quality over a metered connection, as a phone's
	// mobile data (#1604): "", Same as streaming, at first, takes
	// Quality's. OnMetered reads it, and SetOnMetered sets it.
	QualityOnMetered Quality `json:"qualityOnMetered"`
	// SaverOnMetered is set while QualityOnMetered is QualitySaver, which
	// it told alone before there was a choice (#914), so that an older
	// MixMusic streams so too. OnMetered reads it of a file that holds no
	// QualityOnMetered, as an older MixMusic writes one.
	SaverOnMetered bool `json:"saverOnMetered"`
	// StreamFormat is the codec of the streams of YouTube Music: Format, of
	// Audio quality (#1622), at first FormatAuto.
	StreamFormat Format `json:"streamFormat"`
	// AudioAsAccount asks for the audio of YouTube Music's tracks as the
	// user's account, while they're signed in to YouTube Music, for
	// Premium's higher bitrate (#471): Every track, of Play audio as your
	// account. It is off at first: YouTube may flag an account used so,
	// and tracks may start more slowly.
	AudioAsAccount bool `json:"audioAsAccount"`
	// AudioAsAccountWhenAsked asks for a track's audio as the user's
	// account only once YouTube asked to sign in to play it, after the
	// ways that ask signed out (#644): Only when YouTube asks to sign in,
	// of Play audio as your account, which AudioAsAccount, Every track,
	// outranks while both are set. It is off at first.
	AudioAsAccountWhenAsked bool `json:"audioAsAccountWhenAsked"`
	// AudioAsAccountOffered is set once MixMusic offered AudioAsAccount, as
	// it saw the account has Premium, and the user answered, or once they
	// chose in the settings: it offers it once.
	AudioAsAccountOffered bool `json:"audioAsAccountOffered"`
	// Crossfade overlaps tracks by this many whole seconds, from 0 to 30:
	// the whole seconds of CrossfadeExact, which holds the half second
	// beside it, so that an older MixMusic that reads only whole numbers
	// here still reads the file (#655).
	Crossfade int `json:"crossfade"`
	// CrossfadeExact is how many seconds tracks overlap by, in steps of
	// half a second, from 0 to 30. Crossfade is its whole seconds: when
	// they differ, as after an older MixMusic changed Crossfade, Crossfade
	// is the one that was set last, and CrossfadeSecs says so.
	CrossfadeExact float64 `json:"crossfadeExact"`
	// GaplessAlbums plays the songs of one album straight on, without a
	// crossfade, while Crossfade is on: Keep albums gapless (#601). It is
	// on at first, as in the settings of earlier versions.
	GaplessAlbums bool `json:"gaplessAlbums"`
	// Automix blends each song into the next on the beat, at the tempo of
	// the one ending where it can (#551): Crossfade's seconds are then the
	// fade of those it can't blend so, AutomixFade at 0. It is off at
	// first.
	Automix bool `json:"automix"`
	// AutomixBars is Automix's longest blend, in bars: one of
	// AutomixBarChoices, 8 at first.
	AutomixBars int `json:"automixBars"`
	// AutomixKeys is Match keys, under Automix: the song ending moves its
	// pitch by a semitone or two toward the next one's key through a blend
	// on the beat, when their keys clash, rather than shorten the blend
	// (#653). It is off at first.
	AutomixKeys bool `json:"automixKeys"`
	// Normalize runs Volume levelling, a compressor that squeezes loud and
	// quiet moments closer together as they play.
	Normalize bool `json:"normalize"`
	// Loudness brings tracks to LoudnessLevel, from YouTube's measure of
	// each: Even loudness. It turns louder tracks down, and quieter ones
	// up, by 6 dB at most (#656).
	Loudness bool `json:"loudness"`
	// LoudnessLevel is the level, in LKFS, that Even loudness brings
	// tracks to: one of LoudnessLevels, -14 at first (#655).
	LoudnessLevel int `json:"loudnessLevel"`
	// LoudnessAlbums brings the songs of one album played in order to
	// the level from their album's loudness, under Even loudness, where
	// it's known, so that a quiet song stays quiet within its album: Keep
	// albums' dynamics (#923). It is on at first.
	LoudnessAlbums bool `json:"loudnessAlbums"`
	// MeasureLoudness measures how loud the files on this computer whose
	// tags tell no loudness are, in the background, for Even loudness to
	// level them (#923). It is on at first.
	MeasureLoudness bool `json:"measureLoudness"`
	// Surround plays a track's 5.1 surround audio, when YouTube has one,
	// in place of its stereo audio: on six speakers where the output device
	// has them, else mixed down to stereo as the track's stream asks.
	Surround bool `json:"surround"`
	// AudioLanguage is the language of the audio track a video plays in,
	// of those that have several, as dubs, when it has one in it (#663):
	// an ISO 639-1 code, as "es", whatever the track's region, or "",
	// Original, at first, for the video's original audio. Audio language.
	AudioLanguage string `json:"audioLanguage"`
	// OutputDevice is the device MixMusic's own player plays on: the
	// system's default when its ID is empty.
	OutputDevice OutputDevice `json:"outputDevice"`
	// ExclusiveMode has MixMusic's own player take OutputDevice to itself,
	// with no mixing and no conversion by the system, and set its effects
	// aside, so that the tracks reach the device as they are (#658, #659).
	// It is off at first, and does nothing on the system's default device,
	// or where ExclusiveModes is false (exclusive.go). An ASIO driver plays
	// so whatever it says (asio.go).
	ExclusiveMode bool `json:"exclusiveMode"`
	// OtherApps is how the music gives way while another app plays sound
	// (#670): paused or lowered, and played again when it goes quiet.
	OtherApps OtherApps `json:"otherApps"`
	// Autoplay continues with similar tracks when the queue ends.
	Autoplay bool `json:"autoplay"`
	// AutoplayPlays is how many of the songs Autoplay adds are by artists
	// new to the user: Familiar, Balanced or Discover (#593). Balanced at
	// first.
	AutoplayPlays AutoplayPlays `json:"autoplayPlays"`
	// SmartShuffle has a shuffled queue mix in songs like its own, one
	// after every few of them, from the radios autoplay plays (#1873). It
	// is off at first.
	SmartShuffle bool `json:"smartShuffle"`
	// SongSpeed plays songs faster or slower, at their own pitch, from
	// MinSpeed to MaxSpeed by SpeedStep: 1 is their own speed. Only what
	// MixMusic's own player plays takes it; Spotify plays its own tracks
	// at their own speed.
	SongSpeed float64 `json:"songSpeed"`
	// PodcastSpeed plays podcasts' episodes faster or slower, as SongSpeed
	// plays songs, from MinSpeed to MaxSpeed by SpeedStep: 1 is their own
	// speed. Spotify plays its own episodes at their own speed.
	PodcastSpeed float64 `json:"podcastSpeed"`
	// Pitch plays songs higher or lower, in semitones, from MinPitch to
	// MaxPitch by PitchStep, at any speed: 0 is their own pitch (#652).
	// Podcasts' episodes keep their own, as do the tracks Spotify's
	// players and cast devices play; a sound mood sets the pitch in its
	// place.
	Pitch float64 `json:"pitch"`
	// KeepPitch plays songs at their own pitch at any speed, and Pitch on
	// it: Keep the pitch. Off, a song's speed moves its pitch too, as a
	// record's does, and Pitch adds to that. It is on at first, as songs
	// played before it.
	KeepPitch bool `json:"keepPitch"`
	// PodcastSkip is how far the skip buttons and the arrow keys move in
	// an episode (#647): Skip back and Skip forward.
	PodcastSkip PodcastSkip `json:"podcastSkip"`
	// SoundMood is the sound mood songs play in, beside the speed: Slowed +
	// reverb, Nightcore or 8D, or none (#547).
	SoundMood SoundMood `json:"soundMood"`
	// SkipDisliked passes over the tracks the user disliked as the queue
	// moves on, and leaves them out of radios.
	SkipDisliked bool `json:"skipDisliked"`
	// SkipAI passes over the tracks YouTube labels as made with AI, as the
	// player moves on by itself.
	SkipAI bool `json:"skipAi"`
	// SkipParts passes over the parts of videos SponsorBlock marks, as
	// sponsor reads and intros, while it's on (#548).
	SkipParts SkipParts `json:"skipParts"`
	// ShowDislikes adds a Dislikes row to Track info, the estimate Return
	// YouTube Dislike makes of a YouTube track's dislikes (#664). It is off
	// at first, because it sends the video ID of each track whose Track info
	// opens to returnyoutubedislikeapi.com.
	ShowDislikes bool `json:"showDislikes"`
	// SkipSilence has MixMusic's own player pass over the silences of a
	// second or more in what it plays, a quarter of a second of each side
	// kept, so that each sounds as half a second (#552): Skip silence. It
	// is off at first.
	SkipSilence bool `json:"skipSilence"`
	// SkipSilenceEnds passes over only the silence before a track's first
	// sound and the one after its last, while SkipSilence is on: Only at
	// the start and end, beside Everywhere, as at first.
	SkipSilenceEnds bool `json:"skipSilenceEnds"`
	// FindNewMusic adds songs of artists like the two the user plays most to
	// autoplay and radios, found through MusicBrainz and ListenBrainz
	// (#669). It is off at first, because it sends those two artists' names
	// and genres to musicbrainz.org and api.listenbrainz.org.
	FindNewMusic bool `json:"findNewMusic"`
	// CleanVersions shows and opens the clean version of an album that
	// comes explicit and clean, in place of the explicit one (#345).
	CleanVersions bool `json:"cleanVersions"`
	// HideExplicit leaves the songs, videos and albums their service marks
	// explicit out of the lists the services make, and has the queue pass
	// over them, those the user chose too (#427). PrefersClean while on.
	HideExplicit bool `json:"hideExplicit"`
	// HideMusicVideos leaves YouTube Music's music videos, official or
	// uploaded, out of the lists the services make, as HideExplicit leaves
	// explicit songs, and has the queue pass over them as it moves on
	// (#650). Unlike explicit songs, one the user chooses plays.
	HideMusicVideos bool `json:"hideMusicVideos"`
	// HideShortsPlaylists leaves YouTube Music's playlists of Shorts out of
	// Home and the search (#650).
	HideShortsPlaylists bool `json:"hideShortsPlaylists"`
	// HideComments leaves YouTube's comments out of Now playing on a phone
	// or a tablet (#1589). A computer's window arranges its buttons
	// (PlayerBar).
	HideComments bool `json:"hideComments"`
	// MusicVideos shows the picture of music videos on the now playing
	// page, in place of their cover. It is off at first: it fetches more
	// than the sound, and shows a web page there. While it is off, an
	// official music video of YouTube Music plays as its song (#1836). The
	// Song and Video switch of the now playing page turns it.
	MusicVideos bool `json:"musicVideos"`
	// SongVideos shows the picture of a song's official music video on the
	// now playing page, muted, over the song's own sound, in place of its
	// cover (#686). It is off at first: it looks the video up in data of
	// YouTube Music that Google doesn't document, and measures where the
	// song starts in it, which reads both recordings' audio. While it is
	// off, nothing is measured, and a song is looked up only as the switch
	// between it and its video shows (#1861).
	SongVideos bool `json:"songVideos"`
	// MusicVideoLarger widens the picture of music videos to the now
	// playing page's width, at its own shape, the names, the controls and
	// the lyrics under it: Larger view (#602). It is off at first.
	MusicVideoLarger bool `json:"musicVideoLarger"`
	// MusicVideoQuality is the height of the pictures of music videos, as
	// 1080 for 1080p, one of VideoQualities: Video quality (#602). At 0,
	// Auto, each is picked for its frame.
	MusicVideoQuality int `json:"musicVideoQuality"`
	// MusicVideoQualityOnMetered is MusicVideoQuality over a metered
	// connection, as a phone's mobile data (#1620): at 0, Same as Video
	// quality, at first, it takes MusicVideoQuality's. MusicVideoQualityIn
	// reads it.
	MusicVideoQualityOnMetered int `json:"musicVideoQualityOnMetered"`
	// MusicVideoLyrics lays the line sung over the foot of the picture of
	// music videos: Lyrics on the video (#602). It is on at first.
	MusicVideoLyrics bool `json:"musicVideoLyrics"`
	// MovingCovers plays the covers that move on the now playing page and
	// a mix's page: the GIF of a mix or of the music on the computer, and
	// the clip of a song or an album a plugin gives (#569, #635, #927). It
	// is off at first, as MusicVideos is.
	MovingCovers bool `json:"movingCovers"`
	// SongClips lets the plugins that give songs' or albums' own clips, as
	// Spotify's Canvas, loop them in place of the cover while MovingCovers
	// is on (#635, #927). It is on at first: enabling such a plugin asks
	// already.
	SongClips bool `json:"songClips"`
	// SleepTimer is how the sleep timer stops the music, and when it
	// starts by itself (#594).
	SleepTimer SleepTimer `json:"sleepTimer"`
	// Identify is how song recognition names songs (#637).
	Identify Identify `json:"identify"`
	// Equalizer shapes the sound of MixMusic's own player.
	Equalizer Equalizer `json:"equalizer"`
	// VolumeCurve is how the positions of the volume slider sound, in
	// MixMusic's own player and in Spotify's alike (#383): Natural at first.
	VolumeCurve volume.Curve `json:"volumeCurve"`
	// PauseAtZero pauses the music as its volume is turned down to 0, and
	// plays it on from there as it is turned up again: Pause at volume 0
	// (#1568). It is off at first.
	PauseAtZero bool `json:"pauseAtZero"`
	// ReadTracks has the screen reader say each track as it starts (#1612): it
	// is on at first, as only who runs one hears it (#1822). ReadLyrics has it
	// say each line of the lyrics as it's sung, and is off at first, as speech
	// covers the music.
	ReadTracks bool `json:"readTracks"`
	ReadLyrics bool `json:"readLyrics"`
	// Volume is from 0 to 1, firstVolume at first.
	Volume float64 `json:"volume"`
}

// defaultPlayback is how a new install plays.
func defaultPlayback() Playback {
	var p Playback
	p.SpotifyPlayback = defaultSpotifyPlayback(runtime.GOOS)
	p.Quality = QualityBest
	p.GaplessAlbums = true
	p.AutomixBars = 8
	p.Loudness = true
	p.LoudnessLevel = DefaultLoudnessLevel
	p.LoudnessAlbums = true
	p.MeasureLoudness = true
	p.Autoplay = true
	p.AutoplayPlays = AutoplayBalanced
	p.SongSpeed = 1
	p.PodcastSpeed = 1
	p.KeepPitch = true
	p.PodcastSkip = defaultPodcastSkip()
	p.SoundMood = defaultSoundMood()
	p.SkipDisliked = true
	p.MusicVideoLyrics = true
	p.SongClips = true
	p.SkipParts = defaultSkipParts()
	p.SleepTimer = defaultSleepTimer()
	p.OtherApps = defaultOtherApps()
	p.Identify = defaultIdentify()
	p.Equalizer = defaultEqualizer()
	p.VolumeCurve = volume.Natural
	p.ReadTracks = true
	p.Volume = firstVolume(system)
	return p
}

// defaultSpotifyPlayback is how Spotify tracks play in a new install on
// goos: in MixMusic on Windows and macOS, whose webviews decrypt Spotify's
// audio (WebView2 with Widevine, WKWebView with FairPlay, #295), else on
// Spotify Connect.
func defaultSpotifyPlayback(goos string) SpotifyPlayback {
	if goos == "windows" || goos == "darwin" {
		return SpotifyPlaybackHere
	}
	return SpotifyPlaybackConnect
}

// ComputerVolume is the volume of a new install on a computer, and was
// everywhere up to 0.5.16.
const ComputerVolume = 0.8

// system is the system MixMusic runs on, whose first volume the settings
// have. Tests set it.
var system = runtime.GOOS

// firstVolume is the volume of a new install on goos. A phone, a tablet and
// a TV have buttons of their own for it, and a phone shows none of
// MixMusic's, so it is full there: 0.8, 3.9 dB down, played every song
// quieter than other apps do, with nothing to turn it up (#1811).
func firstVolume(goos string) float64 {
	if goos == "android" || goos == "ios" {
		return 1
	}
	return ComputerVolume
}

// volumeOn is the volume v of a settings.json read on goos: a computer's
// first volume, which nobody chose, is goos's own.
func volumeOn(goos string, v float64) float64 {
	if math.Abs(v-ComputerVolume) < 1e-9 {
		return firstVolume(goos)
	}
	return v
}

// clean is p with every value in its range, and d's in place of values
// that are missing or invalid.
func (p Playback) clean(d Playback) Playback {
	switch p.SpotifyPlayback {
	case SpotifyPlaybackMatch, SpotifyPlaybackConnect, SpotifyPlaybackHere, SpotifyPlaybackSoloist:
	default:
		p.SpotifyPlayback = d.SpotifyPlayback
	}
	if p.Quality != QualityNormal && p.Quality != QualitySaver {
		p.Quality = QualityBest
	}
	p.SetOnMetered(p.OnMetered())
	if p.StreamFormat != FormatAAC {
		p.StreamFormat = FormatAuto
	}
	if !audioLanguageRe.MatchString(p.AudioLanguage) {
		p.AudioLanguage = ""
	}
	if !slices.Contains(VideoQualities, p.MusicVideoQuality) {
		p.MusicVideoQuality = 0
	}
	if !slices.Contains(VideoQualities, p.MusicVideoQualityOnMetered) {
		p.MusicVideoQualityOnMetered = 0
	}
	p.Crossfade = min(max(p.Crossfade, 0), MaxCrossfade)
	p.CrossfadeExact = p.CrossfadeSecs()
	p.Crossfade = int(p.CrossfadeExact)
	if !slices.Contains(LoudnessLevels, p.LoudnessLevel) {
		p.LoudnessLevel = d.LoudnessLevel
	}
	if !slices.Contains(AutomixBarChoices, p.AutomixBars) {
		p.AutomixBars = d.AutomixBars
	}
	p.AutoplayPlays = p.AutoplayPlays.clean()
	p.OutputDevice = p.OutputDevice.clean()
	p.SongSpeed = CleanSpeed(p.SongSpeed)
	p.PodcastSpeed = CleanSpeed(p.PodcastSpeed)
	p.Pitch = CleanPitch(p.Pitch)
	p.PodcastSkip = p.PodcastSkip.clean()
	p.SoundMood = p.SoundMood.clean()
	p.SkipParts = p.SkipParts.clean()
	p.SleepTimer = p.SleepTimer.clean()
	p.OtherApps = p.OtherApps.clean()
	p.Identify = p.Identify.clean()
	p.Volume = min(max(p.Volume, 0), 1)
	p.VolumeCurve = cleanVolumeCurve(p.VolumeCurve, d.VolumeCurve)
	p.Equalizer = p.Equalizer.clean()
	return p
}

// OnMetered returns the quality of the streams over a metered connection,
// "" for Quality's: QualityOnMetered, or SaverOnMetered's in a file of
// before it.
func (p Playback) OnMetered() Quality {
	switch q := p.QualityOnMetered; q {
	case QualityBest, QualityNormal, QualitySaver:
		return q
	}
	if p.SaverOnMetered {
		return QualitySaver
	}
	return ""
}

// SetOnMetered sets the quality of the streams over a metered connection,
// "" for Quality's, in both keys.
func (p *Playback) SetOnMetered(q Quality) {
	p.QualityOnMetered, p.SaverOnMetered = q, q == QualitySaver
}

// StreamsIn returns the quality of the streams over a metered connection,
// or another.
func (p Playback) StreamsIn(metered bool) Quality {
	if q := p.OnMetered(); metered && q != "" {
		return q
	}
	return p.Quality
}

// audioLanguageRe matches what AudioLanguage takes: a language's code of
// two letters, with a script after it, as "zh-Hant", or nothing.
var audioLanguageRe = regexp.MustCompile(`^([a-z]{2}(-[A-Z][a-z]{3})?)?$`)

// VideoQualities are the heights of the pictures of music videos Video
// quality offers beside Auto, from the largest down, as 1080 for 1080p.
var VideoQualities = []int{2160, 1440, 1080, 720, 480, 360, 240, 144}

// VideoSmallest is the least of VideoQualities: a video without it plays its
// smallest picture.
const VideoSmallest = 144

// VideoQualitiesOnMetered are the heights Video quality on a metered
// connection offers, after Same as Video quality (#1620): the quality menu
// beside the video button chooses any of VideoQualities for it.
var VideoQualitiesOnMetered = []int{720, 480, 360, VideoSmallest}

// MusicVideoQualityIn returns the height of the pictures of music videos over
// a metered connection, or another, 0 for Auto, and whether it was chosen for
// a metered one, which data saver leaves as it is.
func (p Playback) MusicVideoQualityIn(metered bool) (lines int, chosen bool) {
	if metered && p.MusicVideoQualityOnMetered > 0 {
		return p.MusicVideoQualityOnMetered, true
	}
	return p.MusicVideoQuality, false
}

// AutomixBarChoices are the longest blends Automix offers, in bars.
var AutomixBarChoices = []int{4, 8, 16, 32}

// AutomixFade is the fade of the songs Automix can't blend on the beat,
// while Crossfade is at 0.
const AutomixFade = 6

// The longest Crossfade, in seconds, and the step of its slider, in
// seconds (#655).
const (
	MaxCrossfade  = 30
	CrossfadeStep = 0.5
)

// LoudnessLevels are the levels, in LKFS, that Even loudness offers, and
// DefaultLoudnessLevel the one it has at first, YouTube's own target
// (#655).
var LoudnessLevels = []int{-20, -14, -11, -7}

// DefaultLoudnessLevel is the level Even loudness brings tracks to at
// first.
const DefaultLoudnessLevel = -14

// CrossfadeSecs returns how many seconds tracks overlap by, in steps of
// half a second, from 0 to MaxCrossfade: CrossfadeExact, unless it is
// out of range or its whole seconds aren't Crossfade, as in a file from
// before it, or one that an older MixMusic changed, which Crossfade then
// has right.
func (p Playback) CrossfadeSecs() float64 {
	whole := float64(min(max(p.Crossfade, 0), MaxCrossfade))
	x := math.Round(p.CrossfadeExact/CrossfadeStep) * CrossfadeStep
	if !(x >= 0 && x <= MaxCrossfade) || math.Floor(x) != whole {
		return whole
	}
	return x
}

// SetCrossfade sets how many seconds tracks overlap by, to the half
// second nearest secs, from 0 to MaxCrossfade, in both keys.
func (p *Playback) SetCrossfade(secs float64) {
	p.Crossfade, p.CrossfadeExact = 0, 0
	if secs > 0 {
		p.CrossfadeExact = min(math.Round(secs/CrossfadeStep)*CrossfadeStep, MaxCrossfade)
		p.Crossfade = int(p.CrossfadeExact)
	}
}

// Fade returns how long a crossfade lasts, as heard: Crossfade's, or
// AutomixFade while Automix is on and Crossfade at 0. At 0, tracks don't
// crossfade.
func (p Playback) Fade() time.Duration {
	secs := p.CrossfadeSecs()
	if secs == 0 && p.Automix {
		secs = AutomixFade
	}
	return time.Duration(secs * float64(time.Second))
}

// The speeds MixMusic's own player plays at: from a fifth of a track's own
// speed to three times it, by hundredths (#652).
const (
	MinSpeed  = 0.2
	MaxSpeed  = 3
	SpeedStep = 0.01
)

// CleanSpeed returns the speed of the steps nearest v, from MinSpeed to
// MaxSpeed: 1, a track's own speed, for none, as in settings from before
// the speed, and for one that isn't a number.
func CleanSpeed(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 1
	}
	v = min(max(v, MinSpeed), MaxSpeed)
	// Dividing a whole number of steps gives the speed as the settings
	// write it, 1.1 rather than 1.1000000000000001.
	return math.Round(v*(1/SpeedStep)) / (1 / SpeedStep)
}

// The pitches songs play at, in semitones: from two octaves down to one
// up, by twentieths of a semitone, 5 cents (#652).
const (
	MinPitch  = -24
	MaxPitch  = 12
	PitchStep = 0.05
)

// CleanPitch returns the pitch of the steps nearest v, from MinPitch to
// MaxPitch: 0, a song's own, for one that isn't a number, as in settings
// from before the pitch.
func CleanPitch(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	v = min(max(v, MinPitch), MaxPitch)
	// A whole number of steps, divided, writes as -2.35 rather than
	// -2.3500000000000001, and none as 0 rather than -0.
	if v = math.Round(v*(1/PitchStep)) / (1 / PitchStep); v == 0 {
		return 0
	}
	return v
}
