// Package match finds a Spotify track's recording on YouTube Music, so
// that Spotify tracks play through MixMusic's own player, with its
// equalizer, crossfade and visualizer, and without Spotify Premium.
package match

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/romanize"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// threshold is the lowest score of a match MixMusic plays.
const threshold = 0.6

// ErrNoMatch is returned when YouTube Music has no recording close enough.
var ErrNoMatch = errors.New("no matching recording found on YouTube Music")

// ErrLocal is returned for a track of the user's own, on their computer or
// their music server, which is never looked for on YouTube Music: MixMusic
// plays it from its file, or from the server.
var ErrLocal = errors.New("a track of your own isn't looked for on YouTube Music")

// Searcher searches YouTube Music.
type Searcher interface {
	Search(ctx context.Context, query string, filter youtube.Filter) ([]media.Item, error)
}

// Matcher matches tracks, remembering the matches it found.
type Matcher struct {
	YouTube Searcher
	// Known keeps the matches found, by the ID of the matched track.
	Known *store.File[map[string]media.Track]

	mu       sync.Mutex
	inflight map[string]*finding
	// passing are the matches of searches that failed in part, by the ID of
	// the matched track: they stand until MixMusic closes, for a track to
	// keep its recording as it plays, and aren't kept in Known. changes
	// counts what happened to them.
	passing map[string]media.Track
	changes uint64
}

// finding is a search under way for a track, which others that ask for it
// wait on: once done is closed, it holds what it found, or why it failed.
// left is set when whoever began it stopped wanting it, which says nothing
// of the track: those who wait search on.
type finding struct {
	done  chan struct{}
	found media.Track
	err   error
	left  bool
}

// New returns a matcher searching yt and remembering matches in known.
func New(yt Searcher, known *store.File[map[string]media.Track]) *Matcher {
	return &Matcher{YouTube: yt, Known: known, inflight: map[string]*finding{}, passing: map[string]media.Track{}}
}

// Match returns the YouTube Music track of the same recording as t.
func (m *Matcher) Match(ctx context.Context, t media.Track) (media.Track, error) {
	switch {
	case t.Source == media.SourceYouTube:
		return t, nil
	case media.Owned(t.Source):
		return media.Track{}, ErrLocal
	}
	for {
		if found, ok := m.known(t); ok {
			return found, nil
		}
		// One search per track, however many ask at once.
		m.mu.Lock()
		f, running := m.inflight[t.ID]
		if !running {
			f = &finding{done: make(chan struct{})}
			m.inflight[t.ID] = f
		}
		m.mu.Unlock()
		if !running {
			return m.find(ctx, t, f)
		}
		select {
		case <-f.done:
			if !f.left {
				return f.found, f.err
			}
		case <-ctx.Done():
			return media.Track{}, ctx.Err()
		}
	}
}

// find searches for t, remembers what it found, and tells those who wait
// on f.
func (m *Matcher) find(ctx context.Context, t media.Track, f *finding) (media.Track, error) {
	defer func() {
		m.mu.Lock()
		delete(m.inflight, t.ID)
		m.mu.Unlock()
		close(f.done)
	}()
	found, whole, err := m.search(ctx, t)
	if err == nil && !whole {
		// Cut short as it was no longer wanted, it may have missed the
		// closest match.
		err = ctx.Err()
	}
	if err != nil {
		f.err, f.left = err, ctx.Err() != nil
		return media.Track{}, err
	}
	f.found = found
	switch {
	case m.Known == nil:
	case !whole:
		m.mu.Lock()
		m.passing[t.ID] = found
		m.changes++
		m.mu.Unlock()
	default:
		m.Known.Update(func(known *map[string]media.Track) error {
			if *known == nil {
				*known = map[string]media.Track{}
			}
			(*known)[t.ID] = found
			return nil
		})
	}
	return found, nil
}

// Version counts the changes to the matches Matched tells of.
func (m *Matcher) Version() uint64 {
	if m.Known == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.Known.Version() + m.changes
}

// Forget drops the match of a track, for when the user says it is wrong.
func (m *Matcher) Forget(trackID string) error {
	if m.Known == nil {
		return nil
	}
	m.mu.Lock()
	if _, ok := m.passing[trackID]; ok {
		delete(m.passing, trackID)
		m.changes++
	}
	m.mu.Unlock()
	return m.Known.Update(func(known *map[string]media.Track) error {
		delete(*known, trackID)
		return nil
	})
}

