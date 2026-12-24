package com.github.fzn0x.mixmusic.internal.phoneaudio

import android.media.AudioManager
import android.os.Build
import android.os.Handler
import android.os.HandlerThread
import android.os.Looper
import dev.mygo.Native

// UsbCalls watches AudioManager's mode while MixMusic's own driver holds a
// USB DAC (#1209): a call that comes with no audio focus lost, as some
// phones send none with a USB device plugged in, finds MixMusic still
// playing a while after, or waiting to play on, and pauses it, as a focus
// lost does, and has the driver let the DAC go once the stream stops. Only
// a call that comes as the watch runs does (CallWatch): music the user
// plays during a call plays. Nothing plays again by itself: a focus gained
// does that, as after a call that took it. Android 12 and later tell each
// change of the mode; before, the watch reads it every callGrace. It runs
// on a thread of its own, as the mode is AudioManager's to tell, over
// binder; only the pause goes to the main thread.
internal object UsbCalls {
    private val main = Handler(Looper.getMainLooper())
    private val worker: Handler by lazy { Handler(HandlerThread("mixmusic-usb-calls").apply { start() }.looper) }
    private val watch = CallWatch()
    private var watching = false
    private var listener: Any? = null

    private val poll = object : Runnable {
        override fun run() {
            if (!watching) return
            seen(mode())
            worker.postDelayed(this, callGrace)
        }
    }

    private val look = Runnable {
        if (watching && watch.look(mode(), PlaybackSession.current?.playsOn == true)) {
            main.post {
                PlaybackSession.current?.tell(Command.COMMAND_PAUSE)
                UsbDacs.focusLost()
            }
        }
    }

    // start watches while a DAC is claimed, stop once none is.
    fun start() {
        worker.post { startNow() }
    }

    fun stop() {
        worker.post { stopNow() }
    }

    private fun startNow() {
        if (watching) return
        val am = Native.context.getSystemService(AudioManager::class.java) ?: return
        watching = true
        watch.start(am.mode)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            val l = AudioManager.OnModeChangedListener { mode -> seen(mode) }
            am.addOnModeChangedListener({ r -> worker.post(r) }, l)
            listener = l
        } else {
            worker.postDelayed(poll, callGrace)
        }
    }

    private fun stopNow() {
        if (!watching) return
        watching = false
        worker.removeCallbacks(poll)
        worker.removeCallbacks(look)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            (listener as? AudioManager.OnModeChangedListener)?.let { l ->
                Native.context.getSystemService(AudioManager::class.java)?.removeOnModeChangedListener(l)
            }
        }
        listener = null
    }

    // seen looks at the mode again callGrace after a call came with it.
    private fun seen(mode: Int) {
        if (watching && watch.seen(mode)) worker.postDelayed(look, callGrace)
    }

    private fun mode(): Int = Native.context.getSystemService(AudioManager::class.java)?.mode ?: AudioManager.MODE_NORMAL
}
