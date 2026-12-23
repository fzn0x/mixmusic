package main

// Handing what plays here over to a computer controlled, from its page
// (remote control, #353): its queue, the track that plays and where it
// is move there, and this computer pauses (internal/app's
// remotehandover.go).

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// remoteHandOver shows what plays on this computer, on the page of the
// computer id, with a button that moves it there.
func (s *shell) remoteHandOver(id string, v app.RemoteView) {
	cur, ok := s.st.Current()
	if !ok || !v.CanHandOver {
		return
	}
	k := &s.lk
	name := v.Computer.Name
	t := cur.Track
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Gap(12), style.Align(style.Center), style.MaxWidth(640), style.Padding(12, 16), style.Radius(k.radiusSm), style.Background(k.surface)).Children(func() {
		s.cover("remote-here-cover", t.Artwork, 40, false)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(deviceWords(locales.HandoverOnComputer, locales.HandoverOnComputerDevice)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted))
			line := t.Title
			if a := names(t.Artists); a != "" {
				line += " · " + a
			}
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(line).Style(style.FontSize(k.smallSize()), style.SingleLine(true), style.MinWidth(0))
		})
		label := locales.HandoverMove(name)
		if s.remote.handing {
			label = locales.HandoverMoving(name)
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if s.button("remote-hand-over", label, false).Disabled(s.remote.handing).Clicked() && !s.remote.handing {
			s.handOver(id, name)
		}
	})
}

// handOver moves what plays here to the computer id, named name, beside
// the main thread, and tells how it went.
func (s *shell) handOver(id, name string) {
	s.remote.handing = true
	go func() {
		got, err := s.a.Remote().HandOver(id)
		s.update(func() {
			s.remote.handing = false
			if err != nil {
				s.notes = append(s.notes, remoteNotice(err))
				return
			}
			s.notes = append(s.notes, notice(handedOverNote(name, got)))
		})
	}()
}

// handedOverNote tells how moving what plays here to the computer named
// name went.
func handedOverNote(name string, got app.HandedOver) string {
	switch {
	case got.Kept == 0:
		return deviceWords(func() string { return locales.HandoverNone(name) }, func() string { return locales.HandoverNoneDevice(name) })
	case got.Left == 0:
		return locales.HandoverMovedPaused(name)
	}
	next := yesNo(got.CurrentLeft)
	return deviceWords(func() string { return locales.HandoverLeft(name, got.Left, next) }, func() string { return locales.HandoverLeftDevice(name, got.Left, next) })
}