// Matched returns the YouTube Music track matched to t without searching:
// t itself for a YouTube Music track, the match found before for others,
// if any.
func (m *Matcher) Matched(t media.Track) (media.Track, bool) {
	switch {
	case t.Source == media.SourceYouTube:
		return t, true
	case media.Owned(t.Source):
		return media.Track{}, false
	}
	return m.known(t)
}

// known returns the match remembered of t, unless it is another song, or
// another artist's, which MixMusic up to 0.5.17 took for it (#1576, #1751, #1907).
func (m *Matcher) known(t media.Track) (media.Track, bool) {
	if m.Known == nil {
		return media.Track{}, false
	}
	if found, ok := m.Known.Get()[t.ID]; ok && !another(t, found) {
		return found, true
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	found, ok := m.passing[t.ID]
	return found, ok
}

// search looks for t among songs, then among videos. A clean track whose
// closest song is explicit looks among the videos too, for a clean one,
// and takes the explicit song when there is none (#583). whole is false when
// one of the two searches it made failed: it may have held a closer match, so
// this one isn't to be remembered. Without a match either, the failure is the
// error, not ErrNoMatch.
func (m *Matcher) search(ctx context.Context, t media.Track) (match media.Track, whole bool, err error) {
	query := t.Title
	if len(t.Artists) > 0 {
		query += " " + t.Artists[0].Name
	}
	var errs []error
	var explicit media.Track
	found := false
	for _, filter := range []youtube.Filter{youtube.FilterSongs, youtube.FilterVideos} {
		items, err := m.YouTube.Search(ctx, query, filter)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		best, ok := Best(t, items)
		switch {
		case !ok:
		case t.Explicit || !best.Explicit:
			return best, len(errs) == 0, nil
		case !found:
			explicit, found = best, true
		}
	}
	if found {
		return explicit, len(errs) == 0, nil
	}
	if len(errs) > 0 {
		return media.Track{}, false, errors.Join(errs...)
	}
	return media.Track{}, true, ErrNoMatch
}

// Best returns the candidate closest to t, if one is close enough: of two
// alike, the one marked explicit, or clean, as t is (Score). Another song, or
// another artist's, is none (another).
func Best(t media.Track, candidates []media.Item) (media.Track, bool) {
	var best media.Track
	bestScore := 0.0
	for _, c := range candidates {
		if c.Kind != media.ItemTrack || another(t, *c.Track) {
			continue
		}
		if s := Score(t, *c.Track); s > bestScore {
			best, bestScore = *c.Track, s
		}
	}
	return best, bestScore >= threshold
}

// another tells that found is another recording than t, however close they
// score.
func another(t, found media.Track) bool { return anotherSong(t, found) || anotherArtist(t, found) }

// titleFiller are English articles, prepositions, conjunctions and basic
// verbs that unrelated titles share ("in the dark" and "One Day The Only
// Butterflies Left Will Be In Your Chest ..."), ignored when a title has
// other words (#1907).
var titleFiller = map[string]bool{
	"a": true, "an": true, "the": true,
	"and": true, "or": true,
	"in": true, "on": true, "at": true, "to": true, "of": true,
	"for": true, "by": true, "with": true, "from": true, "as": true,
	"is": true, "be": true,
}

// titleOwnWords are the words of a title without English filler words,
// unless it has no others.
func titleOwnWords(ws []string) []string {
	if own := slices.DeleteFunc(slices.Clone(ws), func(w string) bool { return titleFiller[w] }); len(own) > 0 {
		return own
	}
	return ws
}

// allFiller reports whether ws is non-empty and holds only English filler
// words.
func allFiller(ws []string) bool {
	return len(ws) > 0 && !slices.ContainsFunc(ws, func(w string) bool { return !titleFiller[w] })
}

// dashSep splits "A - B" segments separated by a hyphen, en dash, or em dash.
var dashSep = regexp.MustCompile(`\s+[-–—]\s+`)

// tagRefines reports whether small is a shorter version tag whose words all
// appear in big without adding another version word ("(Live)" inside
// "(Live at Wembley Arena)", not "(Live)" inside "(Live Acoustic)" or
// "(Live Sessions)").
func tagRefines(small, big string) bool {
	sWords, bWords := words(small), words(big)
	if len(sWords) == 0 || len(sWords) >= len(bWords) || allFiller(sWords) || !holds(bWords, sWords) {
		return false
	}
	return !slices.ContainsFunc(bWords, func(w string) bool {
		return !slices.Contains(sWords, w) && (versionWord.MatchString(w) || slices.Contains(versionWords, w))
	})
}

// simplifyBrackets drops extra bracketed tags from big and shortens tags that
// refine a tag in small, returning false when small's tags cannot be matched
// or simplifying would empty big.
func simplifyBrackets(small, big string) (string, bool) {
	sLocs := bracketed.FindAllStringIndex(small, -1)
	bLocs := bracketed.FindAllStringIndex(big, -1)
	if len(sLocs) > len(bLocs) {
		return "", false
	}
	matched := make([]string, len(bLocs))
	used := make([]bool, len(bLocs))
	sMatched := make([]bool, len(sLocs))
	for si, sl := range sLocs {
		sTag := small[sl[0]:sl[1]]
		sKey := normalize(sTag)
		for bi, bl := range bLocs {
			if !used[bi] && normalize(big[bl[0]:bl[1]]) == sKey {
				used[bi], sMatched[si], matched[bi] = true, true, sTag
				break
			}
		}
	}
	for si, sl := range sLocs {
		if sMatched[si] {
			continue
		}
		sTag := small[sl[0]:sl[1]]
		for bi, bl := range bLocs {
			if !used[bi] && tagRefines(sTag, big[bl[0]:bl[1]]) {
				used[bi], sMatched[si], matched[bi] = true, true, sTag
				break
			}
		}
	}
	if slices.Contains(sMatched, false) {
		return "", false
	}
	var out strings.Builder
	pos := 0
	for bi, bl := range bLocs {
		out.WriteString(big[pos:bl[0]])
		if used[bi] {
			bTag := big[bl[0]:bl[1]]
			ws := bTag[:len(bTag)-len(strings.TrimLeftFunc(bTag, unicode.IsSpace))]
			out.WriteString(ws)
			out.WriteString(strings.TrimSpace(matched[bi]))
		}
		pos = bl[1]
	}
	out.WriteString(big[pos:])
	res := out.String()
	if strings.TrimSpace(res) == "" {
		return big, false
	}
	return res, true
}

// dropExtraBrackets removes extra bracketed tags and shortens refined version
// tags on the side whose brackets expand the other's, leaving a side untouched
// if stripping would empty it.
func dropExtraBrackets(a, b string) (string, string) {
	if out, ok := simplifyBrackets(a, b); ok && out != b {
		return a, out
	}
	if out, ok := simplifyBrackets(b, a); ok && out != a {
		return out, b
	}
	return a, b
}

// titlePairWords returns the words to compare for aClean and bClean,
// normalizing credited video artist prefixes before checking filler words and
// stripping extra bracketed tags from the other side when one side holds only
// filler words ("ON" vs "ON (Live)", BTS "ON" Official MV).
func titlePairWords(t, found media.Track, aClean, bClean, aMain, bMain string, split func(string) []string) ([]string, []string) {
	a := split(aClean)
	b := stripLongArtist(t, found, a, split(bClean), split)
	if allFiller(a) {
		if m := stripLongArtist(t, found, a, split(bMain), split); len(m) > 0 {
			b = m
		}
	} else if allFiller(b) {
		if m := split(aMain); len(m) > 0 {
			a = m
		}
	}
	return a, b
}

// titleMinSim is the lower of the full-word and non-filler-word similarity.
func titleMinSim(a, b []string) float64 {
	return min(similarity(a, b), similarity(titleOwnWords(a), titleOwnWords(b)))
}

// longMinSim is the lower of the full-word and non-filler-word share of the
// longer list.
func longMinSim(a, b []string) float64 {
	return min(longSimilarity(a, b), longSimilarity(titleOwnWords(a), titleOwnWords(b)))
}

// knownLengthsClose reports whether both durations are known and within ms.
func knownLengthsClose(a, b media.Track, ms int) bool {
	return a.DurationMs > 0 && b.DurationMs > 0 && apart(a, b) <= ms
}

// versionSuffixTerms are words that mark a version or upload suffix after a
// dash, used to avoid stripping a self-titled song name ("Bad Company - Live").
var versionSuffixTerms = map[string]bool{
	"live": true, "acoustic": true, "remix": true, "mix": true, "demo": true,
	"unplugged": true, "instrumental": true, "karaoke": true, "cover": true,
	"extended": true, "orchestral": true, "piano": true, "slowed": true,
	"sped": true, "speed": true, "nightcore": true, "acapella": true,
	"cappella": true, "reprise": true, "rework": true, "bootleg": true,
	"symphonic": true, "stripped": true, "session": true, "sessions": true,
	"edit": true, "version": true, "ver": true, "remaster": true,
	"remastered": true, "mono": true, "stereo": true, "radio": true,
	"single": true, "album": true, "explicit": true, "clean": true,
	"bonus": true, "from": true, "official": true, "audio": true,
	"video": true, "lyric": true, "lyrics": true, "visualizer": true,
	"visualiser": true, "mv": true,
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// isVersionSuffix reports whether s describes a version or release suffix
// rather than another song title.
func isVersionSuffix(s string) bool {
	core := strings.TrimSpace(bracketed.ReplaceAllString(s, ""))
	if core == "" {
		return true
	}
	ws := words(core)
	if len(ws) == 0 {
		return true
	}
	if len(ws) >= 2 && ((ws[0] == "live" && (ws[1] == "at" || ws[1] == "in" || ws[1] == "from")) ||
		(ws[0] == "recorded" && (ws[1] == "at" || ws[1] == "in"))) {
		return true
	}
	hasTerm := false
	for _, w := range ws {
		switch {
		case versionSuffixTerms[w]:
			hasTerm = true
		case titleFiller[w] || allDigits(w):
		default:
			return false
		}
	}
	return hasTerm
}

// uploadLabel matches unbracketed upload metadata on videos, such as
// "Official Music Video", "Lyric Video", "M/V", or "MV".
var uploadLabel = regexp.MustCompile(`(?i)\b(?:official\s+(?:music\s+|lyric[s]?\s+|live\s+|performance\s+|hd\s+|4k\s+)?(?:video|audio|visuali[sz]er|lyrics?|m/v|mv)|(?:music|lyric[s]?|performance)\s+video|visuali[sz]er|m/v|mv)(?:\s+(?:hd|4k|hq))?\b`)

// stripUploadLabels removes unbracketed upload labels from s unless ref
// already holds all words of the label, leaving s untouched if emptying it.
func stripUploadLabels(ref, s string) string {
	refWords := words(ref)
	out := uploadLabel.ReplaceAllStringFunc(s, func(m string) string {
		if holds(refWords, words(m)) {
			return m
		}
		return ""
	})
	if strings.TrimSpace(out) != "" {
		return out
	}
	return s
}

func countSubslice(haystack, needle []string) int {
	if len(needle) == 0 || len(needle) > len(haystack) {
		return 0
	}
	n := 0
	for i := 0; i <= len(haystack)-len(needle); {
		if slices.Equal(haystack[i:i+len(needle)], needle) {
			n++
			i += len(needle)
		} else {
			i++
		}
	}
	return n
}

// stripLongArtist removes leading or trailing credited artist names (and
// trailing "by <artist>") from a video's bWords for the longer-title guard
// when they occur more times than in aWords, never removing loose individual
// words or trailing single-word names without "by".
func stripLongArtist(t, found media.Track, aWords, bWords []string, split func(string) []string) []string {
	if !found.Video || len(t.Artists) == 0 {
		return bWords
	}
	seen := map[string]bool{}
	var names [][]string
	add := func(s string) {
		ws := split(s)
		if len(ws) == 0 {
			return
		}
		key := strings.Join(ws, "\x00")
		if seen[key] {
			return
		}
		seen[key] = true
		names = append(names, ws)
	}
	for _, a := range t.Artists {
		add(a.Name)
		for _, part := range creditedNames(a.Name) {
			add(part)
		}
	}
	slices.SortFunc(names, func(x, y []string) int { return len(y) - len(x) })
	for {
		changed := false
		for _, aw := range names {
			if countSubslice(bWords, aw) <= countSubslice(aWords, aw) {
				continue
			}
			switch {
			case len(bWords) > len(aw) && slices.Equal(bWords[:len(aw)], aw):
				bWords = bWords[len(aw):]
				changed = true
			case len(bWords) > len(aw)+1 && bWords[len(bWords)-len(aw)-1] == "by" && slices.Equal(bWords[len(bWords)-len(aw):], aw):
				bWords = bWords[:len(bWords)-len(aw)-1]
				changed = true
			case len(aw) > 1 && len(bWords) > len(aw) && slices.Equal(bWords[len(bWords)-len(aw):], aw):
				bWords = bWords[:len(bWords)-len(aw)]
				changed = true
			}
			if changed {
				break
			}
		}
		if !changed {
			return bWords
		}
	}
}

// stripArtist drops a leading or trailing dash-separated segment from title
// when it names one of t's artists, for videos and tracks credited to them,
// keeping a self-titled segment before or after a version suffix.
func stripArtist(t, found media.Track, title string) string {
	if len(t.Artists) == 0 || (!found.Video && !credits(t, found)) {
		return title
	}
	parts := dashSep.Split(title, -1)
	if len(parts) < 2 {
		return title
	}
	wantKey := strings.Join(titleParts(t.Title), "")
	sameAsTitle := func(seg string) bool {
		return wantKey != "" && strings.Join(titleParts(seg), "") == wantKey
	}
	namesArtist := func(seg string) bool {
		return slices.ContainsFunc(t.Artists, func(a media.Ref) bool { return sameName(seg, a.Name) })
	}
	if namesArtist(parts[0]) && !(sameAsTitle(parts[0]) && isVersionSuffix(strings.Join(parts[1:], " - "))) {
		parts = parts[1:]
	}
	if len(parts) > 1 && namesArtist(parts[len(parts)-1]) && !(sameAsTitle(parts[len(parts)-1]) && isVersionSuffix(strings.Join(parts[:len(parts)-1], " - "))) {
		parts = parts[:len(parts)-1]
	}
	if joined := strings.Join(parts, " - "); strings.TrimSpace(joined) != "" {
		return joined
	}
	return title
}

// hasExactSegment reports whether any dash-separated segment of title has the
// exact same titleParts as parts, keeping bilingual and subtitled titles intact.
func hasExactSegment(parts []string, title string) bool {
	segs := dashSep.Split(title, -1)
	if len(segs) < 2 {
		return false
	}
	want := strings.Join(parts, "")
	return slices.ContainsFunc(segs, func(seg string) bool {
		return strings.Join(titleParts(seg), "") == want
	})
}

// longSimilarity is the share of the words of the longer list that the other
// has.
func longSimilarity(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	return float64(sharedWords(a, b)) / float64(max(len(a), len(b)))
}

// anotherSong tells that found shares less than half the words of t's
// title (taking the lower of full-word and non-filler-word overlap), or just
// half of them and not its length: the artist's "Blind in Love" for "Love
// Line" (#1576), or "One Day The Only Butterflies Left Will Be In Your
// Chest ..." for "in the dark" (#1907). Score, which takes "Don't" for
// "don" and "t", has "Can't Give Your Heart Away" share half of "Don't Give
// Up" (#1751). A much longer unrelated title is refused too, except for
// bilingual or subtitled dash-separated segments with known lengths within 5
// seconds, extra or refined bracketed tags on one side, upload metadata and
// credited artist names on videos, and user-uploaded videos with known lengths
// within 5 seconds.
func anotherSong(t, found media.Track) bool {
	aClean := CleanTitle(t.Title)
	bClean := stripArtist(t, found, CleanTitle(found.Title))
	aMain, bMain := dropExtraBrackets(aClean, bClean)
	if found.Video {
		bMain = stripUploadLabels(aMain, bMain)
	}
	a, b := titleParts(aClean), titleParts(bClean)
	if len(a) == 0 || len(b) == 0 || strings.Join(a, "") == strings.Join(b, "") {
		return false
	}
	if knownLengthsClose(t, found, 5000) && (hasExactSegment(a, bClean) || hasExactSegment(b, aClean)) {
		return false
	}
	wA, wB := titlePairWords(t, found, aClean, bClean, aMain, bMain, words)
	if similarity(wA, wB) < 0.5 {
		// title < 0.5 forces Score < 0.42 < threshold (0.6).
		return true
	}
	pA, pB := titlePairWords(t, found, aClean, bClean, aMain, bMain, titleParts)
	shared := titleMinSim(pA, pB)
	longA, longB, longSplit := pA, pB, titleParts
	switch {
	case shared < 0.5:
		// A title translated shares no word, not even for Score. The
		// artist's own of the same length is "Italiano" for "L'Italiano".
		if !(titleMinSim(wA, wB) >= 0.5 && credits(t, found) && apart(t, found) <= 2000) {
			return true
		}
		longA, longB, longSplit = wA, wB, words
	case shared == 0.5:
		if apart(t, found) > 5000 {
			return true
		}
	}
	aLong := longSplit(aMain)
	bLong := stripLongArtist(t, found, aLong, longSplit(bMain), longSplit)
	long := max(longMinSim(longA, longB), longMinSim(aLong, bLong))
	if long < 0.5 {
		fanUpload := found.Video && found.VideoType == media.VideoUser
		return !fanUpload || !knownLengthsClose(t, found, 5000)
	}
	return false
}

// anotherArtist tells that found is by none of t's artists: a cover, or
// another song (#1751). Where the artists may be the same under other names,
// it isn't told (otherName), nor where the title and the length are t's, as
// an album's artists are credited in more ways than one; but Chinese
// singers cover a song on its own backing track, and their names compare.
// A video's artist is whoever uploaded it, but an official one's, whose
// title may name the artist too, as "Artist - Song" does.
func anotherArtist(t, found media.Track) bool {
	if len(t.Artists) == 0 || len(found.Artists) == 0 {
		return false
	}
	if found.Video && (found.VideoType != media.VideoOfficial || titleNames(t.Artists, found.Title)) {
		return false
	}
	same := strings.Join(titleParts(t.Title), "") == strings.Join(titleParts(found.Title), "") && apart(t, found) <= 2000
	for _, a := range t.Artists {
		for _, b := range found.Artists {
			if !otherName(a.Name, b.Name) || same && (hanOf(a.Name) == "" || hanOf(b.Name) == "") {
				return false
			}
		}
	}
	return true
}

// titleNames tells that title names one of artists. The video's own artists
// are for otherName: "Future" is in "Future Orchestra" (#1876).
func titleNames(artists []media.Ref, title string) bool {
	title = normalize(title)
	return slices.ContainsFunc(artists, func(a media.Ref) bool {
		name := normalize(a.Name)
		return name != "" && strings.Contains(title, name)
	})
}

// credits tells that one of found's artists has the name of one of t's.
func credits(t, found media.Track) bool {
	return slices.ContainsFunc(t.Artists, func(a media.Ref) bool {
		return slices.ContainsFunc(found.Artists, func(b media.Ref) bool { return sameName(a.Name, b.Name) })
	})
}

// apart is how far apart the durations of a and b are, in milliseconds: 0
// when one is unknown.
func apart(a, b media.Track) int {
	if a.DurationMs == 0 || b.DurationMs == 0 {
		return 0
	}
	return max(a.DurationMs-b.DurationMs, b.DurationMs-a.DurationMs)
}

// sameName tells that a and b name one artist: they share more than half
// the words of the longer, "the" and "and" aside, or differ only in their
// spaces and marks, as AC/DC and ACDC; or one is a name the other credits
// with others, as "Prince" of "Prince & The Revolution". "Future Orchestra"
// adds a word to "Future", and is another artist's (#1876), and "Glenn
// Miller & His Orchestra" and "Duke Ellington & His Orchestra" credit two.
func sameName(a, b string) bool {
	x, y := nameWords(a), nameWords(b)
	if sameWords(x, y) {
		return true
	}
	return slices.ContainsFunc(creditedNames(a), func(p string) bool { return sameWords(nameWords(p), y) }) ||
		slices.ContainsFunc(creditedNames(b), func(q string) bool { return sameWords(x, nameWords(q)) })
}

// sameWords tells that two names, by their words, share more than half the
// words of the longer one, or are the same once their spaces are gone.
func sameWords(x, y []string) bool {
	if len(x) == 0 || len(y) == 0 {
		return false
	}
	if strings.Join(x, "") == strings.Join(y, "") {
		return true
	}
	return 2*sharedWords(x, y) > max(len(x), len(y))
}

// creditedNames are the names that name credits together: "Prince" and "The
// Revolution" of "Prince & The Revolution". A comma may be part of one name,
// as of "Tyler, The Creator", so the names between the other joins count too.
func creditedNames(name string) []string {
	names := append(nameJoins.Split(name, -1), nameJoinsButCommas.Split(name, -1)...)
	return slices.DeleteFunc(names, func(s string) bool { return strings.TrimSpace(s) == "" })
}

// nameJoins are what join the names of a credit: "&", "+", a comma, "and",
// "feat.", "ft.", "featuring", "x", "with" and "vs.", as song.go's joiners
// split a byline; nameJoinsButCommas are those but a comma.
var (
	nameJoins          = regexp.MustCompile(`(?i)\s*[&+,]\s*|\s+(?:and|feat\.?|ft\.?|featuring|x|with|vs\.?)\s+`)
	nameJoinsButCommas = regexp.MustCompile(`(?i)\s*[&+]\s*|\s+(?:and|feat\.?|ft\.?|featuring|x|with|vs\.?)\s+`)
)

// nameWords are the words of an artist's name, without the "the" and "and"
// that many have, unless it has no others.
func nameWords(name string) []string {
	ws := words(name)
	if own := slices.DeleteFunc(slices.Clone(ws), func(w string) bool { return w == "the" || w == "and" }); len(own) > 0 {
		return own
	}
	return ws
}

// otherName tells that a and b name two artists: they aren't alike
// (sameName), and are written in the same script, as the name of one artist
// may be 楊丞琳 or Rainie Yang. Chinese names compare by how they're read,
// which is the same in simplified characters and in traditional ones, 刘 and
// 劉; 群星 are various artists.
func otherName(a, b string) bool {
	if sameName(a, b) {
		return false
	}
	if x, y := hanOf(a), hanOf(b); x != "" && y != "" {
		return !strings.Contains(x+" "+y, "群星") && similarity(words(romanize.Line(x, "zh")), words(romanize.Line(y, "zh"))) <= 0.5
	}
	script := scriptOf(a)
	return script != nil && script == scriptOf(b)
}

// hanOf returns the Chinese characters of a name, "" for a Japanese or a
// Korean one, which has kana or Hangul too: they read theirs otherwise.
func hanOf(name string) string {
	if strings.ContainsFunc(name, func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Hangul) }) {
		return ""
	}
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Han, r) {
			return r
		}
		return -1
	}, name)
}

