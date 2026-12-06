package romaji

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ikawaha/kagome-dict/dict"
	"github.com/ikawaha/kagome/v2/tokenizer"
	"golang.org/x/text/unicode/norm"
)

// The features of the words of the IPA dictionary, as kagome's tokens
// have them: their parts of speech, from the widest, then how they
// inflect, the form found in a dictionary, and their reading and their
// pronunciation, in katakana.
const (
	featurePOS, featurePOS2        = 0, 1
	featureInflection, featureBase = 4, 6
	featureReading, featureSpoken  = 7, 8
)

// Romanizer writes lines of Japanese in romaji, its kanji read as the IPA
// dictionary reads them, word by word. It is safe for concurrent use.
type Romanizer struct{ t *tokenizer.Tokenizer }

// NewRomanizer returns a Romanizer reading words in d, the IPA dictionary
// of kagome, as dict.LoadDictFile loads it.
func NewRomanizer(d *dict.Dict) (*Romanizer, error) {
	t, err := tokenizer.New(d, tokenizer.OmitBosEos())
	if err != nil {
		return nil, err
	}
	return &Romanizer{t}, nil
}

// Line writes a line of lyrics in romaji, word by word as romaji is
// written: "今日は良い天気" is "kyō wa yoi tenki". The particles は, へ and
// を are wa, e and o, the endings of verbs join them (食べた, tabeta), and
// long vowels take a macron. Latin letters, digits and punctuation stay as
// they are, Japanese punctuation as its Latin kin (、 is a comma). A line
// with nothing Japanese in it is "".
func (r *Romanizer) Line(s string) string { text, _ := lineWords(s, nil, r.words); return text }

// KanaLine writes the kana of a line in romaji, as Kana does, and leaves
// its kanji as they are, a word apart: what romaji is without the
// dictionary. A line with nothing Japanese in it is "".
func KanaLine(s string) string { text, _ := lineWords(s, nil, kanaWords); return text }

// Words writes a line of lyrics in romaji, as Line does, and each of its
// words, those of a line synced word by word, as the part of the romaji
// it became: a word is found in the line after the one before, as lyrics
// time them. A word that is part of a word of the dictionary, as 名 of
// 名前, takes the share of its romaji its letters do, "na" of "namae".
// The words are nil when one isn't found in the line.
func (r *Romanizer) Words(s string, words []string) (string, []string) {
	return lineWords(s, words, r.words)
}

// KanaWords writes a line of lyrics in romaji, as KanaLine does, and each
// of its words, as Words does.
func KanaWords(s string, words []string) (string, []string) { return lineWords(s, words, kanaWords) }

// mark is where a piece of a line ends, src in its bytes, and where its
// romaji ends, out in the romaji's.
type mark struct{ src, out int }

// lineWords writes s in romaji: its parts in Japanese as conv writes them,
// the rest as it is, with a space between a word in romaji and one in
// Latin letters that touched; and the romaji of each of words, as Words
// does, when words isn't nil.
func lineWords(s string, words []string, conv func(ja string) (string, []mark)) (string, []string) {
	if !Japanese(s) {
		return "", nil
	}
	orig := s
	s = norm.NFKC.String(s)
	var (
		b     strings.Builder
		marks []mark
	)
	for at := 0; at < len(s); {
		// The part of s up to where it turns Japanese, or turns back.
		rest := s[at:]
		ja := japaneseRune(firstRune(rest))
		end := strings.IndexFunc(rest, func(r rune) bool { return japaneseRune(r) != ja })
		if end < 0 {
			end = len(rest)
		}
		part := rest[:end]
		var pieces []mark
		if ja {
			part, pieces = conv(part)
		} else {
			for i, r := range part {
				pieces = append(pieces, mark{i + utf8.RuneLen(r), i + utf8.RuneLen(r)})
			}
		}
		if part != "" {
			if b.Len() > 0 && spaced(lastRune(b.String()), firstRune(part)) {
				b.WriteByte(' ')
			}
			base := b.Len()
			b.WriteString(part)
			for _, m := range pieces {
				marks = append(marks, mark{at + m.src, base + m.out})
			}
		}
		at += end
		marks = append(marks, mark{at, b.Len()})
	}
	text, marks := trimmed(b.String(), marks)
	if words == nil {
		return text, nil
	}
	out := make([]string, len(words))
	from := 0
	for i, w := range words {
		k := strings.Index(orig[from:], w)
		if k < 0 {
			return text, nil
		}
		start, end := from+k, from+k+len(w)
		from = end
		// The line in romaji is of the line made NFKC, as its words are.
		a := outAt(text, s, marks, len(norm.NFKC.String(orig[:start])))
		z := outAt(text, s, marks, len(norm.NFKC.String(orig[:end])))
		out[i] = strings.TrimSpace(text[a:max(a, z)])
	}
	return text, out
}

