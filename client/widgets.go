package main

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// The shared controls are made once and keep their look by style states:
// a hover's look is style.Hover's (hover, which no finger shows), a
// press's style.Pressed's, a disabled one's style.Disabled's. What changes
// while they show, as the play button's icon and whether it is disabled,
// they take as functions, which their bindings follow: the …Live forms.

// always and never are the constant answers of what a control's Live form
// asks, for one that doesn't change.
func always() bool { return true }
func never() bool  { return false }

// is returns a function giving s, for what a control's Live form asks.
func is(s string) func() string { return func() string { return s } }

// hover is the look of what the pointer is over, but on a phone or a
// tablet, whose pointer is a finger, over what it scrolls too: the rows
// under a finger scrolling a list lit up, one after another, and showed
// their buttons (#1040). MyGo's phones don't tell that their pointer can't
// hover (Preferences.NoHover), which a computer's touch screen does.
func (s *shell) hover(attrs ...style.Attr) style.Attr {
	return s.hoverWhile(always, attrs...)
}

// unhovered is e, a control of MyGo's, without the hover it comes with on a
// phone or a tablet, for hover's reason: MyGo keeps a finger that scrolls
// where it went down, and lit up what came by there (#1234).
func unhovered(e ui.Element) ui.Element {
	if onPhone {
		e.Style(style.Hover())
	}
	return e
}

// pointedAt runs fn with true as the pointer comes on e and false as it
// leaves, for a tip; on a phone or a tablet, as a finger holds e and lifts,
// or goes on to scroll.
func pointedAt(e ui.Element, fn func(on bool)) {
	if onPhone {
		e.OnPress(fn)
		return
	}
	e.OnHover(fn)
}

// hoverWhile is hover while on says so, as for the entry chosen: a hover in
// a style.When panics, as hover is one itself.
func (s *shell) hoverWhile(on func() bool, attrs ...style.Attr) style.Attr {
	if onPhone {
		return style.Attr{}
	}
	c := ui.Current()
	return style.When(func() bool { return on() && !c.Preferences().NoHover }, style.Hover(attrs...))
}

// asksAsMenuOpens runs ask as the menu button b is pressed, or opened with a
// key, for a menu that opens on what was found and finds again beside it. An
// OnClick of its own would take the place of the menu's, which a finger's
// tap opens it with, and a mouse's press clicks nothing.
func asksAsMenuOpens(b ui.Element, ask func()) {
	b.OnPress(func(down bool) {
		if down {
			ask()
		}
	})
	b.OnKey(func(k ui.KeyEvent) bool {
		switch k.Key {
		case ui.KeyEnter, ui.KeySpace, ui.KeyDown, ui.KeyUp:
			if k.Mods == 0 {
				ask()
			}
		}
		return false
	})
}

// rowHover tells hov while the pointer is over e, what the user scrolls, for
// the buttons it shows then, where hover would light it up.
func (s *shell) rowHover(e ui.Element, hov *ui.Signal[bool]) {
	if onPhone {
		return
	}
	c := ui.Current()
	e.OnHover(func(in bool) { hov.Set(in && !c.Preferences().NoHover) })
}

// lifted is the look of an item of a list while dragging says it is dragged
// to its place: a ground of its own, as a lifted card, so that the copy of
// it that follows the pointer hides the items it passes over, whose titles
// would show through its own (#1255). The item doesn't dim in its place.
// One that MyGo drags takes liftCopy too.
func (s *shell) lifted(dragging func() bool) style.Attr {
	return style.When(dragging, s.liftedGround())
}

// liftCopy gives the copy of item that follows the pointer the ground of
// lifted, over what the item shows under the pointer: until the pointer leaves
// the item's place, both are hovered, and the hover's tint hides nothing.
func (s *shell) liftCopy(item ui.Element) {
	item.DragLook(s.liftedGround())
}

func (s *shell) liftedGround() style.Attr {
	k := &s.lk
	return style.Of(style.Background(col(over(nrgba(k.surface), nrgba(k.bg)))), style.Radius(k.radiusSm))
}

// pressLook squeezes a pressed control to scale on the theme's spring, and
// lets it go back. Themes whose motion is standard press at once, at
// still, where still isn't 0: a button squeezes then, an icon doesn't.
func (s *shell) pressLook(scale, still float32) style.Attr {
	k := &s.lk
	if !k.moves() {
		if still == 0 {
			return style.Attr{}
		}
		return style.Pressed(style.Scale(still))
	}
	return style.Of(style.Pressed(style.Scale(scale)), ui.Animate(&ui.Transition{Pose: true, Animation: k.spring(true)}))
}

// dimmed is how a round button shows disabled, less than MyGo's other disabled
// controls do: they show at half their opacity.
const dimmed = 0.225

// dim shows a control at a of its opacity while it is disabled, or, in the high
// contrast form, as strong as MyGo's own.
func (k *look) dim(a float32) style.Attr {
	if k.strong {
		a = k.theme.DisabledOpacity
	}
	return style.Disabled(style.Opacity(a))
}

// iconButton is a 32px button of an icon, in muted ink, which turns to ink
// over a tint on hover, and to the accent when on, over a dot. One that a
// click turns on and off is a toggle too (asToggle).
func (s *shell) iconButton(key, name, label string, on bool, size float32) ui.Element {
	return s.iconButtonLive(key, is(name), is(label), constant(on), size)
}

// iconButtonLive is iconButton whose icon, label and state change.
func (s *shell) iconButtonLive(key string, name, label func() string, on func() bool, size float32) ui.Element {
	return s.untippedIconButtonLive(key, name, label, on, size).Tooltip(label)
}

// untippedIconButton is an iconButton without its tip, for a button whose
// hover shows something else above it, as the mini player's volume does.
func (s *shell) untippedIconButton(key, name, label string, on bool, size float32) ui.Element {
	return s.untippedIconButtonLive(key, is(name), is(label), constant(on), size)
}

func (s *shell) untippedIconButtonLive(key string, name, label func() string, on func() bool, size float32) ui.Element {
	k := &s.lk
	b := s.buttonBase().Style(style.Width(32), style.Height(32), style.Radius(k.round(32)), style.Cursor(style.CursorPointer),
		style.TextColor(k.muted), s.hover(style.Background(k.hover), style.TextColor(k.text)), style.Pressed(style.Background(k.press)),
		style.When(on, style.TextColor(k.accent)), s.hoverWhile(on, style.TextColor(k.accent)), s.pressLook(0.9, 0)).Label(label)
	if key != "" {
		b = b.Key(key)
	}
	b.Children(func() {
		ui.Icon(func() *ui.SVG { return lineIcon(name()) }).Style(style.FontSize(size))
		s.onDot(on)
	})
	return b
}

