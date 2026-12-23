package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/sharecard"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/locales"
)

// Share, in the menu of a song, an album, a playlist or a mix, gives what
// to send to a friend: the link to its page on its service, or to its pages
// on both services for a Spotify song MixMusic found on YouTube Music too,
// and an image: a card with its cover, title and artist in the colours of
// the theme, which the system's dialog saves as a PNG, square for a chat
// or tall for a story, where it is a sticker on the cover's colours.
// Lyrics have their own (lyricsshare.go). There is no server: the links go
// to the services' pages, and the image is made on this computer
// (internal/sharecard).

// shareLink is a page of a service.
type shareLink struct{ service, url string }

// shareTarget is what Share offers to send: the card's kind, title and
// second line, its artwork, and the links to its pages.
type shareTarget struct {
	kind, title, subtitle string
	art                   []media.Image
	links                 []shareLink
	// onService, if set, adds the items that put a mix on a service, to
	// share its link there.
	onService func(m *ui.Menu)
}

// songShare is the share of the song t: its link, and where MixMusic
// matched it on YouTube Music, that one too.
func (s *shell) songShare(t media.Track) shareTarget {
	out := shareTarget{kind: locales.ShareKindSong(), title: t.Title, subtitle: names(t.Artists), art: t.Artwork}
	if t.IsEpisode() {
		out.kind = locales.ShareKindEpisode()
	}
	if t.URL != "" {
		out.links = append(out.links, shareLink{sourceName(t.Source), t.URL})
	}
	if t.Source == media.SourceSpotify {
		if found, ok := s.svc.Player.Matched(t); ok {
			if u := youtubeLink(found); u != "" {
				out.links = append(out.links, shareLink{sourceName(media.SourceYouTube), u})
			}
		}
	}
	return out
}

// youtubeLink is the page of a track of YouTube Music: its own address, or
// the one its video's ID makes.
func youtubeLink(t media.Track) string {
	if t.URL != "" {
		return t.URL
	}
	source, video, err := media.ParseID(t.ID)
	if err != nil || source != media.SourceYouTube || !stream.ValidVideoID(video) {
		return ""
	}
	return "https://music.youtube.com/watch?v=" + video
}

// albumShare is the share of the album a.
func albumShare(a media.Album) shareTarget {
	kind := locales.ShareKindAlbum()
	switch a.Kind {
	case media.AlbumKindSingle:
		kind = locales.ShareKindSingle()
	case media.AlbumKindEP:
		kind = locales.ShareKindEP()
	}
	sub := names(a.Artists)
	if a.Year != "" && sub != "" {
		sub += " · " + a.Year
	}
	out := shareTarget{kind: kind, title: a.Title, subtitle: sub, art: a.Artwork}
	if a.URL != "" {
		out.links = []shareLink{{sourceName(a.Source), a.URL}}
	}
	return out
}

// playlistShare is the share of the playlist or mix p.
func playlistShare(p media.Playlist) shareTarget {
	out := shareTarget{kind: locales.ShareKindPlaylist(), title: p.Title, subtitle: p.Owner, art: p.Artwork}
	if p.Source == media.SourceLocal {
		out.kind, out.subtitle = locales.ShareKindMix(), ""
	}
	if p.URL != "" {
		out.links = []shareLink{{sourceName(p.Source), p.URL}}
	}
	return out
}

// shareItem is Share, in a menu: its submenu copies the links of t and
// saves its image.
func (s *shell) shareItem(m *ui.Menu, t shareTarget) {
	m.Submenu(locales.ShareMenu(), func(m *ui.Menu) {
		for _, l := range t.links {
			// A phone shares through the system's sheet (#911), which
			// copies the link too.
			if onPhone {
				label := locales.ShareSendLink()
				if len(t.links) > 1 {
					label = locales.ShareSendOn(l.service)
				}
				m.Item(label).OnClick(func() {
					s.sendLink(l.url)
				})
				continue
			}
			label := locales.ShareCopyLink()
			if len(t.links) > 1 {
				label = locales.ShareCopyOn(l.service)
			}
			// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			m.Item(label).OnClick(func() {
				copyText(l.url)
				s.notes = append(s.notes, notice(locales.ShareCopied()))
			})
		}
		if t.onService != nil {
			t.onService(m)
		}
		if len(t.links) > 0 || t.onService != nil {
			m.Separator()
		}
		image, story := locales.ShareSaveImage(), locales.ShareSaveStory()
		if onPhone {
			image, story = locales.ShareSendImage(), locales.ShareSendStory()
		}
		m.Item(image).OnClick(func() {
			s.keepCard(t.title, t.art, sharecard.Square, s.titleCard(t))
		})
		m.Item(story).OnClick(func() {
			s.keepCard(t.title, t.art, sharecard.Story, s.titleCard(t))
		})
	})
}

