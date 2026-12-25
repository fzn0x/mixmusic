package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// shows fails unless the element labelled label shows whole in a window
// h tall, as a row of tall: Find tells the part of it the window shows.
func shows(t *testing.T, tt *ui.Tester, h int, label string, tall float32) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok || r.H < tall-0.5 || r.Y < 0 || r.Y+r.H > float32(h)+0.5 {
		t.Errorf("%q doesn't show whole in a window %d tall: %v (found %v)", label, h, r, ok)
	}
}

// TestPaletteInShortWindow fits the palette's list to a window too short
// for it, whose last command its end shows.
func TestPaletteInShortWindow(t *testing.T) {
	const w, h = 924, 425
	s := newTestShell(t)
	tt := testerOf(t, s, w, h)
	s.paletteOpen.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	cmds := s.commands()
	first, last := cmds[0].title, cmds[len(cmds)-1].title
	r, ok := tt.Find(first)
	if !ok || r.H == 0 {
		t.Fatalf("the palette doesn't show its first command: %q", tt.Texts())
	}
	tt.Scroll(pt(r.X+r.W/2, r.Y+r.H/2), 0, 1e4)
	tt.Frame()
	shows(t, tt, h, last, 36)
}

// TestPaletteFollowsArrows brings the row the arrows choose into view.
func TestPaletteFollowsArrows(t *testing.T) {
	const w, h = 924, 425
	s := newTestShell(t)
	tt := testerOf(t, s, w, h)
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("theme")
	tt.Frame()
	var themes []string
	for _, cmd := range s.commands() {
		if cmd.group == "themes" {
			themes = append(themes, cmd.title)
		}
	}
	if len(themes) < 8 {
		t.Fatalf("only %d themes to choose", len(themes))
	}
	// The search for what was typed comes first, then the themes.
	for _, title := range themes {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
		shows(t, tt, h, title, 36)
	}
	for range themes {
		tt.Key(0, ui.KeyUp)
		tt.Frame()
	}
	shows(t, tt, h, "Search for “theme”", 36)
	// The row chosen doesn't keep the list from scrolling away from it.
	r, _ := tt.Find("Search for “theme”")
	tt.Scroll(pt(r.X+r.W/2, r.Y+r.H/2), 0, 1e4)
	tt.Frame()
	tt.Frame()
	shows(t, tt, h, themes[len(themes)-1], 36)
}

// TestOfferFirstFocus opens the update offer with the focus on later, not
// on skip this version, which a Space pressed for the music, or typed in
// the search box the offer takes the focus from, would press.
func TestOfferFirstFocus(t *testing.T) {
	offer := &app.Release{Version: "9.9.9", Newer: true, Page: "https://example.invalid/notes",
		Download: "https://example.invalid/m.deb", File: "mixmusic-9.9.9-linux-amd64.deb"}
	s := newTestShell(t)
	tt := tester(t, s)
	s.setOffer(offer)
	tt.Frame()
	// Focused holds for an element holding the focus too, as the dialog's
	// panel would: skip this version has it then.
	if !tt.Focused("later") || tt.Focused("skip this version") {
		t.Error("the offer opens with the focus elsewhere than on later")
	}

	s = newTestShell(t)
	tt = tester(t, s)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Type("lua")
	tt.Frame()
	s.setOffer(offer)
	tt.Frame()
	if !tt.Focused("later") || tt.Focused("skip this version") {
		t.Error("the offer, opening over the search box, leaves the focus elsewhere than on later")
	}
}

// longNotes are the notes of a release longer than a short window shows.
const longNotes = "Added\n- Dislike songs, and skip the ones you dislike.\n- Podcasts on YouTube Music, with their episodes.\n" +
	"- A sleep timer that fades the music out.\nFixed\n- The saved queue resumes on the right track past 500 tracks.\n" +
	"- Shuffle no longer repeats a track before the rest have played.\n- A stream that stalls retries from where it stopped.\n" +
	"- The mini player keeps its place on a second display.\n- Lyrics follow a seek at once."

// testOffer is a release whose notes take more room than a short window
// has.
var testOffer = app.Release{Version: "9.9.9", Newer: true, Page: "https://example.invalid/notes",
	Download: "https://example.invalid/m.deb", File: "mixmusic-9.9.9-linux-amd64.deb", Notes: longNotes}

