package app

// The player: the queue played in Go (internal/player), through
// MixMusic's own audio engine and Spotify's devices, with the services of
// Player.

import (
	"context"
	"log"
	"path/filepath"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/internal/volume"
)

// GoPlayer returns the native interface's player, or nil while the web
// interface plays.
func (a *App) GoPlayer() *player.Player { return a.goPlayer.Load() }

// startGoPlayer makes the native interface's player, of the queue kept
// from the last run, which plays nothing until asked.
func (a *App) startGoPlayer() (*player.Player, error) {
	if p := a.goPlayer.Load(); p != nil {
		return p, nil
	}
	e := a.nativeEngine()
	if e == nil {
		return nil, noNative()
	}
	queue, err := store.Open(filepath.Join(a.opts.DataDir, "queue.json"), player.Saved{})
	if err != nil {
		return nil, err
	}
	a.queue = queue
	// The queues besides the active one: a file that can't be read leaves
	// the one queue, as before there were several.
	if queues, err := store.Open(filepath.Join(a.opts.DataDir, "queues.json"), player.SavedQueues{}); err != nil {
		log.Printf("mixmusic: reading the queues: %v", err)
	} else {
		a.queues = queues
	}
	// A room this computer hosts holds the starts for its guests (roomhost.go).
	p := player.New(playerServices{a}, roomStream{engineStream{a, e}, a}, connectDevice{a}, queue.Get())
	// MixMusic's own Spotify device, of the settings' choice (spotifyown.go),
	// where one of them plays.
	if spotifyPlaysHere || a.soloistRuns() {
		p.SpotifyHere(ownSpotify{a})
	}
	a.speakerAtFirst(p)
	l := newListener()
	a.listen.Store(l)
	p.Subscribe(func(player.Event) { l.follow(p.State()) })
	a.goPlayer.Store(p)
	if carScreen {
		// A car may have started MixMusic, with no window, and ask it for a
		// track: the phone's session listens from now on (carscreen.go).
		a.controls.mu.Lock()
		a.controls.early = true
		a.controls.mu.Unlock()
		a.showControls()
		a.followCar(p)
	}
	a.watchStep(p)
	a.FollowQuality(p)
	// The programs that control MixMusic hear of the player from now on: the
	// server may have started before it, as a restart with control on does.
	if srv := a.overlay.server.Load(); srv != nil {
		srv.Rewatch()
	}
	a.applyEngine(a.settings.Get().Clean())
	return p, nil
}

// speakerAtFirst has a Spotify Connect speaker that p plays on stay where a
// computer's first volume has it, on a phone, a tablet or a TV whose own
// volume is full, as it is at first (#1811).
func (a *App) speakerAtFirst(p *player.Player) {
	if onPhone && a.settings.Get().Volume == 1 {
		p.DeviceAtMost(volume.Of(settings.ComputerVolume))
	}
}

// applyEngine gives the engine the sound of the settings: the equalizer
// and the stages after it, the levelling, Even loudness, the silences it
// passes over, the output of 5.1 surround, and the device it plays on, to
// itself while Exclusive mode is on, which sets the effects aside
// (exclusive.go).
func (a *App) applyEngine(s settings.Settings) {
	e := a.nativeEngine()
	if e == nil {
		return
	}
	all := s
	s = s.SetAside()
	// The volume's curve, on which Spotify in MixMusic plays too
	// (hereDevice.gain).
	e.SetVolumeCurve(s.VolumeCurve)
	applySound(e, s.Equalizer)
	e.SetNormalize(s.Normalize)
	e.SetLoudness(s.Loudness)
	a.applySilence(e, s)
	e.SetLoudnessLevel(float64(s.LoudnessLevel))
	e.SetSurround(s.Surround)
	a.applyOutput(e, all)
}

