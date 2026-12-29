package app

import (
	"context"
	"log"

	"github.com/fzn0x/mixmusic/internal/lastfm"
	"github.com/fzn0x/mixmusic/internal/listenbrainz"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/scrobble"
	"github.com/fzn0x/mixmusic/locales"
)

// sendLoves sends a like of track to each scrobbling service whose Send
// likes as loves is on, as a love, and an unlike as the love taken back:
// a track the services count, as scrobbleTrack tells, of a connection the
// service accepts.
func (a *App) sendLoves(ctx context.Context, track media.Track, liked bool) {
	a.mu.Lock()
	lf, lb, fm := a.lastfm, a.listenbrainz.conn, a.librefm.conn
	a.mu.Unlock()
	id, t := scrobbleTrack(NowPlaying{Track: &track})
	if lf == nil && lb == nil && fm == nil || id == "" {
		return
	}
	s := a.settings.Get()
	a.mu.Lock()
	var lfOn, lbOn, fmOn bool
	var token, fmKey string
	if lf != nil {
		lfOn = s.LastfmLoves && !lf.expired && !lf.lovesRefused
	}
	if lb != nil {
		lbOn, token = s.ListenBrainzLoves && !lb.expired, lb.creds.Token
	}
	if fm != nil {
		fmOn, fmKey = s.LibrefmLoves && !fm.expired, fm.creds.Session.Key
	}
	a.mu.Unlock()
	if lfOn {
		c, err := a.lastfmStore.Load()
		if err == nil {
			err = lf.client.Love(ctx, c.Session.Key, t, liked)
		}
		switch {
		case lastfm.ProRequired(err):
			a.lastfmLovesRefused(lf)
		case err != nil:
			log.Printf("mixmusic: sending a love to Last.fm: %v", err)
		}
	}
	if lbOn {
		if err := lb.love(ctx, token, t, liked); err != nil {
			log.Printf("mixmusic: sending a love to ListenBrainz: %v", err)
		}
	}
	if fmOn {
		if err := fm.client.Love(ctx, fmKey, t, liked); err != nil {
			log.Printf("mixmusic: sending a love to Libre.fm: %v", err)
		}
	}
}

// lastfmLovesRefused stops the loves of the Last.fm connection lf, which
// Last.fm refused for want of Last.fm Pro on the API key's account, till
// the connection is made again, and says so once: the likes stay in
// MixMusic, and scrobbles go on, as Last.fm takes them without Pro.
func (a *App) lastfmLovesRefused(lf *scrobbles) {
	a.mu.Lock()
	told := lf.lovesRefused
	lf.lovesRefused = true
	a.mu.Unlock()
	if !told {
		log.Printf("mixmusic: Last.fm takes loves only from an API key whose account has Last.fm Pro: no more are sent")
		tellScrobbles(a, player.Notice{Message: locales.LastfmLovesProRequired()})
	}
}

// tellScrobbles has the windows tell n, of a scrobbling service, through the
// player, once it's there.
var tellScrobbles = func(a *App, n player.Notice) {
	if p := a.goPlayer.Load(); p != nil {
		p.Tell(n)
	}
}

// love sends the love of t, or takes it back, by the MessyBrainz ID its
// recording got when it played, or else by the MusicBrainz ID the
// server's lookup finds: a track it finds none of is left out.
func (l *brainzScrobbles) love(ctx context.Context, token string, t scrobble.Track, loved bool) error {
	r := listenbrainz.Recording{MSID: l.recordings.msid(t.ID)}
	if r.MSID == "" {
		mbid, err := l.client.Lookup(ctx, token, t)
		if err != nil || mbid == "" {
			return err
		}
		r.MBID = mbid
	}
	return l.client.Love(ctx, token, r, loved)
}
