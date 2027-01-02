package player

import (
	"context"
	"errors"
	"log"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/automix"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/volume"
	"github.com/fzn0x/mixmusic/locales"
)

// toggleDebounce is how soon a second toggle is taken as the same press:
// the media keys may reach the player as a global shortcut and through the
// system's media controls.
const toggleDebounce = 400 * time.Millisecond

// PlayAt plays the queue's entry at i from its start, as one the user
// chose: though the queue would pass over it.
func (p *Player) PlayAt(i int) {
	p.do(func() {
		p.choose(i)
		p.playAt(i, 0, true)
	})
}

// PlayID plays the entry of the queue that holds the track id, as a deep
// link asks: a track the queue doesn't hold can't play from its ID alone,
// which the player tells.
func (p *Player) PlayID(id string) {
	p.do(func() {
		for i, it := range p.s.Queue {
			if it.Holds(id) {
				p.choose(i)
				p.playAt(i, 0, true)
				return
			}
		}
		p.notify(Notice{Message: locales.PlayerOpenAlbum()})
	})
}

// Return plays the entry uid again from at, or holds it there paused
// unless playing, as one the user chose: as undoing a dislike that moved
// on from it. An entry still current only plays on, and one the queue no
// longer holds changes nothing.
func (p *Player) Return(uid string, at time.Duration, playing bool) {
	p.do(func() {
		i := p.indexOf(uid)
		if i < 0 {
			return
		}
		p.choose(i)
		if i != p.s.Index || !p.holds() {
			p.playAt(i, at, playing)
		}
	})
}

// holds reports whether the player has the current entry: plays it,
// holds it paused, loads it, or waits for the network to.
func (p *Player) holds() bool {
	return p.loaded || p.s.Loading || p.s.Waiting || p.connect.active()
}

// choose marks the entry at i as one the user chose to play, which plays
// though the queue would pass over it.
func (p *Player) choose(i int) {
	if cur, ok := p.s.Current(); ok && i >= 0 && i < len(p.s.Queue) && p.s.Queue[i].UID != cur.UID {
		p.leaving()
	}
	if i < 0 || i >= len(p.s.Queue) || p.s.Queue[i].Chosen {
		return
	}
	q := slices.Clone(p.s.Queue)
	skipped := q[i].Skip != ""
	q[i].Chosen, q[i].Skip = true, p.keptSkip(q[i].Track)
	p.s.Queue = q
	if skipped {
		p.emit(QueueChange)
	}
}

// Disliked takes in that the user disliked the track id, or no longer, as
// they do it: the library may keep it a moment later. While the settings
// skip disliked tracks, the queue passes over its entries from then on,
// those the user chose too, and moves on from the current one, playing or
// paused as it was.
func (p *Player) Disliked(id string, disliked bool) { p.do(func() { p.disliked(id, disliked) }) }

func (p *Player) disliked(id string, disliked bool) {
	q := slices.Clone(p.s.Queue)
	changed := false
	for i, it := range q {
		if !it.Holds(id) {
			continue
		}
		was := it
		switch {
		case disliked:
			it.Chosen = false
			if p.skipDisliked && it.Skip != SkipExplicit {
				it.Skip = SkipDisliked
			}
		case it.Skip == SkipDisliked:
			// The queue may pass over it still, as a music video, or for its
			// label of AI.
			it.Skip = p.undislikedSkip(it.Track)
		}
		if it.Chosen != was.Chosen || it.Skip != was.Skip {
			q[i], changed = it, true
		}
	}
	if !changed {
		return
	}
	p.s.Queue = q
	p.emit(QueueChange)
	if cur, ok := p.s.Current(); ok && cur.Holds(id) && cur.Skip != "" {
		p.leave()
	}
}

// BlocksChanged takes in that the user blocked an artist, or took a block
// back, as they do it: the library keeps it before the call. Whatever the
// settings say, the queue passes over the entries of the artist's songs
// from then on, those the user chose too, and moves on from the current
// one, playing or paused as it was; an unblocked artist's entries are
// passed over no longer, but for another reason.
func (p *Player) BlocksChanged() { p.do(p.blocksChanged) }

func (p *Player) blocksChanged() {
	q := slices.Clone(p.s.Queue)
	changed, leaving := false, false
	for i, it := range q {
		was := it
		switch {
		case p.svc.Skip(it.Track) == SkipBlocked:
			if it.Skip != SkipExplicit {
				it.Chosen, it.Skip = false, SkipBlocked
			}
		case it.Skip == SkipBlocked:
			it.Skip = p.skipOf(it.Track)
		}
		if it.Chosen != was.Chosen || it.Skip != was.Skip {
			q[i], changed = it, true
			leaving = leaving || i == p.s.Index && it.Skip == SkipBlocked
		}
	}
	if !changed {
		return
	}
	p.s.Queue = q
	p.emit(QueueChange)
	if leaving {
		p.leave()
	}
}

// halt stops the current track at its start, as the end of the queue
// does: Play plays it from there.
func (p *Player) halt() {
	p.loadToken++
	p.stopReadying()
	p.stopRequality()
	p.endWait()
	p.loaded = false
	p.stream.Unload()
	p.connect.stop(true)
	p.s.Loading, p.s.Buffering, p.s.Source = false, false, nil
	p.stopAtEnd(true)
}

// Play plays, or the queue from its start when nothing is current.
func (p *Player) Play() {
	p.do(func() {
		p.zeroListener()
		p.play()
	})
}

// Pause pauses.
func (p *Player) Pause() {
	p.do(func() {
		p.otherUser()
		p.zeroListener()
		p.pause()
	})
}

// Toggle plays or pauses.
func (p *Player) Toggle() {
	p.do(func() {
		p.zeroListener()
		p.toggle()
	})
}

// ToggleOnce plays or pauses, but not again within a moment: for the
// media keys.
func (p *Player) ToggleOnce() {
	p.do(func() {
		if now := time.Now(); now.Sub(p.lastToggle) >= toggleDebounce {
			p.lastToggle = now
			p.zeroListener()
			p.toggle()
		}
	})
}

// Seek moves the current track to t. A track that loads isn't moved: it
// plays from where it was asked to, as it can't be paused either.
func (p *Player) Seek(t time.Duration) {
	p.do(func() {
		if !p.s.Loading {
			p.otherUser()
			p.seek(t)
		}
	})
}

// Next skips to the next track.
func (p *Player) Next() {
	p.do(func() {
		p.otherUser()
		p.advance(false)
	})
}

// Previous goes back to the start of the track, or to the one before
// early in it.
func (p *Player) Previous() {
	p.do(func() {
		p.otherUser()
		p.previous()
	})
}

// SetVolume sets the volume, from 0 to 1, and unmutes. A volume that
// isn't a number changes nothing.
func (p *Player) SetVolume(v float64) { p.do(func() { p.setVolume(v) }) }

