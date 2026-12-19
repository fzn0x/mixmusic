package player

// What the player tells the app of the user's taste, and what it asks of
// it for autoplay (#593). Two things come of what plays: a track heard in
// full (80% or more of it) and a track the user skipped early, by Next or
// a click on another entry, before 20 seconds and 20% of it. A track that
// failed to load never sounded, one passed over as disliked or made with
// AI never became current, and autoplay's own moves leave no flag: none
// of them is told. A play that counts is told as before (RecordPlay).
//
// Autoplay's songs come from the app when its Services have it too: the
// app ranks YouTube Music's radios by what it learned, and carries on
// after a song on this computer, which has no radio, from the user's own
// songs. Without, autoplay adds YouTube Music's radio as it came, and
// stops after a song on this computer.

import (
	"context"
	"time"

	"github.com/fzn0x/mixmusic/internal/affinity"
	"github.com/fzn0x/mixmusic/internal/media"
)

// Tasting is what the player tells the app of the tracks the user heard in
// full or skipped, when its Services have it too. Its methods are called
// beside the player, never on its goroutine.
type Tasting interface {
	// TasteFinished tells that track played to 80% or more.
	TasteFinished(track media.Track)
	// TasteSkipped tells that the user skipped track early.
	TasteSkipped(track media.Track)
}

// Autoplaying is what the player asks of the app for autoplay's songs, when
// its Services have it too.
type Autoplaying interface {
	// AutoRadio returns the songs autoplay adds after seed, the track that
	// ended, in the order they play: none for a track that has no
	// radio, and for a track on this computer or on the user's server,
	// their own songs. queued are the tracks the queue holds.
	AutoRadio(ctx context.Context, seed media.Track, queued []media.Track) ([]media.Track, error)
}

// radioFor reports whether autoplay has songs to add after the track t: a
// track of a service has its radio; one of the user's own music has
// songs of theirs where the app gives them.
func (p *Player) radioFor(t media.Track) bool {
	// A radio station plays on: nothing follows it (#924).
	if t.Source == media.SourceRadio {
		return false
	}
	if !media.Owned(t.Source) {
		return true
	}
	_, ok := p.svc.(Autoplaying)
	return ok
}

// autoRadio asks for the songs autoplay adds after seed: the app's, or the
// radio of its service as it comes.
func (p *Player) autoRadio(seed media.Track) func(ctx context.Context) ([]media.Track, error) {
	if a, ok := p.svc.(Autoplaying); ok {
		queued := p.queuedTracks()
		return func(ctx context.Context) ([]media.Track, error) { return a.AutoRadio(ctx, seed, queued) }
	}
	return func(ctx context.Context) ([]media.Track, error) { return p.svc.Radio(ctx, seed) }
}

// queuedTracks are the tracks the queue holds now.
func (p *Player) queuedTracks() []media.Track {
	queued := make([]media.Track, len(p.s.Queue))
	for i, it := range p.s.Queue {
		queued[i] = it.Track
	}
	return queued
}

// leaving notes that the user is leaving the current entry, by Next or a
// click on another entry: if it stops sounding early, that is a skip.
func (p *Player) leaving() { p.sounding.userLeft = true }

// tellTaste tells the app whether the entry that stops being current was
// heard in full or skipped early, once for each entry.
func (p *Player) tellTaste() {
	h := &p.sounding
	ts, ok := p.svc.(Tasting)
	if !ok || h.tasted || h.uid == "" || h.track.ID == "" || h.track.IsEpisode() || p.s.Live {
		return
	}
	switch {
	case affinity.IsFull(h.time, h.length):
		go ts.TasteFinished(h.track)
	case h.userLeft && affinity.IsEarlySkip(h.time, h.length):
		go ts.TasteSkipped(h.track)
	default:
		return
	}
	h.tasted = true
}

// length is the length of the entry whose time is heard: the stream's, or
// the one its list tells, 0 when neither is known.
func (p *Player) lengthOf(entry Item) time.Duration {
	if p.s.Duration > 0 {
		return p.s.Duration
	}
	return ms(entry.Track.DurationMs)
}
