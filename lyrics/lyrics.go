// Package lyrics finds the lyrics of tracks on Better Lyrics, Unison and
// LRCLIB, databases of lyrics synchronized to the music, and reads the
// TTML and LRC formats they come in.
package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const defaultBaseURL = "https://lrclib.net/api"

var (
	// ErrNotFound is returned for tracks without lyrics.
	ErrNotFound = errors.New("lyrics: not found")
	// ErrUnavailable is returned when LRCLIB, or Unison, can't be reached,
	// or answers with an error of its own, as when it is down: the track
	// may have lyrics all the same.
	ErrUnavailable = errors.New("lyrics: LRCLIB isn't answering")
	// ErrNotFoundYet is returned for a track LRCLIB's own database has no
	// lyrics of, while LRCLIB was too busy to search it or to look on
	// other sites, which may find some later.
	ErrNotFoundYet = errors.New("lyrics: not found, though LRCLIB was too busy to look everywhere")
)

// Line is a line of lyrics, with the time it is sung at when the lyrics
// are synchronized.
type Line struct {
	TimeMs int    `json:"timeMs"`
	Text   string `json:"text"`
	// Words are the words of a line synchronized word by word, with their
	// times; nil for lines synchronized line by line, and lyrics that
	// aren't synchronized.
	Words []Word `json:"words,omitempty"`
	// Singer is the ID of the singer of the line, one of the lyrics'
	// Singers, in lyrics sung by more than one that tell who sings each
	// line; "" else.
	Singer string `json:"singer,omitempty"`
	// Background are the line's background vocals, sung behind its words,
	// which Text and Words hold too, each where it comes, in parentheses:
	// lyrics in TTML mark them so. Lead is the line without them.
	Background []Vocal `json:"background,omitempty"`
}

// Vocal is a background vocal of a line: its text, as the line's Text has
// it, in parentheses, and its words, as the line's Words have them, with
// their times, where they have some.
type Vocal struct {
	Text  string `json:"text"`
	Words []Word `json:"words,omitempty"`
}

// Singer is a singer of lyrics sung by more than one, as TTML's agents
// name them: its ID, which lines name, its kind, "person", "group",
// "character" or "other" as TTML has them, "" when unknown, and its name,
// "" when the lyrics don't give it.
type Singer struct {
	ID   string `json:"id"`
	Kind string `json:"kind,omitempty"`
	Name string `json:"name,omitempty"`
}

// Lead returns the line without its background vocals: its text without
// them and the space before each, and its words without theirs. A line
// without any, or whose text doesn't hold them in their order, is as it
// is; one whose words its text doesn't hold has none.
func (l Line) Lead() (string, []Word) {
	if len(l.Background) == 0 {
		return l.Text, l.Words
	}
	var cuts [][2]int
	from := 0
	for _, v := range l.Background {
		at := strings.Index(l.Text[from:], v.Text)
		if at < 0 || v.Text == "" {
			return l.Text, l.Words
		}
		a, b := from+at, from+at+len(v.Text)
		from = b
		switch {
		case a > 0 && l.Text[a-1] == ' ':
			a--
		case b < len(l.Text) && l.Text[b] == ' ':
			b++
		}
		cuts = append(cuts, [2]int{a, b})
	}
	var text strings.Builder
	prev := 0
	for _, c := range cuts {
		text.WriteString(l.Text[prev:c[0]])
		prev = c[1]
	}
	text.WriteString(l.Text[prev:])
	lead := strings.TrimSpace(text.String())
	if l.Words == nil {
		return lead, nil
	}
	words := make([]Word, 0, len(l.Words))
	from = 0
	for _, w := range l.Words {
		at := strings.Index(l.Text[from:], w.Text)
		if at < 0 {
			return lead, nil
		}
		start := from + at
		from = start + len(w.Text)
		if !slices.ContainsFunc(cuts, func(c [2]int) bool { return start >= c[0] && start < c[1] }) {
			words = append(words, w)
		}
	}
	return lead, words
}