// ChangeVolume turns the volume up or down by, from the volume the player
// has as it takes the change, and unmutes: presses that come at once each
// count.
func (p *Player) ChangeVolume(by float64) { p.do(func() { p.setVolume(p.s.Volume + by) }) }

// DeviceAtMost has a Spotify Connect device play no louder than v, from 0 to
// 1, until the volume is set here, or MixMusic starts again. On a phone, the
// volume is full at first, and the phone's buttons turn down what the phone
// plays, not a speaker elsewhere: the sleep timer's fade, which starts and
// ends at the volume, would turn that up all the way (#1811).
func (p *Player) DeviceAtMost(v float64) { p.do(func() { p.connect.most = v }) }

// FullVolume turns the volume all the way up where nobody chose to: a
// Spotify Connect device plays no louder than device (DeviceAtMost). A cast
// device's volume, its own, stays.
func (p *Player) FullVolume(device float64) {
	p.do(func() {
		if p.out.Stream != nil {
			return
		}
		p.connect.most = device
		p.volumeTo(1)
	})
}

// ToggleMute mutes or unmutes.
func (p *Player) ToggleMute() {
	p.do(func() {
		p.s.Muted = !p.s.Muted
		p.apply()
		p.emit(StateChange)
	})
}

// SettingsChanged takes in new settings: a Spotify track goes on from where
// it was in the way of playing Spotify tracks they choose, a stream plays
// its 5.1 surround audio or its stereo audio as they ask, the queue
// passes over the tracks the user disliked, and those YouTube labels as
// made with AI, or no longer, as they say, and the track playing takes
// the speed of its kind. With autoplay off, the radio found ahead leaves
// the queue (radioahead.go).
func (p *Player) SettingsChanged(s settings.Settings) { p.settingsChanged(s, false) }

// SessionChanged is SettingsChanged for a sign-in to Spotify or out of it,
// whose settings can move Spotify tracks onto Spotify Connect or off it: a
// web session plays them from YouTube Music where Connect is chosen
// (#1518). The track that plays then goes on as it is, and the next takes
// the new way, as neither side can take it over now: a web session's token
// can't reach Spotify Connect, and signed out has none. A move that leaves
// Connect alone loads it again, as SettingsChanged does.
func (p *Player) SessionChanged(s settings.Settings) { p.settingsChanged(s, true) }

func (p *Player) settingsChanged(s settings.Settings, session bool) {
	p.do(func() {
		p.otherSettings(s)
		p.zeroSettings(s)
		if !s.Autoplay {
			p.dropRadioAhead()
		}
		p.smartSetting(s.SmartShuffle)
		if s.Surround != p.surround {
			p.switchAudio(s.Surround)
		}
		p.languageChanged(s)
		if s.VolumeCurve != p.curve {
			// The device that plays hears the volume again, for its gain on
			// the new curve; the engine hears of the curve from the app.
			p.curve = s.VolumeCurve
			p.connect.setVolume(p.heardVolume())
		}
		// The queue passes over explicit songs while they're hidden.
		p.hideChanged(s)
		p.videosChanged(s.MusicVideos)
		p.partSettings(s.SkipParts)
		was, now := p.spotifyMode, s.SpotifyPlays()
		// A sign-in or sign-out that moves Spotify onto Connect or off it
		// leaves the track that plays as it is (SessionChanged).
		reload := now != was && !(session && (was == settings.SpotifyPlaybackConnect || now == settings.SpotifyPlaybackConnect))
		if now != was || s.SkipDisliked != p.skipDisliked || s.SkipAI != p.skipAI || s.HideMusicVideos != p.hideVideos {
			// A Spotify track that plays on a device isn't passed over for
			// the label of its recording on YouTube Music. The music video
			// that plays as they come to be hidden plays to its end.
			p.spotifyMode, p.skipDisliked, p.skipAI = now, s.SkipDisliked, s.SkipAI
			p.hideVideos = s.HideMusicVideos
			p.reflag()
		}
		if reload {
			// One still starting on a device loads again too: the device may
			// no longer be the one to play it (#1629).
			if cur, ok := p.s.Current(); ok && cur.Track.Source == media.SourceSpotify && (p.s.Source != nil || p.connect.starting) {
				// It loads again, at the speed of the settings, to play if it
				// played or was loading to.
				p.playAt(p.s.Index, p.s.Position, p.s.Playing || p.s.Loading)
				return
			}
		}
		p.applySpeed(s)
	})
}

// switchAudio plays the current stream's 5.1 surround audio, or its stereo
// audio, as on asks, from where the other was, playing or paused as it
// was: a track of no 5.1 audio plays on, and one whose 5.1 audio isn't
// ready plays on in stereo until it is (surroundready.go). One that loads,
// or waits for the network, takes it when its stream loads. The next track
// downloads again in the audio asked for.
func (p *Player) switchAudio(on bool) {
	p.surround = on
	src := p.s.Source
	p.prefetched = ""
	p.stereoOnly = false // 5.1 that failed is tried again
	if !on {
		p.stopReadying()
	}
	if src == nil || src.Mode != ModeStream || src.SurroundURL == "" || !p.loaded {
		return
	}
	switch {
	case on:
		p.goSurround()
	case p.inSurround:
		p.loadAudio(*src, p.cue(p.s.Position, !p.paused), false)
	}
}

// fallBackToStereo plays the current entry's stereo audio from where its
// 5.1 audio stopped, as that failed, and tells why once: until another
// entry, or until 5.1 is turned on again, it plays in stereo.
func (p *Player) fallBackToStereo(why error) {
	cur, _ := p.s.Current()
	log.Printf("mixmusic: the 5.1 surround audio of %s stopped at %s: %s; playing it in stereo", cur.Track.ID, p.s.Position.Round(time.Second), why)
	p.stereoFor(why)
	p.retry = retryState{played: p.retry.played, from: p.s.Position}
	p.loaded = true
	p.loadAudio(*p.s.Source, p.cue(p.s.Position, !p.paused), false)
}

// speedOf is the speed the settings s play t at in MixMusic's own engine:
// a podcast's episode's, or a song's, of which a Spotify track played from
// YouTube Music is one. A live stream plays at its own, as it is
// broadcast: from near its live edge, faster would run out of what came of
// it, and slower would fall behind until its playlist dropped what hadn't
// played.
func speedOf(s settings.Settings, t media.Track, live bool) float64 {
	switch {
	case live:
		return 1
	case t.IsEpisode():
		return settings.CleanSpeed(s.PodcastSpeed)
	}
	return settings.CleanSpeed(s.SongSpeed)
}

// onDevice reports whether a Spotify device plays the current track, at
// its own speed.
func (p *Player) onDevice() bool { return p.s.Source != nil && p.s.Source.Mode != ModeStream }

