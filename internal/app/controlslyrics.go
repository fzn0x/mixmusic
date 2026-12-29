package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The lyrics whose line a phone's notification and lock screen show
// (#1814). Better Lyrics, Unison and lrc.red, which most tracks' lyrics come
// from, ask apps to credit them with a link wherever their lyrics show, and
// a notification can't show one. So the lines there are of the next source
// that asks for none.

// noStandIn are the sources that have no line to show where no link can,
// which aren't asked for one: those whose lyrics always ask for a linked
// credit (lyrics.Lyrics.AsksCredit), and YouTube Music and YouTube's pages,
// whose lyrics have no times. A plugin's source tells with its lyrics.
var noStandIn = []string{settings.LyricsBetterLyrics, settings.LyricsUnison, settings.LyricsLrcRed,
	settings.LyricsYouTubeMusic, settings.LyricsYouTubePage}

// sungLookupFresh is how long a lookup answers the other tracker.
const sungLookupFresh = 30 * time.Second

// sungLookup looks lyrics up for the two trackers of the line sung now
// (openSung), which follow the same track: the second gets what the first
// did, rather than asking every source again. A source out of reach is asked
// again, and so is a music video of which the first looked without timing it.
type sungLookup struct {
	find func(ctx context.Context, track media.Track) (lyrics.Lyrics, error)
	// setup is what the lyrics are looked up for, but the track.
	setup func() string
	// changes counts the times lyrics changed.
	changes atomic.Int64
	// turn holds a value while one of them looks, and guards the rest: the
	// last lookup, of the track, changes and setup of key, which ended at at.
	turn chan struct{}
	key  string
	at   time.Time
	l    lyrics.Lyrics
	err  error
}

func newSungLookup(find func(context.Context, media.Track) (lyrics.Lyrics, error), setup func() string) *sungLookup {
	return &sungLookup{find: find, setup: setup, turn: make(chan struct{}, 1)}
}

// lyrics returns the lyrics of track, as find does.
func (s *sungLookup) lyrics(ctx context.Context, track media.Track) (lyrics.Lyrics, error) {
	select {
	case s.turn <- struct{}{}:
		defer func() { <-s.turn }()
	case <-ctx.Done():
		return lyrics.Lyrics{}, ctx.Err()
	}
	key := fmt.Sprint(track.ID, " ", s.changes.Load(), " ", s.setup())
	if s.key == key && time.Since(s.at) < sungLookupFresh {
		return s.l, s.err
	}
	l, err := s.find(ctx, track)
	if ctx.Err() == nil && ctx.Value(noTiming{}) == nil && (err == nil || lyricsNone(err) && !errors.Is(err, lyrics.ErrNotFoundYet)) {
		s.key, s.at, s.l, s.err = key, time.Now(), l, err
	}
	return l, err
}

// forget has the next lookup look again, as the lyrics of a track changed.
// It waits for none that is under way, whose answer is of before.
func (s *sungLookup) forget() { s.changes.Add(1) }

// controlsLyrics returns the lyrics whose line the system's media controls
// show: those of the lyrics panel, as find looks them up, or, on a phone,
// where these ask for a linked credit, the synced lyrics of a source that
// doesn't. Where none has any, the panel's come back, whose lines mediaLine
// leaves out, and so they do where the listener picked them, or edited them:
// the others may be of the wrong song. On a phone that saves data, it starts
// no timing of a music video, which reads the audio of its song too.
func (c *Catalog) controlsLyrics(ctx context.Context, track media.Track, find func(context.Context, media.Track) (lyrics.Lyrics, error)) (lyrics.Lyrics, error) {
	if onPhone && track.Video && c.a.keptClipsOnly() {
		ctx = withoutTiming(ctx)
	}
	l, err := find(ctx, track)
	if !onPhone || err != nil || !l.AsksCredit() || l.Instrumental || c.lyricsPicked(track) {
		return l, err
	}
	if s, ok := c.creditlessLyrics(ctx, track); ok {
		return s, nil
	}
	return l, nil
}

// lyricsPicked reports whether the lyrics of track are those the listener picked
// or edited, as pickedLyrics has it.
func (c *Catalog) lyricsPicked(track media.Track) bool {
	pick, ok := c.a.lyricsPicks.get(track.ID)
	return ok && (pick.Edited != nil || c.a.sourceOn(c.a.settings.Get().Lyrics, pick.Source) && c.lookupOf(pick.Source) != nil)
}

// creditlessLyrics returns the synced lyrics of track of the first source,
// of those that are on, in the user's order, that asks for no linked
// credit. What the lookup of the panel's lyrics asked is not asked again,
// but for a source that was out of reach.
func (c *Catalog) creditlessLyrics(ctx context.Context, track media.Track) (lyrics.Lyrics, bool) {
	set := c.a.settings.Get().Lyrics
	asked := c.askedOf(track, set)
	q := lyricsQuery(track)
	q.VideoID = c.videoID(track)
	for _, s := range c.a.sourceOrder(set) {
		if s.Off || slices.Contains(noStandIn, s.Key) || c.lookupOf(s.Key) == nil {
			continue
		}
		ans, known := asked.answer(s.Key)
		// LRCLIB's lyrics of a music video change once timed to it.
		if !known || answerState(ans) == LyricsUnreachable ||
			track.Video && s.Key == settings.LyricsLRCLIB && !c.a.lyricsStay(track.ID, ans.seen) {
			if c.a.offline() {
				continue
			}
			ans = lyricsAnswer{}
			ans.l, ans.err = c.askSource(ctx, track, q, s.Key, asked, c.a.timingSeen(ctx, track))
			if ctx.Err() != nil {
				return lyrics.Lyrics{}, false
			}
		}
		if ans.err == nil && ans.l.Synced && !ans.l.AsksCredit() {
			l := ans.l
			ensureLyricsLanguage(&l)
			return l, true
		}
	}
	return lyrics.Lyrics{}, false
}
