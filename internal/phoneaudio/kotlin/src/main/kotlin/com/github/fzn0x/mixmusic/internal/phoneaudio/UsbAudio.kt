package com.github.fzn0x.mixmusic.internal.phoneaudio

import android.app.Activity
import android.app.Application
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.hardware.usb.UsbConstants
import android.hardware.usb.UsbDevice
import android.hardware.usb.UsbDeviceConnection
import android.hardware.usb.UsbInterface
import android.hardware.usb.UsbManager
import android.media.AudioDeviceInfo
import android.media.AudioManager
import android.os.Build
import android.os.Bundle
import android.os.PowerManager
import android.os.SystemClock
import android.provider.Settings
import dev.mygo.Native
import dev.mygo.NativeCloser
import dev.mygo.NativeUnsupportedException
import java.util.UUID
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.atomic.AtomicInteger
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlin.coroutines.resume

// The USB DACs of Android phones and tablets, as MixMusic's own driver
// plays to them (#1209), where Android can't send the sound to them
// bit-perfect: Android's USB host lists them, asks the user to allow
// MixMusic to use one, and opens it. Java has no isochronous transfers, so
// Go sends the DAC's packets itself, through usbfs, on the file descriptor
// of the connection Open returns; nothing here transfers on it.
//
// Open opens the DAC alone, and the connection's Claim claims each of its
// audio interfaces with force: Android detaches its own driver,
// snd-usb-audio, from them, so Android's audio no longer plays to the
// DAC. Go reads the DAC, and asks which driver has each interface, before
// the claim. Release releases them, which has Android's driver take them
// again, and Close closes the connection, after Go asked again which
// driver has each. Android connects its driver to each interface as it's
// released, and snd-usb-audio binds on the AudioControl interface,
// passing over the streaming ones still claimed: so the streaming
// interfaces go first and AudioControl last, or Android's sound card of
// the DAC has no playback until it's plugged in again.

fun makeUSB(): USB = UsbHost()

// audioControl and streaming are the subclasses of the audio interfaces
// that control a function and that carry its audio (AUDIOCONTROL,
// AUDIOSTREAMING), and protocolV2 and protocolV3 the protocols of those of
// Audio 2.0 and 3.0 (IP_VERSION_02_00, IP_VERSION_03_00): UsbConstants
// names none.
private const val audioControl = 1
private const val streaming = 2
private const val protocolV2 = 0x20
private const val protocolV3 = 0x30

private class UsbHost : USB {
    override fun devices(): List<DAC> = manager().deviceList.values.mapNotNull(::dacOf).sortedBy { it.path }

    override suspend fun allow(id: String) {
        val m = manager()
        val device = find(m, id) ?: throw PhoneaudioException(PhoneaudioError.GONE, "no USB DAC $id")
        if (m.hasPermission(device)) return
        ask(m, device)
        // The broadcast's extras aren't trusted: Android's own answer is.
        val now = find(m, id) ?: throw PhoneaudioException(PhoneaudioError.GONE, "no USB DAC $id")
        if (!m.hasPermission(now)) throw PhoneaudioException(PhoneaudioError.USB_REFUSED, "MixMusic isn't allowed to use $id")
    }

    override fun level(): Long = Build.VERSION.SDK_INT.toLong()

    // screenOn is the screen's state as the watch of the screen keeps it,
    // with no call to Android's power service: the stream asks it each
    // second as it plays (watchIdle).
    override fun screenOn(): Boolean = UsbDacs.screen ?: interactive()

    override fun boot(): Long =
        runCatching { Settings.Global.getInt(Native.context.contentResolver, Settings.Global.BOOT_COUNT, 0) }.getOrDefault(0).toLong()