// applySpeed plays the current track at the speed s gives its kind, in
// the sound mood they choose for it, unless a Spotify device plays it.
func (p *Player) applySpeed(s settings.Settings) {
	cur, ok := p.s.Current()
	if !ok || p.onDevice() {
		return
	}
	speed, id, mood := p.s.Speed, p.s.Mood, p.mood
	p.pace(s, cur.Track, p.s.Live)
	if p.s.Speed == speed && p.s.Mood == id && p.mood == mood {
		return
	}
	if p.loaded {
		if p.mood != mood {
			p.stream.SetMood(p.mood)
		}
		p.stream.SetSpeed(p.tempo())
	}
	p.emit(StateChange)
	p.report()
}

// heard is how long d of the current track takes to hear, at its speed.
func (p *Player) heard(d time.Duration) time.Duration {
	if p.s.Speed <= 0 {
		return d
	}
	return time.Duration(float64(d) / p.s.Speed)
}

// reflag finds again which entries the queue passes over, as the settings
// changed: never those the user chose. The current entry plays on, and is
// only ever let off.
func (p *Player) reflag() {
	q := make([]Item, len(p.s.Queue))
	for i, it := range p.s.Queue {
		switch {
		case it.Chosen:
			it.Skip = p.keptSkip(it.Track)
		case i != p.s.Index || it.Skip != "":
			it.Skip = p.skipOf(it.Track)
		}
		q[i] = it
	}
	p.s.Queue = q
	p.emit(QueueChange)
}

// playAt plays the queue's entry at i from start, or holds it there when
// autoplay is false.
func (p *Player) playAt(i int, start time.Duration, autoplay bool) {
	if i < 0 || i >= len(p.s.Queue) {
		return
	}
	// An entry the settings hide, which the user chose, doesn't play.
	if p.refuses(p.s.Queue[i].Track) {
		return
	}
	p.clearLoop()
	// A music video plays as its song, at once where the app knows it.
	was := p.s.Queue[i].Track
	entry := p.becomes(i)
	if entry.Track.ID != was.ID {
		start = p.takeOver(was, entry.Track, start, true)
	}
	if cur, ok := p.s.Current(); !ok || cur.UID != entry.UID {
		p.s.Live = false // until its stream is found
		// An episode that becomes current goes on where the user left it.
		if start == 0 {
			start = p.resumeAt(entry.Track)
		}
	}
	p.loadToken++
	token := p.loadToken
	p.retry = retryState{}
	p.stereoOnly = false
	p.stopReadying()
	p.stopRequality()
	p.readyURL, p.inSurround = "", false
	p.endWait()
	p.atEnd = false
	p.markPlayed(entry.UID)
	p.leaveTrack(entry.UID)
	p.s.Index = i
	p.s.Position = start
	p.s.Duration = ms(entry.Track.DurationMs)
	if p.s.Live {
		p.s.Duration = 0
	}
	p.s.Error = ""
	p.s.Buffering = true
	p.s.Loading = autoplay
	p.paused = !autoplay
	if !autoplay {
		p.s.Playing = false
	}
	p.s.Source = nil
	p.clearParts()
	// What the engine played stops now: finding the track's stream may take
	// a while, or fail.
	p.loaded = false
	p.stream.Unload()
	p.askedAt, p.askedFrom = time.Time{}, start
	if autoplay {
		p.askedAt = time.Now()
	}
	p.unsounded = false
	p.emit(TrackChange)
	p.report()
	p.asSong(token, entry, start, func(entry Item, start time.Duration) { p.prepareNow(token, p.s.Index, entry, start, autoplay) })
}

// prepareNow finds what entry, the current one at i, plays from, for the load
// of token, and plays it from start, or holds it there.
func (p *Player) prepareNow(token, i int, entry Item, start time.Duration, autoplay bool) {
	chosen := p.chosenFor(entry.UID)
	await(p, func(ctx context.Context) (Source, error) { return p.svc.Prepare(chosen(PlayingNow(ctx)), entry.Track) }, func(src Source, err error) {
		if token != p.loadToken {
			return
		}
		if err != nil {
			if p.standIn(token, entry, start, autoplay, err) {
				return
			}
			if errors.Is(err, ErrOffline) && p.skipOffline(i, autoplay) || p.passOverDown(err, i, autoplay) {
				return
			}
			if !errors.Is(err, ErrOffline) && p.backToVideo(token, entry, start, autoplay, err) {
				return
			}
			if !p.offline(err, start, autoplay) {
				p.failWith(err, failOptions{paused: !autoplay})
			}
			return
		}
		if p.hidesFound(entry.Track, src) {
			p.leaveFound(entry)
			return
		}
		switch {
		case src.Mode == ModeConnect:
			p.playOnDevice(token, entry, src, start, autoplay, p.remote)
		case src.Mode == ModeSpotify && p.here != nil:
			p.playOnDevice(token, entry, src, start, autoplay, p.here)
		case src.Mode == ModeSpotify:
			p.fellBack(errSpotifyNotHere)
			p.streamInstead(token, entry, start, autoplay)
		default:
			p.loadStream(src, start, autoplay)
		}
	})
}

// playOnDevice plays a Spotify track on a Spotify device: a Spotify
// Connect device, or MixMusic's own.
func (p *Player) playOnDevice(token int, entry Item, src Source, start time.Duration, autoplay bool, d Device) {
	p.stopStream()
	p.s.Live = false
	p.connect.use(d)
	// Spotify's players have no speed but the track's own, nor a mood.
	p.s.Speed, p.s.Mood, p.s.Shift, p.mood = 1, settings.MoodOff, 1, audio.Mood{}
	p.s.Pitch, p.s.PitchFollows = 0, false
	// The device may have gone on to it by itself, from the track before.
	followed := p.connect.take(entry.UID)
	if !autoplay {
		// A device can't wait paused on a track: it starts from here on
		// play. What it went on to by itself stops.
		p.connect.stop(false)
		if followed != nil {
			p.connect.send(d.Pause)
		}
		p.s.Source = &src
		p.s.Buffering = false
		return
	}
	if followed != nil {
		p.s.Source = &src
		p.s.Buffering, p.s.Loading = false, false
		p.failures = 0
		p.connect.follows(entry.Track, followed)
		return
	}
	p.connect.play(entry.Track, p.aheadOnDevice(), start, func(err error) {
		if token != p.loadToken {
			return
		}
		if err == nil {
			p.s.Source = &src
			p.s.Buffering = false
			p.failures = 0
			return
		}
		// A device that can't be reached for want of the network waits for
		// it: YouTube Music needs it too.
		p.checkOnline(func() { p.wait(start, autoplay) }, func() {
			p.fellBack(err)
			p.streamInstead(token, entry, start, autoplay)
		})
	})
}

