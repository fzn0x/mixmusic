package app

// The line sung now (#557), followed for the system's media controls
// (controls.go), and to read the lines out (say.go), by a tracker each, as
// a phone's controls may show the lyrics of another source than the lyrics
// panel does (controlslyrics.go). A tracker tells what it follows: the
// lyrics of the track that plays, from the same sources and memory cache as
// the lyrics panel, the line
// that is sung by the panel's own clock (LyricsLead and the timing of the
// track and of every song), and the whole lyrics as plain text. It wakes at
// the time of the next line rather than polling, and plans again at every
// report of the player: a seek, a pause and a change of speed all show in
// it. While the track is paused, the line stays.

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/romaji"
	"github.com/fzn0x/mixmusic/internal/romanize"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// LyricsLead is how far ahead of the position synced lyrics light up, at
// the speed the track plays at: the position comes every 250 ms, in which
// the track moves on 250 ms at its speed, so a line lights up no later
// than it starts.
func LyricsLead(speed float64) time.Duration {
	if speed <= 0 {
		speed = 1
	}
	return time.Duration(float64(250*time.Millisecond) * speed)
}

// lineBack is how far back a report may take the track without taking the line
// that came back too: it may tell a position a moment old, and a line that went
// and came again would be read twice (say.go). A seek goes farther.
const lineBack = 500 * time.Millisecond

// msOf is n milliseconds.
func msOf(n int) time.Duration { return time.Duration(n) * time.Millisecond }

// sungNow is what the tracker tells of the track whose lyrics it follows.
type sungNow struct {
	// Track is the ID of the track, "" while the tracker follows none.
	Track string
	// Line is the line sung now: "" before the first line, in a gap, for
	// a blank line, and for lyrics that aren't synced or that none came
	// of. At is its place among the lines, from 1, which tells a line from
	// the one before that says the same.
	Line string
	At   int
	// Lyrics are the whole lyrics as plain text, "" for none.
	Lyrics string
	// Credit is set when the lyrics' source asks for a linked credit
	// (lyrics.Lyrics.AsksCredit): views that can't show the link leave the
	// lines out. By is that credit in words, without the link, for what is
	// said (say.go).
	Credit bool
	By     string
}

// sungDeps are what the tracker reads, which tests give their own.
type sungDeps struct {
	// view returns what the player plays, when it told, the settings, and
	// whether the engine has the track.
	view func() (np NowPlaying, at time.Time, set settings.Settings, native bool)
	// lyrics returns the lyrics of a track, as the lyrics panel gets them.
	lyrics func(ctx context.Context, t media.Track) (lyrics.Lyrics, error)
	// anew returns them for the user, who asks for the line (lineWords).
	anew func(ctx context.Context, t media.Track) (lyrics.Lyrics, error)
	// offset returns how far the listener moved the lyrics of a track.
	offset func(t media.Track, ly lyrics.Lyrics) time.Duration
	// latin returns the lines of lyrics in Latin letters, in place of the
	// lines, where the settings show them so; nil else.
	latin func(ctx context.Context, ly lyrics.Lyrics, set settings.Lyrics) []string
	// setup tells what the lyrics found depend on in the settings.
	setup func(set settings.Settings) string
	// tell gets what the tracker follows, as it changes.
	tell func(now sungNow)
	// now is the time.
	now func() time.Time
}

// sungTracker follows the line sung now of the track the engine plays,
// while the settings ask for it (wants).
type sungTracker struct {
	d sungDeps
	// wants tells whether a view wants the line, from the settings, and
	// whether the engine has the track, as the media controls show no other.
	wants func(set settings.Settings, native bool) bool

	mu sync.Mutex
	// id is the track followed, "" for none, and setup what its lyrics
	// were looked up for; cancel ends the lookup that is under way.
	id     string
	setup  string
	cancel context.CancelFunc
	// plan is made once the lyrics are in; nil while they are looked up.
	plan  *sungPlan
	track media.Track
	timer *time.Timer
	told  sungNow
}

