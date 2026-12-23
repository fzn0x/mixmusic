package com.github.fzn0x.mixmusic.internal.phoneaudio

// The rule of MixMusic's watch of calls while its own driver holds a USB
// DAC (#1209, UsbCalls.kt), apart from Android, so that it's tried on a
// computer: a call that took no audio focus from MixMusic, as some phones
// send none with a USB device plugged in, would go to a DAC Android no
// longer plays to. A mode of AudioManager's above MODE_NORMAL (0) is one
// of a call, ringing or answered, by the phone or by an app:
// MODE_RINGTONE, MODE_IN_CALL, MODE_IN_COMMUNICATION, and those Android 11
// and 13 added. A notification's sound changes no mode, and pauses
// nothing.

// callCame reports whether a call came as AudioManager's mode went from
// was to now: a change into a call's mode, from none.
internal fun callCame(was: Int, now: Int): Boolean = now > 0 && was <= 0

// pausesForCall reports whether MixMusic pauses for the mode of
// AudioManager, callGrace after a call came, while playing: the mode is a
// call's still.
internal fun pausesForCall(mode: Int, playing: Boolean): Boolean = playing && mode > 0

// callGrace is how long, in milliseconds, a call's mode stays before the
// watch pauses, the audio focus lost having paused nothing, and how often
// it looks at the mode before Android 12, which tells no change of it.
internal const val callGrace = 250L

// CallWatch is the state of the watch: the mode seen last, which starts as
// the mode Android is in as the watch starts, and whether a look is due,
// callGrace after a call came. A call Android is in as the watch starts
// came before, as when the user plays during a call, or while an app keeps
// a mode of a call: it pauses nothing. Only one look is due at a time.
internal class CallWatch {
    private var last = 0
    private var due = false

    // start starts the watch in mode, the mode Android is in.
    fun start(mode: Int) {
        last = mode
        due = false
    }

    // seen takes the mode Android told, or the watch read, and reports
    // whether a call came with it: the watch looks again callGrace after.
    fun seen(mode: Int): Boolean {
        val came = !due && callCame(last, mode)
        last = mode
        if (came) due = true
        return came
    }

    // look reports, callGrace after a call came, whether MixMusic pauses,
    // as the mode is now, and music plays.
    fun look(mode: Int, playing: Boolean): Boolean {
        due = false
        return pausesForCall(mode, playing)
    }
}