// streamInstead plays a Spotify track from YouTube Music, once its
// recording there is checked, when the player skips what YouTube labels,
// unless the settings hide that recording, as explicit.
func (p *Player) streamInstead(token int, entry Item, start time.Duration, autoplay bool) {
	p.checkFallback(token, entry, func() {
		chosen := p.chosenFor(entry.UID)
		await(p, func(ctx context.Context) (Source, error) {
			return p.svc.PrepareStream(chosen(PlayingNow(ctx)), entry.Track)
		}, func(src Source, err error) {
			if token != p.loadToken {
				return
			}
			if err != nil {
				if p.standIn(token, entry, start, autoplay, err) {
					return
				}
				if errors.Is(err, ErrOffline) && p.skipOffline(p.s.Index, autoplay) {
					return
				}
				if !p.offline(err, start, autoplay) {
					p.failWith(err, failOptions{paused: !autoplay})
				}
				return
			}
			if p.hidesFound(entry.Track, src) {
				p.leaveFound(entry)
				return
			}
			p.loadStream(src, start, autoplay)
		})
	})
}

// loadStream plays a stream of the current entry in the engine, at the
// speed of its kind. Its failures come back as its Error events.
func (p *Player) loadStream(src Source, start time.Duration, autoplay bool) {
	// The engine loads it anew: a loop of the track before goes.
	p.clearLoop()
	// A Spotify device left in the middle of its track pauses.
	p.connect.stop(true)
	// YouTube may have told of its 5.1 audio while it was found.
	src = p.withTold(src)
	p.s.Source = &src
	p.setLive(src.Live)
	p.loaded = true
	p.paused = !autoplay
	cur, _ := p.s.Current()
	p.pace(p.svc.Settings(), cur.Track, p.s.Live)
	p.unsounded, p.soundFrom = autoplay, start
	// Its 5.1 audio, while it isn't ready, plays once it is.
	p.knowReady(src)
	p.loadAudio(src, p.cue(start, autoplay), false)
	p.readySurround()
}

// setLive tells whether the current track is a live stream, which has no
// length.
func (p *Player) setLive(live bool) {
	p.s.Live = live
	if live {
		p.s.Duration = 0
	}
}

func (p *Player) stopStream() {
	p.loaded = false
	p.unsounded = false
	p.ahead = aheadState{} // the engine lets go of it
	p.stream.Stop()
}

// fellBack tells why a Spotify track plays from YouTube Music instead, in
// the windows' words, once for each reason.
func (p *Player) fellBack(why error) {
	p.tried(p.spotifyWay(), why)
	if p.warned[why.Error()] {
		return
	}
	if p.warned == nil {
		p.warned = map[string]bool{}
	}
	p.warned[why.Error()] = true
	p.notify(Notice{
		Message:  locales.PlayerFromYouTubeInstead(sentenceStart(strings.TrimSuffix(p.errorWords.say(why), "."))),
		Error:    true,
		Settings: true,
	})
}

// failOptions change how failWith handles a track that can't play. Its zero
// value tells the user and moves on after failDelay.
type failOptions struct {
	// paused keeps the current track paused with its error instead of
	// counting a failure or moving on to the next track.
	paused bool
}

// failWith tells that a track can't play, for err, and moves on after a
// moment: to the next track, or to a radio when it was the last. After
// maxFailures in a row it stops, as nothing seems to play. Its notice
// says err as the windows do, in their words, and offers the playback
// settings when they change it: its log and the state keep its English.
func (p *Player) failWith(err error, o failOptions) {
	message, said, settings := err.Error(), p.errorWords.say(err), p.errorWords.inSettings(err)
	asAccount, atProxy := p.errorWords.asAccount(err), p.errorWords.atProxy(err)
	cur, ok := p.s.Current()
	p.askedAt = time.Time{}
	p.unsounded = false
	p.s.Error = message
	p.s.Buffering = false
	p.s.Loading = false
	p.s.Playing = false
	if o.paused {
		p.paused = true
	}
	// The app last heard of the track as loading: it hears it stopped.
	p.report()
	p.emit(StateChange)
	if o.paused {
		// Never auto-advance and start playback while the user had it paused;
		// pressing Play later retries from the saved position.
		if ok {
			log.Printf("mixmusic: couldn't play %s while paused: %s", cur.Track.ID, message)
		}
		return
	}
	p.failures++
	stop := p.failures >= maxFailures
	why := said
	if stop {
		why = locales.PlayerStopped(strings.TrimSuffix(said, "."), maxFailures)
	}
	if ok {
		why = locales.PlayerCouldntPlay(cur.Track.Title, said)
		if stop {
			why = locales.PlayerCouldntPlayStopped(cur.Track.Title, strings.TrimSuffix(said, "."), maxFailures)
		}
		// The log keeps it too, for a report of the problem: the notice
		// goes, and the details last until MixMusic closes.
		log.Printf("mixmusic: couldn't play %s: %s", cur.Track.ID, message)
	}
	p.notify(Notice{Message: why, Error: true, Failure: p.keepFailure(err, stop), Settings: settings, AsAccount: asAccount, Proxy: atProxy})
	if stop {
		return
	}
	token := p.loadToken
	p.after(failDelay, func() {
		if token == p.loadToken {
			p.advance(false)
		}
	})
}

// onStreamError takes in a stream the engine can't play on, for err, and
// tries it again where it stopped.
func (p *Player) onStreamError(err error) {
	entry, ok := p.s.Current()
	if !ok || !p.loaded {
		return // of a stream a load, or a try, took over from
	}
	// The engine tells that the stream can't play; the stream tells why, as
	// when YouTube refused it.
	why := err
	if src := p.s.Source; src != nil && src.Mode == ModeStream {
		if failure := p.svc.StreamFailure(src.Track); failure != nil {
			why = failure
		}
	}
	// 5.1 audio that fails, as one YouTube serves in a way the decoder
	// can't decode, gives way to the stereo audio at once.
	if p.playsSurround() {
		p.fallBackToStereo(why)
		return
	}
	// The stream may have broken off for want of the network: the track
	// waits for it then, rather than spending its tries. It loads
	// meanwhile.
	autoplay := !p.paused
	p.loaded = false
	p.s.Loading, p.s.Buffering = autoplay, autoplay
	// The app heard of the track as paused, as the engine paused it.
	p.report()
	p.emit(StateChange)
	// A track that plays without the network, as a file on this computer,
	// is tried again whatever the network does.
	if p.playsOffline() {
		p.retryStream(why)
		return
	}
	token, at := p.loadToken, p.s.Position
	p.checkOnline(func() {
		// The network is gone: a file of this computer that is the song
		// plays on from here, else the track waits for it (#680).
		if !p.standIn(token, entry, at, autoplay, why) {
			p.wait(at, autoplay)
		}
	}, func() { p.retryStream(why) })
}

