package main

import (
	"context"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/plugins"
	"github.com/fzn0x/mixmusic/locales"
)

// hosts are the plugin hosts of the apps, one each: plugins run as long as
// MixMusic does, whatever windows come and go.
var hosts struct {
	sync.Mutex
	m map[*app.App]*plugins.Host
}

// pluginHost is the host of a's plugins, which play through p.
func pluginHost(a *app.App, p *player.Player) *plugins.Host {
	hosts.Lock()
	defer hosts.Unlock()
	if hosts.m == nil {
		hosts.m = map[*app.App]*plugins.Host{}
	}
	h := hosts.m[a]
	if h == nil {
		h = plugins.New(a, p)
		hosts.m[a] = h
		// The plugins stop as MixMusic quits, so that their stop functions
		// run, before the player keeps the queue and the volume. Close
		// waits for them a few seconds at most.
		a.OnFlush(h.Close)
	}
	return h
}

// pluginUI is the main window, as the plugins show through it.
type pluginUI struct{ s *shell }

func (u pluginUI) Toast(message, tone string) {
	u.s.update(func() {
		n := notice(message)
		n.Error = tone == "error"
		u.s.tell(n)
	})
}

// AskPort has a dialog ask the user whether a plugin may connect to port
// of this computer, and waits for the answer: Escape, and the button that
// turns it down, refuse. The question goes away when ctx ends first.
func (u pluginUI) AskPort(ctx context.Context, plugin, name string, port int) (allowed, answered bool) {
	answer := make(chan bool, 1)
	reply := func(allowed bool) func() {
		return func() {
			select {
			case answer <- allowed:
			default:
			}
		}
	}
	q := &question{
		title:       locales.PluginPortTitle(name),
		message:     locales.PluginPortAsk(name, strconv.Itoa(port)),
		ok:          locales.PluginPortAllow(),
		cancelLabel: locales.PluginPortDeny(),
		run:         reply(true),
		cancel:      reply(false),
	}
	u.s.update(func() { u.s.askLater(q) })
	select {
	case allowed := <-answer:
		return allowed, true
	case <-ctx.Done():
		u.s.update(func() { u.s.withdraw(q) })
		return false, false
	}
}

func (u pluginUI) Navigate(path string) { u.s.update(func() { u.s.open(path) }) }

func (u pluginUI) Changed() {
	u.s.update(func() {
		if v := u.s.pluginVer; v != nil {
			v.Set(v.Peek() + 1)
		}
	})
}

// usePlugins has the main window show the plugins of its app, until it
// closes.
func (s *shell) usePlugins() {
	s.plugins = pluginHost(s.a, s.p)
	s.plugins.SetUI(pluginUI{s})
	s.restyle()
	s.syncPlugins()
	s.stop = append(s.stop, func() {
		s.plugins.SetUI(nil)
		for v := range s.mountedViews {
			v.Unmount()
		}
		clear(s.mountedViews)
		clear(s.viewUses)
	})
}

// syncPlugins runs the plugins the settings enable.
func (s *shell) syncPlugins() { s.plugins.Sync(s.set.EnabledPlugins, s.inv.Plugins) }

// svgOf is the icon of an SVG a plugin gave, or a puzzle piece.
func (s *shell) svgOf(svg string) *ui.SVG {
	if svg == "" {
		return icon("puzzle")
	}
	if cached, ok := s.svgs[svg]; ok {
		return cached
	}
	parsed, err := ui.ParseSVG([]byte(svg))
	if err != nil {
		parsed = icon("puzzle")
	}
	s.svgs[svg] = parsed
	return parsed
}

// pluginTheme is the look, as plugins draw in it.
func pluginTheme(k *look) plugins.Theme {
	t := plugins.Theme{Accent: hexColor(k.accent), AccentText: hexColor(k.accentText), Text: hexColor(k.text),
		Muted: hexColor(k.muted), Background: hexColor(k.bg), Surface: hexColor(k.surface.Over(k.bg)), TileText: hexColor(k.tileText), Dark: k.dark}
	for i := range t.Tiles {
		t.Tiles[i] = hexColor(k.tile(i))
	}
	return t
}

