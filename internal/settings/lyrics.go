package settings

import (
	"math"
	"regexp"
	"slices"
	"strings"
)

// The ways of showing lyrics in Latin letters (LyricsRomanize).
const (
	// RomanizeUnder shows each line in Latin letters under it.
	RomanizeUnder = "under"
	// RomanizeOnly shows the lines in Latin letters in place of theirs.
	RomanizeOnly = "only"
)

// The ways of showing a translation alongside lyrics (LyricsTranslateMode).
const (
	// TranslateUnder shows the translated line under the original line.
	TranslateUnder = "under"
	// TranslateAbove shows the translated line above the original line.
	TranslateAbove = "above"
	// TranslateOnly shows the translated line in place of the original line.
	TranslateOnly = "only"
)

// languageRe matches the code of a language, as "ja", of one in a script,
// as "zh-Hant", or of one in a region, as "pt-PT".
var languageRe = regexp.MustCompile(`^[a-z]{2,3}(-([A-Z][a-z]{3}|[A-Z]{2}))?$`)

// LyricStyle chooses how the full-screen lyrics look: their face, weight
// and size, how the lines away from the one sung fade and blur, and the glow
// of the words sung. The stage has its own ink over the cover, so the app's
// theme's colours don't change them: a theme may have a style of the lyrics
// of its own, though, which ThemeLyricStyle names (#1626).
type LyricStyle string

// themeLyricStyle starts the name of a theme's style of the lyrics.
const themeLyricStyle = "theme:"

// ThemeLyricStyle is the style of the lyrics of the theme id, which its
// "lyrics" part sets.
func ThemeLyricStyle(id string) LyricStyle { return LyricStyle(themeLyricStyle + id) }

// Theme is the theme whose style of the lyrics st is, and ok whether it is
// one.
func (st LyricStyle) Theme() (id string, ok bool) {
	id, ok = strings.CutPrefix(string(st), themeLyricStyle)
	return id, ok && ValidID(id)
}

const (
	// LyricStyleGlow is Quicksand, round and bold, with a soft glow on the
	// words as they are sung and the lines away from them blurred.
	LyricStyleGlow LyricStyle = "glow"
	// LyricStyleFocus is Roboto Flex in bold, the lines away from the one
	// sung fading and blurring in steps.
	LyricStyleFocus LyricStyle = "focus"
	// LyricStyleSimple is Selawik, as the rest of MixMusic is set: no
	// blur, the lines away from the one sung only fading.
	LyricStyleSimple LyricStyle = "simple"
	// LyricStyleBold is Archivo SemiCondensed ExtraBold, large and tight,
	// as a poster is.
	LyricStyleBold LyricStyle = "bold"
	// LyricStyleCalm is Roboto Flex in medium, small and calm: a light fade
	// and no glow.
	LyricStyleCalm LyricStyle = "calm"
	// LyricStyleSpotlight is Selawik Bold, very large, the lines away from
	// the one sung blurred hard.
	LyricStyleSpotlight LyricStyle = "spotlight"
	// LyricStyleGlass is Inter Display Bold, large and far apart, the words
	// to come, and the lines, faint until they are sung.
	LyricStyleGlass LyricStyle = "glass"
)

// LyricStyles are the lyrics' styles, in the order the settings list them.
// The first is the one a new install has, and the one a style the settings
// don't know becomes.
var LyricStyles = []LyricStyle{LyricStyleSpotlight, LyricStyleGlow, LyricStyleFocus, LyricStyleSimple, LyricStyleBold, LyricStyleCalm, LyricStyleGlass}

// The bounds of the scale of the full-screen lyrics' text (LyricsSize), and
// the step the settings move it by.
const (
	MinLyricsSize  = 0.6
	MaxLyricsSize  = 1.8
	LyricsSizeStep = 0.1
)

// The bounds of the size of the full-screen player's lyrics, in points,
// which its Smaller and Larger move by FullPlayerLyricsStep (#605). The
// window's width sets the size they start from (FullPlayerLyricsMove).
const (
	MinFullPlayerLyrics  = 24
	MaxFullPlayerLyrics  = 64
	FullPlayerLyricsStep = 4
)

