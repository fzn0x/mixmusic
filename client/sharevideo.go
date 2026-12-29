package main

// A video of lines of lyrics (#1378). Share lines' "make a video" opens a
// panel of the lines chosen: a preview of the card of each, lit in turn
// on the song's own clock as the video lights them, a choice of what is
// behind the lines and of MixMusic's mark, and Save video, which cuts the
// lines' stretches of the song's audio and has ffmpeg make an MP4 of the
// cards over it (internal/sharevideo). The preview is drawn by the code
// that draws the video's cards. Computers only: phones keep the image.

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/sharecard"
	"github.com/fzn0x/mixmusic/internal/sharevideo"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The preview's size, in DIPs, and the size its cards are shrunk to, twice
// it for screens of high density.
const (
	shareVideoPreviewW, shareVideoPreviewH = 270, 480
)

// shareVideo is the panel of a video of lines of lyrics: what it is of, and
// what it shows, in signals.
type shareVideo struct {
	track media.Track
	ly    lyrics.Lyrics
	tl    sharevideo.Timeline
	// texts are the words of each line lit, as the lyrics show them, in
	// the order of tl.Lit.
	texts []string
	// cover is the song's cover, once covered: it came, or won't.
	cover   image.Image
	covered *ui.Signal[bool]
	// ground is what is behind the lines, by its index in
	// LyricsVideoGrounds, and mark whether the cards carry MixMusic's.
	ground *ui.Signal[int]
	mark   *ui.Signal[bool]
	// frames are the previews drawn, which drawn counts, and drawing those
	// being drawn.
	frames  map[shareVideoKey]*ui.Bitmap
	drawing map[shareVideoKey]bool
	drawn   *ui.Signal[int]
	// making is set while the video is made, percent of it.
	making  *ui.Signal[bool]
	percent *ui.Signal[int]
	cancel  context.CancelFunc
	// failed is why the video wasn't made, or no line can be.
	failed *ui.Signal[string]
	// needFFmpeg is set when there is no ffmpeg to make the video with,
	// and noH264 when the one found can't make H.264: either way, MixMusic
	// offers its own.
	needFFmpeg, noH264 *ui.Signal[bool]
	// trackShift is how much the lyrics of this song move, as the song's
	// own timing has them: the video's. Settings' timing of every song,
	// a delay of this computer's output, moves only the preview.
	trackShift time.Duration
}

// shareVideoKey is a card of the panel: its ground, whether it carries the
// mark, and the line it lights, by its index in Lit.
type shareVideoKey struct {
	ground string
	mark   bool
	lit    int
}

// indexes are the lines chosen, by their index, in the order of the
// lyrics.
func (p *lyricsPick) indexes() []int {
	keys := make([]int, 0, len(p.lines))
	for i := range p.lines {
		keys = append(keys, i)
	}
	slices.Sort(keys)
	return keys
}

// canShareVideo reports whether Share lines offers a video of the lyrics
// ly: on a computer, of lyrics shown with their times.
func (s *shell) canShareVideo(ly lyrics.Lyrics) bool {
	return !onPhone && ly.Synced && !s.set.LyricsPlain
}

// openShareVideo opens the panel of a video of the lines chosen of the
// lyrics ly of t, timed by the song's own timing of them (trackShift).
func (s *shell) openShareVideo(t media.Track, ly lyrics.Lyrics) {
	pick := &s.lyricPick
	v := &shareVideo{track: t, ly: ly, trackShift: s.svc.Catalog.LyricsOffset(t, ly),
		covered: ui.NewSignal(false), ground: ui.NewSignal(slices.Index(settings.LyricsVideoGrounds, s.set.LyricsVideoGround)), mark: ui.NewSignal(s.set.LyricsCardMark),
		frames: map[shareVideoKey]*ui.Bitmap{}, drawing: map[shareVideoKey]bool{}, drawn: ui.NewSignal(0),
		making: ui.NewSignal(false), percent: ui.NewSignal(0), failed: ui.NewSignal(""),
		needFFmpeg: ui.NewSignal(false), noH264: ui.NewSignal(false)}
	tl, err := sharevideo.Of(ly, pick.indexes(), v.trackShift, time.Duration(t.DurationMs)*time.Millisecond)
	if err != nil {
		v.failed.Set(errorText(err))
		s.shareVideoSubject().Set(v)
		return
	}
	v.tl = tl
	for _, l := range tl.Lit {
		v.texts = append(v.texts, pick.lines[l.Line])
	}
	s.shareVideoSubject().Set(v)
	art := t.Artwork
	go func() {
		var cover image.Image
		if u := artworkURL(art, 600); u != "" {
			ctx, cancel := context.WithTimeout(context.Background(), cardCoverWait)
			cover, _ = s.art.src.Image(ctx, u)
			cancel()
		}
		s.update(func() {
			v.cover = cover
			v.covered.Set(true)
		})
	}()
}

