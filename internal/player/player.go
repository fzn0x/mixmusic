// Package player plays MixMusic's queue: one queue of tracks of every
// service, played by MixMusic's own audio engine, or on a Spotify device,
// a Spotify Connect device or MixMusic itself, as each track needs. It
// plays as the web interface's player did, of which it is the port.
//
// One goroutine owns the player's state: commands and the engines' events
// take turns on it, and what waits on the network, as preparing a track,
// runs beside it and comes back to it.
package player

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/volume"
)

// Repeat is how the queue repeats.
type Repeat string

const (
	RepeatOff Repeat = "off"
	RepeatAll Repeat = "all"
	RepeatOne Repeat = "one"
)

// Mode is how a track plays.
type Mode string

const (
	// ModeStream plays a track's audio in MixMusic's own engine.
	ModeStream Mode = "stream"
	// ModeConnect plays a Spotify track on a Spotify Connect device.
	ModeConnect Mode = "connect"
	// ModeSpotify plays a Spotify track in MixMusic, as a Spotify device of
	// its own, which needs a web page: the native interface plays it from
	// YouTube Music instead.
	ModeSpotify Mode = "spotify"
)

// Source is how a track plays.
type Source struct {
	Mode Mode
	// URL is the audio of a stream.
	URL string
	// SurroundURL is the 5.1 surround audio of a stream, which plays in
	// place of URL's while the settings ask for 5.1: "" for a track
	// YouTube has none of.
	SurroundURL string
	// AudioTracks are the audio tracks of the video of a stream, when it
	// has more than one and YouTube told them, the original first, and
	// AudioTrack the ID of the one that plays (audiotrack.go).
	AudioTracks []AudioTrack
	AudioTrack  string
	// Track is the track that plays: for a Spotify track played from
	// YouTube Music, its recording there.
	Track media.Track
	// Live is set for the stream of a live video, as it goes on: it has no
	// length, and can't seek.
	Live bool
	// File is set when it is a file of this computer that plays in place
	// of the track's stream (#680).
	File bool
	// Cached is set when the audio plays without the network, as a download or
	// the offline cache's copy.
	Cached bool
}

// audio returns the URL of the audio of a stream to play: its 5.1
// surround audio when surround is set and it has some, else its stereo
// audio.
func (s Source) audio(surround bool) string {
	if surround && s.SurroundURL != "" {
		return s.SurroundURL
	}
	return s.URL
}

// retryMark starts what a try again of a stream adds to the URL of its
// audio, for the engine to load it anew (loadAudio).
const retryMark = "?retry="

// PlaysAs reports whether loaded, the URL of what the engine loaded, is the
// audio of a stream, tried again or not, and whether it is its 5.1 surround
// audio.
func (s Source) PlaysAs(loaded string) (surround, ok bool) {
	loaded, _, _ = strings.Cut(loaded, retryMark)
	if s.Mode != ModeStream || loaded == "" {
		return false, false
	}
	surround = loaded == s.SurroundURL
	return surround, surround || loaded == s.URL
}

// Item is an entry of the queue.
type Item struct {
	// UID tells apart two entries of the same track.
	UID   string
	Track media.Track
	// Radio is set for tracks a radio added at the end of the queue, as
	// autoplay's, while the last track played or once it ended.
	Radio bool
	// Suggested is set for a song Smart Shuffle mixed into the shuffled
	// queue (smartshuffle.go). It is never in the queue's own order.
	Suggested bool
	// Skip tells why the queue passes over the entry as it moves on, as
	// SkipDisliked or SkipMadeWithAI, or is "" for one that plays.
	Skip string
	// Chosen is set for an entry the user chose to play, as a track they
	// played or queued by itself: it plays, though the queue would pass
	// over it otherwise.
	Chosen bool
	// Tags counts the changes of what its track says since it was queued,
	// as its file's tags, or what a station has on air (Retagged), or a
	// music video that became its song: what shows the entry is made again
	// with it.
	Tags int
	// Other is the official music video the song Track stands for, or the
	// song of the video Track is, nil for an entry that never changed
	// between them (song.go).
	Other *media.Track
	// AsVideo is set for a music video that plays itself, as the user chose
	// it, or as its song couldn't play.
	AsVideo bool
	// ListedSong is set for an entry with Other whose list held the song: the
	// user chose its video, and it doesn't go back to that by itself.
	ListedSong bool
}

// Why the queue passes over an entry, while the settings skip those:
// SkipDisliked a track the user disliked, SkipBlocked one by an artist they
// blocked, whatever the settings say, SkipMadeWithAI one YouTube labels as
// made with AI, SkipMusicVideo a music video while they hide those.
const (
	SkipDisliked   = "disliked"
	SkipBlocked    = "blocked artist"
	SkipMadeWithAI = "made with AI"
	SkipMusicVideo = "music video"
)

