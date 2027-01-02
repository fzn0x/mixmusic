package com.github.fzn0x.mixmusic.internal.phoneaudio

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.BitmapShader
import android.graphics.Canvas
import android.graphics.Matrix
import android.graphics.Paint
import android.graphics.Shader
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.util.AtomicFile
import android.util.Base64
import android.util.Log
import android.util.SizeF
import android.view.View
import android.widget.RemoteViews
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.util.concurrent.Executors

// The widget of Android's home screen (#1924): the song that plays, with its
// cover, previous, play and next, as the notification has them. The Session
// tells it what it shows (HomeWidget.show, rest and say), so it is drawn
// again only as the song, its cover, or play and pause change, and never by
// a clock. Its buttons come back as broadcasts to PlaybackWidget, which
// Android delivers to an app in any state, while it refuses an app in the
// background a service (Android 8 and later). Once nothing is loaded, or
// MixMusic no longer runs, it shows the last song, which Play opens MixMusic
// to play on. Everything runs on the main thread, but the file's writes.

private const val TAG = "MixMusic"
private const val NAME = "MixMusic"

/** A press on a button, with the command's value. */
private const val PRESS = "com.github.fzn0x.mixmusic.internal.phoneaudio.PRESS"
private const val COMMAND = "command"

/** The links that control the player (internal/app/controlcommands.go), and what opens them. */
private const val LINKS = "mixmusic://"
private const val ACTIVITY = "dev.mygo.MyGoActivity"

// COVER is how large the cover is at most, in pixels a side: 640 KB, where
// Android allows a widget one and a half screens of pixels, 2.3 MB on the
// smallest phone. ROUND is how much of it its corners take.
private const val COVER = 400
private const val ROUND = 0.08f

class PlaybackWidget : AppWidgetProvider() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != PRESS) {
            super.onReceive(context, intent)
            return
        }
        val value = intent.getStringExtra(COMMAND)
        Command.entries.firstOrNull { it.value == value }?.let { HomeWidget.press(context, it) }
    }

    // Android asks as a widget is placed, as the phone has started, and as
    // MixMusic was updated.
    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        HomeWidget.draw(context)
    }

    // From Android 12 on the launcher has every size, and takes the one that
    // fits by itself.
    override fun onAppWidgetOptionsChanged(context: Context, manager: AppWidgetManager, id: Int, options: Bundle) {
        if (Build.VERSION.SDK_INT < 31) HomeWidget.draw(context)
    }

    override fun onDisabled(context: Context) {
        val done = goAsync()
        HomeWidget.forget(context) { done.finish() }
    }
}

/** What the widget shows of a song: loaded while MixMusic has it, notKept in a private session. */
private data class Face(
    val title: String = "",
    val artist: String = "",
    val cover: Bitmap? = null,
    val plays: Boolean = false,
    val loaded: Boolean = false,
    val notKept: Boolean = false,
)

/** What the widget's file has: the last song, and what Play says, for TalkBack. */
private data class Kept(val title: String, val artist: String, val cover: Bitmap?, val play: String)

/** What the presses do. */
private class Taps(val card: PendingIntent?, val previous: PendingIntent, val play: PendingIntent, val next: PendingIntent)

// Form is how the widget is laid out: the smallest size, in dp, it is for,
// and whether it has room for the texts, and for previous and next. The
// later one goes first where several fit.
private enum class Form(val layout: Int, val width: Int, val height: Int, val texts: Boolean, val sides: Boolean) {
    PEG(R.layout.widget_strip, 110, 40, texts = false, sides = false),
    SHORT(R.layout.widget_strip, 180, 40, texts = true, sides = false),
    STRIP(R.layout.widget_strip, 250, 40, texts = true, sides = true),
    TALL(R.layout.widget_strip_tall, 250, 90, texts = true, sides = true),
    SQUARE(R.layout.widget_square, 110, 160, texts = true, sides = true),
}