    override fun mediaVolume(): Volume {
        val am = Native.context.getSystemService(AudioManager::class.java) ?: return Volume(1, 1, 0.0, false)
        val index = am.getStreamVolume(AudioManager.STREAM_MUSIC)
        val max = am.getStreamMaxVolume(AudioManager.STREAM_MUSIC)
        var db = 0.0
        var hasDB = false
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            runCatching { am.getStreamVolumeDb(AudioManager.STREAM_MUSIC, index, AudioDeviceInfo.TYPE_USB_HEADSET) }
                .getOrNull()?.let {
                    if (it.isFinite()) {
                        db = it.toDouble()
                        hasDB = true
                    }
                }
        }
        return Volume(index.toLong(), max.toLong(), db, hasDB)
    }

    // watchMediaVolume hears Android's broadcast of a volume changed, which
    // every stream's volume sends; Go reads the media volume again.
    override fun watchMediaVolume(changed: () -> Unit): AutoCloseable {
        val context = Native.context
        val r = object : BroadcastReceiver() {
            override fun onReceive(c: Context, intent: Intent) = changed()
        }
        context.registerReceiver(r, IntentFilter(volumeChanged), Context.RECEIVER_NOT_EXPORTED)
        return NativeCloser { runCatching { context.unregisterReceiver(r) } }
    }

    override fun watchFocus(lost: () -> Unit): AutoCloseable = UsbDacs.watchFocus(lost)

    // watchIdle has the driver let a DAC go that no music plays to as the
    // screen goes off, and as MixMusic's activity stops, as it's left for
    // another app or the home screen, not for a rotation: a phone may freeze
    // a paused app seconds after, with the DAC claimed. The swipe away of
    // MixMusic's task calls it too, quitting (PlaybackService.onTaskRemoved).
    override fun watchIdle(idle: (Boolean, Boolean) -> Boolean): AutoCloseable {
        val context = Native.context
        val sub = UsbDacs.watchIdle(idle)
        val screen = object : BroadcastReceiver() {
            override fun onReceive(c: Context, intent: Intent) {
                val on = intent.action == Intent.ACTION_SCREEN_ON
                UsbDacs.screen = on
                if (!on) UsbDacs.idleSoon()
            }
        }
        UsbDacs.screen = interactive()
        val filter = IntentFilter(Intent.ACTION_SCREEN_OFF).apply { addAction(Intent.ACTION_SCREEN_ON) }
        context.registerReceiver(screen, filter, Context.RECEIVER_NOT_EXPORTED)
        val app = context.applicationContext as? Application
        val left = object : Application.ActivityLifecycleCallbacks {
            override fun onActivityStopped(activity: Activity) {
                if (!activity.isChangingConfigurations) UsbDacs.idleSoon()
            }
            override fun onActivityCreated(activity: Activity, state: Bundle?) {}
            override fun onActivityStarted(activity: Activity) {}
            override fun onActivityResumed(activity: Activity) {}
            override fun onActivityPaused(activity: Activity) {}
            override fun onActivitySaveInstanceState(activity: Activity, state: Bundle) {}
            override fun onActivityDestroyed(activity: Activity) {}
        }
        app?.registerActivityLifecycleCallbacks(left)
        return NativeCloser {
            sub.close()
            UsbDacs.screen = null
            runCatching { context.unregisterReceiver(screen) }
            app?.unregisterActivityLifecycleCallbacks(left)
        }
    }

    override fun open(id: String): USBConnection {
        val m = manager()
        val device = find(m, id) ?: throw PhoneaudioException(PhoneaudioError.GONE, "no USB DAC $id")
        if (!m.hasPermission(device)) throw PhoneaudioException(PhoneaudioError.USB_REFUSED, "MixMusic isn't allowed to use $id")
        val c = m.openDevice(device) ?: throw PhoneaudioException(PhoneaudioError.GONE, "UsbManager.openDevice: no connection to $id")
        return UsbDacConnection(c, device, id)
    }

    private fun manager(): UsbManager =
        Native.context.getSystemService(UsbManager::class.java) ?: throw NativeUnsupportedException()
}

// dacOf is the DAC d is, as Go takes it, or null for a device that plays
// no audio: one with no audio streaming interface whose isochronous
// endpoint sends to the device. Its version is the USB Audio Class of
// those interfaces, of any of its configurations: 2 where one follows
// Audio 2.0; else 1 where one follows Audio 1.0, whose protocol is 0, or
// one of no version, which Linux takes for Audio 1.0's, as QEMU's virtual
// DAC has; else 3, for Audio 3.0 alone, which the driver doesn't play.
private fun dacOf(d: UsbDevice): DAC? {
    val versions = mutableSetOf<Long>()
    for (i in 0 until d.interfaceCount) {
        val intf = d.getInterface(i)
        if (intf.interfaceClass != UsbConstants.USB_CLASS_AUDIO || intf.interfaceSubclass != streaming) continue
        for (e in 0 until intf.endpointCount) {
            val ep = intf.getEndpoint(e)
            if (ep.type == UsbConstants.USB_ENDPOINT_XFER_ISOC && ep.direction == UsbConstants.USB_DIR_OUT) {
                versions += when (intf.interfaceProtocol) {
                    protocolV2 -> 2L
                    protocolV3 -> 3L
                    else -> 1L
                }
            }
        }
    }
    val version = when {
        versions.isEmpty() -> return null
        2L in versions -> 2L
        1L in versions -> 1L
        else -> 3L
    }
    val name = nameOf(d)
    return DAC(
        id = "usb:$name",
        name = name,
        path = d.deviceName,
        version = version,
        allowed = runCatching { usbManager()?.hasPermission(d) ?: false }.getOrDefault(false),
        vendor = d.vendorId.toLong(),
        product = d.productId.toLong(),
    )
}

