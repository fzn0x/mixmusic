package youtube

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/fzn0x/mixmusic/internal/media"
)

// VideoOf finds the official music video of a song, the picture the now
// playing page may show over it (#686): first by YouTube Music's own
// pairing, the counterpart of the song in its "next" answer, then by a
// search of videos for the song's title and artist, of which the one
// MatchVideo takes, and then for its artist and title: a search may leave the
// official video out one way round and have it first the other (#1855). A
// video of about the song's length counts at once; a much longer one only once
// both searches were made, the most played of them (#1892). Where neither has
// one, an episode of the song's artist of the song's title may be it, as
// YouTube Music lists some artists' videos (episodeVideo), and then a search
// for the title alone, which may list a video the others leave out. It returns
// ErrNotFound when the song has none, or the error of an episode's queue that
// didn't come, where nothing else was found.
//
// Both ways use YouTube Music's own app API, which Google doesn't document.
// If its answers change or lack what is read here, the song has no video:
// nothing fails loudly.
func (c *Client) VideoOf(ctx context.Context, song media.Track) (media.Track, error) {
	source, videoID, err := media.ParseID(song.ID)
	if err != nil || source != media.SourceYouTube {
		return media.Track{}, ErrNotFound
	}
	n, err := c.call(ctx, "next", map[string]any{
		"videoId":                       videoID,
		"playlistId":                    "RDAMVM" + videoID,
		"isAudioOnly":                   true,
		"enablePersistentPlaylistPanel": true,
		"tunerSettingValue":             "AUTOMIX_SETTING_NORMAL",
	}, nil)
	if err != nil {
		return media.Track{}, err
	}
	if v, ok := parseCounterpart(n, videoID); ok {
		return v, nil
	}
	if song.Title == "" || len(song.Artists) == 0 {
		return media.Track{}, ErrNotFound
	}
	asked := map[string]bool{} // the episodes asked about (episodeVideo)
	var episodeErr error
	// A video much longer than the song, as a live clip with its talk, is
	// taken only once both searches were made: the other may have one nearer
	// the song's length, as the music video of "Unspecial" is (#1892). The title
	// alone is searched for where neither has a video: an answer may leave the
	// video out for both, as for 離開我的依賴.
	var longer media.Track
	for i, query := range []string{song.Title + " " + song.ArtistNames(), song.ArtistNames() + " " + song.Title, song.Title} {
		if i == 2 && longer.ID != "" {
			break
		}
		items, err := Here{c}.Search(ctx, query, FilterVideos)
		if err != nil {
			return media.Track{}, err
		}
		var found []media.Track
		for _, it := range items {
			if it.Track != nil {
				found = append(found, *it.Track)
			}
		}
		if v, near, ok := matchVideo(song, found); ok {
			if near {
				return v, nil
			}
			if longer.ID == "" || moreLikely(v, longer) {
				longer = v
			}
			continue
		}
		// An episode's queue that didn't come leaves the next search to make,
		// which may have the video: its error tells only where none has.
		v, ok, err := c.episodeVideo(ctx, song, found, asked)
		if ok {
			return v, nil
		}
		if err != nil {
			episodeErr = err
		}
	}
	if longer.ID != "" {
		return longer, nil
	}
	if episodeErr != nil {
		return media.Track{}, episodeErr
	}
	return media.Track{}, ErrNotFound
}

// episodeVideo finds the official music video of song among tracks, the answer
// of a search of videos, where YouTube Music lists it as a podcast episode of
// the song's artist, as it lists aespa's (#1875): an episode of an artist of the
// song, whose title is the song's. A search gives an episode no length: its
// own queue tells it, which MatchVideo then holds to the song's, so a cut or a
// film of the same name doesn't count. An episode of a show, whose row names
// the show where an artist's names the artist, isn't one: a show may be named
// as the artist is. Only one episode is asked about in a lookup: asked holds
// those that were. ok is false where it isn't the video.
func (c *Client) episodeVideo(ctx context.Context, song media.Track, tracks []media.Track, asked map[string]bool) (v media.Track, ok bool, err error) {
	want := titleWords(song.Title, song.Artists)
	for _, t := range tracks {
		if t.VideoType != videoTypeEpisode || t.Episode != nil && t.Episode.Show.Name != "" ||
			!sharesArtist(song.Artists, t.Artists) || !sameTitle(titleWords(t.Title, song.Artists), want) {
			continue
		}
		if len(asked) > 0 {
			return media.Track{}, false, nil
		}
		asked[t.ID] = true
		_, videoID, err := media.ParseID(t.ID)
		if err != nil {
			return media.Track{}, false, nil
		}
		queue, err := c.Radio(ctx, videoID)
		if err != nil {
			return media.Track{}, false, err
		}
		if len(queue) == 0 || queue[0].ID != t.ID || queue[0].DurationMs <= 0 {
			return media.Track{}, false, nil
		}
		// It plays as the official video it is, not as an episode: with its
		// lyrics, scrobbled and counted, at the song's speed.
		t.DurationMs, t.VideoType, t.Video, t.Episode = queue[0].DurationMs, media.VideoOfficial, true, nil
		v, ok = MatchVideo(song, []media.Track{t})
		return v, ok, nil
	}
	return media.Track{}, false, nil
}

