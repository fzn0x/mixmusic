package app

import "github.com/fzn0x/mixmusic/internal/media"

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