// interactive asks Android's power service whether the screen is on.
private fun interactive(): Boolean =
    runCatching { Native.context.getSystemService(PowerManager::class.java)?.isInteractive }.getOrNull() ?: true

// nameOf is the device's product name, as its descriptor tells it, or its
// vendor's and product's numbers where it tells none.
private fun nameOf(d: UsbDevice): String =
    d.productName?.trim()?.takeIf { it.isNotEmpty() } ?: "%04x:%04x".format(d.vendorId, d.productId)

private fun usbManager(): UsbManager? = Native.context.getSystemService(UsbManager::class.java)

// find returns the DAC of id plugged in now, or null.
private fun find(m: UsbManager, id: String): UsbDevice? =
    m.deviceList.values.firstOrNull { dacOf(it)?.id == id }

// ask asks the user to allow MixMusic to use device, in Android's own
// dialog, and returns once the user answered: Android tells it by sending
// the PendingIntent it is given, a broadcast to MixMusic alone, filled in
// with the device and the answer.
private suspend fun ask(m: UsbManager, device: UsbDevice) = suspendCancellableCoroutine<Unit> { cont ->
    val context = Native.context
    // Before Android 13 a receiver can't be kept from other apps
    // (RECEIVER_NOT_EXPORTED isn't known), so each question has an action
    // of its own, which no other app knows: none can answer it early, and
    // have MixMusic take a refusal for the user's.
    val action = context.packageName + ".USB_PERMISSION." + UUID.randomUUID()
    val receiver = object : BroadcastReceiver() {
        override fun onReceive(c: Context, intent: Intent) {
            val d: UsbDevice? = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                intent.getParcelableExtra(UsbManager.EXTRA_DEVICE, UsbDevice::class.java)
            } else {
                @Suppress("DEPRECATION")
                intent.getParcelableExtra(UsbManager.EXTRA_DEVICE)
            }
            // Some phones leave the device out: the answer is read back
            // from UsbManager anyway.
            if (d != null && d.deviceName != device.deviceName) return
            runCatching { context.unregisterReceiver(this) }
            if (cont.isActive) cont.resume(Unit)
        }
    }
    context.registerReceiver(receiver, IntentFilter(action), Context.RECEIVER_NOT_EXPORTED)
    cont.invokeOnCancellation { runCatching { context.unregisterReceiver(receiver) } }
    // Android fills the intent in, so it is mutable on Android 12 and
    // later, and explicit, to MixMusic's package, as Android 14 asks of a
    // mutable one.
    val flags = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) PendingIntent.FLAG_MUTABLE else 0
    val intent = PendingIntent.getBroadcast(context, 0, Intent(action).setPackage(context.packageName), flags)
    m.requestPermission(device, intent)
}

// volumeChanged is the action of Android's broadcast that a stream's
// volume changed (AudioManager.VOLUME_CHANGED_ACTION, which the SDK
// hides).
private const val volumeChanged = "android.media.VOLUME_CHANGED_ACTION"

// UsbDacs is what the media session (Session.kt) and the DACs MixMusic's
// driver holds share: how many are claimed, or being claimed, while
// Android's "becoming noisy", which taking a DAC from Android may send,
// pauses nothing, as an unplug ends the driver's own stream, which pauses
// it; and the watchers of the audio focus lost, which have the driver let
// the DAC go at once.
internal object UsbDacs {
    val claimed = AtomicInteger()
    private val focus = CopyOnWriteArrayList<() -> Unit>()
    private val idle = CopyOnWriteArrayList<(Boolean, Boolean) -> Boolean>()

    // screen is the screen's state, as its broadcasts told it last, null
    // while nothing watches them.
    @Volatile var screen: Boolean? = null

