package library

// Mixes kept in step with a playlist on YouTube Music (#642). A linked
// mix holds its link: the playlist, the video IDs last sent there, and
// whether edits wait to be sent. The app sends them and brings back the
// edits made on YouTube Music (internal/app/mixsync.go); the library keeps
// the link, marks it unsent with each edit of the mix's tracks or name, in
// the same write, and tells the app of the edit.

import (
	"errors"
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
)

// ErrNotLinked is returned for a mix that isn't kept in step with a
// playlist.
var ErrNotLinked = errors.New("library: that mix isn't kept in step with a playlist")

// ErrMixChanged is returned for a change worked out from a mix that has
// changed since: nothing changed.
var ErrMixChanged = errors.New("library: the mix changed meanwhile")

// YouTubeLink ties a mix to the playlist on YouTube Music that follows it.
type YouTubeLink struct {
	// Playlist is the playlist's ID on YouTube Music, PL….
	Playlist string `json:"playlist"`
	// Account names the account or brand channel the playlist is of, as
	// the app names them: signed in as another, nothing is sent.
	Account string `json:"account,omitempty"`
	// Title is the mix's name as the playlist last took it: a rename of
	// the mix renames the playlist, and a name the playlist was given on
	// its own stays until then.
	Title string `json:"title,omitempty"`
	// Sent are the video IDs last sent, in the mix's order, a video the
	// mix holds twice twice: a send takes out of the playlist only those
	// of them the mix no longer holds, and leaves the songs added on
	// YouTube Music.
	Sent []string `json:"sent,omitempty"`
	// Unsent is set while edits of the mix wait to be sent.
	Unsent bool `json:"unsent,omitempty"`
	// Files and Missing count the mix's tracks that stay out of the
	// playlist, as the last send found them: files on this computer, and
	// those with no recording found on YouTube Music.
	Files   int `json:"files,omitempty"`
	Missing int `json:"missing,omitempty"`
}

// LinkedMix is a mix as a send or a bring-back works from it: its tracks,
// its name and its link, as they were when it was read.
type LinkedMix struct {
	Tracks []media.Track
	Title  string
	Link   YouTubeLink
}

// stepMark is what an edit of a linked mix compares, to tell whether it
// changed what the playlist follows: the IDs of its tracks, and its name.
type stepMark struct {
	ids   []string
	title string
}

// mark returns what an edit of p compares, or nil while p isn't linked.
func (p *Playlist) mark() *stepMark {
	if p.YouTube == nil {
		return nil
	}
	return &stepMark{ids: trackIDs(p.Tracks), title: p.Title}
}

// leftStep marks the link of p unsent when an edit changed what was
// marked of it, and reports whether it did.
func (p *Playlist) leftStep(was *stepMark) bool {
	if was == nil || p.YouTube == nil || (p.Title == was.title && slices.Equal(trackIDs(p.Tracks), was.ids)) {
		return false
	}
	p.YouTube.Unsent = true
	return true
}

// trackIDs returns the IDs of tracks, in their order.
func trackIDs(tracks []media.Track) []string {
	ids := make([]string, len(tracks))
	for i, t := range tracks {
		ids[i] = t.ID
	}
	return ids
}

// OnLinkedEdit has fn told, by the mix's ID, of each edit of a linked mix
// that changed its tracks or its name, once it's saved.
func (l *Library) OnLinkedEdit(fn func(id string)) { l.linkedEdits.Store(&fn) }

// toldLinkedEdit tells of an edit of the linked mix id.
func (l *Library) toldLinkedEdit(id string) {
	if fn := l.linkedEdits.Load(); fn != nil {
		(*fn)(id)
	}
}

// Link returns the link of the mix id, if it's kept in step with a
// playlist.
func (l *Library) Link(id string) (YouTubeLink, bool) {
	for _, p := range l.file.Get().Playlists {
		if p.ID == id && p.YouTube != nil {
			return *p.YouTube, true
		}
	}
	return YouTubeLink{}, false
}

// LinkedMixes returns the IDs of the mixes kept in step with a playlist,
// and of those whose edits wait to be sent.
func (l *Library) LinkedMixes() (linked, unsent []string) {
	for _, p := range l.file.Get().Playlists {
		if p.YouTube != nil {
			linked = append(linked, p.ID)
			if p.YouTube.Unsent {
				unsent = append(unsent, p.ID)
			}
		}
	}
	return linked, unsent
}

