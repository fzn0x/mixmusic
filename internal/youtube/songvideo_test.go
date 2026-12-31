package youtube

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestNoCounterpartSignedOut reads a recorded answer of YouTube Music's
// "next" for a song, signed out: it pairs the song with no video, so the
// search takes over.
func TestNoCounterpartSignedOut(t *testing.T) {
	if v, ok := parseCounterpart(fixture(t, "next-song-signed-out"), "lYBUbBu4W08"); ok {
		t.Errorf("counterpart = %+v", v)
	}
}

// TestParseCounterpart reads a pairing in the shape a music video's song
// is paired in: the song as the primary renderer of the queue's first
// track, its video as the counterpart. The answer is written by hand: no
// recorded answer holds one.
func TestParseCounterpart(t *testing.T) {
	type m = map[string]any
	type l = []any
	counterpart := m{"playlistPanelVideoRenderer": m{
		"videoId":            "vid1",
		"title":              m{"runs": l{m{"text": "Song (Official Video)"}}},
		"longBylineText":     m{"runs": l{m{"text": "Artist"}}},
		"lengthText":         m{"runs": l{m{"text": "3:30"}}},
		"navigationEndpoint": m{"watchEndpoint": m{"watchEndpointMusicSupportedConfigs": m{"watchEndpointMusicConfig": m{"musicVideoType": media.VideoOfficial}}}},
	}}
	wrapper := m{"playlistPanelVideoWrapperRenderer": m{
		"primaryRenderer": m{"playlistPanelVideoRenderer": m{"videoId": "song1", "title": m{"runs": l{m{"text": "Song"}}}}},
		"counterpart":     l{m{"counterpartRenderer": counterpart}},
	}}
	tab := m{"tabRenderer": m{"content": m{"musicQueueRenderer": m{"content": m{"playlistPanelRenderer": m{"contents": l{wrapper}}}}}}}
	v := m{"contents": m{"singleColumnMusicWatchNextResultsRenderer": m{"tabbedRenderer": m{"watchNextTabbedResultsRenderer": m{"tabs": l{tab}}}}}}
	got, ok := parseCounterpart(node{v}, "song1")
	if !ok || got.ID != "yt:vid1" || got.VideoType != media.VideoOfficial || got.DurationMs != 210000 {
		t.Errorf("counterpart = %+v, %v", got, ok)
	}
	if _, ok := parseCounterpart(node{v}, "other"); ok {
		t.Error("a counterpart of another track")
	}
}

func song() media.Track {
	return media.Track{ID: "yt:lYBUbBu4W08", Source: media.SourceYouTube, Title: "Never Gonna Give You Up",
		Artists: []media.Ref{{Name: "Rick Astley"}}, DurationMs: 213000}
}

// TestMatchRecordedSearch picks the official video from a recorded search
// of videos: among uploads, a remix and a 7-inch mix, the one of the same
// title and length.
func TestMatchRecordedSearch(t *testing.T) {
	var tracks []media.Track
	for _, it := range parseSearch(fixture(t, "search-videos-song")) {
		tracks = append(tracks, *it.Track)
	}
	if len(tracks) != 5 {
		t.Fatalf("%d tracks", len(tracks))
	}
	got, ok := MatchVideo(song(), tracks)
	if !ok || got.ID != "yt:dQw4w9WgXcQ" {
		t.Errorf("match = %+v, %v", got, ok)
	}
	if _, ok := MatchVideo(song(), tracks[:3]); ok {
		t.Error("a remix and uploads match")
	}
}