    fun focusLost() {
        for (w in focus) w()
    }

    fun watchFocus(lost: () -> Unit): AutoCloseable {
        focus += lost
        return NativeCloser { focus -= lost }
    }

    // quitNow has the driver let a DAC go that no music plays to, and
    // returns once it did, or within half a second, as Go answers: on the
    // main thread, as the task is swiped away, before the process ends,
    // music paused, as the session no longer runs in the foreground.
    fun quitNow() {
        for (w in idle) runCatching { w(false, true) }
    }

    // idleSoon has the driver let a DAC go that no music plays to, on a
    // thread of its own, from the main thread, as the screen goes off or
    // MixMusic is left: at once, or, a second into a pause, as MixMusic's
    // stream stops.
    fun idleSoon() {
        if (idle.isEmpty() || claimed.get() == 0) return
        val playing = PlaybackSession.current?.playingNow == true
        Thread({ for (w in idle) runCatching { w(playing, false) } }, "mixmusic-usb-idle").start()
    }

    fun watchIdle(f: (Boolean, Boolean) -> Boolean): AutoCloseable {
        idle += f
        return NativeCloser { idle -= f }
    }
}

// waitQuiet waits for Android to stop playing music, 350 ms at most, then
// 50 ms more, before the claim: Go closed MixMusic's own AudioTrack, and a
// phone rebooted when a DAC was claimed while Android's output still
// played on it.
private fun waitQuiet() {
    val am = Native.context.getSystemService(AudioManager::class.java) ?: return
    val end = SystemClock.elapsedRealtime() + 350
    while (am.isMusicActive && SystemClock.elapsedRealtime() < end) Thread.sleep(25)
    Thread.sleep(50)
}

// releaseClaimed releases the interfaces claimed on c, AudioControl last,
// as the streaming interfaces must be free as Android's driver binds on
// it. Their numbers don't tell which is which: on some DACs AudioControl
// isn't the lowest.
private fun releaseClaimed(c: UsbDeviceConnection, claimed: List<UsbInterface>) {
    for (intf in claimed.sortedBy { if (it.interfaceSubclass == audioControl) 1 else 0 }) {
        runCatching { c.releaseInterface(intf) }
    }
}

// UsbDacConnection is a DAC Open opened, whose file descriptor Go sends
// the DAC's packets through once claim claimed its audio interfaces.
private class UsbDacConnection(
    private val c: UsbDeviceConnection,
    private val device: UsbDevice,
    private val id: String,
) : USBConnection {
    private val claimed = mutableListOf<UsbInterface>()
    private var counted = false
    private var closed = false

    override fun fd(): Long = c.fileDescriptor.toLong()

    // claim claims each audio interface, AudioControl first, once Android
    // stopped playing music; where one is refused, it releases those it
    // claimed. getInterface lists each alt setting apart: an interface is
    // claimed once, by its number.
    @Synchronized
    override fun claim() {
        check(!closed) { "the connection to $id is closed" }
        if (!counted) {
            counted = true
            if (UsbDacs.claimed.incrementAndGet() == 1) UsbCalls.start()
        }
        waitQuiet()
        val audio = (0 until device.interfaceCount).map(device::getInterface)
            .filter { it.interfaceClass == UsbConstants.USB_CLASS_AUDIO }
            .sortedBy { if (it.interfaceSubclass == audioControl) 0 else 1 }
        try {
            for (intf in audio) {
                if (claimed.any { it.id == intf.id }) continue
                if (!c.claimInterface(intf, true)) {
                    throw IllegalStateException("UsbDeviceConnection.claimInterface: interface ${intf.id} of $id refused")
                }
                claimed += intf
            }
        } catch (e: Exception) {
            releaseNow()
            throw e
        }
    }

    // release releases each interface claimed, AudioControl last, which
    // has Android's driver take them again; the connection stays open.
    @Synchronized
    override fun release() = releaseNow()

    private fun releaseNow() {
        releaseClaimed(c, claimed)
        claimed.clear()
        if (counted) {
            counted = false
            if (UsbDacs.claimed.decrementAndGet() == 0) UsbCalls.stop()
        }
    }

    // close releases what is still claimed, and closes the connection: Go
    // has stopped using its file descriptor first.
    @Synchronized
    override fun close() {
        if (closed) return
        closed = true
        releaseNow()
        c.close()
    }
}
