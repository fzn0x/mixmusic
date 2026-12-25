package com.github.fzn0x.mixmusic.internal.discordphone

import android.content.Context
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.os.Build
import android.os.SystemClock
import android.util.Log
import dev.mygo.Native
import dev.mygo.NativeUnsupportedException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.asCoroutineDispatcher
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit

// The implementation of package discordphone on Android (#1151): Discord's
// Social SDK sets the status through the Discord app on the device, with no
// sign-in of MixMusic's, from SDK 1.10. Only builds that have the SDK carry
// it: build.gradle.kts adds the SDK's AAR, and the C shim over its C API
// (src/main/c), where MIXMUSIC_DISCORD_SDK names an unzipped SDK. The
// Kotlin reaches the SDK's Java by reflection and its C through the shim,
// so that it builds both ways: without the SDK, makePresence says it can't,
// and Go shows no Discord rows.

fun makePresence(): Presence {
    if (!sdkBuilt) throw NativeUnsupportedException()
    return SdkPresence()
}

/** Android's status needs no linked account, which only iOS's does. */
fun makeAccount(): Account = throw NativeUnsupportedException()

/** The SDK's class that the app gives its activity, which loads its library. */
private const val SDK_INIT = "com.discord.socialsdk.DiscordSocialSdkInit"

/** Whether the build has the SDK, and the shim that comes with it: its Java is in. Loads nothing. */
private val sdkBuilt: Boolean by lazy {
    try {
        Class.forName(SDK_INIT, false, SdkPresence::class.java.classLoader)
        true
    } catch (_: ClassNotFoundException) {
        false
    }
}

private const val TAG = "mixmusic"

/**
 * How long a Set waits for the Discord app's answer. Go gives a call 5 s,
 * of which waiting for its place after a burst of updates may take 4, and
 * waiting for a closing client's end, its turn, about 2: Go then stops
 * waiting first, and tries again at the next report.
 */
private const val ANSWER_MS = 4_000L

/** How long callbacks run after a status is cleared: what clears it goes out with them. */
private const val CLEARED_MS = 2_000L

/** How often callbacks run while a status shows: the SDK answers through them. */
private const val CALLBACKS_MS = 100L

/** How long Close waits for the client's end at most, within Go's 5 s. */
private const val CLOSE_MS = 4_000L

/**
 * The SDK, which every Presence shares: one thread makes each of its calls
 * and runs its callbacks, which it asks for often, though only while a
 * status shows or an answer is awaited.
 */
private object Sdk {
    /**
     * What the SDK binds to the Discord app's service from, and unbinds
     * from, all it asks of the activity it wants: one that never shows,
     * over a context of the app's, which lasts as long as its process.
     * Android unbinds what an activity bound once it's destroyed, as when
     * MixMusic is swiped away from the recent apps while music plays,
     * without telling the SDK, which would send to a connection that's
     * gone: the status stayed on the song it showed (#1698).
     *
     * Its context is its own, as an activity sets itself on the one it's
     * given. It's made on the main thread, as an activity must be.
     */
    private class Reach(context: Context) : android.app.Activity() {
        init {
            attachBaseContext(context)
        }
    }

    /** The Discord app's package, whose service the SDK binds to. */
    private const val DISCORD = "com.discord"

    val thread = Executors.newSingleThreadExecutor { Thread(it, "discord-sdk").apply { isDaemon = true } }.asCoroutineDispatcher()
    val scope = CoroutineScope(SupervisorJob() + thread)

    // The rest is the thread's.
    private var loaded = false
    /** The Presences whose status shows. */
    val showing = mutableSetOf<SdkPresence>()
    /** Until when callbacks run though no status shows, in uptime milliseconds. */
    private var until = 0L
    private var callbacks: Job? = null

    /** What the SDK reaches the Discord app through: the main thread's. */
    private var reach: Reach? = null