func TestMatchVideo(t *testing.T) {
	s := song()
	video := func(title string, ms int, typ string, artist string) media.Track {
		return media.Track{ID: "yt:v", Title: title, DurationMs: ms, VideoType: typ, Video: true, Artists: []media.Ref{{Name: artist}}}
	}
	for _, c := range []struct {
		name string
		v    media.Track
		want bool
	}{
		{"plain", video("Never Gonna Give You Up", 213000, media.VideoOfficial, "Rick Astley"), true},
		{"noise and artist", video("Rick Astley - Never Gonna Give You Up (Official 4K Video) [HD]", 215000, media.VideoOfficial, "Rick Astley"), true},
		{"5 s shorter", video("Never Gonna Give You Up", 208000, media.VideoOfficial, "Rick Astley"), true},
		{"6 s shorter", video("Never Gonna Give You Up", 207000, media.VideoOfficial, "Rick Astley"), false},
		{"20 s longer", video("Never Gonna Give You Up", 233000, media.VideoOfficial, "Rick Astley"), true},
		{"with scenes", video("Never Gonna Give You Up", 3*213000, media.VideoOfficial, "Rick Astley"), true},
		{"a film", video("Never Gonna Give You Up", 3*213000+1, media.VideoOfficial, "Rick Astley"), false},
		{"upload", video("Never Gonna Give You Up", 213000, media.VideoUser, "Rick Astley"), false},
		{"other artist", video("Never Gonna Give You Up", 213000, media.VideoOfficial, "Someone"), false},
		{"lyrics", video("Never Gonna Give You Up (Lyrics)", 213000, media.VideoOfficial, "Rick Astley"), false},
		{"live", video("Never Gonna Give You Up (Live)", 213000, media.VideoOfficial, "Rick Astley"), false},
		{"sped up", video("Never Gonna Give You Up (Sped Up)", 213000, media.VideoOfficial, "Rick Astley"), false},
		{"10 hours", video("Never Gonna Give You Up (10 Hours)", 36000000, media.VideoOfficial, "Rick Astley"), false},
	} {
		if _, ok := MatchVideo(s, []media.Track{c.v}); ok != c.want {
			t.Errorf("%s: match = %v", c.name, ok)
		}
	}
	// Of two, the one of about the song's length comes first, wherever it is.
	scenes, plain := video("Never Gonna Give You Up", 260000, media.VideoOfficial, "Rick Astley"), video("Never Gonna Give You Up", 214000, media.VideoOfficial, "Rick Astley")
	if v, _ := MatchVideo(s, []media.Track{scenes, plain}); v.DurationMs != plain.DurationMs {
		t.Errorf("of two videos, it takes the one of %d ms", v.DurationMs)
	}
	// A song that is a live take matches a live video.
	live := s
	live.Title = "Never Gonna Give You Up (Live)"
	if _, ok := MatchVideo(live, []media.Track{video("Never Gonna Give You Up (Live)", 213000, media.VideoOfficial, "Rick Astley")}); !ok {
		t.Error("a live song has no live video")
	}
	// A song named for its artist keeps its name.
	self := media.Track{ID: "yt:a", Title: "Queen", Artists: []media.Ref{{Name: "Queen"}}, DurationMs: 200000}
	if _, ok := MatchVideo(self, []media.Track{video("Queen", 200000, media.VideoOfficial, "Queen")}); !ok {
		t.Error("a song named for its artist")
	}
	if _, ok := MatchVideo(media.Track{Title: "x"}, []media.Track{video("x", 1, media.VideoOfficial, "y")}); ok {
		t.Error("a song with no length or artist matches")
	}
}

// TestVideoOfSearchesBothWays searches for the artist and the title where a
// search for the title and the artist has no official video, and only there.
func TestVideoOfSearchesBothWays(t *testing.T) {
	answers := map[bool][]byte{}
	for has, name := range map[bool]string{true: "search-videos-song.json", false: "search-songs-of-video.json"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		answers[has] = data
	}
	const title, artist = "Never Gonna Give You Up Rick Astley", "Rick Astley Never Gonna Give You Up"
	for _, c := range []struct {
		has   string
		asked []string
	}{{title, []string{title}}, {artist, []string{title, artist}}, {"", []string{title, artist, "Never Gonna Give You Up"}}} {
		var asked []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct{ Query string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body.Query == "" { // the song's "next" answer, which pairs it with none
				_, _ = w.Write([]byte("{}"))
				return
			}
			asked = append(asked, body.Query)
			_, _ = w.Write(answers[body.Query == c.has])
		}))
		y := New()
		y.BaseURL = srv.URL
		v, err := y.VideoOf(t.Context(), song())
		srv.Close()
		if c.has == "" && !errors.Is(err, ErrNotFound) || c.has != "" && (err != nil || v.ID != "yt:dQw4w9WgXcQ") {
			t.Errorf("found by %q: %+v, %v", c.has, v.ID, err)
		}
		if !slices.Equal(asked, c.asked) {
			t.Errorf("found by %q, it asked %q", c.has, asked)
		}
	}
}

