package app

import "github.com/egoist/mygo"

// A phone never quits an app: the user leaves it, and the system may end
// it in the background without a word, so that the handlers of a quit
// never run (#886). MyGo tells the app's going to the background as the
// computer's sleep (Power.OnSuspend), on the main thread, and gives the
// app a few seconds there.

// saveAsSuspended saves at once what waits a moment to be saved (Save) as
// the system suspends MixMusic: as a phone's app goes to the background,
// and as a computer goes to sleep, which it may not wake from, as a
// battery runs out. What only a quit does, as the backup of each quit, or
// the end of a cast (OnQuit), waits for one.
func (a *App) saveAsSuspended() {
	mygo.Power.OnSuspend(a.Save)
}