// commandGoPlayer has the native interface's player do what the tray, the
// media keys, the mini player or a deep link asks.
func (a *App) commandGoPlayer(p *player.Player, cmd PlayerCommand) {
	switch cmd.Command {
	case CommandToggle:
		p.ToggleOnce()
	case CommandPlay:
		p.Play()
	case CommandPause:
		p.Pause()
	case CommandNext:
		p.Next()
	case CommandPrevious:
		p.Previous()
	case CommandSeek:
		p.Seek(fromMs(cmd.Value))
	case CommandVolume:
		p.SetVolume(cmd.Value)
	case CommandVolumeBy:
		p.ChangeVolume(min(max(cmd.Value, -1), 1))
	case CommandMute:
		p.ToggleMute()
	case CommandShuffle:
		p.ToggleShuffle()
	case CommandRepeat:
		p.CycleRepeat()
	case CommandLike:
		if cur, ok := p.State().Current(); ok && cur.Track.Source != media.SourceRadio {
			liked := a.IsLiked(cur.Track.ID)
			if !liked && a.IsDisliked(cur.Track.ID) {
				// The like takes the dislike back.
				p.Disliked(cur.Track.ID, false)
			}
			a.marking.Go(func() {
				if err := (&Collection{a}).SetLiked(context.Background(), cur.Track, !liked); err != nil {
					log.Printf("mixmusic: liking %s: %v", cur.Track.ID, err)
					return
				}
				a.notifyLiked(cur.Track, !liked)
			})
		}
	case CommandDislike:
		if cur, ok := p.State().Current(); ok && cur.Track.Source != media.SourceRadio {
			a.dislikeGoPlayer(p, cur.Track, !a.IsDisliked(cur.Track.ID))
		}
	case CommandPlayTrack:
		p.PlayID(cmd.TrackID)
	}
}

// dislikeGoPlayer dislikes a track, or takes the dislike back, from
// outside the window, as the window does: the player hears of it at once,
// and moves on from the track if it plays, while the settings skip
// disliked songs, and hears of it again if the library can't keep it.
func (a *App) dislikeGoPlayer(p *player.Player, t media.Track, disliked bool) {
	p.Disliked(t.ID, disliked)
	a.marking.Go(func() {
		if err := (&Collection{a}).SetDisliked(context.Background(), t, disliked); err != nil {
			log.Printf("mixmusic: disliking %s: %v", t.ID, err)
			p.Disliked(t.ID, !disliked)
			return
		}
		a.notifyDisliked(t, disliked)
	})
}

// playerServices is the app as the services of the native interface's
// player.
type playerServices struct{ a *App }

func playerSource(src PlaybackSource) player.Source {
	return player.Source{Mode: player.Mode(src.Mode), URL: src.URL, SurroundURL: src.SurroundURL, Track: src.Track, Live: src.Live, File: src.File, Cached: src.Cached,
		AudioTracks: src.AudioTracks, AudioTrack: src.AudioTrack}
}

func (s playerServices) Prepare(ctx context.Context, t media.Track) (player.Source, error) {
	src, err := (&Player{s.a}).Prepare(ctx, t)
	s.a.noteCached(t, src, err)
	return playerSource(src), err
}

func (s playerServices) PrepareStream(ctx context.Context, t media.Track) (player.Source, error) {
	src, err := (&Player{s.a}).PrepareStream(ctx, t)
	s.a.noteCached(t, src, err)
	return playerSource(src), err
}

func (s playerServices) StreamFailure(t media.Track) error { return (&Player{s.a}).StreamFailure(t) }

func (s playerServices) RecordPlay(t media.Track) {
	if err := (&Collection{s.a}).RecordPlay(t); err != nil {
		log.Printf("mixmusic: counting a play of %s: %v", t.ID, err)
	}
	// The car's screen lists the tracks played last (carscreen.go).
	s.a.carChanged()
}

var _ player.Hearing = playerServices{}

// RecordPlayHeard counts a play that sounded for heard so far, whose whole
// time Heard tells as it ends (#544).
func (s playerServices) RecordPlayHeard(t media.Track, heard time.Duration) {
	if err := (&Collection{s.a}).RecordPlayHeard(t, heard); err != nil {
		log.Printf("mixmusic: counting a play of %s: %v", t.ID, err)
	}
	s.a.carChanged()
}

// Heard keeps how long the play of t counted last sounded in all, unless
// a private session kept the play (private.go).
func (s playerServices) Heard(t media.Track, heard time.Duration) {
	if !s.a.heardCounts(t) {
		return
	}
	if err := s.a.library.Heard(s.a.asSong(t).ID, heard); err != nil {
		log.Printf("mixmusic: keeping how long %s played: %v", t.ID, err)
	}
}

var _ player.Lengths = playerServices{}

// Length keeps the length t's stream told in the library's copies of the
// track that have none (#1232).
func (s playerServices) Length(t media.Track, length time.Duration) {
	if err := s.a.library.SetLength(s.a.asSong(t).ID, int(length/time.Millisecond)); err != nil {
		log.Printf("mixmusic: keeping the length of %s: %v", t.ID, err)
	}
}

func (s playerServices) Radio(ctx context.Context, t media.Track) ([]media.Track, error) {
	tracks, err := (&Catalog{s.a}).Radio(ctx, t)
	return tracks, s.a.offlineErr(ctx, err)
}