// bodyTop is how far down the window the notes of testOffer start, the
// first of what its body shows: less once the body scrolled.
func bodyTop(t *testing.T, tt *ui.Tester) float32 {
	t.Helper()
	r, ok := tt.Find(longNotes)
	if !ok {
		t.Fatalf("the offer shows no notes: %q", tt.Texts())
	}
	return r.Y
}

// atTextSize sets the text size of the shell's settings.
func atTextSize(t *testing.T, s *shell, scale float64) {
	t.Helper()
	st := s.set // with what the test chose before
	st.FontScale = scale
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
}

// textStarting returns the first text the window shows that starts with
// prefix.
func textStarting(tt *ui.Tester, prefix string) string {
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, prefix) {
			return text
		}
	}
	return ""
}

// dialogCase is a dialog to open: its title, its buttons, the one to
// press, or "" for Enter, and what pressing it does, and how the last
// text of its body starts, if it can take more room than a short window
// has.
type dialogCase struct {
	name    string
	open    func(t *testing.T, s *shell, tt *ui.Tester)
	title   string
	buttons []string
	press   string
	done    func(s *shell, tt *ui.Tester) bool
	last    string
}

// testMix makes a mix, and shows its page.
func testMix(t *testing.T, s *shell, tt *ui.Tester) string {
	t.Helper()
	p, err := s.svc.Collection.CreatePlaylist("late night drive", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	show(s, tt, playlistPath(p.ID))
	until(t, s, tt, "the mix's page", func() bool { _, ok := tt.Find("More"); return ok })
	return p.ID
}

// enableMessage is what enabling a plugin that asks for everything says,
// as long as a question gets.
const enableMessage = "Plugins can control the player, change your library and reach the internet, whatever they ask for. " +
	"Enable plugins from authors you trust. It asks for: network, notifications, storage, playback."

// dialogCases are the dialogs of the window of s.
func dialogCases(s *shell) []dialogCase {
	u := s.svc.System.Updates()
	act := downloadLabel(u.Kind)
	if u.Enabled {
		act = "install 9.9.9"
	}
	named, ran := "", false
	return []dialogCase{
		{name: "update offer", title: "mixmusic 9.9.9 is out", buttons: []string{"skip this version", "what's new", "later", act},
			open: func(t *testing.T, s *shell, tt *ui.Tester) {
				offer := testOffer
				s.setOffer(&offer)
			},
			press: "later", done: func(s *shell, _ *ui.Tester) bool { return s.offer == nil }, last: "You have "},
		{name: "new mix", title: "new mix", buttons: []string{"cancel", "create"},
			open: func(t *testing.T, s *shell, tt *ui.Tester) {
				s.promptName("New mix", "Name", "late night drive", "create", func(name string) { named = name })
			},
			press: "create", done: func(*shell, *ui.Tester) bool { return named == "late night drive" }},
		{name: "rename mix", title: "rename mix", buttons: []string{"cancel", "rename"},
			open: func(t *testing.T, s *shell, tt *ui.Tester) {
				s.renameOf().Set(mixSubject{testMix(t, s, tt), "early morning drive"})
			},
			press: "rename", done: func(s *shell, _ *ui.Tester) bool {
				mixes := s.svc.Collection.Playlists()
				return len(mixes) == 1 && mixes[0].Title == "early morning drive"
			}},
		{name: "question", title: "enable An Ambient Visualiser For Late Night Listening", buttons: []string{"cancel", "enable"},
			open: func(t *testing.T, s *shell, tt *ui.Tester) {
				s.ask("enable An Ambient Visualiser For Late Night Listening", enableMessage, "enable", func() { ran = true })
			},
			press: "enable", done: func(*shell, *ui.Tester) bool { return ran }, last: "Plugins can"},
		{name: "delete mix", title: "delete mix", buttons: []string{"cancel", "delete"},
			open: func(t *testing.T, s *shell, tt *ui.Tester) {
				s.deleteMixOf().Set(mixSubject{testMix(t, s, tt), "late night drive"})
			},
			press: "delete", done: func(s *shell, _ *ui.Tester) bool { return len(s.svc.Collection.Playlists()) == 0 }, last: "Delete late"},
		{name: "clear history", title: "clear history", buttons: []string{"cancel", "clear"},
			open: func(t *testing.T, s *shell, tt *ui.Tester) {
				if err := s.svc.Collection.RecordPlay(testTracks[0]); err != nil {
					t.Fatal(err)
				}
				show(s, tt, "/library/history")
				s.clearHistoryAsks().Set(true)
			},
			press: "clear", done: func(s *shell, _ *ui.Tester) bool { return len(s.svc.Collection.History(10)) == 0 }, last: "Forget"},
		{name: "reset settings", title: "reset settings", buttons: []string{"cancel"},
			open: func(t *testing.T, s *shell, tt *ui.Tester) {
				st := s.svc.Preferences.Get()
				st.Autoplay = false
				if _, err := s.svc.Preferences.Set(st); err != nil {
					t.Fatal(err)
				}
				s.refresh()
				show(s, tt, "/settings/desktop")
				s.resetting.Set(true)
			},
			// The page's button is reset too: Enter presses the dialog's,
			// which has the focus.
			done: func(s *shell, _ *ui.Tester) bool { return s.svc.Preferences.Get().Autoplay }, last: "Put back"},
		{name: "install plugin", title: "install An Ambient Visualiser For Late Night Listening", buttons: []string{"cancel", "install"},
			open: func(t *testing.T, s *shell, tt *ui.Tester) {
				s.loads["registry"] = &loaded[addons.Registry]{done: true}
				show(s, tt, "/marketplace/plugins")
				s.pluginToInstall = addons.Entry{ID: "ambient", Name: "An Ambient Visualiser For Late Night Listening",
					Permissions: []string{"network", "notifications", "storage", "playback"}}
				s.installAsk().Set("ambient")
			},
			// The install starts, and soon fails without the network.
			press: "install", done: func(s *shell, tt *ui.Tester) bool {
				return s.installAsk().Peek() == "" && (s.installingAddon == "ambient" || tt.HasText("fetching the registry"))
			}, last: "Plugins can"},
	}
}

// TestDialogsInShortWindows keeps the title and the buttons of each
// dialog in a window shorter than the dialog, and scrolls its body to its
// end: in the least room the window leaves on Windows, in that of a small
// screen at a large scale, and in less still, with text at its usual size
// and at its largest.
func TestDialogsInShortWindows(t *testing.T) {
	for _, size := range [][2]int{{924, 561}, {911, 425}, {640, 360}} {
		for _, scale := range []float64{1, 1.3, settings.MaxFontScale} {
			for i := range dialogCases(newTestShell(t)) {
				w, h := size[0], size[1]
				s := newTestShell(t)
				atTextSize(t, s, scale)
				d := dialogCases(s)[i]
				t.Run(fmt.Sprintf("%s at %dx%d, text %v", d.name, w, h, scale), func(t *testing.T) {
					tt := testerOf(t, s, w, h)
					d.open(t, s, tt)
					tt.Frame()
					tt.Advance(time.Second)
					if !tt.HasText(d.title) {
						t.Fatalf("the dialog doesn't show: %q", tt.Texts())
					}
					top := float32(h)
					for _, b := range d.buttons {
						shows(t, tt, h, b, 40)
						r, _ := tt.Find(b)
						top = min(top, r.Y)
					}
					if body, ok := tt.Find("more of " + d.title); ok {
						tt.Scroll(pt(body.X+body.W/2, body.Y+body.H/2), 0, 1e4)
						tt.Frame()
					} else if h <= 360 && (d.name == "update offer" || d.name == "question" && scale > 1) {
						// Where the text wraps can differ by system and from
						// one run to the next: with text at its usual size,
						// the question is only about 40 DIPs too tall for
						// this window here, and fit it in one of two runs on
						// Linux. These are too tall in any: the offer by its
						// eight lines of notes, and the question with text
						// at its largest, by a third of the room.
						t.Error("the body doesn't scroll in a window too short for it")
					}
					if r, ok := tt.Find(textStarting(tt, d.last)); d.last != "" && (!ok || r.H < 10 || r.Y+r.H > top+0.5) {
						t.Errorf("the body's end doesn't show over the buttons: %v (found %v), buttons from %v", r, ok, top)
					}
					if d.press == "" {
						tt.Key(0, ui.KeyEnter)
						drain(s)
						tt.Frame()
					} else {
						click(t, s, tt, d.press)
					}
					if !d.done(s, tt) {
						t.Errorf("pressing %q didn't do what it says", d.press)
					}
				})
			}
		}
	}
}

// TestDialogBodyKeys scrolls the body of a dialog too tall for the window
// from the keyboard: Tab reaches it, and its keys scroll it, not the
// volume.
func TestDialogBodyKeys(t *testing.T) {
	s := newTestShell(t)
	atTextSize(t, s, 1.3)
	s.p.PlayTracks(testTracks, 0)
	s.p.SetVolume(0.5)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Volume == 0.5 })
	tt := testerOf(t, s, 911, 425)
	offer := testOffer
	s.setOffer(&offer)
	tt.Frame()
	tt.Advance(time.Second)
	body := "more of mixmusic 9.9.9 is out"
	for range 8 {
		if tt.Focused(body) {
			break
		}
		tt.Key(0, ui.KeyTab)
		tt.Frame()
	}
	if !tt.Focused(body) {
		t.Fatal("Tab doesn't reach the body")
	}
	top := bodyTop(t, tt)
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Advance(time.Second)
	if bodyTop(t, tt) == top {
		t.Error("Down didn't scroll the body")
	}
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	tt.Advance(time.Second)
	end := bodyTop(t, tt)
	if r, ok := tt.Find(body); ok {
		tt.Scroll(pt(r.X+r.W/2, r.Y+r.H/2), 0, 1e4)
		tt.Advance(time.Second)
	}
	if got := bodyTop(t, tt); got < end-0.5 {
		t.Errorf("End scrolled the body's top to %v, not to its end, %v", end, got)
	}
	drain(s)
	if v := s.p.State().Volume; v != 0.5 {
		t.Errorf("the keys changed the volume to %v", v)
	}
	for range 8 {
		if tt.Focused("later") {
			break
		}
		tt.Key(0, ui.KeyTab)
		tt.Frame()
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if s.offer != nil {
		t.Error("Enter on later left the offer")
	}
}