// shareVideoCards returns the card of the line lit of v, by its index in
// Lit, behind which ground shows, with the mark or without: the card the
// preview shows, and the video is made of. It takes this frame's colours,
// and is safe to call beside the main thread.
func (s *shell) shareVideoCards(v *shareVideo, ground string, mark bool) func(cover image.Image, lit int) sharecard.Card {
	colors := s.lk.cardColors()
	t := v.track
	artist := names(t.Artists)
	credit := lyricsCredit(v.ly)
	texts := slices.Clone(v.texts)
	return func(cover image.Image, lit int) sharecard.Card {
		c := sharecard.Card{Size: sharecard.Story, Colors: colors, Cover: cover, Mark: cardMark(mark)}
		foot := []sharecard.Line{{Text: t.Title, Size: 40, Weight: 700, MaxLines: 2}}
		if artist != "" {
			foot = append(foot, sharecard.Line{Text: artist, Size: 32, Weight: 400, Ink: colors.Muted})
		}
		if credit != "" {
			foot = append(foot, sharecard.Line{Text: credit, Size: 26, Weight: 400, Ink: colors.Muted, MaxLines: 2})
		}
		if ground == "theme" {
			// The poster: the lines over the theme's ground, the one lit in
			// the text's colour, the others muted, the cover at the foot.
			c.CoverAt = sharecard.CoverFoot
			for n, text := range texts {
				ink := colors.Muted
				if n == lit {
					ink = colors.Text
				}
				c.Lines = append(c.Lines, sharecard.Line{Text: text, Size: 76, Weight: 700, MaxLines: 4, Gap: gapOf(n, 30), Ink: ink})
			}
			c.Foot = foot
			return c
		}
		// The sticker: the cover blurred behind a panel of the cover, the
		// lines, the one lit in the panel's ink, then the song.
		c.Style, c.Lit = sharecard.StyleSticker, lit
		for n, text := range texts {
			c.Lines = append(c.Lines, sharecard.Line{Text: text, Size: 64, Weight: 700, MaxLines: 3, Gap: gapOf(n, 22)})
		}
		for n, l := range foot {
			l.Size *= 0.85
			l.Gap = gapOf(n+1, 6)
			if n == 0 {
				l.Gap = 40
			}
			c.Lines = append(c.Lines, l)
		}
		return c
	}
}

// gapOf is the gap above line n of a card: none above the first.
func gapOf(n int, gap float64) float64 {
	if n == 0 {
		return 0
	}
	return gap
}

// lyricsCredit is where the lyrics ly come from, as their licences ask a
// card to tell; "" when unknown.
func lyricsCredit(ly lyrics.Lyrics) string {
	switch {
	case ly.Source == "":
		return ""
	case ly.By == "":
		return locales.LyricsShareCredit(app.LyricsSourceName(ly.Source))
	}
	return locales.LyricsShareCreditBy(app.LyricsSourceName(ly.Source), ly.By)
}

// cardMark is MixMusic's mark and name, for a card that carries them; nil
// for one that doesn't.
func cardMark(on bool) *sharecard.Mark {
	if !on {
		return nil
	}
	return &sharecard.Mark{Logo: cardLogo(), Name: sharecard.Line{Text: "mixmusic", Size: 30, Weight: 700}}
}

