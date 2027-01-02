// Package nowplaying shows what MixMusic's own audio engine plays in the
// system's media controls, and passes on what they ask: macOS's Now
// Playing, which Control Center, the media keys and headphones reach, an
// MPRIS player on Linux, which desktops show and pass their media keys to,
// and Windows' media flyout, which the volume keys and Quick Settings
// show. The webview does this for the audio it plays itself; the engine
// plays outside it.
package nowplaying

import (
	"errors"
	"runtime"
	"strings"
	"sync"
	"time"
)

// ErrUnsupported is returned where MixMusic can't reach the system's media
// controls.
var ErrUnsupported = errors.New("nowplaying: the system's media controls are not supported here")

// Info is what plays.
type Info struct {
	// ID tells tracks apart.
	ID      string
	Title   string
	Artists []string
	Album   string
	// Artwork is the address of an https image of the track, or of the
	// cover of a track on this computer that MixMusic keeps, or empty,
	// which tells covers apart: the systems take Cover, or CoverFile.
	Artwork string
	// Cover is the image at Artwork, as its host sent it, once MixMusic
	// has it: macOS and Windows show it. Show keeps it, so it mustn't
	// change after.
	Cover []byte
	// CoverFile is the path of a file of Cover, which MPRIS hands the
	// desktop, as desktops read covers from files: where CoverFiles is set.
	CoverFile string
	Duration  time.Duration
	// Position is where the track was at At.
	Position time.Duration
	At       time.Time
	Playing  bool
	// Waiting is set while the track waits for the network, to play on
	// once it answers: Playing isn't set then. A phone keeps MixMusic
	// running in the background for it (#1590); computers show it paused.
	Waiting bool
	// Volume is from 0 to 1.
	Volume float64
	// Rate is the speed the track plays at, from MinRate to MaxRate, at
	// which the position moves on: 1 is its own, as is 0.
	Rate float64
	// SkipBack and SkipForward are how far the controls skip back and
	// ahead, as macOS's Now Playing offers them while an episode plays
	// (#647): none while they are 0.
	SkipBack, SkipForward time.Duration
	// Line is the line of the lyrics sung now (#557), which the controls
	// show in place of the artist or the title, as LineIn says: "" for
	// the plain ones, as before the first line, in a gap, and for lyrics
	// that are not synced or that the controls may not show.
	Line   string
	LineIn LineIn
	// Lyrics are the whole lyrics as plain text, which MPRIS hands the
	// desktop as xesam:asText: "" for none. Only Linux's controls have a
	// field for it.
	Lyrics string
}

// LineIn is the field of the media controls the line sung shows in the
// place of: a small screen, as a car's or a headset's, may show only one.
type LineIn int

const (
	// LineInArtist is the artist, as at first.
	LineInArtist LineIn = iota
	// LineInTitle is the title.
	LineInTitle
	// LineApart is neither: the controls take the line beside both, as
	// Android's do, and show it in place of the title themselves.
	LineApart
)

// apartLine returns the line sung that the controls take beside the title and
// the artists, or "".
func (i *Info) apartLine() string {
	if i.LineIn == LineApart {
		return i.Line
	}
	return ""
}

// shownTitle returns the title the controls show: the line sung, when it
// takes the title's place.
func (i *Info) shownTitle() string {
	if i.Line != "" && i.LineIn == LineInTitle {
		return i.Line
	}
	return i.Title
}

// shownArtists returns the artists the controls show: the line sung, when
// it takes their place.
func (i *Info) shownArtists() []string {
	if i.Line != "" && i.LineIn == LineInArtist {
		return []string{i.Line}
	}
	return i.Artists
}

// shownArtist returns shownArtists as one text, the artists joined.
func (i *Info) shownArtist() string { return strings.Join(i.shownArtists(), ", ") }

// CoverFiles is set where the system's controls take a cover's file, not
// its bytes: on Linux, MPRIS hands the desktop its address.
const CoverFiles = runtime.GOOS == "linux"

// The speeds MixMusic plays at, which the system's controls may ask: as
// slow as a fifth of a track's speed (#652) in Slowed + reverb, 0.85 of it
// (#547).
const (
	MinRate = 0.17
	MaxRate = 3
)