// TestDialogsInTallWindows keeps the body of a dialog the window shows
// whole out of the keys' way: Tab never stops there.
func TestDialogsInTallWindows(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	offer := testOffer
	s.setOffer(&offer)
	tt.Frame()
	tt.Advance(time.Second)
	for range 6 {
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		for _, a := range tt.AccessAll() {
			if a.Focused && a.Role == ui.RoleScroll {
				t.Fatal("the body of an offer the window shows whole takes the focus")
			}
		}
	}
	s.setOffer(nil)
	s.promptName("New mix", "Name", "", "create", func(string) {})
	tt.Frame()
	if !tt.Focused("Name") || tt.Focused("cancel") {
		t.Error("the name asked for doesn't have the focus as the dialog opens")
	}
}

// TestDialogsHoldTheFocusThemselves opens the dialogs in which nothing asks
// for the focus, on a computer and on a phone: the dialog itself has it, by
// its title, where Enter and Space do nothing and no keyboard comes up, and
// Tab goes on to what is inside.
func TestDialogsHoldTheFocusThemselves(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := libraryShell(t)
		ids := makeMixes(t, s, "Night drive")
		tt := testerOf(t, s, testPhones[0][0], testPhones[0][1])
		show(s, tt, "/library/mixes")
		holds := func(title string) {
			t.Helper()
			drain(s)
			tt.Frame()
			before := tt.Texts()
			for _, key := range []ui.Key{ui.KeyEnter, ui.KeySpace} {
				tt.Key(0, key)
				drain(s)
			}
			a, ok := tt.AccessByRole(ui.RoleDialog, title)
			if !ok || !a.Focused || tt.TextInputState().Active || !slices.Equal(tt.Texts(), before) {
				t.Errorf("on a phone %v, %q shows %v, has the focus %v, asks for the keyboard %v; it showed %q and shows %q",
					phone, title, ok, a.Focused, tt.TextInputState().Active, before, tt.Texts())
			}
			tt.Key(0, ui.KeyTab)
			if a, _ := tt.AccessByRole(ui.RoleDialog, title); a.Focused {
				t.Errorf("on a phone %v, Tab stays on %q", phone, title)
			}
		}
		s.openManageTags()
		holds(locales.LibraryTagsManage())
		id := makeTag(t, s, "Evenings", "indigo", mixMark(ids, "Night drive"))
		v := &s.order.tags
		v.edit = id
		s.touch()
		holds(locales.LibraryTagsEditTitle())
		v.choosing = id
		s.touch()
		holds(locales.LibraryTagsChooseTitle("Evenings"))
		s.manageDone(s.svc.Collection.Tags())
		drain(s)
		s.chooseToSave(testTracks[:2])
		holds(locales.SaveQueueChooseTitle())
	}
}