// retryStream plays the current track's stream again from where it was,
// after the next of retryWaits for a stream that played, or at once for
// one that never did; once its tries ran out, it fails with why the last
// one did. A try that finds no stream, as while the network is down,
// counts as one. A track that plays without the network is tried once, at
// once, as one that never played: a file that is gone, or can't be read,
// isn't read a moment later either.
func (p *Player) retryStream(why error) {
	entry, _ := p.s.Current()
	r := &p.retry
	p.tried(again(p.way(entry), r.n), why)
	tries, wait := 1, time.Duration(0)
	waits := r.played && !p.playsOffline()
	if waits {
		tries = len(retryWaits)
	}
	if r.n >= tries {
		if p.standIn(p.loadToken, entry, p.s.Position, !p.paused, why) || p.backToVideo(p.loadToken, entry, p.s.Position, !p.paused, why) {
			return
		}
		p.failWith(why, failOptions{paused: p.paused})
		return
	}
	if waits {
		wait = retryWaits[r.n]
	}
	r.n++
	token, at, autoplay := p.loadToken, p.s.Position, !p.paused
	r.from, r.why, r.dur = at, why, max(r.dur, p.s.Duration)
	log.Printf("mixmusic: the audio of %s stopped at %s: %s; trying again in %s, %d of %d",
		entry.Track.ID, at.Round(time.Second), why, wait, r.n, tries)
	// Meanwhile the track loads again, as one chosen does: it can't be
	// paused or moved, and Next or another track takes over.
	p.loaded = false
	p.s.Loading, p.s.Buffering = autoplay, autoplay
	p.emit(StateChange)
	p.after(wait, func() {
		if token != p.loadToken {
			return
		}
		chosen := p.chosenFor(entry.UID)
		await(p, func(ctx context.Context) (Source, error) { return p.svc.PrepareStream(chosen(ctx), entry.Track) }, func(src Source, err error) {
			if token != p.loadToken {
				return
			}
			if err != nil {
				if p.standIn(token, entry, at, autoplay, err) {
					return
				}
				if !p.offline(err, at, autoplay) {
					p.retryStream(err)
				}
				return
			}
			// The engine lets go of the next track it preloaded, which loads
			// again once this stream holds: on a slow network, its download
			// would slow this one's.
			p.s.Source = &src
			p.setLive(src.Live)
			p.loaded = true
			p.paused = !autoplay
			p.pace(p.svc.Settings(), entry.Track, p.s.Live)
			p.unsounded, p.soundFrom = autoplay, at
			p.loadAudio(src, p.cue(at, autoplay), true)
			p.readySurround()
		})
	})
}

// onProgress counts the play, prepares the next track, or asks for
// autoplay's radio after the last one, and crossfades.
func (p *Player) onProgress() {
	p.hear()
	entry, ok := p.s.Current()
	if !ok {
		return
	}
	pos := p.s.Position
	dur := p.s.Duration
	if dur == 0 && !p.s.Live {
		dur = ms(entry.Track.DurationMs)
	}
	if entry.Track.DurationMs <= 0 && p.s.Duration > 0 && !p.s.Live && p.lengthTold != entry.UID {
		// A list that gave no length, as a shelf's cards: the library's
		// copies of the track take the one its stream tells, before the
		// play counts (#1232).
		p.lengthTold = entry.UID
		if ls, ok := p.svc.(Lengths); ok {
			go ls.Length(entry.Track, p.s.Duration)
		}
	}
	if p.retry.n > 0 && p.loaded && pos >= p.retry.from+retryHold {
		// The stream tried again holds: a later break has all its tries, and
		// the next track, which the engine let go of, is prepared again.
		p.retry.n = 0
		p.prefetched = ""
	}
	// A track of no length counts once it played countAfter, as it has no
	// half: a live stream, or one its list didn't tell the length of, as
	// the home page's shelves, until its stream tells it. The engine tells
	// the time as a stream opens, before its length, and of one that waits
	// paused, as after switching queues, which counts once it plays on.
	heard, length := p.withoutParts(pos, dur)
	count := countAfter
	if length > 0 {
		count = min(countAfter, length/2)
	}
	if !p.paused && p.counted != entry.UID && heard >= count {
		p.counted = entry.UID
		track := entry.Track
		if track.DurationMs == 0 && !p.s.Live && p.s.Duration > 0 {
			// The list gave no length, which the app may count where it
			// doesn't hear how long plays sound: record the length the
			// stream told.
			track.DurationMs = int(p.s.Duration / time.Millisecond)
		}
		p.countHeard(track)
	}
	next, hasNext := p.s.UpNext()
	// A music video that plays next is made ready once the song it plays as
	// is known.
	other := hasNext && next.UID != entry.UID && !(pos > prepareAfter && p.songAhead(next))
	if other && p.prepared != next.UID && pos > prepareAfter {
		// Finding the next track's stream costs a request; downloading its
		// audio waits until this track has played a while, so that skipping
		// through a queue doesn't download every track.
		p.prepared = next.UID
		await(p, func(ctx context.Context) (Source, error) { return p.svc.Prepare(ctx, next.Track) }, func(src Source, err error) {
			switch {
			case err != nil:
			case p.hidesFound(next.Track, src):
				// Its recording is explicit: it's passed over in turn.
				p.markExplicit(next.Track.ID)
			case !p.still(next):
			default:
				p.lookUp(src) // its parts, as its stream is found
				// How it plays tells whether an album plays straight on
				// into it (gapless.go).
				p.preparedNext(next.UID, src)
			}
		})
	}
	if pos > prepareAfter {
		p.smartLook(entry.UID) // Smart Shuffle's songs ahead (smartshuffle.go)
	}
	if !hasNext && pos > prepareAfter {
		// The last track: autoplay's radio after it is found now, so that
		// its first track is found, downloaded and faded into as any next
		// one is (radioahead.go).
		p.askRadioAhead()
	}
	// On a metered connection the app may have nothing fetched ahead: the
	// next track loads at its turn then (fetchahead.go).
	if other && p.prefetched != next.UID && pos > prefetchAfter && p.retry.n == 0 && p.readiesNext() {
		p.prefetched = next.UID
		p.prefetch(entry, next)
	}
	// The crossfade's seconds are those heard: at 2×, a fade of 5 s starts
	// 10 s of the track before its end. A track paused, whose time a seek
	// tells, waits to play again. The silence at the songs' ends, and
	// Automix, move it once they're measured (automix.go).
	fade := p.svc.Settings().Fade()
	if fade > 0 && p.s.Source != nil && p.s.Source.Mode == ModeStream &&
		other && dur > 0 && p.mayStart(next) &&
		!spoken(entry.Track) && !spoken(next.Track) && !p.gapless(entry, next) && !p.looping() {
		p.fadeOrMix(entry, next, pos, dur, fade)
	} else {
		p.unmix()
	}
	// The sleep timer's fade, in the last seconds of the last track it lets
	// play (sleep.go).
	p.sleepProgress()
	p.reporting.call(p, func() {
		p.svc.Report(p.now())
		p.save()
	})
}

