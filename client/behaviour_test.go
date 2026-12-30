package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"maps"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/sysproxy"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/locales"
)

// The tests of how the whole interface behaves, by the rules of
// CONTRIBUTING.md's How the interface behaves: they press what the pages
// have, whatever it is, and compare what the window shows, so a new switch
// or choice is held to them with no test of its own.

// switchRoles are the roles of what a second press brings back.
var switchRoles = []ui.AccessRole{ui.RoleSwitch, ui.RoleToggleButton, ui.RoleCheckBox}

// leftAlone tells why the walk doesn't press what has the name, a switch or a
// group of choices, or "". What each does has tests of its own, some of the
// code behind it alone.
func leftAlone(name string) string {
	switch name {
	case locales.DesktopSettingsLogin(), locales.DesktopSettingsMediaKeysTitle(), locales.RemoteSwitch(), locales.PhoneRemoteSwitch(),
		locales.ControlLabel(), locales.AssistantsSwitch(), locales.OverlayLabel(), locales.FloatingLyricsTitle(), locales.ExclusiveTitle(),
		locales.KeepOnTopTitle():
		return "it reaches past the window, to the computer the tests run on, its network or another window"
	case locales.NetworkProxy(), locales.NetworkIPVersion():
		return "it holds for the whole process, and takes away the closed port that keeps the tests off the network"
	case locales.PlayerRepeatOff():
		return "it has three states, and its name tells which"
	case locales.PlayerShuffle():
		return "it plays the queue in another order each time"
	case locales.PlayerLike(), locales.PlayerDislike():
		return "a dislike plays the next song, and a like puts the song first in its list"
	}
	for _, t := range testTracks {
		if name == locales.TracksLike(t.Title) || name == locales.TracksDislike(t.Title) {
			return leftAlone(locales.PlayerLike())
		}
	}
	return ""
}

// control is a switch or a choice of a page: the at-th of those of its role
// and name, of the group in for a choice, by which it is found again once
// the page is made again.
type control struct {
	role     ui.AccessRole
	in, name string
	at       int
}

func (c control) String() string {
	out := fmt.Sprintf("%q", c.name)
	if c.in != "" {
		out = fmt.Sprintf("%q of %q", c.name, c.in)
	}
	if c.at > 0 {
		out += fmt.Sprintf(", no. %d", c.at+1)
	}
	return out
}

// shown is a control as the window shows it now.
type shown struct {
	control
	ui.AccessInfo
}

// controlsOf are the switches and the choices the window shows.
func controlsOf(tt *ui.Tester) (out []shown) {
	all := laidOut(tt)
	names := map[uint64]string{}
	for _, a := range all {
		names[a.ID] = a.Name
	}
	seen := map[control]int{}
	for _, a := range all {
		if a.Role != ui.RoleRadio && !slices.Contains(switchRoles, a.Role) {
			continue
		}
		c := control{role: a.Role, name: a.Name}
		if a.Role == ui.RoleRadio {
			c.in = names[a.ParentID]
		}
		at := seen[c]
		seen[c]++
		c.at = at
		out = append(out, shown{c, a})
	}
	return out
}

// thereBack is a control to press, and the one that takes it back: itself, or
// the choice its group had.
type thereBack struct{ there, back control }

// pressesOf are the presses the window's controls take.
func pressesOf(tt *ui.Tester) (out []thereBack) {
	all := controlsOf(tt)
	for _, c := range all {
		if c.Disabled || leftAlone(c.name) != "" || c.in != "" && leftAlone(c.in) != "" {
			continue
		}
		if c.role != ui.RoleRadio {
			out = append(out, thereBack{c.control, c.control})
			continue
		}
		if i := slices.IndexFunc(all, func(o shown) bool { return o.role == c.role && o.ParentID == c.ParentID && (o.Checked || o.Selected) }); i >= 0 && all[i].control != c.control {
			out = append(out, thereBack{c.control, all[i].control})
		}
	}
	return out
}

// read is what screen readers read of c now.
func (c control) read(tt *ui.Tester) (ui.AccessInfo, bool) {
	all := controlsOf(tt)
	i := slices.IndexFunc(all, func(o shown) bool { return o.control == c })
	if i < 0 {
		return ui.AccessInfo{}, false
	}
	return all[i].AccessInfo, true
}