// withShare is menu with Share after it.
func (s *shell) withShare(menu func(m *ui.Menu), t shareTarget) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		menu(m)
		s.shareItem(m, t)
	}
}

// cardColors are the colours of the theme, as a card wears them.
func (k *look) cardColors() sharecard.Colors {
	solid := func(c style.Color) color.NRGBA { return color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255} }
	return sharecard.Colors{Background: solid(k.bg), Text: solid(k.text), Muted: solid(k.muted), Accent: solid(k.accent)}
}

// cardFaces are the files of the weights of each face MixMusic carries.
var cardFaces = map[string][]struct {
	file   string
	weight int
}{
	face:         {{"fonts/selawkl.ttf", 300}, {"fonts/selawk.ttf", 400}, {"fonts/selawksb.ttf", 600}, {"fonts/selawkb.ttf", 700}},
	faceRound:    {{"fonts/quicksand-light.ttf", 300}, {"fonts/quicksand-regular.ttf", 400}, {"fonts/quicksand-bold.ttf", 700}},
	faceMaterial: {{"fonts/robotoflex-regular.ttf", 400}, {"fonts/robotoflex-medium.ttf", 500}, {"fonts/robotoflex-bold.ttf", 700}},
	faceArchivo:  {{"fonts/archivo-semicondensed-extrabold.ttf", 800}},
}

// cardFamily is the family a card is set in: the theme's face when
// MixMusic carries it, else the interface's, and the system's fonts for
// the letters it lacks, after a Nastaliq face in Urdu (nastaliq.go).
func (k *look) cardFamily() sharecard.Family {
	files, ok := cardFaces[k.body]
	if !ok {
		files = cardFaces[face]
	}
	var fam sharecard.Family
	for _, f := range files {
		data, err := fontFiles.ReadFile(f.file)
		if err != nil {
			continue
		}
		font, err := sharecard.ParseFont(data)
		if err != nil {
			continue
		}
		fam.Faces = append(fam.Faces, sharecard.Face{Weight: f.weight, Font: font})
	}
	fam.Fallback = cardFallback(i18n.Locale(), sharecard.SystemFallback())
	return fam
}

// cardBuilder makes a card of a size, with the cover that came for it, if
// one did.
type cardBuilder func(cover image.Image, size sharecard.Size) sharecard.Card

// titleCard builds the card of t in the colours of the current theme. The
// square one has its kind, title and second line under its cover. The
// story one is the sticker a story carries (#1280): a panel in the middle
// with the cover, the title and the artist, and MixMusic's mark at its
// foot, no kind, on a ground made from the cover's colours.
func (s *shell) titleCard(t shareTarget) cardBuilder {
	colors := s.lk.cardColors()
	return func(cover image.Image, size sharecard.Size) sharecard.Card {
		if size == sharecard.Story {
			return storySticker(t, colors, cover, size)
		}
		c := sharecard.Card{
			Size: size, Colors: colors, Cover: cover,
			Lines: []sharecard.Line{
				{Text: strings.ToUpper(t.kind), Size: 34, Weight: 600, Ink: colors.Accent},
				{Text: t.title, Size: 88, Weight: 700, MaxLines: 3, Gap: 18},
			},
			Foot: []sharecard.Line{{Text: "MixMusic", Size: 34, Weight: 600, Ink: colors.Accent}},
		}
		if t.subtitle != "" {
			c.Lines = append(c.Lines, sharecard.Line{Text: t.subtitle, Size: 52, Weight: 400, Ink: colors.Muted, MaxLines: 2, Gap: 20})
		}
		return c
	}
}

// storySticker is the story card of t: its title, bold up to 3 rows, and
// its second line up to 2, in a panel with the cover.
func storySticker(t shareTarget, colors sharecard.Colors, cover image.Image, size sharecard.Size) sharecard.Card {
	c := sharecard.Card{
		Size: size, Colors: colors, Cover: cover, Style: sharecard.StyleSticker,
		Lines: []sharecard.Line{{Text: t.title, Size: 60, Weight: 700, MaxLines: 3}},
		Mark:  &sharecard.Mark{Logo: cardLogo(), Name: sharecard.Line{Text: "MixMusic", Size: 30, Weight: 700}},
	}
	if t.subtitle != "" {
		c.Lines = append(c.Lines, sharecard.Line{Text: t.subtitle, Size: 42, Weight: 400, MaxLines: 2, Gap: 14})
	}
	return c
}