// trimmed returns text without the space at its ends, and its marks
// where they are in it.
func trimmed(text string, marks []mark) (string, []mark) {
	lead := len(text) - len(strings.TrimLeftFunc(text, unicode.IsSpace))
	text = strings.TrimSpace(text)
	for i := range marks {
		marks[i].out = min(max(marks[i].out-lead, 0), len(text))
	}
	return text, marks
}

// outAt returns where the romaji text of the bytes of s before at ends, by
// its marks: at a mark, or as far into the piece at is in as at is, by
// their runes.
func outAt(text, s string, marks []mark, at int) int {
	prevSrc, prevOut := 0, 0
	for _, m := range marks {
		if at > m.src {
			prevSrc, prevOut = m.src, m.out
			continue
		}
		if at == m.src {
			return m.out
		}
		n := utf8.RuneCountInString(text[prevOut:max(prevOut, m.out)])
		k := n * utf8.RuneCountInString(s[prevSrc:at]) / max(utf8.RuneCountInString(s[prevSrc:m.src]), 1)
		off := prevOut
		for range k {
			_, size := utf8.DecodeRuneInString(text[off:])
			off += size
		}
		return off
	}
	return len(text)
}

// japaneseRune tells the runes a part of a line in Japanese holds: kana,
// kanji, and the punctuation of Japanese, which the dictionary knows.
func japaneseRune(r rune) bool {
	return IsKana(r) || unicode.Is(unicode.Han, r) || r >= 0x3000 && r <= 0x303f || r == '・'
}

// spaced tells whether a space goes between what ends with a and what
// starts with b, Japanese in romaji on one side, the rest on the other:
// between two words, but not before punctuation, nor after an opening
// bracket.
func spaced(a, b rune) bool {
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	return (word(a) || closing(a)) && (word(b) || opening(b))
}

func firstRune(s string) rune { r, _ := utf8.DecodeRuneInString(s); return r }
func lastRune(s string) rune  { r, _ := utf8.DecodeLastRuneInString(s); return r }

// punctuation is the Latin kin of the punctuation of Japanese.
var punctuation = map[string]string{
	"、": ",", "。": ".", "「": "“", "」": "”", "『": "“", "』": "”",
	"【": "[", "】": "]", "〔": "(", "〕": ")", "〈": "<", "〉": ">", "《": "«", "》": "»",
	"〜": "~", "〝": "“", "〟": "”", "・": " ", "　": " ",
}

func opening(r rune) bool { return strings.ContainsRune("“‘([{<«", r) }
func closing(r rune) bool { return strings.ContainsRune("”’)]}>»,.!?:;", r) }

// words writes the words of a part of a line in Japanese in romaji, a
// piece at a time, spaced as romaji is.
type words struct {
	b strings.Builder
	// kana is the katakana of the word under way, not yet in romaji, and
	// glue set after an opening bracket, which the next word goes on.
	kana []rune
	glue bool
	// marks are where the pieces of the part taken in end, and their
	// romaji; waiting those of the pieces whose kana wait in kana, out
	// counting the runes of kana that are theirs.
	marks, waiting []mark
}

// flush writes the word under way.
func (w *words) flush() {
	if len(w.kana) > 0 {
		start := w.b.Len()
		w.b.WriteString(kana(w.kana))
		last := start
		for _, m := range w.waiting {
			// A piece's romaji ends where the romaji of the kana up to its
			// end would: the next kana may change it, as ッ does, so it keeps
			// within what was written.
			out := min(max(start+len(kana(w.kana[:m.out])), last), w.b.Len())
			w.marks = append(w.marks, mark{m.src, out})
			last = out
		}
		w.kana = w.kana[:0]
	}
	w.waiting = w.waiting[:0]
}