// TestDialogsScrollByKeysAsTheyOpen opens Choose playlists… with more
// playlists than a short window shows: the keys scroll its list at once, with
// no Tab first, and nothing else has the focus.
func TestDialogsScrollByKeysAsTheyOpen(t *testing.T) {
	s := libraryShell(t)
	var names []string
	for i := range 40 {
		names = append(names, fmt.Sprintf("Mix %02d", i))
	}
	makeMixes(t, s, names...)
	tt := testerOf(t, s, 1280, 700)
	show(s, tt, "/library/mixes")
	s.chooseToSave(testTracks[:2])
	drain(s)
	settle(tt)
	at := func() float32 {
		t.Helper()
		r, ok := tt.Find(locales.LibraryPlaylistsSearchLabel())
		if !ok {
			t.Fatalf("the dialog shows no search box: %q", tt.Texts())
		}
		return r.Y
	}
	before := at()
	for _, key := range []ui.Key{ui.KeyDown, ui.KeyPageDown} {
		tt.Key(0, key)
		settle(tt)
		if now := at(); now >= before {
			t.Errorf("the key %v scrolls nothing: the box is at %v, and was at %v", key, now, before)
		} else {
			before = now
		}
	}
	if tt.TextInputState().Active {
		t.Error("the dialog opens with the focus in its search box")
	}
}

