package main

import (
	"strings"
	"time"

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
func (s *shell) remotePage(c *ui.Context, id string) {
	k := &s.lk
	rc := s.a.Remote()
	v := rc.View(id)
	name := v.Computer.Name
	s.pageScroll(c, func() {
		s.pageHeader(c, name, nil, nil)
		ui.Column(c).MaxWidth(720).Gap(16).Children(func() {
			say := func(text string) {
				ui.Text(c, text).FontSize(k.bodySize()).MaxWidth(640)
			}
			if v.Problem != "" {
				ui.Text(c, v.Problem).FontSize(k.bodySize()).TextColor(k.danger).MaxWidth(640)
			}
			switch v.Step {
			case app.RemoteAway:
				say(deviceWords(func() string { return locales.RemotePageAway(name) }, func() string { return locales.RemotePageAwayDevice(name) }))
			case app.RemoteUnpaired:
				say(locales.RemotePageAskPair(name))
				if s.button(c, "remote-pair", locales.RemotePagePair(), true).Clicked() {
					rc.Pair(id)
				}
			case app.RemotePairing:
				say(locales.RemotePageAsking(name))
				s.remoteCancel(c, id)
			case app.RemoteCodeAsked:
				s.remoteCodeEntry(c, id, name)
			case app.RemoteChecking:
				say(locales.RemotePageChecking(name))
			case app.RemoteConnecting:
				say(locales.RemotePageConnecting(name))
			case app.RemoteConnected:
				if !v.HasState {
					say(locales.RemotePageConnecting(name))
					return
				}
				s.remotePlayer(c, id, v)
			}
		})
	})
}

// remoteCancel is the button that ends a pairing under way.
func (s *shell) remoteCancel(c *ui.Context, id string) {
	if s.button(c, "remote-cancel", locales.ShortcutsCancel(), false).Clicked() {
		s.a.Remote().CancelPairing(id)
		s.remote.code = ""
	}
}

// remoteCodeEntry asks for the code the computer named name shows.
func (s *shell) remoteCodeEntry(c *ui.Context, id, name string) {
	k := &s.lk
	ui.Text(c, locales.RemotePageTypeCode(name)).FontSize(k.bodySize())
	v := &s.remote
	var pair bool
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		in := keyboard(ui.TextInput(c.Key("remote-code"), &v.code), fieldDigits).Width(160).Label(locales.RemotePageCode()).Placeholder("000 000").AutoFocus()
		pair = in.Submitted()
		_, ok := remote.CodeValue(v.code)
		if s.button(c, "remote-code-pair", locales.RemotePagePair(), true).Disabled(!ok).Clicked() {
			pair = true
		}
		s.remoteCancel(c, id)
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
func (s *shell) remotePlayer(c *ui.Context, id string, v app.RemoteView) {
	k := &s.lk
	st := v.State
	if st.Track == nil {
		ui.Text(c, locales.RemotePageNothing(v.Computer.Name)).FontSize(k.bodySize())
	} else {
		t := *st.Track
		ui.Row(c).Gap(20).AlignItems(ui.Center).Children(func() {
			var art []media.Image
			if t.Artwork != "" {
				art = []media.Image{{URL: t.Artwork}}
			}
			s.cover(c, "remote-cover", art, 120, false)
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, t.Title).FontSize(k.subtitleSize()).FontWeight(k.leadWeight())
				line := strings.Join(t.Artists, ", ")
				if t.Album != "" {
					line += " · " + t.Album
				}
				ui.Text(c, line).FontSize(k.smallSize()).TextColor(k.muted)
			})
			s.remoteLike(c, id, v)
			s.remoteMoveHere(c, id, v)
		})
	}
	s.remoteProgress(c, id, v)
	// The controls read left to right in every language, at the start of the
	// page.
	ui.Row(c).Direction(ui.LeftToRight).AlignSelf(ui.Start).Gap(12).AlignItems(ui.Center).Children(func() {
		has := st.Track != nil
		s.remoteShuffle(c, id, v)
		if s.roundButton(c, "remote-previous", "previous", locales.PlayerPrevious(), false, !has).Clicked() {
			s.remoteDo(id, remote.Command{Op: remote.OpPrevious})
		}
		name, label, op := "play", locales.PlayerPlay(), remote.OpPlay
		if st.Playing {
			name, label, op = "pause", locales.PlayerPause(), remote.OpPause
		}
		if s.roundButton(c, "remote-toggle", name, label, true, !has || st.Loading).Clicked() {
			s.remoteDo(id, remote.Command{Op: op})
		}
		if s.roundButton(c, "remote-next", "next", locales.PlayerNext(), false, !has).Clicked() {
			s.remoteDo(id, remote.Command{Op: remote.OpNext})
		}
		s.remoteRepeat(c, id, v)
		s.remoteHighlight(c, id, st)
		ui.Box(c).Width(24)
		s.remoteVolume(c, id, v)
		s.remoteOutput(c, id, v)
	})
	s.remoteHandOver(c, id, v)
	s.remoteQueue(c, id, v)
	s.remoteOlder(c, v)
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
func (s *shell) remoteProgress(c *ui.Context, id string, v app.RemoteView) {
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
		c.After(time.Second - time.Duration(r.seekTo*float64(time.Second))%time.Second)
	}
	ui.Row(c).Direction(ui.LeftToRight).Gap(8).FillWidth().MaxWidth(640).Children(func() {
		ui.Text(c, clock(time.Duration(r.seekTo*float64(time.Second)))).FontSize(k.captionSize()).TextColor(k.muted).
			FontFeatures("tnum").Width(44).TextAlign(ui.End)
		label := locales.PlayerSeek()
		if st.Live {
			label = locales.PlayerNoSeeking()
		}
		seek := s.remoteSeekSlider(c, &r.seekTo, max(dur.Seconds(), 1), remoteMarks(st)).Grow(1).MinWidth(0).KeepFocus().
			Label(label).Disabled(st.Track == nil || st.Live || dur <= 0)
		_, _, held := seek.Dragged()
		if st.Track != nil && !held && (r.seeking || seek.Changed()) {
			s.remoteDo(id, remote.Command{Op: remote.OpSeek, PositionMs: int64(r.seekTo * 1000)})
			r.seekAt = now
		}
		r.seeking = held
		ui.Text(c, clockLength(dur)).FontSize(k.captionSize()).TextColor(k.muted).FontFeatures("tnum").Width(44)
	})
}

// remoteVolume shows the volume there, and sets it, beside mute.
func (s *shell) remoteVolume(c *ui.Context, id string, v app.RemoteView) {
	r := &s.remote
	st := v.State
	ui.Row(c).Gap(4).Width(180).AlignItems(ui.Center).Children(func() {
		s.remoteMute(c, id, v)
		// The volume the user sets shows until the state of it comes.
		if now := c.Now(); now.Sub(r.volumeAt) > remoteHold {
			r.volume = st.Volume
			if st.Muted {
				r.volume = 0
			}
		}
		if ui.Slider(c.Key("remote-volume"), &r.volume, 0, 1).Grow(1).MinWidth(0).KeepFocus().Label(locales.PlayerVolume()).Changed() {
			s.remoteDo(id, remote.Command{Op: remote.OpVolume, Volume: r.volume})
			r.volumeAt = c.Now()
			c.After(remoteHold)
		}
	})
}