// scriptOf returns the script all the letters of a name are of, nil when it
// has several, or one names aren't compared in.
func scriptOf(name string) *unicode.RangeTable {
	var script *unicode.RangeTable
	for _, r := range name {
		if !unicode.IsLetter(r) {
			continue
		}
		var of *unicode.RangeTable
		for _, s := range []*unicode.RangeTable{unicode.Latin, unicode.Hangul, unicode.Cyrillic} {
			if unicode.Is(s, r) {
				of = s
			}
		}
		if of == nil || script != nil && script != of {
			return nil
		}
		script = of
	}
	return script
}

// titleParts are the words of a title, "Don't" one of them, not "don" and
// "t", which "Don't Cry" would share with "Don't Give Up".
func titleParts(title string) []string { return words(apostrophes.Replace(CleanTitle(title))) }

var apostrophes = strings.NewReplacer("'", "", "’", "")

// Score rates how likely candidate is the recording of t, from 0 to 1, by
// their titles (using the lower of full-word and non-filler-word overlap),
// artists and durations, whether candidate is a song, and whether it is
// marked explicit as t is.
func Score(t, candidate media.Track) float64 {
	aClean := CleanTitle(t.Title)
	bClean := stripArtist(t, candidate, CleanTitle(candidate.Title))
	aMain, bMain := dropExtraBrackets(aClean, bClean)
	if candidate.Video {
		bMain = stripUploadLabels(aMain, bMain)
	}
	wA, wB := titlePairWords(t, candidate, aClean, bClean, aMain, bMain, words)
	title := titleMinSim(wA, wB)
	aParts, bParts := titleParts(aClean), titleParts(bClean)
	if len(aParts) > 0 && len(bParts) > 0 && knownLengthsClose(t, candidate, 5000) &&
		(hasExactSegment(aParts, bClean) || hasExactSegment(bParts, aClean)) {
		title = 1
	}
	artist := artistScore(t.Artists, candidate)
	duration := durationScore(t.DurationMs, candidate.DurationMs)
	score := 0.45*title + 0.35*artist + 0.2*duration
	if !candidate.Video {
		score += 0.05 // audio tracks are the released recordings
	}
	score = min(score, 1)
	if candidate.Explicit != t.Explicit {
		score *= otherMark // the song's other version, explicit or clean
	}
	if title < 0.5 {
		score *= 0.5 // another song, whoever sings it
	}
	return score
}