    /**
     * Loads the SDK's library, by its class's initializer, which the
     * Discord app's service needs loaded, and then the shim's, which
     * links to it, and gives the SDK its Reach, once.
     */
    suspend fun load() {
        if (loaded) return
        Class.forName(SDK_INIT, true, Sdk::class.java.classLoader)
        System.loadLibrary("discordphone")
        withContext(Dispatchers.Main) {
            if (reach == null) {
                val made = Reach(Native.context.createConfigurationContext(Configuration()))
                Class.forName(SDK_INIT).getMethod("setEngineActivity", android.app.Activity::class.java).invoke(null, made)
                reach = made
            }
        }
        loaded = true
    }

    /** Whether the Discord app is installed: the SDK's manifest lets MixMusic see it. */
    fun discordInstalled(): Boolean = try {
        val pm = Native.context.packageManager
        if (Build.VERSION.SDK_INT >= 33) {
            pm.getPackageInfo(DISCORD, PackageManager.PackageInfoFlags.of(0))
        } else {
            @Suppress("DEPRECATION")
            pm.getPackageInfo(DISCORD, 0)
        }
        true
    } catch (_: PackageManager.NameNotFoundException) {
        false
    }

    /**
     * Runs the SDK's callbacks every CALLBACKS_MS while a status shows, and
     * for ms at least: on the thread.
     */
    fun runCallbacks(ms: Long) {
        until = maxOf(until, SystemClock.uptimeMillis() + ms)
        if (callbacks?.isActive == true) return
        callbacks = scope.launch {
            while (showing.isNotEmpty() || SystemClock.uptimeMillis() < until) {
                SdkNative.runCallbacks()
                delay(CALLBACKS_MS)
            }
        }
    }
}

/**
 * A Presence of the SDK's: its client, made by its first Set, on the
 * application of the last, which Close ends.
 */
private class SdkPresence : Presence {
    // The SDK thread's.
    private var client = 0L
    private var appID = 0L
    private var closed = false

    /** Ends the client, which ends its status: on the SDK's thread. */
    private fun drop() {
        Sdk.showing.remove(this)
        val c = client
        client = 0L
        appID = 0L
        if (c != 0L) SdkNative.drop(c)
    }

    override suspend fun set(appID: String, a: Activity) {
        val id = appID.toULongOrNull()?.takeIf { it != 0uL }?.toLong()
            ?: throw IllegalArgumentException("not a Discord application ID: $appID")
        if (!Sdk.discordInstalled()) throw DiscordphoneException(DiscordphoneError.NO_DISCORD)
        withContext(Sdk.thread) {
            Sdk.load()
            check(!closed) { "the Discord status of this device was closed" }
            if (client == 0L) {
                client = SdkNative.create()
                if (client == 0L) throw OutOfMemoryError("Discord's Social SDK: no client")
            }
            if (id != this@SdkPresence.appID) {
                SdkNative.setApplicationId(client, id)
                this@SdkPresence.appID = id
            }
            val update = SdkNative.update(
                client, a.type.value.toInt(), a.name.toByteArray(), a.statusDisplay.value.toInt(),
                utf8(a.details), utf8(a.state), a.start, a.end,
                utf8(a.largeImage), utf8(a.largeText), utf8(a.smallImage), utf8(a.smallText),
                Array(a.buttons.size) { a.buttons[it].label.toByteArray() },
                Array(a.buttons.size) { a.buttons[it].url.toByteArray() },
            )
            if (update == 0L) throw OutOfMemoryError("Discord's Social SDK: no update")
            // A status that didn't show, refused, unanswered or given up
            // on as Go's call ended, ends its client when the client had
            // one up, which may be up still, and which the client's end
            // clears; the next Set makes a client again. A client with
            // none up stays, bound to a Discord app that may still be
            // starting, which answers the next Set sooner.
            val wasUp = this@SdkPresence in Sdk.showing
            var shown = false
            try {
                Sdk.runCallbacks(ANSWER_MS)
                val state = withTimeoutOrNull(ANSWER_MS) {
                    var s = SdkNative.state(update)
                    while (s == UPDATE_PENDING) {
                        delay(20)
                        s = SdkNative.state(update)
                    }
                    s
                }
                val message = SdkNative.message(update)?.toString(Charsets.UTF_8) ?: "no answer from the Discord app"
                when (state) {
                    UPDATE_DONE -> {
                        Sdk.showing.add(this@SdkPresence)
                        shown = true
                    }
                    UPDATE_FAILED -> throw IllegalStateException("Discord's Social SDK: $message")
                    else -> {
                        Log.i(TAG, "Discord's Social SDK: $message")
                        throw DiscordphoneException(DiscordphoneError.NO_DISCORD)
                    }
                }
            } finally {
                SdkNative.release(update)
                if (!shown && wasUp) drop()
            }
        }
    }