// sungPlan is the lyrics of the track followed, ready to tell the line at
// a time.
type sungPlan struct {
	ly lyrics.Lyrics
	// times are the times of the lines, and texts what each shows: "" for
	// a line that shows nothing, a blank one.
	times  []time.Duration
	texts  []string
	whole  string
	credit bool
	by     string
}

// wholeLyricsMax is how much of the lyrics MPRIS is handed as text at
// most, in bytes.
const wholeLyricsMax = 64 << 10

// newSungPlan plans the lyrics ly, whose lines are shown as latin has
// them, where it has.
func newSungPlan(ly lyrics.Lyrics, latin []string) *sungPlan {
	p := &sungPlan{ly: ly, credit: ly.AsksCredit(), by: LyricsCredit(ly, false)}
	if ly.Instrumental || len(ly.Lines) == 0 {
		return p
	}
	var whole strings.Builder
	for i, line := range ly.Lines {
		if whole.Len() > 0 {
			whole.WriteByte('\n')
		}
		if whole.Len()+len(line.Text) > wholeLyricsMax {
			break
		}
		whole.WriteString(line.Text)
		_ = i
	}
	p.whole = whole.String()
	if !ly.Synced {
		return p
	}
	p.times = make([]time.Duration, len(ly.Lines))
	p.texts = make([]string, len(ly.Lines))
	for i, line := range ly.Lines {
		p.times[i] = msOf(line.TimeMs)
		text := line.Text
		if i < len(latin) && latin[i] != "" {
			text = latin[i]
		}
		if !Wordless(text) {
			p.texts[i] = strings.TrimSpace(text)
		}
	}
	return p
}

// Wordless reports whether text, a line of lyrics, has no words: it is empty,
// or notes stand for a stretch without singing.
func Wordless(text string) bool { return strings.Trim(text, " \t​♪♫♬") == "" }

// at returns the line sung at the lyrics' time pos, -1 before the first.
func (p *sungPlan) at(pos time.Duration) int {
	return sort.Search(len(p.times), func(i int) bool { return p.times[i] > pos }) - 1
}

// follows tells whether the tracker follows a track for set, np and the
// engine.
func (t *sungTracker) follows(np NowPlaying, set settings.Settings, native bool) bool {
	return t.wants(set, native) && np.Track != nil && !np.Track.IsEpisode() && !np.Live
}

// update takes in what the player plays and what the settings ask: it
// looks the lyrics of another track up, plans the line sung now, tells it
// when it changed, and wakes again for the next.
func (t *sungTracker) update() {
	np, at, set, native := t.d.view()
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.follows(np, set, native) {
		t.stop()
		t.say(sungNow{})
		return
	}
	tr := *np.Track
	setup := t.d.setup(set)
	if t.id != tr.ID || t.setup != setup {
		t.stop()
		t.id, t.setup, t.track = tr.ID, setup, tr
		ctx, cancel := context.WithCancel(context.Background())
		t.cancel = cancel
		go t.load(ctx, tr, set.Lyrics)
	}
	p := t.plan
	if p == nil {
		t.say(sungNow{Track: tr.ID})
		return
	}
	now := sungNow{Track: tr.ID, Lyrics: p.whole, Credit: p.credit, By: p.by}
	if len(p.times) > 0 {
		lit := t.lit(np, at, set, p)
		i := p.at(lit)
		if k := t.told.At - 1; t.told.Track == tr.ID && k > i && k < len(p.times) && p.times[k]-lit < lineBack {
			i = k // the report is a moment behind the clock
		}
		if i >= 0 {
			now.Line, now.At = p.texts[i], i+1
		}
		if np.Playing && !np.Loading && i+1 < len(p.times) {
			wait := time.Duration(float64(p.times[i+1]-lit)/np.speed()) + 2*time.Millisecond
			t.timer = time.AfterFunc(wait, t.update)
		}
	}
	t.say(now)
}

