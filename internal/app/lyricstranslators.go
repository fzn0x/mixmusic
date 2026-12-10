package app

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The translators plugins add with api.lyrics.addTranslator (#678): a
// plugin translates the lines of lyrics, with a service its user brings a
// key to or on its own, and Settings › Playback › Lyrics › Translate with
// chooses it in place of Unison. MixMusic ships no such service and sends
// the lyrics only to the translator the user chose, while Translate is on
// above them: the plugin is asked once for each track's lines in a
// language, in batches, and what it answers is kept on disk with
// Unison's translations, apart by translator.

// translatorBatch is how many lines a translator gets at a time.
const translatorBatch = 40

// translatorWait is how long a translator may take to answer a batch.
var translatorWait = 20 * time.Second

// TranslatorQuery is what a translator is told besides the lines it
// translates.
type TranslatorQuery struct {
	// From is the language the lyrics are in, a code of ISO 639-1, "" when
	// not known; To the language to translate them into.
	From, To string
	// Title and Artist are the track's, for a translator that wants the
	// song's sense to go by.
	Title, Artist string
}

// PluginTranslator is a translator of lyrics a plugin adds.
type PluginTranslator struct {
	// Plugin is the ID of the plugin that adds it, and PluginName its name.
	Plugin, PluginName string
	// ID names it among its plugin's translators.
	ID string
	// Name is what Settings › Playback › Lyrics and the lyrics panel call
	// it, beside its plugin's name.
	Name string
	// Translate translates lines, a batch of the lyrics' lines none of
	// which is blank, and gives one translation for each, in order. It
	// returns once ctx ends.
	Translate func(ctx context.Context, lines []string, q TranslatorQuery) ([]string, error)
}

// Key is the translator's key in settings.Translation.LyricsTranslator.
func (t PluginTranslator) Key() string { return settings.PluginLyricsKey(t.Plugin, t.ID) }

// displayName is the translator as the user sees it, with its plugin, as
// "Pseudo (Translate Demo)".
func (t PluginTranslator) displayName() string {
	return locales.LyricsSourcePluginName(t.Name, t.PluginName)
}

// AddLyricsTranslator adds a plugin's translator of lyrics, in place of
// one of the same key, and returns what takes it away.
func (a *App) AddLyricsTranslator(t PluginTranslator) (remove func()) {
	p := &t
	a.lyricsTranslators.add(p)
	return func() { a.lyricsTranslators.remove(p) }
}

// LyricsTranslator is a translator a plugin adds, as the settings list it.
type LyricsTranslator struct {
	// Key names it in settings.Translation.LyricsTranslator.
	Key string
	// Name is its name with its plugin's.
	Name string
}

// LyricsTranslators lists the translators plugins add now, in the order
// they came.
func (c *Catalog) LyricsTranslators() []LyricsTranslator {
	var out []LyricsTranslator
	for _, t := range c.a.lyricsTranslators.all() {
		out = append(out, LyricsTranslator{t.Key(), t.displayName()})
	}
	return out
}

// LyricsTranslatorName names the translator key a plugin adds now, with
// its plugin; "" when none does, as when its plugin is off.
func (c *Catalog) LyricsTranslatorName(key string) string {
	if t, ok := c.a.lyricsTranslators.get(key); ok {
		return t.displayName()
	}
	return ""
}

// TranslateLyricsBy returns the translation of a track's lyrics into the
// language to, as the translator key a plugin adds makes it: the one kept
// on disk when there is one, else what the plugin translates, 40 lines at
// a time, which it then keeps. Blank lines aren't sent. The translation
// has no romanization.
func (c *Catalog) TranslateLyricsBy(ctx context.Context, track media.Track, l lyrics.Lyrics, to, key string) (lyrics.Translation, error) {
	t, ok := c.a.lyricsTranslators.get(key)
	if !ok {
		return lyrics.Translation{}, translatorError{key, errors.New(locales.LyricsTranslatorStopped())}
	}
	lines := make([]string, len(l.Lines))
	for i, line := range l.Lines {
		lines[i] = line.Text
	}
	// Another translator's translation of the lines is another.
	cached := translationKey(track.ID, to+"\x00"+key, lines)
	if tr, ok := c.a.translations.get(cached, len(lines)); ok {
		return tr, nil
	}
	tr, err := translateInBatches(ctx, t, track, lines, l.Language, to)
	if err != nil {
		log.Printf("mixmusic: the translation of the lyrics of %s by %s: %v", track.ID, key, err)
		return lyrics.Translation{}, translatorError{t.displayName(), err}
	}
	if err := c.a.translations.put(cached, tr); err != nil {
		log.Printf("mixmusic: keeping the translation of the lyrics of %s: %v", track.ID, err)
	}
	return tr, nil
}

// translateInBatches has t translate the lines that aren't blank, a batch
// at a time, each for translatorWait at most.
func translateInBatches(ctx context.Context, t *PluginTranslator, track media.Track, lines []string, from, to string) (lyrics.Translation, error) {
	var at []int
	for i, l := range lines {
		if strings.TrimSpace(l) != "" {
			at = append(at, i)
		}
	}
	q := TranslatorQuery{From: from, To: to, Title: track.Title}
	if len(track.Artists) > 0 {
		q.Artist = track.Artists[0].Name
	}
	tr := lyrics.Translation{From: from, To: to, Lines: make([]lyrics.TranslatedLine, len(lines))}
	for batch := range slices.Chunk(at, translatorBatch) {
		send := make([]string, len(batch))
		for i, at := range batch {
			send[i] = lines[at]
		}
		got, err := translateBatch(ctx, t, send, q)
		if err != nil {
			return lyrics.Translation{}, err
		}
		for i, at := range batch {
			// A line the translator gave back as it was needs no translation.
			if got[i] != lines[at] {
				tr.Lines[at].Text = got[i]
			}
		}
	}
	return tr, nil
}

// translateBatch asks t for the translation of lines, one for each.
func translateBatch(ctx context.Context, t *PluginTranslator, lines []string, q TranslatorQuery) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, translatorWait)
	defer cancel()
	got, err := t.Translate(ctx, lines, q)
	switch {
	case err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded):
		return nil, errors.New(locales.LyricsTranslatorTooLong())
	case err != nil:
		return nil, err
	case len(got) != len(lines):
		return nil, errors.New(locales.LyricsTranslatorNoLines())
	}
	return got, nil
}