// otherMark is what a recording marked explicit keeps of its score when
// the track isn't, or the other way round: of two recordings alike, the
// one marked as the track is goes first (#583).
const otherMark = 0.95

// artistScore rates whether the candidate is by one of the artists, by its
// artists, or failing that its title, as "Artist - Song" videos have it.
func artistScore(artists []media.Ref, candidate media.Track) float64 {
	if len(artists) == 0 {
		return 0.5
	}
	theirs := normalize(candidate.ArtistNames() + " " + candidate.Title)
	best := 0.0
	for _, a := range artists {
		name := normalize(a.Name)
		if name == "" {
			continue
		}
		if strings.Contains(theirs, name) {
			return 1
		}
		best = max(best, similarity(words(name), words(theirs)))
	}
	return best
}

// durationScore rates how close two durations are; 0.5 when one is
// unknown.
func durationScore(a, b int) float64 {
	if a == 0 || b == 0 {
		return 0.5
	}
	d := max(a-b, b-a)
	switch {
	case d <= 2000:
		return 1
	case d <= 5000:
		return 0.8
	case d <= 10000:
		return 0.5
	case d <= 20000:
		return 0.2
	}
	return 0
}

// bracketNoise matches bracketed parts of titles that name a release rather
// than the song: "(Remastered 2011)", "[Official Video]".
var bracketNoise = regexp.MustCompile(`(?i)\s*[(\[][^)\]]*(remaster|version|edit|mono|stereo|deluxe|official|video|audio|lyrics?|visuali[sz]er|feat\.?|ft\.?|with )[^)\]]*[)\]]`)

