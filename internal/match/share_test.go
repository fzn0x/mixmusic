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

// TestMatchInTheDark plays Bring Me The Horizon's "in the dark" as their own
// recording, never as a much longer unrelated song sharing only filler words
// like "in" and "the" (#1907). The answers are those of YouTube Music's
// searches, signed out, on 2027-01-01.
func TestMatchInTheDark(t *testing.T) {
	inTheDark := media.Track{ID: "sp:4swVflM7KtMxzfHBWqPv9S", Source: media.SourceSpotify, Title: "in the dark",
		Artists: []media.Ref{{Name: "Bring Me The Horizon"}}, DurationMs: 271186, Album: &media.Ref{Name: "amo"}}
	song := func(id, title, artist string, ms int, explicit bool) media.Track {
		s := track(title, artist, ms, false)
		s.ID = "yt:" + id
		s.Explicit = explicit
		return s
	}
	video := func(id, title, artist string, ms int) media.Track {
		v := track(title, artist, ms, true)
		v.ID = "yt:" + id
		v.VideoType = media.VideoOfficial
		return v
	}
	ownSong := song("hjcwDW3fC58", "in the dark", "Bring Me The Horizon", 272000, false)
	explicitSong := song("hjcwDW3fC58", "in the dark", "Bring Me The Horizon", 272000, true)
	butterflies := video("Jjl2aomHrLQ", "One Day The Only Butterflies Left Will Be In Your Chest As You March Towards Your Death (L... (feat. Amy Lee)", "Bring Me The Horizon", 237000)
	officialVideo := video("Thazgd1HFus", "in the dark (Official Video)", "Bring Me The Horizon", 288000)
	videosWithout := []media.Track{
		video("_bvBC1mcyB0", "heavy metal (feat. Rahzel)", "Bring Me The Horizon", 242000),
		video("TTnG44WnfTE", "Mood (24kGoldn ft iann dior cover) in the Live Lounge", "BBCRadio1VEVO", 177000),
		butterflies,
	}

	if got, ok := Best(inTheDark, items(videosWithout...)); ok {
		t.Errorf("videos without in the dark matched %q", got.Title)
	}
	if !another(inTheDark, butterflies) {
		t.Error("Butterflies is not rejected as another song")
	}
	if s := Score(inTheDark, butterflies); s >= threshold {
		t.Errorf("Score(in the dark, Butterflies) = %.2f, want < %.2f", s, threshold)
	}
	if v := Judge(inTheDark, butterflies); v != NotFound {
		t.Errorf("Judge(in the dark, Butterflies) = %d, want NotFound", v)
	}

	// A clean track whose song is explicit still picks the explicit song over
	// unrelated clean videos.
	yt := &fakeSearch{songs: items(explicitSong), videos: items(videosWithout...)}
	if got, err := New(yt, nil).Match(context.Background(), inTheDark); err != nil || got.ID != explicitSong.ID {
		t.Errorf("clean track with explicit song: %q, %v", got.ID, err)
	}

	// A remembered wrong match is dropped and re-matched to the song.
	known := matches(t)
	if err := known.Set(map[string]media.Track{inTheDark.ID: butterflies}); err != nil {
		t.Fatal(err)
	}
	yt = &fakeSearch{
		songs:  items(ownSong, song("Stb1zlaOZO8", "Happy Song", "Bring Me The Horizon", 240000, true), song("pmPvVOH7aBw", "nihilist blues (feat. Grimes)", "Bring Me The Horizon", 326000, false)),
		videos: items(append(videosWithout, officialVideo)...),
	}
	m := New(yt, known)
	if got, ok := m.Matched(inTheDark); ok {
		t.Errorf("still matched to %q", got.Title)
	}
	if got, err := m.Match(context.Background(), inTheDark); err != nil || got.ID != ownSong.ID {
		t.Errorf("re-match = %q, %v", got.ID, err)
	}

	// Without the song among FilterSongs, falls back to the official video.
	yt = &fakeSearch{songs: items(song("Stb1zlaOZO8", "Happy Song", "Bring Me The Horizon", 240000, true)), videos: items(append(videosWithout, officialVideo)...)}
	if got, err := New(yt, nil).Match(context.Background(), inTheDark); err != nil || got.ID != officialVideo.ID {
		t.Errorf("video fallback = %q, %v", got.ID, err)
	}
}