// The bounds of the scale of the lyrics' text in the panel, on the now
// playing page and in the mini player (LyricsTextSize), over Text size and
// Zoom, and the step the settings move it by.
const (
	MinLyricsTextSize  = 0.75
	MaxLyricsTextSize  = 2.5
	LyricsTextSizeStep = 0.05
)

// The bounds of the room between the lines of lyrics (LyricsSpacing), as
// a multiple of the room they have at 1, and the step the settings move it
// by.
const (
	MinLyricsSpacing  = 1
	MaxLyricsSpacing  = 4
	LyricsSpacingStep = 0.1
)

// LyricAlign chooses the side the lines of lyrics line up on.
type LyricAlign string

const (
	// LyricAlignStart lines them up on the side they read from: the left
	// for a line in Latin letters, the right for one in Arabic.
	LyricAlignStart LyricAlign = "start"
	// LyricAlignCenter centres them.
	LyricAlignCenter LyricAlign = "center"
	// LyricAlignEnd lines them up on the side they read to.
	LyricAlignEnd LyricAlign = "end"
)

// LyricAligns are the sides lyrics line up on, in the order the settings
// list them. The first is the one a new install has, and the one a side the
// settings don't know becomes.
var LyricAligns = []LyricAlign{LyricAlignStart, LyricAlignCenter, LyricAlignEnd}

// LyricOthers chooses how the lines of synced lyrics away from the line
// sung show.
type LyricOthers string

const (
	// LyricOthersSame shows them as they always did: those sung muted.
	LyricOthersSame LyricOthers = "same"
	// LyricOthersDim fades them, and shrinks them, the more the farther
	// they lie from the line sung.
	LyricOthersDim LyricOthers = "dim"
	// LyricOthersBlur blurs them, the more the farther they lie.
	LyricOthersBlur LyricOthers = "blur"
)

// LyricOthersWays are the ways the lines away from the line sung show, in
// the order the settings list them. The first is the one a new install
// has, and the one a way the settings don't know becomes.
var LyricOthersWays = []LyricOthers{LyricOthersSame, LyricOthersDim, LyricOthersBlur}

// The bounds of the timing of lyrics, in milliseconds (LyricsOffset, and
// each song's own), and the steps the controls move it by: the slider of
// Settings goes LyricsOffsetSlider either way, and a timing typed goes as
// far as MaxLyricsOffset.
const (
	MaxLyricsOffset    = 120_000
	LyricsOffsetSlider = 10_000
	LyricsOffsetStep   = 50
)

// CleanLyricsOffset is the timing of lyrics ms, in milliseconds, within
// MaxLyricsOffset either way.
func CleanLyricsOffset(ms int) int { return min(max(ms, -MaxLyricsOffset), MaxLyricsOffset) }

// LyricBallMotion chooses how the ball of the full-screen lyrics goes from the
// last word of a line to the first of the next, where it hops from word to
// word over each line as the words are sung.
type LyricBallMotion string

const (
	// LyricBallMix has a different motion for each line, in an order the
	// line's place in the song sets.
	LyricBallMix LyricBallMotion = "mix"
	// LyricBallHop is one arc, as the hops between words are.
	LyricBallHop LyricBallMotion = "hop"
	// LyricBallBoomerang throws the ball out past the end of the line, and has
	// it curve back to the next.
	LyricBallBoomerang LyricBallMotion = "boomerang"
	// LyricBallLoop has it turn a loop over the last word, and dive to the
	// next line.
	LyricBallLoop LyricBallMotion = "loop"
	// LyricBallDive has it rise a little, as to gather itself, and drop to the
	// next line in one swoop.
	LyricBallDive LyricBallMotion = "dive"
	// LyricBallRicochet has it bounce off the right edge of the lyrics and
	// their floor on its way to the next line.
	LyricBallRicochet LyricBallMotion = "ricochet"
)

