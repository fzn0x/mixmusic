package com.github.fzn0x.mixmusic.internal.phonenet

import android.content.Context
import android.net.wifi.WifiManager
import dev.mygo.*

// The implementation of package phonenet on Android: Wi-Fi's multicast lock,
// which the app's CHANGE_WIFI_MULTICAST_STATE permission lets it take.
// Bonjour is iOS's: Android browses with Go's own mDNS, under the lock.

fun makeMulticast(): Multicast = WifiMulticast()

fun makeBonjour(): Bonjour = throw NativeUnsupportedException()

private class WifiMulticast : Multicast {
    private val lock: WifiManager.MulticastLock? =
        (Native.context.applicationContext.getSystemService(Context.WIFI_SERVICE) as? WifiManager)
            ?.createMulticastLock("mixmusic")
            ?.apply { setReferenceCounted(false) }

    override fun acquire() {
        val l = lock ?: throw NativeUnsupportedException()
        if (!l.isHeld) l.acquire()
    }

    override fun release() {
        val l = lock ?: return
        if (l.isHeld) l.release()
    }
}