// onDot is the dot at the foot of a button while on, for those who can't
// tell its colour from the ones beside it (#1597).
func (s *shell) onDot(on func() bool) {
	ui.Show(on, func() {
		ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(1), style.Justify(style.Center)).PassThrough(true).Children(func() {
			ui.Box().Style(style.Width(4), style.Height(4), style.Radius(2), style.Background(s.lk.accent))
		})
	})
}

// asToggle has screen readers read b, whose click turns something on and off,
// as on or off. Its name stays the same both ways: "Remove from liked songs,
// on" would tell nothing. A button that opens a menu, or that does something
// once, is no toggle.
func (s *shell) asToggle(b ui.Element, on func() bool, click func()) ui.Element {
	return s.enterClicks(b.Role(ui.RoleToggleButton).Checked(on), click)
}

// enterClicks has b, a toggle or a radio button, run click at a click and at
// Enter. MyGo gives their Enter to the window's shortcuts first, where it
// gives a button's to the button: a command the user gave Enter would run in
// place of what Tab reached (pointerKeys).
func (s *shell) enterClicks(b ui.Element, click func()) ui.Element {
	return b.OnClick(click).OnKey(func(ev ui.KeyEvent) bool {
		if ev.Key != ui.KeyEnter || ev.Mods != 0 || !b.FocusVisible() ||
			!slices.ContainsFunc(s.plainKeys, func(k plainKey) bool { return k.key == ui.KeyEnter }) {
			return false
		}
		if !ev.Repeat {
			click()
		}
		return true
	})
}

// constant is a function answering v, for what a control's Live form asks.
func constant(v bool) func() bool {
	if v {
		return always
	}
	return never
}

// roundButton is a transport button: a 38px circle with a 2px outline, or,
// as the main button, a 48px solid ink circle that turns to the accent on
// hover. With tonal controls, the main one is the accent's, and the
// others an icon on a tint while hovered.
func (s *shell) roundButton(key, name, label string, main, disabled bool) ui.Element {
	return s.roundButtonLive(key, is(name), is(label), main, constant(disabled))
}

// roundButtonLive is roundButton whose icon, label and state change, as the
// play button's.
func (s *shell) roundButtonLive(key string, name, label func() string, main bool, disabled func() bool) ui.Element {
	if main {
		return s.roundLive(key, name, label, true, disabled, 48, 22)
	}
	return s.roundLive(key, name, label, false, disabled, 38, 18)
}

// round is a round button of size, with a glyph of the size given.
func (s *shell) round(key, name, label string, main, disabled bool, size, glyph float32) ui.Element {
	return s.roundLive(key, is(name), is(label), main, constant(disabled), size, glyph)
}

// roundLive is round whose icon, label and state change.
func (s *shell) roundLive(key string, name, label func() string, main bool, disabled func() bool, size, glyph float32) ui.Element {
	k := &s.lk
	var look style.Attr
	switch {
	case k.tonal:
		look = s.tonalRound(main)
	case main:
		look = style.Of(style.Background(k.text), style.TextColor(k.bg), s.hover(style.Background(k.accent), style.TextColor(k.accentText)),
			style.Disabled(style.Background(k.text), style.TextColor(k.bg)))
	default:
		look = style.Of(style.BorderWidth(2), style.BorderColor(k.outline), style.TextColor(k.text), s.hover(style.Background(k.hover)),
			style.Pressed(style.Background(k.text), style.BorderColor(k.text), style.TextColor(k.bg)))
	}
	b := s.buttonBase().Style(style.Width(size), style.Height(size), style.Radius(size/2), style.Cursor(style.CursorPointer), look, k.dim(dimmed)).
		Label(label).Tooltip(label).Disabled(disabled)
	if key != "" {
		b = b.Key(key)
	}
	switch {
	case k.motion == motionExpressive:
		// The shape follows what the button does: the play button, round
		// while paused, squares off while it plays, as Material's toggles
		// do once on, and squeezes as it is pressed.
		pressed := ui.NewSignal(false)
		b.OnPress(func(down bool) { pressed.Set(down) })
		b.Style(style.Radius(func() float32 {
			r := size / 2
			if main && name() == "pause" {
				r = 0.3 * size
			}
			if !disabled() && pressed.Get() {
				r *= 0.6
			}
			return r
		}), style.Pressed(style.Scale(0.92)), ui.Animate(&ui.Transition{Radius: true, Pose: true, Animation: k.spring(true)}))
	case k.moves():
		b.Style(s.pressLook(0.94, 0))
	default:
		b.Style(style.Pressed(style.Scale(0.97)))
	}
	b.Children(func() {
		ui.Icon(func() *ui.SVG { return icon(name()) }).Style(style.FontSize(glyph))
	})
	return b
}

// tonalRound is the look of a transport button of tonal controls: the
// main one the accent's, the others an icon on a tint while hovered.
func (s *shell) tonalRound(main bool) style.Attr {
	k := &s.lk
	if main {
		return style.Of(style.Background(k.accent), style.TextColor(k.accentText),
			s.hover(style.Background(style.Palette.AccentHover)), style.Pressed(style.Background(style.Palette.AccentPressed)),
			style.Disabled(style.Background(k.accent)))
	}
	return style.Of(style.TextColor(k.text), s.hover(style.Background(k.hover)), style.Pressed(style.Background(k.press)))
}

// pointerKeys leaves the keys without modifiers that run commands, as
// Space plays or pauses, to those commands while e has the focus and shows
// no ring for it, as after a click: MyGo gives a focused control Space and
// Enter before the window's shortcuts, and the control would act again. A
// focus that shows its ring keeps them, as one that Tab gave, for Space and
// Enter to press what Tab reached; so does one whose ring a press of Space
// or Enter showed. It does nothing while a shortcut is being recorded,
// which leaves plainKeys empty.
func (s *shell) pointerKeys(e ui.Element) ui.Element {
	s.keepsClear(e)
	return e.OnKey(func(ev ui.KeyEvent) bool { return s.pointerKey(e, ev) })
}

// pointerKey is what e, which has the focus, does with a key (pointerKeys).
func (s *shell) pointerKey(e ui.Element, ev ui.KeyEvent) bool {
	s.pointed = !e.FocusVisible()
	if e.Focused() {
		s.heads.on = e
	}
	if ev.Mods != 0 || !s.pointed {
		return false
	}
	for _, k := range s.plainKeys {
		if k.key == ev.Key {
			k.run()
			return true
		}
	}
	return false
}

