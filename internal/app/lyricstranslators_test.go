package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

// fakeTranslator is a plugin's translator in a test: it answers each line
// with its own words in capitals, and keeps the batches it was asked.
type fakeTranslator struct {
	mu      sync.Mutex
	batches [][]string
	queries []TranslatorQuery
	answer  func(ctx context.Context, lines []string) ([]string, error)
}

func (f *fakeTranslator) translate(ctx context.Context, lines []string, q TranslatorQuery) ([]string, error) {
	f.mu.Lock()
	f.batches = append(f.batches, lines)
	f.queries = append(f.queries, q)
	f.mu.Unlock()
	if f.answer != nil {
		return f.answer(ctx, lines)
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.ToUpper(l)
	}
	return out, nil
}

func (f *fakeTranslator) asked() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.batches)
}

func addFakeTranslator(t *testing.T, c *Catalog, f *fakeTranslator) string {
	t.Helper()
	tr := PluginTranslator{Plugin: "demo", PluginName: "Demo", ID: "caps", Name: "Capitals", Translate: f.translate}
	t.Cleanup(c.a.AddLyricsTranslator(tr))
	return tr.Key()
}

// TestTranslateLyricsByKept has a plugin's translator translate the lines
// that aren't blank, once, then reads the translation from disk.
func TestTranslateLyricsByKept(t *testing.T) {
	c, ts := newTranslationCatalog(t, t.TempDir())
	f := &fakeTranslator{}
	key := addFakeTranslator(t, c, f)
	ly := lyrics.Lyrics{Language: "ja", Lines: []lyrics.Line{{Text: "a b"}, {Text: ""}, {Text: " "}, {Text: "c"}}}
	track := media.Track{ID: "yt:abcdefghijk", Title: "Kites", Artists: []media.Ref{{Name: "Someone"}}}
	tr, err := c.TranslateLyricsBy(context.Background(), track, ly, "en", key)
	if err != nil || len(tr.Lines) != 4 || tr.Lines[0].Text != "A B" || tr.Lines[1].Text != "" || tr.Lines[2].Text != "" || tr.Lines[3].Text != "C" {
		t.Fatalf("translation = %+v, %v", tr, err)
	}
	if got := f.batches[0]; len(got) != 2 || got[0] != "a b" || got[1] != "c" {
		t.Errorf("the translator was sent %q: only the lines with words", got)
	}
	if q := f.queries[0]; q != (TranslatorQuery{From: "ja", To: "en", Title: "Kites", Artist: "Someone"}) {
		t.Errorf("the translator was told %+v", q)
	}
	if _, err := c.TranslateLyricsBy(context.Background(), track, ly, "en", key); err != nil || f.asked() != 1 {
		t.Errorf("a second translation asked the plugin again (%d asks), %v", f.asked(), err)
	}
	if _, err := c.TranslateLyricsBy(context.Background(), track, ly, "fr", key); err != nil || f.asked() != 2 {
		t.Errorf("a translation into another language asked %d times, want 2, %v", f.asked(), err)
	}
	if ts.asks.Load() != 0 {
		t.Errorf("Unison was asked %d times for a plugin's translation", ts.asks.Load())
	}
}

// TestTranslateLyricsByBatches asks a long song's lines 40 at a time.
func TestTranslateLyricsByBatches(t *testing.T) {
	c, _ := newTranslationCatalog(t, t.TempDir())
	f := &fakeTranslator{}
	key := addFakeTranslator(t, c, f)
	var ly lyrics.Lyrics
	for i := range 95 {
		ly.Lines = append(ly.Lines, lyrics.Line{Text: fmt.Sprintf("line %d", i)})
	}
	tr, err := c.TranslateLyricsBy(context.Background(), kites, ly, "en", key)
	if err != nil || len(tr.Lines) != 95 || tr.Lines[94].Text != "LINE 94" {
		t.Fatalf("translation = %d lines, %v", len(tr.Lines), err)
	}
	var sizes []int
	for _, b := range f.batches {
		sizes = append(sizes, len(b))
	}
	if fmt.Sprint(sizes) != "[40 40 15]" {
		t.Errorf("batches of %v lines, want [40 40 15]", sizes)
	}
}