// dashRelease matches release keywords inside a spaced dash segment:
// "- 2011 Remaster", "- 24-Bit Remaster", "- Radio Edit".
var dashRelease = regexp.MustCompile(`(?i)(remaster|version|edit|mono|stereo)\b`)

func stripRelease(s string, keepVersion bool) string {
	if keepVersion {
		s = bracketNoise.ReplaceAllStringFunc(s, func(part string) string {
			if versionWord.MatchString(part) && !releaseWord.MatchString(part) {
				return part
			}
			return ""
		})
	} else {
		s = bracketNoise.ReplaceAllString(s, "")
	}
	locs := dashSep.FindAllStringIndex(s, -1)
	for i, loc := range locs {
		end := len(s)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		seg := s[loc[1]:end]
		if !dashRelease.MatchString(seg) {
			continue
		}
		if keepVersion && versionWord.MatchString(seg) && !releaseWord.MatchString(seg) {
			continue
		}
		return s[:loc[0]]
	}
	return s
}

// unbracketedFeat matches "feat. Name", "ft. Name", or "featuring Name"
// following a title or artist name, up to the next bracketed part or spaced
// dash or bar separator.
var unbracketedFeat = regexp.MustCompile(`(?i)\s+(?:feat\.?|ft\.?|featuring)\s+[^\s(\[](?:[^\s(\[]|\s+[^\s(\[\-–—|])*`)