// preload downloads the audio of next, which plays after the current
// track, so that it plays at once.
func (p *Player) preload(next Item) {
	await(p, func(ctx context.Context) (Source, error) { return p.svc.Prepare(ctx, next.Track) }, func(src Source, err error) {
		if err == nil && p.hidesFound(next.Track, src) {
			// Its recording is explicit: it's passed over in turn, and the
			// entry after it is preloaded instead.
			p.markExplicit(next.Track.ID)
			return
		}
		// A live stream isn't: what the engine would hold of it would be
		// behind its live edge by then. Nor is an episode, which the
		// engine would hold whole beside the track that plays.
		if err == nil && src.Mode == ModeStream && src.URL != "" && !src.Live && !spoken(next.Track) && p.still(next) {
			url := src.audio(p.surround)
			p.partsFor(url, src)
			p.holdAhead(next.UID, src, url)
		}
		if errors.Is(err, ErrOffline) {
			p.prefetchOnline(next.UID)
		}
	})
}

// fadeCheck is how often the player asks whether the engine's crossfade
// ended, once its seconds passed.
const fadeCheck = 250 * time.Millisecond

// fadeEnded ends the crossfade once the engine's did: a next track whose
// audio is late, or a pause, holds that past its seconds, and the 5.1
// audio made ready meanwhile, which loads the track again, would cut the
// track fading out off (#549).
func (p *Player) fadeEnded() {
	if p.stream.Fading() {
		p.after(fadeCheck, p.fadeEnded)
		return
	}
	p.crossfading = false
	p.toSurround() // 5.1 audio made ready during the fade
}

// crossfadeTo plays next while the current track fades out, over fade. A
// remote output plays one stream at a time: next starts there as the
// current track ends. The last track the sleep timer lets play plays to
// its end.
func (p *Player) crossfadeTo(next Item, fade time.Duration) { p.fadeTo(next, fade, nil) }

// fadeTo is crossfadeTo as plan, when not nil, has it: from next's start,
// blended as it says, and at its time of the current track where the
// stream starts it so, which next becomes current at (automix.go).
func (p *Player) fadeTo(next Item, fade time.Duration, plan *automix.Plan) {
	if p.out.Stream != nil || p.sleepLast() {
		return
	}
	p.crossfading = true
	token := p.loadToken
	await(p, func(ctx context.Context) (Source, error) { return p.svc.Prepare(ctx, next.Track) }, func(src Source, err error) {
		if p.paused {
			// Paused meanwhile, the track stays paused where it is. Played
			// again, it's crossfaded out of while there's time, as it plays
			// on, or next starts as it ends.
			p.crossfading = false
			return
		}
		waits := plan != nil && p.schedules()
		if !waits {
			p.after(fade, p.fadeEnded)
		}
		// A track the user chose meanwhile, or a Connect track, starts as
		// the current one ends.
		if err != nil || token != p.loadToken || src.Mode != ModeStream || src.URL == "" {
			p.crossfading = p.crossfading && !waits
			return
		}
		if p.hidesFound(next.Track, src) {
			p.markExplicit(next.Track.ID)
		}
		i := p.indexOf(next.UID)
		if i < 0 || p.s.Queue[i].Skip != "" || !p.still(next) {
			p.crossfading = p.crossfading && !waits
			// Gone, labeled or found explicit meanwhile, it's passed over in
			// turn, and as another track (song.go), it plays in turn.
			return
		}
		if waits {
			url := p.nextAudio(src)
			p.awaitMix(next, src, url, fade)
			_ = p.stream.Crossfade(url, fade, p.mixCue(*plan, next, true))
			return
		}
		p.becomeCurrent(i, next, src)
		p.paused = false
		url := p.audioOf(src)
		p.playsAudio(url, src)
		cue := p.cue(0, false)
		if plan != nil {
			cue = p.mixCue(*plan, next, false)
		}
		_ = p.stream.Crossfade(url, fade, cue)
		p.readySurround()
	})
}

// becomeCurrent takes in next, of src, at i in the queue, becoming the
// current entry as it starts under the track before, which the engine
// fades out, or which ended on the sample before (follow.go): the engine
// tells no start of it, and plays the next entry's audio it held.
func (p *Player) becomeCurrent(i int, next Item, src Source) {
	p.clearLoop()
	p.fadingInto(next)
	p.loadToken++
	p.retry = retryState{}
	p.stereoOnly = false
	p.stopReadying()
	p.stopRequality()
	p.readyURL = ""
	p.endWait()
	p.markPlayed(next.UID)
	p.leaveTrack(next.UID)
	p.askedAt = time.Time{}
	p.unsounded = false // it fades in under the track that ends
	p.s.Index = i
	p.s.Position = 0
	p.s.Duration = ms(next.Track.DurationMs)
	p.s.Source = &src
	p.setLive(src.Live)
	p.s.Error = ""
	// The track fading out keeps its speed, and next plays at its own.
	p.pace(p.svc.Settings(), next.Track, p.s.Live)
	p.emit(TrackChange)
	p.report()
	p.loaded = true
	p.ahead = aheadState{}
	// Its 5.1 audio, while it isn't ready, plays once it is and the fade
	// ended.
	p.knowReady(src)
}

// playsAudio keeps that the engine plays url, the 5.1 audio or the stereo
// audio of src, the current entry's stream, whose parts it passes over.
func (p *Player) playsAudio(url string, src Source) {
	p.inSurround = src.SurroundURL != "" && url == src.SurroundURL
	p.currentParts(url, src)
}

func (p *Player) play() {
	if p.s.Waiting {
		// It plays once the network answers, which is asked again now.
		p.willPlay(true)
		if n, ok := p.network(); ok {
			n.KickOnline()
		}
		return
	}
	if p.s.Loading {
		return // it plays once loaded
	}
	p.zeroAsked(true)
	if _, ok := p.s.Current(); !ok {
		if i := p.s.nextIndex(); i >= 0 {
			p.playAt(i, 0, true)
		}
		return
	}
	if p.connect.active() {
		p.connect.resume()
		return
	}
	if !p.loaded || p.s.Error != "" {
		p.playAt(p.s.Index, p.s.Position, true)
		return
	}
	if p.atEnd && p.s.Live {
		// The queue ran out as this live stream's broadcast ended: it is
		// found again, as the broadcast, or its recording.
		p.playAt(p.s.Index, 0, true)
		return
	}
	if p.atEnd {
		// The queue ran out at the end of this track: it plays again from
		// its start, where the engine, which ended it, goes once seeked.
		p.atEnd = false
		p.stream.Seek(0)
	}
	p.paused = false
	_ = p.stream.Play()
}

