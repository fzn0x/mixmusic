package app

// The shelves the taste profile fills on Home (#593), and hiding a song from
// suggestions. Picked for you shows on Home of its own once it has songs
// (#1283); the user adds Not played lately through Edit home › Add a shelf.
//
// Picked for you holds up to 40 songs the profile chooses from the radios
// of 3 of its songs, the related songs of the song it scores highest, and
// the newest releases of 2 followed artists, one of each source in turn,
// and the songs found through ListenBrainz (#669) while they are on.
// It is built in the background, from requests a minute long at most, and
// kept for an hour, or until the library's likes, dislikes or follows
// change. Each song says why it is there. Not played lately holds up to 40
// songs whose plays of the last 30 days are under a fifth of their plays
// before, from the play log's plays by month.

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/affinity"
	"github.com/fzn0x/mixmusic/internal/media"
)

const (
	// ShelfSongs is how many songs each of the two shelves holds, at most.
	ShelfSongs = 40
	// pickedKeep is how long Picked for you is kept.
	pickedKeep = time.Hour
	// pickedSeeds is how many songs of the profile start a radio, and
	// pickedArtists how many followed artists give their newest releases.
	pickedSeeds   = 3
	pickedArtists = 2
	// lateMin is how many plays a song needs before the last 30 days to be
	// one the user stopped playing, and lateShare the share of them its
	// plays of the last 30 days stay under.
	lateMin   = 3
	lateShare = 0.2
)

// PickReason is why a song is on Picked for you.
type PickReason int

// The reasons, in the order a song's is looked for.
const (
	// PickLike: the user liked the song.
	PickLike PickReason = iota + 1
	// PickFollow: it is by an artist the user follows.
	PickFollow
	// PickHistory: the user played it before.
	PickHistory
	// PickSong: it is of the radio of a song the user plays, named in Of,
	// by an artist the user plays.
	PickSong
	// PickArtist: it is by an artist the user plays, named in Of.
	PickArtist
	// PickNew: it is by an artist the user never played.
	PickNew
)

// Pick is a song of Picked for you, and why it is there.
type Pick struct {
	Track  media.Track
	Reason PickReason
	// Of is the artist's name of PickArtist, and the song's title of
	// PickSong.
	Of string
}

// pickedMemo is Picked for you as it was built last.
type pickedMemo struct {
	mu    sync.Mutex
	at    time.Time
	sig   string
	picks []Pick
}

// librarySig tells whether what the shelf is made of changed: the likes,
// the dislikes and the follows, by how many there are and the newest of
// each.
func (a *App) librarySig() string {
	liked, disliked, artists := a.library.Liked(), a.library.Disliked(), a.library.Artists()
	newest := func(tracks []media.Track) string {
		if len(tracks) == 0 {
			return ""
		}
		return tracks[0].ID
	}
	last := ""
	if len(artists) > 0 {
		last = artists[len(artists)-1].ID
	}
	return fmt.Sprint(len(liked), newest(liked), len(disliked), newest(disliked), len(artists), last)
}

// PickedReady reports whether the taste profile counted enough plays for
// Picked for you (affinity.MinPlays): until then Picked returns none.
func (c *Collection) PickedReady() bool { return c.a.taste != nil && c.a.taste.Ready() }

// Picked returns the songs of Picked for you, built in the background and
// kept for an hour; none until the profile counted enough plays. Songs the
// user hid since leave it at once.
func (c *Collection) Picked(ctx context.Context) ([]Pick, error) {
	a := c.a
	if !a.taste.Ready() {
		return nil, nil
	}
	sig := a.librarySig()
	m := &a.picked
	m.mu.Lock()
	fresh := m.picks != nil && m.sig == sig && time.Since(m.at) < pickedKeep
	picks := m.picks
	m.mu.Unlock()
	if !fresh {
		var err error
		if picks, err = (&Catalog{a}).picked(ctx); err != nil {
			return nil, err
		}
		m.mu.Lock()
		m.at, m.sig, m.picks = time.Now(), sig, picks
		m.mu.Unlock()
	}
	return slices.DeleteFunc(slices.Clone(picks), func(p Pick) bool { return a.taste.Hidden(p.Track) }), nil
}