// shareVideoLit returns the line, by its index in Lit, that the song
// sings now, lit as the video lights it: the first while the song is
// elsewhere. Read in a binding, it follows the player, and runs again as
// the next line starts.
func (s *shell) shareVideoLit(v *shareVideo) int {
	s.play.Get()
	s.pos.Get()
	c := ui.Current()
	cur, ok := s.st.Current()
	if !ok || cur.Track.ID != v.track.ID || len(v.tl.Lit) == 0 {
		return 0
	}
	clock := s.songNow(c.Now())
	// As the lyrics view lights them, with this computer's delay too.
	pos := clock.at(c.Now()) + lyricsLead(s.st.Speed) + s.lyricsShift(v.track, v.ly) - v.trackShift
	at, in := v.tl.VideoAt(pos)
	if !in {
		// Between stretches, or out of them: the line of the stretch to
		// come, until it does.
		var done time.Duration
		for _, st := range v.tl.Stretches {
			if pos < st.From {
				if clock.moving {
					s.wake(clock.wall(st.From - pos))
				}
				return v.tl.LitAt(done)
			}
			done += st.To - st.From
		}
		return 0
	}
	k := v.tl.LitAt(at)
	if clock.moving {
		s.wake(clock.wall(v.tl.Lit[k].To - at))
	}
	return k
}

// shareVideoFrame returns the preview of the card of key, or nil while it
// is drawn, beside the main thread, once the cover is known. Read in a
// binding, it follows both.
func (s *shell) shareVideoFrame(v *shareVideo, key shareVideoKey) *ui.Bitmap {
	v.drawn.Get()
	covered := v.covered.Get()
	if b := v.frames[key]; b != nil {
		return b
	}
	if !covered || v.drawing[key] {
		return nil
	}
	v.drawing[key] = true
	build := s.shareVideoCards(v, key.ground, key.mark)
	fam := s.lk.cardFamily()
	cover := v.cover
	go func() {
		img, err := build(cover, key.lit).Render(fam)
		var small *image.NRGBA
		if err == nil {
			small = image.NewNRGBA(image.Rect(0, 0, 2*shareVideoPreviewW, 2*shareVideoPreviewH))
			draw.ApproxBiLinear.Scale(small, small.Bounds(), img, img.Bounds(), draw.Src, nil)
		}
		s.update(func() {
			delete(v.drawing, key)
			if err != nil {
				v.failed.Set(errorText(err))
				return
			}
			v.frames[key] = ui.NewBitmap(small)
			v.drawn.Set(v.drawn.Peek() + 1)
		})
	}()
	return nil
}

// groundOf is what is behind the lines of v. Read in a binding, it follows
// the choice.
func (v *shareVideo) groundOf() string {
	return settings.LyricsVideoGrounds[max(v.ground.Get(), 0)]
}

// The buttons at the foot of the panel of a video, beside Close.
const (
	shareVideoNothing = iota
	shareVideoStop
	shareVideoStopDownload
	shareVideoGetFFmpeg
	shareVideoSave
)

