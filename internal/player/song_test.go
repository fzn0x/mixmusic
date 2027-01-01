package player

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// songServices are the services of an app that knows the songs of music videos:
// "v1" plays as "s1", and so on, unless none has it.
type songServices struct {
	*fakeServices
	mu sync.Mutex
	// found are the videos whose song the app knows, asked those it was asked
	// to look for, and none those without a song.
	found, none map[string]bool
	asked       []string
	// hold, when set, holds the answers until it closes.
	hold chan struct{}
	// locked is set while the player follows a room's host.
	locked bool
	// shift is where the song of the video "v…" starts in it, where known: at
	// its own speed. measures are the takeovers the app was asked to measure.
	shift    map[string]time.Duration
	measures []string
}

// measured are the takeovers, "from>to", the app was asked to measure.
func (s *songServices) measured() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.measures)
}

func (s *songServices) PointIn(from, to media.Track, at time.Duration, measure bool) (time.Duration, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if measure {
		s.measures = append(s.measures, from.ID+">"+to.ID)
	}
	if shift, ok := s.shift[to.ID]; ok && to.OfficialVideo() {
		return shift + at, true
	}
	if shift, ok := s.shift[from.ID]; ok && from.OfficialVideo() {
		return at - shift, true
	}
	return at, false
}

func (s *songServices) QueuesLocked() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.locked
}

// songOf is the song of the video of ID "yt:v…".
func songOf(id string) media.Track { return track("s" + strings.TrimPrefix(id, "yt:v")) }

func (s *songServices) KnownSong(video media.Track) (*media.Track, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.found[video.ID] {
		return nil, false
	}
	if s.none[video.ID] {
		return nil, true
	}
	song := songOf(video.ID)
	return &song, true
}

func (s *songServices) SongOf(ctx context.Context, video media.Track) *media.Track {
	s.mu.Lock()
	s.asked = append(s.asked, strings.TrimPrefix(video.ID, "yt:"))
	hold := s.hold
	s.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return nil
		}
	}
	s.knows(video.ID)
	song, _ := s.KnownSong(video)
	return song
}

func (s *songServices) knows(ids ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		s.found["yt:"+strings.TrimPrefix(id, "yt:")] = true
	}
}

func (s *songServices) askedFor() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.asked)
}

func songHarness(t *testing.T, saved Saved, setup ...func(*songServices)) (*harness, *songServices) {
	t.Helper()
	var svc *songServices
	h := newHarnessWith(t, saved, func(f *fakeServices) Services {
		svc = &songServices{fakeServices: f, found: map[string]bool{}, none: map[string]bool{}}
		for _, fn := range setup {
			fn(svc)
		}
		return svc
	})
	return h, svc
}

// showVideos turns the picture of music videos on or off, as the settings do.
func (h *harness) showVideos(on bool) {
	h.svc.with(func(f *fakeServices) { f.settings.MusicVideos = on })
	h.p.SettingsChanged(h.svc.Settings())
	h.on(func(*Player) {})
}

func otherIs(it Item, id string) bool { return it.Other != nil && it.Other.ID == "yt:"+id }

// TestVideoPlaysAsItsSong plays the song of an official music video, looked for
// at its turn, without loading the video, and keeps the video.
func TestVideoPlaysAsItsSong(t *testing.T) {
	h, svc := songHarness(t, Saved{})
	h.p.PlayTracks(videoTracks("v1", "b"), 0)
	h.wait("s1 playing", playing("s1"))
	if got := h.loads(); !slices.Equal(got, []string{"s1"}) {
		t.Errorf("the engine loaded %v", got)
	}
	if got := svc.askedFor(); !slices.Equal(got, []string{"v1"}) {
		t.Errorf("the app looked for the songs of %v", got)
	}
	cur, _ := h.p.State().Current()
	if !otherIs(cur, "v1") || cur.AsVideo || !cur.Holds("yt:v1") || !cur.Holds("yt:s1") || cur.Holds("yt:b") {
		t.Errorf("the entry is %+v", cur)
	}
	// A list's row of the video finds its entry.
	h.p.PlayAt(1)
	h.wait("b playing", playing("b"))
	h.p.PlayID("yt:v1")
	h.wait("s1 playing again", playing("s1"))
	if got := svc.askedFor(); len(got) != 1 {
		t.Errorf("the app looked again: %v", got)
	}
}