// pluginSignal is what counts the plugins' changes, made with the first
// view that follows them.
func (s *shell) pluginSignal() *ui.Signal[int] {
	if s.pluginVer == nil {
		s.pluginVer = ui.NewSignal(0)
	}
	return s.pluginVer
}

// followPlugins has what is being made, in a binding, made again once what
// told tells of the plugins changes, rather than at each frame that one's
// canvas draws.
func (s *shell) followPlugins(told func() string) {
	ver := s.pluginSignal()
	ui.NewMemo(func() string { ver.Get(); return told() }).Get()
}

// mountView mounts a view of a plugin, shown as key, while the page being
// made shows, and unmounts it as the last of what shows it goes: the
// router keeps a page made that another took the place of. It counts the
// times it came to show. The texts of its inputs go with it, unless it is
// made again at once.
func (s *shell) mountView(key string, v *plugins.View) *ui.Signal[int] {
	if s.viewUses == nil {
		s.viewUses = map[*plugins.View]int{}
	}
	c, pg, times, on := ui.Current(), s.cur, ui.NewSignal(0), false
	mount := func() {
		on = true
		if s.viewUses[v] == 0 && !s.mountedViews[v] {
			v.Mount()
			s.mountedViews[v] = true
		}
		s.viewUses[v]++
	}
	unmount := func() {
		on = false
		s.viewUses[v]--
		c.Post(func() {
			if s.viewUses[v] <= 0 && s.mountedViews[v] {
				delete(s.viewUses, v)
				v.Unmount()
				delete(s.mountedViews, v)
				s.dropDrafts(key, nil)
			}
		})
	}
	shown := func() bool { return pg == nil || s.showsPage(pg) }
	if ui.Untrack(shown) {
		mount()
	}
	ui.Watch(shown, func(show, _ bool) {
		switch {
		case show && !on:
			mount()
			times.Set(times.Peek() + 1)
		case !show && on:
			unmount()
		}
	})
	ui.OnCleanup(func() {
		if on {
			unmount()
		}
	})
	return times
}

// pluginPage is a page a plugin adds, at path.
func (s *shell) pluginPage(path string) {
	// The plugin may start after the page shows, and stop.
	ver, pg := s.pluginSignal(), s.cur
	view := ui.NewMemo(func() *plugins.View {
		ver.Get()
		if page := s.plugins.Page(path); page != nil {
			return page.View
		}
		return nil
	})
	ui.DynamicOn(view.Get, func(*plugins.View) {
		s.inPage(pg, func() {
			page := s.plugins.Page(path)
			if page == nil {
				s.lost(locales.PluginUILost())
				return
			}
			s.pageScroll(func() {
				s.pageHeader(page.Title, nil, nil)
				s.pluginView("plugin-page", page.View, s.sectionLevel())
			})
		})
	})
}

// pluginWidgets are the widgets plugins add to the now playing page, made
// again as the plugins that add them come and go.
func (s *shell) pluginWidgets() {
	ver, pg := s.pluginSignal(), s.cur
	widgets := ui.NewMemoFunc(func() []*plugins.Widget { ver.Get(); return s.plugins.Widgets() }, func(a, b []*plugins.Widget) bool {
		return slices.EqualFunc(a, b, func(x, y *plugins.Widget) bool {
			return x == y || x.ID == y.ID && x.Title == y.Title && x.View == y.View
		})
	})
	ui.Dynamic(func() {
		shown := widgets.Get()
		// In its page, which may have been built long before the plugin started.
		s.inPage(pg, func() {
			for _, w := range shown {
				ui.Column().Key("widget-" + w.ID).Children(func() {
					s.sectionTitle(w.Title)
					s.pluginView("widget-"+w.ID, w.View, s.sectionLevel()+1)
				})
			}
		})
	})
}

// pluginView shows a view of a plugin: the elements it set last, in the
// interface's own styles, which follow the theme. It is made again as the
// elements change. Its titles are headings of level.
func (s *shell) pluginView(key string, v *plugins.View, level int) {
	shows := s.mountView(key, v)
	ver := s.pluginSignal()
	nodes := ui.NewMemoFunc(func() []plugins.Node { ver.Get(); return v.Nodes() }, func(a, b []plugins.Node) bool { return reflect.DeepEqual(a, b) })
	ui.Column().Style(style.Gap(16), style.Align(style.Start)).Children(func() {
		ui.Dynamic(func() {
			shows.Get()
			was := s.pluginInputs
			s.pluginInputs = map[string]bool{}
			for i, n := range nodes.Get() {
				s.pluginNode(key+"-"+count(i), v, n, level)
			}
			// An input the plugin took away keeps no text for the next in
			// its place.
			s.dropDrafts(key, s.pluginInputs)
			s.pluginInputs = was
		})
	})
}