// LyricBallMotions are the ball's motions between lines, in the order the
// settings list them. The first is the one a new install has, and the one a
// motion the settings don't know becomes.
var LyricBallMotions = []LyricBallMotion{LyricBallMix, LyricBallHop, LyricBallBoomerang, LyricBallLoop, LyricBallDive, LyricBallRicochet}

// Lyrics is how the lyrics show, as the user leaves the switches beside
// them.
type Lyrics struct {
	// LyricsPlain shows synchronized lyrics as plain text.
	LyricsPlain bool `json:"lyricsPlain"`
	// LyricsSources are the sources of lyrics as the user put them in
	// order and switched them off, by their keys; none asks every source,
	// in their own order (SourceOrder).
	LyricsSources []LyricsSource `json:"lyricsSources"`
	// LyricsPreferWords has lyrics timed word by word from a later source
	// win over lyrics timed line by line from an earlier one.
	LyricsPreferWords bool `json:"lyricsPreferWords"`
	// LyricsTimeVideos times a music video's lyrics that are its song's,
	// as LRCLIB has them, to the video: MixMusic finds where the song
	// starts in it, comparing the two recordings' audio, and moves each
	// line by that much (#565). Off, they keep the song's times.
	LyricsTimeVideos bool `json:"lyricsTimeVideos"`
	// LyricsOffset moves the synced lyrics of every song, in milliseconds:
	// earlier above 0, as an LRC [offset:] tag does, and later below, for an
	// output that sounds late, as Bluetooth headphones may (#610). It adds
	// to the timing each song has of its own, and, as a delay of the output,
	// grows with the speed the track plays at. From -MaxLyricsOffset to
	// MaxLyricsOffset.
	LyricsOffset int `json:"lyricsOffset"`
	// LyricsCaptionLanguage is the language of the captions lyrics come
	// from, a code of ISO 639-1 as "ja", when the video has captions in
	// it; "" is the video's own.
	LyricsCaptionLanguage string `json:"lyricsCaptionLanguage"`
	// LyricsStyle is the style of the full-screen lyrics, one of
	// LyricStyles, or a theme's (ThemeLyricStyle).
	LyricsStyle LyricStyle `json:"lyricsStyle"`
	// LyricsSize scales the text of the full-screen lyrics, from
	// MinLyricsSize to MaxLyricsSize, in steps of LyricsSizeStep.
	LyricsSize float64 `json:"lyricsSize"`
	// FullPlayerLyricsMove moves the size of the full-screen player's
	// lyrics, which steps with its window's width, by this many points: a
	// multiple of FullPlayerLyricsStep, as far either way as
	// MaxFullPlayerLyrics is from MinFullPlayerLyrics, 0 at first. The
	// size shown stays within MinFullPlayerLyrics and MaxFullPlayerLyrics
	// (#605).
	FullPlayerLyricsMove int `json:"fullPlayerLyricsMove"`
	// LyricsBall has a ball bounce from word to word over the line of the
	// full-screen lyrics that is sung, for lyrics timed word by word.
	LyricsBall bool `json:"lyricsBall"`
	// LyricsBallMotion is how the ball goes from one line to the next, one of
	// LyricBallMotions.
	LyricsBallMotion LyricBallMotion `json:"lyricsBallMotion"`
	// LyricsTextSize scales the text of the lyrics in the panel, on the now
	// playing page and in the mini player, over Text size and Zoom, from
	// MinLyricsTextSize to MaxLyricsTextSize, in steps of
	// LyricsTextSizeStep. The full-screen lyrics have LyricsSize.
	LyricsTextSize float64 `json:"lyricsTextSize"`
	// LyricsFont is the family the lyrics are set in, there and in the
	// full-screen lyrics, in place of the text's and of the style's: "" for
	// those. A family this computer doesn't have leaves them too.
	LyricsFont string `json:"lyricsFont"`
	// LyricsAlign is the side the lines of lyrics line up on, one of
	// LyricAligns, there and in the full-screen lyrics.
	LyricsAlign LyricAlign `json:"lyricsAlign"`
	// LyricsSpacing multiplies the room between the lines of lyrics, there
	// and in the full-screen lyrics, from MinLyricsSpacing to
	// MaxLyricsSpacing, in steps of LyricsSpacingStep.
	LyricsSpacing float64 `json:"lyricsSpacing"`
	// LyricsOthers is how the lines of synced lyrics away from the line
	// sung show in the panel and on the now playing page, one of
	// LyricOthersWays.
	LyricsOthers LyricOthers `json:"lyricsOthers"`
	// LyricsDuets sets the lines of a duet's singers apart, where the lyrics
	// tell who sings each: the first singer's on the start side, the
	// second's on the end side, and a group's in the middle, whatever
	// LyricsAlign says.
	LyricsDuets bool `json:"lyricsDuets"`
	// LyricsQuality shows the badge of the quality of what plays in the
	// full-screen lyrics, and in the floating lyrics' toolbar (#1608).
	LyricsQuality bool `json:"lyricsQuality"`
	// CoverLyrics shows the line sung and the one after it under the cover
	// of a phone's now playing sheet (#1236).
	CoverLyrics bool `json:"coverLyrics"`
	// LyricsTranslate are the languages of the lyrics the user translates,
	// codes of ISO 639-1 as "ja": their translation shows under each line.
	// "" stands for lyrics whose language MixMusic can't tell.
	LyricsTranslate []string `json:"lyricsTranslate"`
	// LyricsTranslateMode chooses how a translation shows alongside the
	// lyrics: TranslateUnder (default), TranslateAbove, or TranslateOnly.
	LyricsTranslateMode string `json:"lyricsTranslateMode"`
	// LyricsRomanize shows the lyrics of a language in Latin letters,
	// RomanizeUnder or RomanizeOnly, by the language's code; lyrics of
	// other languages show as they are written.
	LyricsRomanize map[string]string `json:"lyricsRomanize"`
	// LyricsCardMark sets MixMusic's mark and name in a corner of the
	// cards and videos Share lines saves (#1378).
	LyricsCardMark bool `json:"lyricsCardMark"`
	// LyricsVideoGround is what a video of lyrics shows behind them:
	// "cover", the song's cover blurred, or "theme", the theme's colours
	// (LyricsVideoGrounds).
	LyricsVideoGround string `json:"lyricsVideoGround"`
}