// on is whether c is on, or chosen.
func (c control) on(tt *ui.Tester) bool {
	a, ok := c.read(tt)
	return ok && (a.Checked || a.Selected)
}

// press scrolls the page to c in a window of w × h, clicks it and takes the
// pointer away, so that no tooltip shows.
func (c control) press(s *shell, tt *ui.Tester, w, h float32) error {
	last := float32(math.Inf(1))
	for range 50 {
		a, ok := c.read(tt)
		if !ok {
			return fmt.Errorf("it is gone")
		}
		// Clear of the bars at the window's top and foot, or as near the
		// middle as the page scrolls.
		b := a.Bounds
		whole := b.H >= a.UnclippedBounds.H-1 && b.W > 0
		if whole && b.Y > 0.2*h && b.Y+b.H < 0.8*h || b.W > 0 && b.H > 0 && a.UnclippedBounds.Y == last {
			tt.ClickAt(pt(b.X+b.W/2, b.Y+b.H/2))
			tt.MoveTo(pt(1, h-1))
			drain(s)
			return nil
		}
		if a.UnclippedBounds.Y == last {
			return fmt.Errorf("it can't be scrolled to, at %v", a.UnclippedBounds)
		}
		last = a.UnclippedBounds.Y
		tt.Scroll(pt(w/2, h/2), 0, last-h/2)
		settle(tt)
	}
	return fmt.Errorf("the page doesn't stay where it is scrolled")
}

// windowShows is what the window shows: each element with its state and its
// size, and every text, but the lyrics' preview, which moves by itself, and
// the toasts and tooltips, which go by themselves.
func windowShows(tt *ui.Tester) (out []string) {
	moves := previewLinesOf()
	passing, words := map[uint64]bool{}, map[string]int{}
	for _, a := range laidOut(tt) {
		if a.Role == ui.RoleStatus || a.Role == ui.RoleTooltip || passing[a.ParentID] {
			passing[a.ID] = true
			words[a.Name]++
			continue
		}
		if slices.Contains(moves, a.Name) {
			continue
		}
		out = append(out, fmt.Sprintf("role %d %q value %q description %q on %v partly %v chosen %v open %v disabled %v, %.0f×%.0f",
			a.Role, a.Name, a.Value, a.Description, a.Checked, a.Mixed, a.Selected, a.Expanded, a.Disabled, a.UnclippedBounds.W, a.UnclippedBounds.H))
	}
	for _, text := range tt.Texts() {
		if words[text] > 0 {
			words[text]--
			continue
		}
		if !slices.Contains(moves, text) {
			out = append(out, fmt.Sprintf("the text %q", text))
		}
	}
	return out
}

// onlyOne are the first lines only one of was and now has.
func onlyOne(was, now []string) string {
	var out []string
	for _, side := range []struct {
		sign string
		a, b []string
	}{{"-", was, now}, {"+", now, was}} {
		for _, l := range side.a {
			if !slices.Contains(side.b, l) {
				out = append(out, side.sign+" "+l)
			}
		}
	}
	if len(out) == 0 {
		return "the same, in another order or number"
	}
	return strings.Join(out[:min(len(out), 10)], "\n\t")
}

// writtenOut are the settings a control writes out as they were by default,
// once it is pressed there and back.
var writtenOut = []string{"themeOptions", "lyricsSources"}

// savesNothing reports whether a press of c changes no setting.
func savesNothing(c control) bool {
	switch c.name {
	case locales.LyricsFind(), locales.VolumeMute(), locales.MemoryRecordTitle():
		return true // the window's, the player's, until the next start
	case locales.LibrefmSettingsOwnAccount():
		return true // it opens the fields, which save
	}
	// So do these two: the choice is saved with the keys.
	return c.in == locales.IdentifySettingsService() || c.in == locales.AccountSettingsSpotifyMethodTitle()
}

