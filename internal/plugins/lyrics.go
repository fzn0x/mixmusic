package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/grafana/sobek"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The sources of lyrics plugins add with api.lyrics.addSource (#636): the
// app asks each as it asks its own, where the user puts it (internal/app's
// lyricsplugins.go), and the plugin's get answers on its loop, with
// lyrics, with their text as LRC, TTML or plain text, or with null for
// none.

// maxSourceName bounds a source's name and its credit, in characters, as
// a plugin's own name is.
const maxSourceName = 60

// errStopped is a plugin that stopped asked for lyrics.
var errStopped = errors.New("the plugin stopped")

// addLyricsSource adds the plugin's source of lyrics id, named name and
// credited to credit, which get answers for. It goes as the plugin stops,
// or as the function returned is called.
func (pl *plugin) addLyricsSource(id, name, credit string, get jsFunc) func() {
	name, credit = strings.TrimSpace(name), strings.TrimSpace(credit)
	switch {
	case name == "":
		panic(pl.vm.NewTypeError("the source's name is empty"))
	case utf8.RuneCountInString(name) > maxSourceName:
		panic(pl.vm.NewTypeError(fmt.Sprintf("the source's name is longer than %d characters", maxSourceName)))
	case utf8.RuneCountInString(credit) > maxSourceName:
		panic(pl.vm.NewTypeError(fmt.Sprintf("the source's credit is longer than %d characters", maxSourceName)))
	}
	remove := pl.h.a.AddLyricsSource(app.PluginLyricsSource{Plugin: pl.id, PluginName: pl.name, ID: id, Name: name, Credit: credit,
		Get: func(ctx context.Context, t media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
			return pl.lyricsOf(ctx, get, t, q)
		}})
	stop := context.AfterFunc(pl.ctx, remove)
	return func() {
		stop()
		remove()
	}
}

// lyricsOf asks get, on the plugin's loop, for the lyrics of t, which q
// names, and waits for its answer, for ctx to end, or for the plugin to
// stop. A lookup that ended before the loop came to it isn't asked.
func (pl *plugin) lyricsOf(ctx context.Context, get jsFunc, t media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
	type answer struct {
		l   lyrics.Lyrics
		err error
	}
	answered := make(chan answer, 1)
	tell := func(l lyrics.Lyrics, err error) {
		select {
		case answered <- answer{l, err}:
		default:
		}
	}
	asked := pl.loop.post(func() {
		if ctx.Err() == nil {
			pl.askLyrics(get, t, q, tell)
		}
	})
	if !asked {
		return lyrics.Lyrics{}, errStopped
	}
	select {
	case a := <-answered:
		return a.l, a.err
	case <-ctx.Done():
		return lyrics.Lyrics{}, ctx.Err()
	case <-pl.ctx.Done():
		return lyrics.Lyrics{}, errStopped
	}
}

// askLyrics calls get with the track t and the query q, on the loop, and
// tells what it answers, once it settles.
func (pl *plugin) askLyrics(get jsFunc, t media.Track, q lyrics.Query, tell func(lyrics.Lyrics, error)) {
	if pl.stopping {
		tell(lyrics.Lyrics{}, errStopped)
		return
	}
	v, err := get(sobek.Undefined(), pl.fromGo(t), pl.fromGo(queryOf(q)))
	if err != nil {
		tell(lyrics.Lyrics{}, thrown(err))
		return
	}
	pl.await(v, func(v sobek.Value, err error) {
		if err != nil {
			tell(lyrics.Lyrics{}, err)
			return
		}
		tell(pl.lyricsValue(v))
	})
}

// await calls done, on the loop, with what v settles to: v itself, or what
// the promise v resolves to, or why it rejects.
func (pl *plugin) await(v sobek.Value, done func(sobek.Value, error)) {
	vm := pl.vm
	promise := vm.Get("Promise").ToObject(vm)
	resolve, _ := sobek.AssertFunction(promise.Get("resolve"))
	p, err := resolve(promise, v)
	if err != nil {
		done(nil, thrown(err))
		return
	}
	then, _ := sobek.AssertFunction(p.ToObject(vm).Get("then"))
	fulfilled := vm.ToValue(func(call sobek.FunctionCall) sobek.Value {
		done(call.Argument(0), nil)
		return sobek.Undefined()
	})
	rejected := vm.ToValue(func(call sobek.FunctionCall) sobek.Value {
		done(nil, jsValueError(call.Argument(0)))
		return sobek.Undefined()
	})
	if _, err := then(p, fulfilled, rejected); err != nil {
		done(nil, thrown(err))
	}
}