// shareVideoPanel shows the panel of a video of lyrics while it is open.
// Closing it stops a video being made.
func (s *shell) shareVideoPanel() {
	ui.Watch(s.shareVideoSubject().Get, func(_, was *shareVideo) {
		if was != nil && was.cancel != nil {
			was.cancel()
		}
	})
	dialogOf(s.shareVideoSubject(), func(v *shareVideo, open *ui.Signal[bool]) {
		k := &s.lk
		s.dialog(open, dialogOptions{key: "share-video", title: locales.ShareVideoTitle(), width: 640}, func() {
			ui.Row().Key("share-video-body").Style(style.Gap(24), style.Align(style.Start), style.Wrap(true)).Children(func() {
				if len(v.tl.Lit) > 0 {
					s.shareVideoPreview(v)
				}
				ui.Column().Key("share-video-options").Style(style.Gap(16), style.MinWidth(220), style.Shrink(1)).Children(func() {
					if len(v.tl.Lit) > 0 {
						ui.Text(locales.ShareVideoAbout(len(v.tl.Lit), clock(v.tl.Length()))).Style(style.FontSize(k.bodySize()))
						ui.Text(locales.ShareVideoGround()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
						s.segmented("share-video-ground", locales.ShareVideoGround(), v.ground, func() {
							s.set.LyricsVideoGround = ui.Untrack(v.groundOf)
							s.save()
						}, locales.ShareVideoGroundCover(), locales.ShareVideoGroundTheme())
						ui.Row().Key("share-video-mark-row").Style(style.Gap(10), style.Align(style.Center)).Children(func() {
							s.switchOf(v.mark, locales.LyricsCardMark()).Key("share-video-mark").OnChange(func() {
								s.set.LyricsCardMark = v.mark.Peek()
								s.save()
							})
							ui.Text(locales.LyricsCardMark()).Style(style.FontSize(k.bodySize()))
						})
					}
					ui.Show(v.making, func() {
						ui.Text(func() string { return locales.ShareVideoMaking(v.percent.Get()) }).Style(style.FontSize(k.bodySize())).Role(ui.RoleStatus)
					})
					ui.Show(v.needFFmpeg, func() {
						ui.Text(func() string {
							if v.noH264.Get() {
								return locales.ShareVideoFFmpegNoH264()
							}
							return locales.ShareVideoNeedsFFmpeg()
						}).Style(style.FontSize(k.bodySize()))
						s.ffmpegOffer()
					})
					ui.Show(func() bool { return v.failed.Get() != "" }, func() {
						s.errorAlert(ui.Text(v.failed).Style(style.FontSize(k.bodySize()), style.TextColor(k.danger)), v.failed.Get)
					})
				})
			})
		}, func() {
			ui.DynamicOn(func() int { return s.shareVideoFoot(v) }, func(button int) {
				switch button {
				case shareVideoStop:
					s.dialogButton("share-video-stop", locales.ShortcutsCancel(), false).OnClick(func() {
						if v.cancel != nil {
							v.cancel()
						}
					})
					return
				case shareVideoStopDownload:
					s.dialogButton("share-video-stop-download", locales.ShortcutsCancel(), false).OnClick(func() {
						if cancel := s.ffmpegGet.cancel; cancel != nil {
							cancel()
						}
					})
				case shareVideoGetFFmpeg:
					s.dialogButton("share-video-get-ffmpeg", locales.ShareVideoDownloadFFmpeg(), true).AutoFocus().OnClick(func() {
						s.getFFmpeg(func() {
							if showing(s.shareVideoSubject(), v) {
								s.makeShareVideo(v)
							}
						})
					})
				case shareVideoSave:
					s.dialogButton("share-video-save", locales.ShareVideoSave(), true).AutoFocus().OnClick(func() { s.makeShareVideo(v) })
				}
				s.dialogButton("share-video-close", locales.TrackInfoClose(), false).OnClick(func() { s.closeDialog(open) })
			})
		})
	})
}

// shareVideoFoot is the button at the foot of the panel v, beside Close,
// which goes while the video is made. Read in a binding, it follows what
// decides it.
func (s *shell) shareVideoFoot(v *shareVideo) int {
	need, covered, get := v.needFFmpeg.Get(), v.covered.Get(), s.ffmpegNow()
	_, _, canGet := ffmpegDownload(s)
	switch {
	case v.making.Get():
		return shareVideoStop
	case need && get.busy:
		return shareVideoStopDownload
	case need && canGet:
		return shareVideoGetFFmpeg
	// Once the cover is known, so that the video is the preview.
	case len(v.tl.Lit) > 0 && !need && covered:
		return shareVideoSave
	}
	return shareVideoNothing
}

// shareVideoPreview is the preview of the video of v: the card of the line
// the song sings.
func (s *shell) shareVideoPreview(v *shareVideo) {
	k := &s.lk
	lit := ui.NewMemo(func() int { return s.shareVideoLit(v) })
	ui.Box().Key("share-video-preview").Style(style.Width(shareVideoPreviewW), style.Height(shareVideoPreviewH), style.NoShrink(true), style.Radius(k.radiusSm), style.Overflow(style.Clip), style.Background(k.surface2)).
		Label(func() string { return v.texts[lit.Get()] }).Children(func() {
		ui.DynamicOn(func() *ui.Bitmap {
			return s.shareVideoFrame(v, shareVideoKey{v.groundOf(), v.mark.Get(), lit.Get()})
		}, func(b *ui.Bitmap) {
			if b != nil {
				ui.Image(b).Fit(ui.Contain).Style(style.Width(shareVideoPreviewW), style.Height(shareVideoPreviewH))
			}
		})
	})
}

// shareVideoFFmpeg finds the ffmpeg that makes the video, and tells
// whether it is the one MixMusic downloaded; shareVideoEncoder the
// encoder of H.264 it makes it with. Tests replace them.
var (
	shareVideoFFmpeg = func(s *shell) (path string, ours bool, err error) {
		path, err = s.a.FFmpeg()
		return path, err == nil && s.a.FFmpegIsOurs(path), err
	}
	shareVideoEncoder = func(ctx context.Context, path string) (string, error) { return sharevideo.Encoder(ctx, path) }
)

// shareVideoMaker makes the video of a song's lines at path, telling how
// much of it is made; tests replace it.
var shareVideoMaker = func(s *shell, ctx context.Context, w shareVideoWork, path string, progress func(float64)) error {
	return s.writeShareVideo(ctx, w, path, progress)
}

// shareVideoWork is what a video is made of, taken from the panel on the
// main thread.
type shareVideoWork struct {
	ffmpeg string
	// enc is the encoder of H.264 to make it with.
	enc   string
	track media.Track
	tl    sharevideo.Timeline
	cover image.Image
	cards func(cover image.Image, lit int) sharecard.Card
	fam   sharecard.Family
}

// makeShareVideo asks where to save the video of v, beside the main
// thread, and makes it there, in the panel's ground and mark, telling in
// the panel how far it came; a toast says where it went.
func (s *shell) makeShareVideo(v *shareVideo) {
	v.failed.Set("")
	v.needFFmpeg.Set(false)
	v.noH264.Set(false)
	ffmpeg, ours, err := shareVideoFFmpeg(s)
	own := s.set.FFmpegPath != ""
	switch {
	case errors.Is(err, tools.ErrNoFFmpeg) && !own:
		v.needFFmpeg.Set(true)
		return
	case err != nil:
		// The user's own isn't where they said: its path wants fixing,
		// which a download wouldn't.
		v.failed.Set(locales.ShareVideoFailed(errorText(err)))
		return
	}
	w := shareVideoWork{ffmpeg: ffmpeg, track: v.track, tl: v.tl, cover: v.cover,
		cards: s.shareVideoCards(v, s.set.LyricsVideoGround, s.set.LyricsCardMark), fam: s.lk.cardFamily()}
	win := s.win
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	v.percent.Set(0)
	v.making.Set(true)
	progress := func(p float64) {
		s.update(func() { v.percent.Set(int(p * 100)) })
	}
	go func() {
		defer cancel()
		// An ffmpeg that can't make H.264 says so before the file is asked
		// for: one of the system's is offered MixMusic's instead.
		enc, err := shareVideoEncoder(ctx, w.ffmpeg)
		if err != nil {
			s.update(func() {
				v.cancel = nil
				v.making.Set(false)
				switch {
				case errors.Is(err, context.Canceled):
				case errors.Is(err, sharevideo.ErrNoEncoder) && !own && !ours:
					v.noH264.Set(true)
					v.needFFmpeg.Set(true)
				default:
					v.failed.Set(locales.ShareVideoFailed(errorText(err)))
				}
			})
			return
		}
		w.enc = enc
		path, err := saveFileDialog(mygo.SaveDialogOptions{Parent: win, Title: locales.ShareSaveVideoTitle(),
			DefaultPath: strings.TrimSuffix(cardFileName(w.track.Title), ".png") + ".mp4", ButtonLabel: locales.ShareSaveButton(),
			Filters: []mygo.FileFilter{{Name: locales.ShareMP4Video(), Extensions: []string{"mp4"}}}, CreateDirectories: true})
		if err == nil && path != "" {
			if !strings.EqualFold(filepath.Ext(path), ".mp4") {
				path += ".mp4"
			}
			err = shareVideoMaker(s, ctx, w, path, progress)
		}
		s.update(func() {
			v.cancel = nil
			v.making.Set(false)
			switch {
			case path == "" && err == nil, errors.Is(err, context.Canceled):
			case err != nil:
				v.failed.Set(locales.ShareVideoFailed(errorText(err)))
			default:
				toast := ui.Toast{ID: "share-video", Title: locales.ShareVideoSaved(filepath.Base(path))}
				toast.Action, toast.OnAction = showInFolderLabel(), func() { showInFolder(path) }
				s.tellKeyed(toast)
			}
		})
	}()
}

// writeShareVideo makes the video of w at path: the card of each line,
// the WAV of the song's stretches in a folder of its own it removes after,
// then ffmpeg's MP4 of them, beside path until it is whole: a video that
// fails, or is stopped, leaves a file already at path as it was.
func (s *shell) writeShareVideo(ctx context.Context, w shareVideoWork, path string, progress func(float64)) error {
	dir, err := os.MkdirTemp("", "mixmusic-video-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	var cards []*image.NRGBA
	for k := range w.tl.Lit {
		if err := ctx.Err(); err != nil {
			return err
		}
		card, err := w.cards(w.cover, k).Render(w.fam)
		if err != nil {
			return err
		}
		cards = append(cards, card)
		progress(0.15 * float64(k+1) / float64(len(w.tl.Lit)))
	}
	wav, err := os.Create(filepath.Join(dir, "audio.wav"))
	if err != nil {
		return err
	}
	err = s.svc.Player.LyricsVideoAudio(ctx, w.track, w.tl.Stretches, wav)
	if cerr := wav.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	progress(0.3)
	part := filepath.Join(filepath.Dir(path), "."+strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))+".part.mp4")
	err = sharevideo.Encode(ctx, w.ffmpeg, sharevideo.Job{Timeline: w.tl, Cards: cards, Audio: wav.Name(), Out: part, Encoder: w.enc},
		func(p float64) { progress(0.3 + 0.7*p) })
	if err != nil {
		os.Remove(part)
		return err
	}
	return os.Rename(part, path)
}

