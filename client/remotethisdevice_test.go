package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// TestRemoteNotesSayTheDevice has the notes of moving music to and from a
// computer say this device on a phone, a tablet or a TV, and this computer
// on a computer (#1401).
func TestRemoteNotesSayTheDevice(t *testing.T) {
	none := app.HandedOver{Left: 2, CurrentLeft: true}
	some := app.HandedOver{Kept: 2, Left: 2, CurrentLeft: true}
	for _, tc := range []struct {
		name                                         string
		phone                                        bool
		handNone, handLeft, broughtNone, broughtLeft string
	}{
		{"computer", false,
			locales.HandoverNone("Desk"), locales.HandoverLeft("Desk", 2, "yes"),
			locales.RemoteBroughtNone("Desk"), locales.RemoteBroughtLeft("Desk", 2, "yes")},
		{"phone", true,
			locales.HandoverNoneDevice("Desk"), locales.HandoverLeftDevice("Desk", 2, "yes"),
			locales.RemoteBroughtNoneDevice("Desk"), locales.RemoteBroughtLeftDevice("Desk", 2, "yes")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = tc.phone
			for what, got := range map[string][2]string{
				"hand over, none":  {handedOverNote("Desk", none), tc.handNone},
				"hand over, some":  {handedOverNote("Desk", some), tc.handLeft},
				"bring here, none": {broughtNote("Desk", none), tc.broughtNone},
				"bring here, some": {broughtNote("Desk", some), tc.broughtLeft},
			} {
				if got[0] != got[1] {
					t.Errorf("%s: %q, want %q", what, got[0], got[1])
				}
			}
		})
	}
}

// TestRemoteOlderModesSaysTheDevice has the note under a computer whose
// MixMusic is older say this device on a phone, and this computer on a
// computer (#1401).
func TestRemoteOlderModesSaysTheDevice(t *testing.T) {
	v := app.RemoteView{CanQueue: true, CanHandOver: true}
	v.Computer.Name = "Desk"
	for _, tc := range []struct {
		phone bool
		want  string
	}{
		{false, locales.RemoteOlderModes("Desk")},
		{true, locales.RemoteOlderModesDevice("Desk")},
	} {
		func() {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = tc.phone
			if got := remoteOlderText(v); got != tc.want {
				t.Errorf("phone %v: %q, want %q", tc.phone, got, tc.want)
			}
		}()
	}
}

// TestRemotePageCaptionSaysTheDevice has the remote control page of a
// computer caption the track playing here as on this device on a phone, and
// as on this computer on a computer (#1401).
func TestRemotePageCaptionSaysTheDevice(t *testing.T) {
	for _, phone := range []bool{false, true} {
		func() {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = phone
			desk, dt, lap, lt, _ := controlledShells(t)
			desk.p.PlayTracks(testTracks[:1], 0)
			desk.settle(t, func(st player.State) bool { return st.Playing })
			lap.p.PlayTracks(testTracks[1:2], 0)
			lap.settle(t, func(st player.State) bool { return st.Playing })
			want, other := locales.HandoverOnComputer(), locales.HandoverOnComputerDevice()
			if phone {
				want, other = other, want
			}
			untilBoth(t, desk, dt, lap, lt, "the caption", func() bool { return lt.HasText(want) })
			if lt.HasText(other) {
				t.Errorf("phone %v: %q beside %q: %q", phone, other, want, lt.Texts())
			}
		}()
	}
}