// stripFeaturing removes unbracketed featured-artist credits within each
// dash-separated segment so "Artist ft. Guest - Song" keeps "- Song" and
// "Song ft. Guest (Live)" keeps "(Live)", without erasing a title or segment.
func stripFeaturing(s string) string {
	locs := dashSep.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		if out := unbracketedFeat.ReplaceAllString(s, ""); strings.TrimSpace(out) != "" {
			return out
		}
		return s
	}
	var b strings.Builder
	start := 0
	for _, loc := range locs {
		seg := s[start:loc[0]]
		if out := unbracketedFeat.ReplaceAllString(seg, ""); strings.TrimSpace(out) != "" {
			seg = out
		}
		b.WriteString(seg)
		b.WriteString(s[loc[0]:loc[1]])
		start = loc[1]
	}
	seg := s[start:]
	if out := unbracketedFeat.ReplaceAllString(seg, ""); strings.TrimSpace(out) != "" {
		seg = out
	}
	b.WriteString(seg)
	return b.String()
}

// CleanTitle removes from a title what names the release rather than the
// song, such as "(Remastered 2011)", "[Official Video]", or "ft. Guest".
func CleanTitle(s string) string { return stripFeaturing(stripRelease(s, false)) }

// versionWord matches the words that name another version of a song, whose
// words are timed differently: "(Acoustic Version)", "- Live", "(Sped Up)".
var versionWord = regexp.MustCompile(`(?i)\b(acoustic|live|remix|mix|sped|speed|slowed|nightcore|demo|unplugged|piano|stripped|sessions?|instrumental|karaoke|cover|reprise|extended|edit|version|reverb|8d)\b`)