// dropDrafts forgets the texts of the inputs of the view shown as key, but
// for those kept.
func (s *shell) dropDrafts(key string, kept map[string]bool) {
	for k := range s.pluginDrafts {
		if strings.HasPrefix(k, key+"-") && !kept[k] {
			delete(s.pluginDrafts, k)
		}
	}
}

func (s *shell) pluginNode(key string, v *plugins.View, n plugins.Node, level int) {
	k := &s.lk
	children := func(nodes []plugins.Node) {
		for i, child := range nodes {
			s.pluginNode(key+"-"+count(i), v, child, level)
		}
	}
	gap := func(fallback float32) float32 {
		if n.Gap > 0 {
			return n.Gap
		}
		return fallback
	}
	switch n.Kind {
	case "text":
		look := []style.Attr{style.FontSize(k.bodySize()), style.MaxWidth(720)}
		switch n.Size {
		case "small":
			look = append(look, style.FontSize(k.smallSize()))
		case "subtitle":
			look = append(look, style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
		case "title":
			look = append(look, style.FontSize(k.titleSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display))
		}
		switch n.Tone {
		case "muted":
			look = append(look, style.TextColor(k.muted))
		case "accent":
			look = append(look, style.TextColor(k.accent))
		case "danger":
			look = append(look, style.TextColor(k.danger))
		}
		t := ui.Text(n.Text).Style(look...)
		if n.Size == "title" {
			heading(t, level)
		}
	case "heading":
		ui.Column().Style(style.AlignSelf(style.Stretch)).Children(func() { s.sectionHeadAt(n.Text, level, nil) })
	case "button":
		s.button(key, n.Text, n.Primary).OnClick(func() {
			if n.Handler != 0 {
				v.Click(n.Handler)
			}
		})
	case "link":
		s.link(key, n.Text, func() {
			if n.Path != "" {
				s.open(n.Path)
			} else if n.Handler != 0 {
				v.Click(n.Handler)
			}
		})
	case "tiles":
		ui.Row().Style(style.Wrap(true), style.Gap(10)).Children(func() { children(n.Children) })
	case "tile":
		s.pluginTile(key, v, n)
	case "row":
		ui.Row().Style(style.Wrap(true), style.Gap(gap(8)), style.Align(style.Center)).Children(func() { children(n.Children) })
	case "column":
		ui.Column().Style(style.Gap(gap(12))).Children(func() { children(n.Children) })
	case "canvas":
		s.pluginCanvas(key, v, n)
	case "image":
		size := n.Width
		if size == 0 {
			size = 160
		}
		s.cover(key, []media.Image{{URL: n.URL}}, size, n.Round)
	case "spacer":
		ui.Box().Style(style.Height(n.Height), style.Width(1))
	case "toggle":
		// The plugin holds what it shows: a toggle shows the state the
		// plugin set last, which its onChange sets again.
		on := ui.NewSignal(n.On)
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			s.switchOf(on, n.Text).Key(key).OnChange(func() {
				if n.Handler != 0 {
					v.Toggle(n.Handler, on.Peek())
				}
			})
			ui.Text(n.Text).Style(style.FontSize(k.bodySize()))
		})
	case "input":
		inputKey := key
		if n.Password {
			inputKey += ":pw"
		}
		if s.pluginDrafts == nil {
			s.pluginDrafts = map[string]*ui.Signal[string]{}
		}
		s.pluginInputs[inputKey] = true
		draft, ok := s.pluginDrafts[inputKey]
		if !ok {
			draft = ui.NewSignal(n.Value)
			s.pluginDrafts[inputKey] = draft
		}
		in := ui.TextInput(draft).Placeholder(n.Text)
		if n.Password {
			s.keyboard(in, fieldCode).Password(true)
		} else {
			s.field(in.Element)
		}
		in.OnSubmit(func() {
			text := draft.Peek()
			if n.Password {
				draft.Set("")
			}
			if n.Handler != 0 {
				v.Submit(n.Handler, text)
			}
		})
		in.Key(inputKey).Style(s.lk.wideField(320)).Label(n.Text)
	}
}

