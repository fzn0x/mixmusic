package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/locales"
)

// remotePage is the page of the computer id, with MixMusic's remote control
// on: it pairs with it, by the code it shows, then shows what plays there,
// with play, pause, next, previous, seeking, the volume and the tracks
// after it.
func (s *shell) remotePage(id string) {
	k := &s.lk
	rc := s.a.Remote()
	v := rc.View(id)
	name := v.Computer.Name
	s.pageScroll(func() {
		s.pageHeader(name, nil, nil)
		ui.Column().Style(style.MaxWidth(720), style.Gap(16)).Children(func() {
			say := func(text string) {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(text).Style(style.FontSize(k.bodySize()), style.MaxWidth(640))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if v.Problem != "" {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(v.Problem).Style(style.FontSize(k.bodySize()), style.TextColor(k.danger), style.MaxWidth(640))
			}
			switch v.Step {
			case app.RemoteAway:
				say(deviceWords(func() string { return locales.RemotePageAway(name) }, func() string { return locales.RemotePageAwayDevice(name) }))
			case app.RemoteUnpaired:
				say(locales.RemotePageAskPair(name))
				s.button("remote-pair", locales.RemotePagePair(), true).OnClick(func() {
					rc.Pair(id)
				})
			case app.RemotePairing:
				say(locales.RemotePageAsking(name))
				s.remoteCancel(id)
			case app.RemoteCodeAsked:
				s.remoteCodeEntry(id, name)
			case app.RemoteChecking:
				say(locales.RemotePageChecking(name))
			case app.RemoteConnecting:
				say(locales.RemotePageConnecting(name))
			case app.RemoteConnected:
				if !v.HasState {
					say(locales.RemotePageConnecting(name))
					return
				}
				s.remotePlayer(id, v)
			}
		})
	})
}

// remoteCancel is the button that ends a pairing under way.
func (s *shell) remoteCancel(id string) {
	// TODO(mygo 1.0): this handler changes s.remote.code, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	s.button("remote-cancel", locales.ShortcutsCancel(), false).OnClick(func() {
		s.a.Remote().CancelPairing(id)
		s.remote.code = ""
	})
}

// remoteCodeEntry asks for the code the computer named name shows.
func (s *shell) remoteCodeEntry(id, name string) {
	k := &s.lk
	// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.RemotePageTypeCode(name)).Style(style.FontSize(k.bodySize()))
	v := &s.remote
	var pair bool
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.code in a *ui.Signal and pass it
		in := keyboard(ui.TextInput(&v.code).Key("remote-code"), fieldDigits).Style(style.Width(160)).Label(locales.RemotePageCode()).Placeholder("000 000").AutoFocus()
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		pair = in.Submitted()
		_, ok := remote.CodeValue(v.code)
		// TODO(mygo 1.0): this handler changes pair, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("remote-code-pair", locales.RemotePagePair(), true).Disabled(!ok).OnClick(func() {
			pair = true
		})
		s.remoteCancel(id)
		if pair && ok {
			s.a.Remote().EnterCode(id, v.code)
			v.code = ""
		}
	})
}

// remotePlayer shows what plays on the computer id, as v's state tells,
// with its controls: the cover, the title and the artists, with like and
// move here (remotemodes.go), where the track is, which moves on as it
// plays, with the parts it passes over marked (remotemarks.go), the
// transport, with shuffle and repeat, the volume, with mute, and the place
// it plays, what plays here, to move there (remotehandover.go), and the
// tracks after it (remotequeue.go).
func (s *shell) remotePlayer(id string, v app.RemoteView) {
	k := &s.lk
	st := v.State
	if st.Track == nil {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RemotePageNothing(v.Computer.Name)).Style(style.FontSize(k.bodySize()))
	} else {
		t := *st.Track
		ui.Row().Style(style.Gap(20), style.Align(style.Center)).Children(func() {
			var art []media.Image
			if t.Artwork != "" {
				art = []media.Image{{URL: t.Artwork}}
			}
			s.cover("remote-cover", art, 120, false)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(t.Title).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
				line := strings.Join(t.Artists, ", ")
				if t.Album != "" {
					line += " · " + t.Album
				}
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
			s.remoteLike(id, v)
			s.remoteMoveHere(id, v)
		})
	}
	s.remoteProgress(id, v)
	// The controls read left to right in every language, at the start of the
	// page.
	ui.Row().Direction(ui.LeftToRight).Style(style.AlignSelf(style.Start), style.Gap(12), style.Align(style.Center)).Children(func() {
		has := st.Track != nil
		s.remoteShuffle(id, v)
		s.roundButton("remote-previous", "previous", locales.PlayerPrevious(), false, !has).OnClick(func() {
			s.remoteDo(id, remote.Command{Op: remote.OpPrevious})
		})
		name, label, op := "play", locales.PlayerPlay(), remote.OpPlay
		if st.Playing {
			name, label, op = "pause", locales.PlayerPause(), remote.OpPause
		}
		s.roundButton("remote-toggle", name, label, true, !has || st.Loading).OnClick(func() {
			s.remoteDo(id, remote.Command{Op: op})
		})
		s.roundButton("remote-next", "next", locales.PlayerNext(), false, !has).OnClick(func() {
			s.remoteDo(id, remote.Command{Op: remote.OpNext})
		})
		s.remoteRepeat(id, v)
		s.remoteHighlight(id, st)
		ui.Box().Style(style.Width(24))
		s.remoteVolume(id, v)
		s.remoteOutput(id, v)
	})
	s.remoteHandOver(id, v)
	s.remoteQueue(id, v)
	s.remoteOlder(v)
}

