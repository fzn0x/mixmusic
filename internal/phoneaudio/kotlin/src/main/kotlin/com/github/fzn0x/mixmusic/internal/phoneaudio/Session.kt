package com.github.fzn0x.mixmusic.internal.phoneaudio

import android.app.Activity
import android.app.Application
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ServiceInfo
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.drawable.Icon
import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioManager
import android.media.MediaMetadata
import android.media.session.MediaSession
import android.media.session.PlaybackState
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.Process
import android.os.PowerManager
import android.os.SystemClock
import android.util.Log
import dev.mygo.Native
import dev.mygo.NativeCloser
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicLong
import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds

// The media session of Android phones and tablets: a MediaSession, which
// the notification, the lock screen, Quick Settings, headphones and
// Bluetooth reach, in a service of media playback that stays in the
// foreground while music plays, so that the system lets it play with the
// screen off, with a partial wake lock, and for a while after, or while a
// track waits for the network (Stay.kt). It holds the audio focus while music
// plays: other apps' sound ducks it, as the system does by itself, or pauses
// it, and a call's pauses it until the call ends. Unplugged headphones
// (ACTION_AUDIO_BECOMING_NOISY) pause it. Everything runs on the main
// thread, as MediaSession wants: the methods post there.

fun makeSession(): Session = PlaybackSession()

private const val TAG = "MixMusic"
private const val CHANNEL = "playback"
private const val NOTIFICATION = 1

/** What the session's controls, and the keys of headphones and cars, may ask. */
private const val ACTIONS =
    PlaybackState.ACTION_PLAY or PlaybackState.ACTION_PAUSE or PlaybackState.ACTION_PLAY_PAUSE or
        PlaybackState.ACTION_SKIP_TO_NEXT or PlaybackState.ACTION_SKIP_TO_PREVIOUS or
        PlaybackState.ACTION_SEEK_TO or PlaybackState.ACTION_STOP

internal class PlaybackSession : Session {
    private val main = Handler(Looper.getMainLooper())
    private val ctx: Context = Native.context
    private val asks = ConcurrentHashMap<Long, (Command, Duration) -> Unit>()
    private val nextAsk = AtomicLong()

    // The main thread's alone.
    private var session: MediaSession? = null
    @Volatile private var playing = false

    // playingNow tells whether music plays, as shown last, from any
    // thread: a USB DAC no music plays to goes back to Android as MixMusic
    // is left.
    internal val playingNow: Boolean get() = playing

    // stay is why MixMusic stays in the foreground, as shown last, and stays
    // whether it still does: not once it stayed for as long as stay has it.
    @Volatile private var stay = Stay.NONE
    @Volatile private var stays = false
    private val leave = Runnable {
        stays = false
        stayAwake(false)
        // A track that waits shows as paused from now on: MixMusic no longer
        // plays it on by itself, and a press on Play stays for it again.
        if (stay == Stay.WAITING) last?.let { showNow(it) }
        PlaybackService.leave()
        if (left) endLater()
    }

    // left tells that the user swiped MixMusic away from Recent Apps while
    // it stayed to play, and that no screen of it showed since. It ends then
    // STAY_LEFT after it left the foreground, at endAt, unless music plays
    // again or a screen shows (#1776). endAt counts the phone's sleep too,
    // in which nothing of an app runs, and lookAt, when it looks next whether
    // that is due, the time awake alone.
    private var left = false
    private var endAt = 0L
    private var lookAt = 0L
    private val endLeft = Runnable {
        val late = SystemClock.uptimeMillis() - lookAt
        if (endsLeft(endAt, SystemClock.elapsedRealtime(), late)) PlaybackService.quit(ctx) else lookLater()
    }

    private fun endLater() {
        endAt = SystemClock.elapsedRealtime() + STAY_LEFT
        lookLater()
    }

    private fun lookLater() {
        main.removeCallbacks(endLeft)
        lookAt = SystemClock.uptimeMillis() + LEFT_LOOK
        main.postAtTime(endLeft, lookAt)
    }

    // leftToPlay takes in that the user swiped MixMusic away while it stays
    // to play.
    internal fun leftToPlay() {
        left = true
    }

