package com.github.fzn0x.mixmusic.internal.phonenet

import android.app.Activity
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.net.wifi.WifiManager
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.WindowInsets
import android.webkit.CookieManager
import android.webkit.WebView
import android.webkit.WebViewClient
import android.window.OnBackInvokedCallback
import android.window.OnBackInvokedDispatcher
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

fun makeSignInPage(): SignInPage = ActivitySignInPage()

// A sign-in page in SignInActivity, which the app's Activity starts for its
// result: done is RESULT_OK.
private class ActivitySignInPage : SignInPage {
    override suspend fun open(url: String, done: String): Boolean = suspendCancellableCoroutine { k ->
        Handler(Looper.getMainLooper()).post {
            val intent = Intent(Native.context, SignInActivity::class.java)
                .putExtra(SignInActivity.URL, url)
                .putExtra(SignInActivity.DONE, done)
            try {
                PluginHost.startForResult(intent) { code, _ ->
                    if (k.isActive) k.resume(code == Activity.RESULT_OK)
                }
            } catch (e: Exception) {
                if (k.isActive) k.resumeWithException(e)
            }
        }
        k.invokeOnCancellation { Handler(Looper.getMainLooper()).post { SignInActivity.shown?.finish() } }
    }
}

/**
 * A site's sign-in page in a plain web view, with JavaScript and DOM storage
 * alone, as a browser's: MyGo's web window adds its bridge and a script to
 * every page, and Google's sign-in refuses such a page. It finishes with
 * RESULT_OK once a page whose URL begins with its DONE has loaded, its
 * cookies flushed; back goes back a page, or leaves it.
 */
class SignInActivity : Activity() {
    private var web: WebView? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val url = intent.getStringExtra(URL)
        val done = intent.getStringExtra(DONE).orEmpty()
        if (url == null || done.isEmpty()) {
            setResult(RESULT_CANCELED)
            finish()
            return
        }
        val view = WebView(this)
        view.settings.javaScriptEnabled = true
        view.settings.domStorageEnabled = true
        view.webViewClient = object : WebViewClient() {
            override fun onPageFinished(v: WebView, at: String?) {
                if (at != null && at.startsWith(done) && !isFinishing) {
                    CookieManager.getInstance().flush()
                    setResult(RESULT_OK)
                    finish()
                }
            }
        }
        // Android 15 draws the app under the system's bars and the
        // keyboard: the page keeps clear of them.
        view.setOnApplyWindowInsetsListener { v, insets ->
            if (Build.VERSION.SDK_INT >= 30) {
                val i = insets.getInsets(WindowInsets.Type.systemBars() or WindowInsets.Type.ime() or WindowInsets.Type.displayCutout())
                v.setPadding(i.left, i.top, i.right, i.bottom)
            } else {
                @Suppress("DEPRECATION")
                v.setPadding(insets.systemWindowInsetLeft, insets.systemWindowInsetTop, insets.systemWindowInsetRight, insets.systemWindowInsetBottom)
            }
            insets
        }
        setContentView(view)
        web = view
        shown = this
        if (Build.VERSION.SDK_INT >= 33) {
            onBackInvokedDispatcher.registerOnBackInvokedCallback(OnBackInvokedDispatcher.PRIORITY_DEFAULT, OnBackInvokedCallback { back() })
        }
        view.loadUrl(url)
    }

    @Deprecated("Deprecated in Java")
    override fun onBackPressed() = back()

    private fun back() {
        val v = web
        if (v != null && v.canGoBack()) {
            v.goBack()
        } else {
            setResult(RESULT_CANCELED)
            finish()
        }
    }

    override fun onDestroy() {
        if (shown === this) shown = null
        web?.destroy()
        web = null
        super.onDestroy()
    }

    companion object {
        const val URL = "url"
        const val DONE = "done"

        /** The page on screen, which the end of its wait closes. */
        var shown: SignInActivity? = null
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