// settingsNow are the settings saved, by their names.
func settingsNow(t *testing.T, s *shell) map[string]string {
	t.Helper()
	data, err := json.Marshal(s.svc.Preferences.Get())
	if err != nil {
		t.Fatal(err)
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for name, v := range all {
		out[name] = string(v)
	}
	return out
}

// outputBroken tells what is wrong with what a window w wide shows, whatever
// its state: what screen readers can't tell (accessRules), a group of choices
// that tells none is chosen, and the controls that run past the window's
// sides, where no one can press them.
func outputBroken(tt *ui.Tester, w float32) []string {
	out := accessBroken(tt, false)
	chosen := map[string]bool{}
	for _, c := range controlsOf(tt) {
		if c.role == ui.RoleRadio {
			chosen[c.in] = chosen[c.in] || c.Checked || c.Selected
		}
	}
	for group, one := range chosen {
		if !one {
			out = append(out, fmt.Sprintf("no choice of %q reads chosen", group))
		}
	}
	for _, a := range laidOut(tt) {
		if b := a.UnclippedBounds; controlRoles[a.Role] && (b.X < -0.5 || b.X+b.W > w+0.5) {
			out = append(out, fmt.Sprintf("%q runs past the window's side: from %.0f to %.0f of %.0f", a.Name, b.X, b.X+b.W, w))
		}
	}
	return out
}

// comes draws frames until ok, for what comes from the player or a file, and
// reports whether it did: a busy disk holds a file up for seconds.
func comes(s *shell, tt *ui.Tester, ok func() bool) bool {
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		drain(s)
		settle(tt)
		if ok() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
	}
}

// walk goes through the controls of the pages of a window of w × h.
type walk struct {
	t    *testing.T
	s    *shell
	tt   *ui.Tester
	w, h float32
	// loads counts what the pages ask the services and wait for.
	loads *atomic.Int32
	// path is the page's, and start the settings each page starts with.
	path  string
	start settings.Settings
	// pressed are the controls done, by their pages.
	pressed map[string]bool
	// was and set are the window and the settings before a press, and broken
	// what was wrong with the page as it opened, which is told once.
	was    []string
	set    map[string]string
	broken []string
}

// open shows the page at p, with the settings the walk started with.
func (k *walk) open(p string) {
	k.t.Helper()
	k.path = p
	if _, err := k.s.svc.Preferences.Set(k.start); err != nil {
		k.t.Fatal(err)
	}
	k.s.refresh()
	// The system's answer, which needs the app's main loop, and GitHub's: a
	// service turned off drops what the pages got.
	k.s.loads["openAtLogin"] = &loaded[bool]{done: true}
	k.s.loads["release"] = &loaded[app.Release]{done: true}
	show(k.s, k.tt, p)
	k.rest()
	was := k.broken
	k.broken = outputBroken(k.tt, k.w)
	for _, why := range k.broken {
		if !slices.Contains(was, why) {
			k.t.Errorf("%.0f wide, %s: %s", k.w, p, why)
		}
	}
}

// rest keeps what the window shows once all it asked for came.
func (k *walk) rest() {
	k.t.Helper()
	k.was = nil
	if !comes(k.s, k.tt, func() bool {
		if k.loads.Load() > 0 {
			k.was = nil
			return false
		}
		now := windowShows(k.tt)
		same := slices.Equal(k.was, now)
		k.was = now
		return same
	}) {
		k.t.Errorf("%.0f wide, %s doesn't come to rest", k.w, k.path)
	}
	k.set = settingsNow(k.t, k.s)
}

// first is whether c of the page isn't done yet: the player bar's are on
// every page.
func (k *walk) first(c control) bool {
	key := k.path + " " + c.String()
	if c.role == ui.RoleToggleButton {
		key = c.String()
	}
	was := k.pressed[key]
	k.pressed[key] = true
	return !was
}

// through presses there and back what the window shows that takes a press,
// but the presses of known, and reports whether all went well.
func (k *walk) through(known []thereBack) bool {
	k.t.Helper()
	well := true
	for _, p := range pressesOf(k.tt) {
		if slices.Contains(known, p) || !k.first(p.there) {
			continue
		}
		wrong := k.thereAndBack(p)
		for _, why := range wrong {
			k.t.Errorf("%.0f wide, %s: %s: %s", k.w, k.path, p.there, why)
		}
		if len(wrong) == 0 {
			continue
		}
		well = false
		if known != nil {
			// What brought it takes itself back no more.
			return false
		}
		k.open(k.path)
	}
	return well
}

