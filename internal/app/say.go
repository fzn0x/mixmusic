package app

// What MixMusic has the user's screen reader say (#1612): what plays, or the
// line of the lyrics sung, when a command asks for it, and each new track and
// each line as they come, with Read each new track and Read the lyrics as
// they're sung. The window in front says it: a screen reader may leave out what
// others say, as NVDA does. A global shortcut pressed in another app answers
// with a notification instead, which screen readers read.

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// voice is what says the app's words: the windows, and the words that wait.
type voice struct {
	mu      sync.Mutex
	windows []*sayer
	// queue says what waits to be said, in order, while busy is set.
	queue []func()
	busy  bool
	// read is the ID of the track whose lines were read last: the first line
	// read of another names their source. The queue alone uses it.
	read string
	// away is set while a phone's app is in the background. Its window, which
	// shows no frame there, would say everything at once as it comes back.
	away atomic.Bool
}

// sayer is a window that says what the app tells.
type sayer struct {
	win *mygo.Window
	say func(text string)
}

// OnSay has say told what win's screen reader should say, while win is in
// front, until cancel.
func (a *App) OnSay(win *mygo.Window, say func(text string)) (cancel func()) {
	v, me := &a.voice, &sayer{win, say}
	v.mu.Lock()
	v.windows = append(slices.Clone(v.windows), me)
	v.mu.Unlock()
	return func() {
		v.mu.Lock()
		v.windows = slices.DeleteFunc(slices.Clone(v.windows), func(w *sayer) bool { return w == me })
		v.mu.Unlock()
	}
}

// sayInFront has the window in front say text. It reports whether one is.
// Asking which one is waits for the main thread: call it with no lock held.
func (a *App) sayInFront(text string) bool {
	v := &a.voice
	if v.away.Load() {
		return false
	}
	v.mu.Lock()
	windows := v.windows
	v.mu.Unlock()
	for _, w := range windows {
		if focused(w.win) {
			w.say(text)
			return true
		}
	}
	return false
}

// sayNext runs say, which has the window in front say something, after what
// waits, on a goroutine of its own.
func (a *App) sayNext(say func()) {
	v := &a.voice
	v.mu.Lock()
	defer v.mu.Unlock()
	v.queue = append(v.queue, say)
	if v.busy {
		return
	}
	v.busy = true
	go func() {
		for {
			v.mu.Lock()
			if len(v.queue) == 0 {
				v.busy = false
				v.mu.Unlock()
				return
			}
			say := v.queue[0]
			v.queue = v.queue[1:]
			v.mu.Unlock()
			say()
		}
	}()
}

// answer says text, what a global shortcut asked for, or shows it as a
// notification, title over body, while another app is in front. The shortcut
// asked for it, so it shows with Notifications off too.
func (a *App) answer(text, title, body string) {
	if a.sayInFront(text) {
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{ID: "say", Title: title, Body: body, Silent: true})
	n.OnClick(a.showMain)
	if err := showNote(n); err != nil && !errors.Is(err, mygo.ErrNotificationsDenied) {
		log.Printf("mixmusic: notification: %v", err)
	}
}

// answerPlaying and answerLine answer the global shortcuts of Say what's
// playing and Say this line of the lyrics.
func (a *App) answerPlaying() {
	title, body := a.playingWords()
	a.answer(spoken(title, body), title, body)
}

func (a *App) answerLine() {
	line, ly := a.lineWords()
	a.answer(spoken(line, LyricsCredit(ly, false)), line, LyricsCredit(ly, true))
}

// spoken is parts as they are said, one after another.
func spoken(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), ", ")
}

// trackSaid is what is said of a track that starts.
func trackSaid(t media.Track) string { return spoken(t.Title, t.ArtistNames()) }

// PlayingSaid is what Say what's playing says.
func (a *App) PlayingSaid() string { return spoken(a.playingWords()) }

// playingWords are the title of what plays, and its artists with where it is in
// its length, or how long a live stream played.
func (a *App) playingWords() (title, about string) {
	np, at, _, _ := a.sung.d.view()
	if np.Track == nil {
		return locales.SayNothingPlays(), ""
	}
	pos := np.positionAt(at, a.sung.d.now())
	where := minutesOf(pos.Milliseconds())
	if np.DurationMs > 0 && !np.Live {
		// Rounded up, as the windows write a length.
		length := (int64(np.DurationMs) + 999) / 1000 * 1000
		where = locales.MiniSeekValue(minutesOf(min(pos.Milliseconds(), length)), minutesOf(length))
	}
	return np.Track.Title, spoken(np.Track.ArtistNames(), where)
}

