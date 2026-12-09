package app

import (
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// hidden is the filter of what the settings leave out of the lists the
// services make (media.Filter, #650): radios, an artist's songs played,
// what the assistants find and what plugins read go through it, as the
// windows' lists do. Each reason to hide plugs into it, as the artists
// the user blocked do (#649).
func (a *App) hidden() media.Filter {
	return a.settings.Get().Hiding().Blocking(a.library.Blocklist())
}

// Hidden is the filter of what the settings leave out of the lists the
// services make, which the plugins' reads of the catalog go through.
func (c *Catalog) Hidden() media.Filter { return c.a.hidden() }

// MadeWithAI is the reason to hide the songs YouTube labels as made with
// AI (media.HideMadeWithAI, #648), for the windows to add to their filter
// while Skip songs made with AI is on. It hides a YouTube Music song whose
// label MixMusic kept (labels.go) as of asOf, and asks YouTube nothing: a
// song whose label isn't known shows, and one labeled after asOf shows
// until the page loads again. The queue and the player have their own way
// of passing over such songs, which this leaves alone, as it does radios.
func (c *Catalog) MadeWithAI(asOf time.Time) media.Reason {
	return media.HideMadeWithAI(func(t media.Track) bool {
		if t.Source != media.SourceYouTube || t.Episode != nil {
			return false
		}
		_, videoID, err := media.ParseID(t.ID)
		return err == nil && c.a.labels.LabeledBefore(videoID, asOf)
	})
}