// translatorError is a translator failing to translate lyrics, in the
// words the lyrics show it with: naming the translator, which is the
// translator's name with its plugin's, or its key when it isn't there.
type translatorError struct {
	translator string
	err        error
}

func (e translatorError) Error() string {
	return locales.LyricsTranslatorFailed(e.translator, e.err.Error())
}
func (e translatorError) Unwrap() error { return e.err }

// lyricsTranslators are the translators of lyrics plugins add, in the
// order they came. Its methods are safe for concurrent use; the zero value
// has none.
type lyricsTranslators struct {
	mu   sync.Mutex
	list []*PluginTranslator
}

// add adds t, in place of a translator of its key.
func (p *lyricsTranslators) add(t *PluginTranslator) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.list = slices.DeleteFunc(p.list, func(o *PluginTranslator) bool { return o.Key() == t.Key() })
	p.list = append(p.list, t)
}

// remove takes t away.
func (p *lyricsTranslators) remove(t *PluginTranslator) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if i := slices.Index(p.list, t); i >= 0 {
		p.list = slices.Delete(p.list, i, i+1)
	}
}

// get returns the translator of key.
func (p *lyricsTranslators) get(key string) (*PluginTranslator, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, t := range p.list {
		if t.Key() == key {
			return t, true
		}
	}
	return nil, false
}

// all returns the translators, in the order they came.
func (p *lyricsTranslators) all() []*PluginTranslator {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.list)
}