// TestVideoWithoutSong plays a video YouTube Music has no song of, an upload,
// and any video of an app that knows no songs, as they are.
func TestVideoWithoutSong(t *testing.T) {
	h, _ := songHarness(t, Saved{}, func(s *songServices) { s.none["yt:v1"] = true })
	h.p.PlayTracks(videoTracks("v1"), 0)
	h.wait("v1 playing", playing("v1"))

	h, svc := songHarness(t, Saved{})
	upload := videoTracks("v2")
	upload[0].VideoType = "MUSIC_VIDEO_TYPE_UGC"
	h.p.PlayTracks(upload, 0)
	h.wait("v2 playing", playing("v2"))
	if got := svc.askedFor(); len(got) != 0 {
		t.Errorf("the app looked for the songs of %v", got)
	}

	h = newHarness(t, Saved{})
	h.p.PlayTracks(videoTracks("v3"), 0)
	h.wait("v3 playing", playing("v3"))
}

// TestVideoWithPictures plays videos as videos while the settings show their
// pictures.
func TestVideoWithPictures(t *testing.T) {
	h, svc := songHarness(t, Saved{}, func(s *songServices) { s.settings.MusicVideos = true })
	h.p.PlayTracks(videoTracks("v1"), 0)
	h.wait("v1 playing", playing("v1"))
	if got := svc.askedFor(); len(got) != 0 {
		t.Errorf("the app looked for the songs of %v", got)
	}
}

// TestNextVideoSong looks for the song of the video that plays next, and makes
// that ready, never the video's audio.
func TestNextVideoSong(t *testing.T) {
	hold := make(chan struct{})
	h, _ := songHarness(t, Saved{}, func(s *songServices) { s.hold = hold })
	h.p.PlayTracks(videoTracks("a", "v1"), 0)
	h.wait("a playing", playing("a"))
	h.p.Time(prefetchAfter+time.Second, 200*time.Second)
	h.on(func(p *Player) {
		if !p.songs.asked[p.s.Queue[1].UID] || p.prepared != "" || p.prefetched != "" {
			t.Errorf("made ready %q and %q before its song is known", p.prepared, p.prefetched)
		}
	})
	close(hold)
	h.wait("the entry is s1", func(p *Player) bool { return p.s.Queue[1].Track.ID == "yt:s1" })
	h.p.Time(prefetchAfter+2*time.Second, 200*time.Second)
	h.armed("url:yt:s1", "true")
	if h.stream.has("preload url:yt:v1") {
		t.Error("the engine holds the video's audio")
	}
	h.stream.follow()
	h.wait("s1 playing", playing("s1"))
}

// TestNextVideoWithoutSong makes a video ready once it is known to have none.
func TestNextVideoWithoutSong(t *testing.T) {
	h, _ := songHarness(t, Saved{}, func(s *songServices) { s.none["yt:v1"] = true })
	h.p.PlayTracks(videoTracks("a", "v1"), 0)
	h.wait("a playing", playing("a"))
	h.p.Time(prefetchAfter+time.Second, 200*time.Second)
	h.wait("the answer", func(p *Player) bool {
		comes, asked := p.songs.asked[p.s.Queue[1].UID]
		return asked && !comes
	})
	h.p.Time(prefetchAfter+2*time.Second, 200*time.Second)
	h.armed("url:yt:v1", "true")
}

// TestPlayAs moves the current entry to its video and back, from where it is,
// playing or paused as it was, in the queue's own order too.
func TestPlayAs(t *testing.T) {
	h, _ := songHarness(t, Saved{})
	h.p.SetShuffle(true)
	h.p.PlayTracks(tracks("s1", "b", "c"), 0)
	h.wait("s1 playing", playing("s1"))
	h.p.Time(40*time.Second, 200*time.Second)
	uid := h.uid("s1")
	video := videoTracks("v1")[0]
	h.p.PlayAs(uid, video)
	h.wait("v1 playing", playing("v1"))
	if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:v1 40s true") {
		t.Errorf("the video loads as %q", got)
	}
	h.on(func(p *Player) {
		cur, _ := p.s.Current()
		if cur.UID != uid || !cur.AsVideo || !otherIs(cur, "s1") {
			t.Errorf("the entry is %+v", cur)
		}
		if i := slices.IndexFunc(p.unshuffled, func(it Item) bool { return it.UID == uid }); i < 0 || p.unshuffled[i].Track.ID != "yt:v1" {
			t.Errorf("the queue's own order has %+v", p.unshuffled)
		}
	})

	h.p.Pause()
	h.wait("paused", func(p *Player) bool { return !p.s.Playing })
	h.p.PlayAs(uid, *mustOther(t, h))
	h.wait("s1, held", func(p *Player) bool {
		cur, _ := p.s.Current()
		return cur.Track.ID == "yt:s1" && p.loaded && !p.s.Loading
	})
	if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:s1 40.001s false") {
		t.Errorf("the song loads as %q", got)
	}

	// A shorter one starts over rather than end at once.
	short := videoTracks("v1")[0]
	short.DurationMs = 42000
	h.p.PlayAs(uid, short)
	h.wait("the short video loaded", func(p *Player) bool {
		cur, _ := p.s.Current()
		return cur.Track.ID == "yt:v1" && p.loaded && !p.s.Loading
	})
	if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:v1 0s false") {
		t.Errorf("the shorter video loads as %q", got)
	}
}

