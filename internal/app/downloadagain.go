package app

// The songs downloaded, again in the quality the settings now ask for (#1618):
// each keeps the quality it came in until the user asks for it, of one song in
// its menu, or of all in Library › Downloads.

import (
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// AgainOffer is what downloading the songs downloaded again takes: those the
// settings' quality changes, which they come in, and about how many bytes, in
// place of how many.
type AgainOffer struct {
	Quality   settings.Quality
	Tracks    []media.Track
	Size, Now int64
}

// qualityGiven is the quality what downloads now comes in: quality, but Normal
// where that is the best and MixMusic doesn't ask for it as the user's account.
func (a *App) qualityGiven() string {
	s := a.settings.Get().Clean()
	q := s.DownloadsIn()
	if q == settings.QualityBest && (onPhone || !s.AudioAsAccount || a.noAudioAsAccountSession() != "") {
		q = settings.QualityNormal
	}
	return string(q)
}

// AgainOffer returns what the songs downloaded take, downloaded again in the
// quality of the settings: none of them as High, which MixMusic doesn't ask
// for, is Normal by another name, and none that is hidden as explicit.
func (d *Downloads) AgainOffer() AgainOffer {
	a := d.a
	to := a.qualityGiven()
	var hides func(media.Track) bool
	if a.settings.Get().HideExplicit {
		hides = media.Track.ExplicitSong
	}
	tracks, now := a.downloads.Snapshot().Gaining(to, a.quality() == string(settings.QualityBest), hides)
	return AgainOffer{settings.Quality(to), tracks, downloads.Estimate(tracks, to), now}
}

// AgainIn returns the quality the settings have the download of t come in
// again, when that is another than it has.
func (d *Downloads) AgainIn(t media.Track) (settings.Quality, bool) {
	a := d.a
	k, ok := a.downloads.Lookup(t.ID)
	if !ok || a.hidesExplicit(t) || a.hidesExplicit(k.Track) {
		return "", false
	}
	to := a.qualityGiven()
	return settings.Quality(to), k.Gains(to, a.quality() == string(settings.QualityBest))
}

// Again downloads tracks downloaded before again in the quality q, and returns
// how many. They play from the files they have meanwhile.
func (d *Downloads) Again(q settings.Quality, tracks []media.Track) int {
	ids := make([]string, len(tracks))
	for i, t := range tracks {
		ids[i] = t.ID
	}
	return d.a.downloads.Again(string(q), ids...)
}

// KeepAsIs has tracks that download again keep the files they have.
func (d *Downloads) KeepAsIs(ids ...string) { d.a.downloads.KeepAsIs(ids...) }

// playsAudio reports whether a song plays from the audio of key, here or on a
// cast device, or is about to.
func (a *App) playsAudio(key string) bool {
	return a.proxy.Playing(stream.Path(key)) || a.castsAudio(key)
}

// castsAudio reports whether the cast device was served some of the audio of
// key, for a song cast or queued on it.
func (a *App) castsAudio(key string) bool {
	a.cast.mu.Lock()
	c := a.cast.active
	a.cast.mu.Unlock()
	return c != nil && c.server != nil && c.server.serves(key)
}

// serves reports whether the device fetched some of the audio of key, and may
// fetch more of it.
func (s *castServer) serves(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for path := range s.held {
		if castKey(path) == key {
			return true
		}
	}
	return false
}