// guarded ends the test if the press p took away the closed port that keeps the
// tests off the network, before what it shows asks for more.
func (k *walk) guarded(p thereBack) {
	k.t.Helper()
	if to := sysproxy.Through("https://music.youtube.com/"); !strings.HasSuffix(to, "127.0.0.1:9") {
		k.t.Fatalf("%.0f wide, %s: %s takes away the closed port that keeps the tests off the network: requests go through %q. Name it in leftAlone", k.w, k.path, p.there, to)
	}
}

// thereAndBack makes the press p, those of the controls it brings, and the
// way back, and tells what is wrong: a press the control doesn't show, a
// window that isn't whole after it, or what the window or the settings have
// in the end that they hadn't before.
func (k *walk) thereAndBack(p thereBack) (wrong []string) {
	k.t.Helper()
	was, set, known := k.was, k.set, pressesOf(k.tt)
	on, saved := p.there.on(k.tt), settingsNow(k.t, k.s)
	if err := p.there.press(k.s, k.tt, k.w, k.h); err != nil {
		return []string{err.Error()}
	}
	if !comes(k.s, k.tt, func() bool { return p.there.on(k.tt) != on }) {
		return []string{fmt.Sprintf("pressed, it doesn't show it: on %v still", on)}
	}
	k.guarded(p)
	if wrong := slices.DeleteFunc(outputBroken(k.tt, k.w), func(why string) bool { return slices.Contains(k.broken, why) }); len(wrong) > 0 {
		return append(wrong, "so it shows once pressed")
	}
	switch same := maps.Equal(saved, settingsNow(k.t, k.s)); {
	case same && !savesNothing(p.there):
		return []string{"pressed, it saves nothing: a setting is lost at the next start, and what is none is named in savesNothing"}
	case !same && savesNothing(p.there):
		return []string{"pressed, it changes a setting: take it out of savesNothing"}
	}
	// The group's own choices go back to another choice now.
	had := func(n thereBack) bool {
		return n.there.in != "" && n.there.in == p.there.in || slices.ContainsFunc(known, func(o thereBack) bool { return o.there == n.there })
	}
	if now := pressesOf(k.tt); slices.ContainsFunc(now, func(n thereBack) bool { return !had(n) }) {
		k.rest()
		if !k.through(append([]thereBack{p}, slices.DeleteFunc(now, func(n thereBack) bool { return !had(n) })...)) {
			return []string{"what it brings isn't as it was"}
		}
	}
	if err := p.back.press(k.s, k.tt, k.w, k.h); err != nil {
		return []string{fmt.Sprintf("the way back, %s: %v", p.back, err)}
	}
	if !comes(k.s, k.tt, func() bool { return slices.Equal(was, windowShows(k.tt)) }) {
		wrong = append(wrong, "there and back, the window shows\n\t"+onlyOne(was, windowShows(k.tt)))
	}
	for name, v := range settingsNow(k.t, k.s) {
		if v != set[name] && !slices.Contains(writtenOut, name) {
			wrong = append(wrong, fmt.Sprintf("there and back, the setting %s went from %s to %s", name, set[name], v))
		}
	}
	k.was, k.set = was, set
	return wrong
}