// TestBestTitleWords rejects titles that share only English filler words or
// embed a short title inside a much longer unrelated one, while keeping
// bilingual/subtitled dash-separated segments within 5 seconds, extra or
// refined bracketed tags, unbracketed featured credits, upload labels,
// all-filler titles with bracketed tags or exact dash segments, and
// length-matched user uploads (#1907).
func TestBestTitleWords(t *testing.T) {
	for _, tc := range []struct {
		name, artist, want, cand string
		wantMs, candMs           int
		videoType                string
		same                     bool
	}{
		{"filler word only: in the", "Bring Me The Horizon", "in the dark", "in the end", 271000, 271000, "", false},
		{"filler word only: in the inside longer", "Bring Me The Horizon", "in the dark", "Dancing in the Street", 271000, 271000, "", false},
		{"filler word only: the", "Band", "The End", "The Sun", 200000, 200000, "", false},
		{"filler words dominate", "Coldplay", "A Sky Full of Stars", "A Head Full of Dreams", 268000, 268000, "", false},
		{"half of own words off in length", "Band", "Love in the Dark", "Dancing in the Dark", 200000, 230000, "", false},
		{"close-duration half overlap long title", "TWICE", "Love Line", "Love Story in the Dark", 197000, 197000, "", false},
		{"apostrophe allowance long title", "TWICE", "L'Amour", "Amour Story in the Dark", 197000, 197000, "", false},
		{"short title in long unrelated official video, apart", "Bring Me The Horizon", "One Day", "One Day The Only Butterflies Left Will Be In Your Chest As You March Towards Your Death (L... (feat. Amy Lee)", 294000, 237000, media.VideoOfficial, false},
		{"short title in long unrelated official video, same length", "Bring Me The Horizon", "One Day", "One Day The Only Butterflies Left Will Be In Your Chest As You March Towards Your Death (L... (feat. Amy Lee)", 237000, 237000, media.VideoOfficial, false},
		{"short title in longer official title", "Artist", "Stay", "Stay With Me", 200000, 200000, media.VideoOfficial, false},
		{"artist word not stripped loosely", "Bring Me The Horizon", "Stay", "Stay With Me", 200000, 200000, media.VideoOfficial, false},
		{"single video word not stripped", "Band", "Stay", "Stay Video Games", 200000, 200000, media.VideoOfficial, false},
		{"single-word artist not stripped from song", "Love", "Story", "Love Story Tonight", 200000, 200000, "", false},
		{"trailing single-word artist not stripped from video", "Love", "Fall", "Fall In Love", 200000, 260000, media.VideoOfficial, false},
		{"unbracketed feat keeps trailing slowed parenthetical", "Artist", "Track (Acoustic)", "Track ft. Guest (Slowed + Reverb)", 180000, 220000, "", false},
		{"article title in longer official title", "Artist", "The End", "The End Of The World", 200000, 200000, media.VideoOfficial, false},
		{"artist prefix matches words of unrelated song", "Bring Me The Horizon", "Bring Me To Life", "Bring Me The Horizon - Some Unrelated Song", 236000, 236000, media.VideoUser, false},
		{"stripped artist prefix single shared word", "The Killers", "Read My Mind", "The Killers - Mind", 246000, 180000, "", false},
		{"stripped artist prefix two-word unrelated", "The Killers", "Read My Mind", "The Killers - Mind Game", 246000, 180000, "", false},
		{"stripped trailing artist prefix on song", "The Killers", "Read My Mind", "Mind - The Killers", 246000, 180000, "", false},
		{"self-titled artist different song", "Bad Company", "Bad Company", "Bad Company - Feel Like Makin' Love", 290000, 290000, "", false},
		{"self-titled artist different song live", "Bad Company", "Bad Company", "Bad Company - Feel Like Makin' Love (Live)", 290000, 290000, "", false},
		{"self-titled artist song starting with Live", "Bad Company", "Bad Company", "Bad Company - Live Forever", 290000, 230000, "", false},
		{"self-titled artist song starting with From", "Bad Company", "Bad Company", "Bad Company - From Hell", 290000, 230000, "", false},
		{"different version tags rejected", "Artist", "Stay (Acoustic)", "Stay (Live at Wembley Arena)", 200000, 200000, "", false},
		{"refined tag with extra version word rejected", "Artist", "Stay (Live)", "Stay (Live Acoustic Remix Extended)", 200000, 200000, "", false},
		{"refined tag with Sessions rejected", "Artist", "Stay (Live)", "Stay (Live Sessions at Wembley)", 200000, 200000, "", false},
		{"refined tag with Mix rejected", "Artist", "Stay (Extended)", "Stay (Extended Late Club Mix)", 200000, 200000, "", false},
		{"dash segment much longer apart", "Band", "Intro", "Intro - Some Much Longer Song", 60000, 240000, "", false},
		{"dash segment part two apart", "Band", "The End", "The End - Pt. 2", 60000, 240000, "", false},
		{"all-filler dash segment apart rejected", "BTS", "ON", "ON - From Movie", 246000, 255000, "", false},
		{"fan upload unknown duration rejected", "Bring Me The Horizon", "One Day", "One Day The Only Butterflies Left Will Be In Your Chest As You March Towards Your Death", 294000, 0, media.VideoUser, false},
		{"fan upload far apart rejected", "Hans Zimmer", "Cornfield Chase", "Interstellar OST 02 Cornfield Chase by Hans Zimmer", 127000, 145000, media.VideoUser, false},
		{"official source music not treated as fan upload", "Hans Zimmer", "Cornfield Chase", "Interstellar OST 02 Cornfield Chase by Hans Zimmer", 127000, 128000, "MUSIC_VIDEO_TYPE_OFFICIAL_SOURCE_MUSIC", false},
		{"all-filler title rejects extra word", "Band", "In The", "In The Dark", 120000, 120000, "", false},
		{"all-filler title rejects extra word with brackets", "BTS", "ON", "ON Track (Live)", 246000, 246000, "", false},
		{"artist prefix on official video", "Bring Me The Horizon", "in the dark", "Bring Me The Horizon - in the dark (Official Video)", 271000, 271000, media.VideoOfficial, true},
		{"en dash artist prefix on official video", "Bring Me The Horizon", "in the dark", "Bring Me The Horizon – in the dark (Official Video)", 271000, 271000, media.VideoOfficial, true},
		{"em dash artist prefix on official video", "Bring Me The Horizon", "in the dark", "Bring Me The Horizon — in the dark (Official Video)", 271000, 271000, media.VideoOfficial, true},
		{"unbracketed ft credit on official video", "Daft Punk", "Instant Crush", "Daft Punk - Instant Crush (Official Video) ft. Julian Casablancas", 337000, 337000, media.VideoOfficial, true},
		{"artist segment feat preserves song title", "Calvin Harris", "This Is What You Came For", "Calvin Harris feat. Rihanna - This Is What You Came For (Official Video)", 222000, 222000, media.VideoOfficial, true},
		{"unbracketed official music video label", "Band", "Stay", "Band - Stay Official Music Video", 200000, 200000, media.VideoOfficial, true},
		{"quoted title with artist and M/V", "TWICE", "FANCY", `TWICE "FANCY" M/V`, 213000, 213000, media.VideoOfficial, true},
		{"quoted title with korean bracket and Official MV", "BTS", "Dynamite", "BTS (방탄소년단) 'Dynamite' Official MV", 199000, 199000, media.VideoOfficial, true},
		{"all-filler title with artist and Official MV", "BTS", "ON", "BTS - ON Official MV", 246000, 246000, media.VideoOfficial, true},
		{"all-filler title with quoted artist and Official MV", "BTS", "ON", `BTS "ON" Official MV`, 246000, 246000, media.VideoOfficial, true},
		{"all-filler title with korean bracket and Official MV", "BTS", "ON", "BTS (방탄소년단) 'ON' Official MV", 246000, 246000, media.VideoOfficial, true},
		{"all-filler title with extra word and Official MV rejected", "BTS", "ON", "BTS ON Track Official MV", 246000, 246000, media.VideoOfficial, false},
		{"hyphenated release label apart", "Band", "Stay", "Stay - 24-Bit Remaster", 200000, 210000, "", true},
		{"hyphenated release label unknown duration", "Band", "Stay", "Stay - 24-Bit Remaster", 200000, 0, "", true},
		{"title starting with Ft. identical", "Steve Earle", "Ft. Worth Blues", "Ft. Worth Blues", 240000, 240000, "", true},
		{"title starting with Ft. official video", "Steve Earle", "Ft. Worth Blues", "Steve Earle - Ft. Worth Blues (Official Video)", 240000, 240000, media.VideoOfficial, true},
		{"bracketed extra on video", "Bring Me The Horizon", "in the dark", "in the dark (Live at Wembley Arena)", 271000, 281000, media.VideoUser, true},
		{"both sides bracketed with extra tag", "Artist", "Stay (Acoustic)", "Stay (Acoustic) (From “The Movie Soundtrack”)", 200000, 200000, "", true},
		{"refined live tag", "Artist", "Stay (Live)", "Stay (Live at Wembley Arena)", 200000, 200000, "", true},
		{"refined live tag reversed", "Artist", "Stay (Live at Wembley Arena)", "Stay (Live)", 200000, 200000, "", true},
		{"refined live tag with bonus tag", "Artist", "Stay (Live)", "Stay (Live at Wembley Arena) (Bonus Track)", 200000, 200000, "", true},
		{"self-titled artist live suffix", "Bad Company", "Bad Company", "Bad Company - Live", 290000, 290000, "", true},
		{"self-titled artist live at venue suffix", "Bad Company", "Bad Company", "Bad Company - Live at Wembley Arena", 290000, 290000, "", true},
		{"self-titled artist live suffix en dash", "Bad Company", "Bad Company", "Bad Company – Live", 290000, 290000, "", true},
		{"self-titled artist self-titled segment", "Bad Company", "Bad Company", "Bad Company - Bad Company", 290000, 290000, "", true},
		{"all-filler title with live tag", "BTS", "ON", "ON (Live)", 246000, 246000, "", true},
		{"all-filler title with soundtrack tag", "BTS", "ON", "ON (From “Movie”)", 246000, 246000, "", true},
		{"all-filler title with exact dash segment", "BTS", "ON", "ON - From Movie", 246000, 246000, "", true},
		{"all-filler title with exact en dash segment", "BTS", "ON", "ON – From Movie", 246000, 246000, "", true},
		{"two-word all-filler title with live tag", "Band", "In The", "In The (Live)", 120000, 120000, "", true},
		{"bilingual segment Chinese", "Fei Yu-ching", "一翦梅", "一翦梅 - Yi Jian Mei (xue hua piao piao bei feng xiao xiao)", 235000, 235000, "", true},
		{"bilingual segment Chinese en dash", "Fei Yu-ching", "一翦梅", "一翦梅 – Yi Jian Mei", 235000, 235000, "", true},
		{"bilingual segment Japanese", "Yuko Ando", "衝撃", "衝撃 - Shogeki", 182000, 182000, "", true},
		{"bilingual segment romanized", "Yuko Ando", "Shogeki", "衝撃 - Shogeki", 182000, 182000, "", true},
		{"bilingual segment katakana", "Sou", "ミスターフィクサー", "ミスターフィクサー - Mr. Fixer", 220000, 220000, "", true},
		{"bilingual segment long Japanese", "Miku Sawai", "卒業メモリーズ〜サヨナラ、あなた。〜", "卒業メモリーズ〜サヨナラ、あなた。〜 - Sotsugyou Memories Sayonara Anata", 356000, 356000, "", true},
		{"subtitle in parentheses", "SIENNA SPIRO", "The End Of The World", "The End Of The World (From “Avengers: Doomsday”)", 171000, 171000, "", true},
		{"subtitle after dash", "SIENNA SPIRO", "The End Of The World", "The End Of The World - From “Avengers: Doomsday”", 171000, 171000, "", true},
		{"fan upload with translation", "EsDeeKid", "4 Raws", "EsDeeKid - 4 Raws (Türkçe Çeviri)", 147000, 147000, media.VideoUser, true},
		{"fan upload with OST prefix", "Hans Zimmer", "Cornfield Chase", "Interstellar OST 02 Cornfield Chase by Hans Zimmer", 127000, 128000, media.VideoUser, true},
		{"all-filler title matches itself", "Band", "In The", "In The", 120000, 120000, "", true},
	} {
		want := media.Track{ID: "sp:" + tc.name, Source: media.SourceSpotify, Title: tc.want, Artists: []media.Ref{{Name: tc.artist}}, DurationMs: tc.wantMs}
		cand := track(tc.cand, tc.artist, tc.candMs, tc.videoType != "")
		cand.VideoType = tc.videoType
		if tc.same {
			if anotherSong(want, cand) {
				t.Errorf("%s: rejected by anotherSong (score %.2f)", tc.name, Score(want, cand))
			}
			if best, ok := Best(want, items(cand)); !ok || best.ID != cand.ID {
				t.Errorf("%s: Best = %q, %v (score %.2f)", tc.name, best.Title, ok, Score(want, cand))
			}
		} else {
			if !anotherSong(want, cand) {
				t.Errorf("%s: not rejected by anotherSong (score %.2f)", tc.name, Score(want, cand))
			}
			if best, ok := Best(want, items(cand)); ok {
				t.Errorf("%s: Best accepted %q (score %.2f)", tc.name, best.Title, Score(want, cand))
			}
		}
	}
	// A cached unrelated video whose artist prefix hid the mismatch is dropped
	// and searched again.
	bringMe := media.Track{ID: "sp:bring-me", Source: media.SourceSpotify, Title: "Bring Me To Life",
		Artists: []media.Ref{{Name: "Bring Me The Horizon"}}, DurationMs: 236000}
	wrongCached := track("Bring Me The Horizon - Some Unrelated Song", "Bring Me The Horizon", 236000, true)
	wrongCached.VideoType = media.VideoUser
	rightSong := track("Bring Me To Life", "Bring Me The Horizon", 236000, false)
	known := matches(t)
	if err := known.Set(map[string]media.Track{bringMe.ID: wrongCached}); err != nil {
		t.Fatal(err)
	}
	m := New(&fakeSearch{songs: items(rightSong)}, known)
	if got, ok := m.Matched(bringMe); ok {
		t.Errorf("still matched cached mismatch %q", got.Title)
	}
	if got, err := m.Match(context.Background(), bringMe); err != nil || got.ID != rightSong.ID {
		t.Errorf("re-match = %q, %v", got.Title, err)
	}
	// Unbracketed featured credits stop before version tags and keep dash
	// segments intact across hyphens, en dashes, and em dashes.
	if got := CleanTitle("Song ft. Guest (Live)"); got != "Song (Live)" {
		t.Errorf("CleanTitle(Song ft. Guest (Live)) = %q, want %q", got, "Song (Live)")
	}
	if got := CleanTitle("Track ft. Guest (Slowed + Reverb)"); got != "Track (Slowed + Reverb)" {
		t.Errorf("CleanTitle(Track ft. Guest (Slowed + Reverb)) = %q, want %q", got, "Track (Slowed + Reverb)")
	}
	if tagRefines("(Live)", "(Live Sessions)") {
		t.Error("tagRefines collapsed (Live Sessions) into (Live)")
	}
	if tagRefines("(Extended)", "(Extended Club Mix)") {
		t.Error("tagRefines collapsed (Extended Club Mix) into (Extended)")
	}
	if got := CleanTitle("Stay - 24-Bit Remaster"); got != "Stay" {
		t.Errorf("CleanTitle(Stay - 24-Bit Remaster) = %q, want %q", got, "Stay")
	}
	if got := CleanTitle("Song - Lo-Fi Version"); got != "Song" {
		t.Errorf("CleanTitle(Song - Lo-Fi Version) = %q, want %q", got, "Song")
	}
	if got := CleanTitle("Daft Punk – One More Time – 24-Bit Remaster"); got != "Daft Punk – One More Time" {
		t.Errorf("CleanTitle(en dash 24-Bit Remaster) = %q, want %q", got, "Daft Punk – One More Time")
	}
	if got := CleanTitle("Ft. Worth Blues"); got != "Ft. Worth Blues" {
		t.Errorf("CleanTitle(Ft. Worth Blues) = %q, want %q", got, "Ft. Worth Blues")
	}
	if got := CleanTitle("Steve Earle - Ft. Worth Blues"); got != "Steve Earle - Ft. Worth Blues" {
		t.Errorf("CleanTitle(Steve Earle - Ft. Worth Blues) = %q, want %q", got, "Steve Earle - Ft. Worth Blues")
	}
	if got := CleanTitle("   ft. Guest"); got != "   ft. Guest" {
		t.Errorf("CleanTitle(   ft. Guest) = %q, want %q", got, "   ft. Guest")
	}
	if got := CleanTitle("Daft Punk – One More Time – Radio Edit"); got != "Daft Punk – One More Time" {
		t.Errorf("CleanTitle(en dash remaster) = %q, want %q", got, "Daft Punk – One More Time")
	}
	if got := VersionTitle("Bring Me The Horizon – in the dark – 2011 Remaster"); got != "Bring Me The Horizon – in the dark" {
		t.Errorf("VersionTitle(en dash remaster) = %q, want %q", got, "Bring Me The Horizon – in the dark")
	}
	// An apostrophe-split match still rejects when only filler words overlap.
	want := media.Track{ID: "sp:dont-in", Source: media.SourceSpotify, Title: "L'in", Artists: []media.Ref{{Name: "Band"}}, DurationMs: 180000}
	if best, ok := Best(want, items(track("in other", "Band", 180000, false))); ok {
		t.Errorf("apostrophe filler overlap accepted %q", best.Title)
	}
	// Non-filler titles still keep filler differences in Score.
	if s := Score(track("in the dark", "Band", 180000, false), track("dark sky", "Band", 180000, false)); s >= 1.0 {
		t.Errorf("Score ignored filler mismatch in full-word comparison: %.2f", s)
	}
}
