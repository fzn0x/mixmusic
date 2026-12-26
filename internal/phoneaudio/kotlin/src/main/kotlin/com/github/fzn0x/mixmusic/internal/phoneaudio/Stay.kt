package com.github.fzn0x.mixmusic.internal.phoneaudio

// Why, and how long, MixMusic stays in the foreground on Android, awake
// (#1590). Android cuts an app in the background off the network, from
// Android 15 on at once, and freezes it: a track that waits for the network
// there waits until MixMusic is opened again. And Android 12 and later let
// an app in the background start no service in the foreground, so that one
// left between two tracks doesn't come back.

// STAY_WAITING is how long, in milliseconds, MixMusic stays for a track that
// waits for the network: a lift, a tunnel, or a router that starts again.
// Past it, MixMusic lets the phone sleep, and the track plays on once
// MixMusic is opened, the network back.
internal const val STAY_WAITING = 10 * 60_000L

// STAY_PAUSED is how long it stays once nothing plays: more than between the
// end of a track and the start of the next, or than the player waits to pass
// over one that can't play, with the time a radio takes to come.
internal const val STAY_PAUSED = 30_000L

// STAY_HELD is how long it stays for a call, or another app's sound that
// took over for a while, to play on once that ends: Android 12 and later
// don't let the music back in the foreground then either.
internal const val STAY_HELD = 60 * 60_000L

// STAY_LEFT is how long it runs on, out of the foreground, once the user
// swiped it away from Recent Apps while music played, and then paused it:
// long enough for Play, in the notification or on headphones, to go on after
// a break. Past it, MixMusic ends, as it does at once when it is swiped away
// paused: Android 11 and older let an app in the background run, and use the
// battery, until they need its memory (#1776).
internal const val STAY_LEFT = 10 * 60_000L

// LEFT_LOOK is how often it looks whether that time is over. It counts the
// time awake alone, so that it wakes no phone that sleeps: MixMusic ends
// within a minute of the next time the phone is awake.
internal const val LEFT_LOOK = 60_000L

// LEFT_LATE is how late such a look comes on a phone that is only busy.
private const val LEFT_LATE = 5_000L

// endsLeft is whether MixMusic, swiped away, ends at now, which is to end at
// due, at a look that came late: not when that is long, as Android froze it
// meanwhile. Frozen, it uses no battery, and what thawed it may be a press
// on Play that is still on its way: it ends at the next look, if it is still
// not frozen then.
internal fun endsLeft(due: Long, now: Long, late: Long): Boolean = now >= due && late < LEFT_LATE

/** Why MixMusic stays in the foreground, and how long: null for as long as that is so. */
internal enum class Stay(val leavesAfter: Long?) {
    /** Music plays, or loads to play. */
    PLAYING(null),

    /** The track waits for the network, to play on once it answers. */
    WAITING(STAY_WAITING),

    /** A call paused it, after which it plays on. */
    HELD(STAY_HELD),

    /** Nothing plays, nor is to. */
    NONE(STAY_PAUSED);

    /** Whether music plays, or plays on by itself, and needs the CPU for it. */
    val playsOn: Boolean get() = this == PLAYING || this == WAITING
}

// stayFor is why MixMusic stays for what the player tells: playing, or
// waiting for the network to play on; held is whether a call paused it.
internal fun stayFor(playing: Boolean, waiting: Boolean, held: Boolean): Stay = when {
    playing -> Stay.PLAYING
    waiting -> Stay.WAITING
    held -> Stay.HELD
    else -> Stay.NONE
}