// lit is the time of the lyrics p, those of np's track, whose line is sung now,
// by what the player told at at.
func (t *sungTracker) lit(np NowPlaying, at time.Time, set settings.Settings, p *sungPlan) time.Duration {
	speed := np.speed()
	shift := t.d.offset(*np.Track, p.ly) + time.Duration(float64(msOf(set.Lyrics.LyricsOffset))*speed)
	return np.positionAt(at, t.d.now()) + LyricsLead(speed) + shift
}

// load looks the lyrics of the track tr up, then plans.
func (t *sungTracker) load(ctx context.Context, tr media.Track, set settings.Lyrics) {
	ly, err := t.d.lyrics(ctx, tr)
	p := &sungPlan{}
	if err == nil {
		if set.LyricsPlain {
			// Synced lyrics shown as plain text have no line lit.
			ly = ly.Untimed()
		}
		p = newSungPlan(ly, t.d.latin(ctx, ly, set))
	}
	t.mu.Lock()
	if ctx.Err() != nil || t.id != tr.ID {
		t.mu.Unlock()
		return
	}
	t.plan = p
	t.mu.Unlock()
	t.update()
}

// reload looks the lyrics of the track tr up again, as those the listener
// picked for it changed.
func (t *sungTracker) reload(id string) {
	t.mu.Lock()
	if t.id != id {
		t.mu.Unlock()
		return
	}
	t.stop()
	t.mu.Unlock()
	t.update()
}

// video reports whether the tracker follows the music video id.
func (t *sungTracker) video(id string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.id == id && t.track.Video
}

// stop lets go of the track followed. t.mu is held.
func (t *sungTracker) stop() {
	if t.cancel != nil {
		t.cancel()
	}
	if t.timer != nil {
		t.timer.Stop()
	}
	t.id, t.setup, t.cancel, t.plan, t.timer, t.track = "", "", nil, nil, nil, media.Track{}
}

// say tells now, unless it was told. t.mu is held.
func (t *sungTracker) say(now sungNow) {
	if now == t.told {
		return
	}
	t.told = now
	t.d.tell(now)
}

// close ends the lookup and the wake that are under way.
func (t *sungTracker) close() {
	t.mu.Lock()
	t.stop()
	t.mu.Unlock()
}

// japaneseLyrics tells whether lyrics are Japanese, for the romaji they
// are shown in: lines in kana or kanji, of lyrics in Japanese, or of a
// language MixMusic couldn't tell, with kana among them.
func japaneseLyrics(ly lyrics.Lyrics) bool {
	if ly.Language != "ja" && ly.Language != "" || len(ly.Lines) == 0 {
		return false
	}
	is := romaji.Japanese
	if ly.Language == "" {
		is = romaji.HasKana
	}
	for _, l := range ly.Lines {
		if is(l.Text) {
			return true
		}
	}
	return false
}

// romanizedLanguage returns the language of lyrics that MixMusic
// romanizes on the computer, which keeps the user's choice: theirs, when
// their lines are in its script, else that of the script of their lines;
// "" for lyrics it doesn't romanize, as Japanese, romaji's.
func romanizedLanguage(ly lyrics.Lyrics) string {
	if len(ly.Lines) == 0 || japaneseLyrics(ly) {
		return ""
	}
	writes := func(lang string) bool {
		if lang == "" || lang == "ja" {
			return false
		}
		for _, l := range ly.Lines {
			if romanize.Romanizes(l.Text, lang) {
				return true
			}
		}
		return false
	}
	lang := ly.Language
	if !lyrics.Romanizable(lang) || !writes(lang) {
		lang = lyrics.ScriptLanguage(ly.Lines)
	}
	if !writes(lang) {
		return ""
	}
	return lang
}