// parseCounterpart reads the official music video that a "next" answer
// pairs with the song videoID: the counterpart of the queue's first track,
// when that is the song. No recorded answer holds one yet: signed out, the
// answer has none (testdata/next-song-signed-out.json), and the shape read
// here, playlistPanelVideoWrapperRenderer.counterpart, is the one the
// answer gives a music video's song (parseQueue).
func parseCounterpart(n node, videoID string) (media.Track, bool) {
	tabs := watchNextTabs(n)
	if len(tabs) == 0 {
		return media.Track{}, false
	}
	panel := tabs[0].get("tabRenderer", "content", "musicQueueRenderer", "content", "playlistPanelRenderer")
	first := panel.get("contents", 0, "playlistPanelVideoWrapperRenderer")
	if first.get("primaryRenderer", "playlistPanelVideoRenderer", "videoId").str() != videoID {
		return media.Track{}, false
	}
	for _, cp := range first.get("counterpart").list() {
		v, ok := parsePanelVideo(cp.get("counterpartRenderer", "playlistPanelVideoRenderer"))
		if ok && v.VideoType == media.VideoOfficial && v.ID != media.ID(media.SourceYouTube, videoID) {
			return v, true
		}
	}
	return media.Track{}, false
}

// The lengths a video may have beside its song's: up to videoShorter seconds
// less, as one much shorter is cut, and up to videoTimes the song's, as many
// open, stop or end with scenes the song lacks (#1855). One no more than
// videoLonger seconds longer comes before those.
const (
	videoShorter = 5
	videoLonger  = 20
	videoTimes   = 3
)

// MatchVideo picks the official music video of song among tracks, the
// answer of a search of videos: one of an artist of the song, whose title
// is the song's once the artists' names and words like official, video, HD
// and 4K are set aside, and whose length is one a video of the song may have:
// the first of about the song's length, or else the most played longer one. A lyric
// video, a karaoke, cover, live, remix, slowed, sped up, nightcore, 8D or loop
// version, or an upload of hours, has other words in its title or another
// length, so it is left out, unless the song is one itself. Only videos
// YouTube Music calls official count.
func MatchVideo(song media.Track, tracks []media.Track) (media.Track, bool) {
	v, _, ok := matchVideo(song, tracks)
	return v, ok
}

// matchVideo is MatchVideo, and near tells whether the video is of about the
// song's length: no more than videoLonger seconds longer. Of the longer ones,
// the most played counts, the nearest the song's length of those played as
// much: YouTube Music gives a music video and its live clip the same title
// (#1892).
func matchVideo(song media.Track, tracks []media.Track) (v media.Track, near, ok bool) {
	if song.DurationMs <= 0 || len(song.Artists) == 0 {
		return media.Track{}, false, false
	}
	want := titleWords(song.Title, song.Artists)
	if len(want) == 0 {
		return media.Track{}, false, false
	}
	for _, t := range tracks {
		d := t.DurationMs - song.DurationMs
		switch {
		case t.VideoType != media.VideoOfficial, t.ID == song.ID,
			d < -videoShorter*1000, t.DurationMs > videoTimes*song.DurationMs,
			!sharesArtist(song.Artists, t.Artists),
			!sameTitle(titleWords(t.Title, song.Artists), want):
			continue
		case d <= videoLonger*1000:
			return t, true, true
		case !ok || moreLikely(t, v):
			v, ok = t, true
		}
	}
	return v, false, ok
}

// moreLikely reports whether a, a video longer than its song by more than
// videoLonger, is more likely its music video than b: the more played, as a
// music video is played more than a clip or a cut of it, then the one nearer
// the song's length (#1892).
func moreLikely(a, b media.Track) bool {
	if a.Plays != b.Plays {
		return a.Plays > b.Plays
	}
	return a.DurationMs < b.DurationMs
}

// sharesArtist reports whether a and b have an artist of the same name, or of
// the same page: YouTube Music names one artist in more than one way, as
// 王艷薇 and Wang Yanwei (#1892).
func sharesArtist(a, b []media.Ref) bool {
	for _, x := range a {
		for _, y := range b {
			if strings.EqualFold(strings.TrimSpace(x.Name), strings.TrimSpace(y.Name)) && x.Name != "" || x.ID != "" && x.ID == y.ID {
				return true
			}
		}
	}
	return false
}

// featured is a "(feat. …)" part of a title, or a "feat. …" up to its next
// part, in brackets or past a dash or a bar.
var featured = regexp.MustCompile(`(?i)[(\[]\s*(feat|ft|featuring|with)\b[^)\]]*[)\]]|\s(feat|ft|featuring)\b([^\s(\[]|\s+[^\s(\[\-–—|])*`)