// saveFileDialog asks the user where to save a file, as MyGo's dialog
// does; tests replace it.
var saveFileDialog = func(opts mygo.SaveDialogOptions) (string, error) { return mygo.Dialog.Save(opts) }

// cardCoverWait is how long the cover of a card may take to come.
const cardCoverWait = 20 * time.Second

// shareSheet opens the system's share sheet with o, as a phone shares;
// tests replace it.
var shareSheet = func(o mygo.ShareOptions) error { return mygo.Share(o) }

// sendLink opens the share sheet with url, beside the main thread, and says
// why when it can't.
func (s *shell) sendLink(url string) {
	go func() {
		if err := shareSheet(mygo.ShareOptions{URL: url}); err != nil {
			s.update(func() { s.notes = append(s.notes, noticeOf(err)) })
		}
	}()
}

// keepCard keeps the card build makes, at size: a computer saves it where
// the user says (saveCard), and a phone, which has no such dialog, shares
// it through the system's sheet (sendCard), whose Save Image saves it.
func (s *shell) keepCard(name string, art []media.Image, size sharecard.Size, build cardBuilder) {
	if onPhone {
		s.sendCard(name, art, size, build)
		return
	}
	s.saveCard(name, art, size, build)
}

// sendCard draws the card build makes, at size, beside the main thread,
// into the temporary folder, and opens the share sheet with it (#911).
func (s *shell) sendCard(name string, art []media.Image, size sharecard.Size, build cardBuilder) {
	fam := s.lk.cardFamily()
	go func() {
		dir := filepath.Join(os.TempDir(), "mixmusic-share")
		path, err := "", os.MkdirAll(dir, 0o755)
		if err == nil {
			path, err = s.writeCard(filepath.Join(dir, cardFileName(name)), art, size, fam, build)
		}
		if err == nil {
			err = shareSheet(mygo.ShareOptions{Files: []string{path}})
		}
		if err != nil {
			s.update(func() { s.notes = append(s.notes, noticeOf(err)) })
		}
	}()
}

// saveCard asks where to save the card build makes, at size, beside the
// main thread, then draws it with the cover art gives, if it comes, and
// writes it as a PNG. name is what to call the file at first.
func (s *shell) saveCard(name string, art []media.Image, size sharecard.Size, build cardBuilder) {
	win := s.win
	fam := s.lk.cardFamily()
	go func() {
		path, err := saveFileDialog(mygo.SaveDialogOptions{Parent: win, Title: locales.ShareSaveTitle(), DefaultPath: cardFileName(name),
			ButtonLabel: locales.ShareSaveButton(), Filters: []mygo.FileFilter{{Name: locales.SharePNGImage(), Extensions: []string{"png"}}}, CreateDirectories: true})
		if err == nil && path == "" {
			return
		}
		if err == nil {
			path, err = s.writeCard(path, art, size, fam, build)
		}
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.notes = append(s.notes, notice(locales.ShareSaved(filepath.Base(path))))
		})
	}()
}

// writeCard draws the card and writes it to path, with .png at its end,
// and returns where it wrote. A cover that doesn't come leaves the card
// without it.
func (s *shell) writeCard(path string, art []media.Image, size sharecard.Size, fam sharecard.Family, build cardBuilder) (string, error) {
	if !strings.EqualFold(filepath.Ext(path), ".png") {
		path += ".png"
	}
	var cover image.Image
	if u := artworkURL(art, 600); u != "" {
		ctx, cancel := context.WithTimeout(context.Background(), cardCoverWait)
		cover, _ = s.art.src.Image(ctx, u)
		cancel()
	}
	var buf bytes.Buffer
	if err := build(cover, size).PNG(&buf, fam); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, buf.Bytes(), 0o644)
}

// cardFileName is a file name for the card of what is called title.
func cardFileName(title string) string {
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 0x20 {
			return '-'
		}
		return r
	}, strings.TrimSpace(title))
	name = strings.Trim(name, " .-")
	if name == "" {
		name = "MixMusic"
	}
	if r := []rune(name); len(r) > 80 {
		name = string(r[:80])
	}
	return name + ".png"
}