// SIZES are the sizes Android 12 and later choose from: of those that fit,
// the nearest. So the square is there twice, or a wide one would be nearer
// to TALL.
private val SIZES = Form.entries.map { SizeF(it.width.toFloat(), it.height.toFloat()) to it } + (SizeF(250f, 160f) to Form.SQUARE)

internal object HomeWidget {
    // What it shows, null until something did since MixMusic started, and
    // the buttons' words, null until Go told them.
    private var face: Face? = null
    private var words: Words? = null

    // kept is what the file has, as far as is known, and round the last cover
    // with the square made of it.
    private var kept: Kept? = null
    private var round: Pair<Bitmap, Bitmap>? = null

    // The file is written here, one song after the other.
    private val io = Executors.newSingleThreadExecutor()

    /**
     * Shows what the notification shows, but never the line sung. A private
     * session's song goes, and leaves the buttons, once MixMusic no longer
     * stays in the foreground: from then on Android may end it without a word.
     */
    fun show(ctx: Context, info: NowPlaying, plays: Boolean, cover: Bitmap?, stays: Boolean) = take(
        ctx,
        if (info.notKept && !stays) {
            Face(loaded = true, notKept = true)
        } else {
            Face(info.title, info.artists.joinToString(", "), cover, plays, loaded = true, notKept = info.notKept)
        },
    )

    /** Shows the last song, with Play alone, as nothing is loaded any more. */
    fun rest(ctx: Context) {
        val f = face ?: return
        take(ctx, if (f.notKept) Face() else f.copy(plays = false, loaded = false))
    }

    /**
     * Takes the buttons' words, as MixMusic starts and as its language
     * changes. At the start it also draws anew a widget that an ended one left
     * playing, and deletes the file of one taken off while MixMusic was
     * stopped in Android's settings, which Android may tell no one.
     */
    fun say(ctx: Context, words: Words) {
        this.words = words
        if (!draw(ctx)) forget(ctx) {}
    }

    private fun take(ctx: Context, next: Face) {
        if (next == face) return
        face = next
        draw(ctx)
    }

    /** Does what a button asks. */
    fun press(ctx: Context, command: Command) {
        val session = PlaybackSession.current
        if (session != null) {
            session.tell(command)
            return
        }
        // Android ended MixMusic, and the widget still showed it loaded. It
        // opens, as from Play of a widget at rest: a tap on a widget lets its
        // receiver start an activity, for ten seconds.
        draw(ctx)
        if (command == Command.COMMAND_PAUSE) return
        try {
            ctx.startActivities(opened(ctx, command))
        } catch (e: RuntimeException) {
            Log.w(TAG, "mixmusic: the widget can't open MixMusic: $e")
        }
    }

