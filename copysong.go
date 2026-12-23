package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// copySongItems is Copy in a song's menu: a submenu that copies the song's
// link, its title, its artists and "Artist - Title". It is the one place a
// song's menu gets these, so the menus of rows, tiles, the player bar, the
// queue and the video page all offer the same. What the song lacks has no
// item: a file on this computer has no link, and a song may name no artist.
func (s *shell) copySongItems(m *ui.Menu, t media.Track) {
	artists := names(t.Artists)
	s.submenu(m, locales.CopySongMenu(), func(m *ui.Menu) {
		copies := func(label, text, copied string) {
			m.Item(label).OnClick(func() {
				copyText(text)
				s.tell(notice(copied))
			})
		}
		if t.URL != "" {
			copies(locales.CopySongLink(), t.URL, locales.CopySongLinkCopied())
		}
		if t.Title != "" {
			copies(locales.CopySongTitle(), t.Title, locales.CopySongTitleCopied())
		}
		if artists != "" {
			copies(locales.CopySongArtist(), artists, locales.CopySongArtistCopied())
		}
		if t.Title != "" && artists != "" {
			copies(locales.CopySongArtistTitle(), artists+" - "+t.Title, locales.CopySongArtistTitleCopied())
		}
	})
}
