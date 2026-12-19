package com.github.fzn0x.mixmusic.internal.phonenet

import android.app.Activity
import android.app.Application
import android.app.Dialog
import android.content.Context
import android.net.Uri
import android.net.wifi.WifiManager
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.ViewGroup
import android.view.WindowInsets
import android.view.WindowManager
import android.webkit.CookieManager
import android.webkit.WebView
import android.webkit.WebViewClient
import dev.mygo.*
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException
import kotlinx.coroutines.suspendCancellableCoroutine

// The implementation of package phonenet on Android: Wi-Fi's multicast lock,
// which the app's CHANGE_WIFI_MULTICAST_STATE permission lets it take.
// Bonjour is iOS's: Android browses with Go's own mDNS, under the lock.
// And the cookies of MyGo's web views, which CookieManager keeps, and a
// sign-in page in a plain web view, whose cookies it keeps too (#1398).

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

fun makeSignInPage(): SignInPage = DialogSignInPage()

// A sign-in page in a dialog over the app's Activity, the whole screen. An
// Activity of its own would close as MyGo's, which is singleTask, comes
// back to the front by its icon or a notification, as when the user goes
// for a code in another app.
private class DialogSignInPage : SignInPage {
    override suspend fun open(url: String, done: String): Boolean = suspendCancellableCoroutine { k ->
        val main = Handler(Looper.getMainLooper())
        var page: SignInDialog? = null
        main.post {
            if (!k.isActive) return@post
            val a = PluginHost.activity
            if (a == null || a.isFinishing || a.isDestroyed) {
                k.resume(false)
                return@post
            }
            val d = try {
                SignInDialog(a, url, done) { signed -> if (k.isActive) k.resume(signed) }
            } catch (e: Exception) {
                // No web view to make, as while the system updates it: the
                // sign-in fails, the app goes on.
                if (k.isActive) k.resumeWithException(e)
                return@post
            }
            page = d
            try {
                d.show()
            } catch (e: Exception) {
                // An Activity going: the sign-in fails, the app goes on, and
                // the dialog, never shown, keeps neither its callback, which
                // its onStart registered, nor its web view.
                if (k.isActive) k.resumeWithException(e)
                d.close()
            }
        }
        // After the post that shows it, on the same thread.
        k.invokeOnCancellation { main.post { page?.close() } }
    }
}

/**
 * A site's sign-in page in a plain web view, with JavaScript and DOM storage
 * alone, as a browser's: MyGo's web window adds its bridge and a script to
 * every page, and Google's sign-in refuses such a page. It ends with true
 * once a page whose URL begins with done has loaded, its cookies flushed,
 * and with false once the user leaves it: back goes back a page first.
 */
private class SignInDialog(
    private val activity: Activity,
    private val url: String,
    private val done: String,
    private val ended: (Boolean) -> Unit,
) : Dialog(activity, android.R.style.Theme_DeviceDefault_NoActionBar) {
    private val web = WebView(activity)
    private var signed = false
    private var over = false

    // The Activity going, as when the app is swiped away from Recents while
    // it plays, closes the page: its window would go without a dismiss, and
    // the sign-in wait for nothing. This comes in its onDestroy, before the
    // windows close.
    private val gone = object : Application.ActivityLifecycleCallbacks {
        override fun onActivityDestroyed(x: Activity) {
            if (x === activity) close()
        }
        override fun onActivityCreated(x: Activity, state: Bundle?) {}
        override fun onActivityStarted(x: Activity) {}
        override fun onActivityResumed(x: Activity) {}
        override fun onActivityPaused(x: Activity) {}
        override fun onActivityStopped(x: Activity) {}
        override fun onActivitySaveInstanceState(x: Activity, state: Bundle) {}
    }

    init {
        web.settings.javaScriptEnabled = true
        web.settings.domStorageEnabled = true
        web.webViewClient = object : WebViewClient() {
            override fun onPageFinished(v: WebView, at: String?) {
                if (!signed && at != null && at.startsWith(done)) {
                    signed = true
                    CookieManager.getInstance().flush()
                    close()
                }
            }
        }
        // The page keeps clear of the system's bars and the keyboard.
        web.setOnApplyWindowInsetsListener { v, insets ->
            if (Build.VERSION.SDK_INT >= 30) {
                val i = insets.getInsets(WindowInsets.Type.systemBars() or WindowInsets.Type.ime() or WindowInsets.Type.displayCutout())
                v.setPadding(i.left, i.top, i.right, i.bottom)
            } else {
                @Suppress("DEPRECATION")
                v.setPadding(insets.systemWindowInsetLeft, insets.systemWindowInsetTop, insets.systemWindowInsetRight, insets.systemWindowInsetBottom)
            }
            insets
        }
        setContentView(web)
        setOnDismissListener { end() }
    }

    /** Closes the page: dismissed while its window shows, else ended alone. */
    fun close() {
        if (isShowing && window?.decorView?.isAttachedToWindow == true) dismiss() else end()
    }

    /** Ends the page, once: its web view gone, the wait told. */
    private fun end() {
        if (over) return
        over = true
        activity.application.unregisterActivityLifecycleCallbacks(gone)
        web.destroy()
        ended(signed)
    }

    override fun onStart() {
        super.onStart()
        activity.application.registerActivityLifecycleCallbacks(gone)
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        window?.let { w ->
            w.setLayout(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
            if (Build.VERSION.SDK_INT >= 30) {
                w.setDecorFitsSystemWindows(false)
            } else {
                @Suppress("DEPRECATION")
                w.setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE)
            }
        }
        web.loadUrl(url)
    }

    // A dialog's back comes here on every Android, the predictive one too.
    @Deprecated("Deprecated in Java")
    override fun onBackPressed() {
        if (web.canGoBack()) web.goBack() else super.onBackPressed()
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
