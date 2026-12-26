package player

// Audio tracks (#663): the video of a stream may have several, its
// original audio, dubs and audio descriptions, which its Source lists
// once YouTube told them. The settings' Audio language chooses the one
// each video plays in; the user may choose another for the entry that
// plays, which it switches to from where it is, playing or paused as it
// was, as 5.1 switches: the choice holds for that entry while it is the
// current one, through its tries again too, and the next follows the
// settings. A change of the settings switches the entry that plays, unless
// the user chose its track.

import (
	"context"
	"log"
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// The kinds of audio tracks, as stream.TrackKind names them.
const (
	TrackOriginal    = "original"
	TrackDubbed      = "dubbed"
	TrackAutoDubbed  = "auto-dubbed"
	TrackDescription = "description"
)

// AudioTrack is one of the audio tracks of the video of a stream: ID tells
// it apart from the others, as "es" or "en-US", Kind is one of the Track
// kinds, and Name is YouTube's name of it, in English.
type AudioTrack struct {
	ID, Kind, Name string
}

// trackState is what the player keeps of the audio tracks of streams: the
// settings' Audio language, and the track the user chose for the current
// entry.
type trackState struct {
	language string
	// uid is the entry the user chose the track want of, "" for none: want
	// is "" for its original audio.
	uid, want string
}

// chosenKey marks the context of Prepare and PrepareStream of the entry
// the user chose an audio track of.
type chosenKey struct{}

// ChosenAudioTrack returns the audio track the user chose for the entry
// whose Prepare or PrepareStream ctx is of, as an AudioTrack's ID, "" for
// its original audio, and whether they chose one: else its video plays in
// the settings' Audio language.
func ChosenAudioTrack(ctx context.Context) (string, bool) {
	want, ok := ctx.Value(chosenKey{}).(string)
	return want, ok
}

// ChooseAudioTrack returns ctx, of Prepare or PrepareStream, marked with
// want, the audio track chosen for the entry, "" for its original, as the
// player marks them (ChosenAudioTrack).
func ChooseAudioTrack(ctx context.Context, want string) context.Context {
	return context.WithValue(ctx, chosenKey{}, want)
}

// chosenFor returns how to mark the context of a Prepare of the entry uid
// with the audio track the user chose for it, if they did.
func (p *Player) chosenFor(uid string) func(context.Context) context.Context {
	t := p.track
	return func(ctx context.Context) context.Context {
		if uid == "" || t.uid != uid {
			return ctx
		}
		return ChooseAudioTrack(ctx, t.want)
	}
}

// leaveTrack forgets the audio track chosen for an entry that is no
// longer the current one, as uid is.
func (p *Player) leaveTrack(uid string) {
	if p.track.uid != uid {
		p.track.uid, p.track.want = "", ""
	}
}

// SetAudioTrack plays the current entry's video in its audio track t, one
// of its Source's AudioTracks, from where it is, playing or paused as it
// was. The choice holds for the entry while it is the current one.
func (p *Player) SetAudioTrack(t AudioTrack) {
	p.do(func() {
		cur, ok := p.s.Current()
		src := p.s.Source
		if !ok || src == nil || src.Mode != ModeStream || src.Live ||
			!slices.ContainsFunc(src.AudioTracks, func(a AudioTrack) bool { return a.ID == t.ID }) {
			return
		}
		p.track.uid, p.track.want = cur.UID, t.ID
		if t.Kind == TrackOriginal {
			p.track.want = ""
		}
		if t.ID != src.AudioTrack {
			p.switchTrack()
		}
	})
}

// languageChanged takes in the settings' Audio language: the current
// entry's video plays in it, from where it is, when it has several
// tracks and the user chose none of them.
func (p *Player) languageChanged(s settings.Settings) {
	if s.AudioLanguage == p.track.language {
		return
	}
	p.track.language = s.AudioLanguage
	cur, ok := p.s.Current()
	if src := p.s.Source; ok && p.track.uid != cur.UID && src != nil && len(src.AudioTracks) > 1 {
		p.switchTrack()
	}
}

// switchTrack finds the current entry's stream again, in the audio track
// chosen for it, or the settings', and plays it from where the entry is
// then, playing or paused as it was, as 5.1 switches. One that loads, or
// waits for the network, takes it when it finds its stream again. A
// stream that didn't change plays on; one that couldn't be found leaves
// the track that plays as it is, and the log tells why.
func (p *Player) switchTrack() {
	cur, ok := p.s.Current()
	if !ok || !p.loaded || p.s.Source == nil || p.s.Source.Mode != ModeStream {
		return
	}
	token, uid := p.loadToken, cur.UID
	mark := p.chosenFor(uid)
	await(p, func(ctx context.Context) (Source, error) {
		return p.svc.PrepareStream(mark(PlayingNow(ctx)), cur.Track)
	}, func(src Source, err error) {
		now, ok := p.s.Current()
		if token != p.loadToken || !ok || now.UID != uid || !p.loaded || p.s.Source == nil {
			return
		}
		if err != nil {
			log.Printf("mixmusic: the audio track of %s didn't change: %v", cur.Track.ID, err)
			return
		}
		was := p.s.Source
		if src.Mode != ModeStream || src.Live || was.Live {
			return
		}
		p.s.Source = &src
		if src.URL == was.URL && src.SurroundURL == was.SurroundURL {
			p.emit(StateChange)
			return
		}
		log.Printf("mixmusic: %s plays in its audio track %q from %s", cur.Track.ID, src.AudioTrack, p.s.Position.Round(time.Second))
		p.stopReadying()
		p.stopRequality() // it's in the quality chosen already
		p.readyURL = ""
		p.stereoOnly = false
		p.knowReady(src)
		p.loadAudio(src, p.cue(p.s.Position, !p.paused), false)
		p.readySurround()
		p.emit(StateChange)
	})
}