    // playsOn tells, from any thread, whether MixMusic stays to play, or to
    // play on once the network answers: swiping the app away from Recent Apps
    // leaves it then, and a call that took no audio focus pauses it
    // (UsbCalls).
    internal val playsOn: Boolean get() = stays && stay.playsOn
    private var resumeOnGain = false
    private var focus: AudioFocusRequest? = null
    private var noisy: BroadcastReceiver? = null
    private var wake: PowerManager.WakeLock? = null
    private var cover = ByteArray(0)
    private var coverBitmap: Bitmap? = null
    // last is what it shows, and lastAt when it came, on the clock of
    // SystemClock.elapsedRealtime.
    private var last: NowPlaying? = null
    private var lastAt = 0L

    // words are what the controls say besides what plays, which Go tells
    // before it shows anything, and again as the app's language changes.
    private var words = Words(channel = "", previous = "", play = "", pause = "", next = "", like = "", unlike = "")

    // seen has a track that waits, or plays with its service refused, stay
    // in the foreground again once MixMusic is on the screen, where Android
    // lets it: the player tells nothing new then. And MixMusic is no longer
    // left once a screen of it shows.
    private val seen = object : Application.ActivityLifecycleCallbacks {
        override fun onActivityCreated(activity: Activity, state: Bundle?) {}
        override fun onActivityStarted(activity: Activity) {
            left = false
            main.removeCallbacks(endLeft)
        }
        override fun onActivityResumed(activity: Activity) = stayAgain()
        override fun onActivityPaused(activity: Activity) {}
        override fun onActivityStopped(activity: Activity) {}
        override fun onActivitySaveInstanceState(activity: Activity, state: Bundle) {}
        override fun onActivityDestroyed(activity: Activity) {}
    }

    init {
        main.post {
            val s = MediaSession(ctx, "MixMusic")
            s.setCallback(object : MediaSession.Callback() {
                override fun onPlay() = tell(Command.COMMAND_PLAY)
                override fun onPause() = tell(Command.COMMAND_PAUSE)
                override fun onSkipToNext() = tell(Command.COMMAND_NEXT)
                override fun onSkipToPrevious() = tell(Command.COMMAND_PREVIOUS)
                override fun onStop() = tell(Command.COMMAND_PAUSE)
                override fun onSeekTo(pos: Long) = tell(Command.COMMAND_SEEK, pos.milliseconds)
                override fun onCustomAction(action: String, extras: Bundle?) {
                    if (action == Command.COMMAND_LIKE.value) tell(Command.COMMAND_LIKE)
                }
            }, main)
            launchIntent()?.let { s.setSessionActivity(it) }
            session = s
            current = this
            (ctx.applicationContext as? Application)?.registerActivityLifecycleCallbacks(seen)
        }
    }

    override fun listen(ask: (Command, Duration) -> Unit): AutoCloseable {
        val id = nextAsk.getAndIncrement()
        asks[id] = ask
        return NativeCloser { asks.remove(id) }
    }

    internal fun tell(command: Command, position: Duration = Duration.ZERO) {
        // The player has nothing new to show of a track it still has waiting.
        if (command == Command.COMMAND_PLAY) main.post { stayAgain() }
        for (f in asks.values) f(command, position)
    }

    // stayAgain stays in the foreground anew for a track that plays, or waits
    // to, once MixMusic left it, or Android refused it.
    private fun stayAgain() {
        val info = last ?: return
        if (!stay.playsOn || stays && PlaybackService.inForeground) return
        stay = Stay.NONE
        showNow(info)
    }

    override fun setWords(words: Words) {
        main.post {
            if (words == this.words) return@post
            this.words = words
            val nm = ctx.getSystemService(NotificationManager::class.java)
            if (nm?.getNotificationChannel(CHANNEL) != null) nameChannel(nm)
            last?.let {
                session?.setPlaybackState(state(it, playsOn))
                PlaybackService.renew(ctx, notification(it, playsOn), playsOn)
            }
        }
    }

    override fun show(info: NowPlaying) {
        main.post { showNow(info) }
    }

