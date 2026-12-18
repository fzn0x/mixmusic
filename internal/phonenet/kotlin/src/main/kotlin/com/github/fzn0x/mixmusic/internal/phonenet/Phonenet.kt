package com.github.fzn0x.mixmusic.internal.phonenet

import android.content.Context
import android.net.Uri
import android.net.wifi.WifiManager
import android.os.Handler
import android.os.Looper
import android.webkit.CookieManager
import dev.mygo.*
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException
import kotlinx.coroutines.suspendCancellableCoroutine

// The implementation of package phonenet on Android: Wi-Fi's multicast lock,
// which the app's CHANGE_WIFI_MULTICAST_STATE permission lets it take.
// Bonjour is iOS's: Android browses with Go's own mDNS, under the lock.
// And the cookies of MyGo's web views, which CookieManager keeps (#1398).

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

fun makeWebCookies(): WebCookies = ProcessWebCookies()

// The cookies of MyGo's web views: an android.webkit.WebView keeps them in
// CookieManager, the one of the app's process. Its calls run on the main
// thread, where the web views' own do.
private class ProcessWebCookies : WebCookies {
    override suspend fun header(url: String): String = onMain {
        CookieManager.getInstance().getCookie(url) ?: ""
    }

    // CookieManager removes no site's cookies alone, and getCookie tells a
    // cookie's name, not the domain it was set for: each is set again,
    // expired, host-only and for the host and each domain above it, down
    // to two labels, as "youtube.com". Secure, so that __Secure- and
    // __Host- cookies take it.
    override suspend fun forget(origins: List<String>) = onMain {
        val manager = CookieManager.getInstance()
        for (origin in origins) {
            val host = Uri.parse(origin).host ?: continue
            val jar = manager.getCookie(origin) ?: continue
            val labels = host.split('.')
            val domains = (0..labels.size - 2).map { "." + labels.drop(it).joinToString(".") }
            for (entry in jar.split(';')) {
                val name = entry.substringBefore('=').trim()
                if (name.isEmpty()) continue
                val gone = "$name=; Expires=Thu, 01 Jan 1970 00:00:00 GMT; Max-Age=0; Path=/; Secure"
                manager.setCookie(origin, gone)
                for (domain in domains) manager.setCookie(origin, "$gone; Domain=$domain")
            }
        }
        manager.flush()
    }
}

// onMain runs body on the main thread and returns what it returns.
private suspend fun <T> onMain(body: () -> T): T = suspendCancellableCoroutine { k ->
    Handler(Looper.getMainLooper()).post {
        try {
            k.resume(body())
        } catch (e: Throwable) {
            k.resumeWithException(e)
        }
    }
}