// buttonBase, switchOf, checkboxOf, selectOf, linkOf and colorWellOf are
// MyGo's controls, whose focus after a click leaves Space to play or pause
// (pointerKeys). A switch and a check box tell VoiceOver their state too
// (tellsOn).
func (s *shell) buttonBase() ui.Element { return s.pointerKeys(ui.ButtonBase()) }
func (s *shell) switchOf(on *ui.Signal[bool], label string) ui.Element {
	// MyGo's draws the label it is given beside it, which the app's rows
	// show already: this one only names it.
	sw := tellsOn(s.pointerKeys(ui.Switch(on, "")).Label(label), on)
	if s.rowAbout != "" {
		sw.Description(s.rowAbout)
	}
	return wordRole(sw, ui.RoleSwitch)
}
func (s *shell) checkboxOf(on *ui.Signal[bool], label string) ui.Element {
	return tellsOn(s.pointerKeys(ui.Checkbox(on, label)), on)
}
func (s *shell) selectOf(chosen *ui.Signal[string], options []string) ui.Element {
	var el ui.Element
	if onPhone && !television() {
		el = unhovered(s.pointerKeys(s.phoneSelect(chosen, options)))
	} else {
		el = remoteLeaves(unhovered(s.pointerKeys(ui.Select(chosen, options))), false)
	}
	s.lk.outlined(el)
	return el
}
func (s *shell) linkOf(label, url string) ui.Element {
	l := unhovered(s.pointerKeys(ui.Link(label, url)))
	if onPhone {
		// The line that MyGo's shows under a pointer, as a finger presses it.
		l.Style(style.Pressed(style.Underline(true)))
	}
	return l
}
func (s *shell) colorWellOf(color *ui.Signal[style.Color]) ui.Element {
	return unhovered(s.pointerKeys(ui.ColorWell(color)))
}

// dialogButton is button for a dialog, where the window's shortcuts wait:
// Space and Enter press it after a click too, as they press the buttons of
// MyGo's own dialogs.
func (s *shell) dialogButton(key, label string, primary bool) ui.Element {
	return s.styledButton(ui.ButtonBase().Key(key), label, primary)
}

// button is a 40px button with a label: a filled accent block when
// primary, else a 2px outline that inverts to solid ink when pressed, or,
// with tonal controls, a tonal fill.
func (s *shell) button(key, label string, primary bool) ui.Element {
	b := s.buttonBase()
	if key != "" {
		b = b.Key(key)
	}
	return s.styledButton(b, label, primary)
}

// styledButton gives b, a button's base, the look of button.
func (s *shell) styledButton(b ui.Element, label string, primary bool) ui.Element {
	k := &s.lk
	var look style.Attr
	switch {
	case k.tonal && !primary:
		look = style.Of(style.Background(k.tonalFill), style.TextColor(k.tonalInk),
			s.hover(style.Background(k.tonalFill.Mix(k.tonalInk, 0.1))), style.Pressed(style.Background(k.tonalFill.Mix(k.tonalInk, 0.18))))
	case primary:
		look = style.Of(style.Background(k.accent), style.TextColor(k.accentText), s.hover(style.Background(style.Palette.AccentHover)))
	default:
		look = style.Of(style.BorderWidth(2), style.BorderColor(k.outline), style.TextColor(k.text), s.hover(style.Background(k.hover)),
			style.Pressed(style.Background(k.text), style.BorderColor(k.text), style.TextColor(k.bg)))
	}
	h := k.tall(40, k.bodySize())
	b.Style(style.Height(h), style.PaddingX(24), style.Radius(k.round(h)), style.Cursor(style.CursorPointer), style.AlignSelf(style.Start),
		look, s.pressLook(0.94, 0.97)).Label(label)
	// The label keeps its width: the button's, made of it, may round a
	// fraction of a pixel short of it, and cut its last letter.
	// As a large text leaves the pane little room, one longer than it goes on
	// over lines.
	b.Style(style.When(s.crowded, style.Height(style.Auto), style.MinHeight(h), style.MaxWidth(style.Percent(100)), style.Shrink(1), style.PaddingY(4)))
	b.Children(func() {
		ui.Text(k.sentence(label)).Style(style.FontSize(k.bodySize()), style.SingleLine(func() bool { return !s.crowded() }), style.NoShrink(func() bool { return !s.crowded() }), k.labelAttr(),
			style.When(s.crowded, style.MinWidth(0), style.TextAlign(style.Center)))
	})
	if k.tonal && !primary {
		k.rimmed(b)
	}
	return b
}

// pageHeader names the page in one giant light lowercase word, which
// shrinks to fit the pane on one line, and wraps under 45% of its size,
// never cut. Pivots under it switch the page's sections; selected is the
// current one's index. Themes of other headings name it as written, at
// their sizes, over chips (plainHeader).
func (s *shell) pageHeader(title string, pivots []string, selected *ui.Signal[int]) {
	s.pageHeaderCounts(title, pivots, nil, selected)
}

// pageHeaderCounts is a page's header whose pivots count what they show:
// counts[i], or nothing where it's below 0.
func (s *shell) pageHeaderCounts(title string, pivots []string, counts []int, selected *ui.Signal[int]) {
	s.pageHeaderWith(title, pivots, counts, selected, nil)
}

// systemBarNames tells whether the system's bar over the page names it,
// as on a phone, whose pages are the system's stack of screens under its
// bar with their titles (SystemStack). Tests set it: a Tester has no
// system's bar.
var systemBarNames = func(s *shell) bool { return s.router.InSystemStack() }

// pageHeaderWith is pageHeaderCounts with end at the end of its pivots,
// if set, as the Library's Edit tabs. Under the system's bar, which names
// the page, it shows only the pivots: a heading of its own would say the
// title again just under the bar (#1032).
func (s *shell) pageHeaderWith(title string, pivots []string, counts []int, selected *ui.Signal[int], end func()) {
	s.pageHeaderOf(title, pivots, counts, selected, end, chipsWrap)
}

// chipRow is how a page's chips take the room they have.
type chipRow int

const (
	// chipsWrap goes on over lines.
	chipsWrap chipRow = iota
	// chipsFill does too, and the chips share out the room of each line,
	// as wide as what the page shows under them.
	chipsFill
	// chipsLine keeps to one line, which a finger scrolls across where
	// the screen is too narrow for them all (chipsWith).
	chipsLine
)