// State is what the player does. Its Queue is shared: don't change it.
type State struct {
	Queue []Item
	// QueueID is the active queue's, and Queues lists those kept, the
	// active one included (queues.go): Queue is the active queue's.
	QueueID string
	Queues  []QueueInfo
	// Index is the current entry's, or -1.
	Index     int
	Playing   bool
	Buffering bool
	Position  time.Duration
	Duration  time.Duration
	Shuffle   bool
	Repeat    Repeat
	// Volume is from 0 to 1, without Muted.
	Volume float64
	Muted  bool
	// Loading is set from when a track is asked to play until it sounds or
	// fails: it can't be paused or moved meanwhile, only left for another
	// track.
	Loading bool
	// Error is why the current track couldn't play.
	Error string
	// Source is how the current track plays, once prepared.
	Source *Source
	// Waiting is set while the current track waits for the network, at
	// Position, or at the end of the queue the radio does; WillPlay tells
	// whether it plays once the network answers, which play and pause
	// change meanwhile.
	Waiting  bool
	WillPlay bool
	// Live is set while the current track is a live stream, once its
	// stream was found: it plays without a length, can't seek, and never
	// ends of itself, but when its broadcast does.
	Live bool
	// Parts are the parts of the current track the player passes over, as
	// SponsorBlock marks them and the settings skip them, in order, once
	// known (parts.go); Highlight is where its highlight is, while the
	// settings show it, or 0.
	Parts     []Part
	Highlight time.Duration
	// Mix is how the current entry blends into the next, as Crossfade and
	// Automix plan it once a song is measured, or nil (automix.go).
	Mix *Mix
	// Speed is the speed the current track plays at, at its own pitch: 1 is
	// its own speed. What MixMusic's own engine plays takes the settings'
	// speed of its kind; Spotify plays its own tracks at their own. Under a
	// sound mood that shifts it, it is the rate heard: the speed set on the
	// mood's tape, Shift.
	Speed float64
	// Mood is the sound mood the current track plays in, MoodOff for none,
	// and Shift the speed of its tape, in Speed, 1 for none (mood.go).
	Mood  settings.Mood
	Shift float64
	// Pitch is the pitch set that the current track plays at, in
	// semitones up, or down below 0: the settings' of songs, 0 for none,
	// as of an episode, or under a sound mood (pitch.go).
	Pitch float64
	// PitchFollows is set while the current track's speed moves its pitch
	// too, as a record's does, Pitch on that: a song, with Keep the pitch
	// off.
	PitchFollows bool
	// Remote is set while the streams play on a device away from the
	// computer, as a cast device (SetOutput): Volume and Muted are its own.
	Remote bool
	// Sleep is the sleep timer that runs, or nil (sleep.go).
	Sleep *Sleep
	// Loop is the part of the current track marked for the A-B loop, or
	// nil (abloop.go): it repeats once B is marked.
	Loop *Loop
}

// Current returns the current entry.
func (s State) Current() (Item, bool) {
	if s.Index < 0 || s.Index >= len(s.Queue) {
		return Item{}, false
	}
	return s.Queue[s.Index], true
}

// UpNext returns the entry that plays after the current one, past those
// the queue passes over.
func (s State) UpNext() (Item, bool) {
	if s.Repeat == RepeatOne {
		return s.Current()
	}
	if i := s.nextIndex(); i >= 0 {
		return s.Queue[i], true
	}
	return Item{}, false
}

// nextIndex is the index of the entry the queue moves on to from the
// current one, or -1: the first after it that the queue doesn't pass over,
// or when it repeats, the first from its start, the current one included.
func (s State) nextIndex() int {
	for i := max(s.Index+1, 0); i < len(s.Queue); i++ {
		if s.Queue[i].Skip == "" {
			return i
		}
	}
	if s.Repeat == RepeatAll {
		for i := 0; i <= s.Index && i < len(s.Queue); i++ {
			if s.Queue[i].Skip == "" {
				return i
			}
		}
	}
	return -1
}

// Event is what changed.
type Event int

const (
	// TrackChange: another entry is current.
	TrackChange Event = iota
	// StateChange: the player plays, pauses or failed.
	StateChange
	// Progress: the position moved.
	Progress
	// QueueChange: the queue changed.
	QueueChange
)