// TestControlsThereAndBack presses each switch of each page twice, and
// chooses each choice then the one it had, on a computer and on a phone, and
// so the ones that a press brings: each press shows on the control and leaves
// a window that is whole, and the way back brings back the window and the
// settings as they were.
func TestControlsThereAndBack(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	// The system is never asked to let the tests' notifications show.
	wasAllow := allowNotifications
	allowNotifications = func(*shell) error { return nil }
	t.Cleanup(func() { allowNotifications = wasAllow })
	// Nor which tools this computer has.
	wasTools := toolsOf
	toolsOf = func(*shell, context.Context) tools.Status { return tools.Status{} }
	t.Cleanup(func() { toolsOf = wasTools })
	var loads atomic.Int32
	wasLoad := startLoad
	startLoad = func(ask func()) {
		loads.Add(1)
		wasLoad(func() {
			defer loads.Add(-1)
			ask()
		})
	}
	t.Cleanup(func() { startLoad = wasLoad })
	for _, w := range []int{1280, 320} {
		onPhone = w < phoneWidth
		s := accessShell(t)
		set := s.svc.Preferences.Get()
		// Choosing a room or an echo turns it on, which the way back leaves
		// so: they are on from the start.
		set.Panel, set.Equalizer.Reverb.On, set.Equalizer.Echo.On = "none", true, true
		// Unset, it is the system's the tests run on, which a phone may lack.
		set.SpotifyPlayback = settings.SpotifyPlaybackMatch
		s.panel.Set("")
		k := &walk{t: t, s: s, tt: testerOf(t, s, w, 900), w: float32(w), h: 900, loads: &loads, start: set, pressed: map[string]bool{}}
		for _, p := range accessPaths() {
			if tab, ok := strings.CutPrefix(p, "/settings/"); ok && !slices.Contains(shownSettingsTabs(s.showsKeys()), tab) {
				continue // a phone has no such section, and shows another
			}
			k.open(p)
			k.through(nil)
		}
		t.Logf("%d wide: %d switches and choices", w, len(k.pressed))
	}
}

// coverRed fills the covers of TestCoverOrPicture: nothing else is as red.
var coverRed = color.RGBA{R: 250, G: 5, B: 70, A: 255}

// redCovers gives every address a cover of coverRed.
type redCovers struct{}

func (redCovers) Image(context.Context, string) (image.Image, error) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	draw.Draw(img, img.Bounds(), image.NewUniform(coverRed), image.Point{}, draw.Src)
	return img, nil
}

// coverShows reports whether the window draws a cover at least 150 wide and
// high: larger than the player bar's, a row's or a tile's.
func coverShows(tt *ui.Tester) bool {
	const step, across = 10, 15
	img := tt.Image()
	b := img.Bounds()
	down := make([]int, b.Dx()/step+1)
	for y := b.Min.Y; y < b.Max.Y; y += step {
		run := 0
		for i := range down {
			c := img.RGBAAt(min(b.Min.X+i*step, b.Max.X-1), y)
			if near := func(a, b uint8) bool { return max(a, b)-min(a, b) < 8 }; near(c.R, coverRed.R) && near(c.G, coverRed.G) && near(c.B, coverRed.B) {
				run++
			} else {
				run = 0
			}
			// down counts the rows in a line whose run reaches here.
			if run >= across {
				if down[i]++; down[i] >= across {
					return true
				}
			} else {
				down[i] = 0
			}
		}
	}
	return false
}

// playedTrack is a track that plays and the settings that give it a picture in
// place of its cover.
type playedTrack struct {
	what  string
	track media.Track
	// found is the music video the app found of the song track, whose cover
	// the user chose when hidden.
	found  *media.Track
	hidden bool
	// shows is whether the picture shows, with Show the video of music
	// videos and Show the music video of songs on or off.
	shows func(videos, songs bool) bool
}