// pageHeaderOf is pageHeaderWith whose chips take their room as row says.
func (s *shell) pageHeaderOf(title string, pivots []string, counts []int, selected *ui.Signal[int], end func(), row chipRow) {
	s.setHeadTitle(title)
	k := &s.lk
	if systemBarNames(s) {
		if len(pivots) == 0 || selected == nil {
			return
		}
		title = ""
	}
	if k.headings != headingsLight {
		s.plainHeader(title, pivots, counts, selected, end, row)
		return
	}
	word := k.words(title)
	// Terminal's titles are prompts.
	prompt := ""
	if k.fx.prompt {
		prompt = "> "
	}
	// The size of the word, and how much of it fits the pane, follow the
	// window's width.
	// Selawik Light at the page word's tracking is about 0.47em a letter.
	letter := float32(0.47)
	if k.large() {
		letter = 0.57 // no word of a large text ends short
	}
	size := func() float32 {
		pane := s.paneWidth() - 2*k.gutter
		return min(max(56, 0.14*(pane+2*k.gutter)), 144) * k.heads()
	}
	fitOf := func() float32 {
		pane := s.paneWidth() - 2*k.gutter
		sz := size()
		natural := letter * sz * float32(utf8.RuneCountInString(prompt+word))
		fit := float32(1)
		if natural > pane && natural > 0 {
			fit = pane / natural
		}
		return max(fit, 0.45)
	}
	wrap := func() bool {
		pane := s.paneWidth() - 2*k.gutter
		natural := letter * size() * float32(utf8.RuneCountInString(prompt+word))
		return natural > 0 && pane/natural < 0.45
	}
	// letters set the title, or, for its glow, its blur's ink.
	letters := func(glow bool) ui.Element {
		// The space after the prompt takes no room at the end of its text:
		// the gap stands for it.
		row := ui.Row().Style(style.Align(style.Start), style.Gap(func() float32 { return 0.5 * size() * fitOf() }))
		row.Children(func() {
			text := func(str string, ink style.Color) ui.Element {
				if glow {
					ink = withAlpha(k.accent, 0.45)
				}
				return ui.Text(str).Style(style.FontSize(func() float32 { return size() * fitOf() }), style.FontWeight(300), style.Font(k.display),
					style.LetterSpacing(func() float32 { return -0.045 * size() * fitOf() }), style.LineHeight(0.86), style.TextColor(ink), style.Italic(k.fx.italic))
			}
			if prompt != "" {
				text(strings.TrimSpace(prompt), k.accent).Style(style.SingleLine(true), style.NoShrink(true))
			}
			title := text(word, k.text)
			if !glow {
				heading(title, s.titleLevel())
			}
			title.Style(style.MinWidth(0), style.LineHeight(func() float32 {
				if wrap() {
					return 0.95
				}
				return 0.86
			}), style.SingleLine(func() bool { return !wrap() }))
		})
		return row
	}
	ui.Column().Style(style.Padding(8, 0, 32), style.Gap(12)).Children(func() {
		switch {
		case title == "":
		case k.fx.glow > 0:
			// The phosphor's glow: text-shadow 0 0 glow, whose blur is
			// twice its Gaussian's sigma.
			ui.Box().Children(func() {
				letters(true).AccessHidden(true).Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Left(0), style.Blur(k.fx.glow/2)).PassThrough(true)
				letters(false)
			})
		default:
			letters(false)
		}
		if len(pivots) > 0 && selected != nil {
			long := 0
			for _, p := range pivots {
				long = max(long, utf8.RuneCountInString(p))
			}
			pivot := func() float32 {
				if !k.large() {
					return k.pivotSize()
				}
				return min(k.pivotSize(), (s.paneWidth()-2*k.gutter)/(letter*float32(long)))
			}
			s.tabRow(style.Gap(0.66*k.pivotSize()), true, end, func() {
				for i, p := range pivots {
					p := k.words(p)
					on := func() bool { return selected.Get() == i }
					b := s.buttonBase().Key("pivot-"+p).Label(p).Style(style.Cursor(style.CursorPointer), style.TextColor(k.faint(0.38, 3)),
						s.hover(style.TextColor(k.faint(0.7, 4.5))), style.When(on, style.TextColor(k.text)), s.hoverWhile(on, style.TextColor(k.text)))
					asTab(b, on).OnClick(func() { selected.Set(i) })
					// The count is small, and needs more ink than its title,
					// until the pointer gives both the same.
					hovered := ui.NewSignal(false)
					s.rowHover(b, hovered)
					faint := func() bool { return !on() && !hovered.Get() }
					b.Children(func() {
						ui.Text(p).Style(style.FontSize(pivot), style.FontWeight(300), style.Font(k.display), style.LetterSpacing(func() float32 { return -0.02 * pivot() }), style.SingleLine(true))
						if i < len(counts) && counts[i] >= 0 {
							ui.Text(count(counts[i])).Style(style.FontSize(k.captionSize()), style.FontFeatures("tnum"), style.AlignSelf(style.Start), style.Margin(6, 0, 0), style.MarginStart(3),
								style.When(faint, style.TextColor(k.faint(0.38, 4.5))))
						}
					})
				}
			})
		}
	})
}

// plainHeader names the page as written, at the sizes of the theme's
// headings: Material's display sizes, or larger and heavier for bold
// ones, as the pane widens. It shrinks to fit the pane on one line, down
// to 60% of its size, and wraps under that. Chips under it switch the
// page's sections.
func (s *shell) plainHeader(title string, pivots []string, counts []int, selected *ui.Signal[int], end func(), row chipRow) {
	k := &s.lk
	letter, leading := float32(0.5), float32(1.12)
	if k.headings == headingsBold {
		letter, leading = 0.52, 1.0
	}
	if k.large() {
		letter *= 1.2 // no word of a large text ends short
	}
	size := func() float32 {
		window := s.paneWidth()
		sz := min(max(36, 0.045*window), 57)
		if k.headings == headingsBold {
			sz = min(max(40, 0.06*window), 76)
		}
		return sz * k.heads()
	}
	ratio := func() float32 {
		pane := s.paneWidth() - 2*k.gutter
		natural := letter * size() * float32(utf8.RuneCountInString(title))
		if natural > pane && natural > 0 {
			return pane / natural
		}
		return 1
	}
	fitOf := func() float32 { return max(ratio(), 0.6) }
	ui.Column().Style(style.Padding(16, 0, 28), style.Gap(20)).Children(func() {
		if title != "" {
			heading(ui.Text(title).Style(style.FontSize(func() float32 { return size() * fitOf() }), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display),
				style.LetterSpacing(func() float32 { return k.tracking(-0.02, size()*fitOf()) }), style.LineHeight(leading), style.TextColor(k.text), style.MinWidth(0),
				style.SingleLine(func() bool { return ratio() >= 0.6 })), s.titleLevel())
		}
		if len(pivots) > 0 && selected != nil {
			s.chipsWith(pivots, counts, selected, end, row)
		}
	})
}

// chips switch a page's sections: filled pills, or boxes, the chosen one
// in the fill of what is chosen; counts[i] counts what one shows, unless
// it's below 0.
func (s *shell) chips(pivots []string, counts []int, selected *ui.Signal[int]) {
	s.chipsWith(pivots, counts, selected, nil, chipsWrap)
}