// cover returns the address of the cover Info has, or "" when it has none.
func (i *Info) cover() string {
	if len(i.Cover) == 0 {
		return ""
	}
	return i.Artwork
}

// rate returns the speed the track plays at.
func (i *Info) rate() float64 {
	if i.Rate > 0 {
		return i.Rate
	}
	return 1
}

// position returns where the track is at now.
func (i *Info) position(now time.Time) time.Duration {
	p := i.Position
	if i.Playing && !i.At.IsZero() {
		p += time.Duration(float64(now.Sub(i.At)) * i.rate())
	}
	if i.Duration > 0 {
		p = min(p, i.Duration)
	}
	return max(p, 0)
}

// seekSkew is how far a position may be from where the one before went on
// to before it counts as a seek: positions come from the page about every
// second.
const seekSkew = 1500 * time.Millisecond

// change tells what differs from one Info to the next.
type change struct {
	// track is set for another track, or other details of it.
	track   bool
	playing bool
	// seeked is set when the position jumped in the same track.
	seeked bool
	volume bool
	// rate is set when the track plays at another speed.
	rate bool
	// skip is set when the controls skip by other times.
	skip bool
	// line is set when the line sung, the field it takes the place of, or
	// the lyrics differ: only text changes, and the cover stays.
	line bool
}

func (c change) any() bool {
	return c.track || c.playing || c.seeked || c.volume || c.rate || c.skip || c.line
}

// onlyLine reports whether nothing but the line sung changed.
func (c change) onlyLine() bool {
	return c.line && !c.track && !c.playing && !c.seeked && !c.volume && !c.rate && !c.skip
}

// diff returns what changed from prev, what the system's controls go on
// from, to next.
func diff(prev, next *Info) change {
	if prev == nil || next == nil {
		return change{track: true, playing: true}
	}
	var c change
	c.track = prev.ID != next.ID || prev.Title != next.Title || prev.Album != next.Album ||
		prev.Artwork != next.Artwork || prev.cover() != next.cover() || prev.CoverFile != next.CoverFile ||
		prev.Duration != next.Duration || !equal(prev.Artists, next.Artists)
	c.playing = prev.Playing != next.Playing || prev.Waiting != next.Waiting
	if !c.track {
		d := next.Position - prev.position(next.At)
		c.seeked = d > seekSkew || d < -seekSkew
	}
	c.volume = prev.Volume != next.Volume
	c.rate = prev.rate() != next.rate()
	c.skip = prev.SkipBack != next.SkipBack || prev.SkipForward != next.SkipForward
	c.line = prev.Line != next.Line || prev.LineIn != next.LineIn || prev.Lyrics != next.Lyrics
	return c
}

func valid(s string) string { return strings.ToValidUTF8(s, "�") }

