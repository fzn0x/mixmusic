package player

// The songs of music videos (#1836). An official music video of YouTube
// Music plays as its song, in the song's own audio, while the settings don't
// show the picture of music videos: a list as often holds the video of a song
// as the song, and the video's audio may open with a scene, or cut the song.
// The app finds the song (Songs), before the entry's turn where it can. The
// entry becomes the song then, and keeps the video (Item.Other), which it goes
// back to as the user chooses it (PlayAs), as the settings come to show the
// pictures, or as the song can't play.

import (
	"context"
	"log"
	"maps"
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
)

// Songs is what the player asks of the app of the songs of official music
// videos, when its Services have it too: without, a video plays itself.
type Songs interface {
	// KnownSong is the song that plays in place of video, nil for none, as
	// found before: known is false when only SongOf can tell.
	KnownSong(video media.Track) (song *media.Track, known bool)
	// SongOf is KnownSong that looks for the song, nil too when that fails.
	SongOf(ctx context.Context, video media.Track) *media.Track
}

// Points are the services of an app that knows where a song is in its official
// music video (#1866).
type Points interface {
	// PointIn is the time of to at which its music is where from's is at at,
	// where to is the official music video of the song from, or its song: ok is
	// false where the app doesn't know the difference yet. Where measure is
	// set, asking has it measure the difference, for the next time, without
	// waiting for it.
	PointIn(from, to media.Track, at time.Duration, measure bool) (in time.Duration, ok bool)
}

// Holds reports whether the entry is of the track id: it plays it, or plays the
// song of that music video, or the video of that song.
func (it Item) Holds(id string) bool {
	return it.Track.ID == id || it.Other != nil && it.Other.ID == id
}

// wantsSong reports whether the entry is a music video that plays as its song,
// if it has one.
func (p *Player) wantsSong(it Item) (Songs, bool) {
	songs, ok := p.svc.(Songs)
	return songs, ok && !p.videos && !it.AsVideo && it.Track.OfficialVideo()
}

// fetched is the track of the entry that its turn plays, as far as the app
// knows without asking: false while it is still to look for the song.
func (p *Player) fetched(it Item) (media.Track, bool) {
	songs, ok := p.wantsSong(it)
	if !ok {
		return it.Track, true
	}
	song, known := songs.KnownSong(it.Track)
	if p.takesSong(it, song) {
		return *song, true
	}
	return it.Track, known
}

// takesSong reports whether the entry may become song: not where the queue
// passes over it (songSkip), or the settings hide it.
func (p *Player) takesSong(it Item, song *media.Track) bool {
	return song != nil && song.ID != it.Track.ID && !p.hides(*song) && p.songSkip(it, song) == ""
}

// songSkip tells why the queue passes over the entry for the song it plays as,
// as one the user disliked: "" when it doesn't, or the user chose the entry.
func (p *Player) songSkip(it Item, song *media.Track) string {
	if song == nil || it.Chosen {
		return ""
	}
	return p.skipOf(*song)
}

// skippedSong is the song the app knows the entry plays as, where the queue
// passes over the entry for it (songSkip), else nil.
func (p *Player) skippedSong(it Item) *media.Track {
	songs, ok := p.wantsSong(it)
	if !ok {
		return nil
	}
	song, _ := songs.KnownSong(it.Track)
	if p.songSkip(it, song) == "" {
		return nil
	}
	return song
}

// swapped is the entry it playing t in place of its track, which it keeps as
// Other.
func (p *Player) swapped(it Item, t media.Track) Item {
	was := it.Track
	if was.ID == t.ID {
		return it
	}
	if it.Other == nil {
		it.ListedSong = !was.OfficialVideo()
	}
	it.Track, it.Other = t, &was
	it.Tags++
	if it.Chosen {
		it.Skip = p.keptSkip(t)
	} else {
		it.Skip = p.skipOf(t)
	}
	return it
}

// replaced makes the entry uid one of t (swapped), in the queue and in its own
// order, and returns it.
func (p *Player) replaced(uid string, t media.Track, asVideo bool) Item {
	var out Item
	put := func(q []Item) []Item {
		i := slices.IndexFunc(q, func(it Item) bool { return it.UID == uid })
		if i < 0 {
			return q
		}
		q = slices.Clone(q)
		q[i] = p.swapped(q[i], t)
		q[i].AsVideo = asVideo
		out = q[i]
		return q
	}
	p.unshuffled = put(p.unshuffled)
	p.s.Queue = put(p.s.Queue)
	p.unready(uid)
	p.emit(QueueChange)
	return out
}