// pluginTile is a tile of a plugin: a block of one of the theme's four
// colours, with a title, which does what the plugin says when clicked.
func (s *shell) pluginTile(key string, v *plugins.View, n plugins.Node) {
	k := &s.lk
	tone := 0
	if len(n.Tone) == 1 && n.Tone[0] >= '1' && n.Tone[0] <= '4' {
		tone = int(n.Tone[0] - '1')
	}
	t := s.buttonBase().Key(key).Style(k.wideField(172), style.Height(32+k.wide(88)), style.Padding(16), style.Direction(style.Vertical), style.Align(style.Start), style.Justify(style.SpaceBetween), style.Background(k.tile(tone)), style.Radius(k.radius), style.Cursor(style.CursorPointer), style.Overflow(style.Clip),
		style.Pressed(style.Scale(0.97))).Label(n.Text)
	t.OnClick(func() {
		if n.Handler != 0 {
			v.Click(n.Handler)
		}
	})
	t.Children(func() {
		if texture, ink := k.fx.texture, k.tileText; texture != "" {
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0)).PassThrough(true).
				Draw(func(p *ui.Painter, r ui.Rect) { paintTexture(p, r, texture, ink) })
		}
		ui.Text(n.Text).Style(style.FontSize(k.size(1.5)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.TextColor(k.tileText), style.LineHeight(0.95))
		if n.Caption != "" {
			ui.Text(n.Caption).Style(style.FontSize(k.smallSize()), style.TextColor(k.tileText), style.MaxLines(2))
		}
	})
}

// pluginCanvas is a canvas a plugin draws on: it paints the frame the
// plugin drew last, and asks for another at every frame while it
// animates, unless the computer asks for less motion, or else when its
// size changes. On battery it asks for 15 a second at most.
func (s *shell) pluginCanvas(key string, v *plugins.View, n plugins.Node) {
	c := ui.Current()
	cv := v.Canvas(n.Canvas)
	box := ui.Box().Key(key).Style(style.Height(n.Height), style.Width(style.Fill)).Label(locales.PluginUIDrawing())
	if n.Width > 0 {
		box.Style(style.MaxWidth(n.Width))
	}
	animate := n.Animate && !c.Preferences().ReduceMotion
	// A frame the plugin drew paints again.
	ver := s.pluginSignal()
	ui.Effect(func() {
		ver.Get()
		box.Repaint()
	})
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if cv == nil {
			return
		}
		size := [2]float32{r.W, r.H}
		if animate || s.canvasSizes[cv] != size {
			s.canvasSizes[cv] = size
			cv.Request(r.W, r.H)
		}
		if animate {
			s.animate(p)
		}
		p.Clip(r, 0, func() {
			for _, op := range cv.Frame() {
				s.paintOp(p, r, op)
			}
		})
	})
}

// paintOp paints what a plugin's canvas drew, at r.
func (s *shell) paintOp(p *ui.Painter, r ui.Rect, op plugins.Op) {
	ink, ok := s.cssColors[op.Color]
	if !ok {
		parsed, valid := parseColor(op.Color)
		if !valid {
			parsed, _ = parseColor("#000")
		}
		ink = col(parsed)
		s.cssColors[op.Color] = ink
	}
	if op.Alpha < 1 {
		ink = ink.Alpha(op.Alpha)
	}
	var path ui.Path
	for _, sp := range op.Path {
		pts := sp.Points
		if len(pts) < 2 {
			continue
		}
		path.MoveTo(r.X+pts[0], r.Y+pts[1])
		for i := 2; i+1 < len(pts); i += 2 {
			path.LineTo(r.X+pts[i], r.Y+pts[i+1])
		}
		if sp.Closed {
			path.Close()
		}
	}
	if op.Fill {
		p.FillPath(&path, ink)
	} else {
		p.StrokePath(&path, op.Width, ink)
	}
}