// installFFmpeg downloads ffmpeg, and ffmpegDownload tells where from and
// how large it is; tests replace them.
var (
	installFFmpeg = func(s *shell, ctx context.Context, progress func(done, total int64)) error {
		return s.a.InstallFFmpeg(ctx, progress)
	}
	ffmpegDownload = func(s *shell) (site string, size int64, ok bool) { return s.a.FFmpegDownload() }
)

// ffmpegGet is a download of ffmpeg under way, or why the last one failed:
// the video panel and Settings › Playback › Tools show the same.
type ffmpegGet struct {
	busy    bool
	percent int
	failed  string
	cancel  context.CancelFunc
}

// ffmpegNow is the download of ffmpeg as it goes, which what reads it in a
// binding follows.
func (s *shell) ffmpegNow() ffmpegGet {
	s.viewVer.Get()
	return s.ffmpegGet
}

// getFFmpeg downloads ffmpeg beside the main thread, unless a download is
// under way, then runs done once it is there.
func (s *shell) getFFmpeg(done func()) {
	g := &s.ffmpegGet
	if g.busy {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	*g = ffmpegGet{busy: true, cancel: cancel}
	s.touch()
	go func() {
		defer cancel()
		last := -1
		err := installFFmpeg(s, ctx, func(got, total int64) {
			if total <= 0 {
				return
			}
			if p := int(got * 100 / total); p != last {
				last = p
				s.update(func() {
					if g.busy {
						g.percent = p
						s.touch()
					}
				})
			}
		})
		s.update(func() {
			g.busy, g.cancel = false, nil
			s.touch()
			s.refetch("tools")
			switch {
			case errors.Is(err, context.Canceled):
			case err != nil:
				g.failed = locales.ShareVideoDownloadFailed(errorText(err))
			default:
				// MixMusic's ffmpeg is there: the panel asks for it no more.
				if v := s.shareVideoSubject().Peek(); v != nil {
					v.needFFmpeg.Set(false)
					v.noH264.Set(false)
				}
				if done != nil {
					done()
				}
			}
		})
	}()
}

// ffmpegOffer tells, under a want of ffmpeg, what downloading it brings,
// and how a download goes.
func (s *shell) ffmpegOffer() {
	k := &s.lk
	if site, size, ok := ffmpegDownload(s); ok {
		ui.Text(locales.ShareVideoFFmpegOffer(site, int((size+(1<<20)-1)>>20))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}
	ui.Show(func() bool { return s.ffmpegNow().busy }, func() {
		ui.Text(func() string { return locales.ShareVideoDownloading(s.ffmpegNow().percent) }).Style(style.FontSize(k.bodySize())).Role(ui.RoleStatus)
	})
	ui.Show(func() bool { return s.ffmpegNow().failed != "" }, func() {
		failed := func() string { return s.ffmpegNow().failed }
		s.errorAlert(ui.Text(failed).Style(style.FontSize(k.bodySize()), style.TextColor(k.danger)), failed)
	})
}