// Notice is something to tell the user.
type Notice struct {
	Message string
	Error   bool
	// Failure names the track that couldn't play it tells of, for
	// FailureOf: 0 for none.
	Failure int
	// Settings is set when the playback settings change what it tells.
	Settings bool
	// AsAccount is set when the user's account may play the track that
	// couldn't play, once, as for one YouTube asks to sign in to play
	// while Play audio as your account is off (#644).
	AsAccount bool
	// Proxy is set when it tells of a request that failed at the proxy
	// MixMusic connects through, which it names, and whose settings
	// change it (#660).
	Proxy bool
	// Undo, when set, takes back what it tells, as the user asks.
	Undo func()
}

// Now is what plays, as the app tells the tray, notifications and the
// system's media controls.
type Now struct {
	Track   *media.Track
	Playing bool
	// Loading is set while the track is asked to play and doesn't yet: as
	// one track ends and the next loads, it is set and Playing isn't.
	Loading bool
	// Waiting is set while the track waits for the network, to play on once
	// it answers: neither Playing nor Loading is set then. Paused meanwhile,
	// it isn't set.
	Waiting  bool
	Position time.Duration
	Duration time.Duration
	// Skipped is how long the parts of the track that the player passes
	// over last, which plays and scrobbles leave out (parts.go).
	Skipped time.Duration
	// Live is set for a live stream, which has no length: Position is how
	// long it played.
	Live bool
	// Volume is 0 when muted.
	Volume  float64
	Shuffle bool
	Repeat  Repeat
	// Speed is the speed the track plays at, 1 its own: Position and
	// Duration are the track's own time, which moves on at Speed.
	Speed float64
}

// Saved is the queue as it survives a restart.
type Saved struct {
	// ID names the queue among the several kept (queues.go): "" for a
	// queue kept before there were several.
	ID string `json:"id,omitempty"`
	// Tracks is the part of the queue kept: the whole queue up to savedMax
	// tracks, else the savedMax around the current one.
	Tracks []media.Track `json:"tracks"`
	// Index is the current track's place in Tracks, or -1.
	Index    int    `json:"index"`
	Position int    `json:"position"` // in milliseconds
	Shuffle  bool   `json:"shuffle"`
	Repeat   Repeat `json:"repeat"`
	// Radio holds the indexes in Tracks of the entries a radio added.
	Radio []int `json:"radio,omitempty"`
	// Suggested holds the indexes in Tracks of the songs Smart Shuffle
	// mixed in.
	Suggested []int `json:"suggested,omitempty"`
	// Order is the queue's own order while it is shuffled, which turning
	// shuffle off puts back: the indexes in Tracks of its entries.
	Order []int `json:"order,omitempty"`
	// Unplayed holds the indexes of the entries before Index that haven't
	// played, as a list started in its middle leaves them.
	Unplayed []int `json:"unplayed,omitempty"`
	// Chosen holds the indexes of the entries the user chose to play.
	Chosen []int `json:"chosen,omitempty"`
	// Others holds, by their index, the Other of the entries that have one,
	// AsVideo the indexes of the music videos that play themselves, and
	// ListedSongs those of the entries whose list held the song.
	Others      map[int]media.Track `json:"others,omitempty"`
	AsVideo     []int               `json:"asVideo,omitempty"`
	ListedSongs []int               `json:"listedSongs,omitempty"`
}

// ErrOffline is why a track can't play while the network is gone. The
// services wrap the error they met with it, as fmt.Errorf("%w: %v",
// ErrOffline, err): the track waits for the network then.
var ErrOffline = errors.New("no network")

// Network is what the player asks of the app of the network, when its
// Services have it too: without, a track never waits for the network.
type Network interface {
	// Online reports whether the network answers.
	Online(ctx context.Context) bool
	// WaitOnline returns once the network answers, or ctx ends.
	WaitOnline(ctx context.Context) error
	// KickOnline has a WaitOnline check the network at once.
	KickOnline()
}

// Offline is what the player asks of the app of the tracks that play
// without the network, when its Services have it too: without, every
// track that can't play for want of the network waits for it.
type Offline interface {
	// Offline reports, without asking the network, whether it was found
	// gone.
	Offline() bool
	// PlaysOffline reports whether track plays without the network: it is
	// downloaded, or the offline cache holds it.
	PlaysOffline(track media.Track) bool
}

// StandIn is what the player asks of the app, when its Services have it
// too: a file of this computer that plays in place of a stream that
// failed (#680).
type StandIn interface {
	// StandIn returns the source of the one file that is the song of
	// track, while the settings let it play by itself: false when none is
	// or more than one is.
	StandIn(track media.Track) (Source, bool)
}

