package com.github.fzn0x.mixmusic.internal.phoneaudio

import android.media.AudioManager
import android.os.Build
import android.os.Handler
import android.os.Looper
import dev.mygo.Native

// UsbCalls watches AudioManager's mode while MixMusic's own driver holds a
// USB DAC (#1209): a call that came with no audio focus lost, as some
// phones send none with a USB device plugged in, finds MixMusic still
// playing a while after, and pauses it, as a focus lost does, and has the
// driver let the DAC go once the stream stops. It does so as a call
// comes, once: music the user plays during the call plays. Nothing plays
// again by itself: a focus gained does that, as after a call that took
// it. Android 12 and later tell each change of the mode; before, the
// watch looks at it every callGrace. Everything runs on the main thread.
internal object UsbCalls {
    private val main = Handler(Looper.getMainLooper())
    private var watching = false
    private var listener: Any? = null
    private var due = false
    private var last = AudioManager.MODE_NORMAL

    private val look = object : Runnable {
        override fun run() {
            if (!watching) return
            seen(mode())
            main.postDelayed(this, callGrace)
        }
    }

    // start watches while a DAC is claimed, stop once none is.
    fun start() = main.post { startNow() }

    fun stop() = main.post { stopNow() }

    private fun startNow() {
        if (watching) return
        watching = true
        last = AudioManager.MODE_NORMAL
        val am = Native.context.getSystemService(AudioManager::class.java) ?: return
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            val l = AudioManager.OnModeChangedListener { mode -> seen(mode) }
            am.addOnModeChangedListener({ r -> main.post(r) }, l)
            listener = l
            seen(am.mode)
        } else {
            main.post(look)
        }
    }

    private fun stopNow() {
        if (!watching) return
        watching = false
        due = false
        main.removeCallbacks(look)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            (listener as? AudioManager.OnModeChangedListener)?.let { l ->
                Native.context.getSystemService(AudioManager::class.java)?.removeOnModeChangedListener(l)
            }
        }
        listener = null
    }

    // seen looks at the mode again callGrace after it became a call's.
    private fun seen(mode: Int) {
        val was = last
        last = mode
        if (!watching || due || pausesForCall(was, true) || !pausesForCall(mode, true)) return
        due = true
        main.postDelayed({
            due = false
            if (watching && pausesForCall(mode(), PlaybackSession.current?.playingNow == true)) {
                PlaybackSession.current?.tell(Command.COMMAND_PAUSE)
                UsbDacs.focusLost()
            }
        }, callGrace)
    }

    private fun mode(): Int = Native.context.getSystemService(AudioManager::class.java)?.mode ?: AudioManager.MODE_NORMAL
}
