package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/grafana/sobek"

	"github.com/fzn0x/mixmusic/internal/app"
)

// The translators of lyrics plugins add with api.lyrics.addTranslator
// (#678): the app asks one, once for a track's lines in a language, in
// batches, when the user chose it in Settings › Playback › Lyrics
// (internal/app's lyricstranslators.go), and the plugin's translate
// answers on its loop with one translation for each line. MixMusic
// ships no translation service: the plugin brings its own, with the key
// its user gives it.

// addLyricsTranslator adds the plugin's translator of lyrics id, named
// name, which translate answers for. It goes as the plugin stops, or as the
// function returned is called.
func (pl *plugin) addLyricsTranslator(id, name string, translate jsFunc) func() {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		panic(pl.vm.NewTypeError("the translator's name is empty"))
	case utf8.RuneCountInString(name) > maxSourceName:
		panic(pl.vm.NewTypeError(fmt.Sprintf("the translator's name is longer than %d characters", maxSourceName)))
	}
	remove := pl.h.a.AddLyricsTranslator(app.PluginTranslator{Plugin: pl.id, PluginName: pl.name, ID: id, Name: name,
		Translate: func(ctx context.Context, lines []string, q app.TranslatorQuery) ([]string, error) {
			return pl.translated(ctx, translate, lines, q)
		}})
	stop := context.AfterFunc(pl.ctx, remove)
	return func() {
		stop()
		remove()
	}
}

// translatorQuery is what a translator is told besides the lines, the
// SDK's TranslatorQuery.
type translatorQuery struct {
	From   string `json:"from,omitempty"`
	To     string `json:"to"`
	Title  string `json:"title"`
	Artist string `json:"artist,omitempty"`
}

// translated asks translate, on the plugin's loop, for the translation of
// lines, and waits for its answer, for ctx to end, or for the plugin to
// stop. A translation that ended before the loop came to it isn't asked.
func (pl *plugin) translated(ctx context.Context, translate jsFunc, lines []string, q app.TranslatorQuery) ([]string, error) {
	type answer struct {
		lines []string
		err   error
	}
	answered := make(chan answer, 1)
	tell := func(lines []string, err error) {
		select {
		case answered <- answer{lines, err}:
		default:
		}
	}
	asked := pl.loop.post(func() {
		if ctx.Err() == nil {
			pl.askTranslation(translate, lines, q, tell)
		}
	})
	if !asked {
		return nil, errStopped
	}
	select {
	case a := <-answered:
		return a.lines, a.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-pl.ctx.Done():
		return nil, errStopped
	}
}

// askTranslation calls translate with the lines and the query, on the
// loop, and tells what it answers, once it settles.
func (pl *plugin) askTranslation(translate jsFunc, lines []string, q app.TranslatorQuery, tell func([]string, error)) {
	if pl.stopping {
		tell(nil, errStopped)
		return
	}
	query := translatorQuery{From: q.From, To: q.To, Title: q.Title, Artist: q.Artist}
	v, err := translate(sobek.Undefined(), pl.fromGo(lines), pl.fromGo(query))
	if err != nil {
		tell(nil, thrown(err))
		return
	}
	pl.await(v, func(v sobek.Value, err error) {
		if err != nil {
			tell(nil, err)
			return
		}
		tell(pl.translationValue(v))
	})
}

// translationValue reads what a translator's translate gave: a list of
// strings. Anything else, or a list with a line that isn't one, is an
// error the app counts as an answer of the wrong number of lines.
func (pl *plugin) translationValue(v sobek.Value) ([]string, error) {
	if v == nil || sobek.IsUndefined(v) || sobek.IsNull(v) {
		return nil, nil
	}
	s, err := pl.stringify(sobek.Undefined(), v)
	if err != nil {
		return nil, thrown(err)
	}
	var out []string
	if s == nil || sobek.IsUndefined(s) || json.Unmarshal([]byte(s.String()), &out) != nil {
		return nil, errors.New("its answer isn't a list of lines")
	}
	return out, nil
}
