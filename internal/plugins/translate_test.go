package plugins

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/lyrics"
)

const shouter = `
export default function activate(api) {
  api.lyrics.addTranslator({
    id: "shout",
    name: "Shout",
    async translate(lines, query) {
      switch (query.title) {
        case "Throws": throw new Error("no key");
        case "Short": return lines.slice(1);
        case "Odd": return 42;
        case "Slow": return new Promise(() => {});
      }
      return lines.map((l) => l.toUpperCase() + " " + query.from + ">" + query.to + " " + query.artist);
    },
  });
}`

var songLines = lyrics.Lyrics{Language: "ja", Lines: []lyrics.Line{{Text: "one"}, {Text: ""}, {Text: "two"}}}

// TestLyricsTranslator has the app ask a plugin's translator for the
// lines of a track, and read its answer; a translator that throws,
// answers another number of lines or something else, names its plugin.
func TestLyricsTranslator(t *testing.T) {
	h := newTestHost(t)
	h.install("demo", manifest("demo"), map[string]string{"index.js": shouter})
	h.enable("demo")
	catalog := h.a.Services().Catalog
	h.wait("the translator", func() bool { return catalog.LyricsTranslatorName("demo.shout") != "" })
	if got := catalog.LyricsTranslatorName("demo.shout"); got != "Shout (DEMO)" {
		t.Errorf("the translator is named %q", got)
	}
	// Each title is a track of its own: what is translated is kept.
	ask := func(title string) (lyrics.Translation, error) {
		id := "k" + strings.Repeat(string(rune('a'+len(title))), 10)
		return catalog.TranslateLyricsBy(context.Background(), songTitled(id, title), songLines, "en", "demo.shout")
	}
	tr, err := ask("Song")
	if err != nil || len(tr.Lines) != 3 || tr.Lines[0].Text != "ONE ja>en Artist" || tr.Lines[1].Text != "" || tr.Lines[2].Text != "TWO ja>en Artist" {
		t.Fatalf("translation = %+v, %v", tr, err)
	}
	for title, says := range map[string]string{"Throws": "no key", "Short": "a line for each line", "Odd": "isn't a list of lines"} {
		if _, err := ask(title); err == nil || !strings.Contains(err.Error(), "Shout (DEMO)") || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v, not naming Shout (DEMO) and %q", title, err, says)
		}
	}
}

// TestLyricsTranslatorGoes takes a translator away as its plugin stops,
// and stops waiting for one whose plugin stopped.
func TestLyricsTranslatorGoes(t *testing.T) {
	h := newTestHost(t)
	h.install("demo", manifest("demo"), map[string]string{"index.js": shouter})
	h.enable("demo")
	catalog := h.a.Services().Catalog
	h.wait("the translator", func() bool { return catalog.LyricsTranslatorName("demo.shout") != "" })
	done := make(chan error, 1)
	go func() {
		_, err := catalog.TranslateLyricsBy(context.Background(), songTitled("lllllllllll", "Slow"), songLines, "en", "demo.shout")
		done <- err
	}()
	time.Sleep(100 * time.Millisecond)
	h.enable()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "plugin stopped") {
			t.Errorf("the translation: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the translation waits on a plugin that stopped")
	}
	h.wait("the translator to go", func() bool { return catalog.LyricsTranslatorName("demo.shout") == "" })
}

// TestLyricsTranslatorRefused fails a plugin that adds a translator
// MixMusic can't list, saying why.
func TestLyricsTranslatorRefused(t *testing.T) {
	h := newTestHost(t)
	for id, translator := range map[string]string{
		"noname":      `{ id: "a", name: " ", translate: () => [] }`,
		"long":        `{ id: "a", name: "` + strings.Repeat("n", 61) + `", translate: () => [] }`,
		"badid":       `{ id: "A b", name: "A", translate: () => [] }`,
		"notranslate": `{ id: "a", name: "A" }`,
	} {
		h.install(id, manifest(id), map[string]string{"index.js": "export default (api) => { api.lyrics.addTranslator(" + translator + ") }"})
	}
	h.enable("noname", "long", "badid", "notranslate")
	want := map[string]string{"noname": "name is empty", "long": "longer than 60", "badid": "lowercase letters", "notranslate": "translate is not a function"}
	for id, says := range want {
		h.wait(id+" to fail", func() bool { return h.Failure(id) != "" })
		if f := h.Failure(id); !strings.Contains(f, says) {
			t.Errorf("%s failed with %q, not saying %q", id, f, says)
		}
	}
	if got := h.a.Services().Catalog.LyricsTranslators(); len(got) != 0 {
		t.Errorf("a translator refused was added: %+v", got)
	}
}

// TestPseudoTranslator runs the community's Pseudo Translator, as the
// JavaScript its TypeScript compiles to, over the lines of a track.
func TestPseudoTranslator(t *testing.T) {
	src := filepath.Join("..", "..", "community", "plugins", "pseudo-translator")
	js, err := os.ReadFile(filepath.Join(src, "index.js"))
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("the pseudo-translator plugin isn't compiled: CI runs bun run build:plugins before the tests")
		}
		t.Skip("the pseudo-translator plugin isn't compiled: run bun run build:plugins")
	}
	manifest, err := os.ReadFile(filepath.Join(src, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	h := newTestHost(t)
	h.install("pseudo-translator", string(manifest), map[string]string{"index.js": string(js)})
	h.enable("pseudo-translator")
	catalog := h.a.Services().Catalog
	h.wait("the translator", func() bool { return catalog.LyricsTranslatorName("pseudo-translator.pseudo") != "" })
	if got := catalog.LyricsTranslatorName("pseudo-translator.pseudo"); got != "Pseudo (Pseudo Translator)" {
		t.Errorf("the translator is named %q", got)
	}
	tr, err := catalog.TranslateLyricsBy(context.Background(), songTitled("mmmmmmmmmmm", "Song"), songLines, "en", "pseudo-translator.pseudo")
	if err != nil || len(tr.Lines) != 3 || tr.Lines[0].Text != "[óñé]" || tr.Lines[1].Text != "" || tr.Lines[2].Text != "[twó]" {
		t.Errorf("translation = %+v, %v", tr, err)
	}
}