// NextEpisode is the episode after t, which autoplay plays when the queue
// ends on a show's episode (#589).
func (s playerServices) NextEpisode(ctx context.Context, t media.Track) (media.Track, bool, error) {
	next, ok, err := (&Catalog{s.a}).NextEpisode(ctx, t)
	return next, ok, s.a.offlineErr(ctx, err)
}

// Skip passes over the songs of the artists the user blocked, whatever the
// settings say, and the tracks the user disliked, while the settings skip
// those.
func (s playerServices) Skip(t media.Track) string {
	if s.a.IsBlockedTrack(t) {
		return player.SkipBlocked
	}
	if s.a.settings.Get().SkipDisliked && s.a.IsDisliked(t.ID) {
		return player.SkipDisliked
	}
	return ""
}

var _ player.Recordings = playerServices{}

// KnownRecording is the recording on YouTube Music that the Spotify track t
// plays from, as found before, without searching: its download's, which
// PrepareStream plays first, else its match.
func (s playerServices) KnownRecording(t media.Track) (media.Track, bool) {
	if k, ok := s.a.downloads.Lookup(t.ID); ok {
		return k.Track, true
	}
	if s.a.matcher == nil {
		return media.Track{}, false
	}
	return s.a.matcher.Matched(t)
}

var _ player.Network = playerServices{}

// Online, WaitOnline and KickOnline are the network, as the player waits
// for it.
var _ player.Offline = playerServices{}

// Offline and PlaysOffline tell the player which tracks play while the
// network is gone.
func (s playerServices) Offline() bool                   { return s.a.offline() }
func (s playerServices) PlaysOffline(t media.Track) bool { return s.a.playsOffline(t) }

func (s playerServices) Online(ctx context.Context) bool      { return s.a.online.Check(ctx) }
func (s playerServices) WaitOnline(ctx context.Context) error { return s.a.online.Wait(ctx) }
func (s playerServices) KickOnline()                          { s.a.online.Kick() }

// Settings are the user's, but while following the host of a room
// (roomfollow.go), with what exclusive mode sets aside set aside: the
// player then plays no crossfade, no speed and no sound mood.
func (s playerServices) Settings() settings.Settings {
	return s.a.roomSettings(s.a.playSettings(s.a.settings.Get().Clean())).SetAside()
}

func (s playerServices) SaveVolume(v float64) {
	if _, err := (&Preferences{s.a}).Update(func(st *settings.Settings) { st.Volume = v }); err != nil {
		log.Printf("mixmusic: keeping the volume: %v", err)
	}
}

func (s playerServices) Report(now player.Now) {
	s.a.songPlays(now)
	np := NowPlaying{
		Track:      now.Track,
		Playing:    now.Playing,
		Loading:    now.Loading,
		Waiting:    now.Waiting,
		PositionMs: int(now.Position / time.Millisecond),
		DurationMs: int(now.Duration / time.Millisecond),
		SkippedMs:  int(now.Skipped / time.Millisecond),
		Live:       now.Live,
		Volume:     now.Volume,
		Shuffle:    now.Shuffle,
		Repeat:     Repeat(now.Repeat),
		Speed:      now.Speed,
	}
	if now.Track != nil {
		np.Liked = s.a.IsLiked(now.Track.ID)
	}
	(&Player{s.a}).Report(np)
}

// Queues returns the queues kept besides the active one.
func (s playerServices) Queues() player.SavedQueues {
	if s.a.queues == nil {
		return player.SavedQueues{}
	}
	return s.a.queues.Get()
}

// SaveQueues keeps them, but while the player follows a host.
func (s playerServices) SaveQueues(saved player.SavedQueues) {
	if s.a.queues == nil || !s.a.keepsQueue() {
		return
	}
	if err := s.a.queues.Update(func(v *player.SavedQueues) error {
		*v = saved
		return nil
	}); err != nil {
		log.Printf("mixmusic: keeping the queues: %v", err)
	}
}

// QueuesLocked reports whether the queues may not change: the queue of a
// guest that follows a host is the host's, and its own comes back as it
// leaves.
func (s playerServices) QueuesLocked() bool { return !s.a.keepsQueue() }

func (s playerServices) SaveQueue(saved player.Saved) {
	// The queue of a room's host isn't the user's: theirs stays.
	if !s.a.keepsQueue() {
		return
	}
	if err := s.a.queue.Update(func(v *player.Saved) error {
		*v = saved
		return nil
	}); err != nil {
		log.Printf("mixmusic: keeping the queue: %v", err)
	}
}

// engineStream is the engine as the player's stream. It tells the
// system's media controls whether the engine has the player's track.
type engineStream struct {
	a *App
	e *audio.Engine
}