// took tells that the part's bytes up to end are taken in: their kana wait
// in kana, or they are written.
func (w *words) took(end int) {
	if len(w.kana) > 0 {
		w.waiting = append(w.waiting, mark{end, len(w.kana)})
		return
	}
	w.marks = append(w.marks, mark{end, w.b.Len()})
}

// tookKana tells that the kana of the part from at to its bytes' end, the
// surface of the last runes of kana, are taken in, a rune at a time where
// they are as many as its runes.
func (w *words) tookKana(surface string, at int) {
	if utf8.RuneCountInString(surface) <= len(w.kana) {
		n := len(w.kana) - utf8.RuneCountInString(surface)
		for i, r := range surface {
			n++
			w.waiting = append(w.waiting, mark{at + i + utf8.RuneLen(r), n})
		}
		return
	}
	w.took(at + len(surface))
}

// done returns the part in romaji, and its marks.
func (w *words) done() (string, []mark) {
	w.flush()
	return trimmed(w.b.String(), w.marks)
}

// word starts a word: after a space, but at the start and after an
// opening bracket.
func (w *words) word() {
	w.flush()
	if w.b.Len() > 0 && !w.glue {
		w.b.WriteByte(' ')
	}
	w.glue = false
}

// literal writes a word as it is, as kanji whose reading is unknown.
func (w *words) literal(s string) {
	w.word()
	w.b.WriteString(s)
}

// symbol writes punctuation as its Latin kin: an opening bracket before
// the next word, other punctuation after the word before.
func (w *words) symbol(s string) {
	for _, r := range s {
		p, ok := punctuation[string(r)]
		if !ok {
			p = string(r)
		}
		switch {
		case strings.TrimSpace(p) == "":
			w.flush()
		case opening(firstRune(p)):
			w.word()
			w.b.WriteString(p)
			w.glue = true
		default:
			w.flush()
			w.b.WriteString(p)
			w.glue = false
		}
	}
}

// kanaWords writes a part of a line in Japanese as KanaLine does: each run
// of kana in romaji, each of kanji as it is, a word apart.
func kanaWords(s string) (string, []mark) {
	var w words
	for at := 0; at < len(s); {
		rest := s[at:]
		r := firstRune(rest)
		kind := runeKind(r)
		end := len(string(r))
		if kind != 0 {
			if i := strings.IndexFunc(rest, func(r rune) bool { return runeKind(r) != kind }); i > 0 {
				end = i
			} else if i < 0 {
				end = len(rest)
			}
		}
		part := rest[:end]
		switch kind {
		case 'k':
			w.word()
			w.kana = append(w.kana, guessLong(katakana(part))...)
			w.tookKana(part, at)
		case 'h':
			w.literal(part)
			w.took(at + end)
		default:
			w.symbol(part)
			w.took(at + end)
		}
		at += end
	}
	return w.done()
}

// runeKind tells kana, 'k', from kanji, 'h', and from the rest, 0.
func runeKind(r rune) rune {
	switch {
	case IsKana(r):
		return 'k'
	case unicode.Is(unicode.Han, r):
		return 'h'
	}
	return 0
}

// words writes a part of a line in Japanese in romaji, as Line does.
func (r *Romanizer) words(s string) (string, []mark) {
	var w words
	// prev are the features of the word before, nil after punctuation.
	var prev []string
	for _, t := range r.t.Tokenize(s) {
		end := t.Position + len(t.Surface)
		switch {
		case !Japanese(t.Surface):
			w.symbol(t.Surface)
			w.took(end)
			prev = nil
			continue
		case strings.Trim(t.Surface, "ーｰ") == "":
			// Long vowel marks alone lengthen the word before.
			w.kana = append(w.kana, katakana(t.Surface)...)
			w.took(end)
			continue
		}
		f := t.Features()
		k := reading(t.Surface, f)
		switch {
		case k == nil:
			w.literal(t.Surface)
			w.took(end)
			prev = nil
			continue
		case !joins(f, prev, t.Surface):
			w.word()
		case f[featurePOS] == "助動詞" && string(k) == "ウ" && len(w.kana) > 0:
			// The う of will lengthens the o before it: 行こう, ikō.
			if syl, _ := syllable(w.kana, len(w.kana)-1); vowelOf(syl) == 'o' {
				k = []rune{'ー'}
			}
		}
		w.kana = append(w.kana, k...)
		// A word of kana alone, read as written, is marked a kana at a time.
		if utf8.RuneCountInString(t.Surface) == len(k) && !strings.ContainsFunc(t.Surface, func(r rune) bool { return !IsKana(r) }) {
			w.tookKana(t.Surface, t.Position)
		} else {
			w.took(end)
		}
		prev = f
	}
	return w.done()
}

