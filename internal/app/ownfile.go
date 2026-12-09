package app

// A file of this computer in place of a track's stream (#680): the file the
// user chose for a track of YouTube Music or Spotify plays wherever the
// track shows, in MixMusic's own engine, and a file that is the song
// plays when its stream fails. The track keeps its service ID, so what
// was liked, played and scrobbled of it stays with the service's track.
// internal/localfiles keeps the choices and finds the match; nothing of
// it goes to any service.

import (
	"context"
	"strings"
	"sync"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// ownable reports whether a track can play a file of this computer in
// place of its stream: a song of YouTube Music or Spotify, not an episode.
func ownable(t media.Track) bool {
	return (t.Source == media.SourceYouTube || t.Source == media.SourceSpotify) && !t.IsEpisode()
}

// fileSource is how a file of this computer plays for track: from its
// path, in the engine, without the network. Track stays the one asked for,
// so the player and the windows go on with the service's track.
func (a *App) fileSource(path string, track media.Track) PlaybackSource {
	id := localfiles.TrackID(path)
	a.localFiles.Found(id)
	_, native, _ := media.ParseID(id)
	return PlaybackSource{Mode: PlaybackStream, URL: schemeURL(streamScheme) + "file/" + native, Track: track, Cached: true, File: true}
}

// ownSource returns how a track plays from the file the user chose for
// it, when that file is there as it was chosen. A file that changed or
// is gone gives way to the stream, which the user hears of once for each
// track, while the track plays now, as ctx says.
func (a *App) ownSource(ctx context.Context, track media.Track) (PlaybackSource, bool) {
	if a.localFiles == nil || !ownable(track) {
		return PlaybackSource{}, false
	}
	switch o := a.localFiles.Own(track.ID); o.Status {
	case localfiles.OwnReady:
		return a.fileSource(o.Path, track), true
	case localfiles.OwnChanged, localfiles.OwnGone:
		if player.PlaysNow(ctx) {
			a.tellOwnGone(track)
		}
	}
	return PlaybackSource{}, false
}

// ownTold are the tracks whose chosen file was found changed or gone, and
// told so, once each run.
type ownTold struct {
	mu   sync.Mutex
	told map[string]bool
}

// tellOwnGone tells the user, once for each track, that the file they
// chose for it changed or is gone, and its stream plays instead.
func (a *App) tellOwnGone(track media.Track) {
	a.ownTold.mu.Lock()
	again := a.ownTold.told[track.ID]
	if a.ownTold.told == nil {
		a.ownTold.told = map[string]bool{}
	}
	a.ownTold.told[track.ID] = true
	a.ownTold.mu.Unlock()
	if again {
		return
	}
	if p := a.goPlayer.Load(); p != nil {
		p.Tell(player.Notice{Message: locales.OwnFileGoneNote(track.Title), Error: true})
	}
}

// forgetOwnTold lets the user hear again of a file chosen for track that
// goes missing: it was chosen again, or taken back.
func (a *App) forgetOwnTold(id string) {
	a.ownTold.mu.Lock()
	delete(a.ownTold.told, id)
	a.ownTold.mu.Unlock()
}

// StandIn returns the file of this computer that plays in place of a
// stream that failed, while Use my own files when a stream fails is on:
// the one file that is the song of track, as localfiles.Match says. It is
// the player's, when its Services have it.
func (s playerServices) StandIn(track media.Track) (player.Source, bool) {
	a := s.a
	if a.localFiles == nil || !ownable(track) || !a.settings.Get().OwnFiles {
		return player.Source{}, false
	}
	path, ok := a.localFiles.Match(track)
	if !ok {
		return player.Source{}, false
	}
	return playerSource(a.fileSource(path, track)), true
}

var _ player.StandIn = playerServices{}

// ownPlays reports whether track plays from a file of this computer by
// itself, without the network: the file the user chose, while it is there,
// or the one the stand-in finds.
func (a *App) ownPlays(t media.Track) bool {
	if a.localFiles == nil || !ownable(t) {
		return false
	}
	if a.localFiles.Own(t.ID).Status == localfiles.OwnReady {
		return true
	}
	if !a.settings.Get().OwnFiles {
		return false
	}
	_, ok := a.localFiles.Match(t)
	return ok
}

// ownPath is the file of this computer that plays for a track of a
// service: the one that plays now, as now tells, or else the one the user
// chose, while it is there as it was chosen.
func (a *App) ownPath(t media.Track, now *player.Source) (string, bool) {
	if a.localFiles == nil || !ownable(t) {
		return "", false
	}
	if now != nil && now.File {
		_, native, ok := strings.Cut(now.URL, "file/")
		if ok {
			return localfiles.PathOf(media.ID(media.SourceFile, native))
		}
	}
	if o := a.localFiles.Own(t.ID); o.Status == localfiles.OwnReady {
		return o.Path, true
	}
	return "", false
}

// OwnFile is the file chosen for a track, as the windows show it.
type OwnFile struct {
	// Path is the file's, "" when none is chosen.
	Path string
	// Status is whether it can play.
	Status localfiles.OwnStatus
}

// OwnFile returns the file the user chose to play for a track of a
// service, and whether it can play.
func (l *LocalFiles) OwnFile(id string) OwnFile {
	o := l.a.localFiles.Own(id)
	return OwnFile{Path: o.Path, Status: o.Status}
}

// ChooseOwnFile has the track of id, of a service, play the file of fileID,
// a file of the music on this computer or a song with copies, wherever it
// shows.
func (l *LocalFiles) ChooseOwnFile(id, fileID string) error {
	if err := l.a.localFiles.SetOwn(id, fileID); err != nil {
		return err
	}
	l.a.forgetOwnTold(id)
	return nil
}

// UseStreamAgain takes back the file chosen for a track: it plays its
// stream again.
func (l *LocalFiles) UseStreamAgain(id string) error {
	l.a.forgetOwnTold(id)
	return l.a.localFiles.ClearOwn(id)
}