// TestDialogMadeAgainKeepsTypingOut names two tags in a row in Manage tags,
// which makes the dialog again after the first: what is typed after it never
// goes to the first tag's row, which a space would press, and rename.
func TestDialogMadeAgainKeepsTypingOut(t *testing.T) {
	s := libraryShell(t)
	tt := testerOf(t, s, 1280, 800)
	show(s, tt, "/library/mixes")
	s.openManageTags()
	drain(s)
	tt.Frame()
	if err := tt.Focus(locales.LibraryTagsNewLabel()); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Evenings", "late night"} {
		for _, r := range name {
			if r == ' ' {
				tt.Key(0, ui.KeySpace)
			}
			tt.Type(string(r))
		}
		tt.Key(0, ui.KeyEnter)
		drain(s)
		tt.Frame()
	}
	if got := tagNames(s); len(got) == 0 || !strings.HasPrefix(got[0], "Evenings:") || s.order.tags.edit != "" {
		t.Errorf("the tags are %q, and the dialog shows the tag %q", got, s.order.tags.edit)
	}
}

// TestDialogOpensAtTop opens a dialog again at the top of its body.
func TestDialogOpensAtTop(t *testing.T) {
	s := newTestShell(t)
	atTextSize(t, s, 1.3)
	tt := testerOf(t, s, 911, 425)
	offer := testOffer
	s.setOffer(&offer)
	tt.Frame()
	tt.Advance(time.Second)
	body, ok := tt.Find("more of mixmusic 9.9.9 is out")
	if !ok {
		t.Fatal("the offer's body doesn't scroll")
	}
	top := bodyTop(t, tt)
	tt.Scroll(pt(body.X+body.W/2, body.Y+body.H/2), 0, 1e4)
	tt.Frame()
	if bodyTop(t, tt) == top {
		t.Fatal("the body didn't scroll")
	}
	click(t, s, tt, "later")
	s.setOffer(&offer)
	tt.Frame()
	tt.Advance(time.Second)
	if y := bodyTop(t, tt); y != top {
		t.Errorf("the offer opened again with its body at %v, not %v", y, top)
	}
}

