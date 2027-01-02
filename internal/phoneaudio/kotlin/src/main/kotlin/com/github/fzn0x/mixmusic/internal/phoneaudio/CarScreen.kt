package com.github.fzn0x.mixmusic.internal.phoneaudio

import android.content.Context
import android.content.pm.ApplicationInfo
import android.media.MediaDescription
import android.media.browse.MediaBrowser
import android.media.session.MediaSession
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.Process
import android.service.media.MediaBrowserService
import android.util.Log
import dev.mygo.HostImpl
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.util.concurrent.Executors
import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds

// What a car's screen shows of MixMusic, in Android Auto (#1919): the media
// session, which the car controls, and a media browser service, which
// lists the tracks after the one that plays and those played last, each a
// tap plays. The car may connect while MixMusic isn't running: the session
// is the process's, made by whichever comes first, the service or the
// player, and what the car asks meanwhile waits for the player, which
// starts with no window (HostImpl.startHeadless). The lists the player
// showed last are kept in a file, for a car that connects before it shows
// new ones, and for Android's media controls after a restart, which show
// the track played last from the service's recent root (Android 11 and
// later).

private const val TAG = "MixMusic"

/** The browse tree's roots and its two lists. */
private const val ROOT = "root"
private const val RECENT_ROOT = "recent-root"
private const val UP_NEXT = "up-next"
private const val RECENT = "recent"

/** How long a list the car asks for before the player shows one waits. */
private const val LIST_WAIT = 15_000L

/**
 * The apps that may list what MixMusic offers, besides the system's own:
 * Android Auto, and Google's assistant, which starts playing by voice.
 * The service checks that a package is the caller's (isValidPackage).
 */
private val CALLERS = setOf(
    "com.google.android.projection.gearhead",
    "com.google.android.googlequicksearchbox",
    "com.google.android.carassistant",
)

/**
 * The process's media session and what the car's screen lists, on the
 * main thread alone.
 */
internal object CarMedia {
    private val main = Handler(Looper.getMainLooper())
    private val disk = Executors.newSingleThreadExecutor()
    private var session: MediaSession? = null

    // browse is what the player showed last, or what the file kept, or
    // null before either.
    private var browse: Browse? = null
    private var loaded = false

    // waiting are the lists the car asked for before the player showed
    // any, answered once it does, or once LIST_WAIT passed.
    private val waiting = mutableListOf<Pair<String, MediaBrowserService.Result<MutableList<MediaBrowser.MediaItem>>>>()

    // pending is what the car asked before the player listened: the last
    // command, and the last item chosen.
    private var pendingCommand: Pair<Command, Duration>? = null
    private var pendingItem: String? = null

    @Volatile internal var service: CarBrowserService? = null

    /**
     * The session, made the first time, with actions that reach the player:
     * of the application's context, which outlives the service or the
     * player that asked first.
     */
    fun session(ctx: Context): MediaSession {
        session?.let { return it }
        val app = ctx.applicationContext
        val s = MediaSession(app, "MixMusic")
        s.setCallback(object : MediaSession.Callback() {
            override fun onPlay() = command(app, Command.COMMAND_PLAY)
            override fun onPause() = command(app, Command.COMMAND_PAUSE)
            override fun onSkipToNext() = command(app, Command.COMMAND_NEXT)
            override fun onSkipToPrevious() = command(app, Command.COMMAND_PREVIOUS)
            override fun onStop() = command(app, Command.COMMAND_PAUSE)
            override fun onSeekTo(pos: Long) = command(app, Command.COMMAND_SEEK, pos.milliseconds)
            override fun onSkipToQueueItem(id: Long) {
                val b = known(app) ?: return
                b.upNext.getOrNull(id.toInt())?.let { item(app, it.id) }
            }
            override fun onPlayFromMediaId(mediaId: String?, extras: Bundle?) {
                if (!mediaId.isNullOrEmpty()) item(app, mediaId)
            }
        }, main)
        known(app)?.let { queue(s, it) }
        session = s
        return s
    }

