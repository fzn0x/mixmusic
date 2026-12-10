package main

// Blocked artists (#649): Block artist in the menus of an artist's page and
// tile, and in the menu of every track, which lists each credited artist;
// Settings › Playback › Sound lists them, with an Unblock button. A block is
// one more reason the settings hide things for (explicit.go): the lists,
// radios and autoplay leave the artist out through the same filter, and the
// player passes over their entries (internal/player/blocked.go). A song of
// theirs the user picks by hand still plays.

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 82, (*shell).blockedArtistsRow) }

// filterMemo is the filter the shell made of the settings and of the
// artists blocked, kept while neither changes: the windows ask for it for
// each row they draw.
type filterMemo struct {
	base    media.Filter
	blocked *media.Blocklist
	out     media.Filter
}

// blockedFilter is base, the filter of what the settings hide, with the
// artists the user blocked.
func (s *shell) blockedFilter(base media.Filter) media.Filter {
	b := s.svc.Collection.Blocklist()
	if b.Empty() {
		return base
	}
	m := &s.hiding
	if m.blocked != b || !m.base.Same(base) {
		*m = filterMemo{base: base, blocked: b, out: base.Blocking(b)}
	}
	return m.out
}

// blocks reports whether the artist a is blocked.
func (s *shell) blocks(a media.Artist) bool { return s.svc.Collection.IsBlocked(a) }

// blockItem is the item of an artist's menus that blocks them, or takes the
// block back, beside Follow. An artist that stands for many, or none, as
// "Various artists", has none.
func (s *shell) blockItem(m *ui.Menu, a media.Artist) {
	blocked := s.blocks(a)
	if !blocked && !media.Blockable(a.Name) {
		return
	}
	label := locales.BlockLabel()
	if blocked {
		label = locales.BlockUnblock()
	}
	if m.Item(label).Chosen() {
		s.setArtistBlocked(a, !blocked)
	}
}

// blockArtistMenu is the Block artist submenu of a track's menu, beside
// Dislike: one item for each credited artist, which reads Unblock for one
// blocked.
func (s *shell) blockArtistMenu(m *ui.Menu, t media.Track) {
	if t.IsEpisode() {
		return
	}
	list := s.svc.Collection.Blocklist()
	var credits []media.Ref
	allBlocked := true
	for _, r := range t.Artists {
		blocked := list.Ref(t.Source, r)
		if blocked || media.Blockable(r.Name) {
			credits = append(credits, r)
			allBlocked = allBlocked && blocked
		}
	}
	if len(credits) == 0 {
		return
	}
	label := locales.BlockLabel()
	if allBlocked {
		label = locales.BlockUnblock()
	}
	m.Submenu(label, func(m *ui.Menu) {
		for _, r := range credits {
			blocked := list.Ref(t.Source, r)
			name := r.Name
			if blocked {
				name = locales.BlockUnblockNamed(r.Name)
			}
			if m.Item(name).Chosen() {
				s.setArtistBlocked(media.Artist{ID: r.ID, Source: t.Source, Name: r.Name}, !blocked)
			}
		}
	})
}

// setArtistBlocked blocks the artist a, or takes the block back. The player
// passes over their entries at once, and a block says so in a toast whose
// undo takes it back, follows the artist again if the block unfollowed
// them, and goes back to the song that played, as after a dislike.
func (s *shell) setArtistBlocked(a media.Artist, on bool) {
	back := func() {}
	if cur, ok := s.st.Current(); ok && on && media.NewBlocklist([]media.BlockedArtist{{ID: a.ID, Source: a.Source, Name: a.Name}}).Track(cur.Track) {
		uid, at := cur.UID, s.st.Position
		playing := s.st.Playing || s.st.Loading || s.st.Waiting && s.st.WillPlay
		back = func() { s.p.Return(uid, at, playing) }
	}
	unfollowed, err := s.svc.Collection.SetArtistBlocked(a, on)
	if err != nil {
		s.notes = append(s.notes, noticeOf(err))
		return
	}
	s.p.BlocksChanged()
	if unfollowed {
		s.releasesFollowed(a, false)
	}
	if !on {
		return
	}
	s.actionToasts = append(s.actionToasts, actionToast{locales.BlockedToast(a.Name), locales.PlayerUndo(), func() {
		if _, err := s.svc.Collection.SetArtistBlocked(a, false); err != nil {
			s.notes = append(s.notes, noticeOf(err))
			return
		}
		s.p.BlocksChanged()
		if unfollowed {
			if err := s.svc.Collection.SetArtistFollowed(a, true); err != nil {
				s.notes = append(s.notes, noticeOf(err))
			} else {
				s.releasesFollowed(a, true)
			}
		}
		back()
	}})
}

// blockedArtistsRow lists the artists the user blocked, the last blocked
// first, in Settings › Playback › Sound, under Skip songs you dislike: each
// with its service and an Unblock button.
func (s *shell) blockedArtistsRow(c *ui.Context) {
	blocked := s.svc.Collection.BlockedArtists()
	desc := locales.BlockedDesc()
	if len(blocked) == 0 {
		desc = locales.BlockedDescNone()
	}
	s.row(c, locales.BlockedTitle(), desc, func() {}, "block", "mute", "ban", "hide")
	for _, a := range blocked {
		s.row(c, a.Name, sourceName(a.Source), func() {
			if s.button(c, "unblock-"+a.ID+"-"+a.Name, locales.BlockedUnblock(), false).Label(locales.BlockedUnblockLabel(a.Name)).Clicked() {
				s.setArtistBlocked(media.Artist{ID: a.ID, Source: a.Source, Name: a.Name}, false)
			}
		}, "blocked", "block", "unblock")
	}
}