// remoteHold is how long the page shows a seek or a volume the user set,
// before the state of the other computer, which tells it a moment after.
const remoteHold = 1500 * time.Millisecond

// remotePosition is where the track that plays there is now, as the state
// that came at at tells, moving on while it plays.
func remotePosition(st remote.State, at, now time.Time) time.Duration {
	pos := time.Duration(st.PositionMs) * time.Millisecond
	if st.Playing && !st.Loading && !at.IsZero() && now.After(at) {
		pos += now.Sub(at)
	}
	if d := time.Duration(st.DurationMs) * time.Millisecond; d > 0 && pos > d {
		pos = d
	}
	return pos
}

// remoteProgress shows where the track that plays there is, and seeks once
// the user lets go; it moves on each second while the track plays.
func (s *shell) remoteProgress(id string, v app.RemoteView) {
	c := ui.Current()
	k := &s.lk
	st := v.State
	r := &s.remote
	now := c.Now()
	dur := time.Duration(st.DurationMs) * time.Millisecond
	// A seek shows where it went until the state of it comes.
	if !r.seeking && now.Sub(r.seekAt) > remoteHold {
		r.seekTo = remotePosition(st, v.At, now).Seconds()
	}
	if st.Playing && !r.seeking {
		// The next whole second of the track.
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(time.Second - time.Duration(r.seekTo*float64(time.Second))%time.Second)
	}
	ui.Row().Direction(ui.LeftToRight).Style(style.Gap(8), style.Width(style.Fill), style.MaxWidth(640)).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(clock(time.Duration(r.seekTo*float64(time.Second)))).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(44), style.TextAlign(style.End))
		label := locales.PlayerSeek()
		if st.Live {
			label = locales.PlayerNoSeeking()
		}
		seek := s.remoteSeekSlider(&r.seekTo, max(dur.Seconds(), 1), remoteMarks(st)).Style(style.Grow(1), style.MinWidth(0)).KeepFocus().
			Label(label).Disabled(st.Track == nil || st.Live || dur <= 0)
		// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
		_, _, held := seek.Dragged()
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if st.Track != nil && !held && (r.seeking || seek.Changed()) {
			s.remoteDo(id, remote.Command{Op: remote.OpSeek, PositionMs: int64(r.seekTo * 1000)})
			r.seekAt = now
		}
		r.seeking = held
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(clockLength(dur)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(44))
	})
}

// remoteVolume shows the volume there, and sets it, beside mute.
func (s *shell) remoteVolume(id string, v app.RemoteView) {
	c := ui.Current()
	r := &s.remote
	st := v.State
	ui.Row().Style(style.Gap(4), style.Width(180), style.Align(style.Center)).Children(func() {
		s.remoteMute(id, v)
		// The volume the user sets shows until the state of it comes.
		if now := c.Now(); now.Sub(r.volumeAt) > remoteHold {
			r.volume = st.Volume
			if st.Muted {
				r.volume = 0
			}
		}
		// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep r.volume in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Slider(&r.volume, 0, 1).Key("remote-volume").Style(style.Grow(1), style.MinWidth(0)).KeepFocus().Label(locales.PlayerVolume()).Changed() {
			s.remoteDo(id, remote.Command{Op: remote.OpVolume, Volume: r.volume})
			r.volumeAt = c.Now()
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(remoteHold)
		}
	})
}