func mustOther(t *testing.T, h *harness) *media.Track {
	t.Helper()
	cur, _ := h.p.State().Current()
	if cur.Other == nil {
		t.Fatalf("the entry keeps no other recording: %+v", cur)
	}
	return cur.Other
}

// TestPlayAsRefused leaves a guest of a room with what the host plays, and an
// explicit recording the settings hide unplayed.
func TestPlayAsRefused(t *testing.T) {
	h, svc := songHarness(t, Saved{})
	h.p.PlayTracks(tracks("s1"), 0)
	h.wait("s1 playing", playing("s1"))
	svc.mu.Lock()
	svc.locked = true
	svc.mu.Unlock()
	h.p.PlayAs(h.uid("s1"), videoTracks("v1")[0])
	h.on(func(*Player) {})
	if got := h.queueIDs(); !slices.Equal(got, []string{"s1"}) {
		t.Errorf("a guest's queue became %v", got)
	}

	h, _ = songHarness(t, Saved{}, func(s *songServices) { s.settings.HideExplicit = true })
	h.p.PlayTracks(tracks("s1"), 0)
	h.wait("s1 playing", playing("s1"))
	explicit := videoTracks("v1")[0]
	explicit.Explicit = true
	h.p.PlayAs(h.uid("s1"), explicit)
	h.on(func(*Player) {})
	if got := h.queueIDs(); !slices.Equal(got, []string{"s1"}) || !h.toldExplicit() {
		t.Errorf("the queue became %v, told %v", got, h.notices())
	}
}

// TestShowVideosSwaps goes on in the video as the settings come to show the
// pictures, and in the song as they no longer do, with the entries after it.
func TestShowVideosSwaps(t *testing.T) {
	h, svc := songHarness(t, Saved{})
	svc.knows("v1", "v2")
	h.p.PlayTracks(videoTracks("v1", "v2", "c"), 0)
	h.wait("s1 playing", playing("s1"))
	h.p.Time(prefetchAfter+time.Second, 200*time.Second)
	h.p.Time(prefetchAfter+2*time.Second, 200*time.Second)
	h.armed("url:yt:s2", "true")

	h.showVideos(true)
	h.wait("v1 playing", playing("v1"))
	if got := h.queueIDs(); !slices.Equal(got, []string{"v1", "v2", "c"}) {
		t.Errorf("the queue is %v", got)
	}
	if got := h.stream.last("arm url:yt:s2 "); got != "arm url:yt:s2 false" {
		t.Errorf("the engine would still go on to the song: %q", got)
	}
	h.p.Time(prefetchAfter+3*time.Second, 200*time.Second)
	h.armed("url:yt:v2", "true")

	h.showVideos(false)
	h.wait("s1 playing again", playing("s1"))
	h.p.Time(prefetchAfter+4*time.Second, 200*time.Second)
	h.wait("the next entry is s2", func(p *Player) bool { return p.s.Queue[1].Track.ID == "yt:s2" })
	if got := h.stream.last("arm url:yt:v2 "); got != "arm url:yt:v2 false" {
		t.Errorf("the engine would still go on to the video: %q", got)
	}
}

// TestShowVideosOffLooksForTheSong finds the song of the video that plays as
// the settings no longer show the pictures.
func TestShowVideosOffLooksForTheSong(t *testing.T) {
	h, _ := songHarness(t, Saved{}, func(s *songServices) { s.settings.MusicVideos = true })
	h.p.PlayTracks(videoTracks("v1"), 0)
	h.wait("v1 playing", playing("v1"))
	h.p.Time(30*time.Second, 200*time.Second)
	h.showVideos(false)
	h.wait("s1 playing", playing("s1"))
	if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:s1 30s true") {
		t.Errorf("the song loads as %q", got)
	}
}

// TestSongFailsBackToVideo plays the video whose song can't play, as one that
// isn't out in the user's country, and stays with it.
func TestSongFailsBackToVideo(t *testing.T) {
	h, _ := songHarness(t, Saved{}, func(s *songServices) {
		s.prepare = func(tr media.Track) (Source, error) {
			if tr.ID == "yt:s1" {
				return Source{}, errors.New("not available in your country")
			}
			return streamOf(tr), nil
		}
	})
	h.p.PlayTracks(videoTracks("v1", "b"), 0)
	h.wait("v1 playing", playing("v1"))
	cur, _ := h.p.State().Current()
	if !cur.AsVideo || h.p.State().Error != "" {
		t.Errorf("the entry is %+v, with the error %q", cur, h.p.State().Error)
	}
	h.p.PlayAt(1)
	h.wait("b playing", playing("b"))
	h.p.PlayAt(0)
	h.wait("v1 playing again", playing("v1"))
}