    override suspend fun clear() {
        if (!Sdk.discordInstalled()) throw DiscordphoneException(DiscordphoneError.NO_DISCORD)
        withContext(Sdk.thread) {
            if (client == 0L) return@withContext
            SdkNative.clear(client)
            Sdk.showing.remove(this@SdkPresence)
            Sdk.runCallbacks(CLEARED_MS)
        }
    }

    /** The SDK's notices, which build.gradle.kts puts among the app's assets. */
    override fun notices(): String =
        Native.context.assets.open("discordphone/License-Notices.txt").use { it.readBytes().toString(Charsets.UTF_8) }

    /**
     * Ends the client, after its status is cleared, on the SDK's thread,
     * and returns once it has ended, CLOSE_MS at most: Go's next call, of
     * any Presence, waits for it, so that this client's end can't follow,
     * and end, the next one's status.
     */
    override fun close() {
        val ended = CountDownLatch(1)
        Sdk.scope.launch {
            try {
                if (closed) return@launch
                closed = true
                if (client != 0L) {
                    Sdk.showing.remove(this@SdkPresence)
                    SdkNative.clear(client)
                    val end = SystemClock.uptimeMillis() + CLEARED_MS
                    while (SystemClock.uptimeMillis() < end) {
                        SdkNative.runCallbacks()
                        delay(CALLBACKS_MS)
                    }
                }
                drop()
            } finally {
                ended.countDown()
            }
        }
        ended.await(CLOSE_MS, TimeUnit.MILLISECONDS)
    }
}

/** A text as the SDK takes it, UTF-8, or null for one left unset. */
private fun utf8(s: String): ByteArray? = if (s.isEmpty()) null else s.toByteArray()

// The states of an update, as libdiscordphone.so tells them.
private const val UPDATE_PENDING = 0
private const val UPDATE_DONE = 1
private const val UPDATE_FAILED = 3

/**
 * The JNI of libdiscordphone.so (src/main/c/discordphone.c), over the SDK's
 * C API, in builds that have the SDK. Texts are UTF-8, and a client and an
 * update the shim's pointers.
 */
internal object SdkNative {
    @JvmStatic external fun create(): Long
    @JvmStatic external fun drop(client: Long)
    @JvmStatic external fun setApplicationId(client: Long, id: Long)
    @JvmStatic external fun clear(client: Long)
    @JvmStatic external fun runCallbacks()
    @JvmStatic external fun update(
        client: Long, type: Int, name: ByteArray, display: Int, details: ByteArray?, state: ByteArray?,
        start: Long, end: Long, largeImage: ByteArray?, largeText: ByteArray?, smallImage: ByteArray?,
        smallText: ByteArray?, labels: Array<ByteArray>, urls: Array<ByteArray>,
    ): Long
    @JvmStatic external fun state(update: Long): Int
    @JvmStatic external fun message(update: Long): ByteArray?
    @JvmStatic external fun release(update: Long)
}