// Word is a word of a line synchronized word by word, or a syllable of
// one, as the lyrics time them: the times it is sung from and to, in
// milliseconds.
type Word struct {
	// Text is the word as the line's Text holds it: the words of a line
	// come in it in their order, each the first found after the word
	// before.
	Text    string `json:"text"`
	StartMs int    `json:"startMs"`
	EndMs   int    `json:"endMs"`
}

// Lyrics are the words of a track.
type Lyrics struct {
	// Synced is set when the lines have times.
	Synced       bool   `json:"synced"`
	Instrumental bool   `json:"instrumental,omitempty"`
	Lines        []Line `json:"lines"`
	// Source names where the lyrics come from.
	Source string `json:"source"`
	// SourceURL is the address of where they come from, for sources whose
	// licence asks apps to credit them with it, as Unison's does; "" for
	// the others.
	SourceURL string `json:"sourceUrl,omitempty"`
	// By names who gave the lyrics to their source, for sources that ask
	// apps to credit them too, as Unison does its submitters; "" for the
	// others.
	By string `json:"by,omitempty"`
	// ByURL is the address of By's page on the source; "" when it has none.
	ByURL string `json:"byUrl,omitempty"`
	// Language is the language of the lyrics, a code of ISO 639-1 as "ja",
	// when their source tells it or GuessLanguage could; "" when unknown.
	Language string `json:"language,omitempty"`
	// Translation holds an embedded translation and/or romanization paired
	// line-for-line with Lines when the lyrics source itself includes two
	// languages (for example a bilingual YouTube comment or saved LRC).
	Translation *Translation `json:"translation,omitempty"`
	// OtherVersion is set when the lyrics are synced lyrics of another
	// version of the track, as the original's for an acoustic version,
	// whose times don't fit, shown without them (FitLength).
	OtherVersion bool `json:"otherVersion,omitempty"`
	// Note says why the lyrics don't show as their source has them, as
	// synchronized lyrics shown without their times; "" when they do.
	Note string `json:"note,omitempty"`
	// Singers are the singers of lyrics sung by more than one that tell who
	// sings each line, as a duet's in TTML, in the order the lyrics name
	// them; nil else.
	Singers []Singer `json:"singers,omitempty"`
}

// AsksCredit reports whether the source of the lyrics asks apps that show
// them to credit it with a link: Better Lyrics, Unison and lrc.red give
// the address of their page (SourceURL) for that, Unison its submitter's
// too (By, ByURL), and a plugin's source whatever credit its catalogue's
// terms ask. A line of them can't be shown where no link can, as in the
// system's media controls; the lyrics of the sources that ask nothing
// (LRCLIB, QQ Music, Spotify, YouTube Music, captions, files) have none.
func (l Lyrics) AsksCredit() bool {
	return l.SourceURL != "" || l.By != "" || l.ByURL != ""
}

// Untimed returns the lyrics without their times, as plain lyrics.
func (l Lyrics) Untimed() Lyrics {
	lines := make([]Line, len(l.Lines))
	for i, line := range l.Lines {
		lines[i] = Line{Text: line.Text, Singer: line.Singer}
	}
	l.Synced, l.Lines = false, lines
	return l
}

// timedLyrics are lyrics of lines with times: synced when they can be
// followed in time, as two lines or more at different times are, and plain
// else, without their times. One line, or lines all at one time, as
// "[00:00.00]probe", would never move (#277).
func timedLyrics(lines []Line, source string) Lyrics {
	at := -1
	for _, l := range lines {
		switch {
		case strings.TrimSpace(l.Text) == "":
		case at < 0:
			at = l.TimeMs
		case l.TimeMs != at:
			return Lyrics{Synced: true, Lines: lines, Source: source}
		}
	}
	return Lyrics{Lines: lines, Source: source}.Untimed()
}

// Timed makes lyrics of lines with times, by the rule of timedLyrics:
// synced when they can be followed in time, else plain.
func Timed(lines []Line, source string) Lyrics { return timedLyrics(lines, source) }

// Plain makes lyrics of text without times.
func Plain(text, source string) Lyrics {
	l := Lyrics{Lines: []Line{}, Source: source}
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		l.Lines = append(l.Lines, Line{Text: strings.TrimSpace(line)})
	}
	return l
}