    private fun showNow(info: NowPlaying) {
        val s = session ?: return
        if (!info.cover.contentEquals(cover)) {
            cover = info.cover
            coverBitmap = decode(info.cover)
        }
        val meta = MediaMetadata.Builder()
            .putString(MediaMetadata.METADATA_KEY_TITLE, info.title)
            .putString(MediaMetadata.METADATA_KEY_ARTIST, info.artists.joinToString(", "))
            .putString(MediaMetadata.METADATA_KEY_ALBUM, info.album)
            .putLong(MediaMetadata.METADATA_KEY_DURATION, info.duration.inWholeMilliseconds)
        // Android's media controls show the display title before the title,
        // which scrobblers, cars and headphones read with the artist: those
        // get the track's own, not a new one at each line (#1814). With a
        // display title, Android's description of the track, which its output
        // switcher shows, takes the display texts alone: the artists and the
        // album go there too.
        if (info.line.isNotEmpty()) {
            meta.putString(MediaMetadata.METADATA_KEY_DISPLAY_TITLE, info.line)
                .putString(MediaMetadata.METADATA_KEY_DISPLAY_SUBTITLE, info.artists.joinToString(", "))
                .putString(MediaMetadata.METADATA_KEY_DISPLAY_DESCRIPTION, info.album)
        }
        coverBitmap?.let { meta.putBitmap(MediaMetadata.METADATA_KEY_ALBUM_ART, it) }
        s.setMetadata(meta.build())
        val next = stayFor(info.playing, info.waiting, resumeOnGain)
        if (next != stay) {
            main.removeCallbacks(leave)
            // Paused, it leaves the foreground only after a while: one track
            // ends, or breaks off, a moment before the next loads, and
            // Android 12 and later let no app in the background come back to
            // it. Paused after it left, it stays out.
            stay = next
            stays = stays || next.playsOn
            if (next.playsOn) main.removeCallbacks(endLeft)
            stayAwake(stays && next != Stay.HELD)
            if (stays) next.leavesAfter?.let { main.postDelayed(leave, it) }
        }
        val on = playsOn
        val onlyLike = last?.let { onlyLike(it, info) } ?: false
        last = info
        lastAt = SystemClock.elapsedRealtime()
        s.setPlaybackState(state(info, on))
        s.isActive = true
        playing = info.playing
        if (playing) holdFocus()
        hearNoisy(on)
        val n = notification(info, on)
        if (onlyLike) PlaybackService.renew(ctx, n, on) else PlaybackService.show(ctx, n, on)
    }

    // onlyLike tells whether nothing but the like of was changed in info, and
    // where the track is, which the player tells anew, a little off, as it
    // pauses.
    private fun onlyLike(was: NowPlaying, info: NowPlaying): Boolean =
        was.liked != info.liked && was.cover.contentEquals(info.cover) &&
            was == info.copy(liked = was.liked, cover = was.cover, position = was.position)

    // state is the session's state of info, which came at lastAt, playing on
    // or not.
    private fun state(info: NowPlaying, on: Boolean): PlaybackState {
        val rate = if (info.rate > 0) info.rate.toFloat() else 1f
        val b = PlaybackState.Builder()
            .setActions(ACTIONS)
            .setState(
                // A track that waits for the network shows as playing, at no
                // speed: STATE_BUFFERING would leave Android 13's controls,
                // and headphones' key, no way to pause it.
                if (on) PlaybackState.STATE_PLAYING else PlaybackState.STATE_PAUSED,
                info.position.inWholeMilliseconds,
                if (info.playing) rate else 0f,
                lastAt,
            )
        // The heart of Android 13's controls, and of the watches and cars that
        // show what the session offers (#1922).
        if (info.likeable) {
            b.addCustomAction(
                PlaybackState.CustomAction.Builder(Command.COMMAND_LIKE.value, likeName(info), likeIcon(info)).build(),
            )
        }
        return b.build()
    }

    // likeName is what a press on the heart does, for TalkBack. A custom
    // action takes no empty name.
    private fun likeName(info: NowPlaying): String =
        (if (info.liked) words.unlike else words.like).ifEmpty { "MixMusic" }

    private fun likeIcon(info: NowPlaying): Int = if (info.liked) R.drawable.ic_liked else R.drawable.ic_like

    override fun clear() {
        main.post { clearNow() }
    }