// remastered is the year of a remaster in a title, with its word: a song's
// title has it, "Remastered 2011", where its video's seldom does.
var remastered = regexp.MustCompile(`(?i)\b((19|20)\d\d\s+(digital\s+)?remaster(ed)?|remaster(ed)?\s+(in\s+)?(19|20)\d\d)\b`)

// cleanTitle is a title without what featured and remastered name, and with
// "M/V" as MV.
func cleanTitle(title string) string {
	title = remastered.ReplaceAllString(featured.ReplaceAllString(title, " "), " ")
	return strings.NewReplacer("M/V", "MV", "m/v", "mv").Replace(title)
}

// videoNoise are the words a video's title adds to its song's.
var videoNoise = map[string]bool{
	"official": true, "video": true, "music": true, "mv": true, "hd": true, "hq": true,
	"4k": true, "8k": true, "1080p": true, "2160p": true, "remastered": true, "remaster": true,
}

// sameTitle reports whether a and b, the words of two titles (titleWords), name
// the same song: they are the same words, or one title names it in two scripts,
// as "뚜두뚜두 (DDU-DU DDU-DU)" does, and the other's words are those it has in
// one of them (#1875). The other half may not open with a word of a version or
// of a kind of video, as "밤편지 (Live)" or "Whiplash 라이브" do (versionWords):
// one that ends with it, as "살아가는 이유 (Reason To Live)", is a translation.
func sameTitle(a, b []string) bool {
	if slices.Equal(a, b) {
		return true
	}
	for _, two := range [][2][]string{{a, b}, {b, a}} {
		halves := scriptHalves(two[0])
		for i, half := range halves {
			if slices.Equal(half, two[1]) && !versionWord(halves[1-i][0]) {
				return true
			}
		}
	}
	return false
}

// versionWords name a version of a song or a kind of video, in Latin letters
// and in other scripts: a live take, a remix, a cover, the lyrics, a dance, a
// stage, a fan's camera, a teaser, another language's version.
var versionWords = []string{
	"live", "remix", "mix", "ver", "version", "acoustic", "lyric", "lyrics", "cover", "karaoke",
	"inst", "instrumental", "sped", "slowed", "practice", "performance", "clip", "stage", "teaser",
	"edit", "demo", "unplugged", "english", "japanese", "chinese", "korean", "dance", "choreography",
	"라이브", "커버", "가사", "안무", "무대", "직캠", "리믹스", "버전", "어쿠스틱", "반주", "티저", "댄스",
	"ライブ", "歌詞", "カバー", "リミックス", "バージョン", "ダンス", "ティザー", "カラオケ",
	"中字", "歌词", "現場", "现场", "伴奏", "翻唱", "版",
	"кавер", "ремикс", "версия", "лайв", "живое",
}

// versionWord reports whether w, a word of a title, names a version or a kind of
// video (versionWords): a Latin one as the whole word, or in a word of another
// script, as "日本語ver"; another as the word, or as its start or its end, as
// Korean joins words, "라이브클립": not in its middle, as "나가사키" has "가사".
func versionWord(w string) bool {
	for _, v := range versionWords {
		switch {
		case !latinWord(v):
			if strings.HasPrefix(w, v) || strings.HasSuffix(w, v) {
				return true
			}
		case !latinWord(w):
			if strings.Contains(w, v) {
				return true
			}
		case w == v:
			return true
		}
	}
	return false
}

// scriptHalves are the two halves of the words of a title in two scripts, the
// Latin one and the other: nil for words in one script, or in more than two
// runs of them, where a word of the other script is more than another name.
func scriptHalves(words []string) [][]string {
	var runs [][]string
	for i, w := range words {
		if i == 0 || latinWord(w) != latinWord(words[i-1]) {
			runs = append(runs, nil)
		}
		runs[len(runs)-1] = append(runs[len(runs)-1], w)
	}
	if len(runs) != 2 {
		return nil
	}
	return runs
}

// latinWord reports whether every letter of w is a Latin one: a word of digits
// alone is too.
func latinWord(w string) bool {
	for _, r := range w {
		if unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) {
			return false
		}
	}
	return true
}

// titleWords returns the words of a title, lowercase, without what cleanTitle
// leaves out, the names of artists and videoNoise: the artists'
// names go unless that leaves nothing, as a song named for its artist.
func titleWords(title string, artists []media.Ref) []string {
	words := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	all := words(cleanTitle(title))
	rest := all
	for _, a := range artists {
		name := words(a.Name)
		for i := 0; len(name) > 0 && i+len(name) <= len(rest); {
			if slices.Equal(rest[i:i+len(name)], name) {
				rest = slices.Concat(rest[:i], rest[i+len(name):])
				continue
			}
			i++
		}
	}
	if len(rest) == 0 {
		rest = all
	}
	out := rest[:0:0]
	for _, w := range rest {
		if !videoNoise[w] {
			out = append(out, w)
		}
	}
	return out
}