func (p *Player) pause() {
	if p.s.Waiting {
		p.willPlay(false)
		return
	}
	if p.s.Loading {
		return // a track loading plays: only another track stops it
	}
	p.zeroAsked(false)
	if p.connect.active() {
		p.connect.pause()
		return
	}
	p.paused = true
	p.stream.Pause()
}

func (p *Player) toggle() {
	if p.s.Playing || p.s.Waiting && p.s.WillPlay {
		p.pause()
	} else {
		p.play()
	}
}

func (p *Player) seek(t time.Duration) {
	if p.s.Live {
		return // a live stream plays on where it is
	}
	t = max(t, 0)
	if p.s.Duration > 0 {
		t = min(t, p.s.Duration)
	}
	p.seekLeavesLoop(t)
	if p.s.Waiting && !p.radioWaits {
		// The track plays from there once the network answers.
		p.s.Position = t
		p.emit(Progress)
		return
	}
	waited := p.s.Waiting
	p.endWait()
	p.s.Position = t
	p.atEnd = false
	p.retry.from = t
	switch {
	case p.connect.active():
		p.connect.seek(t)
	case p.loaded:
		p.stream.Seek(t)
		p.mixSought()
	default:
		if _, ok := p.s.Current(); ok {
			// A track loading goes on to play, from t.
			p.playAt(p.s.Index, t, p.s.Loading)
		}
	}
	if waited {
		p.report() // the radio waits no longer
	}
	p.emit(Progress)
}

// advanceOptions change how advanceWith moves on from the current track. Its
// zero value plays the next entry.
type advanceOptions struct {
	// paused holds the next entry (or the current one on repeat one) paused
	// at its start instead of playing it, or stops at the end when nothing
	// follows.
	paused bool
}

// advance moves on from the current track: ended tells an end from a skip.
// It goes to the next entry, round to the first on repeat all, or to a
// radio with autoplay, past the entries the queue passes over.
func (p *Player) advance(ended bool) {
	p.advanceWith(ended, advanceOptions{})
}

func (p *Player) advanceWith(ended bool, o advanceOptions) {
	if len(p.s.Queue) == 0 {
		return
	}
	// The sleep timer may stop the music at the end of this track, which a
	// track that repeats ends too (sleep.go).
	if ended && p.sleepEnded() {
		return
	}
	if ended && p.s.Repeat == RepeatOne {
		p.playAt(p.s.Index, 0, !o.paused)
		return
	}
	if !ended {
		p.leaving()
	}
	if o.paused && p.s.nextIndex() < 0 {
		p.stopAtEnd(ended)
		return
	}
	m, at := p.moveOn(ended)
	m.paused = o.paused
	p.step(m, at+1)
}

// stopAtEnd stops at the end of the queue.
func (p *Player) stopAtEnd(ended bool) {
	if !ended {
		return
	}
	p.s.Playing = false
	p.s.Position = 0
	p.atEnd, p.paused = true, true
	// The track ended: the app hears how long it sounded.
	p.hear()
	p.tellHeard()
	p.tellTaste()
	p.report()
	p.emit(StateChange)
}

// previous goes back to the start of the track, or to the entry before it,
// past those the queue passes over, early in it as heard at its speed.
func (p *Player) previous() {
	p.clearLoop()
	at, _ := p.withoutParts(p.s.Position, p.s.Duration)
	heard, i := p.heard(at), p.s.Index
	if p.s.Live {
		// A live stream has no start to go back to: the track before
		// plays.
		heard = 0
	}
	switch {
	case heard > restartAfter:
		p.seek(0)
	case i > 0:
		p.step(p.moveBack(), i-1)
	case p.s.Repeat == RepeatAll && len(p.s.Queue) > 1:
		m := p.moveBack()
		m.wrapped = true
		p.step(m, len(p.s.Queue)-1)
	default:
		p.seek(0)
	}
}

// setVolume sets the volume the user chose, a Spotify Connect device's too.
func (p *Player) setVolume(v float64) {
	if math.IsNaN(v) {
		return
	}
	if p.out.Stream == nil {
		p.connect.most = 0
	}
	p.volumeTo(v)
}

// volumeTo plays at the volume v, and keeps it in the settings.
func (p *Player) volumeTo(v float64) {
	v = min(max(v, 0), 1)
	if v < 1e-9 {
		v = 0 // the steps down, of 0.05, end a hair above it
	}
	was := p.s.Volume
	p.s.Volume = v
	p.s.Muted = false
	p.apply()
	p.emit(StateChange)
	p.zeroVolume(was)
	if p.out.Stream != nil {
		return // the device's own, which the settings don't keep
	}
	if p.volumeTimer != nil {
		p.volumeTimer.Stop()
	}
	p.volumeTimer = p.after(saveVolumeAfter, func() { p.saveVolume(v) })
}

// saveVolume keeps the volume v in the settings, unless they keep it: a
// volume set from the settings, as an edit of settings.json sets it,
// comes back from its position a hair off, which saves nothing.
func (p *Player) saveVolume(v float64) {
	if saved := volume.Saved(v); math.Abs(p.svc.Settings().Volume-saved) > 1e-9 {
		p.svc.SaveVolume(saved)
	}
}

// apply gives the engines the volume.
func (p *Player) apply() {
	p.setStreamVolume()
	p.connect.setVolume(p.heardVolume())
	p.report()
}

// now is what plays, for the app.
func (p *Player) now() Now {
	n := Now{
		Playing:  p.s.Playing,
		Loading:  p.s.Loading,
		Waiting:  p.s.Waiting && p.s.WillPlay,
		Position: p.s.Position,
		Duration: p.s.Duration,
		Skipped:  p.skippedLength(),
		Live:     p.s.Live,
		Volume:   p.s.Volume,
		Shuffle:  p.s.Shuffle,
		Repeat:   p.s.Repeat,
		Speed:    p.s.Speed,
	}
	if p.s.Muted {
		n.Volume = 0
	}
	if cur, ok := p.s.Current(); ok {
		n.Track = &cur.Track
	}
	return n
}

// report tells the app what plays, and keeps the queue.
func (p *Player) report() {
	p.svc.Report(p.now())
	p.save()
}

// save keeps the queue, every saveEvery at most, as the task publishes it.
func (p *Player) save() {
	p.saveAsked = true
	p.saving.call(p, func() { p.saveDue = true })
}

// writeQueue keeps the state last published, unless a write kept it, or a
// later one, already: a write started earlier never lands over it.
func (p *Player) writeQueue() {
	p.writing.Lock()
	defer p.writing.Unlock()
	p.mu.Lock()
	st, order, played, version := p.snap, p.snapOrder, p.snapPlayed, p.version
	set, setSeq := p.snapSet, p.snapSetSeq
	p.mu.Unlock()
	if version <= p.written {
		return
	}
	// The queues kept beside the active one go first: written the other
	// way round, a stop between the two would leave the active queue
	// without the queue it is named in.
	if k, ok := p.svc.(Keeper); ok && setSeq > p.setWritten {
		k.SaveQueues(set)
		p.setWritten = setSeq
	}
	p.svc.SaveQueue(savedOf(st, order, played))
	p.written = version
}

