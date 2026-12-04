package com.github.fzn0x.mixmusic.internal.phonetv

import android.app.UiModeManager
import android.content.Context
import android.content.res.Configuration
import dev.mygo.*

// The implementation of package phonetv on Android: whether the device is a
// TV, as its UI mode tells.

fun makeScreen(): Screen = UiModeScreen()

private class UiModeScreen : Screen {
    override fun television(): Boolean {
        val modes = Native.context.applicationContext.getSystemService(Context.UI_MODE_SERVICE) as? UiModeManager
            ?: throw NativeUnsupportedException()
        return modes.currentModeType == Configuration.UI_MODE_TYPE_TELEVISION
    }
}
