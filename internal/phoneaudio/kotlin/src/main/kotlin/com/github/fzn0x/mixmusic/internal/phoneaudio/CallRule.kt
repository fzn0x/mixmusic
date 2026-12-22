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

// pausesForCall reports whether MixMusic pauses for the mode of
// AudioManager, which was a call's a while ago too, while playing.
internal fun pausesForCall(mode: Int, playing: Boolean): Boolean = playing && mode > 0

// callGrace is how long, in milliseconds, a call's mode stays before the
// watch pauses, the audio focus lost having paused nothing, and how often
// it looks at the mode before Android 12, which tells no change of it.
internal const val callGrace = 250L