// Services are what the player asks of the app.
type Services interface {
	// Prepare finds how track plays; PrepareStream how it plays from
	// YouTube Music.
	Prepare(ctx context.Context, track media.Track) (Source, error)
	PrepareStream(ctx context.Context, track media.Track) (Source, error)
	// StreamFailure tells why the stream of track failed, or nil.
	StreamFailure(track media.Track) error
	// RecordPlay counts a play of track.
	RecordPlay(track media.Track)
	// Radio returns tracks like track.
	Radio(ctx context.Context, track media.Track) ([]media.Track, error)
	// NextEpisode returns the episode of track's show that came out next
	// after it, and that the user hasn't heard: false when the show has
	// none. Autoplay plays it when the queue ends on an episode (#589).
	NextEpisode(ctx context.Context, track media.Track) (media.Track, bool, error)
	// Skip tells why the queue passes over track as it moves on, as the
	// settings ask: SkipBlocked for a track by an artist the user blocked,
	// SkipDisliked for a track the user disliked while they skip those, or
	// "" for one that plays.
	Skip(track media.Track) string
	Settings() settings.Settings
	// SaveVolume keeps the volume in the settings, as volume.Saved gives
	// it.
	SaveVolume(v float64)
	// Report tells the app what plays.
	Report(now Now)
	// SaveQueue keeps the queue for the next start.
	SaveQueue(saved Saved)
}

// Stream is MixMusic's own audio engine, as *audio.Engine, whose events
// the player takes as an audio.Events. Its speeds keep the pitch: 1 plays
// a track at its own speed.
type Stream interface {
	// Load and Crossfade start a track as cue asks, as the engine's do.
	Load(url string, cue audio.Cue) error
	// Preload loads the next track on the engine's other deck, armed to
	// follow the one that plays on its next sample as cue asks: Preload
	// of the track it holds takes cue alone, as the engine's does.
	Preload(url string, cue audio.Cue)
	Crossfade(url string, d time.Duration, cue audio.Cue) error
	// Fading reports whether the crossfade Crossfade started plays on, as
	// the engine's does: a next track whose audio is late, or a pause,
	// holds it past its seconds.
	Fading() bool
	Play() error
	Pause()
	Stop()
	Unload()
	Seek(t time.Duration)
	SetVolume(v float64)
	// SetSpeed plays the track loaded at speed.
	SetSpeed(speed float64)
	// SetMood plays the track loaded in the sound mood m: its tape's
	// shift moves its pitch with its speed (mood.go).
	SetMood(m audio.Mood)
}

// These are the times the player keeps; tests shorten them.
var (
	// failDelay is how long a track that couldn't play shows its error
	// before the next one plays.
	failDelay = 2500 * time.Millisecond
	// reportEvery and saveEvery are how often the position is reported
	// and the queue saved, at most.
	reportEvery = time.Second
	saveEvery   = 2 * time.Second
	// saveVolumeAfter is how long the volume stays still before the
	// settings keep it.
	saveVolumeAfter = 600 * time.Millisecond
	// retryWaits are how long the player waits before each try of a stream
	// that broke off after it played, as when the network dropped, in
	// turn: once they ran out, the track fails.
	retryWaits = []time.Duration{time.Second, 3 * time.Second, 9 * time.Second}
	// stallCheck is how long a stream buffers before the player asks
	// whether the network answers.
	stallCheck = 8 * time.Second
	// wakeRefresh bounds how long, after the computer woke, the player
	// waits for the network to find the current track's stream again.
	wakeRefresh = 2 * time.Minute
	// slowStart is how long a stream takes to sound before the log tells.
	slowStart = 2 * time.Second
)

const (
	// maxFailures stops the queue skipping on when nothing plays, as
	// offline.
	maxFailures = 3
	// countAfter is how long a track plays before it counts as played, or
	// half of a shorter one.
	countAfter = 30 * time.Second
	// prepareAfter is how long a track plays before the next one's stream
	// is found, so that skipping to it is quick, and prefetchAfter how long
	// before its audio is downloaded too.
	prepareAfter  = time.Second
	prefetchAfter = 10 * time.Second
	// restartAfter is how long into a track, heard at its speed, Previous
	// goes back to its start.
	restartAfter = 3 * time.Second
	// radioMax is how many tracks a radio adds at most.
	radioMax = 25
	// savedMax is how many tracks of the queue are kept, at most: the
	// current one and those around it.
	savedMax = 500
	// retryHold is how far a stream that was tried again plays on before a
	// later break has all of retryWaits again.
	retryHold = 10 * time.Second
	// savedBefore is how many of the tracks before the current one are
	// kept when those after it would fill what is kept.
	savedBefore = 50
)