// thrown is what a call into JavaScript threw, as an error: "Error:
// message", without the stack.
func thrown(err error) error {
	var exc *sobek.Exception
	if errors.As(err, &exc) {
		return jsValueError(exc.Value())
	}
	return err
}

// lyricsValue reads what a source's get gave: lyrics, of the SDK's
// SourceLyrics, or their text, as LRC, enhanced LRC, TTML or plain text;
// null or undefined, lyrics.ErrNotFound. The app checks them
// (lyrics.Checked).
func (pl *plugin) lyricsValue(v sobek.Value) (lyrics.Lyrics, error) {
	if v == nil || sobek.IsUndefined(v) || sobek.IsNull(v) {
		return lyrics.Lyrics{}, lyrics.ErrNotFound
	}
	if text, ok := v.Export().(string); ok {
		l, ok := lyrics.FromText(text, "")
		if !ok {
			return lyrics.Lyrics{}, lyrics.ErrNotFound
		}
		return l, nil
	}
	s, err := pl.stringify(sobek.Undefined(), v)
	if err != nil {
		return lyrics.Lyrics{}, thrown(err)
	}
	var in sourceLyrics
	if s == nil || sobek.IsUndefined(s) || json.Unmarshal([]byte(s.String()), &in) != nil {
		return lyrics.Lyrics{}, errors.New("its answer is neither lyrics nor their text")
	}
	return in.lyrics(), nil
}

// sourceLyrics are lyrics as a source's get gives them, the SDK's
// SourceLyrics: their times may be of any number.
type sourceLyrics struct {
	Synced       bool `json:"synced"`
	Instrumental bool `json:"instrumental"`
	Lines        []struct {
		TimeMs float64 `json:"timeMs"`
		Text   string  `json:"text"`
		Words  []struct {
			Text    string  `json:"text"`
			StartMs float64 `json:"startMs"`
			EndMs   float64 `json:"endMs"`
		} `json:"words"`
	} `json:"lines"`
	SourceURL   string              `json:"sourceUrl"`
	By          string              `json:"by"`
	ByURL       string              `json:"byUrl"`
	Language    string              `json:"language"`
	Translation *lyrics.Translation `json:"translation"`
}

// lyrics are in as MixMusic's lyrics, their times in whole milliseconds.
func (in sourceLyrics) lyrics() lyrics.Lyrics {
	l := lyrics.Lyrics{Synced: in.Synced, Instrumental: in.Instrumental, Lines: make([]lyrics.Line, len(in.Lines)),
		SourceURL: in.SourceURL, By: in.By, ByURL: in.ByURL, Language: in.Language, Translation: in.Translation}
	for i, line := range in.Lines {
		l.Lines[i] = lyrics.Line{TimeMs: wholeMs(line.TimeMs), Text: line.Text}
		for _, w := range line.Words {
			l.Lines[i].Words = append(l.Lines[i].Words, lyrics.Word{Text: w.Text, StartMs: wholeMs(w.StartMs), EndMs: wholeMs(w.EndMs)})
		}
	}
	return l
}

// wholeMs is a time a plugin gives, in milliseconds, as a whole number of
// them that a time of lyrics can be.
func wholeMs(v float64) int {
	if math.IsNaN(v) {
		return 0
	}
	return int(math.Round(min(max(v, -math.MaxInt32), math.MaxInt32)))
}

// lyricsQuery is what a source of lyrics is asked for, the SDK's
// LyricsQuery: the title and first artist the lyrics are looked up by, as
// lyrics.Query has them.
type lyricsQuery struct {
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	Album      string `json:"album,omitempty"`
	DurationMs int64  `json:"durationMs"`
	ISRC       string `json:"isrc,omitempty"`
	VideoID    string `json:"videoId,omitempty"`
	SpotifyID  string `json:"spotifyId,omitempty"`
}

func queryOf(q lyrics.Query) lyricsQuery {
	return lyricsQuery{Title: q.Title, Artist: q.Artist, Album: q.Album, DurationMs: q.Duration.Milliseconds(), ISRC: q.ISRC,
		VideoID: q.VideoID, SpotifyID: q.SpotifyID}
}