// unready has the entry uid, which plays another track now, made ready again
// as it comes next: the engine may hold the audio of the one before.
func (p *Player) unready(uid string) {
	if p.prepared == uid {
		p.prepared = ""
	}
	if p.prefetched == uid {
		p.prefetched = ""
	}
	if p.ahead.uid == uid && p.ahead.url != "" {
		p.stream.Preload(p.ahead.url, audio.Cue{}) // it no longer follows
		p.ahead = aheadState{}
	}
}

// still reports whether the queue's entry plays the track it did as it was
// next, found meanwhile.
func (p *Player) still(next Item) bool {
	i := p.indexOf(next.UID)
	return i >= 0 && p.s.Queue[i].Track.ID == next.Track.ID
}

// becomes returns the entry at i, once it became the song the app knows to play
// in its place.
func (p *Player) becomes(i int) Item {
	entry := p.s.Queue[i]
	songs, ok := p.wantsSong(entry)
	if !ok {
		return entry
	}
	if song, _ := songs.KnownSong(entry.Track); p.takesSong(entry, song) {
		return p.replaced(entry.UID, *song, false)
	}
	return entry
}

// asSong runs then with the current entry, to play from start, once it became
// the song found for it, or as it is when it has none. The queue moves on from
// an entry whose song it passes over.
func (p *Player) asSong(token int, entry Item, start time.Duration, then func(entry Item, start time.Duration)) {
	songs, ok := p.wantsSong(entry)
	if !ok {
		then(entry, start)
		return
	}
	// The label of the song tells whether the queue passes over it, where the
	// player checks those.
	labels, _ := p.labels()
	checks := !entry.Chosen && p.checks(entry.Track)
	type found struct {
		song  *media.Track
		label Label
	}
	await(p, func(ctx context.Context) (found, error) {
		f := found{song: songs.SongOf(ctx, entry.Track)}
		if checks && f.song != nil {
			ctx, cancel := context.WithTimeout(ctx, labelWait)
			defer cancel()
			f.label = labels.Label(ctx, *f.song, true)
		}
		return f, nil
	}, func(f found, _ error) {
		if checks && f.song != nil {
			p.learned(*f.song, f.label)
		}
		if token != p.loadToken {
			return
		}
		// The user may have chosen its video meanwhile.
		if i := p.indexOf(entry.UID); i >= 0 {
			entry = p.s.Queue[i]
		}
		if _, ok := p.wantsSong(entry); !ok {
			then(entry, start)
			return
		}
		if p.songSkip(entry, f.song) != "" {
			p.passBy(token, p.replaced(entry.UID, *f.song, false))
			return
		}
		if p.takesSong(entry, f.song) {
			video := entry.Track
			entry = p.replaced(entry.UID, *f.song, false)
			start = p.takeOver(video, entry.Track, start, true)
			p.askedFrom = start
			p.s.Position, p.s.Duration = start, ms(entry.Track.DurationMs)
			p.emit(TrackChange)
			p.report()
		}
		then(entry, start)
	})
}

// passBy moves on from entry, the current one, which the queue passes over now
// that it is the song found for it: the way the move that reached it went, or
// forward where nothing before it plays.
func (p *Player) passBy(token int, entry Item) {
	m, at := p.moveOn(false)
	m.paused, m.leaving = !p.sleepPlaying(), true
	m.from = "" // it is told of, as the entries passed over before their turn
	p.passOver(m, entry, entry.Skip)
	if token == p.passing.movedTo && p.passing.movedBack &&
		slices.ContainsFunc(p.s.Queue[:at], func(it Item) bool { return it.Skip == "" }) {
		m.dir = -1
	}
	p.step(m, at+m.dir)
}

// songAsks are the lookups of the songs of entries ahead, by their UID, true
// while the answer is on its way: of is the entry that plays meanwhile. One that
// failed is asked again as another plays.
type songAsks struct {
	of    string
	asked map[string]bool
}