// retryState is how the current load tries its stream again after it
// broke off: playAt and crossfadeTo start it over, so that each play of
// an entry has all its tries.
type retryState struct {
	// played is set once the stream played in the load. One that breaks
	// off then is tried len(retryWaits) times, after a longer wait each
	// time; one that never played is tried once, at once, as a stream
	// YouTube refused, or that can't be decoded, seldom plays a moment
	// later.
	played bool
	// n is the tries since the stream last held.
	n int
	// from is where the last try resumed, or where the user seeked to
	// since: the stream holds once it played on to retryHold past it.
	from time.Duration
	// why is why the stream stopped, before the last try, and dur the
	// longest it told it was, until then.
	why error
	dur time.Duration
}

// savedWindow returns the entries kept of a queue of n, whose current
// entry is at index, or -1: all of them up to savedMax, else savedMax
// around the current one, savedBefore of them before it and the rest
// after it, or more before it when fewer come after.
func savedWindow(n, index int) (from, to int) {
	if n <= savedMax {
		return 0, n
	}
	from = max(index-savedBefore, 0)
	to = min(from+savedMax, n)
	return max(to-savedMax, 0), to
}

// Player plays the queue. Its methods are safe for concurrent use, and
// return at once: the player does what they ask on its own goroutine.
type Player struct {
	svc     Services
	stream  Stream
	connect *connectEngine
	// remote is the Spotify Connect device Spotify tracks play on, and
	// here MixMusic's own Spotify device, nil where it can't play Spotify
	// itself; connect plays on one of them.
	remote, here Device
	ctx          context.Context
	cancel       context.CancelFunc

	mu      sync.Mutex
	tasks   []func()
	closed  bool
	snap    State
	subs    []*func(Event)
	noticed []*func(Notice)
	wake    chan struct{}
	done    chan struct{}
	// version counts the states published, of which snap is the last;
	// snapOrder and snapPlayed are the player's unshuffled and played as
	// they were then, which the queue keeps with it.
	version    uint64
	snapOrder  []Item
	snapPlayed map[string]bool
	// snapHome is the computer's volume as it was then, which the settings
	// keep while the streams play on a remote output.
	snapHome float64
	// sounding is the time the current entry sounded (heard.go), on clock,
	// which tests set.
	sounding heardState
	clock    func() time.Time
	// snapHeard is the time the current entry sounded then, which Flush
	// tells (heard.go).
	snapHeard heardState
	// lengthTold is the entry whose stream's length the app was told
	// (heard.go).
	lengthTold string

	// writing orders the writes of the queue: written is the version of
	// the state the last of them kept.
	writing sync.Mutex
	written uint64

	// What follows belongs to the player's goroutine.
	s       State
	events  []Event
	notices []Notice
	// saveAsked is set once a task asked to save the queue, and saveDue
	// once the throttle lets it be written, as the task publishes it.
	saveAsked   bool
	saveDue     bool
	loadToken   int
	retry       retryState
	counted     string
	prepared    string
	prefetched  string
	crossfading bool
	failures    int
	// warned holds what fellBack told, to tell it once.
	warned map[string]bool
	// failed keeps the tracks that couldn't play, and what was tried of
	// the current one (failures.go).
	failed failing
	// errorWords says the errors of the notices (errorwords.go).
	errorWords errorWords
	// toldAhead are the tracks the app was last told to fetch whole ahead
	// (fetchahead.go).
	toldAhead []media.Track
	// unshuffled is the queue in its own order while it is shuffled, and
	// played the entries that became current since the queue was filled,
	// by UID. Neither is changed in place, as what is published shares
	// them.
	unshuffled []Item
	played     map[string]bool
	// loaded is set while the stream engine has the current track, and
	// atEnd when the queue ran out at its end, which the engine ended.
	loaded bool
	atEnd  bool
	// paused is set while the engine holds the current track paused, as
	// the user paused it, the system interrupted it or it loaded paused, or
	// atEnd: a stream that breaks off then stays paused once tried again, as
	// does one that loads in other audio of the track.
	paused bool
	// told is the last 5.1 surround audio YouTube told of after its stream
	// was found, which the stream takes as it loads (surroundtold.go).
	told toldSurround
	// albums is how the next entry plays, as it was prepared, which tells
	// whether a Spotify album plays straight on into it (gapless.go).
	albums gaplessState
	// ahead is the next entry's audio the engine holds on its other deck,
	// which follows the current track on its next sample (follow.go).
	ahead aheadState
	// stopWait stops the wait for the network under way, if any; radioWaits
	// is set when the radio waits, at the end of the queue, rather than the
	// current track. toldOffline is set once the user was told that the
	// network is gone, until it answers.
	stopWait    context.CancelFunc
	radioWaits  bool
	toldOffline bool
	// stalls counts the stream's Buffering events, so that a check of the
	// network after one tells it is the last.
	stalls int
	// offlineSkips counts the entries skipped for want of the network,
	// or of their source (sourcedown.go), since a track last played: no
	// more than the queue holds are.
	offlineSkips int
	// toldDown is when the user was last told that a source doesn't
	// answer.
	toldDown time.Time
	// askedAt is when the current track was asked to play, from askedFrom,
	// until it sounds: the log tells when that took long.
	askedAt   time.Time
	askedFrom time.Duration
	// unsounded is set from when the engine gets a stream to play until its
	// time moves past soundFrom. The engine tells it plays as soon as it
	// holds the stream, before any audio arrives, which YouTube may hold
	// back for seconds: the track loads until then.
	unsounded   bool
	soundFrom   time.Duration
	uidSeq      int
	lastToggle  time.Time
	reporting   throttle
	saving      throttle
	volumeTimer *time.Timer
	// spotifyMode is the settings' Spotify playback the current track
	// started with; skipDisliked and skipAI whether the settings skip the
	// tracks the user disliked, and those YouTube labels as made with AI.
	spotifyMode  settings.SpotifyPlayback
	skipDisliked bool
	skipAI       bool
	// hideExplicit is whether the settings hide explicit content, whose
	// songs never play (explicit.go).
	hideExplicit bool
	// hideVideos is whether the settings hide music videos, which the queue
	// passes over unless chosen (videos.go).
	hideVideos bool
	// videos is whether the settings show the picture of music videos,
	// which play as their songs otherwise, and songs the lookups of those
	// of the entries ahead (song.go).
	videos bool
	songs  songAsks
	// passing is what the player keeps of passing over entries as it moves
	// on.
	passing passState
	// radioAhead is autoplay's radio asked for while the last entry of the
	// queue plays, or nil (radioahead.go).
	radioAhead *radioAhead
	// smart is what it keeps of Smart Shuffle (smartshuffle.go).
	smart smartShuffle
	// parts is what it keeps of the parts of tracks it passes over
	// (parts.go).
	parts partState
	// mix is what it keeps of the songs' ends and their blends
	// (automix.go).
	mix mixState
	// surround is whether streams play their 5.1 surround audio, as the
	// settings ask, when they have some; stereoOnly is set once the current
	// entry's 5.1 audio failed, which then plays in stereo.
	surround   bool
	stereoOnly bool
	// track is what it keeps of the audio tracks of streams: the settings'
	// language, and the one the user chose (audiotrack.go).
	track trackState
	// readying is the preparation of the current entry's 5.1 audio under way
	// while its stereo audio plays, readySeq counts those started, readyURL
	// is its 5.1 audio found ready, which plays at once, and inSurround is
	// set while the engine has its 5.1 audio rather than its stereo audio
	// (surroundready.go).
	readying   readying
	readySeq   int
	readyURL   string
	inSurround bool
	// requality is the search under way of the current entry's audio in
	// another quality the user chose, and qualitySeq counts those started
	// (anotherquality.go).
	requality  requality
	qualitySeq int
	// curve is the volume's curve, as the settings ask: a change has the
	// device play the volume on the new one.
	curve volume.Curve
	// out is where the streams play, and home the computer's volume while
	// they play on a remote output; engine is the stream the player was
	// made with, which stream is again back on the computer.
	out    Output
	home   homeVolume
	engine Stream
	// sleep is what the sleep timer keeps beside State.Sleep (sleep.go).
	sleep sleepState
	// other is what giving way to other apps' sound keeps (othersound.go).
	other otherState
	// zero is what pausing at volume 0 keeps (volumezero.go).
	zero zeroState
	// mood is how the engine plays State.Mood (mood.go).
	mood audio.Mood
	// queueTold is what the stream that queues the next entries was last
	// told of them (queuer.go).
	queueTold queueTold
	// slots are the queues kept, in the order they were made, activeID the
	// active one's; nameFor is what a play that replaces the queue names
	// it; queueGen counts the switches (queues.go).
	slots    []slot
	activeID string
	nameFor  string
	queueGen int
	// set is what the app keeps of the queues but the active one, setSeq
	// counts its changes; snapSet and snapSetSeq are the last published,
	// and setWritten the last kept.
	set        SavedQueues
	setSeq     uint64
	snapSet    SavedQueues
	snapSetSeq uint64
	setWritten uint64
}

