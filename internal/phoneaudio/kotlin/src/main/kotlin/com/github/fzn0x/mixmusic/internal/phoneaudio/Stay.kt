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

/** Why MixMusic stays in the foreground, and how long: null for as long as that is so. */
internal enum class Stay(val leavesAfter: Long?) {
    /** Music plays, or loads to play. */
    PLAYING(null),

    /** The track waits for the network, to play on once it answers. */
    WAITING(STAY_WAITING),

    /** Nothing plays, nor is to. */
    NONE(STAY_PAUSED);

    /** Whether music plays, or plays on by itself. */
    val playsOn: Boolean get() = this != NONE
}

// stayFor is why MixMusic stays for what the player tells: playing, or
// waiting for the network to play on.
internal fun stayFor(playing: Boolean, waiting: Boolean): Stay = when {
    playing -> Stay.PLAYING
    waiting -> Stay.WAITING
    else -> Stay.NONE
}
