package com.github.fzn0x.mixmusic.internal.phonetv

import android.app.UiModeManager
import android.content.Context
import android.content.res.Configuration
import android.os.SystemClock
import android.view.KeyEvent
import android.view.Window
import dev.mygo.*

// The implementation of package phonetv on Android: whether the device is a
// TV, as its UI mode tells, and its remote's keys.

fun makeScreen(): Screen = UiModeScreen()

private class UiModeScreen : Screen {
    override fun television(): Boolean {
        val modes = Native.context.applicationContext.getSystemService(Context.UI_MODE_SERVICE) as? UiModeManager
            ?: throw NativeUnsupportedException()
        return modes.currentModeType == Configuration.UI_MODE_TYPE_TELEVISION
    }
}

fun makeRemote(): Remote = TvRemote()

// TvRemote runs on the main thread (//mygo:mainthread), as the activity's
// window wants.
private class TvRemote : Remote {
    override fun start() {
        val window = Native.activity?.window ?: throw NativeUnsupportedException()
        val inner = window.callback
        if (inner !is RemoteKeys) window.callback = RemoteKeys(inner)
    }

    override fun tab(back: Boolean) {
        val activity = Native.activity ?: return
        val now = SystemClock.uptimeMillis()
        val meta = if (back) KeyEvent.META_SHIFT_ON or KeyEvent.META_SHIFT_LEFT_ON else 0
        for (action in intArrayOf(KeyEvent.ACTION_DOWN, KeyEvent.ACTION_UP)) {
            activity.dispatchKeyEvent(KeyEvent(now, now, action, KeyEvent.KEYCODE_TAB, 0, meta))
        }
    }
}

// RemoteKeys passes the window's keys on, a remote's OK (DPAD_CENTER) and a
// game pad's A as Enter: MyGo names neither, so they pressed nothing.
private class RemoteKeys(private val inner: Window.Callback) : Window.Callback by inner {
    override fun dispatchKeyEvent(e: KeyEvent): Boolean = when (e.keyCode) {
        KeyEvent.KEYCODE_DPAD_CENTER, KeyEvent.KEYCODE_BUTTON_A -> inner.dispatchKeyEvent(
            KeyEvent(e.downTime, e.eventTime, e.action, KeyEvent.KEYCODE_ENTER, e.repeatCount, e.metaState,
                e.deviceId, e.scanCode, e.flags, e.source)
        )
        else -> inner.dispatchKeyEvent(e)
    }
}
