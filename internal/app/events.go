package app

import (
	"slices"
	"sync"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Repeat is the repeat mode of the queue.
type Repeat string

const (
	RepeatOff Repeat = "off"
	RepeatAll Repeat = "all"
	RepeatOne Repeat = "one"
)

// NowPlaying is what the player plays, as it reports it to the tray,
// notifications, the system's media controls, Discord and Last.fm.
type NowPlaying struct {
	Track   *media.Track `json:"track"`
	Playing bool         `json:"playing"`
	// Loading is set while the track is asked to play and doesn't yet.
	Loading bool `json:"loading"`
	// Waiting is set while the track waits for the network, to play on once
	// it answers, neither Playing nor Loading: the windows read that of the
	// player.
	Waiting    bool    `json:"-"`
	PositionMs int     `json:"positionMs"`
	DurationMs int     `json:"durationMs"`
	Volume     float64 `json:"volume"`
	Shuffle    bool    `json:"shuffle"`
	Repeat     Repeat  `json:"repeat"`
	Liked      bool    `json:"liked"`
	// Live is set for a live stream, which has no length: PositionMs is
	// how long it played.
	Live bool `json:"live,omitempty"`
	// SkippedMs is how long the parts of the track the player passes over
	// last, which scrobbles leave out (#548): the windows don't hear it.
	SkippedMs int `json:"-"`
	// Speed is the speed the track plays at, 1 its own, as is 0: the
	// position is the track's own time, which moves on at it.
	Speed float64 `json:"speed,omitempty"`
}

// plays reports whether the track plays, or loads to play: the player
// loads a track only to play it, and it plays once loaded. Between two
// tracks, the next loads with the player paused: that isn't a pause. A
// track that fails is reported as neither.
func (np NowPlaying) plays() bool { return np.Track != nil && (np.Playing || np.Loading) }

// speed returns the speed the track plays at.
func (np NowPlaying) speed() float64 {
	if np.Speed > 0 {
		return np.Speed
	}
	return 1
}

// Command is something the player is asked to do from outside its
// window: the tray, media keys, the system's media controls, a deep link.
type Command string

const (
	CommandToggle   Command = "toggle"
	CommandPlay     Command = "play"
	CommandPause    Command = "pause"
	CommandNext     Command = "next"
	CommandPrevious Command = "previous"
	CommandSeek     Command = "seek"
	CommandVolume   Command = "volume"
	// CommandVolumeBy turns the volume up or down by Value, from -1 to 1.
	CommandVolumeBy Command = "volumeBy"
	CommandMute     Command = "mute"
	CommandLike     Command = "like"
	CommandDislike  Command = "dislike"
	CommandShuffle  Command = "shuffle"
	CommandRepeat   Command = "repeat"
	// CommandPlayTrack plays the track of TrackID.
	CommandPlayTrack Command = "playTrack"
)

// PlayerCommand is a Command with its argument: the position in
// milliseconds to seek to, the volume from 0 to 1, or its change.
type PlayerCommand struct {
	Command Command `json:"command"`
	Value   float64 `json:"value,omitempty"`
	TrackID string  `json:"trackId,omitempty"`
}

// watchers are told when the settings, the accounts, the add-ons or the
// updates change: the windows read them again then.
var watchers struct {
	mu  sync.Mutex
	fns []*func()
}

// notify tells the watchers the app's state changed.
func notify() {
	watchers.mu.Lock()
	fns := watchers.fns
	watchers.mu.Unlock()
	for _, fn := range fns {
		(*fn)()
	}
}

// Watch has fn told, from any goroutine, when the settings, the accounts,
// the add-ons or the updates change, until cancel.
func (a *App) Watch(fn func()) (cancel func()) {
	f := &fn
	watchers.mu.Lock()
	watchers.fns = append(slices.Clone(watchers.fns), f)
	watchers.mu.Unlock()
	return func() {
		watchers.mu.Lock()
		watchers.fns = slices.DeleteFunc(slices.Clone(watchers.fns), func(g *func()) bool { return g == f })
		watchers.mu.Unlock()
	}
}
