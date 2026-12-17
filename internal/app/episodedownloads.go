package app

// Downloaded episodes (#683): a YouTube Music episode downloads on the
// queue songs use, and plays from its file, offline too. What it needs
// besides its audio, the app keeps here:
//
//   - its details, with the chapters of its description, beside its audio
//     (internal/downloads/details.go), read before the network, so that
//     they show offline, after a restart too. Its place needs nothing: the
//     places of the episodes are on this computer (positions.json) and
//     are kept whether the episode plays from its file or from YouTube.
//   - Delete once played: a downloaded episode that counts as played, as
//     heard to its end or marked so, is removed once it is no longer the
//     one that plays, so that its file isn't taken from under it.
//
// A private session changes none of it: it keeps plays out of the history
// and the services', not the places of episodes, nor what the user asked
// to download.

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
)

// keptDetails returns the details kept of the episode t, beside its
// download.
func (a *App) keptDetails(t media.Track) (media.EpisodeDetails, bool) {
	_, video, err := media.ParseID(t.ID)
	if err != nil {
		return media.EpisodeDetails{}, false
	}
	path, ok := a.downloads.Snapshot().DetailsFile(video)
	if !ok {
		return media.EpisodeDetails{}, false
	}
	data, err := os.ReadFile(path)
	var d media.EpisodeDetails
	if err != nil || json.Unmarshal(data, &d) != nil {
		return media.EpisodeDetails{}, false
	}
	return d, true
}

// keepDetails keeps the details d of the episode t beside its download,
// when the downloads hold its audio. The downloads write them, so that a
// download removed as they load doesn't leave them behind.
func (a *App) keepDetails(t media.Track, d media.EpisodeDetails) {
	_, video, err := media.ParseID(t.ID)
	if err != nil {
		return
	}
	if _, ok := a.downloads.Snapshot().DetailsFile(video); !ok {
		return
	}
	data, err := json.Marshal(d)
	if err != nil {
		return
	}
	if _, err := a.downloads.WriteDetails(video, data); err != nil {
		log.Printf("mixmusic: keeping the details of %s: %v", t.ID, err)
	}
}

// keepDetailsOf asks for the details of the episode t, which downloaded,
// and keeps them: offline, or when they can't load, they're kept the next
// time they load online (EpisodeDetails).
func (a *App) keepDetailsOf(t media.Track) {
	if a.offline() {
		return
	}
	if _, ok := a.keptDetails(t); ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), keepWait)
	defer cancel()
	// EpisodeDetails keeps what it loads beside the download.
	(&Catalog{a}).EpisodeDetails(ctx, t)
}

// heardEpisodes are the downloaded episodes that counted as played, and
// wait to be removed (Delete once played).
type heardEpisodes struct {
	mu  sync.Mutex
	ids map[string]bool
}

// deletesPlayed reports whether the settings remove a downloaded episode
// once it counts as played.
func (a *App) deletesPlayed() bool { return a.settings != nil && a.settings.Get().DeletePlayedEpisodes }

// heardDownloaded notes that the episode id counted as played, when it is
// downloaded and the settings remove those: it goes once it isn't the one
// that plays (sweepHeard).
func (a *App) heardDownloaded(id string) {
	if !a.deletesPlayed() || a.downloads.State(id).Kind == downloads.None {
		return
	}
	h := &a.heard
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ids == nil {
		h.ids = map[string]bool{}
	}
	h.ids[id] = true
}

// unheardDownloaded takes back heardDownloaded, as the episode is marked
// not played.
func (a *App) unheardDownloaded(id string) {
	h := &a.heard
	h.mu.Lock()
	delete(h.ids, id)
	h.mu.Unlock()
}

// sweepHeard removes the downloads of the episodes heard, but the one
// that plays, current: "" while none does.
func (a *App) sweepHeard(current string) {
	h := &a.heard
	h.mu.Lock()
	if len(h.ids) == 0 {
		h.mu.Unlock()
		return
	}
	var gone []string
	for id := range h.ids {
		if id != current {
			gone = append(gone, id)
			delete(h.ids, id)
		}
	}
	h.mu.Unlock()
	if len(gone) > 0 {
		a.downloads.Remove(gone...)
	}
}

// keepPlace keeps where the episode that plays is (keepPosition), and
// notes that it counted as played at this report, to remove its download.
func (a *App) keepPlace(np NowPlaying) {
	current := ""
	if np.Track != nil {
		current = np.Track.ID
	}
	a.sweepHeard(current)
	if np.Track == nil || !np.Track.IsEpisode() || np.Live || np.Loading {
		return
	}
	was, _ := a.positions.Get(np.Track.ID)
	a.positions.Keep(*np.Track, time.Duration(np.PositionMs)*time.Millisecond, time.Duration(np.DurationMs)*time.Millisecond)
	if now, ok := a.positions.Get(np.Track.ID); ok && now.Played && !was.Played {
		a.heardDownloaded(np.Track.ID)
	}
}

// RemovePlayed removes the downloaded episodes already played: the
// switch Delete once played does as it turns on. The one that plays stays
// until it ends.
func (d *Downloads) RemovePlayed() {
	a := d.a
	for _, t := range a.downloads.Snapshot().Tracks() {
		if !t.IsEpisode() {
			continue
		}
		if pos, ok := a.positions.Get(t.ID); ok && pos.Played {
			a.heardDownloaded(t.ID)
		}
	}
	a.mu.Lock()
	current := ""
	if a.nowPlaying.Track != nil {
		current = a.nowPlaying.Track.ID
	}
	a.mu.Unlock()
	a.sweepHeard(current)
}
