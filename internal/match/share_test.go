package match

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// searchFunc is a Searcher of a function.
type searchFunc func(ctx context.Context, filter youtube.Filter) ([]media.Item, error)

func (f searchFunc) Search(ctx context.Context, _ string, filter youtube.Filter) ([]media.Item, error) {
	return f(ctx, filter)
}

// seen is a context that tells, by closing asked, that Done was asked for:
// in Match, by one that waits on another's search.
type seen struct {
	context.Context
	once  sync.Once
	asked chan struct{}
}

func newSeen() *seen { return &seen{Context: context.Background(), asked: make(chan struct{})} }

func (s *seen) Done() <-chan struct{} {
	s.once.Do(func() { close(s.asked) })
	return s.Context.Done()
}

// matches is a store of the matches remembered, in a folder of the test's.
func matches(t *testing.T) *store.File[map[string]media.Track] {
	t.Helper()
	known, err := store.Open(filepath.Join(t.TempDir(), "matches.json"), map[string]media.Track{})
	if err != nil {
		t.Fatal(err)
	}
	return known
}

// TestMatchOutlivesAnother has a play wait on the search a fetch ahead
// began, which stops as the track is no longer ahead: the play searches on
// by itself, and isn't told that YouTube Music has no such song (#1576).
func TestMatchOutlivesAnother(t *testing.T) {
	song := track("One More Time", "Daft Punk", 320000, false)
	began := make(chan struct{}, 4)
	first := true
	m := New(searchFunc(func(ctx context.Context, _ youtube.Filter) ([]media.Item, error) {
		// One search runs at a time, so first needs no lock.
		held := first
		first = false
		began <- struct{}{}
		if held {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return items(song), nil
	}), matches(t))

	ahead, stop := context.WithCancel(context.Background())
	defer stop()
	aheadErr := make(chan error, 1)
	go func() {
		_, err := m.Match(ahead, oneMoreTime)
		aheadErr <- err
	}()
	<-began

	type answer struct {
		track media.Track
		err   error
	}
	played := make(chan answer, 1)
	play := newSeen()
	go func() {
		got, err := m.Match(play, oneMoreTime)
		played <- answer{got, err}
	}()
	<-play.asked
	stop()
	if err := <-aheadErr; !errors.Is(err, context.Canceled) {
		t.Errorf("the fetch ahead: %v", err)
	}
	select {
	case got := <-played:
		if got.err != nil || got.track.ID != song.ID {
			t.Errorf("the play: %q, %v", got.track.ID, got.err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the play got no answer")
	}
}

// TestMatchSharesTheAnswer gives those who wait on a search its own answer,
// the song or its error, also with nothing remembered.
func TestMatchSharesTheAnswer(t *testing.T) {
	song := track("One More Time", "Daft Punk", 320000, false)
	down := errors.New("the network is down")
	for _, tc := range []struct {
		name string
		err  error
	}{{"found", nil}, {"failed", down}} {
		t.Run(tc.name, func(t *testing.T) {
			began, answer := make(chan struct{}, 4), make(chan struct{})
			m := New(searchFunc(func(context.Context, youtube.Filter) ([]media.Item, error) {
				began <- struct{}{}
				<-answer
				return items(song), tc.err
			}), nil)
			errs := make(chan error, 2)
			ask := func(ctx context.Context) {
				got, err := m.Match(ctx, oneMoreTime)
				if err == nil && got.ID != song.ID {
					err = errors.New("matched " + got.ID)
				}
				errs <- err
			}
			go ask(context.Background())
			<-began
			second := newSeen()
			go ask(second)
			<-second.asked
			close(answer)
			for range 2 {
				if err := <-errs; !errors.Is(err, tc.err) {
					t.Errorf("err = %v, want %v", err, tc.err)
				}
			}
		})
	}
}

// TestMatchCutShort has a play wait on a search that stops, no longer
// wanted, once it found the explicit song and looks for a clean video: the
// play gets the clean one, not what the other left off with (#1576).
func TestMatchCutShort(t *testing.T) {
	song := marked(track("One More Time", "Daft Punk", 320000, false), true)
	video := marked(track("Daft Punk - One More Time (Official Video)", "Daft Punk", 324000, true), false)
	began := make(chan struct{}, 4)
	first := true
	m := New(searchFunc(func(ctx context.Context, filter youtube.Filter) ([]media.Item, error) {
		if filter == youtube.FilterSongs {
			return items(song), nil
		}
		held := first
		first = false
		began <- struct{}{}
		if held {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return items(video), nil
	}), matches(t))
	ahead, stop := context.WithCancel(context.Background())
	defer stop()
	aheadErr, played := make(chan error, 1), make(chan string, 1)
	go func() {
		_, err := m.Match(ahead, oneMoreTime)
		aheadErr <- err
	}()
	<-began
	play := newSeen()
	go func() {
		got, err := m.Match(play, oneMoreTime)
		if err != nil {
			got.ID = err.Error()
		}
		played <- got.ID
	}()
	<-play.asked
	stop()
	if err := <-aheadErr; !errors.Is(err, context.Canceled) {
		t.Errorf("the fetch ahead: %v", err)
	}
	if got := <-played; got != video.ID {
		t.Errorf("the play got %q, want %q", got, video.ID)
	}
}

// TestMatchSearchFailed tells a search that failed from one that found
// nothing: with the songs unasked, the videos' answer stands until MixMusic
// closes, and isn't kept, and none there isn't no match.
func TestMatchSearchFailed(t *testing.T) {
	down := errors.New("the network is down")
	video := track("Daft Punk - One More Time (Official Video)", "Daft Punk", 324000, true)
	song := track("One More Time", "Daft Punk", 320000, false)
	other := track("Something Else", "Nobody", 100000, false)

	songsFail := true
	known := matches(t)
	yt := searchFunc(func(_ context.Context, filter youtube.Filter) ([]media.Item, error) {
		switch {
		case filter == youtube.FilterVideos:
			return items(video), nil
		case songsFail:
			return nil, down
		}
		return items(song), nil
	})
	m := New(yt, known)
	before := m.Version()
	if got, err := m.Match(context.Background(), oneMoreTime); err != nil || got.ID != video.ID {
		t.Errorf("with the songs unasked: %q, %v", got.ID, err)
	}
	if m.Version() == before {
		t.Error("the version stays as a match comes")
	}
	songsFail = false
	// The track keeps its recording as it plays.
	if got, ok := m.Matched(oneMoreTime); !ok || got.ID != video.ID {
		t.Errorf("matched = %q, %v", got.ID, ok)
	}
	if got, err := m.Match(context.Background(), oneMoreTime); err != nil || got.ID != video.ID {
		t.Errorf("asked again: %q, %v", got.ID, err)
	}
	// MixMusic opened again, or told it is wrong, looks again.
	if got, err := New(yt, known).Match(context.Background(), oneMoreTime); err != nil || got.ID != song.ID {
		t.Errorf("opened again: %q, %v", got.ID, err)
	}
	if err := m.Forget(oneMoreTime.ID); err != nil {
		t.Fatal(err)
	}
	if got, ok := m.Matched(oneMoreTime); ok {
		t.Errorf("forgotten, still matched to %q", got.ID)
	}
	if got, err := m.Match(context.Background(), oneMoreTime); err != nil || got.ID != song.ID {
		t.Errorf("once they answer: %q, %v", got.ID, err)
	}

	for _, failing := range []youtube.Filter{youtube.FilterSongs, youtube.FilterVideos} {
		m := New(searchFunc(func(_ context.Context, filter youtube.Filter) ([]media.Item, error) {
			if filter == failing {
				return nil, down
			}
			return items(other), nil
		}), nil)
		if _, err := m.Match(context.Background(), oneMoreTime); !errors.Is(err, down) || errors.Is(err, ErrNoMatch) {
			t.Errorf("filter %v failing: err = %v", failing, err)
		}
	}
}

// loveLine is a song whose title shares a word of two with others of its
// artist's (#1576).
var loveLine = media.Track{ID: "sp:love", Source: media.SourceSpotify, Title: "Love Line", Artists: []media.Ref{{Name: "TWICE"}}, DurationMs: 197000}

// TestBestAnotherSong passes over a song of the artist's that shares half
// of the title's words and none of its length, unless its length says it is
// the same.
func TestBestAnotherSong(t *testing.T) {
	blind := track("Blind in Love", "TWICE", 164000, false)
	if got, ok := Best(loveLine, items(blind)); ok {
		t.Errorf("matched %q", got.Title)
	}
	right := track("LOVE LINE", "TWICE", 197000, false)
	if got, ok := Best(loveLine, items(blind, right)); !ok || got.ID != right.ID {
		t.Errorf("beside the song: %q, %v", got.Title, ok)
	}
	// An apostrophe makes no word of its own, nor a hyphen another song.
	for _, tc := range []struct {
		title, found string
		same         bool
	}{
		{"Don't Stop", "Dont Stop", true},
		{"Don’t Stop", "Don't Stop", true},
		{"Goodbye Love", "Good-bye Love", true},
		{"Don't Give Up", "Don't Cry", false},
	} {
		want := loveLine
		want.Title = tc.title
		if got, ok := Best(want, items(track(tc.found, "TWICE", 204000, false))); ok != tc.same {
			t.Errorf("%q for %q: %q, %v", tc.found, tc.title, got.Title, ok)
		}
	}
	// The same recording under a title half translated.
	half := track("Love 線", "TWICE", 197500, false)
	if got, ok := Best(loveLine, items(half)); !ok || got.ID != half.ID {
		t.Errorf("of the same length: %q, %v", got.Title, ok)
	}
}

// TestMatchDropsAnotherSong looks again for a track that another song was
// remembered for, before Best passed it over.
func TestMatchDropsAnotherSong(t *testing.T) {
	known := matches(t)
	if err := known.Set(map[string]media.Track{loveLine.ID: track("Blind in Love", "TWICE", 164000, false)}); err != nil {
		t.Fatal(err)
	}
	right := track("LOVE LINE", "TWICE", 197000, false)
	m := New(&fakeSearch{songs: items(right)}, known)
	if got, ok := m.Matched(loveLine); ok {
		t.Errorf("still matched to %q", got.Title)
	}
	if got, err := m.Match(context.Background(), loveLine); err != nil || got.ID != right.ID {
		t.Errorf("match = %q, %v", got.Title, err)
	}
	if got, ok := m.Matched(loveLine); !ok || got.ID != right.ID {
		t.Errorf("matched = %q, %v", got.Title, ok)
	}
}

// TestBestApostrophes passes over a song of the same length whose title
// shares but the pieces an apostrophe leaves, the "t" of "Don't" and
// "Can't", and one word more, and which names the artist (#1751).
func TestBestApostrophes(t *testing.T) {
	want := media.Track{ID: "sp:give", Source: media.SourceSpotify, Title: "Don't Give Up", Artists: []media.Ref{{Name: "TWICE"}}, DurationMs: 168000}
	wrong := track("Can't Give Your Heart Away Twice", "Union Suit Rally", 168000, false)
	if got, ok := Best(want, items(wrong)); ok {
		t.Errorf("matched %q", got.Title)
	}
	right := track("Don’t Give Up", "TWICE", 179000, false)
	if got, ok := Best(want, items(wrong, right)); !ok || got.ID != right.ID {
		t.Errorf("beside the song: %q, %v", got.Title, ok)
	}
	// Without an apostrophe too, a title that has the artist's name is by
	// another.
	want.Title = "Say Something"
	if got, ok := Best(want, items(track("Say It Twice", "Some Band", 168000, false))); ok {
		t.Errorf("matched %q", got.Title)
	}
	// The artist's own, of the same length, without its article.
	want.Title = "L'Italiano"
	if got, ok := Best(want, items(track("Italiano", "TWICE", 168000, false))); !ok {
		t.Errorf("Italiano for L'Italiano: %q, %v", got.Title, ok)
	}
	// The same words, whatever their apostrophes are written with.
	for title, found := range map[string]string{"L'amour": "L' amour", "Rock 'n' Roll": "Rock ’n’ Roll", "Can't Stop": "Can`t Stop"} {
		want.Title = title
		if got, ok := Best(want, items(track(found, "TWICE", 180000, false))); !ok {
			t.Errorf("%q for %q: %q, %v", found, title, got.Title, ok)
		}
	}
}

// TestBestCover passes over a song none of the track's artists sings, whose
// title or length isn't the track's either, and keeps one whose artist may
// be the same under another name (#1751).
func TestBestCover(t *testing.T) {
	const title = "多想留在你身边"
	stay := func(artist string) media.Track {
		return media.Track{ID: "sp:stay", Source: media.SourceSpotify, Title: title, Artists: []media.Ref{{Name: artist}}, DurationMs: 214000}
	}
	for _, tc := range []struct {
		name, artist, title, by string
		ms                      int
		video, same             bool
	}{
		{"a cover of the same length", "刘增瞳", title + " (R&B)", "孟浩严", 214000, false, false},
		{"a cover of another length", "刘增瞳", title, "季彦霖", 208000, false, false},
		{"by an artist of the same family name", "刘增瞳", title, "刘欢", 208000, false, false},
		{"in traditional characters", "刘增瞳", title, "劉增瞳", 208000, false, true},
		{"a name no character of which is the same", "张杰", title, "張傑", 208000, false, true},
		{"in Latin letters", "刘增瞳", title, "Liu Zengtong", 208000, false, true},
		{"in Latin letters and Chinese", "Gloria Tang", title, "G.E.M. 鄧紫棋", 208000, false, true},
		{"a cover on the same backing track", "刘增瞳", title, "孟浩严", 214000, false, false},
		{"a cover by a DJ", "刘增瞳", title + " (R&B)", "DJ阿卓", 214000, false, false},
		{"various artists", "刘增瞳", title, "群星", 213000, false, true},
		{"a Japanese name", "浜崎あゆみ", title, "濱崎あゆみ", 208000, false, true},
		{"spaced otherwise", "NewJeans", title, "New Jeans", 211000, false, true},
		{"with other marks", "AC/DC", title, "ACDC", 211000, false, true},
		{"in Cyrillic letters, with other marks", "Би-2", title, "Би2", 211000, false, true},
		{"in Hangul, spaced otherwise", "버스커 버스커", title + " (Live)", "버스커버스커", 211000, false, true},
		{"another article", "The Weeknd", title, "The Karaoke Channel", 274000, false, false},
		{"one of its names", "Prince & The Revolution", title, "Prince", 208000, false, true},
		{"credited with another", "Bob Marley", title, "Bob Marley & The Wailers", 208000, false, true},
		{"its names joined otherwise", "Florence + The Machine", title, "Florence and the Machine", 208000, false, true},
		{"a word less of three", "Leslie Odom Jr.", title, "Leslie Odom", 208000, false, true},
		{"a name that adds a word to it", "Future", title, "Future Orchestra", 195000, false, false},
		{"a name that adds a word, of the same title and length", "Future", title, "Future Orchestra", 214000, false, true},
		{"a name that adds a family name", "Drake", title, "Drake Bell", 208000, false, false},
		{"credited with another by x", "Future", title, "Future x Metro Boomin", 208000, false, true},
		{"credited with another by with", "Ella Fitzgerald", title, "Ella Fitzgerald with Chick Webb", 208000, false, true},
		{"credited with another by vs.", "Armin van Buuren", title, "Armin van Buuren vs. Vini Vici", 208000, false, true},
		{"a name of its own with a comma, credited with another", "Tyler, The Creator", title, "Tyler, The Creator & Kali Uchis", 208000, false, true},
		{"two orchestras", "Glenn Miller & His Orchestra", title, "Duke Ellington & His Orchestra", 208000, false, false},
		{"two orchestras, joined otherwise", "Artie Shaw and His Orchestra", title, "Xavier Cugat & His Orchestra", 208000, false, false},
		{"two duos with one name", "Bruno & Marrone", title, "Bruno & Barretto", 208000, false, false},
		{"two duos sharing a name", "Sam & Dave", title, "Dave & Ansel Collins", 208000, false, false},
		{"two of the same suffix", "Harry Connick, Jr.", title, "Hank Williams, Jr.", 208000, false, false},
		{"a family name", "John Williams", title, "Robbie Williams", 208000, false, false},
		{"credited otherwise, the same title and length", "Hamilton Cast", title, "Leslie Odom Jr.", 214000, false, true},
		{"a video, of whoever uploaded it", "刘增瞳", title + " 歌词", "爱音乐", 213000, true, false},
	} {
		found := track(tc.title, tc.by, tc.ms, tc.video)
		if got := !anotherArtist(stay(tc.artist), found); got != (tc.same || tc.video) {
			t.Errorf("%s: the artist's = %v", tc.name, got)
		}
	}

	// An official video is its artist's, or whose its title names.
	official := track(title, "孟浩严", 214000, true)
	official.VideoType = media.VideoOfficial
	if !anotherArtist(stay("刘增瞳"), official) {
		t.Error("the official video of the cover is taken for the singer's")
	}
	official.Title = "刘增瞳 - " + title
	if anotherArtist(stay("刘增瞳"), official) {
		t.Error("an official video that names the singer is taken for another's")
	}

	// The cover first among the songs, the singer's own among the videos.
	cover := track(title+" (R&B)", "孟浩严", 214000, false)
	own := track("刘增瞳 - "+title+" - 歌词版", "爱音乐", 213000, true)
	yt := &fakeSearch{songs: items(cover), videos: items(own)}
	known := matches(t)
	if err := known.Set(map[string]media.Track{"sp:stay": cover}); err != nil {
		t.Fatal(err)
	}
	m := New(yt, known)
	if got, ok := m.Matched(stay("刘增瞳")); ok {
		t.Errorf("still matched to %q by %s", got.Title, got.ArtistNames())
	}
	if got, err := m.Match(context.Background(), stay("刘增瞳")); err != nil || got.ID != own.ID {
		t.Errorf("match = %q, %v", got.Title, err)
	}
	if got, ok := m.Matched(stay("刘增瞳")); !ok || got.ID != own.ID {
		t.Errorf("matched = %q, %v", got.Title, ok)
	}
}

// TestMatchFutureSolo plays Future's "Solo" as Future's, not as "Solo" by
// Future Orchestra, a name that adds a word to his, 71 seconds shorter
// (#1876). The answers are those of YouTube Music's searches, signed out, on
// 2026-12-31: among the songs, Future's first; among the videos, his official
// audio. A match by Future Orchestra remembered from before is looked up
// again, and one found among songs without Future's goes to the videos.
func TestMatchFutureSolo(t *testing.T) {
	solo := media.Track{ID: "sp:4lH6nENd1y81jp7Yt9lTBX", Source: media.SourceSpotify, Title: "Solo",
		Artists: []media.Ref{{Name: "Future"}}, DurationMs: 265996, Explicit: true, Album: &media.Ref{Name: "HNDRXX"}}
	song := func(title, artist string, ms int, explicit bool) media.Track {
		s := track(title, artist, ms, false)
		s.ID += " · " + artist
		s.Explicit = explicit
		return s
	}
	own := song("Solo", "Future", 266000, true)
	orchestra := song("Solo", "Future Orchestra", 195000, false)
	songs := []media.Track{
		own,
		song("Young Metro", "Future, Metro Boomin", 206000, true),
		song("Drum Solo - Future's Present", "Alex Reis", 194000, false),
		song("Future", "趙泳鑫", 252000, false),
		orchestra,
	}
	audio := track("Solo (Official Audio)", "Future", 268000, true)
	audio.VideoType = media.VideoOfficial
	videos := []media.Track{audio, track("Solo", "Frank Ocean", 258000, true), track("Future - Solo (Slowed + Reverb)", "Andrew DiPaolo", 290000, true)}

	if got, ok := Best(solo, items(songs...)); !ok || got.ID != own.ID {
		t.Errorf("among the songs: %q by %s, %v", got.Title, got.ArtistNames(), ok)
	}
	if !another(solo, orchestra) {
		t.Error("Future Orchestra's Solo is taken for Future's")
	}
	// An official video is its artist's, by name, or whose its title names.
	video := track("Solo", "Future Orchestra", 195000, true)
	video.VideoType = media.VideoOfficial
	if !another(solo, video) {
		t.Error("Future Orchestra's official video is taken for Future's")
	}
	if video.Title = "Future - Solo"; another(solo, video) {
		t.Error("an official video that names Future is taken for another's")
	}

	yt := &fakeSearch{songs: items(songs[1:]...), videos: items(videos...)}
	known := matches(t)
	if err := known.Set(map[string]media.Track{solo.ID: orchestra}); err != nil {
		t.Fatal(err)
	}
	m := New(yt, known)
	if got, ok := m.Matched(solo); ok {
		t.Errorf("still matched to %q by %s", got.Title, got.ArtistNames())
	}
	if got, err := m.Match(context.Background(), solo); err != nil || got.ID != audio.ID {
		t.Errorf("match = %q by %s, %v", got.Title, got.ArtistNames(), err)
	}
}