// TestTranslateLyricsByApart keeps two translators' translations apart.
func TestTranslateLyricsByApart(t *testing.T) {
	c, _ := newTranslationCatalog(t, t.TempDir())
	one := &fakeTranslator{}
	key := addFakeTranslator(t, c, one)
	other := &fakeTranslator{answer: func(_ context.Context, lines []string) ([]string, error) {
		return []string{"other " + lines[0], "other " + lines[1]}, nil
	}}
	t.Cleanup(c.a.AddLyricsTranslator(PluginTranslator{Plugin: "demo", PluginName: "Demo", ID: "other", Name: "Other", Translate: other.translate}))
	a, err := c.TranslateLyricsBy(context.Background(), kites, kiteLyrics, "en", key)
	b, err2 := c.TranslateLyricsBy(context.Background(), kites, kiteLyrics, "en", "demo.other")
	if err != nil || err2 != nil || a.Lines[0].Text == b.Lines[0].Text || other.asked() != 1 {
		t.Errorf("translations = %+v and %+v, %v, %v", a, b, err, err2)
	}
}

// TestTranslateLyricsByFails names the plugin when its translator throws,
// answers the wrong number of lines, or takes too long, and keeps none of
// them.
func TestTranslateLyricsByFails(t *testing.T) {
	for name, tc := range map[string]struct {
		answer func(ctx context.Context, lines []string) ([]string, error)
		reason string
	}{
		"throws":    {func(context.Context, []string) ([]string, error) { return nil, errors.New("Error: no key") }, "Error: no key"},
		"wrong":     {func(context.Context, []string) ([]string, error) { return []string{"one"}, nil }, "a line for each line"},
		"too slow":  {func(ctx context.Context, _ []string) ([]string, error) { <-ctx.Done(); return nil, ctx.Err() }, "too long"},
		"no answer": {func(context.Context, []string) ([]string, error) { return nil, nil }, "a line for each line"},
	} {
		t.Run(name, func(t *testing.T) {
			if name == "too slow" {
				old := translatorWait
				translatorWait = 20 * time.Millisecond
				t.Cleanup(func() { translatorWait = old })
			}
			c, _ := newTranslationCatalog(t, t.TempDir())
			f := &fakeTranslator{answer: tc.answer}
			key := addFakeTranslator(t, c, f)
			_, err := c.TranslateLyricsBy(context.Background(), kites, kiteLyrics, "en", key)
			if err == nil || !strings.Contains(err.Error(), "Capitals (Demo)") || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("error = %v, want one naming Capitals (Demo) and %q", err, tc.reason)
			}
			f.answer = nil
			if _, err := c.TranslateLyricsBy(context.Background(), kites, kiteLyrics, "en", key); err != nil || f.asked() < 2 {
				t.Errorf("a failure was kept: %v after %d asks", err, f.asked())
			}
		})
	}
}

// TestTranslateLyricsByGone fails for a translator whose plugin is off,
// without asking Unison.
func TestTranslateLyricsByGone(t *testing.T) {
	c, ts := newTranslationCatalog(t, t.TempDir())
	f := &fakeTranslator{}
	remove := c.a.AddLyricsTranslator(PluginTranslator{Plugin: "demo", PluginName: "Demo", ID: "caps", Name: "Capitals", Translate: f.translate})
	if got := c.LyricsTranslatorName("demo.caps"); got != "Capitals (Demo)" {
		t.Errorf("name = %q", got)
	}
	remove()
	if got := c.LyricsTranslatorName("demo.caps"); got != "" || len(c.LyricsTranslators()) != 0 {
		t.Errorf("a translator that was removed is named %q, among %v", got, c.LyricsTranslators())
	}
	if _, err := c.TranslateLyricsBy(context.Background(), kites, kiteLyrics, "en", "demo.caps"); err == nil || f.asked() != 0 || ts.asks.Load() != 0 {
		t.Errorf("error %v, translator asked %d times, Unison %d", err, f.asked(), ts.asks.Load())
	}
}