// TestMatchVideoLonger finds the videos of songs that are longer than them by
// their scenes, as YouTube Music answered a search for them (#1855), and not a
// cut of one.
func TestMatchVideoLonger(t *testing.T) {
	for _, c := range []struct {
		title, artist string
		song, video   int // seconds
		want          bool
	}{
		{"Unspecial", "TAEYEON", 198, 229, true},
		{"Love wins all", "IU", 272, 323, true},
		{"DDU-DU DDU-DU", "BLACKPINK", 209, 151, false},
	} {
		song := media.Track{ID: "yt:song", Title: c.title, Artists: []media.Ref{{Name: c.artist}}, DurationMs: c.song * 1000}
		video := song
		video.ID, video.DurationMs, video.Video, video.VideoType = "yt:video", c.video*1000, true, media.VideoOfficial
		if _, ok := MatchVideo(song, []media.Track{video}); ok != c.want {
			t.Errorf("%s: match = %v", c.title, ok)
		}
	}
}

// TestMatchTitleInTwoScripts finds the video of a song whose title, or its
// video's, names it in two scripts, as YouTube Music answered a search for
// "DDU-DU DDU-DU BLACKPINK" (#1875): the song called by its Latin name finds
// "뚜두뚜두(DDU-DU DDU-DU)", past an official video of the same name 58 s shorter,
// a cut of it.
func TestMatchTitleInTwoScripts(t *testing.T) {
	var tracks []media.Track
	for _, it := range parseSearch(fixture(t, "search-videos-two-scripts")) {
		if it.Track != nil {
			tracks = append(tracks, *it.Track)
		}
	}
	for _, title := range []string{"DDU-DU DDU-DU", "뚜두뚜두(DDU-DU DDU-DU)", "뚜두뚜두"} {
		s := media.Track{ID: "yt:song", Title: title, Artists: []media.Ref{{Name: "BLACKPINK"}}, DurationMs: 209000}
		if got, ok := MatchVideo(s, tracks); !ok || got.ID != "yt:IHNzOHi8sJs" {
			t.Errorf("%q: match = %q, %v", title, got.ID, ok)
		}
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"Whistle", "휘파람(Whistle)", true},
		{"휘파람", "휘파람 (Whistle)", true},
		{"휘파람(Whistle)", "휘파람(Whistle)", true},
		{"Whistle", "휘파람", false},
		{"Whistle", "휘파람(Whistle) 안무 영상", false},
		{"Whiplash", "에스파 Whiplash 안무 영상", false},
		{"Whiplash", "Whiplash (Dance Practice)", false},
		{"뚜두뚜두(DDU-DU DDU-DU)", "뚜두뚜두(DDU-DU DDU-DU) Dance Practice", false},
		{"Kill This Love", "킬디스러브 (Kill This Love) 2", false},
		// A version or a kind of video, in either script, isn't the song (#1875).
		{"밤편지", "밤편지 (Live)", false},
		{"밤편지", "밤편지 Live Clip", false},
		{"밤편지", "밤편지 (Lyric Video)", false},
		{"밤편지", "밤편지 (Acoustic Ver.)", false},
		{"밤편지", "밤편지 Remix", false},
		{"밤편지", "밤편지 (Instrumental)", false},
		{"밤편지 (Live)", "밤편지", false},
		{"Whiplash", "Whiplash 라이브", false},
		{"Whiplash", "Whiplash 커버", false},
		{"Whiplash", "Whiplash 가사", false},
		{"Whiplash", "Whiplash 리믹스", false},
		{"Whiplash", "Whiplash 직캠", false},
		{"Whiplash", "Whiplash (日本語ver.)", false},
		{"Whiplash", "Whiplash 안무 영상", false},
		{"Whiplash", "Whiplash 라이브클립", false},
		{"Whiplash", "Whiplash 댄스", false},
		{"Whiplash", "Whiplash ティザー", false},
		{"Whiplash", "Whiplash 歌词", false},
		{"Lemon", "Lemon カラオケ", false},
		{"밤편지", "밤편지 (Dance Video)", false},
		{"밤편지", "밤편지 (Choreography Video)", false},
		// A translation that ends with such a word is one, and a word that
		// holds one in its middle isn't one.
		{"살아가는 이유", "살아가는 이유 (Reason To Live)", true},
		{"만세", "만세 (Long Live)", true},
		{"센터 스테이지", "센터 스테이지 (Center Stage)", true},
		{"Nagasaki", "나가사키 (Nagasaki)", true},
	} {
		if got := sameTitle(titleWords(c.a, nil), titleWords(c.b, nil)); got != c.want {
			t.Errorf("%q and %q name one song: %v", c.a, c.b, got)
		}
	}
}