    /** Releases the session, as MixMusic ends. */
    fun release() {
        session?.release()
        session = null
    }

    // command passes on what the controls ask to the player, or keeps it
    // for the player, which starts.
    private fun command(ctx: Context, c: Command, position: Duration = Duration.ZERO) {
        val s = PlaybackSession.current
        if (s != null && s.heard()) {
            s.tell(c, position)
            return
        }
        pendingCommand = c to position
        start(ctx)
    }

    // item plays the item id, a BrowseItem's, as the car chose it.
    private fun item(ctx: Context, id: String) {
        val s = PlaybackSession.current
        if (s != null && s.playsItems()) {
            s.choose(id)
            return
        }
        pendingItem = id
        start(ctx)
    }

    /** What the car asked before the player listened, once: a command. */
    fun takeCommand(): Pair<Command, Duration>? = pendingCommand.also { pendingCommand = null }

    /** What the car asked before the player listened, once: an item. */
    fun takeItem(): String? = pendingItem.also { pendingItem = null }

    /** Starts MixMusic's Go with no window, if it isn't running. */
    fun start(ctx: Context) {
        try {
            HostImpl.startHeadless(ctx.applicationContext)
        } catch (e: RuntimeException) {
            Log.w(TAG, "mixmusic: starting for the car's screen: $e")
        }
    }

    /** Shows b on the car's screen, and keeps it. */
    fun show(ctx: Context, b: Browse) {
        if (b == browse) return
        browse = b
        loaded = true
        session?.let { queue(it, b) }
        val text = encode(b).toString()
        val file = file(ctx)
        disk.execute {
            try {
                val tmp = File(file.path + ".tmp")
                tmp.writeText(text)
                if (!tmp.renameTo(file)) Log.w(TAG, "mixmusic: keeping the car's lists: rename failed")
            } catch (e: Exception) {
                Log.w(TAG, "mixmusic: keeping the car's lists: $e")
            }
        }
        answerWaiting(ctx)
        service?.let {
            it.notifyChildrenChanged(ROOT)
            it.notifyChildrenChanged(UP_NEXT)
            it.notifyChildrenChanged(RECENT)
        }
    }

    // queue shows the tracks after the one that plays as the session's
    // queue, which the car's Up next button lists: each by its index.
    private fun queue(s: MediaSession, b: Browse) {
        s.setQueueTitle(b.upNextName)
        s.setQueue(b.upNext.mapIndexed { i, it -> MediaSession.QueueItem(describe(it), i.toLong()) })
    }

    /** What the player showed last, or the file kept, or null. */
    fun known(ctx: Context): Browse? {
        if (!loaded) {
            loaded = true
            browse = try {
                file(ctx).takeIf { it.exists() }?.let { decode(JSONObject(it.readText())) }
            } catch (e: Exception) {
                Log.w(TAG, "mixmusic: reading the car's lists: $e")
                null
            }
        }
        return browse
    }

    /** The lists under parent, or null for none known yet. */
    fun children(ctx: Context, parent: String): MutableList<MediaBrowser.MediaItem>? {
        val b = known(ctx) ?: return null
        return when (parent) {
            ROOT -> mutableListOf(folder(UP_NEXT, b.upNextName), folder(RECENT, b.recentName))
            UP_NEXT -> b.upNext.map(::playable).toMutableList()
            RECENT -> b.recent.map(::playable).toMutableList()
            RECENT_ROOT -> b.recent.take(1).map(::playable).toMutableList()
            else -> mutableListOf()
        }
    }

    /** Waits for the player's lists to answer result, for LIST_WAIT at most. */
    fun wait(parent: String, result: MediaBrowserService.Result<MutableList<MediaBrowser.MediaItem>>) {
        result.detach()
        val entry = parent to result
        waiting.add(entry)
        main.postDelayed({
            if (waiting.remove(entry)) result.sendResult(mutableListOf())
        }, LIST_WAIT)
    }