// chipsWith is chips with end after them, if set, which take their room as
// row says.
func (s *shell) chipsWith(pivots []string, counts []int, selected *ui.Signal[int], end func(), row chipRow) {
	if row != chipsLine {
		s.chipsRow(pivots, counts, end, selected, func(i int) { selected.Set(i) }, row)
		return
	}
	// Kept apart from the page, which is made again as one is chosen. The
	// new line first shows where the one before was, then goes on to the
	// chip chosen: asked to scroll before it shows, it started over.
	at := s.pagePath + " chips"
	line := s.shelfAt(at)
	if s.chipChosen == at {
		ui.AfterFrame(func() {
			// Until a frame shows it, the line may be made again.
			if s.chipChosen == at {
				s.chipChosen = ""
				// The first shows the line's start and the last its end,
				// with those between them on the way, whole.
				line.ScrollTo(line.MaxX()*float32(selected.Peek())/float32(max(len(pivots)-1, 1)), 0, ui.Smooth)
			}
		})
	}
	// The line reaches the screen's edges, past the page's own, where a
	// chip cut in two tells there are more, and leaves room over and under
	// the chips for the ring of the one with the focus.
	ring, edge := s.lk.theme.FocusRingOffset+s.lk.theme.FocusRingWidth, s.lk.gutter
	chips := ui.ScrollView().Key("chip-line").Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.NoShrink(true), style.Height(s.lk.tall(32, s.lk.smallSize())+2*ring),
		style.Margin(-ring, -edge), style.Padding(ring, edge)).TrackScroll(line)
	s.readsAcross(chips)
	chips.Children(func() {
		s.chipsRow(pivots, counts, end, selected, func(i int) {
			s.chipChosen = at
			selected.Set(i)
		}, row)
	})
}

// chipsRow is the row of chipsWith's chips, which run choose with the
// place of the one the user chooses.
func (s *shell) chipsRow(pivots []string, counts []int, end func(), selected *ui.Signal[int], choose func(i int), row chipRow) {
	k := &s.lk
	s.tabRow(style.Of(style.Gap(8), style.Align(style.Center)), row != chipsLine, end, func() {
		for i, p := range pivots {
			on := func() bool { return selected.Get() == i }
			b := s.buttonBase().Key("pivot-"+p).Style(k.oneLine(32), style.Padding(0, 16, 0, 16), style.Gap(6), style.Cursor(style.CursorPointer),
				style.Background(k.surface2), style.TextColor(k.text), s.hover(style.Background(k.surface2.Mix(k.text, 0.08))), style.Pressed(style.Background(k.surface3)),
				s.hoverWhile(on, style.Background(k.selected)), style.When(on, style.Background(k.selected), style.TextColor(k.selectedText), style.Pressed(style.Background(k.selected))),
				s.pressLook(0.95, 0)).Label(p)
			k.outlined(b)
			if row == chipsFill {
				// From its own width, as what grows starts from none: it
				// goes to the next line before its name is cut.
				b.Style(style.Grow(1), style.Basis(style.Auto), style.Justify(style.Center))
			}
			asTab(b, on).OnClick(func() { choose(i) })
			b.Children(func() {
				ui.Text(k.sentence(p)).Style(style.FontSize(k.smallSize()), style.SingleLine(true), k.labelAttr())
				if i < len(counts) && counts[i] >= 0 {
					ui.Text(count(counts[i])).Style(style.FontSize(k.captionSize()), style.Opacity(k.quiet(0.8)), style.FontFeatures("tnum"))
				}
			})
		}
	})
}

// sectionTitle titles a section over its content, on a 1px accent rule.
func (s *shell) sectionTitle(title string) { s.sectionHead(title, nil) }

// sectionHead is a section's title, with links to what relates to it at
// its end: on a rule in the light headings, as written and heavier,
// without one, in the others.
func (s *shell) sectionHead(title string, links func()) ui.Element {
	return s.sectionHeadAt(title, s.sectionLevel(), links)
}

// sectionHeadAt is sectionHead read as a heading of level.
func (s *shell) sectionHeadAt(title string, level int, links func()) (t ui.Element) {
	k := &s.lk
	if k.headings != headingsLight {
		size := 22 * k.heads()
		if k.headings == headingsBold {
			size = 24 * k.heads()
		}
		ui.Row().Style(style.Margin(0, 0, 12), style.Gap(16), style.When(s.crowded, style.Wrap(true), style.GapY(4))).Children(func() {
			t = heading(ui.Text(title).Style(style.FontSize(size), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.LetterSpacing(k.tracking(-0.02, size)), style.TextColor(k.text), style.SingleLine(func() bool { return !s.crowded() }), style.Grow(1), style.MinWidth(0), style.When(s.crowded, style.Basis(style.Auto))), level)
			if links != nil {
				ui.Row().Style(style.Gap(16), k.flowing()).Children(links)
			}
		})
		return t
	}
	ui.Row().Style(style.Margin(0, 0, 16), style.Padding(0, 0, 8), style.Gap(16), style.Align(style.End), style.BorderColor(k.rule), style.BorderWidth(0, 0, k.line, 0), style.When(s.crowded, style.Wrap(true), style.GapY(4))).Children(func() {
		t = heading(ui.Text(k.words(title)).Style(style.FontSize(k.titleSize()), style.FontWeight(300), style.Font(k.display), style.LetterSpacing(-0.02*k.titleSize()), style.TextColor(k.text), style.SingleLine(func() bool { return !s.crowded() }), style.Grow(1), style.MinWidth(0), style.When(s.crowded, style.Basis(style.Auto))), level)
		if links != nil {
			ui.Row().Style(style.Gap(16), k.flowing(), style.Padding(0, 0, 4)).Children(links)
		}
	})
	return t
}

// link is a small text in the accent that runs run when clicked.
func (s *shell) link(key, label string, run func()) ui.Element {
	l := s.linkOf(s.lk.sentence(label), "").Style(style.FontSize(s.lk.smallSize())).OnClick(run)
	if key != "" {
		l = l.Key(key)
	}
	return l
}

// alertFill is the fill of the panels that tell of a problem: a little of
// their colour, on the ground, or over it in the Glass layout.
func (k *look) alertFill() style.Color {
	if k.strong {
		return k.bg
	}
	if k.glass {
		return k.danger.Alpha(0.14)
	}
	return k.danger.Alpha(0.12).Over(k.bg)
}

// alertLine is the colour of their border.
func (k *look) alertLine() style.Color {
	if k.strong {
		return k.danger
	}
	return k.danger.Alpha(0.45)
}