// positionAt is where the track is at now, by what the player told at at.
func (np NowPlaying) positionAt(at, now time.Time) time.Duration {
	pos := msOf(np.PositionMs)
	if np.Playing && !np.Loading {
		pos += time.Duration(float64(max(now.Sub(at), 0)) * np.speed())
	}
	return pos
}

// lineWait is how long Say this line of the lyrics looks the lyrics up at most.
const lineWait = 30 * time.Second

// LineSaid is what Say this line of the lyrics says: the line, and where it
// comes from if its source asks to be credited, or why there is none. It waits
// for the lyrics.
func (a *App) LineSaid() string {
	line, ly := a.lineWords()
	return spoken(line, LyricsCredit(ly, false))
}

// lineWords is the line of the lyrics sung now and the lyrics it is of, or why
// there is none.
func (a *App) lineWords() (string, lyrics.Lyrics) {
	ctx, cancel := context.WithTimeout(context.Background(), lineWait)
	defer cancel()
	t, none := a.sung, lyrics.Lyrics{}
	for {
		np, _, set, _ := t.d.view()
		if np.Track == nil {
			return locales.SayNothingPlays(), none
		}
		if np.Track.IsEpisode() {
			return locales.LyricsStagePodcast(), none
		}
		id := np.Track.ID
		ly, err := t.d.lyrics(ctx, *np.Track)
		switch {
		case err != nil:
			return ErrorText(err), none
		case ly.Instrumental:
			return locales.LyricsInstrumental(), none
		case !ly.Synced || np.Live:
			return locales.SayNoTimes(), none
		}
		p := newSungPlan(ly, t.d.latin(ctx, ly, set.Lyrics))
		// The track went on while its lyrics were looked up.
		np, at, set, _ := t.d.view()
		if np.Track == nil || np.Track.ID != id {
			continue
		}
		if i := p.at(t.lit(np, at, set, p)); i >= 0 && p.texts[i] != "" {
			return p.texts[i], ly
		}
		return locales.SayNoLine(), none
	}
}

// readSung has the line sung now read as another comes, while the settings ask
// for it. The tracker tells it with its lock held.
func (a *App) readSung(was, now sungNow) {
	if now.Line == "" || now.Track == was.Track && now.At == was.At || !a.settings.Get().ReadLyrics {
		return
	}
	a.sayNext(func() { a.readLine(now) })
}

// readLine says a line as it's sung, not one a seek or a start of MixMusic comes
// to while the track is paused. The first it says of a track names where the
// lyrics come from, if their source asks to be credited: in one text, as a
// second may cut the first short.
func (a *App) readLine(now sungNow) {
	np, _, _, _ := a.sung.d.view()
	if !np.Playing || np.Track == nil || np.Track.ID != now.Track {
		return
	}
	text := now.Line
	if a.voice.read != now.Track {
		text = spoken(now.Line, now.By)
	}
	if a.sayInFront(text) {
		a.voice.read = now.Track
	}
}

// LyricsSourceName is the name of where lyrics came from, as the window
// says it: the services' own names, and YouTube's captions in its
// language.
func LyricsSourceName(source string) string {
	switch source {
	case CaptionsSource:
		return locales.LyricsSourceCaptionsName()
	case YouTubePageSource:
		return locales.LyricsSourceYouTubePageName()
	}
	return source
}

// LyricsCredit tells where the lyrics ly come from and who gave them, with their
// addresses where links is set, if their source asks to be credited with the
// words (lyrics.AsksCredit). It is "" for the others.
func LyricsCredit(ly lyrics.Lyrics, links bool) string {
	if !ly.AsksCredit() || ly.Source == "" {
		return ""
	}
	at := func(name, url string) string {
		if url == "" || !links {
			return name
		}
		return name + " (" + url + ")"
	}
	source := at(LyricsSourceName(ly.Source), ly.SourceURL)
	if ly.By == "" {
		return locales.LyricsShareCredit(source)
	}
	return locales.LyricsShareCreditBy(source, at(ly.By, ly.ByURL))
}