    private fun clearNow() {
        playing = false
        stay = Stay.NONE
        stays = false
        main.removeCallbacks(leave)
        main.removeCallbacks(endLeft)
        resumeOnGain = false
        last = null
        session?.let {
            it.isActive = false
            // Android keeps what an inactive session showed last: the
            // engine's song, still playing, while Spotify's app plays the
            // next one. The actions stay: headphones' keys reach MixMusic
            // by them alone, and drive a Spotify device's song too.
            it.setPlaybackState(
                PlaybackState.Builder()
                    .setActions(ACTIONS)
                    .setState(PlaybackState.STATE_NONE, PlaybackState.PLAYBACK_POSITION_UNKNOWN, 0f)
                    .build(),
            )
            it.setMetadata(null)
        }
        hearNoisy(false)
        stayAwake(false)
        dropFocus()
        PlaybackService.hide(ctx)
    }

    // end releases the session on the main thread at once, as the app's
    // process ends with the swipe away of its task (PlaybackService).
    internal fun end() {
        asks.clear()
        clearNow()
        session?.release()
        session = null
        (ctx.applicationContext as? Application)?.unregisterActivityLifecycleCallbacks(seen)
        if (current === this) current = null
    }

    override fun close() {
        asks.clear()
        main.post { end() }
    }

    // The audio focus: another app's sound pauses music for good, or for a
    // while, as a call's, after which it plays again; one that may duck it
    // does, as Android does by itself (setWillPauseWhenDucked false).
    private fun holdFocus() {
        if (focus != null) return
        val am = ctx.getSystemService(AudioManager::class.java) ?: return
        val req = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN)
            .setAudioAttributes(
                AudioAttributes.Builder()
                    .setUsage(AudioAttributes.USAGE_MEDIA)
                    .setContentType(AudioAttributes.CONTENT_TYPE_MUSIC)
                    .build(),
            )
            .setWillPauseWhenDucked(false)
            .setOnAudioFocusChangeListener({ change -> focusChanged(change) }, main)
            .build()
        if (am.requestAudioFocus(req) == AudioManager.AUDIOFOCUS_REQUEST_GRANTED) {
            focus = req
        }
    }

    private fun dropFocus() {
        val req = focus ?: return
        focus = null
        ctx.getSystemService(AudioManager::class.java)?.abandonAudioFocusRequest(req)
    }

    private fun focusChanged(change: Int) {
        when (change) {
            AudioManager.AUDIOFOCUS_LOSS -> {
                resumeOnGain = false
                dropFocus()
                // What a call paused no longer plays on: it leaves the
                // foreground as any other pause does.
                if (stay == Stay.HELD) last?.let { showNow(it) }
                tell(Command.COMMAND_PAUSE)
                UsbDacs.focusLost()
            }
            AudioManager.AUDIOFOCUS_LOSS_TRANSIENT -> {
                resumeOnGain = stay.playsOn
                tell(Command.COMMAND_PAUSE)
                UsbDacs.focusLost()
            }
            AudioManager.AUDIOFOCUS_GAIN -> {
                if (resumeOnGain) {
                    resumeOnGain = false
                    tell(Command.COMMAND_PLAY)
                }
            }
        }
    }

    private fun hearNoisy(on: Boolean) {
        if (on == (noisy != null)) return
        if (on) {
            val r = object : BroadcastReceiver() {
                override fun onReceive(c: Context, i: Intent) {
                    // Not while MixMusic's driver holds a USB DAC: taking it
                    // from Android may send this, and the driver's own
                    // stream pauses the music as the DAC is unplugged
                    // (#1209).
                    if (i.action == AudioManager.ACTION_AUDIO_BECOMING_NOISY && UsbDacs.claimed.get() == 0) {
                        tell(Command.COMMAND_PAUSE)
                    }
                }
            }
            val filter = IntentFilter(AudioManager.ACTION_AUDIO_BECOMING_NOISY)
            if (Build.VERSION.SDK_INT >= 33) {
                ctx.registerReceiver(r, filter, Context.RECEIVER_NOT_EXPORTED)
            } else {
                ctx.registerReceiver(r, filter)
            }
            noisy = r
        } else {
            ctx.unregisterReceiver(noisy)
            noisy = null
        }
    }

    // The CPU stays awake while music plays, with the screen off: the
    // service in the foreground keeps the process, not the CPU.
    private fun stayAwake(on: Boolean) {
        if (wake == null) {
            val pm = ctx.getSystemService(PowerManager::class.java) ?: return
            wake = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "MixMusic:playback").apply { setReferenceCounted(false) }
        }
        val w = wake ?: return
        if (on && !w.isHeld) w.acquire()
        if (!on && w.isHeld) w.release()
    }

    private fun launchIntent(): PendingIntent? {
        val i = ctx.packageManager.getLaunchIntentForPackage(ctx.packageName) ?: return null
        return PendingIntent.getActivity(ctx, 0, i, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    }

    // nameChannel makes the notification's channel, or, where there is one,
    // as MixMusic made it the last time it ran, gives it its name in the
    // app's language: Android takes the name of a channel made again under
    // its ID, and keeps what the user set for it. It takes no empty name.
    private fun nameChannel(nm: NotificationManager) {
        val name = words.channel.ifEmpty { "MixMusic" }
        if (nm.getNotificationChannel(CHANNEL)?.name?.toString() == name) return
        nm.createNotificationChannel(NotificationChannel(CHANNEL, name, NotificationManager.IMPORTANCE_LOW))
    }

    // The notification of the media session, whose controls Android 13 and
    // later take from the session's state, and older ones from its actions.
    private fun notification(info: NowPlaying, plays: Boolean): Notification {
        ctx.getSystemService(NotificationManager::class.java)?.let { nameChannel(it) }
        val action = { icon: Int, title: String, command: Command ->
            Notification.Action.Builder(Icon.createWithResource(ctx, icon), title, PlaybackService.intent(ctx, command)).build()
        }
        val b = Notification.Builder(ctx, CHANNEL)
            // A silhouette, which Android tints in the status bar and the
            // notification, where the launcher's coloured icon washed out
            // (#1073).
            .setSmallIcon(R.drawable.ic_stat_mixmusic)
            .setContentTitle(info.line.ifEmpty { info.title })
            .setContentText(info.artists.joinToString(", "))
            .setVisibility(Notification.VISIBILITY_PUBLIC)
            .setOngoing(plays)
            .addAction(action(android.R.drawable.ic_media_previous, words.previous, Command.COMMAND_PREVIOUS))
            .addAction(
                if (plays) {
                    action(android.R.drawable.ic_media_pause, words.pause, Command.COMMAND_PAUSE)
                } else {
                    action(android.R.drawable.ic_media_play, words.play, Command.COMMAND_PLAY)
                },
            )
            .addAction(action(android.R.drawable.ic_media_next, words.next, Command.COMMAND_NEXT))
        // The heart, once the notification is opened up: closed, it has the
        // room of the three before it (#1922).
        if (info.likeable) b.addAction(action(likeIcon(info), likeName(info), Command.COMMAND_LIKE))
        b.setStyle(
            Notification.MediaStyle()
                .setMediaSession(session?.sessionToken)
                .setShowActionsInCompactView(0, 1, 2),
        )
        coverBitmap?.let { b.setLargeIcon(it) }
        launchIntent()?.let { b.setContentIntent(it) }
        return b.build()
    }

    companion object {
        // The session the service's notification actions reach.
        @Volatile internal var current: PlaybackSession? = null
    }
}