// TestVideoOfAnEpisode finds the official video of aespa's "Whiplash", which
// YouTube Music lists as an episode of aespa's podcast, as it answered on
// 2026-12-31 (#1875). Its length comes from its own queue (next-episode.json,
// cut to its first two tracks), 191 s, which the song's 184 s allow; a cut of
// it doesn't count. KBS WORLD TV's episode of the song isn't asked about, nor is
// the episode again as the search goes the other way round.
func TestVideoOfAnEpisode(t *testing.T) {
	read := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	answers := map[string][]byte{"Whiplash aespa": read("search-videos-episode.json"), "aespa Whiplash": read("search-videos-episode-artist-first.json")}
	queue := read("next-episode.json")
	song := media.Track{ID: "yt:7Jan-2W-IdY", Title: "Whiplash", Artists: []media.Ref{{Name: "aespa"}}, DurationMs: 184000}
	for _, c := range []struct {
		name, length, artist string
		show, fails, other   bool
		want                 bool
	}{
		{name: "of the song's length", length: "3:11", artist: "aespa", want: true},
		{name: "a cut", length: "1:30", artist: "aespa"},
		{name: "of another artist", length: "3:11", artist: "Someone"},
		// A show named as the artist is, whose episode may talk of the song.
		{name: "of a show", length: "3:11", artist: "aespa", show: true},
		// The search the other way round is made all the same.
		{name: "whose queue doesn't come", length: "3:11", artist: "aespa", fails: true},
		// Another episode in the other search isn't asked about: one a lookup.
		{name: "a cut, and another episode", length: "1:30", artist: "aespa", other: true},
	} {
		var searched []string
		var asked []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Query   string
				VideoID string `json:"videoId"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			switch {
			case body.Query != "":
				searched = append(searched, body.Query)
				if answers[body.Query] == nil { // the title alone, which finds nothing here
					_, _ = w.Write([]byte("{}"))
					return
				}
				answer := bytes.ReplaceAll(answers[body.Query], []byte(`"text":"aespa"`), []byte(`"text":"`+c.artist+`"`))
				if c.other && body.Query == "aespa Whiplash" {
					answer = bytes.ReplaceAll(answer, []byte("jWQx2f-CErU"), []byte("zzzzzzzzzzz"))
				}
				if c.show { // the episode's byline, past its date, names a show
					at := bytes.Index(answer, []byte(`"text":"Oct 21, 2024"`))
					if at < 0 {
						t.Fatal("the answer has no episode of Oct 21, 2024")
					}
					answer = append(answer[:at:at], bytes.Replace(answer[at:], []byte(`"pageType":"MUSIC_PAGE_TYPE_ARTIST"`), []byte(`"pageType":"`+pageTypePodcast+`"`), 1)...)
				}
				_, _ = w.Write(answer)
			case body.VideoID == "7Jan-2W-IdY": // the song's own, which pairs it with none
				_, _ = w.Write([]byte("{}"))
			default:
				asked = append(asked, body.VideoID)
				if c.fails {
					http.Error(w, "busy", http.StatusServiceUnavailable)
					return
				}
				_, _ = w.Write(bytes.Replace(queue, []byte(`"text":"3:11"`), []byte(`"text":"`+c.length+`"`), 1))
			}
		}))
		y := New()
		y.BaseURL = srv.URL
		v, err := y.VideoOf(t.Context(), song)
		srv.Close()
		// The video found plays as one, not as an episode.
		if c.want && (err != nil || v.ID != "yt:jWQx2f-CErU" || v.VideoType != media.VideoOfficial || !v.Video || v.DurationMs != 191000 || v.IsEpisode()) ||
			!c.want && !c.fails && !errors.Is(err, ErrNotFound) || c.fails && (err == nil || errors.Is(err, ErrNotFound)) {
			t.Errorf("%s: %+v, %v", c.name, v, err)
		}
		// Where none is found, the title alone is searched for too: an empty
		// answer is asked for again, past the local search (Here.Search).
		if !c.want && len(slices.Compact(searched)) != 3 {
			t.Errorf("%s: searched %q", c.name, searched)
		}
		want := []string{"jWQx2f-CErU"}
		if c.artist != "aespa" || c.show {
			want = nil
		}
		if !slices.Equal(asked, want) {
			t.Errorf("%s: the queues asked are of %q", c.name, asked)
		}
	}
}

// videoSearches answers a song's "next" with no pairing, and each search for
// videos with the recorded answer of answers named by its query, in testdata:
// asked tells the queries in the order they came.
func videoSearches(t *testing.T, answers map[string]string) (y *Client, asked *[]string) {
	t.Helper()
	var queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Query string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.Query == "" {
			_, _ = w.Write([]byte("{}"))
			return
		}
		queries = append(queries, body.Query)
		name, ok := answers[body.Query]
		if !ok {
			_, _ = w.Write([]byte("{}"))
			return
		}
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Error(err)
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	y = New()
	y.BaseURL = srv.URL
	return y, &queries
}

// TestVideoOfNearestOfBothSearches takes the music video of "Unspecial" over
// its live clip, as YouTube Music answered on 2026-12-31 (#1892): both are its
// official videos, of its title and artist, and the first search has only the
// clip, 31 s longer than the song, the second the video, 21 s longer, first.
func TestVideoOfNearestOfBothSearches(t *testing.T) {
	y, asked := videoSearches(t, map[string]string{
		"Unspecial TAEYEON": "search-videos-unspecial.json",
		"TAEYEON Unspecial": "search-videos-unspecial-artist-first.json",
	})
	song := media.Track{ID: "yt:song-unspec", Title: "Unspecial", Artists: []media.Ref{{Name: "TAEYEON"}}, DurationMs: 198000}
	v, err := y.VideoOf(t.Context(), song)
	if err != nil || v.ID != "yt:facbcD1b2B4" {
		t.Errorf("the video of Unspecial is %q, %v, not its music video", v.ID, err)
	}
	if !slices.Equal(*asked, []string{"Unspecial TAEYEON", "TAEYEON Unspecial"}) {
		t.Errorf("searched %q", *asked)
	}
}

// TestVideoOfTheTitleAlone finds the music video of 離開我的依賴 by searching for
// its title alone, as neither search with its artist has it, as YouTube Music
// answered on 2026-12-31 (#1892): the video's artist is the song's by her page,
// whichever of her names a song gives.
func TestVideoOfTheTitleAlone(t *testing.T) {
	for _, name := range []string{"王艷薇", "Wang Yanwei"} {
		y, asked := videoSearches(t, map[string]string{
			"離開我的依賴 " + name: "search-videos-yibai.json",
			name + " 離開我的依賴": "search-videos-yibai.json",
			"離開我的依賴":         "search-videos-yibai-title.json",
		})
		song := media.Track{ID: "yt:RFNRzN3jDmk", Title: "離開我的依賴", Artists: []media.Ref{{ID: "yt:UCxulLJIryC9xc3BheiPfSNw", Name: name}}, DurationMs: 234000}
		v, err := y.VideoOf(t.Context(), song)
		if err != nil || v.ID != "yt:p13tH7Etlzc" {
			t.Errorf("%s: the video is %q, %v", name, v.ID, err)
		}
		if len(*asked) != 3 || (*asked)[2] != "離開我的依賴" {
			t.Errorf("%s: searched %q", name, *asked)
		}
	}
	// Two artists of other names and of other pages aren't one.
	if sharesArtist([]media.Ref{{ID: "yt:a", Name: "Someone"}}, []media.Ref{{ID: "yt:b", Name: "Other"}}) {
		t.Error("two artists of other names and pages are one")
	}
}

// TestMatchVideoMostPlayed takes, of the official videos much longer than the
// song, the most played, as a music video is played more than its clip or cut,
// and of those played as much, the nearest the song's length (#1892).
func TestMatchVideoMostPlayed(t *testing.T) {
	s := media.Track{ID: "yt:s", Title: "Love wins all", Artists: []media.Ref{{Name: "IU"}}, DurationMs: 272000}
	video := func(id string, secs int, plays int64) media.Track {
		return media.Track{ID: "yt:" + id, Title: "Love wins all", Artists: []media.Ref{{Name: "IU"}}, DurationMs: secs * 1000, Video: true, VideoType: media.VideoOfficial, Plays: plays}
	}
	mv, clip := video("mv", 323, 90_000_000), video("clip", 300, 2_000_000)
	for _, order := range [][]media.Track{{mv, clip}, {clip, mv}} {
		if got, ok := MatchVideo(s, order); !ok || got.ID != "yt:mv" {
			t.Errorf("of %s and %s, %q", order[0].ID, order[1].ID, got.ID)
		}
	}
	far, near := video("far", 330, 0), video("near", 300, 0)
	if got, _ := MatchVideo(s, []media.Track{far, near}); got.ID != "yt:near" {
		t.Errorf("of two played as much, %q, not the nearer", got.ID)
	}
}