// TestQuestionKeeps keeps a question asked before an action as MyGo's
// alert kept it: ok has the focus as it opens, a click outside it does
// nothing, and Escape turns it down. A dialog that asks no question
// closes with a click outside.
func TestQuestionKeeps(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	ran, canceled := false, false
	s.ask("enable Hello", enableMessage, "enable", func() { ran = true })
	s.asking.Peek().cancel = func() { canceled = true }
	tt.Frame()
	if !tt.Focused("enable") || tt.Focused("cancel") {
		t.Error("the question opens with the focus elsewhere than on its ok")
	}
	tt.ClickAt(pt(5, 5))
	drain(s)
	tt.Frame()
	if s.asking.Peek() == nil || canceled {
		t.Fatal("a click outside the question turned it down")
	}
	tt.Key(0, ui.KeyEscape)
	drain(s)
	tt.Frame()
	if s.asking.Peek() != nil || !canceled || ran {
		t.Errorf("Escape left the question: asking %v, canceled %v, ran %v", s.asking.Peek() != nil, canceled, ran)
	}

	s.promptName("New mix", "Name", "", "create", func(string) {})
	tt.Frame()
	tt.ClickAt(pt(5, 5))
	tt.Frame()
	if s.naming.Peek() != nil {
		t.Error("a click outside the name asked for left it")
	}
	s.paletteOpen.Set(true)
	tt.Frame()
	tt.ClickAt(pt(5, 5))
	tt.Frame()
	if s.paletteOpen.Peek() {
		t.Error("a click outside the palette left it")
	}
}

// TestDialogFieldsFitPhones keeps the fields of the dialogs within them on
// a phone, whose window has no room for their whole width: the panel cut
// them at its edge (#1587).
func TestDialogFieldsFitPhones(t *testing.T) {
	for _, w := range []int{360, 390, 1280} {
		s := newTestShell(t)
		tt := testerOf(t, s, w, 844)
		s.promptName("New mix", "Name", "", "create", func(string) {})
		tt.Frame()
		tt.Advance(time.Second)
		field, ok := tt.Find("Name")
		panel, ok2 := tt.AccessByRole(ui.RoleDialog, "new mix")
		if !ok || !ok2 {
			t.Fatalf("%d wide: no dialog with its field: %q", w, tt.Texts())
		}
		left, right := field.X-panel.Bounds.X, panel.Bounds.X+panel.Bounds.W-field.X-field.W
		if abs32(left-right) > 1 || left < 28 || w == 1280 && field.W != 360 {
			t.Errorf("%d wide: the field is at %+v, of the dialog at %+v", w, field, panel.Bounds)
		}
	}
}

// TestDialogLongTitle scrolls a title that would leave the body too little
// room with the body, in a short window, and keeps it over the body in a
// window with room for both.
func TestDialogLongTitle(t *testing.T) {
	const title = "New playlist on YouTube Music for the late night listening sessions"
	field := func(w, h int) (*shell, *ui.Tester, ui.Rect) {
		s := newTestShell(t)
		atTextSize(t, s, 1.3)
		tt := testerOf(t, s, w, h)
		s.promptName(title, "Name", "late night drive", "create", func(string) {})
		tt.Frame()
		tt.Advance(time.Second)
		r, _ := tt.Find("Name")
		return s, tt, r
	}
	_, _, whole := field(1280, 820)
	if whole.H < 30 {
		t.Fatalf("the name's field doesn't show in a tall window: %v", whole)
	}
	_, tt, _ := field(640, 360)
	body, ok := tt.Find("more of " + strings.ToLower(title))
	if !ok {
		t.Fatal("the body doesn't scroll in a short window")
	}
	tt.Scroll(pt(body.X+body.W/2, body.Y+body.H/2), 0, 1e4)
	tt.Frame()
	if r, _ := tt.Find("Name"); r.H < whole.H-0.5 {
		t.Errorf("the name's field doesn't show whole at the body's end: %v, of %v", r, whole)
	}
}

// TestDialogAboveKeyboard keeps a dialog's actions above the soft keyboard
// a phone raises for the dialog's text field: the dialog lays out in what
// the system's bars and the keyboard leave of the window.
func TestDialogAboveKeyboard(t *testing.T) {
	const w, h, keyboardH = 360, 640, 300
	s := newTestShell(t)
	tt := testerOf(t, s, w, h)
	tt.SetInsets(24, 0, keyboardH, 0)
	s.promptName("New mix", "Name", "late night drive", "create", func(string) {})
	tt.Frame()
	tt.Frame()
	for _, label := range []string{"cancel", "create"} {
		r, ok := tt.Find(label)
		if !ok || r.H == 0 || r.Y < 24 || r.Y+r.H > float32(h-keyboardH)+0.5 {
			t.Errorf("%q at %v (found %v), not above the keyboard's %d DIPs of a %d tall window", label, r, ok, keyboardH, h)
		}
	}
}