// origin is where the songs of a pool came from, as a reason needs it.
type origin struct {
	// seed is the song whose radio it is, or "" for another source.
	seed string
}

// picked builds Picked for you.
func (c *Catalog) picked(ctx context.Context) ([]Pick, error) {
	a := c.a
	disliked := a.dislikedSongs()
	seeds := a.taste.Seeds(pickedSeeds, disliked)
	top, hasTop := a.taste.Top(disliked)
	followed := a.library.Artists()
	if n := len(followed); n > pickedArtists {
		// Two at a time, turning each hour.
		from := int(time.Now().Unix()/3600) % n
		rotated := append(slices.Clone(followed[from:]), followed[:from]...)
		followed = rotated[:pickedArtists]
	}

	type found struct {
		tracks []media.Track
		origin origin
		err    error
	}
	var (
		wg      sync.WaitGroup
		results = make([]found, len(seeds)+1+len(followed))
	)
	ask := func(i int, of origin, get func() ([]media.Track, error)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tracks, err := get()
			results[i] = found{c.keptOfRadio(tracks), of, err}
		}()
	}
	for i, s := range seeds {
		ask(i, origin{seed: s.Title}, func() ([]media.Track, error) { return c.Radio(ctx, s) })
	}
	i := len(seeds)
	ask(i, origin{}, func() ([]media.Track, error) {
		if !hasTop {
			return nil, nil
		}
		return c.relatedSongs(ctx, top)
	})
	for j, ar := range followed {
		ask(i+1+j, origin{}, func() ([]media.Track, error) { return c.newestSongs(ctx, ar.ID) })
	}
	wg.Wait()

	var lists [][]media.Track
	var failed error
	whence := map[string]origin{}
	for _, r := range results {
		if r.err != nil {
			failed = cmp.Or(failed, r.err)
			continue
		}
		lists = append(lists, r.tracks)
		for _, t := range r.tracks {
			if _, ok := whence[t.ID]; !ok {
				whence[t.ID] = r.origin
			}
		}
	}
	// The songs found through ListenBrainz, while it is on and Autoplay
	// plays leans to new artists, are candidates too (#669).
	have := map[string]bool{}
	for _, l := range lists {
		for _, t := range l {
			have[media.SongKey(t)] = true
		}
	}
	lists = append(lists, c.newSongs(have))
	pool := inTurn(lists...)
	if len(pool) == 0 {
		if failed != nil {
			return nil, failed
		}
		return []Pick{}, nil
	}
	follows := a.followedKeys()
	ranked := a.taste.Rank(affinity.Request{
		Pool:     pool,
		Disliked: disliked,
		Followed: follows,
		Lean:     leanOf(a.settings.Get()),
		Limit:    ShelfSongs,
	})
	picks := make([]Pick, 0, len(ranked))
	for _, t := range ranked {
		picks = append(picks, a.pickOf(t, whence[t.ID], follows))
	}
	return picks, nil
}

// pickOf says why the song t is on Picked for you.
func (a *App) pickOf(t media.Track, from origin, follows map[string]bool) Pick {
	p := Pick{Track: t}
	var artist media.Ref
	if len(t.Artists) > 0 {
		artist = t.Artists[0]
	}
	switch {
	case a.library.IsLiked(a.songID(t.ID)):
		p.Reason = PickLike
	case follows[affinity.ArtistKey(artist)]:
		p.Reason = PickFollow
	case a.taste.Played(t):
		p.Reason = PickHistory
	case !a.taste.Known(artist):
		p.Reason = PickNew
	case from.seed != "":
		p.Reason, p.Of = PickSong, from.seed
	default:
		p.Reason, p.Of = PickArtist, artist.Name
	}
	return p
}

