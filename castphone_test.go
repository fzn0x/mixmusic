package main

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/cast"
	"github.com/fzn0x/mixmusic/internal/fcast"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/upnp"
	"github.com/fzn0x/mixmusic/locales"
)

// TestPhoneCastMenu offers Cast on a phone (#1303): the now playing sheet's
// cast button lists the devices found, with this device first, and no rooms.
func TestPhoneCastMenu(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShellWith(t, func(o *app.Options) {
		o.CastBrowse = func(context.Context) ([]cast.Device, error) {
			return []cast.Device{{ID: "tv", Name: "Living Room TV", Model: "Chromecast", Host: "192.0.2.1", Port: 8009}}, nil
		}
		o.RendererSearch = func(context.Context) ([]upnp.Renderer, error) {
			return []upnp.Renderer{{ID: "uuid:amp", Name: "Study", Host: "192.0.2.4"}}, nil
		}
		o.FCastBrowse = func(context.Context) ([]fcast.Receiver, error) {
			return []fcast.Receiver{{ID: "fcast:key", Name: "Bedroom TV", Host: "192.0.2.5", Port: 46899, Version: 4}}, nil
		}
	}, func(a *app.App) player.Services { return testPlayer{a: a} },
		player.Saved{Tracks: []media.Track{testTracks[0], testTracks[1]}})
	tt := testerOf(t, s, 390, 844)
	tt.SetInsets(47, 0, 34, 0)
	show(s, tt, "/")
	tapOn(t, s, tt, locales.PlayerOpenNowPlaying())
	settle(tt)
	if _, ok := tt.Find(locales.CastToDevice()); ok {
		t.Fatal("a cast button with no device on the network")
	}
	s.svc.Player.FindCastDevices()
	for deadline := time.Now().Add(5 * time.Second); len(s.svc.Player.CastDevices()) < 3; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("found %+v", s.svc.Player.CastDevices())
		}
	}
	tt.Frame()
	if err := tt.Click(locales.CastToDevice()); err != nil {
		t.Fatalf("no cast button in the sheet: %v", err)
	}
	settle(tt)
	want := []string{"This device", "Bedroom TV · FCast receiver", "Living Room TV · Chromecast", "Study · DLNA renderer"}
	if got := drawnMenu(tt); !slices.Equal(got, want) {
		t.Errorf("menu %q, want %q", got, want)
	}
}

// TestTabletBarNoCast keeps the cast button out of a tablet's player bar
// (#1303), at two panes' width and the computer's: its bar editor lists no
// Cast (#1296), so a button there couldn't be hidden. A tablet casts from
// the now playing sheet, as a phone does.
func TestTabletBarNoCast(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShellWith(t, func(o *app.Options) {
		o.CastBrowse = func(context.Context) ([]cast.Device, error) {
			return []cast.Device{{ID: "tv", Name: "Living Room TV", Model: "Chromecast", Host: "192.0.2.1", Port: 8009}}, nil
		}
	}, func(a *app.App) player.Services { return testPlayer{a: a} },
		player.Saved{Tracks: []media.Track{testTracks[0], testTracks[1]}})
	s.svc.Player.FindCastDevices()
	for deadline := time.Now().Add(5 * time.Second); len(s.svc.Player.CastDevices()) < 1; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("found %+v", s.svc.Player.CastDevices())
		}
	}
	if !s.castShown() {
		t.Fatal("a tablet offers no cast with a device on the network")
	}
	for _, w := range []int{700, 1180} {
		tt := testerOf(t, s, w, 820)
		show(s, tt, "/library")
		if _, ok := tt.Find(locales.CastToDevice()); ok {
			t.Errorf("%d wide, the player bar has a cast button", w)
		}
	}
}