// LyricsVideoGrounds are the grounds of a video of lyrics, the first the
// default.
var LyricsVideoGrounds = []string{"cover", "theme"}

// defaultLyrics is how a new install shows the lyrics.
func defaultLyrics() Lyrics {
	var l Lyrics
	l.LyricsSources = []LyricsSource{}
	l.LyricsTimeVideos = true
	l.CoverLyrics = true
	l.LyricsStyle = LyricStyles[0]
	l.LyricsSize = 1
	l.LyricsBall = true
	l.LyricsBallMotion = LyricBallMotions[0]
	l.LyricsTextSize = 1
	l.LyricsAlign = LyricAligns[0]
	l.LyricsSpacing = 1
	l.LyricsOthers = LyricOthersWays[0]
	l.LyricsDuets = true
	l.LyricsQuality = true
	l.LyricsTranslate = []string{}
	l.LyricsTranslateMode = TranslateUnder
	l.LyricsRomanize = map[string]string{}
	l.LyricsCardMark = true
	l.LyricsVideoGround = LyricsVideoGrounds[0]
	return l
}

// clean is l without the languages that aren't one.
func (l Lyrics) clean() Lyrics {
	l.LyricsSources = cleanSources(l.LyricsSources)
	if !slices.Contains(LyricsVideoGrounds, l.LyricsVideoGround) {
		l.LyricsVideoGround = LyricsVideoGrounds[0]
	}
	if !languageRe.MatchString(l.LyricsCaptionLanguage) {
		l.LyricsCaptionLanguage = ""
	}
	// A theme's style stays while its theme isn't installed, which the
	// lyrics show in the first style meanwhile: it may come back, as from a
	// backup.
	if _, theme := l.LyricsStyle.Theme(); !theme && !slices.Contains(LyricStyles, l.LyricsStyle) {
		l.LyricsStyle = LyricStyles[0]
	}
	if !(l.LyricsSize >= MinLyricsSize && l.LyricsSize <= MaxLyricsSize) {
		l.LyricsSize = 1
	}
	l.LyricsSize = math.Round(l.LyricsSize*10) / 10
	l.FullPlayerLyricsMove = CleanFullPlayerLyricsMove(l.FullPlayerLyricsMove)
	l.LyricsOffset = CleanLyricsOffset(l.LyricsOffset)
	if !slices.Contains(LyricBallMotions, l.LyricsBallMotion) {
		l.LyricsBallMotion = LyricBallMotions[0]
	}
	l.LyricsTextSize = cleanStep(l.LyricsTextSize, MinLyricsTextSize, MaxLyricsTextSize, LyricsTextSizeStep)
	l.LyricsFont = cleanFont(l.LyricsFont)
	if !slices.Contains(LyricAligns, l.LyricsAlign) {
		l.LyricsAlign = LyricAligns[0]
	}
	l.LyricsSpacing = cleanStep(l.LyricsSpacing, MinLyricsSpacing, MaxLyricsSpacing, LyricsSpacingStep)
	if !slices.Contains(LyricOthersWays, l.LyricsOthers) {
		l.LyricsOthers = LyricOthersWays[0]
	}
	translate := []string{}
	for _, lang := range l.LyricsTranslate {
		if (lang == "" || languageRe.MatchString(lang)) && !slices.Contains(translate, lang) && len(translate) < 200 {
			translate = append(translate, lang)
		}
	}
	l.LyricsTranslate = translate
	switch l.LyricsTranslateMode {
	case TranslateUnder, TranslateAbove, TranslateOnly:
	default:
		l.LyricsTranslateMode = TranslateUnder
	}
	romanize := map[string]string{}
	for lang, how := range l.LyricsRomanize {
		if (lang == "" || languageRe.MatchString(lang)) && (how == RomanizeUnder || how == RomanizeOnly) && len(romanize) < 200 {
			romanize[lang] = how
		}
	}
	l.LyricsRomanize = romanize
	return l
}