// TestDislikedSongOfVideo passes over a video whose song the user disliked, as
// known before and as found at its turn, but plays one they choose.
func TestDislikedSongOfVideo(t *testing.T) {
	disliked := func(s *songServices) {
		s.settings.SkipDisliked = true
		s.disliked = map[string]bool{"yt:s1": true}
	}
	for _, known := range []bool{true, false} {
		h, svc := songHarness(t, Saved{}, disliked)
		if known {
			svc.knows("v1")
		}
		h.p.PlayTracks(videoTracks("a", "v1", "c"), 0)
		h.wait("a playing", playing("a"))
		h.p.Next()
		h.wait("c playing", playing("c"))
		if got := h.loads(); !slices.Equal(got, []string{"a", "c"}) {
			t.Errorf("known %v: the engine loaded %v", known, got)
		}
		h.p.PlayAt(1)
		h.wait("s1 playing, chosen", playing("s1"))
	}

	// Disliked by its video's row while the song plays, it is left.
	h, _ := songHarness(t, Saved{}, func(s *songServices) { s.settings.SkipDisliked = true })
	h.p.PlayTracks(videoTracks("v1", "c"), 0)
	h.wait("s1 playing", playing("s1"))
	h.p.Disliked("yt:v1", true)
	h.wait("c playing", playing("c"))
}

// TestSavedSongOfVideo brings the queue back as it was, the videos with their
// songs, or as the videos when the settings show the pictures since.
func TestSavedSongOfVideo(t *testing.T) {
	h, _ := songHarness(t, Saved{})
	h.p.PlayTracks(videoTracks("v1", "b"), 0)
	h.wait("s1 playing", playing("s1"))
	h.wait("the queue kept", h.kept("s1", "b"))
	saved := h.lastSaved()

	back, _ := songHarness(t, saved)
	if st := back.p.State(); !slices.Equal(back.queueIDs(), []string{"s1", "b"}) || !otherIs(st.Queue[0], "v1") || st.Queue[1].Other != nil {
		t.Errorf("the queue came back as %+v", st.Queue)
	}
	back, _ = songHarness(t, saved, func(s *songServices) { s.settings.MusicVideos = true })
	if st := back.p.State(); !slices.Equal(back.queueIDs(), []string{"v1", "b"}) || !otherIs(st.Queue[0], "s1") {
		t.Errorf("with the pictures, the queue came back as %+v", st.Queue)
	}
}

// pairing gives another fake app the songs of a songServices.
type pairing struct{ songs *songServices }

func (p pairing) KnownSong(v media.Track) (*media.Track, bool) { return p.songs.KnownSong(v) }
func (p pairing) SongOf(ctx context.Context, v media.Track) *media.Track {
	return p.songs.SongOf(ctx, v)
}

func newPairing(f *fakeServices) pairing {
	return pairing{&songServices{fakeServices: f, found: map[string]bool{}, none: map[string]bool{}}}
}

// TestFetchAheadSongs has the app fetch the songs of the videos ahead, each
// once it is found, one at a time, and what of them has no song as it is.
func TestFetchAheadSongs(t *testing.T) {
	type app struct {
		*aheadServices
		pairing
	}
	var svc app
	h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
		svc = app{&aheadServices{fakeServices: f, n: 5}, newPairing(f)}
		return svc
	})
	svc.songs.knows("v2")
	svc.songs.none["yt:v4"] = true
	h.p.PlayTracks(videoTracks("a", "b", "v2", "v3", "v4", "e", "v6"), 0)
	h.wait("a playing", playing("a"))
	h.p.Time(time.Second, 200*time.Second)
	h.on(func(*Player) {})
	if got := svc.songs.askedFor(); len(got) != 0 {
		t.Errorf("looked for the songs of %v before the track played a while", got)
	}
	h.p.Time(prefetchAfter+time.Second, 200*time.Second)
	h.toldAhead(svc.aheadServices, "s2", "s3", "v4", "e")
	if got := svc.songs.askedFor(); !slices.Equal(got, []string{"v3", "v4"}) {
		t.Errorf("looked for the songs of %v", got)
	}
}