// particles are the particles kana write otherwise than they sound.
var particles = map[string]string{"は": "ワ", "へ": "エ", "を": "オ"}

// reading returns the reading of a word in katakana, its long vowels
// marked with ー where its pronunciation has them, as ou of 東京, tōkyō,
// but not that of 思う, omou; nil when the dictionary has none and its
// surface is not kana alone.
func reading(surface string, f []string) []rune {
	if len(f) > featurePOS && f[featurePOS] == "助詞" {
		if k, ok := particles[surface]; ok {
			return []rune(k)
		}
	}
	if len(f) <= featureSpoken || f[featureReading] == "*" || f[featureReading] == "" {
		if strings.ContainsFunc(surface, func(r rune) bool { return !IsKana(r) }) {
			return nil
		}
		return guessLong(katakana(surface))
	}
	read, spoken := []rune(f[featureReading]), []rune(f[featureSpoken])
	if len(read) != len(spoken) {
		return guessLong(read)
	}
	for i := 1; i < len(read); i++ {
		switch {
		case spoken[i] == 'ー' && read[i] != 'ー':
			// ou, oo, uu, aa and ee take a macron; ii and ei stay.
			syl, _ := syllable(read, i-1)
			if long(vowelOf(syl), read[i]) {
				read[i] = 'ー'
			}
		case read[i] == 'ハ' && spoken[i] == 'ワ', read[i] == 'ヘ' && spoken[i] == 'エ':
			// こんにちは, konnichiwa.
			read[i] = spoken[i]
		}
	}
	return read
}

// long tells whether the kana k after the vowel v lengthens it, in the
// words of the dictionary whose pronunciation makes them one long vowel.
func long(v, k rune) bool {
	switch k {
	case 'ウ', 'ゥ':
		return v == 'o' || v == 'u'
	case 'オ', 'ォ':
		return v == 'o'
	case 'ア', 'ァ':
		return v == 'a'
	case 'エ', 'ェ':
		return v == 'e'
	}
	return false
}

// joins tells whether a word of the features f goes on the word before,
// of the features prev, without a space, as romaji writes them: endings
// and auxiliaries on their verb (食べた, tabeta; 食べて, tabete; 愛してる,
// aishiteru), suffixes on their noun (君たち, kimitachi), and what follows
// a prefix. Particles and the rest are words of their own.
func joins(f, prev []string, surface string) bool {
	if prev == nil || len(f) <= featurePOS2 || len(prev) <= featurePOS2 {
		return false
	}
	pos, sub, before := f[featurePOS], f[featurePOS2], prev[featurePOS]
	inflects := before == "動詞" || before == "形容詞" || before == "助動詞"
	switch {
	case before == "接頭詞":
		return true
	case sub == "接尾":
		return true
	case pos == "助動詞":
		// But the copula, as でしょう in 晴れるでしょう, hareru deshō, and
		// not the だ of the past, as in 飲んだ, nonda.
		return inflects && (len(f) <= featureBase || !slices.Contains([]string{"特殊・ダ", "特殊・デス"}, f[featureInflection]) && f[featureBase] != "らしい")
	case pos == "助詞" && sub == "接続助詞":
		return inflects && slices.Contains([]string{"て", "で", "ば", "ちゃ", "じゃ"}, surface)
	case pos == "動詞" && sub == "非自立":
		// The contractions of て and a verb: てる, ちゃう, とく.
		return inflects && strings.ContainsRune("てでちじとど", firstRune(surface))
	}
	return false
}