// askedSongs are the lookups asked for as the current entry plays.
func (p *Player) askedSongs() map[string]bool {
	if cur, _ := p.s.Current(); p.songs.asked == nil || p.songs.of != cur.UID {
		asked := maps.Clone(p.songs.asked)
		if asked == nil {
			asked = map[string]bool{}
		}
		maps.DeleteFunc(asked, func(_ string, comes bool) bool { return !comes })
		p.songs = songAsks{of: cur.UID, asked: asked}
	}
	return p.songs.asked
}

// songAhead looks for the song of next, a music video that plays after the
// current entry, and reports whether next isn't settled yet: it is made ready
// once it is known what of it plays.
func (p *Player) songAhead(next Item) bool {
	songs, ok := p.wantsSong(next)
	if !ok || p.indexOf(next.UID) < 0 {
		return false
	}
	if song, known := songs.KnownSong(next.Track); known {
		return p.settles(next, song) // made ready as it is now, at the next progress
	}
	if comes, asked := p.askedSongs()[next.UID]; asked {
		return comes
	}
	p.askedSongs()[next.UID] = true
	await(p, func(ctx context.Context) (*media.Track, error) { return songs.SongOf(ctx, next.Track), nil }, func(song *media.Track, _ error) {
		p.askedSongs()[next.UID] = false
		// It may have begun to play meanwhile, or changed, or gone.
		i := p.indexOf(next.UID)
		if i < 0 || i == p.s.Index || p.s.Queue[i].Track.ID != next.Track.ID {
			return
		}
		if _, ok := p.wantsSong(p.s.Queue[i]); ok {
			p.settles(p.s.Queue[i], song)
		}
	})
	return true
}

// settles has the entry it, whose turn is still to come, become song, also
// where the queue passes over it for that, and reports whether it did.
func (p *Player) settles(it Item, song *media.Track) bool {
	if p.songSkip(it, song) == "" && !p.takesSong(it, song) {
		return false
	}
	p.replaced(it.UID, *song, false)
	return true
}

// songsAhead looks for the songs of entries, those fetched ahead whose songs
// the app doesn't know, one at a time.
func (p *Player) songsAhead(entries []Item) {
	asked := p.askedSongs()
	if len(entries) > 0 && !slices.ContainsFunc(entries, func(it Item) bool { return asked[it.UID] }) {
		p.songAhead(entries[0])
	}
}

// PlayAs has the entry uid play t in place of its track: the official music
// video of its song, or the song of its video, which it keeps as Other. The
// current entry goes on in it from where it is, playing or paused as it was.
func (p *Player) PlayAs(uid string, t media.Track) {
	p.do(func() {
		// The host's player decides what a guest of its room hears.
		if i := p.indexOf(uid); i >= 0 && !p.queuesLocked() && !p.refuses(t) {
			p.choose(i)
			p.playAs(i, t, t.OfficialVideo())
		}
	})
}

// playAs is PlayAs of the entry at i.
func (p *Player) playAs(i int, t media.Track, asVideo bool) {
	was := p.s.Queue[i]
	p.replaced(was.UID, t, asVideo)
	if was.Track.ID == t.ID || i != p.s.Index {
		return
	}
	at := p.takeOver(was.Track, t, p.s.Position, true)
	if !p.holds() {
		// Held from the last run, it loads as it plays.
		p.s.Position, p.s.Duration = at, ms(t.DurationMs)
		p.emit(TrackChange)
		return
	}
	p.playAt(i, at, p.sleepPlaying())
}

// fromEnd is how close to the end of a recording one that takes over from
// another doesn't start.
const fromEnd = 5 * time.Second

// takeOver is where to goes on as it takes over from the recording from at at:
// at the same point of the music, where the app knows the difference between
// a song and its music video, else at the same second (startIn), which the app
// measures for the next time where measure is set: as to is going to play,
// not in a held queue, nor for a video that plays as its song can't, whose
// measurement would fail. A recording in its first second takes over at the
// start, so a video plays from its opening scene, and one in its opening scene
// has its song play from the start.
func (p *Player) takeOver(from, to media.Track, at time.Duration, measure bool) time.Duration {
	if at < time.Second {
		return 0
	}
	if points, ok := p.svc.(Points); ok && from.ID != to.ID {
		if in, ok := points.PointIn(from, to, at, measure); ok {
			at = max(in, 0)
		}
	}
	return startIn(to, at)
}