// TestChooseVideoWhileLookingUp plays the video that the user chooses, or the
// settings come to show the picture of, while its song is looked for, and never
// that song.
func TestChooseVideoWhileLookingUp(t *testing.T) {
	for _, chosen := range []bool{true, false} {
		hold := make(chan struct{})
		h, svc := songHarness(t, Saved{}, func(s *songServices) { s.hold = hold })
		h.p.PlayTracks(videoTracks("v1"), 0)
		h.wait("the lookup", func(*Player) bool { return len(svc.askedFor()) == 1 })
		if chosen {
			h.p.PlayAs(h.uid("v1"), videoTracks("v1")[0])
			h.on(func(*Player) {})
		} else {
			h.showVideos(true)
		}
		close(hold)
		h.wait("v1 playing", playing("v1"))
		if got := h.loads(); !slices.Equal(got, []string{"v1"}) {
			t.Errorf("chosen %v: the engine loaded %v", chosen, got)
		}
	}
}

// TestHeldQueuesShowVideos has the queues held aside follow the setting too, as
// the user switches back to them.
func TestHeldQueuesShowVideos(t *testing.T) {
	for _, on := range []bool{true, false} {
		h, svc := songHarness(t, Saved{}, func(s *songServices) { s.settings.MusicVideos = !on })
		svc.knows("v1")
		want := map[bool]string{true: "v1", false: "s1"}
		h.p.PlayTracks(videoTracks("v1", "b"), 0)
		h.wait("playing", playing(want[!on]))
		h.p.PlayAs(h.uid(want[!on]), videoTracks(want[!on])[0]) // as the user chose it
		h.p.Time(150*time.Second, 200*time.Second)
		first := h.p.State().QueueID
		h.p.NewQueue()
		h.showVideos(on)
		h.p.SwitchQueue(first)
		h.wait("the queue is back", func(p *Player) bool { return len(p.s.Queue) == 2 && p.loaded })
		if got := h.queueIDs(); !slices.Equal(got, []string{want[on], "b"}) || h.p.State().Position < 149*time.Second {
			t.Errorf("pictures %v: the queue is back as %v, at %v", on, got, h.p.State().Position)
		}
		if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:"+want[on]+" ") {
			t.Errorf("pictures %v: loaded %q", on, got)
		}
	}
}

// netSongs is an app of songs and videos with the network, which plays those of
// kept without it.
type netSongs struct {
	netServices
	pairing
	kept map[string]bool
}

func (s netSongs) Offline() bool                   { return !s.net.Online(context.Background()) }
func (s netSongs) PlaysOffline(t media.Track) bool { return s.kept[t.ID] }
func (s netSongs) Prepare(ctx context.Context, t media.Track) (Source, error) {
	if s.kept[t.ID] {
		return s.fakeServices.Prepare(ctx, t)
	}
	return s.netServices.Prepare(ctx, t)
}

func netSongHarness(t *testing.T, net *fakeNet, kept ...string) (*harness, *songServices) {
	t.Helper()
	var svc netSongs
	h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
		svc = netSongs{netServices{f, net}, newPairing(f), map[string]bool{}}
		for _, id := range kept {
			svc.kept["yt:"+id] = true
		}
		return svc
	})
	return h, svc.songs
}

// TestOfflineSongs plays the first video whose song plays without the network,
// while that is gone.
func TestOfflineSongs(t *testing.T) {
	h, svc := netSongHarness(t, newNet(false), "s2", "s3")
	svc.knows("v1", "v2", "v3")
	h.p.PlayTracks(videoTracks("v1", "v2", "v3"), 0)
	h.wait("s2 playing", playing("s2"))
}

// TestPlayAsWaiting plays on in the other recording once the network is back,
// as the track that waited for it would have.
func TestPlayAsWaiting(t *testing.T) {
	for _, plays := range []bool{true, false} {
		net := newNet(false)
		h, _ := netSongHarness(t, net)
		h.p.PlayTracks(tracks("s1"), 0)
		h.wait("s1 waiting", waiting("s1", true))
		if !plays {
			h.p.Pause()
			h.wait("s1 waiting, paused", waiting("s1", false))
		}
		h.p.PlayAs(h.uid("s1"), videoTracks("v1")[0])
		h.wait("v1 waiting", waiting("v1", plays))
	}
}

// TestSongShorterThanPosition starts the song over where the video was further
// in than the song lasts, as a queue kept before.
func TestSongShorterThanPosition(t *testing.T) {
	for _, known := range []bool{true, false} {
		h, svc := songHarness(t, Saved{Tracks: videoTracks("v1"), Position: 270000})
		if known {
			svc.knows("v1")
		}
		h.p.Play()
		h.wait("s1 playing", playing("s1"))
		if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:s1 0s true") {
			t.Errorf("known %v: the song loads as %q", known, got)
		}
	}
}