// alert tells of a problem in a coral panel, with what to do about it. Screen
// readers read it in its turn, as many stand for days, and a page would talk
// over the user each time it opens: alertMet is for one just met.
func (s *shell) alert(title, message string, actions func()) ui.Element {
	return s.alertPanel(title, message, actions, false)
}

// alertMet is alert for what the user just asked for, as a sign-in, that failed:
// screen readers read its title and message as it appears, and not its buttons.
func (s *shell) alertMet(title, message string, actions func()) ui.Element {
	return s.alertPanel(title, message, actions, true)
}

// alertPanel is the panel of alert, or of alertMet while met.
func (s *shell) alertPanel(title, message string, actions func(), met bool) ui.Element {
	k := &s.lk
	return ui.Column().Style(style.Padding(16), style.Gap(12), style.Background(k.alertFill()), style.BorderWidth(k.line), style.BorderColor(k.alertLine()), style.Radius(k.radiusSm)).Children(func() {
		words := ui.Column().Style(style.Gap(12))
		if met {
			errorAlert(words)
		}
		words.Children(func() {
			ui.Text(title).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
			if message != "" {
				ui.Text(message).Style(style.FontSize(k.bodySize()), style.MaxWidth(720))
			}
		})
		if actions != nil {
			ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(actions)
		}
	})
}

// sourceMarkSize is the size of the mark of where a track comes from.
const sourceMarkSize = 15

// sourceMark tells where a track comes from: the icon of Spotify or of YouTube
// Music (serviceicons.go), a ring and its hole for the music on this computer,
// two rings for MixMusic's own mixes.
func (s *shell) sourceMark(source media.Source, on bool) ui.Element {
	const size = sourceMarkSize
	k := &s.lk
	ink, name := k.muted, ""
	switch source {
	case media.SourceSpotify:
		ink, name = k.spotify, "spotify"
	case media.SourceYouTube:
		ink, name = k.youtube, "youtubeMusic"
	}
	switch {
	case on && k.tonal:
		ink = k.selectedSub
	case on:
		ink = k.accentText
	}
	if name != "" {
		return ui.Icon(serviceIcons[name]).Style(style.FontSize(size), style.TextColor(ink), style.NoShrink(true)).Label(sourceName(source))
	}
	return ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true)).Label(sourceName(source)).Draw(func(p *ui.Painter, r ui.Rect) {
		if source == media.SourceFile {
			// A disc of a record, with its hole, for the music on the
			// computer.
			var d ui.Path
			d.Circle(r.X+7.5, r.Y+7.5, 5.5)
			p.StrokePath(&d, 1.5, ink)
			p.Fill(ui.Rect{X: r.X + 6.4, Y: r.Y + 6.4, W: 2.2, H: 2.2}, ink, 1.1)
			return
		}
		var a, b ui.Path
		a.Circle(r.X+5.4, r.Y+7.5, 4.2)
		b.Circle(r.X+9.6, r.Y+7.5, 4.2)
		p.StrokePath(&a, 1.5, ink)
		p.StrokePath(&b, 1.5, ink)
	})
}

// cover is artwork at size, or a raised grey frame until it comes; round
// for artists. Only what shows in the window loads, as the web
// interface's lazy images do.
func (s *shell) cover(key string, images []media.Image, size float32, round bool) ui.Element {
	return s.coverAt(key, images, size, round, false)
}

// coverLarge is cover for a cover shown on its own, as the now playing
// page shows one: at the largest still its host keeps of it.
func (s *shell) coverLarge(key string, images []media.Image, size float32, round bool) ui.Element {
	return s.coverAt(key, images, size, round, true)
}

func (s *shell) coverAt(key string, images []media.Image, size float32, round, large bool) ui.Element {
	k := &s.lk
	r := k.radiusSm
	if round {
		r = size / 2
	}
	frame := ui.Box().Style(style.Width(size), style.Height(size), style.Radius(r), style.NoShrink(true), style.Overflow(style.Clip))
	if key != "" {
		frame = frame.Key(key)
	}
	bitmap := func() *ui.Bitmap {
		url, px := s.artAt(images, size), s.artPixels(size)
		if large {
			return s.art.getLarge(url, px)
		}
		return s.art.get(url, px)
	}
	bitmap = whileInView(frame, s.inSightNow(), func() *ui.Bitmap { return s.art.held(s.artAt(images, size), s.artPixels(size), large) }, bitmap)
	frame.Style(style.Background(func() style.Color {
		if bitmap() == nil {
			return k.surface3
		}
		return style.Transparent
	}))
	frame.Children(func() {
		ui.Image(func() ui.ImageSource {
			if b := bitmap(); b != nil {
				return b
			}
			return nil
		}).Fit(ui.Cover).Style(style.Width(size), style.Height(size), style.Radius(r))
	})
	return frame
}

// artPixels is how many pixels artwork of size DIPs takes at the window's
// pixels: 0 before its first frame tells them (notePixels), when no
// artwork loads yet, for one that loaded at a guessed size would load
// again at the real one (#764). Read in a binding, it follows them.
func (s *shell) artPixels(size float32) int { return int(size * s.scale.Get()) }

// artAt is the address of the image of images to show size DIPs across,
// at the window's pixels: none before its first frame.
func (s *shell) artAt(images []media.Image, size float32) string {
	if s.scale.Get() <= 0 {
		return ""
	}
	return artworkURL(images, s.artPixels(size))
}

// notePixels keeps the device pixels of a DIP the window paints at, for
// the sizes of its artwork, which load again at the new size as the window
// moves to a display of another scale, and what the cache keeps of it, by
// the window's size.
func (s *shell) notePixels(p *ui.Painter, r ui.Rect) {
	sc := p.Scale()
	s.art.budget = budgetFor(r.W*sc, r.H*sc)
	if sc != s.pixelScale {
		s.pixelScale = sc
		s.update(func() { s.scale.Set(sc) })
	}
}

// zoomOf is the zoom the window shows, 1 before its first frame.
func (s *shell) zoomOf() float32 {
	if s.zoom <= 0 {
		return 1
	}
	return float32(s.zoom)
}

// loading shows that a page waits for what it shows, a status to screen
// readers.
func (s *shell) loading() {
	ui.Row().Role(ui.RoleStatus).Style(style.Padding(24, 0, 24, 0)).Children(func() { ui.Spinner().Label(locales.WidgetsLoading()) })
}