// Client finds lyrics on LRCLIB.
type Client struct {
	HTTP      *http.Client
	BaseURL   string
	UserAgent string

	// wait is the time LRCLIB may be asked again, after it answered 429.
	wait holdoff
}

// errTooManyRequests is LRCLIB asking apps to slow down, or MixMusic
// keeping off it for that: ErrUnavailable, but LRCLIB's other addresses
// count against the same limit, so none is tried.
var errTooManyRequests = fmt.Errorf("%w: HTTP 429, asking too fast", ErrUnavailable)

// New returns a client of LRCLIB introducing itself as userAgent, as
// LRCLIB asks apps to.
func New(userAgent string) *Client {
	return &Client{HTTP: &http.Client{Timeout: 15 * time.Second}, BaseURL: defaultBaseURL, UserAgent: userAgent}
}

// record is a track of LRCLIB.
type record struct {
	ID           int     `json:"id"`
	TrackName    string  `json:"trackName"`
	ArtistName   string  `json:"artistName"`
	AlbumName    string  `json:"albumName"`
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	PlainLyrics  string  `json:"plainLyrics"`
	SyncedLyrics string  `json:"syncedLyrics"`
	// HasWordSync tells that Lyricsfile has the words of its lines timed
	// (lyricsfile.go).
	HasWordSync bool `json:"hasWordSync"`
	// Lyricsfile is the record as a Lyricsfile, a YAML document.
	Lyricsfile string `json:"lyricsfile"`
}

// Query names the track whose lyrics to find.
type Query struct {
	Title, Artist string
	// Album is the track's album, "" when unknown; LRCLIB matches it
	// exactly when given.
	Album string
	// Duration is the track's length, 0 when unknown.
	Duration time.Duration
	// VideoID is the ID of the track's recording on YouTube, "" when
	// unknown. Unison looks lyrics up by it when given; LRCLIB doesn't
	// use it.
	VideoID string
	// SpotifyID is the track's Spotify ID, "" when unknown.
	SpotifyID string
	// ISRC is the recording's International Standard Recording Code, "" when
	// unknown.
	ISRC string
}

// Get returns the lyrics of a track: the exact track when LRCLIB has it,
// else the search result closest in duration.
//
// When LRCLIB is busy, it refuses its search and the lookups it makes on
// other sites, with HTTP 503, but still answers from its own database:
// the exact track is then looked up there, and a track it doesn't have
// is ErrNotFoundYet rather than ErrUnavailable.
func (c *Client) Get(ctx context.Context, t Query) (Lyrics, error) {
	q := url.Values{"track_name": {t.Title}, "artist_name": {t.Artist}}
	if t.Album != "" {
		q.Set("album_name", t.Album)
	}
	if t.Duration > 0 {
		q.Set("duration", strconv.Itoa(int(math.Round(t.Duration.Seconds()))))
	}
	var rec record
	busy := false
	err := c.get(ctx, "/get", q, &rec)
	if errors.Is(err, ErrUnavailable) && !errors.Is(err, errTooManyRequests) {
		if cached := c.get(ctx, "/get-cached", q, &rec); !errors.Is(cached, ErrUnavailable) {
			err, busy = cached, true
		}
	}
	if errors.Is(err, ErrNotFound) {
		var found []record
		switch err := c.get(ctx, "/search", url.Values{"track_name": {t.Title}, "artist_name": {t.Artist}}, &found); {
		case errors.Is(err, ErrUnavailable):
			busy = true
		case err != nil:
			return Lyrics{}, err
		}
		best, ok := closest(found, int(t.Duration.Milliseconds()), t.Title)
		if !ok {
			if busy {
				return Lyrics{}, ErrNotFoundYet
			}
			return Lyrics{}, ErrNotFound
		}
		rec = best
	} else if err != nil {
		return Lyrics{}, err
	}
	l, err := rec.lyrics()
	if err != nil {
		return Lyrics{}, err
	}
	return l.FitLength(time.Duration(math.Round(rec.Duration*1000))*time.Millisecond, t.Duration), nil
}

