package main

import (
	"context"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// saveOnYouTube saves a song to the user's library on YouTube Music, or
// takes it out; tests answer for YouTube.
var saveOnYouTube = func(s *shell, ctx context.Context, t media.Track, on bool) error {
	return s.svc.Collection.SetSongSaved(ctx, t, on)
}

// youtubeSongsKey is the load of the songs the user saved to their
// library on YouTube Music, apart from those they liked.
const youtubeSongsKey = "youtube:songs"

func (s *shell) youtubeSongs() *loaded[[]media.Track] {
	return wholeList(s, youtubeSongsKey, s.svc.Collection.YouTubeSongs)
}

// keepYouTubeSongs fetches the songs of the user's library on YouTube
// Music once they're signed in, before any track menu opens, which tells
// from them whether a song is there: the system's menus show what they
// held as they opened, as keepYouTubePlaylists says.
func (s *shell) keepYouTubeSongs() {
	if s.accounts().YouTube.SignedIn {
		s.youtubeSongs()
	}
}

// songInLibrary reports whether a song is in the user's library on
// YouTube Music, as far as the songs fetched say.
func (s *shell) songInLibrary(id string) bool {
	l := s.youtubeSongs()
	return l.done && slices.ContainsFunc(l.value, func(t media.Track) bool { return t.ID == id })
}

// askSavedOnYouTube asks YouTube Music whether a song is in the user's
// library there; tests answer for YouTube.
var askSavedOnYouTube = func(s *shell, ctx context.Context, t media.Track) (bool, error) {
	return s.svc.Collection.SongSaved(ctx, t)
}

// songSavedKey is the load of whether YouTube Music tells of a song, by
// its ID, that it is in the user's library.
func songSavedKey(id string) string { return "youtube:saved:" + id }

// savedApart reports whether YouTube Music tells of a song that it is in
// the user's library, while the songs fetched may lack it: as they come,
// or of a list that came in part, or not at all. It asks once, as the
// song's menu opens; until the answer comes, the song isn't.
func (s *shell) savedApart(t media.Track) bool {
	if l := s.youtubeSongs(); l.done && l.err == nil {
		return false
	}
	l := fetch(s, songSavedKey(t.ID), func(ctx context.Context) (bool, error) { return askSavedOnYouTube(s, ctx, t) })
	return l.done && l.err == nil && l.value
}

// librarySongItem is the item of a YouTube Music song's menu that saves it
// to the user's library there, without liking it, or takes it out, for a
// user signed in. It waits while a change of the song goes.
func (s *shell) librarySongItem(m *ui.Menu, t media.Track) {
	if t.Source != media.SourceYouTube || t.IsEpisode() || !s.signedIn(media.SourceYouTube) {
		return
	}
	saved := s.songInLibrary(t.ID) || s.savedApart(t)
	label := locales.LibraryAddToLibrary()
	if saved {
		label = locales.LibraryRemoveFromLibrary()
	}
	m.Item(label).Disabled(s.keeping["song:"+t.ID]).OnClick(func() {
		s.saveSong(t, !saved)
	})
}

// saveSong saves a song to the user's library on YouTube Music, or takes
// it out. The library and the menus show it at once, and put it back as
// it was if YouTube refuses; the songs aren't read again, which YouTube
// may answer as they were a moment before.
func (s *shell) saveSong(t media.Track, on bool) {
	key := "song:" + t.ID
	s.keeping[key] = true
	s.listSong(t, on)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := saveOnYouTube(s, ctx, t, on)
		s.update(func() {
			delete(s.keeping, key)
			switch {
			case err != nil:
				s.listSong(t, !on)
				s.notes = append(s.notes, noticeOf(err))
			case on:
				s.notes = append(s.notes, notice(locales.LibrarySongAdded(t.Title)))
			default:
				s.notes = append(s.notes, notice(locales.LibrarySongRemoved(t.Title)))
			}
		})
	}()
}

// listSong puts a song first among those fetched of the user's library,
// or takes it out of them. Songs still on their way are asked for again.
func (s *shell) listSong(t media.Track, on bool) {
	// What YouTube Music told of the song apart from them follows too.
	if saved, asked := s.loads[songSavedKey(t.ID)].(*loaded[bool]); asked {
		// Any answer still on its way is older than this one.
		saved.asks++
		saved.again, saved.refreshing = false, false
		saved.value, saved.err, saved.done = on, nil, true
		saved.changed()
	}
	l, ok := s.loads[youtubeSongsKey].(*loaded[[]media.Track])
	switch {
	case !ok:
	case !l.done:
		s.refetch(youtubeSongsKey)
	default:
		songs := slices.DeleteFunc(slices.Clone(l.value), func(x media.Track) bool { return x.ID == t.ID })
		if on {
			songs = slices.Insert(songs, 0, t)
		}
		l.value = songs
		l.changed()
	}
	s.loadsChanged()
}

// youtubeSongsList lists the songs of the user's library on YouTube
// Music, in Library › YouTube Music.
func (s *shell) youtubeSongsList() {
	s.sectionTitle(locales.LibrarySongsTitle())
	songs := s.youtubeSongs()
	switch {
	case songs.waiting():
		s.loading()
		return
	case songs.err != nil:
		// A list that came in part shows what came, and says how much,
		// with Try again.
		if !s.shortListLine("youtube-songs", "songs", media.SourceYouTube, songs.err, func() { s.refetch(youtubeSongsKey) }) {
			s.problem(songs.err, func() { s.forget(youtubeSongsKey) })
			return
		}
	}
	s.trackList("youtube-songs", songs.shown(), trackListOptions{art: true, album: true,
		empty: locales.LibrarySongsEmpty()})
	if songs.growing() {
		s.moreComing("youtube-songs")
	}
}
