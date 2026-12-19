package player

// A file of this computer in place of a stream that failed (#680): when a
// YouTube Music or Spotify track can't play, its stream failing for good,
// or the network gone with the track not downloaded, the app may know the
// one file of the music on this computer that is the same song, which
// plays instead, from where the stream was. The track stays the
// service's. Which file, and whether the settings let it play, is the
// app's to say (StandIn).

import (
	"log"
	"runtime"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// standIn plays a file of this computer in place of the stream of entry,
// the current one, from start, when the app finds one that is the song,
// and tells whether it did. why is what failed the stream. A file that
// plays already is not stood in for with another.
func (p *Player) standIn(token int, entry Item, start time.Duration, autoplay bool, why error) bool {
	f, ok := p.svc.(StandIn)
	t := entry.Track
	if !ok || token != p.loadToken || t.IsEpisode() || t.Source != media.SourceYouTube && t.Source != media.SourceSpotify {
		return false
	}
	if src := p.s.Source; src != nil && src.File {
		return false
	}
	src, ok := f.StandIn(t)
	if !ok {
		return false
	}
	p.tried(p.way(entry), why)
	log.Printf("mixmusic: %s couldn't play from its stream (%v): playing a file of this computer instead", t.ID, why)
	p.notify(Notice{Message: standInNote(hostOS, t.Title)})
	p.endWait()
	p.loadStream(src, start, autoplay)
	return true
}

// hostOS is the system MixMusic runs on, which tests change.
var hostOS = runtime.GOOS

// standInNote is the notice that a file plays in place of the stream of
// the track titled title: a phone, a tablet or a TV says this device, a
// computer says this computer (#1401). The player has no onPhone, so the
// system it runs on says which: Android and iOS are the phones' and the
// tablets' and the TVs' (Android TV is android).
func standInNote(goos, title string) string {
	if goos == "android" || goos == "ios" {
		return locales.OwnFileStandInNoteDevice(title)
	}
	return locales.OwnFileStandInNote(title)
}