    private fun answerWaiting(ctx: Context) {
        val all = waiting.toList()
        waiting.clear()
        for ((parent, result) in all) result.sendResult(children(ctx, parent) ?: mutableListOf())
    }

    private fun file(ctx: Context) = File(ctx.noBackupFilesDir, "carscreen.json")

    private fun folder(id: String, title: String) = MediaBrowser.MediaItem(
        MediaDescription.Builder().setMediaId(id).setTitle(title).build(),
        MediaBrowser.MediaItem.FLAG_BROWSABLE,
    )

    private fun playable(it: BrowseItem) = MediaBrowser.MediaItem(describe(it), MediaBrowser.MediaItem.FLAG_PLAYABLE)

    private fun describe(it: BrowseItem): MediaDescription = MediaDescription.Builder()
        .setMediaId(it.id)
        .setTitle(it.title)
        .setSubtitle(it.artists.joinToString(", "))
        .setDescription(it.album)
        .build()
}

// encode and decode keep a Browse in the file.
internal fun encode(b: Browse): JSONObject {
    val items = { list: List<BrowseItem> ->
        JSONArray().also { a ->
            for (it in list) {
                a.put(JSONObject().put("id", it.id).put("title", it.title).put("album", it.album).put("artists", JSONArray(it.artists)))
            }
        }
    }
    return JSONObject()
        .put("upNextName", b.upNextName).put("upNext", items(b.upNext))
        .put("recentName", b.recentName).put("recent", items(b.recent))
}

internal fun decode(o: JSONObject): Browse {
    val items = { a: JSONArray? ->
        (0 until (a?.length() ?: 0)).map { i ->
            val it = a!!.getJSONObject(i)
            val artists = it.optJSONArray("artists")
            BrowseItem(
                id = it.getString("id"),
                title = it.optString("title"),
                artists = (0 until (artists?.length() ?: 0)).map { j -> artists!!.getString(j) },
                album = it.optString("album"),
            )
        }
    }
    return Browse(
        upNextName = o.optString("upNextName"),
        upNext = items(o.optJSONArray("upNext")),
        recentName = o.optString("recentName"),
        recent = items(o.optJSONArray("recent")),
    )
}

/**
 * The media browser service Android Auto finds MixMusic by, and lists its
 * tracks through: it hands the car the session, which plays, and answers
 * what it browses. Android's media controls ask its recent root after a
 * restart, for the track played last. Only the system and the apps of
 * CALLERS may browse.
 */
class CarBrowserService : MediaBrowserService() {
    override fun onCreate() {
        super.onCreate()
        sessionToken = CarMedia.session(this).sessionToken
        CarMedia.service = this
    }

    override fun onDestroy() {
        if (CarMedia.service === this) CarMedia.service = null
        super.onDestroy()
    }

    override fun onGetRoot(clientPackageName: String, clientUid: Int, rootHints: Bundle?): BrowserRoot? {
        if (!allowed(clientPackageName, clientUid)) return null
        if (rootHints?.getBoolean(BrowserRoot.EXTRA_RECENT) == true) {
            // Android's media controls, after a restart: the track played
            // last, as the file kept it, with MixMusic still closed.
            return if (CarMedia.known(this)?.recent?.isNotEmpty() == true) BrowserRoot(RECENT_ROOT, null) else null
        }
        // A car: MixMusic starts, and shows its lists anew.
        CarMedia.start(this)
        return BrowserRoot(ROOT, null)
    }

    override fun onLoadChildren(parentId: String, result: Result<MutableList<MediaBrowser.MediaItem>>) {
        val items = CarMedia.children(this, parentId)
        if (items != null) result.sendResult(items) else CarMedia.wait(parentId, result)
    }

    private fun allowed(pkg: String, uid: Int): Boolean {
        if (uid == Process.myUid() || uid == Process.SYSTEM_UID || pkg in CALLERS) return true
        return try {
            val info = packageManager.getApplicationInfo(pkg, 0)
            info.flags and ApplicationInfo.FLAG_SYSTEM != 0
        } catch (e: Exception) {
            false
        }
    }
}