// TestListedSongsStaySongs leaves a song of a list a song as the settings come
// to show the pictures, once its video was heard, also in a queue kept.
func TestListedSongsStaySongs(t *testing.T) {
	h, _ := songHarness(t, Saved{})
	h.p.PlayTracks(tracks("s1", "s2"), 0)
	h.wait("s1 playing", playing("s1"))
	h.showVideos(true)
	h.p.PlayAs(h.uid("s1"), videoTracks("v1")[0])
	h.wait("v1 playing", playing("v1"))
	h.showVideos(false)
	h.wait("s1 playing again", playing("s1"))
	h.p.Next()
	h.wait("s2 playing", playing("s2"))
	h.wait("the queue kept", func(*Player) bool { return h.lastSaved().Index == 1 })
	saved := h.lastSaved()
	h.showVideos(true)
	h.p.PlayAs(h.uid("s2"), videoTracks("v2")[0])
	h.wait("v2 playing", playing("v2"))
	if got := h.queueIDs(); !slices.Equal(got, []string{"s1", "v2"}) {
		t.Errorf("the queue is %v", got)
	}

	back, _ := songHarness(t, saved, func(s *songServices) { s.settings.MusicVideos = true })
	if got := back.queueIDs(); !slices.Equal(got, []string{"s1", "s2"}) {
		t.Errorf("the queue came back as %v", got)
	}
}

// TestShowVideosHidden plays the clean song on where its video is explicit and
// the settings hide that.
func TestShowVideosHidden(t *testing.T) {
	h, _ := songHarness(t, Saved{}, func(s *songServices) { s.settings.HideExplicit = true })
	video := videoTracks("v1")
	h.p.PlayTracks(video, 0)
	h.wait("s1 playing", playing("s1"))
	h.on(func(p *Player) { p.s.Queue[0].Other.Explicit = true })
	h.showVideos(true)
	h.wait("s1 playing on", playing("s1"))
	if got := h.queueIDs(); !slices.Equal(got, []string{"s1"}) {
		t.Errorf("the queue became %v", got)
	}
}

// TestLabeledSongOfVideo passes over a video whose song YouTube labels as made
// with AI, known before its turn or found at it.
func TestLabeledSongOfVideo(t *testing.T) {
	type app struct {
		*labeled
		pairing
	}
	for _, known := range []bool{true, false} {
		var svc app
		h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
			f.settings.SkipAI = true
			l := &labeled{fakeServices: f, ai: map[string]bool{"yt:s1": true}, failing: map[string]bool{}, known: map[string]Label{}}
			svc = app{l, newPairing(f)}
			return svc
		})
		if known {
			svc.songs.knows("v1")
		}
		h.p.PlayTracks(videoTracks("a", "v1", "c"), 0)
		h.wait("a playing", playing("a"))
		h.p.Next()
		h.wait("c playing", playing("c"))
		if got := h.loads(); !slices.Equal(got, []string{"a", "c"}) {
			t.Errorf("known %v: the engine loaded %v", known, got)
		}
		h.wait("the notice", func(*Player) bool {
			return slices.ContainsFunc(h.notices(), func(n Notice) bool { return strings.Contains(n.Message, "labels as made with AI") })
		})
	}
}

// TestPreviousPastDislikedSong goes back past a video whose song, found at its
// turn, the user disliked, and forward again where nothing before it plays.
func TestPreviousPastDislikedSong(t *testing.T) {
	disliked := func(s *songServices) {
		s.settings.SkipDisliked = true
		s.disliked = map[string]bool{"yt:s1": true}
	}
	h, _ := songHarness(t, Saved{}, disliked)
	h.p.PlayTracks(videoTracks("a", "v1", "c"), 2)
	h.wait("c playing", playing("c"))
	h.p.Previous()
	h.wait("a playing", playing("a"))

	h, _ = songHarness(t, Saved{}, disliked)
	h.p.PlayTracks(videoTracks("v1", "c"), 1)
	h.wait("c playing", playing("c"))
	h.p.Previous()
	h.wait("c again", func(p *Player) bool { return playing("c")(p) && p.s.Queue[0].Skip != "" })
}

// TestBlendIntoVideoCalledOff moves on to the video, rather than play it under
// its song's sound, as the settings come to show the pictures while the engine
// waits to blend into the song.
func TestBlendIntoVideoCalledOff(t *testing.T) {
	h, _ := newMixHarness(t, true, automixEnds(), func(f *fakeServices) { f.settings.Automix = true })
	measured(t, h)
	var out time.Duration
	h.wait("a plan", func(p *Player) bool {
		p.onProgress()
		if p.s.Mix != nil {
			out = p.s.Mix.Out
		}
		return p.s.Mix != nil && p.s.Mix.Measured
	})
	h.p.Time(out-2*time.Second, 200*time.Second)
	h.wait("the blend told", func(*Player) bool { return h.stream.count("crossfade") == 1 })
	h.on(func(p *Player) { p.replaced(p.s.Queue[1].UID, videoTracks("v2")[0], false) })
	h.p.Mixed("url:yt:b")
	h.wait("v2 playing", playing("v2"))
	if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:v2 ") {
		t.Errorf("loaded %q", got)
	}
}