// relatedSongs are the songs YouTube Music relates to t.
func (c *Catalog) relatedSongs(ctx context.Context, t media.Track) ([]media.Track, error) {
	shelves, err := c.Related(ctx, t)
	if err != nil {
		return nil, err
	}
	var out []media.Track
	for _, sh := range shelves {
		for _, it := range sh.Items {
			if it.Track != nil && !it.Track.IsEpisode() && !it.Track.Video {
				out = append(out, *it.Track)
			}
		}
	}
	return out, nil
}

// newestSongs are the songs of the newest release of the artist id: its
// newest album or single, as the years its service tells have them.
func (c *Catalog) newestSongs(ctx context.Context, id string) ([]media.Track, error) {
	artist, err := c.Artist(ctx, id)
	if err != nil {
		return nil, err
	}
	releases := append(slices.Clone(artist.Singles), artist.Albums...)
	if len(releases) == 0 {
		return nil, nil
	}
	slices.SortStableFunc(releases, func(x, y media.Album) int { return cmp.Compare(y.Year, x.Year) })
	album, err := c.Album(ctx, releases[0].ID)
	if err != nil {
		return nil, err
	}
	return album.Tracks[:min(len(album.Tracks), 6)], nil
}

// NotPlayedLately returns the songs whose plays of the last 30 days are
// under a fifth of their plays before, those played most before first, up
// to ShelfSongs. A song needs 3 plays before to count, so that a song
// played once long ago is not one the user stopped playing.
func (c *Collection) NotPlayedLately() []media.Track {
	a := c.a
	disliked := a.dislikedSongs()
	type late struct {
		t      media.Track
		before int
	}
	var songs []late
	for _, m := range a.library.PlaysByMonth(time.Now()) {
		if m.Before < lateMin || float64(m.Recent) >= lateShare*float64(m.Before) || disliked(m.Track) || a.taste.Hidden(m.Track) {
			continue
		}
		t := m.Track
		// The log keeps no cover: the profile's copy of the song has one.
		if kept, ok := a.taste.Song(t); ok {
			t = kept
		}
		songs = append(songs, late{t, m.Before})
	}
	slices.SortFunc(songs, func(x, y late) int {
		if c := cmp.Compare(y.before, x.before); c != 0 {
			return c
		}
		return cmp.Compare(x.t.ID, y.t.ID)
	})
	songs = songs[:min(len(songs), ShelfSongs*2)]
	tracks := make([]media.Track, 0, len(songs))
	for _, s := range songs {
		tracks = append(tracks, s.t)
	}
	tracks = a.hidden().Tracks(tracks)
	return tracks[:min(len(tracks), ShelfSongs)]
}

// HideSuggestion keeps the song t out of autoplay and the shelves of Home,
// without a dislike on YouTube Music, and tells whether it wasn't hidden
// already.
func (c *Collection) HideSuggestion(t media.Track) bool { return c.a.taste.Hide(c.a.asSong(t)) }

// ShowSuggestion takes the hiding of the song t back, as Undo does.
func (c *Collection) ShowSuggestion(t media.Track) { c.a.taste.Unhide(c.a.asSong(t)) }

// BringBackHidden lets every hidden song suggest itself again, and tells
// how many came back.
func (c *Collection) BringBackHidden() int { return c.a.taste.BringBack() }

// SuggestionHidden reports whether the song t is hidden from suggestions.
func (c *Collection) SuggestionHidden(t media.Track) bool { return c.a.taste.Hidden(c.a.asSong(t)) }

// TasteVersion counts every change to the taste profile: a play counted, a
// like, a skip, a song hidden from suggestions or shown again among them,
// a reset. What is made of it holds until it changes.
func (c *Collection) TasteVersion() uint64 {
	if c.a.taste == nil {
		return 0
	}
	return c.a.taste.Version()
}

// HiddenSuggestions is how many songs are hidden from suggestions.
func (c *Collection) HiddenSuggestions() int {
	_, _, hidden := c.a.taste.Sizes()
	return hidden
}