// Search returns all matching lyric candidates from LRCLIB for t, ordered
// with word-synced, then line-synced, then plain lyrics, breaking ties by
// closest duration to t.Duration.
func (c *Client) Search(ctx context.Context, t Query) ([]Candidate, error) {
	if c == nil || c.BaseURL == "" || strings.TrimSpace(t.Title) == "" {
		return nil, ErrNotFound
	}
	q := url.Values{}
	if strings.TrimSpace(t.Artist) != "" {
		q.Set("track_name", t.Title)
		q.Set("artist_name", t.Artist)
	} else {
		q.Set("q", t.Title)
	}
	var found []record
	if err := c.get(ctx, "/search", q, &found); err != nil {
		return nil, err
	}
	if len(found) == 0 && strings.TrimSpace(t.Artist) != "" {
		q2 := url.Values{"q": {strings.TrimSpace(t.Title + " " + t.Artist)}}
		if err := c.get(ctx, "/search", q2, &found); err != nil {
			return nil, err
		}
	}
	out := make([]Candidate, 0, len(found))
	for _, r := range found {
		l, err := r.lyrics()
		if err != nil {
			continue
		}
		var id string
		if r.ID > 0 {
			id = strconv.Itoa(r.ID)
		}
		out = append(out, Candidate{
			ID:       id,
			Title:    r.TrackName,
			Artist:   r.ArtistName,
			Album:    r.AlbumName,
			Duration: time.Duration(math.Round(r.Duration*1000)) * time.Millisecond,
			Lyrics:   l,
			Loaded:   true,
			SyncHint: syncHintOf(l),
		})
	}
	if len(out) == 0 {
		return nil, ErrNotFound
	}
	rank := func(c Candidate) int {
		switch {
		case c.Lyrics.Instrumental:
			return 0
		case c.Lyrics.Synced && !fitsLength(c.Duration, t.Duration):
			// Synced for another version: no better than plain lyrics.
			return 1
		case c.Lyrics.WordTimed():
			return 3
		case c.Lyrics.Synced:
			return 2
		default:
			return 1
		}
	}
	slices.SortStableFunc(out, func(a, b Candidate) int {
		if ra, rb := rank(a), rank(b); ra != rb {
			return rb - ra
		}
		if t.Duration > 0 && a.Duration > 0 && b.Duration > 0 {
			da := (a.Duration - t.Duration).Abs()
			db := (b.Duration - t.Duration).Abs()
			if da != db {
				if da < db {
					return -1
				}
				return 1
			}
		}
		return 0
	})
	if len(out) > 30 {
		out = out[:30]
	}
	return out, nil
}

// GetByID fetches a specific LRCLIB record by its numeric ID.
func (c *Client) GetByID(ctx context.Context, id string) (Lyrics, error) {
	if c == nil || c.BaseURL == "" {
		return Lyrics{}, ErrNotFound
	}
	n, err := strconv.Atoi(strings.TrimSpace(id))
	if err != nil || n <= 0 {
		return Lyrics{}, ErrNotFound
	}
	var rec record
	if err := c.get(ctx, "/get/"+strconv.Itoa(n), nil, &rec); err != nil {
		return Lyrics{}, err
	}
	return rec.lyrics()
}

func (r record) lyrics() (Lyrics, error) {
	// Lyrics timed word by word light each word as it's sung; those
	// MixMusic can't read show as syncedLyrics times them.
	if r.HasWordSync && !r.Instrumental {
		if l, ok := wordSynced(r.Lyricsfile, "LRCLIB"); ok {
			return l, nil
		}
	}
	switch {
	case r.Instrumental:
		return Lyrics{Instrumental: true, Lines: []Line{}, Source: "LRCLIB"}, nil
	case r.SyncedLyrics != "":
		l := timedLyrics(ParseLRC(r.SyncedLyrics), "LRCLIB")
		if !l.Synced && r.PlainLyrics != "" {
			return Plain(r.PlainLyrics, "LRCLIB"), nil
		}
		return l, nil
	case r.PlainLyrics != "":
		return Plain(r.PlainLyrics, "LRCLIB"), nil
	}
	return Lyrics{}, ErrNotFound
}