// startIn is at, where t takes over from another recording, or its start where t
// is shorter, and would end there.
func startIn(t media.Track, at time.Duration) time.Duration {
	if length := ms(t.DurationMs); length > 0 && at >= length-fromEnd {
		return 0
	}
	return at
}

// videoOf is the music video the entry goes back to as the settings come to
// show the pictures: nil for one that is it, one whose list held the song, and
// one whose video the settings hide.
func (p *Player) videoOf(it Item) *media.Track {
	if it.Other == nil || !it.Other.OfficialVideo() || it.ListedSong || p.hides(*it.Other) {
		return nil
	}
	return it.Other
}

// shown is the queue q as the settings now have music videos: with their
// pictures, its entries are the videos they stood for again, and without, none
// is a video chosen with its picture.
func (p *Player) shown(q []Item) []Item {
	q = slices.Clone(q)
	for i := range q {
		if v := p.videoOf(q[i]); v != nil && p.videos {
			q[i] = p.swapped(q[i], *v)
		}
		if !p.videos {
			q[i].AsVideo = false
		}
	}
	return q
}

// shownHeld is the held queue q as shown has its entries.
func (p *Player) shownHeld(q queueState) queueState {
	was := q.queue
	q.queue, q.unshuffled = p.shown(q.queue), p.shown(q.unshuffled)
	if i := q.index; i >= 0 && i < len(was) && was[i].Track.ID != q.queue[i].Track.ID {
		q.position = p.takeOver(was[i].Track, q.queue[i].Track, q.position, false)
	}
	return q
}

// videosChanged takes in the settings showing the picture of music videos, or
// no longer: the entries go back to the videos they stood for, or the current
// one goes on as the song of its video, and the others follow at their turn.
func (p *Player) videosChanged(on bool) {
	if on == p.videos {
		return
	}
	p.videos = on
	if len(p.slots) > 1 {
		p.slots = slices.Clone(p.slots)
		for i, sl := range p.slots {
			if sl.held != nil {
				q := p.shownHeld(*sl.held)
				p.slots[i].held = &q
			}
		}
		p.syncQueues()
	}
	cur, ok := p.s.Current()
	if on {
		for i, it := range p.s.Queue {
			switch v := p.videoOf(it); {
			case v == nil:
			case i == p.s.Index:
				p.playAs(i, *v, false)
			default:
				p.replaced(it.UID, *v, false)
			}
		}
		return
	}
	p.s.Queue, p.unshuffled = p.shown(p.s.Queue), p.shown(p.unshuffled)
	if !ok {
		return
	}
	cur.AsVideo = false
	songs, ok := p.wantsSong(cur)
	if !ok {
		return
	}
	if cur.Other != nil && p.takesSong(cur, cur.Other) {
		p.playAs(p.s.Index, *cur.Other, false)
		return
	}
	await(p, func(ctx context.Context) (*media.Track, error) { return songs.SongOf(ctx, cur.Track), nil }, func(song *media.Track, _ error) {
		now, ok := p.s.Current()
		if _, wants := p.wantsSong(now); ok && wants && now.UID == cur.UID && now.Track.ID == cur.Track.ID && p.takesSong(now, song) {
			p.playAs(p.s.Index, *song, false)
		}
	})
}

// backToVideo plays the music video that the entry's song stands for, as the
// song can't play for why, and reports whether it does: a song may be missing
// in a country where its video plays.
func (p *Player) backToVideo(token int, entry Item, start time.Duration, autoplay bool, why error) bool {
	if token != p.loadToken || entry.AsVideo || entry.Other == nil || !entry.Other.OfficialVideo() || p.hides(*entry.Other) {
		return false
	}
	i := p.indexOf(entry.UID)
	if i < 0 || i != p.s.Index {
		return false
	}
	p.tried(p.way(entry), why)
	log.Printf("mixmusic: %s couldn't play (%v): playing its music video %s", entry.Track.ID, why, entry.Other.ID)
	p.endWait()
	p.replaced(entry.UID, *entry.Other, true)
	p.playAt(i, p.takeOver(entry.Track, *entry.Other, start, false), autoplay)
	return true
}