// New returns a player of the queue saved, which plays through stream and
// device. It doesn't play until asked.
func New(svc Services, stream Stream, device Device, saved Saved) *Player {
	p := &Player{
		svc:       svc,
		stream:    stream,
		wake:      make(chan struct{}, 1),
		done:      make(chan struct{}),
		reporting: throttle{every: reportEvery},
		saving:    throttle{every: saveEvery},
		clock:     time.Now,
	}
	p.ctx, p.cancel = context.WithCancel(context.Background())
	p.remote = device
	p.connect = &connectEngine{p: p, device: device, tickEvery: connectTick, askEvery: connectAskEvery, askDefault: connectAskEvery,
		settle: connectSettle, settleDefault: connectSettle, goOn: connectGoOn}
	st := svc.Settings()
	p.s = State{Index: -1, Repeat: RepeatOff, Volume: volume.Of(st.Volume), Speed: 1}
	p.spotifyMode, p.skipDisliked, p.skipAI = st.SpotifyPlays(), st.SkipDisliked, st.SkipAI
	p.hideExplicit, p.hideVideos, p.videos = st.HideExplicit, st.HideMusicVideos, st.MusicVideos
	p.parts.settings = st.SkipParts
	p.surround = st.Surround
	p.track.language = st.AudioLanguage
	p.curve = st.VolumeCurve
	p.smart.on = st.SmartShuffle
	p.otherSettings(st)
	p.zeroSettings(st)
	p.install(p.queueFrom(saved))
	p.initQueues(saved)
	p.snap = p.s
	go p.run()
	p.do(p.apply)
	return p
}

