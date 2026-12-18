package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/cast"
	"github.com/fzn0x/mixmusic/internal/cast/casttest"
	"github.com/fzn0x/mixmusic/internal/phonenet"
)

// bonjourByService answers a browse of a service with what it holds for it.
type bonjourByService map[string][]phonenet.Instance

func (f bonjourByService) Browse(_ context.Context, service string, _ time.Duration) ([]phonenet.Instance, error) {
	return f[service], nil
}

// TestPhoneFindsByBonjour finds Google Cast devices and FCast receivers by
// the system's Bonjour on iOS, and no DLNA renderer (#1303).
func TestPhoneFindsByBonjour(t *testing.T) {
	defer func(was bool, mk func() (phonenet.Bonjour, error)) { browsesBonjour, newBonjour = was, mk }(browsesBonjour, newBonjour)
	browsesBonjour = true
	newBonjour = func() (phonenet.Bonjour, error) {
		return bonjourByService{
			"_googlecast._tcp": {{Name: "Chromecast-1", Host: "192.0.2.1", Port: 8009,
				Text: map[string]string{"ID": "tv", "FN": "Living Room TV", "MD": "Chromecast"}}},
			"_fcast._tcp": {{Name: "Bedroom TV", Host: "192.0.2.5", Port: 46899, Text: map[string]string{"v": "4", "fp": "abc"}}},
		}, nil
	}
	ctx := context.Background()
	devices, err := defaultCastBrowse(ctx)
	if err != nil || len(devices) != 1 || devices[0].ID != "tv" || devices[0].Name != "Living Room TV" ||
		devices[0].Model != "Chromecast" || devices[0].Host != "192.0.2.1" || devices[0].Port != 8009 {
		t.Errorf("Google Cast devices %+v, %v", devices, err)
	}
	receivers, err := defaultFarBrowse(ctx)
	if err != nil || len(receivers) != 1 || receivers[0].ID != "fcast:abc" || receivers[0].Version != 4 || receivers[0].Name != "Bedroom TV" {
		t.Errorf("FCast receivers %+v, %v", receivers, err)
	}
	if rs, err := defaultFarSearch(ctx); err != nil || len(rs) != 0 {
		t.Errorf("renderers %+v, %v", rs, err)
	}
}

// TestCastLookHoldsMulticast holds Wi-Fi's multicast lock on Android while
// the look for cast devices runs, and lets it go after, and the device
// found there casts as on a computer (#1303).
func TestCastLookHoldsMulticast(t *testing.T) {
	defer func(was bool, mk func() (phonenet.Multicast, error)) {
		takesMulticast, newMulticast = was, mk
		multicastLock.once, multicastLock.lock, multicastLock.looks = sync.Once{}, nil, 0
	}(takesMulticast, newMulticast)
	f := &fakeMulticast{}
	takesMulticast, newMulticast = true, func() (phonenet.Multicast, error) { return f, nil }
	multicastLock.once, multicastLock.lock, multicastLock.looks = sync.Once{}, nil, 0

	dev := casttest.New(t)
	r := casttest.NewResponder(t, dev.Entry())
	a, _, _ := newCastApp(t, r)
	var duringLook bool
	browse := a.opts.CastBrowse
	a.opts.CastBrowse = func(ctx context.Context) ([]cast.Device, error) {
		f.mu.Lock()
		duringLook = f.held
		f.mu.Unlock()
		return browse(ctx)
	}
	a.browseCast()
	if !duringLook || f.held || f.acquired != 1 || f.release != 1 {
		t.Errorf("held during the look %v, after %v, taken %d times, let go %d", duringLook, f.held, f.acquired, f.release)
	}
	if len(p2(a).CastDevices()) != 1 {
		t.Fatalf("found %+v", p2(a).CastDevices())
	}
}

// p2 is a's Player, for the windows' words.
func p2(a *App) *Player { return &Player{a: a} }