// problem tells why a page can't show what it should, in coral, with a way
// to try again, and the proxy's settings when it failed at the proxy.
func (s *shell) problem(err error, retry func()) {
	k := &s.lk
	ui.Column().Style(style.Padding(16), style.Gap(12), style.Background(k.alertFill()), style.BorderWidth(k.line), style.BorderColor(k.alertLine()), style.Radius(k.radiusSm), style.AlignSelf(style.Stretch)).Children(func() {
		s.alertText(errorText(err)).Style(style.FontSize(k.bodySize()), style.TextColor(k.text))
		if retry != nil {
			s.button("retry", locales.WidgetsTryAgain(), false).OnClick(retry)
		}
		// One that failed at the proxy offers its settings (#660).
		if proxyError(err) {
			s.button("proxy-settings", locales.ShellToastProxySettings(), false).OnClick(s.openProxySettings)
		}
	})
}

// emptyLine is a muted line that tells a list has nothing.
func (s *shell) emptyLine(text string) {
	s.foundNone(text)
	ui.Text(text).Style(style.FontSize(s.lk.bodySize()), style.TextColor(s.lk.muted), style.Padding(8, 0, 8, 0))
}

// paneWidth is the width of the main pane: the window's, but the rail's
// and the side panel's, which the phone's layout and two panes have none
// of. Read in a binding, it follows them.
func (s *shell) paneWidth() float32 {
	w := ui.Current().Size().Get().Width
	w -= s.railTakes()
	if s.sidePanelShown() {
		w -= s.panelWidth()
		w -= s.lk.margin
	}
	return max(w, 200)
}

// stacked puts what stands side by side in a row one under another, gap apart,
// while the text leaves it too little room (crowded).
func (s *shell) stacked(gap float32) style.Attr {
	return style.When(s.crowded, style.Direction(style.Vertical), style.Align(style.Stretch), style.Gap(gap))
}

// crowded tells whether larger text leaves the main pane the room for words
// of a phone's or less, so that what stands side by side goes one under
// another as on a phone. Read in a binding, it follows the pane's width.
func (s *shell) crowded() bool { return s.crowdedIn(400) }

// crowdedIn is crowded for words that need a pane w wide at their usual size.
func (s *shell) crowdedIn(w float32) bool {
	return s.lk.scale > 1 && s.paneWidth() < w*s.lk.scale
}

// panelWidth is the side panel's width: see paneWidths.
func (s *shell) panelWidth() float32 { return s.paneWidths().panel }

// choice is an option of choices: its title, what it does, and whether
// it can't be chosen.
type choice struct {
	title, description string
	disabled           bool
}

// choices chooses one of a few ways, each with its title and what it does:
// a radio button each, the chosen one filled with the accent; -1 chooses
// none. changed, if set, runs as the user changes the choice. The search
// of the settings finds the choices by their label, and their options'
// titles and descriptions.
func (s *shell) choices(key, label string, selected *ui.Signal[int], options []choice, changed func()) {
	if s.find.sifting() {
		var text strings.Builder
		for _, o := range options {
			text.WriteString(o.title + " " + o.description + " ")
		}
		if !s.findable(label, text.String()) {
			return
		}
	}
	s.show(func() { s.choicesOf(key, label, selected, options, changed) })
}

// choicesOf builds choices.
func (s *shell) choicesOf(key, label string, selected *ui.Signal[int], options []choice, changed func()) {
	k := &s.lk
	s.asChoices(ui.Column().Key(key).Style(style.Gap(4), style.Padding(14, 0)), label, ui.Vertical).Children(func() {
		for i, o := range options {
			on := func() bool { return selected.Get() == i }
			b := s.buttonBase().Style(style.Gap(14), style.Padding(10, 12), style.Radius(k.radiusSm), style.Justify(style.Start), style.Align(style.Start), style.Cursor(style.CursorPointer),
				k.dim(0.25)).Label(o.title).Description(o.description).Disabled(o.disabled)
			if !o.disabled {
				b.Style(s.hover(style.Background(k.hover)))
			}
			s.asChoice(b, on, func() {
				if o.disabled || selected.Peek() == i {
					return
				}
				selected.Set(i)
				if changed != nil {
					changed()
				}
			})
			b.Children(func() {
				ui.Box().Style(style.Width(18), style.Height(18), style.NoShrink(true), style.Radius(9), style.BorderWidth(2), style.BorderColor(k.outline), style.Align(style.Center), style.Justify(style.Center), style.Margin(2, 0, 0)).Children(func() {
					ui.Box().Style(style.Width(10), style.Height(10), style.Radius(5), style.Background(k.accent), style.Opacity(func() float32 {
						if on() {
							return 1
						}
						return 0
					}))
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(o.title).Style(style.FontSize(k.bodySize()))
					ui.Text(o.description).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				})
			})
		}
	})
}

// segmented chooses one of a few options: segments in a 2px outline, the
// chosen one flooded with the accent; -1 chooses none. An option whose
// label is "" is left out, keeping the others' indices. changed, if set,
// runs as the user changes the choice.
func (s *shell) segmented(key, label string, selected *ui.Signal[int], changed func(), labels ...string) {
	s.segmentedOff(key, label, selected, changed, nil, "", labels...)
}

