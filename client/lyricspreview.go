package main

import (
	"strconv"
	"strings"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The preview in Settings › Appearance › Lyrics style shows the style, the
// size of its text, the ball and its motion between lines as the full-screen
// lyrics will, lined up and spaced as Settings › Playback › Lyrics has
// them, in small: made-up lines, sung one after another in a loop,
// over the ground of the cover that plays, so that the user sees what each
// setting does as it is changed. It draws its lines as the stage does
// (stageLineView), and follows a made-up song's clock rather than the
// player's: a clock that goes on from line to line, as the ball's flight from
// one line to the next needs.

// previewLines are the made-up lines in English, which the tests count the
// lines the preview shows by; the app sings previewLinesOf.
var previewLines = []string{"Slow wind over the pier", "Lanterns drifting home", "Quiet as the harbour light", "Carry me back to shore"}

// previewLinesOf are the made-up lines, in the app's language.
func previewLinesOf() []string {
	return []string{locales.LyricsPreviewLineOne(), locales.LyricsPreviewLineTwo(), locales.LyricsPreviewLineThree(), locales.LyricsPreviewLineFour()}
}

const (
	// previewLineFor is how long a line of the preview is sung, and
	// previewSung how much of that its words take, one after another: the rest
	// is the ball's, to go on to the next line in.
	previewLineFor = 4000 * time.Millisecond
	previewSung    = 2200 * time.Millisecond
	// previewScale is how much smaller the preview's text is than the
	// stage's, and previewHeight how tall the preview is.
	previewScale  = 0.36
	previewHeight = 176
	// previewTick is how often the preview's made-up player tells where its
	// song is: as often as the player tells the time.
	previewTick = 250 * time.Millisecond
)

// previewWordsOf returns the words of the made-up line of that place in the
// song, which starts as the place's turn comes: line 0 starts at 0, line 1
// previewLineFor after.
// Its words are sung one after another over previewSung, from the line's start.
func previewWordsOf(line int) []lyrics.Word {
	lines := previewLinesOf()
	base := int(time.Duration(line) * previewLineFor / time.Millisecond)
	fields := strings.Fields(lines[line%len(lines)])
	step := previewSung / time.Duration(len(fields))
	out := make([]lyrics.Word, len(fields))
	for j, f := range fields {
		start := time.Duration(j) * step
		out[j] = lyrics.Word{Text: f, StartMs: int(start/time.Millisecond) + base, EndMs: int((start+step*9/10)/time.Millisecond) + base}
	}
	return out
}

// lyricPreview shows the preview: the line sung and the ones around it, in
// the style and size set, with the ball if it's on, on the ground of the
// cover playing. While it shows, its made-up player tells where the song is
// every previewTick, and as a line ends, when the next is sung and the
// lines are made again, each coming from where the line before put it.
func (s *shell) lyricPreview() {
	c := ui.Current()
	style := s.lk.lyricStyle(s.set.LyricsStyle).in(s.lk.strong)
	// A picture for a screen reader: its lines change under one that reads them,
	// which lost its place on the page with them.
	box := ui.Box().Key("lyric-preview").Role(ui.RoleImage).Style(mygostyle.Height(previewHeight), mygostyle.MaxWidth(560), mygostyle.Margin(14, 0), mygostyle.Radius(14), mygostyle.Overflow(mygostyle.Clip),
		mygostyle.Background(mygostyle.RGB(0, 0, 0))).Label(locales.LyricsPreviewLabel())
	// The ground is the cover playing, as it changes and loads. The one it
	// leaves is of no use when the preview shows again.
	ground := &s.lyricsView.previewGround
	ui.OnCleanup(ground.clear)
	s.coverBehind(box, ground, style, func() (*bakedCover, bool) {
		cur, ok := s.play.Get().Current()
		if !ok {
			return nil, true
		}
		return s.nowBakedCover(cur.Track, style.inks())
	})
	// The made-up song's time, and how far into it the preview is: it starts as
	// the preview is first made.
	ls := &s.lyricsView
	if ls.previewAt.IsZero() {
		ls.previewAt = c.Now()
	}
	at := func() time.Duration { return max(c.Now().Sub(ls.previewAt), 0) }
	state := &player.State{Playing: true, Position: at(), Speed: 1}
	shows := box.InView(ui.InViewOptions{})
	tick := ui.NewSignal(0)
	type told struct {
		n     int
		shows bool
	}
	ui.Watch(func() told { return told{tick.Get(), shows.Get()} }, func(v, _ told) {
		if !v.shows {
			return
		}
		pos := at()
		state.Position = pos
		ui.OnCleanup(c.After(min(previewTick, previewLineFor-pos%previewLineFor), func() { tick.Set(tick.Peek() + 1) }))
	})
	shown := -1
	box.Children(func() {
		type looks struct {
			active         int
			flat, contrast bool
		}
		ui.DynamicOn(func() looks {
			tick.Get()
			return looks{int(at() / previewLineFor), s.stage.flatLines().Get(), s.look.Get().strong}
		}, func(now looks) {
			active, was := now.active, shown
			shown = active
			style := style.in(now.contrast)
			lines := previewLinesOf()
			n := len(lines)
			// In a row, which centres lines taller than the preview too: the line
			// sung stays in the middle however big the text and its spacing.
			ui.Row().Style(mygostyle.Height(previewHeight), mygostyle.Align(mygostyle.Center), mygostyle.Padding(0, 14)).Draw(func(p *ui.Painter, _ ui.Rect) { s.stage.seeGPU(c, p) }).AccessHidden(true).Children(func() {
				ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
					for d := -1; d <= 1; d++ {
						line := active + d
						if line < 0 {
							// Before the first, the last: the preview goes round.
							line += n * (1 + (-line)/n)
						}
						// The lines line up, and keep the room between them, as the
						// full-screen lyrics' do (lyricslook.go).
						v := stageLineView{
							style: style, scale: previewScale, text: lines[line%n], key: "preview-" + strconv.Itoa(line%n),
							look: style.depthAt(d, now.flat), state: state, ball: s.set.LyricsBall,
							side: alignedSide(s.set.LyricsAlign, lines[line%n], lineWay()), spacing: s.lyricsSpacing(),
						}
						if was >= 0 && active == was+1 {
							// The song went on to the next line: each line comes from
							// where its distance from the line before put it.
							from := style.depthAt(d+1, now.flat)
							v.from = &from
						}
						if d == 0 {
							v.words, v.active = previewWordsOf(line), true
							v.rig, v.line, v.motion = &ls.previewBall, line, s.set.LyricsBallMotion
							next := previewWordsOf(line + 1)
							v.next = ballNext{ok: true, text: lines[(line+1)%n], word: next[0], side: alignedSide(s.set.LyricsAlign, lines[(line+1)%n], lineWay())}
						}
						s.stageLineView(v)
					}
				})
			})
		})
		// The ball flies over the lines, inside the preview.
		ballOverlay(&ls.previewBall)
	})
}