// TestCoverOrPicture plays each kind of track with each choice of the two
// settings that show a picture in place of the cover, on the now playing
// page, in the full-screen player and on a phone's sheet: the three show the
// same, the picture or the cover, and never neither. A song's own button tells what a press does, and a second press takes
// the first back. Its switch to its video shows the video's picture, and back
// on Song the cover, whatever the settings say (#1856).
func TestCoverOrPicture(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	song, video := songAndVideo()
	plain := testTracks[0]
	for i, tr := range []*media.Track{&song, &video, &plain} {
		tr.Artwork = []media.Image{{URL: fmt.Sprintf("https://covers.test/%d.jpg", i), Width: 600, Height: 600}}
	}
	never := func(_, _ bool) bool { return false }
	for _, place := range []string{"the page", "the full-screen player", "a phone's sheet"} {
		for _, tr := range []playedTrack{
			{what: "a song with no video", track: plain, shows: never},
			{what: "a song with a video", track: song, found: &video, shows: func(_, songs bool) bool { return songs }},
			{what: "a song whose cover was chosen", track: song, found: &video, hidden: true, shows: never},
			{what: "a music video", track: video, shows: func(videos, _ bool) bool { return videos }},
		} {
			onPhone = place == "a phone's sheet"
			s := pairShell(t, map[string]*media.Track{song.ID: &video})
			s.art.src = redCovers{}
			s.video.view = (*mygo.WebView)(nil)
			s.video.families = []string{"vp9"}
			s.video.link = newVideoLink(newFakePage().call, func() time.Duration { return 0 }, func(videoStatus) {})
			t.Cleanup(s.video.link.close)
			switch {
			case tr.found != nil:
				s.loads[songVideoKey(tr.track.ID)] = &loaded[app.SongVideo]{done: true, value: app.SongVideo{Video: *tr.found, Speed: 1, Hidden: tr.hidden}}
			case !tr.track.Video:
				s.loads[songVideoKey(tr.track.ID)] = &loaded[app.SongVideo]{done: true, err: app.ErrNoOther}
			}
			s.loads["related-"+tr.track.ID] = &loaded[[]media.Shelf]{done: true}
			s.p.PlayTracks([]media.Track{tr.track}, 0)
			s.settle(t, func(st player.State) bool { return st.Playing && st.Source != nil })
			w, h := 1600, 1000
			if onPhone {
				w, h = 390, 844
			}
			tt := testerOf(t, s, w, h)
			drain(s)
			// Found before the place shows, which may ask for it at once.
			pw, ph := s.videoPixels(video, videoAsk{full: place == "the full-screen player"})
			s.loads[videoKey(video.ID, 0, pw, ph)] = &loaded[app.VideoSource]{done: true,
				value: app.VideoSource{Src: "stream://localhost/video/x?itag=243", MimeType: `video/webm; codecs="vp9"`, Width: 640, Height: 360}}
			switch place {
			case "the page":
				show(s, tt, "/now-playing")
			case "the full-screen player":
				s.openFullPlayer()
			default:
				show(s, tt, "/")
				s.openNowSheet()
			}
			for _, set := range []struct{ videos, songs bool }{{false, false}, {true, false}, {true, true}, {false, true}} {
				where := fmt.Sprintf("%s, %s, the settings %+v", place, tr.what, set)
				l, _ := s.loads[songVideoKey(tr.track.ID)].(*loaded[app.SongVideo])
				if l != nil {
					l.value.Hidden = tr.hidden
					l.changed()
				}
				s.setPref(func(st *settings.Settings) { st.MusicVideos, st.SongVideos = set.videos, set.songs })
				drain(s)
				settle(tt)
				picture := func() bool { _, ok := tt.Find("Music video: " + tr.track.Title); return ok }
				want := tr.shows(set.videos, set.songs)
				shows := func(when string, want bool) {
					t.Helper()
					drain(s)
					settle(tt)
					if picture() != want {
						t.Errorf("%s: %s, the picture shows: %v", where, when, !want)
					}
					if !want && !comes(s, tt, func() bool { return coverShows(tt) }) {
						t.Fatalf("%s: %s, neither the picture nor the cover shows", where, when)
					}
				}
				shows("at first", want)
				if tr.found == nil {
					continue
				}
				// Only the setting for songs gives them the button.
				for i, showing := range []bool{want, !want} {
					says, other := locales.VideoShowVideo(), locales.VideoShowCover()
					if showing {
						says, other = other, says
					}
					if _, ok := tt.AccessNamed(says); ok != set.songs {
						t.Errorf("%s: after %d presses, a button says %q: %v", where, i, says, ok)
					}
					if _, ok := tt.AccessNamed(other); ok {
						t.Errorf("%s: after %d presses, a button says %q", where, i, other)
					}
					if !set.songs {
						break
					}
					click(t, s, tt, says)
					shows(fmt.Sprintf("after %q", says), !showing)
				}
				click(t, s, tt, "video")
				playsTrack(t, s, video.ID)
				switchOn(t, s, tt, "video")
				shows("on Video", true)
				click(t, s, tt, "song")
				playsTrack(t, s, song.ID)
				switchOn(t, s, tt, "song")
				shows("back on Song", false)
			}
		}
	}
}