// SpotifyHere has the player play the Spotify tracks that play in
// MixMusic itself on d, MixMusic's own Spotify device; nil, as at first,
// has them play from YouTube Music.
func (p *Player) SpotifyHere(d Device) {
	p.do(func() {
		p.here = d
		// A Spotify track that plays on the device isn't passed over for
		// the label of its recording on YouTube Music.
		p.reflag()
	})
}

// HereChanged takes in MixMusic's own Spotify device telling that what it
// plays changed, as its track ended or it went on to the next: the player
// asks it at once, rather than at its next report.
func (p *Player) HereChanged() {
	p.do(func() {
		if p.here != nil && p.connect.device == p.here {
			p.connect.changed()
		}
	})
}

// HereFailed takes in MixMusic's own Spotify device failing under the track
// it plays, as it stood still or ended. With why nil, the track is played on
// it again from where it was; else it plays on from YouTube Music, with a
// notice of why, as a track the device fails to start does.
func (p *Player) HereFailed(why error) {
	p.do(func() {
		entry, ok := p.s.Current()
		if !ok || p.here == nil || p.connect.device != p.here || !p.connect.active() || p.s.Source == nil {
			return
		}
		at, playing := p.connect.progress, p.connect.playing
		p.s.Buffering, p.s.Loading = true, playing
		p.emit(StateChange)
		p.report()
		if why == nil {
			p.playOnDevice(p.loadToken, entry, *p.s.Source, at, playing, p.here)
			return
		}
		p.connect.stop(false)
		p.fellBack(why)
		p.streamInstead(p.loadToken, entry, at, playing)
	})
}

// Close stops the player's goroutine and its following of a Spotify
// device. The engines stay as they are.
func (p *Player) Close() {
	p.do(func() {
		p.connect.stop(false)
		p.otherStopped()
	})
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
	p.cancel()
	p.poke()
	<-p.done
}

// State returns what the player does.
func (p *Player) State() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.snap
}

// Subscribe has fn told of every change, on the player's goroutine, until
// the returned function is called. fn must return quickly.
func (p *Player) Subscribe(fn func(Event)) (cancel func()) {
	f := &fn
	p.mu.Lock()
	p.subs = append(p.subs, f)
	p.mu.Unlock()
	return func() {
		p.mu.Lock()
		p.subs = slices.DeleteFunc(slices.Clone(p.subs), func(g *func(Event)) bool { return g == f })
		p.mu.Unlock()
	}
}

// Notices has fn told what the user should know, on the player's
// goroutine, until the returned function is called.
func (p *Player) Notices(fn func(Notice)) (cancel func()) {
	f := &fn
	p.mu.Lock()
	p.noticed = append(p.noticed, f)
	p.mu.Unlock()
	return func() {
		p.mu.Lock()
		p.noticed = slices.DeleteFunc(slices.Clone(p.noticed), func(g *func(Notice)) bool { return g == f })
		p.mu.Unlock()
	}
}

// do runs fn on the player's goroutine, after what came before it.
func (p *Player) do(fn func()) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.tasks = append(p.tasks, fn)
	p.mu.Unlock()
	p.poke()
}