// CleanFullPlayerLyricsMove is the move of the full-screen player's lyrics
// n, in points, as far either way as MaxFullPlayerLyrics is from
// MinFullPlayerLyrics, and a multiple of FullPlayerLyricsStep, toward 0.
func CleanFullPlayerLyricsMove(n int) int {
	room := MaxFullPlayerLyrics - MinFullPlayerLyrics
	n = min(max(n, -room), room)
	return n / FullPlayerLyricsStep * FullPlayerLyricsStep
}

// cleanStep is x within lo and hi, rounded to their step, which divides
// 1; 1 for an x outside them, as one a hand typed into settings.json.
func cleanStep(x, lo, hi, step float64) float64 {
	if !(x >= lo && x <= hi) {
		return 1
	}
	per := math.Round(1 / step)
	return math.Round(x*per) / per
}

// Translation is the language lyrics translate to, as Settings › Playback
// › Lyrics sets it. It is apart from Lyrics, as settings.json has its key
// after the playback's.
type Translation struct {
	// LyricsTranslateTo is the language lyrics translate to, a code of ISO
	// 639-1; "" is the system's.
	LyricsTranslateTo string `json:"lyricsTranslateTo"`
	// LyricsTranslator is the translator a plugin adds that translates
	// lyrics (#678), by its key (PluginLyricsKey); "" is Unison. It keeps
	// its place while its plugin is off, and Unison translates then.
	LyricsTranslator string `json:"lyricsTranslator"`
}

// clean is t with the system's language in place of one that isn't one.
func (t Translation) clean() Translation {
	if !languageRe.MatchString(t.LyricsTranslateTo) {
		t.LyricsTranslateTo = ""
	}
	if len(t.LyricsTranslator) > maxLyricsKey || t.LyricsTranslator != "" && !IsPluginLyricsKey(t.LyricsTranslator) {
		t.LyricsTranslator = ""
	}
	return t
}