// Flush keeps the queue and the volume as the player last published them,
// and tells the app how long the current entry's play sounded by then,
// before it returns, for the app to call as it quits, on the main thread.
// It writes the queue again only if the player published since the last
// write. It never waits on the player's goroutine, which may itself wait
// on the main thread, as the app's Report does for the tray: a flush that
// waited for it, or a call of Close in its place, would hang the quit.
func (p *Player) Flush() {
	p.flushHeard()
	p.writeQueue()
	p.mu.Lock()
	v := p.keptVolume(p.snap)
	p.mu.Unlock()
	p.saveVolume(v)
}

// savedOf is the queue of st as it survives a restart: the part of it
// savedWindow keeps, with the current entry's index in that part, which of
// its entries the radio added, which before the current one aren't among
// those played, and their own order, while shuffled, from unshuffled.
func savedOf(st State, unshuffled []Item, played map[string]bool) Saved {
	from, to := savedWindow(len(st.Queue), st.Index)
	kept := st.Queue[from:to]
	saved := Saved{
		ID:       st.QueueID,
		Tracks:   make([]media.Track, len(kept)),
		Index:    st.Index - from,
		Position: int(st.Position / time.Millisecond),
		Shuffle:  st.Shuffle,
		Repeat:   st.Repeat,
	}
	at := make(map[string]int, len(kept))
	for i, it := range kept {
		saved.Tracks[i] = it.Track
		at[it.UID] = i
		if it.Radio {
			saved.Radio = append(saved.Radio, i)
		}
		if it.Suggested {
			saved.Suggested = append(saved.Suggested, i)
		}
		if it.Chosen {
			saved.Chosen = append(saved.Chosen, i)
		}
		if it.Other != nil {
			if saved.Others == nil {
				saved.Others = map[int]media.Track{}
			}
			saved.Others[i] = *it.Other
		}
		if it.AsVideo {
			saved.AsVideo = append(saved.AsVideo, i)
		}
		if it.ListedSong {
			saved.ListedSongs = append(saved.ListedSongs, i)
		}
		if i < saved.Index && !played[it.UID] {
			saved.Unplayed = append(saved.Unplayed, i)
		}
	}
	for _, it := range unshuffled {
		if i, ok := at[it.UID]; ok {
			saved.Order = append(saved.Order, i)
		}
	}
	return saved
}

// The stream engine's events, as audio.Events.

// Time takes in the stream's position and duration.
func (p *Player) Time(position, duration time.Duration) {
	p.do(func() { p.onTime(position, duration) })
}

// Ended takes in the end of the stream.
func (p *Player) Ended() { p.do(p.onEnded) }

// onEnded moves on from the track that ended. A track that plays without
// the network, tried again, that ends before it holds broke off again: as
// a file cut short meanwhile, whose end now comes before where it stopped
// (#456). That try failed then, unless it resumed near the end the track
// had before it broke: the try's own length can be the cut file's.
func (p *Player) onEnded() {
	// A stream that queues may have gone on by itself to the next entry: it
	// hears where the player goes (queuer.go).
	p.retellQueue()
	if p.retry.n > 0 && p.loaded && p.playsOffline() && !p.endsNear(p.retry.from) {
		p.retryStream(p.retry.why)
		return
	}
	p.advanceWith(true, advanceOptions{paused: p.paused})
}

// endsNear reports whether at is within retryHold of the end of the
// current track's stream before it broke, or of the track's own length
// without one, or neither is known.
func (p *Player) endsNear(at time.Duration) bool {
	dur := p.retry.dur
	if dur == 0 {
		entry, _ := p.s.Current()
		dur = ms(entry.Track.DurationMs)
	}
	return dur == 0 || at >= dur-retryHold
}

// Error takes in a stream that failed, for err.
func (p *Player) Error(err error) { p.do(func() { p.onStreamError(err) }) }

// Playing takes in the stream playing or pausing.
func (p *Player) Playing(playing bool) { p.do(func() { p.onPlaying(playing) }) }

// Interrupted takes in the system interrupting the output, as
// audio.InterruptEvents: the track is paused, as by the user, so that other
// audio of it, or its stream tried again, waits for the user to play it.
func (p *Player) Interrupted() {
	p.do(func() {
		if p.loaded {
			p.paused = true
		}
	})
}

var _ audio.InterruptEvents = (*Player)(nil)

// Buffering takes in the stream waiting for its audio.
func (p *Player) Buffering(buffering bool) {
	p.do(func() {
		p.s.Buffering = buffering
		p.emit(StateChange)
		p.watchStall(buffering)
	})
}

func (p *Player) onTime(position, duration time.Duration) {
	if position > p.s.Position {
		// The track plays on, which a Time alone doesn't tell: the engine
		// also tells the time while a stream opens, and just before it tells
		// that one failed.
		p.retry.played = true
		p.failures = 0
		p.offlineSkips = 0
	}
	p.s.Position = position
	if duration > 0 && !p.s.Live {
		p.s.Duration = duration
	}
	p.refitLength()
	// The engine's time moves once it sounds: the log tells how long a
	// stream took, when long, to tell why tracks start late. A time of the
	// track before comes before the engine has this one.
	if !p.askedAt.IsZero() && p.loaded && position > p.askedFrom {
		took := time.Since(p.askedAt)
		if src := p.s.Source; took > slowStart && src != nil && src.Mode == ModeStream {
			log.Printf("mixmusic: %s started %.1fs after it was asked to play", src.Track.ID, took.Seconds())
		}
		p.askedAt = time.Time{}
	}
	p.emit(Progress)
	if p.unsounded && p.loaded && position > p.soundFrom {
		p.unsounded = false
		if p.s.Playing {
			p.s.Buffering, p.s.Loading = false, false
			p.sounded()
			p.report()
			p.emit(StateChange)
		}
	}
	p.onProgress()
}

func (p *Player) onPlaying(playing bool) {
	p.s.Playing = playing
	// An output that resumes on its own, as a cast device from its remote,
	// is no longer paused; ignore stale events while no stream is loaded.
	if playing && p.loaded {
		p.paused = false
	}
	// A stream not heard yet still loads, until its time moves (onTime).
	if playing && !p.unsounded {
		p.s.Buffering = false
		p.s.Loading = false
		p.sounded()
	}
	p.report()
	p.emit(StateChange)
}

func (p *Player) indexOf(uid string) int {
	for i, it := range p.s.Queue {
		if it.UID == uid {
			return i
		}
	}
	return -1
}