// mprisNames returns the bus name of the MPRIS player, and the name of
// the desktop entry it gives, inside the Flatpak whose ID is flatpakID,
// or outside any when that is "". A Flatpak's sandbox lets it own only
// names under its ID, such as org.mpris.MediaPlayer2.<ID>, and names its
// desktop entry after the ID.
func mprisNames(flatpakID string) (bus, desktopEntry string) {
	if flatpakID == "" {
		return "org.mpris.MediaPlayer2.mixmusic", "mixmusic"
	}
	return "org.mpris.MediaPlayer2." + flatpakID, flatpakID
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Command is what the system's media controls ask of the player.
type Command int

const (
	Play Command = iota
	Pause
	Toggle
	Next
	Previous
	// Seek moves to the Request's Position.
	Seek
	// Skip moves by the Request's By, back for a negative one: macOS's Now
	// Playing asks it, by the times of Info's SkipBack and SkipForward.
	Skip
	// SetVolume sets the Request's Volume. MPRIS asks it.
	SetVolume
	// Raise shows the player's window. MPRIS asks it.
	Raise
	// SetRate plays at the Request's Rate, from MinRate to MaxRate. MPRIS
	// asks it.
	SetRate
	// PlayItem plays the BrowseItem whose ID is the Request's Item: a car's
	// screen asks it, in Android Auto (#1919).
	PlayItem
)

// Request is a Command with what it needs.
type Request struct {
	Command  Command
	Position time.Duration
	Volume   float64
	Rate     float64
	// By is how far Skip moves.
	By time.Duration
	// Item is the ID of the BrowseItem PlayItem plays.
	Item string
}

// Browse is what a car's screen lists of MixMusic, as Android Auto shows
// it: the tracks after the one that plays, and those played last, each
// list under its name in the app's language. Current is the track that
// plays, if one does, which Android's media controls show after a restart.
type Browse struct {
	UpNextName string
	UpNext     []BrowseItem
	RecentName string
	Recent     []BrowseItem
	Current    *BrowseItem
}

// BrowseItem is a track a car's screen lists, which PlayItem plays by ID.
type BrowseItem struct {
	ID      string
	Title   string
	Artists []string
	Album   string
}

// clean returns b with its texts in UTF-8, as the systems take them.
func (b Browse) clean() Browse {
	out := Browse{UpNextName: valid(b.UpNextName), RecentName: valid(b.RecentName)}
	items := func(in []BrowseItem) []BrowseItem {
		cleaned := make([]BrowseItem, len(in))
		for i, it := range in {
			cleaned[i] = BrowseItem{ID: it.ID, Title: valid(it.Title), Album: valid(it.Album), Artists: make([]string, len(it.Artists))}
			for j, a := range it.Artists {
				cleaned[i].Artists[j] = valid(a)
			}
		}
		return cleaned
	}
	out.UpNext, out.Recent = items(b.UpNext), items(b.Recent)
	if b.Current != nil {
		out.Current = &items([]BrowseItem{*b.Current})[0]
	}
	return out
}

// requests is how many requests wait for the handler before more are
// dropped: the system's controls never wait for it.
const requests = 16

// Controls shows what plays in the system's media controls.
type Controls struct {
	sys   platform
	mu    sync.Mutex
	want  *Info
	words Words
	// browse is the Browse to show next, once Browse asks it.
	browse   *Browse
	kick     chan struct{}
	requests chan Request
	stop     chan struct{}
	done     chan struct{}
	// lineGap is how soon after a line sung showed another may: the
	// system's own rate, as LineGap says.
	lineGap time.Duration
}

// LineGap returns how soon after one line sung showed in the media
// controls of the system goos another may, the lines in between being
// dropped for the latest. The systems take no more:
//
//   - Windows' flyout and macOS's Now Playing document no rate, and each
//     update of the flyout or of Now Playing is passed on to car and
//     headset screens over Bluetooth, which take a few a second at most: 1
//     second.
//   - MPRIS is a D-Bus signal a desktop's widget redraws from; BlueZ's
//     mpris-proxy passes it on over Bluetooth in the same way: 500
//     milliseconds.
//   - Android's NotificationManager takes 5 updates a second of an app
//     and drops the rest, and the notification of the session is one of
//     them, with the position, the status and the rate; iOS's Now Playing
//     has no rate, and Bluetooth is as above: 1 second.
func LineGap(goos string) time.Duration {
	if goos == "linux" {
		return 500 * time.Millisecond
	}
	return time.Second
}

// platform is a system's media controls.
type platform interface {
	// show shows info, or nothing for nil.
	show(info *Info)
	close()
}

// worded is a system's media controls that MixMusic names, in the app's
// language: a phone's.
type worded interface {
	setWords(w Words)
}

// browser is a system's media controls that list what a car's screen
// shows: a phone's session, which Android Auto browses.
type browser interface {
	showBrowse(b Browse)
}

// artworkReader is a system's media controls that tell back the cover
// they hold: macOS's Now Playing.
type artworkReader interface {
	// heldArtwork returns the size of the cover the controls hold, in
	// points, and false when they hold none.
	heldArtwork() (width, height float64, ok bool)
}

// Artwork returns the size of the cover the system's controls hold now,
// as they tell it back, and whether they hold one: where they tell it,
// as Now Playing on macOS does, else told is false.
func (c *Controls) Artwork() (width, height float64, ok, told bool) {
	r, told := c.sys.(artworkReader)
	if !told {
		return 0, 0, false, false
	}
	width, height, ok = r.heldArtwork()
	return width, height, ok, true
}

// Open reaches the system's media controls, which show nothing until Show.
// handle gets what they ask, one request at a time, on a goroutine of its
// own. run runs a function on the main thread and waits for it, which
// macOS's controls need; nil runs it in place.
func Open(handle func(Request), run func(func())) (*Controls, error) {
	if run == nil {
		run = func(fn func()) { fn() }
	}
	c := newControls()
	sys, err := open(c.ask, run)
	if err != nil {
		return nil, err
	}
	c.start(sys, handle)
	return c, nil
}

func newControls() *Controls {
	return &Controls{
		kick:     make(chan struct{}, 1),
		requests: make(chan Request, requests),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
		lineGap:  LineGap(runtime.GOOS),
	}
}

// start shows what Show asks on sys, and passes on what it asks to handle.
func (c *Controls) start(sys platform, handle func(Request)) {
	c.sys = sys
	go c.loop()
	go func() {
		for {
			select {
			case r := <-c.requests:
				handle(r)
			case <-c.stop:
				return
			}
		}
	}()
}

// ask passes on what the system's controls ask.
func (c *Controls) ask(r Request) {
	select {
	case c.requests <- r:
	default:
	}
}

// Show shows info in the system's media controls, or nothing for nil. It
// returns at once: the controls follow in the background.
func (c *Controls) Show(info *Info) {
	if info != nil {
		// The systems take only UTF-8: NSString makes nil of the rest, and
		// GVariant refuses it.
		cp := *info
		cp.Title, cp.Album, cp.Artwork = valid(info.Title), valid(info.Album), valid(info.Artwork)
		cp.Line, cp.Lyrics = valid(info.Line), valid(info.Lyrics)
		cp.Artists = make([]string, len(info.Artists))
		for i, a := range info.Artists {
			cp.Artists[i] = valid(a)
		}
		info = &cp
	}
	c.mu.Lock()
	c.want = info
	c.mu.Unlock()
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

// SetWords has the controls say w from what Show shows next on, and in what
// they show now. It returns at once, as Show does.
func (c *Controls) SetWords(w Words) {
	c.mu.Lock()
	c.words = w
	c.mu.Unlock()
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

// Browse shows b on a car's screen, where the system's controls list what
// one shows: on phones. It returns at once, as Show does.
func (c *Controls) Browse(b Browse) {
	if _, ok := c.sys.(browser); !ok {
		return
	}
	b = b.clean()
	c.mu.Lock()
	c.browse = &b
	c.mu.Unlock()
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

// Close takes MixMusic out of the system's media controls.
func (c *Controls) Close() {
	close(c.stop)
	<-c.done
}

func (c *Controls) loop() {
	defer close(c.done)
	shown := false
	// last is what was shown last, and lineAt when its line showed, for
	// the rate of the lines.
	var last *Info
	var lineAt time.Time
	// said are the words the controls say.
	var said Words
	var later *time.Timer
	defer func() {
		if later != nil {
			later.Stop()
		}
	}()
	for {
		select {
		case <-c.stop:
			if shown {
				c.sys.show(nil)
			}
			c.sys.close()
			return
		case <-c.kick:
		}
		c.mu.Lock()
		want, words, browse := c.want, c.words, c.browse
		c.browse = nil
		c.mu.Unlock()
		if w, ok := c.sys.(worded); ok && words != said {
			w.setWords(words)
			said = words
		}
		if browse != nil {
			c.sys.(browser).showBrowse(*browse)
		}
		if want == nil && !shown || want != nil && want == last {
			// Nothing new: the wake of a line that showed meanwhile.
			continue
		}
		if want != nil && last != nil && diff(last, want).onlyLine() {
			// A line sung too soon after the one before waits for its time,
			// and the latest line that comes meanwhile takes its place.
			if wait := c.lineGap - time.Since(lineAt); wait > 0 {
				if later == nil {
					later = time.AfterFunc(wait, func() {
						select {
						case c.kick <- struct{}{}:
						default:
						}
					})
				} else {
					later.Reset(wait)
				}
				continue
			}
		}
		if later != nil {
			later.Stop()
		}
		if want != nil && (last == nil && want.Line != "" || last != nil && last.Line != want.Line) {
			lineAt = time.Now()
		}
		c.sys.show(want)
		shown, last = want != nil, want
	}
}
