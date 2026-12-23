package main

// Long playlists: a playlist's page shows its first page of tracks at once,
// and reads the rest beside it, a page at a time, telling how it goes. Its
// Play and Shuffle take them all: asked while they come, they wait for
// them.

import (
	"context"
	"errors"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// wholeWait is how long what takes a whole playlist waits for it to be
// read, as a download: one of thousands of tracks takes minutes.
const wholeWait = 10 * time.Minute

// readPlaylistOn reads the tracks of a playlist past those it holds, from
// its service; tests answer for the services.
var readPlaylistOn = func(s *shell, ctx context.Context, p media.Playlist, onPage func(media.Playlist)) (media.Playlist, error) {
	return s.svc.Catalog.ReadOn(ctx, p, onPage)
}

// playlistRead is a playlist as a page reads it: from the first page its
// fetch got, on. The loads keep it under its key, beside the fetch's.
type playlistRead struct {
	key string
	// of is the fetch of the first page, and at the answer of it read on
	// from.
	of *loaded[media.Playlist]
	at int
	// p is the playlist as read so far; reading is set while the rest
	// comes, and err tells why the reading stopped before the end.
	p       media.Playlist
	reading bool
	// waiting is set while the service asked for a wait, which the read
	// keeps.
	waiting bool
	err     error
	// length is how long the tracks last, summed once they're all read, and
	// left 0 while a track has no length.
	length time.Duration
	// then plays the tracks once they're all read, as the user asked while
	// they came, unless another track started meanwhile: from is the entry
	// that was current as they asked, and does tells what then does.
	then   func([]media.Track)
	from   string
	does   string
	cancel context.CancelFunc
}

// readOn returns the playlist of of, the fetch of key, as read so far. Its
// first answer, and each answer of a refresh, start reading the rest
// beside the page; what waited for the reading before waits for the new
// one.
func (s *shell) readOn(key string, of *loaded[media.Playlist]) *playlistRead {
	key += " read"
	old, _ := s.loads[key].(*playlistRead)
	if old != nil && old.of == of && old.at == of.answers {
		return old
	}
	r := &playlistRead{key: key, of: of, at: of.answers, p: of.value}
	if old != nil {
		if old.cancel != nil {
			old.cancel()
		}
		r.then, r.from, r.does = old.then, old.from, old.does
	}
	s.loads[key] = r
	if r.p.More == "" {
		s.readDone(r, r.p, nil)
	} else {
		s.readRest(r)
	}
	return r
}

// readRest reads the rest of r, from where it is, beside the page. A read
// that the loads no longer keep, after another account signed in, stops.
func (s *shell) readRest(r *playlistRead) {
	ctx, cancel := context.WithCancel(context.Background())
	r.reading, r.waiting, r.err, r.cancel = true, false, nil, cancel
	from := r.p
	// The read waits as long as the service asks, within a limit, and
	// stops waiting once the loads no longer keep it.
	ctx = media.WithPageWait(ctx, func(left time.Duration) {
		s.update(func() {
			if s.loads[r.key] != r {
				cancel()
				return
			}
			r.waiting = left > 0
		})
	})
	go func() {
		defer cancel()
		p, err := readPlaylistOn(s, ctx, from, func(p media.Playlist) {
			s.update(func() {
				if s.loads[r.key] != r {
					cancel()
					return
				}
				r.p = p
				s.loadStamp++
			})
		})
		s.update(func() {
			if s.loads[r.key] == r {
				s.readDone(r, p, err)
			}
		})
	}()
}

// readDone takes the end of the reading of r: the playlist read, and why
// it stopped short, if it did. What the user asked to play meanwhile plays
// what was read.
func (s *shell) readDone(r *playlistRead, p media.Playlist, err error) {
	r.p, r.err, r.reading, r.waiting, r.cancel = p, err, false, false, nil
	s.loadStamp++
	if err == nil && lengthsKnown(p.Tracks) {
		r.length = total(p.Tracks)
	}
	if then := r.then; then != nil {
		r.then = nil
		if cur, _ := s.p.State().Current(); cur.UID == r.from {
			then(p.Tracks)
		}
	}
}

// whenRead gives do the tracks of r, the whole playlist: at once when
// they're read, else once they are, which the page tells as does says.
func (s *shell) whenRead(r *playlistRead, does string, do func([]media.Track)) {
	if !r.reading {
		do(r.p.Tracks)
		return
	}
	cur, _ := s.st.Current()
	r.then, r.from, r.does = do, cur.UID, does
}

// readLine tells how the reading of r, a list that noun names, goes: how
// many of its tracks came while the rest come, and what plays once they're
// here; how many could be read when a page failed, with a way to try
// again; and where a list too long was cut.
func (s *shell) readLine(r *playlistRead, noun string) {
	k := &s.lk
	n, count := len(r.p.Tracks), r.p.TrackCount
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case r.reading:
		var text string
		switch {
		case r.waiting && count > n && r.then != nil:
			text = locales.PlaylistReadWaitingOfThen(n, count, r.does)
		case r.waiting && count > n:
			text = locales.PlaylistReadWaitingOf(n, count)
		case r.waiting && r.then != nil:
			text = locales.PlaylistReadWaitingThen(n, r.does)
		case r.waiting:
			text = locales.PlaylistReadWaiting(n)
		case count > n && r.then != nil:
			text = locales.PlaylistReadLoadingOfThen(n, count, r.does)
		case count > n:
			text = locales.PlaylistReadLoadingOf(n, count)
		case r.then != nil:
			text = locales.PlaylistReadLoadingThen(n, r.does)
		default:
			text = locales.PlaylistReadLoading(n)
		}
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Style(style.Gap(8)).Margin(0, 0, 16).Children(func() {
			ui.Spinner().Style(style.Width(16), style.Height(16)).Label(locales.PlaylistReadLoadingLabel())
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(text).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
		})
	case r.err != nil:
		msg := locales.PlaylistReadPartialFirst(n, noun, errorText(r.err))
		if count > n {
			msg = locales.PlaylistReadPartialOf(n, noun, count, errorText(r.err))
		}
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Column().Margin(0, 0, 16).Children(func() {
			s.problem(errors.New(msg), func() { s.readRest(r) })
		})
	case r.p.Cut:
		text := locales.PlaylistReadCut(media.MaxTracks, noun)
		if count > n {
			text = locales.PlaylistReadCutOf(noun, count, n)
		}
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(text).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640)).Margin(0, 0, 16)
	case readShort(r.p):
		s.shortLine(r, noun)
	}
}
