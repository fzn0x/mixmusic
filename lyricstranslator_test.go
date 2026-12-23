package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// pseudoTranslator is a translator a plugin adds, in a test: it writes
// "~" before each line, and counts what it was asked.
type pseudoTranslator struct {
	asks atomic.Int32
	fail error
}

func (p *pseudoTranslator) translate(_ context.Context, lines []string, _ app.TranslatorQuery) ([]string, error) {
	p.asks.Add(1)
	if p.fail != nil {
		return nil, p.fail
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = "~" + l
	}
	return out, nil
}

// addPseudo adds the translator "pseudo" of the plugin "demo", named
// "Pseudo (Demo)", to s's app.
func addPseudo(t *testing.T, s *shell, p *pseudoTranslator) {
	t.Helper()
	t.Cleanup(s.a.AddLyricsTranslator(app.PluginTranslator{Plugin: "demo", PluginName: "Demo", ID: "pseudo", Name: "Pseudo", Translate: p.translate}))
}

// lyricsUntil shows the lyrics until what holds appears in them, for 5
// seconds at most.
func lyricsUntil(t *testing.T, texts func() []string, what string, holds func([]string) bool) []string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got := texts()
		if holds(got) || time.Now().After(deadline) {
			if !holds(got) {
				t.Fatalf("waiting for %s: %q", what, got)
			}
			return got
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestLyricsTranslatorShows shows the translation a plugin's translator
// gives under the lyrics once the user chose it, asking nothing of it
// before, and says so in the switch's tip.
func TestLyricsTranslatorShows(t *testing.T) {
	s, texts := lyricsIn(t, "ja", nil)
	p := &pseudoTranslator{}
	addPseudo(t, s, p)
	// Translate on, but Unison is the translator: the plugin isn't asked.
	s.setPref(func(st *settings.Settings) {
		st.LyricsTranslate = []string{"ja"}
		st.LyricsTranslator = ""
	})
	s.loads["lyrics-translation:"+testTracks[0].ID+":en"] = &loaded[translated]{done: true, value: kiteTranslation}
	texts()
	if p.asks.Load() != 0 {
		t.Fatalf("the translator was asked %d times before it was chosen", p.asks.Load())
	}
	// Chosen, but Translate is off for this language.
	s.setPref(func(st *settings.Settings) {
		st.LyricsTranslator = "demo.pseudo"
		st.LyricsTranslate = nil
	})
	texts()
	if p.asks.Load() != 0 {
		t.Fatalf("the translator was asked %d times while Translate is off", p.asks.Load())
	}
	s.setPref(func(st *settings.Settings) { st.LyricsTranslate = []string{"ja"} })
	got := lyricsUntil(t, texts, "the plugin's translation", func(got []string) bool { return slices.Contains(got, "~紙の凧") })
	if i := slices.Index(got, "紙の凧"); i < 0 || got[i+1] != "~紙の凧" || slices.Contains(got, "Paper kite") {
		t.Errorf("translated by the plugin: %q", got)
	}
	texts()
	texts()
	if p.asks.Load() != 1 {
		t.Errorf("the translator was asked %d times for one track's lines, want 1", p.asks.Load())
	}
}

// TestLyricsTranslatorFails names the plugin beside the lyrics when its
// translator fails, with a way to try again, and the lyrics show as they
// are.
func TestLyricsTranslatorFails(t *testing.T) {
	s, texts := lyricsIn(t, "ja", nil)
	p := &pseudoTranslator{fail: errors.New("Error: no key")}
	addPseudo(t, s, p)
	s.setPref(func(st *settings.Settings) { st.LyricsTranslate, st.LyricsTranslator = []string{"ja"}, "demo.pseudo" })
	got := lyricsUntil(t, texts, "the failure", func(got []string) bool {
		return slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, "couldn't translate") })
	})
	if !slices.Contains(got, "Pseudo (Demo) couldn't translate the lyrics: Error: no key") || !slices.Contains(got, "try again") || !slices.Contains(got, "紙の凧") {
		t.Fatalf("a failed translator: %q", got)
	}
	p.fail = nil
	tt := testerOf(t, s, 1280, 900)
	tt.Frame()
	click(t, s, tt, "try again")
	lyricsUntil(t, texts, "the translation after try again", func(got []string) bool { return slices.Contains(got, "~空へ") })
}

// TestLyricsTranslatorRow lists the translators plugins add in Settings ›
// Playback › Lyrics, and has the user choose one; without one, there is no
// such row.
func TestLyricsTranslatorRow(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/playback")
	if slices.Contains(tt.Texts(), "Translate with") {
		t.Errorf("a row that chooses a translator, with none to choose: %q", tt.Texts())
	}
	addPseudo(t, s, &pseudoTranslator{})
	// Nothing tells the window of a translator added: the page is made
	// again, as when it opens.
	s.touch()
	show(s, tt, "/settings/playback")
	if !slices.Contains(tt.Texts(), "Translate with") {
		t.Fatalf("no row that chooses a translator: %q", tt.Texts())
	}
	s.setPref(func(st *settings.Settings) { st.LyricsTranslator = "demo.pseudo" })
	if got := s.activeTranslator(); got != "demo.pseudo" {
		t.Errorf("the translator chosen is %q", got)
	}
	// Its plugin off, Unison translates again.
	s.a.AddLyricsTranslator(app.PluginTranslator{Plugin: "demo", PluginName: "Demo", ID: "pseudo", Name: "Pseudo"})()
	if got := s.activeTranslator(); got != "" {
		t.Errorf("a translator whose plugin is off is chosen: %q", got)
	}
}