// releaseWord matches what names a release or what is on it rather than a
// version: the parts of a title that keep to CleanTitle even with a
// version word, as "(Remastered 2011 Version)" or "(Official Live Video)".
var releaseWord = regexp.MustCompile(`(?i)(remaster|official|video|audio|lyrics?|visuali[sz]er|feat\.?|ft\.?|with |deluxe|mono|stereo|(album|single|original|explicit|clean) version)`)

// VersionTitle is CleanTitle that keeps the words that name another
// version of the song, "(Acoustic Version)" or "- Live", which a lyrics
// source needs to give the lyrics of that version.
func VersionTitle(s string) string { return strings.TrimSpace(stripRelease(s, true)) }

// normalize lowercases s, strips its accents and punctuation, and
// collapses its spaces.
func normalize(s string) string {
	var b strings.Builder
	space := false
	for _, r := range norm.NFKD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r): // accents
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			b.WriteRune(r)
			space = false
		case !space && b.Len() > 0:
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

func words(s string) []string { return strings.Fields(normalize(s)) }

// similarity is the share of the words of the shorter list that the other
// has.
func similarity(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	return float64(sharedWords(a, b)) / float64(min(len(a), len(b)))
}

// sharedWords is how many words of the shorter list the other has.
func sharedWords(a, b []string) int {
	if len(a) > len(b) {
		a, b = b, a
	}
	set := map[string]bool{}
	for _, w := range b {
		set[w] = true
	}
	n := 0
	for _, w := range a {
		if set[w] {
			n++
		}
	}
	return n
}