// TestQueuerTellsSongs tells a cast device's own queue the songs of the videos
// ahead, as far as they are known.
func TestQueuerTellsSongs(t *testing.T) {
	h, svc := songHarness(t, Saved{})
	svc.knows("v1", "v2")
	h.p.PlayTracks(videoTracks("a", "v1", "v2", "v3", "e"), 0)
	h.wait("a playing", playing("a"))
	s := newQueuingStream(h)
	s.silence("a")
	h.p.SetOutput(Output{Stream: s})
	h.waitQueued(s, "s1,s2")
}

// TestFetchAheadPastFailedLookups has the app fetch the songs after the videos
// whose songs couldn't be found.
func TestFetchAheadPastFailedLookups(t *testing.T) {
	type app struct {
		*aheadServices
		noSongs
	}
	var svc app
	h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
		svc = app{&aheadServices{fakeServices: f, n: 3}, noSongs{}}
		return svc
	})
	h.p.PlayTracks(videoTracks("a", "b", "v2", "v3", "e", "f", "g"), 0)
	h.wait("a playing", playing("a"))
	h.p.Time(prefetchAfter+time.Second, 200*time.Second)
	h.toldAhead(svc.aheadServices, "e", "f")
}

// noSongs is an app whose lookups all fail, with nothing kept of them.
type noSongs struct{}

func (noSongs) KnownSong(media.Track) (*media.Track, bool)       { return nil, false }
func (noSongs) SongOf(context.Context, media.Track) *media.Track { return nil }

// TestSkippedSongComesBack plays an entry passed over for its song again once
// the user no longer dislikes the song, and once videos play as videos.
func TestSkippedSongComesBack(t *testing.T) {
	for _, pictures := range []bool{true, false} {
		h, svc := songHarness(t, Saved{}, func(s *songServices) {
			s.settings.SkipDisliked = true
			s.disliked = map[string]bool{"yt:s1": true}
		})
		svc.knows("v1")
		h.p.PlayTracks(videoTracks("a", "v1", "c"), 0)
		h.wait("a playing", playing("a"))
		h.p.Time(prepareAfter+time.Second, 200*time.Second)
		h.wait("the entry passed over", func(p *Player) bool { return p.s.Queue[1].Skip == SkipDisliked })
		want := "s1"
		if pictures {
			want = "v1"
			h.showVideos(true)
		} else {
			h.svc.with(func(f *fakeServices) { f.disliked = nil })
			h.p.Disliked("yt:s1", false)
		}
		h.p.Next()
		h.wait(want+" playing", playing(want))
	}
}