    /** Draws every widget placed, and tells whether there is one. */
    fun draw(ctx: Context): Boolean {
        // A TV has no widgets, nor the manager.
        val manager = ctx.getSystemService(AppWidgetManager::class.java) ?: return false
        try {
            val ids = manager.getAppWidgetIds(ComponentName(ctx, PlaybackWidget::class.java))
            if (ids.isEmpty()) return false
            val f = face ?: read(ctx).also { face = it }
            keep(ctx, f)
            val cover = f.cover?.let { rounded(it) }
            val taps = Taps(
                card = launched(ctx),
                previous = pressed(ctx, Command.COMMAND_PREVIOUS),
                play = if (f.loaded) pressed(ctx, if (f.plays) Command.COMMAND_PAUSE else Command.COMMAND_PLAY) else linked(ctx),
                next = pressed(ctx, Command.COMMAND_NEXT),
            )
            if (Build.VERSION.SDK_INT >= 31) {
                // Each size has views of its own: Android marks them with it.
                manager.updateAppWidget(ids, RemoteViews(SIZES.associate { (size, form) -> size to views(ctx, f, cover, taps, form) }))
                return true
            }
            for (id in ids) {
                val o = manager.getAppWidgetOptions(id)
                val upright = form(o.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_WIDTH), o.getInt(AppWidgetManager.OPTION_APPWIDGET_MAX_HEIGHT))
                val sideways = form(o.getInt(AppWidgetManager.OPTION_APPWIDGET_MAX_WIDTH), o.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_HEIGHT))
                manager.updateAppWidget(id, RemoteViews(views(ctx, f, cover, taps, sideways), views(ctx, f, cover, taps, upright)))
            }
        } catch (e: RuntimeException) {
            Log.w(TAG, "mixmusic: the widget can't be drawn: $e")
        }
        return true
    }

    // form is the one for a size in dp, which some launchers don't tell.
    private fun form(width: Int, height: Int): Form = when {
        width <= 0 || height <= 0 -> Form.STRIP
        else -> Form.entries.lastOrNull { it.width <= width && it.height <= height } ?: Form.PEG
    }

    private fun views(ctx: Context, f: Face, cover: Bitmap?, taps: Taps, form: Form): RemoteViews =
        RemoteViews(ctx.packageName, form.layout).apply {
            val title = f.title.ifEmpty { NAME }
            setContentDescription(android.R.id.background, if (f.artist.isEmpty()) title else "$title, ${f.artist}")
            setOnClickPendingIntent(android.R.id.background, taps.card)
            if (cover != null) setImageViewBitmap(R.id.widget_cover, cover) else setImageViewResource(R.id.widget_cover, R.drawable.widget_mark)
            setViewVisibility(R.id.widget_texts, shown(form.texts))
            setTextViewText(R.id.widget_title, title)
            setTextViewText(R.id.widget_artist, f.artist)
            setViewVisibility(R.id.widget_artist, shown(f.artist.isNotEmpty()))
            setViewVisibility(R.id.widget_previous, shown(form.sides && f.loaded))
            setContentDescription(R.id.widget_previous, said(words?.previous))
            setOnClickPendingIntent(R.id.widget_previous, taps.previous)
            setImageViewResource(R.id.widget_play, if (f.plays) R.drawable.ic_widget_pause else R.drawable.ic_widget_play)
            setContentDescription(R.id.widget_play, said(if (f.plays) words?.pause else words?.play ?: kept?.play))
            setOnClickPendingIntent(R.id.widget_play, taps.play)
            setViewVisibility(R.id.widget_next, shown(form.sides && f.loaded))
            setContentDescription(R.id.widget_next, said(words?.next))
            setOnClickPendingIntent(R.id.widget_next, taps.next)
        }

    private fun shown(on: Boolean): Int = if (on) View.VISIBLE else View.GONE

    private fun said(word: String?): String = if (word.isNullOrEmpty()) NAME else word

    // pressed has PlaybackWidget do command, with MixMusic left where it is:
    // also once it was stopped in Android's settings, before Android 15,
    // which greys the widget then.
    private fun pressed(ctx: Context, command: Command): PendingIntent {
        val i = Intent(ctx, PlaybackWidget::class.java).setAction(PRESS).putExtra(COMMAND, command.value)
            .addFlags(Intent.FLAG_RECEIVER_FOREGROUND or Intent.FLAG_INCLUDE_STOPPED_PACKAGES)
        return PendingIntent.getBroadcast(ctx, command.ordinal + 1, i, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    }

    // opened opens MixMusic to do command: play plays on the queue it kept.
    // It opens as from its icon first, and then gets the link: Recent Apps
    // opens an app again as it was opened first, after a restart of the
    // phone too, and would play then with no one asking.
    private fun opened(ctx: Context, command: Command): Array<Intent> {
        val link = Intent(Intent.ACTION_VIEW, Uri.parse(LINKS + command.value)).setClassName(ctx, ACTIVITY)
        return listOfNotNull(ctx.packageManager.getLaunchIntentForPackage(ctx.packageName), link)
            .map { it.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK) }.toTypedArray()
    }

    private fun linked(ctx: Context): PendingIntent =
        PendingIntent.getActivities(ctx, 0, opened(ctx, Command.COMMAND_PLAY), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)

    // launched opens MixMusic, as the notification does.
    private fun launched(ctx: Context): PendingIntent? {
        val i = ctx.packageManager.getLaunchIntentForPackage(ctx.packageName) ?: return null
        return PendingIntent.getActivity(ctx, 0, i, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    }

    private fun rounded(cover: Bitmap): Bitmap =
        round?.takeIf { it.first === cover }?.second ?: square(cover, ROUND).also { round = cover to it }

    // keep writes the song for after a restart, as it changes and while a
    // widget is placed. A private session's leaves nothing of it.
    private fun keep(ctx: Context, f: Face) {
        val play = words?.play ?: kept?.play ?: ""
        val now = if (f.notKept) Kept("", "", null, play) else Kept(f.title, f.artist, f.cover, play)
        if (now == kept) return
        kept = now
        val file = file(ctx)
        io.execute { write(file, now) }
    }

    /** Deletes the file, as the last widget was taken off the home screen. */
    fun forget(ctx: Context, done: () -> Unit) {
        kept = null
        val file = file(ctx)
        io.execute {
            file.delete()
            done()
        }
    }

    // read is the last song, as the file has it, or none.
    private fun read(ctx: Context): Face = try {
        val o = JSONObject(String(file(ctx).readFully()))
        val jpeg = Base64.decode(o.optString("cover"), Base64.DEFAULT)
        val cover = if (jpeg.isEmpty()) null else BitmapFactory.decodeByteArray(jpeg, 0, jpeg.size)
        val k = Kept(o.optString("title"), o.optString("artist"), cover, o.optString("play"))
        kept = k
        Face(k.title, k.artist, k.cover)
    } catch (e: Exception) {
        // There is none yet, or it can't be read.
        Face()
    }
}