// Await returns once the work queued before it has run: for the commands
// that answer with the state they leave, as the programs that control
// MixMusic do.
func (p *Player) Await() {
	done := make(chan struct{})
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.tasks = append(p.tasks, func() { close(done) })
	p.mu.Unlock()
	p.poke()
	select {
	case <-done:
	case <-p.ctx.Done():
	}
}

func (p *Player) poke() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *Player) run() {
	defer close(p.done)
	for {
		p.mu.Lock()
		tasks := p.tasks
		p.tasks = nil
		closed := p.closed
		p.mu.Unlock()
		if len(tasks) == 0 {
			if closed {
				return
			}
			<-p.wake
			continue
		}
		for _, fn := range tasks {
			p.saveAsked = false
			fn()
			// An entry that stopped being current tells how long it
			// sounded (heard.go).
			p.heardEntry()
			// The next track follows the current one as the state now lets
			// it (follow.go), and a stream that queues the next ones has them
			// as they are now (queuer.go).
			p.arm()
			p.otherSync()
			p.zeroSync()
			p.tellQueue()
			// The app fetches the tracks after it the queue now plays
			// (fetchahead.go).
			p.tellAhead()
			if !p.saveAsked && slices.Contains(p.events, QueueChange) {
				// An edit of the queue is kept, also while nothing plays to
				// report it.
				p.save()
			}
			p.publish()
			if p.saveDue {
				p.saveDue = false
				go p.writeQueue()
			}
		}
	}
}

// publish shows readers the state, and tells subscribers what changed.
func (p *Player) publish() {
	events, notices := p.events, p.notices
	p.events, p.notices = nil, nil
	p.mu.Lock()
	p.snap = p.s
	p.snapOrder, p.snapPlayed = p.unshuffled, p.played
	p.snapHome = p.home.volume
	p.snapHeard = p.sounding
	p.snapSet, p.snapSetSeq = p.set, p.setSeq
	p.version++
	subs, noticed := p.subs, p.noticed
	p.mu.Unlock()
	for _, e := range events {
		for _, fn := range subs {
			(*fn)(e)
		}
	}
	for _, n := range notices {
		for _, fn := range noticed {
			(*fn)(n)
		}
	}
}

func (p *Player) emit(e Event) {
	if !slices.Contains(p.events, e) {
		p.events = append(p.events, e)
	}
}

func (p *Player) notify(n Notice) { p.notices = append(p.notices, n) }

// await runs work beside the player's goroutine, and then on it with what
// work returned. Nothing comes back once the player closed.
func await[T any](p *Player, work func(ctx context.Context) (T, error), then func(T, error)) {
	go func() {
		v, err := work(p.ctx)
		p.do(func() { then(v, err) })
	}()
}

// after runs fn on the player's goroutine after d.
func (p *Player) after(d time.Duration, fn func()) *time.Timer {
	return time.AfterFunc(d, func() { p.do(fn) })
}

// throttle runs a function at most once every interval, the last call
// included, on the player's goroutine.
type throttle struct {
	every   time.Duration
	last    time.Time
	timer   *time.Timer
	pending bool
}

func (t *throttle) call(p *Player, fn func()) {
	now := time.Now()
	if now.Sub(t.last) >= t.every {
		t.last, t.pending = now, false
		fn()
		return
	}
	t.pending = true
	if t.timer == nil {
		t.timer = p.after(t.every-now.Sub(t.last), func() {
			t.timer = nil
			if t.pending {
				t.last, t.pending = time.Now(), false
				fn()
			}
		})
	}
}

func (p *Player) item(t media.Track, radio bool) Item {
	p.uidSeq++
	return Item{UID: strconv.FormatInt(time.Now().UnixMilli(), 36) + "-" + strconv.Itoa(p.uidSeq), Track: t, Radio: radio,
		Skip: p.skipOf(t)}
}

// marks is which of n entries a saved queue's indexes name; it leaves out
// those past them.
func marks(indexes []int, n int) []bool {
	out := make([]bool, n)
	for _, i := range indexes {
		if i >= 0 && i < n {
			out[i] = true
		}
	}
	return out
}

// ordered is q in the order of a saved queue's Order: the entries it names,
// once each, then those it leaves out.
func ordered(q []Item, order []int) []Item {
	out := make([]Item, 0, len(q))
	seen := make([]bool, len(q))
	for _, i := range order {
		if i >= 0 && i < len(q) && !seen[i] {
			seen[i] = true
			out = append(out, q[i])
		}
	}
	for i, it := range q {
		if !seen[i] {
			out = append(out, it)
		}
	}
	return out
}

func ms(v int) time.Duration { return time.Duration(v) * time.Millisecond }
