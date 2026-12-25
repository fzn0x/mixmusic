package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/locales"
)

// remoteShape is what the page of the computer id shows but for where the
// track is and the volume, which its bars follow apart, and whether it
// controls that computer now: the page is made again as it changes, not as
// the position moves.
func (s *shell) remoteShape(id string) (shape string, controls bool) {
	s.remoteVer().Get()
	v := s.a.Remote().View(id)
	st := v.State
	// The volume's icon shows whether it is at 0.
	silent := st.Volume == 0
	st.PositionMs, st.Volume = 0, 0
	raw, _ := json.Marshal(st)
	// What plays here, which the page moves there (remoteHandOver).
	here := s.curEntry.Get()
	return fmt.Sprint(v.Computer.Name, "|", v.Step, "|", v.Problem, "|", v.HasState, v.CanQueue, v.CanHandOver, v.CanBring, v.CanModes, v.CanOutputs, "|", silent, "|", here.uid, here.tags, "|", string(raw)),
		v.Step == app.RemoteConnected && v.HasState
}

// remotePage is the page of the computer id, with MixMusic's remote control
// on: it pairs with it, by the code it shows, then shows what plays there,
// with play, pause, next, previous, seeking, the volume and the tracks
// after it.
//
// The other computer tells its state up to five times a second while it
// plays. The page is made again only as the state changes what it shows,
// and not while a finger or the mouse holds one of its sliders, which made
// again would be lost to the hand (#1584): it is made as it lets go.
func (s *shell) remotePage(id string) {
	k := &s.lk
	rc := s.a.Remote()
	shown := ""
	shape := ui.NewMemo(func() string {
		now, controls := s.remoteShape(id)
		if s.remoteHeld().Get() == 0 || !controls || shown == "" {
			shown = now
		}
		return shown
	})
	s.pageScroll(func() {
		s.island(func() {
			shape.Get()
			v := rc.View(id)
			name := v.Computer.Name
			s.pageHeader(name, nil, nil)
			ui.Column().Style(style.MaxWidth(720), style.Gap(16)).Children(func() {
				say := func(text string) {
					ui.Text(text).Style(style.FontSize(k.bodySize()), style.MaxWidth(640))
				}
				if v.Problem != "" {
					s.alertText(v.Problem).Style(style.FontSize(k.bodySize()), style.TextColor(k.danger), style.MaxWidth(640))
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
	})
}

// remoteCancel is the button that ends a pairing under way.
func (s *shell) remoteCancel(id string) {
	s.button("remote-cancel", locales.ShortcutsCancel(), false).OnClick(func() {
		s.a.Remote().CancelPairing(id)
		s.remoteCodeText().Set("")
	})
}

// remoteCodeEntry asks for the code the computer named name shows.
func (s *shell) remoteCodeEntry(id, name string) {
	k := &s.lk
	ui.Text(locales.RemotePageTypeCode(name)).Style(style.FontSize(k.bodySize()))
	code := s.remoteCodeText()
	pair := func() {
		if _, ok := remote.CodeValue(code.Peek()); ok {
			s.a.Remote().EnterCode(id, code.Peek())
			code.Set("")
		}
	}
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		in := s.keyboard(ui.TextInput(code), fieldDigits).Placeholder("000 000")
		in.OnSubmit(pair)
		in.Key("remote-code").Style(s.lk.wideField(160)).Label(locales.RemotePageCode())
		s.focusMoved(in.Element)
		s.button("remote-code-pair", locales.RemotePagePair(), true).Disabled(func() bool {
			_, ok := remote.CodeValue(code.Get())
			return !ok
		}).OnClick(pair)
		s.remoteCancel(id)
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
		ui.Text(locales.RemotePageNothing(v.Computer.Name)).Style(style.FontSize(k.bodySize()))
	} else {
		t := *st.Track
		ui.Row().Style(style.Gap(20), style.Align(style.Center), style.When(s.crowded, style.Wrap(true), style.GapY(12))).Children(func() {
			var art []media.Image
			if t.Artwork != "" {
				art = []media.Image{{URL: t.Artwork}}
			}
			s.cover("remote-cover", art, 120, false)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.When(s.crowded, style.Basis(k.wide(90))), style.Gap(4)).Children(func() {
				ui.Text(t.Title).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
				line := strings.Join(t.Artists, ", ")
				if t.Album != "" {
					line += " · " + t.Album
				}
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

// remoteStay is how long the page shows a seek or a volume the user set,
// before the state of the other computer, which tells it a moment after.
const remoteStay = 1500 * time.Millisecond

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
	rc := s.a.Remote()
	dur := time.Duration(st.DurationMs) * time.Millisecond
	at := s.remoteSeekSig()
	// The place follows the state as it comes, and moves on each whole
	// second while the track plays.
	tick := ui.NewSignal(0)
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	ui.Watch(func() [2]int { return [2]int{s.remoteVer().Get(), tick.Get()} }, func(_, _ [2]int) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if r.seeking {
			return
		}
		cur := rc.View(id)
		now := c.Now()
		// A seek shows where it went until the state of it comes.
		if now.Sub(r.seekAt) > remoteStay {
			at.Set(remotePosition(cur.State, cur.At, now).Seconds())
		}
		if cur.State.Playing {
			// The next whole second of the track.
			cancel = c.After(time.Second-time.Duration(at.Peek()*float64(time.Second))%time.Second, func() { tick.Set(tick.Peek() + 1) })
		}
	})
	ui.Row().Direction(ui.LeftToRight).Style(style.Gap(8), style.Width(style.Fill), style.MaxWidth(640)).Children(func() {
		besideBar(ui.Text(func() string { return clock(time.Duration(at.Get() * float64(time.Second))) }).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(k.wide(44)), style.TextAlign(style.End)))
		label := locales.PlayerSeek()
		if st.Live {
			label = locales.PlayerNoSeeking()
		}
		most := max(dur.Seconds(), 1)
		send := func() {
			s.remoteDo(id, remote.Command{Op: remote.OpSeek, PositionMs: int64(at.Peek() * 1000)})
			r.seekAt = c.Now()
		}
		// A press holds the bar, and seeks where it lets go: not where the
		// page took the finger, which went up or down from the bar at first,
		// nor in another track than the one it began on.
		press := func(down, letGo bool) {
			r.seeking = down
			s.remoteHold(down)
			if down {
				return
			}
			if letGo && sameRemoteTrack(st.Track, rc.View(id).State.Track) {
				send()
			}
			tick.Set(tick.Peek() + 1)
		}
		seek := s.fingerKeeps(at, slide{hi: most, pad: ui.Untrack(c.Theme).Space(5) / 2, press: press}, func() ui.Element {
			return s.tellsPlace(s.remoteSeekSlider(at, most, remoteMarks(st)).Style(style.Grow(1), style.MinWidth(0)).KeepFocus().
				Label(label), at, func() float64 { return most }, func(at float64) string {
				if st.Live {
					return locales.PlayerLive()
				}
				return seekWords(at, dur)
			}).Disabled(st.Track == nil || st.Live || dur <= 0)
		}, style.Grow(1))
		// The keys' steps, on a bar no press holds.
		seek.OnChange(func() {
			if st.Track != nil && !r.seeking {
				send()
			}
		})
		ui.Text(clockLength(dur)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(k.wide(44)))
	})
}

// remoteHold counts a slider of the page that a finger or the mouse holds,
// or let go of (remoteHeld).
func (s *shell) remoteHold(down bool) {
	n := s.remoteHeld()
	if down {
		n.Set(n.Peek() + 1)
	} else {
		n.Set(max(n.Peek()-1, 0))
	}
}

// sameRemoteTrack reports whether a and b, of two states of a computer,
// are the same entry of its queue. A computer whose MixMusic is older names
// no entries: its tracks are told apart by what they show.
func sameRemoteTrack(a, b *remote.Track) bool {
	if a == nil || b == nil {
		return false
	}
	return a.Entry == b.Entry && a.Title == b.Title && a.Album == b.Album && slices.Equal(a.Artists, b.Artists)
}

// remoteVolume shows the volume there, and sets it, beside mute.
func (s *shell) remoteVolume(id string, v app.RemoteView) {
	c := ui.Current()
	r := &s.remote
	rc := s.a.Remote()
	vol := s.remoteVolSig()
	ui.Row().Style(style.Gap(4), style.Width(180), style.Align(style.Center)).Children(func() {
		s.remoteMute(id, v)
		// The volume the user sets shows until the state of it comes.
		tick := ui.NewSignal(0)
		var cancel func()
		ui.OnCleanup(func() {
			if cancel != nil {
				cancel()
			}
		})
		ui.Watch(func() [2]int { return [2]int{s.remoteVer().Get(), tick.Get()} }, func(_, _ [2]int) {
			if !r.volumeHeld && c.Now().Sub(r.volumeAt) > remoteStay {
				cur := rc.View(id).State
				vol.Set(cur.Volume)
				if cur.Muted {
					vol.Set(0)
				}
			}
		})
		// stays has the volume set stay until the state of it comes.
		stays := func() {
			r.volumeAt = c.Now()
			if cancel != nil {
				cancel()
			}
			cancel = c.After(remoteStay, func() { tick.Set(tick.Peek() + 1) })
		}
		press := func(down, _ bool) {
			r.volumeHeld = down
			s.remoteHold(down)
			if !down {
				stays()
			}
		}
		s.fingerKeeps(vol, slide{hi: 1, pad: ui.Untrack(c.Theme).Space(5) / 2, press: press}, func() ui.Element {
			return ui.Slider(vol, 0, 1).Key("remote-volume").Style(style.Grow(1), style.MinWidth(0)).KeepFocus().Label(locales.PlayerVolume()).Value(func() string { return percentOf(vol.Get()) })
		}, style.Grow(1)).OnChange(func() {
			s.remoteDo(id, remote.Command{Op: remote.OpVolume, Volume: vol.Peek()})
			stays()
		})
	})
}