// latinOnly returns the lines of lyrics in Latin letters, for the
// languages the user shows them in place of the lines (Romanized only,
// Romaji only), as the notch player shows them; nil for the others.
func (c *Catalog) latinOnly(ctx context.Context, ly lyrics.Lyrics, set settings.Lyrics) []string {
	if len(ly.Lines) == 0 {
		return nil
	}
	if japaneseLyrics(ly) {
		if set.LyricsRomanize["ja"] != settings.RomanizeOnly {
			return nil
		}
		r, err := c.LyricsRomaji(ctx, ly)
		if err != nil || len(r.Romaji) != len(ly.Lines) {
			return nil
		}
		return r.Romaji
	}
	lang := romanizedLanguage(ly)
	if lang == "" || set.LyricsRomanize[lang] != settings.RomanizeOnly {
		return nil
	}
	out := make([]string, len(ly.Lines))
	for i, l := range ly.Lines {
		out[i] = romanize.Line(l.Text, lang)
	}
	return out
}

// openSung makes the app's trackers: the one whose lines are read out
// (say.go), and the one of the system's media controls (controls.go), which
// show no track but the engine's. They look the lyrics up again as the
// listener picks others, and as a music video's are timed.
func (a *App) openSung() {
	cat := &Catalog{a}
	a.sungLyrics = newSungLookup(cat.Lyrics, func() string { return a.lyricsSetup(a.settings.Get().Lyrics) })
	// The tracker tells one line at a time.
	var was sungNow
	a.sung = newSungTracker(a, a.sungLyrics.lyrics, func(now sungNow) {
		a.readSung(was, now)
		was = now
	})
	a.sung.wants = func(set settings.Settings, _ bool) bool { return set.ReadLyrics }
	a.controls.lines = newSungTracker(a, func(ctx context.Context, track media.Track) (lyrics.Lyrics, error) {
		return cat.controlsLyrics(ctx, track, a.sungLyrics.lyrics)
	}, a.setSung)
	a.controls.lines.wants = func(set settings.Settings, native bool) bool { return linesInControls(set.Desktop) && native }
	a.lyricsTold.add(func(id string, _ bool) { a.reloadSung(id) })
	a.OnLyricsTimed(a.timedSung)
}

// followSung has the trackers take in what the player plays, and the
// settings.
func (a *App) followSung() {
	a.sung.update()
	a.controls.lines.update()
}

// reloadSung has the trackers look the lyrics of the track id up again.
func (a *App) reloadSung(id string) {
	a.sungLyrics.forget()
	a.sung.reload(id)
	a.controls.lines.reload(id)
}

// timedSung has the trackers look the lyrics of the music video id up again,
// as the measurement of their timing ended, now or as they follow it again.
// A song's, whose picture was timed, stay.
func (a *App) timedSung(id string) {
	a.sungLyrics.forget()
	if a.sung.video(id) || a.controls.lines.video(id) {
		a.reloadSung(id)
	}
}

// closeSung ends what the trackers have under way.
func (a *App) closeSung() {
	a.sung.close()
	a.controls.lines.close()
}

// newSungTracker is a tracker of what the app plays, whose lyrics are those
// find gives, and which tells tell.
func newSungTracker(a *App, find func(context.Context, media.Track) (lyrics.Lyrics, error), tell func(sungNow)) *sungTracker {
	cat := &Catalog{a}
	return &sungTracker{
		d: sungDeps{
			view: func() (NowPlaying, time.Time, settings.Settings, bool) {
				c := &a.controls
				c.mu.Lock()
				np, at, native := c.np, c.at, c.native
				c.mu.Unlock()
				return np, at, a.settings.Get(), native
			},
			lyrics: find,
			anew:   cat.Lyrics,
			offset: cat.LyricsOffset,
			latin:  cat.latinOnly,
			setup: func(set settings.Settings) string {
				return a.lyricsSetup(set.Lyrics) + fmt.Sprint(set.Lyrics.LyricsRomanize, set.Lyrics.LyricsPlain)
			},
			tell: tell,
			now:  time.Now,
		},
	}
}
