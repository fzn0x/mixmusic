package app

import (
	"context"
	"time"

	"github.com/egoist/mygo"
)

// powerEvery is how often MixMusic asks the system whether the computer
// runs on battery: MyGo has no event for a change of power, so a change
// shows within this long (#675).
var powerEvery = 30 * time.Second

// watchPower has MixMusic follow whether the computer runs on battery, as
// it starts, as the computer wakes and every powerEvery, until ctx ends.
// The windows ease their effects off while it does and the settings ask
// for it (Settings › Appearance › Lighter effects on battery). A computer
// without a battery, or whose system doesn't tell, counts as plugged in.
func (a *App) watchPower(ctx context.Context) {
	// The handler runs on the main thread, which the system's answer comes
	// from too.
	mygo.Power.OnResume(func() { go a.CheckPower() })
	a.followPower(ctx)
}

// followPower checks the power now and every powerEvery, until ctx ends.
func (a *App) followPower(ctx context.Context) {
	a.CheckPower()
	go func() {
		t := time.NewTicker(powerEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				a.CheckPower()
			}
		}
	}()
}

// CheckPower asks the system whether the computer runs on battery, and
// tells the windows when the answer is not the last one.
func (a *App) CheckPower() {
	read := a.opts.OnBattery
	if read == nil {
		read = mygo.Power.IsOnBattery
	}
	if on := read(); a.onBattery.Swap(on) != on {
		notify()
	}
}

// OnBattery tells whether the computer ran on battery as last checked.
func (s *System) OnBattery() bool { return s.a.onBattery.Load() }