// decode makes a bitmap of a cover, at most 512 pixels a side, as the
// notification and the lock screen show it.
private fun decode(data: ByteArray): Bitmap? {
    if (data.isEmpty()) return null
    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    BitmapFactory.decodeByteArray(data, 0, data.size, bounds)
    var sample = 1
    while (bounds.outWidth / (sample * 2) >= 512 && bounds.outHeight / (sample * 2) >= 512) sample *= 2
    return BitmapFactory.decodeByteArray(data, 0, data.size, BitmapFactory.Options().apply { inSampleSize = sample })
}

// The service of media playback, in the foreground while music plays, and a
// while after (Stay.kt), with the session's notification, which stays,
// dismissable, while it's paused.
// The notification's actions on Android 12 and older come here.
class PlaybackService : Service() {
    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        intent?.getStringExtra(EXTRA_COMMAND)?.let { value ->
            Command.entries.firstOrNull { it.value == value }?.let { PlaybackSession.current?.tell(it) }
        }
        // A start of startForegroundService must reach startForeground,
        // or Android ends the app: so does each, then leaves the foreground
        // at once if it was to leave it meanwhile.
        val n = notification
        if (n != null) {
            try {
                if (Build.VERSION.SDK_INT >= 29) {
                    startForeground(NOTIFICATION, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK)
                } else {
                    startForeground(NOTIFICATION, n)
                }
                if (!foreground) detach(this)
            } catch (e: RuntimeException) {
                // As a start from the background, which Android 12 and later
                // refuse to most: the music plays on while the app is seen.
                // What it shows next tries again, as once MixMusic is seen
                // (stayAgain).
                foreground = false
                Log.w(TAG, "mixmusic: the playback service can't stay in the foreground: $e")
            }
        }
        instance = this
        return START_NOT_STICKY
    }

    // The user swiped the app away from Recent Apps. While music plays,
    // the notification is what the swipe leaves running, as it always did,
    // until a while after the music stops (STAY_LEFT). Paused or stopped,
    // nothing is left to keep, and MixMusic ends at once (quit).
    override fun onTaskRemoved(rootIntent: Intent?) {
        super.onTaskRemoved(rootIntent)
        val session = PlaybackSession.current
        if (session?.playsOn == true) {
            session.leftToPlay()
            return
        }
        stopSelf()
        quit(this)
    }

    override fun onDestroy() {
        if (instance === this) instance = null
        super.onDestroy()
    }

    companion object {
        private const val EXTRA_COMMAND = "command"
        @Volatile private var instance: PlaybackService? = null
        @Volatile private var notification: Notification? = null
        @Volatile private var foreground = false

        /** Whether the service is in the foreground, or on its way there. */
        internal val inForeground: Boolean get() = foreground

        fun intent(ctx: Context, command: Command): PendingIntent {
            val i = Intent(ctx, PlaybackService::class.java).putExtra(EXTRA_COMMAND, command.value)
            return PendingIntent.getService(ctx, command.ordinal + 1, i, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        }

        // show shows n, in the foreground from the start of playing on, until
        // leave, after which it's a notification the user may dismiss.
        fun show(ctx: Context, n: Notification, plays: Boolean) {
            notification = n
            if (plays && (!foreground || instance == null)) {
                foreground = true
                try {
                    ctx.startForegroundService(Intent(ctx, PlaybackService::class.java))
                    return
                } catch (e: RuntimeException) {
                    // What it shows next tries again, as once MixMusic is
                    // seen, and Android lets it (stayAgain).
                    foreground = false
                    Log.w(TAG, "mixmusic: the playback service can't start: $e")
                }
            }
            ctx.getSystemService(NotificationManager::class.java)?.notify(NOTIFICATION, n)
        }

        // renew shows n in place of the notification there, as its heart or
        // its words alone changed: one the user dismissed, paused, stays away
        // (#1922).
        fun renew(ctx: Context, n: Notification, plays: Boolean) {
            val nm = ctx.getSystemService(NotificationManager::class.java)
            if (!plays && nm?.activeNotifications?.none { it.id == NOTIFICATION } == true) {
                notification = n
                return
            }
            show(ctx, n, plays)
        }

        // leave takes the service out of the foreground, leaving its
        // notification.
        fun leave() {
            foreground = false
            instance?.let { detach(it) }
        }

        // detach takes s out of the foreground, leaving its notification,
        // which stays as Android ends the service: Android 8 and later end
        // one of an app in the background within minutes.
        private fun detach(s: Service) = s.stopForeground(Service.STOP_FOREGROUND_DETACH)

        // quit ends MixMusic, which the user swiped away: the session and the
        // notification, and the process, as the app's state was saved as it
        // went to the background (App.saveAsSuspended), and the queue as
        // it moved on since, so that the next start is a fresh one and not
        // the last screen again (#1242). A USB DAC MixMusic's driver still
        // holds, for the next track, or for the second a paused stream plays
        // silence, goes back to Android first, the stream stopped, half a
        // second at most: what doesn't, the next start gives back (#1209).
        fun quit(ctx: Context) {
            val session = PlaybackSession.current
            if (session != null) session.end() else hide(ctx)
            if (UsbDacs.claimed.get() > 0) UsbDacs.quitNow()
            Process.killProcess(Process.myPid())
        }

        // hide ends the service and takes its notification away.
        fun hide(ctx: Context) {
            notification = null
            foreground = false
            instance?.let {
                if (Build.VERSION.SDK_INT >= 33) {
                    it.stopForeground(Service.STOP_FOREGROUND_REMOVE)
                } else {
                    @Suppress("DEPRECATION")
                    it.stopForeground(true)
                }
                it.stopSelf()
            }
            ctx.getSystemService(NotificationManager::class.java)?.cancel(NOTIFICATION)
        }
    }
}