// file is out of the phone's backups, which take the app's other files.
private fun file(ctx: Context) = AtomicFile(File(ctx.noBackupFilesDir, "widget.json"))

private fun write(file: AtomicFile, k: Kept) {
    val o = JSONObject().put("title", k.title).put("artist", k.artist).put("play", k.play)
    k.cover?.let {
        val jpeg = ByteArrayOutputStream()
        square(it, 0f).compress(Bitmap.CompressFormat.JPEG, 85, jpeg)
        o.put("cover", Base64.encodeToString(jpeg.toByteArray(), Base64.NO_WRAP))
    }
    var out: FileOutputStream? = null
    try {
        out = file.startWrite()
        out.write(o.toString().toByteArray())
        file.finishWrite(out)
    } catch (e: IOException) {
        file.failWrite(out)
        Log.w(TAG, "mixmusic: keeping the widget's song: $e")
    }
}

// square is the middle of cover, which a video's still is wider than, at most
// COVER pixels a side, its corners rounded by round of it: an image in a
// widget has no corners of its own before Android 12.
private fun square(cover: Bitmap, round: Float): Bitmap {
    val from = minOf(cover.width, cover.height)
    val side = minOf(from, COVER)
    val scale = side.toFloat() / from
    val out = Bitmap.createBitmap(side, side, Bitmap.Config.ARGB_8888)
    val paint = Paint(Paint.ANTI_ALIAS_FLAG or Paint.FILTER_BITMAP_FLAG)
    paint.shader = BitmapShader(cover, Shader.TileMode.CLAMP, Shader.TileMode.CLAMP).apply {
        setLocalMatrix(
            Matrix().apply {
                setScale(scale, scale)
                postTranslate((side - cover.width * scale) / 2, (side - cover.height * scale) / 2)
            },
        )
    }
    Canvas(out).drawRoundRect(0f, 0f, side.toFloat(), side.toFloat(), side * round, side * round, paint)
    return out
}