// Mix returns the mix id as a send or a bring-back works from it, linked
// or not: its link is the zero one while it isn't.
func (l *Library) Mix(id string) (LinkedMix, error) {
	for _, p := range l.file.Get().Playlists {
		if p.ID != id {
			continue
		}
		m := LinkedMix{Tracks: slices.Clone(p.Tracks), Title: p.Title}
		if p.YouTube != nil {
			m.Link = *p.YouTube
			m.Link.Sent = slices.Clone(p.YouTube.Sent)
		}
		return m, nil
	}
	return LinkedMix{}, ErrNoPlaylist
}

// LinkMix links the mix id to a playlist, made of the mix as it was at
// was. When the mix changed since, its link waits to send it, and the
// edit is told, as for an edit of a linked mix. The mix's place and the
// time it last changed stay.
func (l *Library) LinkMix(id string, was LinkedMix, link YouTubeLink) error {
	edited := false
	err := l.file.Update(func(d *Data) error {
		p, err := linkable(d, id)
		if err != nil {
			return err
		}
		link.Sent = slices.Clone(link.Sent)
		p.YouTube = &link
		edited = p.leftStep(&stepMark{ids: trackIDs(was.Tracks), title: was.Title})
		return nil
	})
	if edited && err == nil {
		l.toldLinkedEdit(id)
	}
	return err
}

// linkable returns the mix id of d, if it exists.
func linkable(d *Data, id string) (*Playlist, error) {
	i := slices.IndexFunc(d.Playlists, func(p Playlist) bool { return p.ID == id })
	if i < 0 {
		return nil, ErrNoPlaylist
	}
	return &d.Playlists[i], nil
}

// Unlink stops keeping the mix id in step: the playlist stays as it is.
func (l *Library) Unlink(id string) error {
	return l.file.Update(func(d *Data) error {
		p, err := linkable(d, id)
		if err != nil {
			return err
		}
		if p.YouTube == nil {
			return ErrNotLinked
		}
		p.YouTube = nil
		return nil
	})
}

// Sent records a send of the mix id as it was at was: sent are the video
// IDs that went, and files and missing count the tracks that stayed out.
// Unless whole is set, or the mix changed since, its edits still wait to
// be sent.
func (l *Library) Sent(id string, was LinkedMix, sent []string, files, missing int, whole bool) error {
	return l.updateLink(id, was.Link.Playlist, func(p *Playlist) error {
		p.YouTube.Sent = slices.Clone(sent)
		p.YouTube.Title = was.Title
		p.YouTube.Files, p.YouTube.Missing = files, missing
		if whole && p.Title == was.Title && slices.Equal(trackIDs(p.Tracks), trackIDs(was.Tracks)) {
			p.YouTube.Unsent = false
		}
		return nil
	})
}

// TakeBack gives the mix id the tracks brought back from its playlist,
// worked out from the mix as it was at was: when it changed since, nothing
// changes, and it's ErrMixChanged. sent are the playlist's video IDs as
// they were read, which the mix agrees with now. The edits that waited
// to be sent still wait: none is told.
func (l *Library) TakeBack(id string, was LinkedMix, tracks []media.Track, sent []string) error {
	return l.updateLink(id, was.Link.Playlist, func(p *Playlist) error {
		if !slices.Equal(trackIDs(p.Tracks), trackIDs(was.Tracks)) {
			return ErrMixChanged
		}
		if !slices.Equal(trackIDs(tracks), trackIDs(p.Tracks)) {
			p.Tracks = slices.Clone(tracks)
			p.Updated = l.now()
		}
		p.YouTube.Sent = slices.Clone(sent)
		return nil
	})
}

// updateLink changes the mix id, linked to the playlist, with fn: when it
// isn't linked to it any longer, nothing changes, and it's ErrNotLinked,
// nor when fn fails.
func (l *Library) updateLink(id, playlist string, fn func(p *Playlist) error) error {
	return l.file.Update(func(d *Data) error {
		p, err := linkable(d, id)
		switch {
		case err != nil:
			return err
		case p.YouTube == nil || p.YouTube.Playlist != playlist:
			return ErrNotLinked
		}
		return fn(p)
	})
}