// TestPlayAsSamePoint has the song's official music video go on at the same
// point of the music, and the song back, where the app knows where the song
// starts in its video; the song from its start in the video's opening scene,
// and from its start too where it would end (#1866). The settings' swaps, and
// the video the song goes back to, keep to it.
func TestPlayAsSamePoint(t *testing.T) {
	h, svc := songHarness(t, Saved{})
	svc.shift = map[string]time.Duration{"yt:v1": 13500 * time.Millisecond}
	h.p.PlayTracks(tracks("s1", "b"), 0)
	h.wait("s1 playing", playing("s1"))
	uid := h.uid("s1")
	// At the song's start, the video plays its opening scene.
	h.p.PlayAs(uid, videoTracks("v1")[0])
	h.wait("v1 from its start", playing("v1"))
	if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:v1 0s true") {
		t.Errorf("at the song's start, the video loads as %q", got)
	}
	h.p.PlayAs(uid, *mustOther(t, h))
	h.wait("s1 playing again", playing("s1"))
	h.p.Time(21*time.Second, 200*time.Second)
	h.p.PlayAs(uid, videoTracks("v1")[0])
	h.wait("v1 playing", playing("v1"))
	if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:v1 34.5s true") {
		t.Errorf("the video loads as %q", got)
	}
	h.p.Time(54*time.Second, 220*time.Second)
	h.p.PlayAs(uid, *mustOther(t, h))
	h.wait("s1 again", playing("s1"))
	if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:s1 40.5s true") {
		t.Errorf("the song loads as %q", got)
	}
	// Paused, it keeps the point too, and stays paused.
	h.p.Pause()
	h.wait("paused", func(p *Player) bool { return !p.s.Playing })
	h.p.PlayAs(uid, videoTracks("v1")[0])
	h.wait("v1, held", func(p *Player) bool {
		cur, _ := p.s.Current()
		return cur.Track.ID == "yt:v1" && p.loaded && !p.s.Loading
	})
	if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:v1 54") || !strings.HasSuffix(strings.Fields(got)[2], "false") && !strings.Contains(got, " false") {
		t.Errorf("paused, the video loads as %q", got)
	}
	h.p.Play()

	// In the video's opening scene, the song plays from its start.
	h.p.PlayAs(uid, videoTracks("v1")[0])
	h.wait("v1 again", playing("v1"))
	h.p.Time(5*time.Second, 220*time.Second)
	h.p.PlayAs(uid, *mustOther(t, h))
	h.wait("s1 from its start", playing("s1"))
	if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:s1 0s true") {
		t.Errorf("from the opening scene, the song loads as %q", got)
	}

	// Past the song's end, less its last 5 seconds, it plays from its start.
	h.p.PlayAs(uid, videoTracks("v1")[0])
	h.wait("v1 once more", playing("v1"))
	h.p.Time(210*time.Second, 220*time.Second)
	h.p.PlayAs(uid, *mustOther(t, h))
	h.wait("s1 near its end", playing("s1"))
	if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:s1 0s true") {
		t.Errorf("near its end, the song loads as %q", got)
	}

	// The settings that show videos, and that no longer do, keep to it.
	h2, svc2 := songHarness(t, Saved{}, func(s *songServices) { s.settings.MusicVideos = true })
	svc2.shift = map[string]time.Duration{"yt:v1": 13500 * time.Millisecond}
	h2.p.PlayTracks(videoTracks("v1"), 0)
	h2.wait("v1 playing", playing("v1"))
	h2.p.Time(30*time.Second, 220*time.Second)
	h2.showVideos(false)
	h2.wait("s1 playing", playing("s1"))
	if got := h2.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:s1 16.5s true") {
		t.Errorf("as the pictures go, the song loads as %q", got)
	}
	h2.p.Time(20*time.Second, 200*time.Second)
	h2.showVideos(true)
	h2.wait("v1 again", playing("v1"))
	if got := h2.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:v1 33.5s true") {
		t.Errorf("as the pictures come back, the video loads as %q", got)
	}
}

// TestSamePointAtEachTakeOver keeps the point of the music wherever a song or
// its video takes over from the other (#1866): a video whose song is found at
// its turn, or known before, a video the song that can't play goes back to,
// and a queue held aside as the setting changes. Where the song can't play,
// or in a held queue, the app isn't asked to measure.
func TestSamePointAtEachTakeOver(t *testing.T) {
	shift := map[string]time.Duration{"yt:v1": 13500 * time.Millisecond}
	for _, known := range []bool{false, true} {
		h, svc := songHarness(t, Saved{Tracks: videoTracks("v1"), Position: 30000})
		svc.shift = shift
		if known {
			svc.knows("v1")
		}
		h.p.Play()
		h.wait("s1 playing", playing("s1"))
		if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:s1 16.5s true") {
			t.Errorf("known %v: the song of the video at 0:30 loads as %q", known, got)
		}
	}

	// The song fails, at 0:07.5 of it: its video plays at 0:21.
	h, svc := songHarness(t, Saved{Tracks: videoTracks("v1"), Position: 21000}, func(s *songServices) {
		s.prepare = func(tr media.Track) (Source, error) {
			if tr.ID == "yt:s1" {
				return Source{}, errors.New("not available in your country")
			}
			return streamOf(tr), nil
		}
	})
	svc.shift = shift
	svc.knows("v1")
	h.p.Play()
	h.wait("v1 playing", playing("v1"))
	if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:v1 21s true") {
		t.Errorf("the video the song goes back to loads as %q", got)
	}
	if got := svc.measured(); slices.Contains(got, "yt:s1>yt:v1") {
		t.Errorf("the app measured for a song that can't play: %v", got)
	}

	// A queue held aside with the song at 2:30 comes back as the video at 2:43.5.
	h, svc = songHarness(t, Saved{})
	svc.shift = shift
	svc.knows("v1")
	h.p.PlayTracks(videoTracks("v1", "b"), 0)
	h.wait("s1 playing", playing("s1"))
	h.p.Time(150*time.Second, 200*time.Second)
	first := h.p.State().QueueID
	h.p.NewQueue()
	h.showVideos(true)
	h.p.SwitchQueue(first)
	h.wait("the queue is back", func(p *Player) bool { return len(p.s.Queue) == 2 && p.loaded })
	if got := h.stream.lastLoad(); !strings.HasPrefix(got, "load url:yt:v1 2m43.5s") {
		t.Errorf("the held queue's video loads as %q", got)
	}
	if got := svc.measured(); slices.Contains(got, "yt:s1>yt:v1") {
		t.Errorf("the app measured for a held queue: %v", got)
	}
}