func (s engineStream) Load(url string, cue audio.Cue) error {
	if err := s.e.Load(url, cue); err != nil {
		return err
	}
	s.a.setNative(true)
	return nil
}

func (s engineStream) Crossfade(url string, d time.Duration, cue audio.Cue) error {
	if err := s.e.Crossfade(url, d, cue); err != nil {
		return err
	}
	s.a.setNative(true)
	return nil
}

func (s engineStream) Fading() bool { return s.e.Fading() }

func (s engineStream) Stop() {
	s.e.Stop()
	s.a.setNative(false)
}

// Unload keeps the media controls: the engine gets the player's next
// track.
func (s engineStream) Unload() { s.e.Unload() }

// Preload loads the next track on the engine's other deck, armed as cue
// asks to follow the one that plays.
func (s engineStream) Preload(url string, cue audio.Cue) { s.e.Preload(url, cue) }

func (s engineStream) Play() error            { return s.e.Play() }
func (s engineStream) Pause()                 { s.e.Pause() }
func (s engineStream) Seek(t time.Duration)   { s.e.Seek(t) }
func (s engineStream) SetVolume(v float64)    { s.e.SetVolume(v) }
func (s engineStream) SetSpeed(speed float64) { s.e.SetSpeed(speed) }

// connectDevice is the Spotify Connect device of the settings, or the
// active one, as the device of the native interface's player.
type connectDevice struct{ a *App }

func (d connectDevice) Play(ctx context.Context, t media.Track, at time.Duration) error {
	return (&Player{d.a}).ConnectPlay(ctx, t, int(at/time.Millisecond))
}

func (d connectDevice) Pause(ctx context.Context) error  { return (&Player{d.a}).ConnectPause(ctx) }
func (d connectDevice) Resume(ctx context.Context) error { return (&Player{d.a}).ConnectResume(ctx) }

func (d connectDevice) Seek(ctx context.Context, at time.Duration) error {
	return (&Player{d.a}).ConnectSeek(ctx, int(at/time.Millisecond))
}

func (d connectDevice) SetVolume(ctx context.Context, v float64) error {
	return (&Player{d.a}).ConnectVolume(ctx, v)
}

func (d connectDevice) State(ctx context.Context) (*player.DeviceState, error) {
	st, err := (&Player{d.a}).ConnectState(ctx)
	if err != nil || st == nil {
		return nil, err
	}
	d.a.connectHere.Store(isThisComputer(st.Device))
	return &player.DeviceState{
		Playing:  st.Playing,
		Progress: time.Duration(st.ProgressMs) * time.Millisecond,
		Track:    st.Track,
	}, nil
}

// Services are what the windows call.
type Services struct {
	Catalog     *Catalog
	Player      *Player
	Collection  *Collection
	Accounts    *Accounts
	Preferences *Preferences
	Addons      *Addons
	System      *System
	Downloads   *Downloads
	LocalFiles  *LocalFiles
	Radio       *Radio
}

// Services returns the app's services.
func (a *App) Services() Services {
	return Services{
		Catalog:     &Catalog{a},
		Player:      &Player{a},
		Collection:  &Collection{a},
		Accounts:    &Accounts{a},
		Preferences: &Preferences{a},
		Addons:      &Addons{a},
		System:      &System{a},
		Downloads:   &Downloads{a},
		LocalFiles:  &LocalFiles{a},
		Radio:       &Radio{a},
	}
}

// IsLiked reports whether a track is among the liked songs.
func (a *App) IsLiked(id string) bool { return a.library.IsLiked(a.songID(id)) }

// IsBlockedTrack reports whether a track is by an artist the user blocked
// (#649): any of its credited artists is one.
func (a *App) IsBlockedTrack(t media.Track) bool { return a.library.Blocklist().Track(t) }

// IsDisliked reports whether the user dislikes a track.
func (a *App) IsDisliked(id string) bool { return a.library.IsDisliked(a.songID(id)) }

// InstallYTDLP downloads the latest yt-dlp into the app's data, telling
// progress how much came, for the native interface.
func (a *App) InstallYTDLP(ctx context.Context, progress func(done, total int64)) (tools.Status, error) {
	if err := a.tools.InstallYTDLP(ctx, progress); err != nil {
		return tools.Status{}, err
	}
	// The downloads that needed it, or a newer one, try again.
	a.downloads.RetryFailed()
	return a.tools.Status(ctx), nil
}

// InstallUpdate downloads the newest version, checks its signature and
// puts it in place of this one, telling progress how far its download
// went. It returns the version installed, which runs once MixMusic
// restarts.
func (a *App) InstallUpdate(ctx context.Context, progress func(done, total int64)) (string, error) {
	return a.installUpdate(ctx, progress)
}