// closest returns the record with lyrics closest in duration to ms, if
// one is within twelve seconds of it (any, when ms is unknown). Synced
// lyrics win over plain ones up to two seconds further off, but only when
// their record is as long as the track, give or take LengthSlack: a
// record of another length is of another version, and counts as plain
// lyrics (Get shows it without its times). Of records as far off as
// each other, the one titled as asked wins.
func closest(records []record, ms int, title string) (record, bool) {
	var best record
	bestDiff := math.Inf(1)
	want := normMatch(title)
	for _, r := range records {
		if r.SyncedLyrics == "" && r.PlainLyrics == "" && !r.Instrumental {
			continue
		}
		diff := 0.0
		if ms > 0 {
			diff = math.Abs(r.Duration - float64(ms)/1000)
		}
		if r.SyncedLyrics == "" || !fitsLength(recordLength(r), time.Duration(ms)*time.Millisecond) {
			diff += 2
		}
		if want != "" && normMatch(r.TrackName) != want {
			diff += 0.5
		}
		if diff < bestDiff {
			best, bestDiff = r, diff
		}
	}
	return best, bestDiff <= 12
}

// recordLength is the length of a record's track.
func recordLength(r record) time.Duration {
	return time.Duration(math.Round(r.Duration*1000)) * time.Millisecond
}

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	if c.wait.active() {
		return errTooManyRequests
	}
	target := c.BaseURL + path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			return fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
		return nil
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusTooManyRequests:
		// LRCLIB's docs: wait the seconds Retry-After gives, and a little
		// more, or be banned for a while.
		c.wait.set(res.Header.Get("Retry-After"))
		return errTooManyRequests
	}
	return fmt.Errorf("%w: HTTP %d", ErrUnavailable, res.StatusCode)
}

var (
	timeTagRe = regexp.MustCompile(`\[(\d+):(\d{1,2})(?:[.:](\d{1,3}))?\]`)
	offsetRe  = regexp.MustCompile(`^\[offset:\s*([+-]?\d+)\]`)
)

// ParseLRC reads lyrics in the LRC format: lines of "[mm:ss.xx]text", a
// line possibly having several times. Lines without times are left out.
func ParseLRC(lrc string) []Line { return parseLRC(lrc, false) }

// parseLRC reads LRC as ParseLRC does, and, with words, enhanced LRC too:
// the words of a line timed by the stamps in its text (enhancedWords).
func parseLRC(lrc string, words bool) []Line {
	lines := []Line{}
	offset := 0
	for raw := range strings.SplitSeq(strings.ReplaceAll(lrc, "\r\n", "\n"), "\n") {
		raw = strings.TrimSpace(raw)
		if m := offsetRe.FindStringSubmatch(raw); m != nil {
			offset, _ = strconv.Atoi(m[1])
			continue
		}
		tags := timeTagRe.FindAllStringSubmatchIndex(raw, -1)
		if len(tags) == 0 || tags[0][0] != 0 {
			continue // metadata such as [ar:…], or text without a time
		}
		end := 0
		var times []int
		for _, tag := range tags {
			if tag[0] != end {
				break // a tag inside the text
			}
			end = tag[1]
			times = append(times, tagTime(raw, tag))
		}
		text := strings.TrimSpace(raw[end:])
		var timed []Word
		if words {
			text, timed = enhancedWords(text, offset)
		}
		for _, ms := range times {
			// A positive offset makes the lyrics come earlier.
			lines = append(lines, Line{TimeMs: max(ms-offset, 0), Text: text, Words: shiftWords(timed, ms-times[0])})
		}
	}
	slices.SortStableFunc(lines, func(a, b Line) int { return a.TimeMs - b.TimeMs })
	return lines
}

// tagTime returns the time of a [mm:ss.xx] tag found at loc in s.
func tagTime(s string, loc []int) int {
	min, _ := strconv.Atoi(s[loc[2]:loc[3]])
	sec, _ := strconv.Atoi(s[loc[4]:loc[5]])
	ms := 0
	if loc[6] >= 0 {
		frac := s[loc[6]:loc[7]]
		n, _ := strconv.Atoi(frac)
		switch len(frac) {
		case 1:
			ms = n * 100
		case 2:
			ms = n * 10
		default:
			ms = n
		}
	}
	return (min*60+sec)*1000 + ms
}