// segmentedOff is segmented, whose option i is greyed while off tells: a
// computer's can't be chosen then, by pointer, keys or a screen reader, and
// its tooltip, which screen readers read too, says why, offSays; a phone's, a
// tablet's or a TV's, which have no hover, is chosen all the same, for changed
// to say it (#1861).
func (s *shell) segmentedOff(key, label string, selected *ui.Signal[int], changed func(), off func(i int) bool, offSays string, labels ...string) {
	k := &s.lk
	size := ui.Current().Size()
	// As narrow as a phone, the segments take no more than the width they
	// have, and a label too long for its segment's share wraps, rather than
	// the track run past the screen's edge (#1117). On a phone a segment is
	// no narrower than its longest word, which its share broke in two, as
	// "Spoti" and "fy" (#1651): four or more, and fewer whose words don't
	// fit side by side, keep to one line, which a finger scrolls across. Large
	// text has a computer's segments go on over more lines, each as wide as its
	// label, as a mouse's wheel has no way across one.
	narrow := func() bool { return size.Get().Width < phoneWidth || s.crowded() }
	// MyGo's segmented control chooses with its own index, of the segments
	// it made: the options left out make it apart from selected's.
	var shown []int
	for i, l := range labels {
		if l != "" {
			shown = append(shown, i)
		}
	}
	at := ui.NewSignal(slicesIndex(shown, selected.Peek()))
	ui.Watch(selected.Get, func(v, _ int) { at.Set(slicesIndex(shown, v)) })
	line := s.segmentLine(s.pagePath+" "+key, len(shown))
	across := func() bool { return onPhone && line.across.Get() }
	flows := !onPhone && k.large()
	wraps := func() bool { return !flows && !across() && narrow() }
	seg := ui.SegmentedBase(at)
	remoteLeaves(wordRole(seg.Group, ui.RoleRadioGroup), false)
	// The track clips its segments, so that the chosen one's flood keeps
	// to its rounded corners.
	track := style.Of(style.BorderWidth(2), style.BorderColor(k.outline))
	if k.tonal {
		track = style.Background(k.surface2)
	}
	tall := k.tall(34, k.smallSize())
	seg.Group.Key(key).Style(style.Radius(k.round(tall)), style.Overflow(style.Clip), style.NoShrink(true), track,
		style.Height(func() style.Length {
			if flows || wraps() {
				return style.Auto
			}
			return style.Px(tall)
		}),
		style.When(func() bool { return across() || narrow() }, style.MaxWidth(style.Percent(100))), style.When(wraps, style.MinHeight(tall)),
		style.When(across, style.Overflow(style.ScrollX))).Label(label)
	if flows {
		seg.Group.Style(style.Wrap(true), style.MaxWidth(style.Percent(100)), style.MinHeight(tall))
	}
	parts := make([]ui.Element, len(shown))
	if onPhone {
		// Its bar is thin, to stay under the words.
		seg.Group.TrackScroll(line.scroll).ScrollbarStyle(ui.ScrollbarStyle{ThumbWidth: 2})
		line.follow(seg.Group, parts, at)
		s.readsAcross(seg.Group)
	}
	seg.Group.Children(func() {
		for n, i := range shown {
			l := k.words(labels[i])
			on := func() bool { return at.Get() == n }
			part := s.pointerKeys(seg.Segment()).Style(style.Padding(0, 14, 0, 14), style.Height(style.Fill), style.Cursor(style.CursorPointer),
				style.TextColor(k.text), s.hover(style.Background(k.hover)),
				style.When(on, style.Background(k.selected), style.TextColor(k.selectedText)), s.hoverWhile(on, style.Background(k.selected)),
				style.When(wraps, style.Shrink(1), style.PaddingY(4))).Label(l)
			// A computer's narrow window breaks a word too long for its
			// segment's share: a mouse's wheel has no way across a line.
			switch {
			case flows:
				part.Style(style.Grow(1), style.Basis(style.Auto), style.Height(tall))
			case onPhone:
				part.Style(style.When(wraps, style.PaddingX(8)))
			default:
				part.Style(style.When(wraps, style.MinWidth(0)))
			}
			if k.pill {
				part.Style(style.Radius(tall / 2))
			}
			if off != nil {
				dim := func() bool { return off(i) }
				why := func() string {
					if dim() {
						return offSays
					}
					return ""
				}
				// A tooltip is read out as the description too.
				part.Style(style.When(dim, style.TextColor(k.muted))).Tooltip(why)
				if !onPhone {
					// Greyed under the focus, or the keys' choice, it gives both to
					// the option chosen, before it takes no input; chosen itself, as
					// while its press looks, the focus goes to the first option
					// that isn't greyed, and the choice waits for its press.
					n, part := n, part
					ui.Watch(dim, func(d, was bool) {
						if !d || was {
							return
						}
						chosenAt := slicesIndex(shown, selected.Peek())
						to := chosenAt
						if to == n || to < 0 {
							to = -1
							for m, j := range shown {
								if m != n && !off(j) {
									to = m
									break
								}
							}
						}
						if to < 0 {
							return
						}
						if at.Peek() == n && chosenAt != n {
							at.Set(to)
						}
						if part.Focused() {
							parts[to].Focus()
						}
					})
					part.Disabled(dim)
				}
			}
			if k.strong {
				// The track would clip a ring around it, and the one chosen is as
				// dark or light as the ring's ink.
				part.FocusRingOffset(-k.theme.FocusRingWidth)
				ui.Effect(func() {
					ink := k.text
					if on() {
						ink = k.selectedText
					}
					part.FocusRingColor(ink)
				})
			}
			part.OnClick(func() {
				if selected.Peek() == i {
					return
				}
				selected.Set(i)
				if changed != nil {
					changed()
				}
			})
			parts[n] = part
			// A label stays whole, without an ellipsis: a single line of
			// some faces lays out a hair wider than the box measured for
			// it, as Quicksand cut "best" to "be…". As narrow as a phone,
			// one too long for its segment's share goes on over lines.
			part.Children(func() {
				text := ui.Text(k.sentence(l)).Style(style.FontSize(k.smallSize()),
					style.NoWrap(func() bool { return !wraps() }), style.When(wraps, style.TextAlign(style.Center)))
				if !onPhone {
					text.Style(style.When(wraps, style.MinWidth(0)))
				}
			})
		}
	})
}

// segmentLine is what a phone keeps of a control of segments as its page is
// made again: whether they show on one line that scrolls across, where that
// stands, and the segment it last came to show, -1 for none yet.
type segmentLine struct {
	across *ui.Signal[bool]
	scroll *ui.ScrollState
	shown  int
}

// segmentLine is the line of the control of n segments at, its page and
// key.
func (s *shell) segmentLine(at string, n int) *segmentLine {
	l := s.segmentLines[at]
	if l == nil {
		l = &segmentLine{across: ui.NewSignal(n > 3), scroll: ui.NewScrollState(), shown: -1}
		s.segmentLines[at] = l
	}
	return l
}

// follow puts the segments parts of group, as they are made, on one line
// once they are laid out wider than it, and scrolls the line to the one
// chosen, at's, as another is; else it stays where the user left it. It
// waits for a frame that shows them, as a page may be made again before,
// and goes by the layout: a page that slides in is elsewhere meanwhile.
func (l *segmentLine) follow(group ui.Element, parts []ui.Element, at *ui.Signal[int]) {
	due, rtl := true, lineWay() == ui.RightToLeft
	ui.Watch(at.Get, func(int, int) { due = true })
	ui.Watch(ui.Current().Size().Get, func(ui.Size, ui.Size) { due = true })
	ui.AfterFrame(func() {
		box := group.LayoutBounds()
		if !due || box.W == 0 {
			return
		}
		if !l.across.Peek() {
			var wide float32
			for _, p := range parts {
				wide += p.LayoutBounds().W
			}
			// A few DIPs over are the last one's padding.
			due = wide > box.W+6
			l.across.Set(due)
			return
		}
		due = false
		chosen := at.Peek()
		if chosen < 0 || chosen == l.shown {
			return
		}
		p := parts[chosen].LayoutBounds()
		by := min(p.X-box.X, 0) + max(p.X+p.W-box.X-box.W, 0)
		if rtl {
			by = -by
		}
		if by != 0 {
			l.scroll.ScrollTo(l.scroll.X()+by, 0)
		}
		l.shown = chosen
	})
}

// slicesIndex is where v is in xs, or -1.
func slicesIndex(xs []int, v int) int {
	for i, x := range xs {
		if x == v {
			return i
		}
	}
	return -1
}
