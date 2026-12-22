package com.github.fzn0x.mixmusic.internal.phoneaudio

import android.annotation.TargetApi
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.hardware.usb.UsbManager
import android.media.AudioAttributes
import android.media.AudioDeviceCallback
import android.media.AudioDeviceInfo
import android.media.AudioFormat
import android.media.AudioManager
import android.media.AudioMixerAttributes
import android.media.AudioTimestamp
import android.media.AudioTrack
import android.os.Build
import android.os.Handler
import android.os.Looper
import dev.mygo.Native
import dev.mygo.NativeCloser
import dev.mygo.NativeUnsupportedException
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicLong

// The audio output of Android phones and tablets: an AudioTrack of float
// stereo, for music, which Go's stream writes its periods to from its own
// thread, waiting while the track holds Open's ahead.
//
// On Android 14 and later it plays to a USB DAC bit-perfect too (#1198):
// OpenDevice asks Android's mixer to play to the device in one of the
// formats the device lists (setPreferredMixerAttributes), and opens the
// track in exactly that format, which Go packs its samples into. Android
// tells when the device is unplugged, and Write then throws GONE.
//
// Elsewhere MixMusic's own driver plays to the DAC (#1209, UsbAudio.kt):
// WatchDevices tells when Android's USB host sees a DAC come or go too.

fun makeOutput(): Output = TrackOutput()

// media is what the track plays as, and what the mixer's format of a USB
// device is asked for: the same, as Android matches them.
private val media: AudioAttributes = AudioAttributes.Builder()
    .setUsage(AudioAttributes.USAGE_MEDIA)
    .setContentType(AudioAttributes.CONTENT_TYPE_MUSIC)
    .build()

private class TrackOutput : Output {
    @Volatile private var track: AudioTrack? = null
    @Volatile private var rate = 48000L
    // frame is the bytes of a frame the track takes.
    @Volatile private var frame = 8
    // usb is the USB device the track plays to, as OpenDevice opened it.
    @Volatile private var usb: UsbRoute? = null
    // written counts the frames written since Open.
    private val written = AtomicLong()

    override fun open(rate: Long, ahead: Long) {
        close()
        val format = AudioFormat.Builder()
            .setSampleRate(rate.toInt())
            .setChannelMask(AudioFormat.CHANNEL_OUT_STEREO)
            .setEncoding(AudioFormat.ENCODING_PCM_FLOAT)
            .build()
        start(format, 8, ahead).play()
    }

    // start makes the track, of format, whose frames are of size bytes,
    // to hold about ahead frames: it plays once play is called.
    private fun start(format: AudioFormat, size: Int, ahead: Long): AudioTrack {
        val least = AudioTrack.getMinBufferSize(format.sampleRate, format.channelMask, format.encoding)
        val t = AudioTrack.Builder()
            .setAudioAttributes(media)
            .setAudioFormat(format)
            .setBufferSizeInBytes(maxOf(least, (ahead * size).toInt()))
            .setTransferMode(AudioTrack.MODE_STREAM)
            .build()
        this.rate = format.sampleRate.toLong()
        frame = size
        written.set(0)
        track = t
        return t
    }

    override fun write(samples: ByteArray) {
        val t = track ?: throw PhoneaudioException(PhoneaudioError.CLOSED)
        val u = usb
        if (u != null && u.gone) {
            throw PhoneaudioException(PhoneaudioError.GONE, "the USB device is gone")
        }
        val b = ByteBuffer.wrap(samples).order(ByteOrder.nativeOrder())
        while (b.hasRemaining()) {
            // It waits while the track is full.
            val n = t.write(b, b.remaining(), AudioTrack.WRITE_BLOCKING)
            if (n < 0) {
                // The track is gone, as when the output's device was.
                val error = if (u != null) PhoneaudioError.GONE else PhoneaudioError.STOPPED
                throw PhoneaudioException(error, "AudioTrack.write: $n")
            }
        }
        written.addAndGet((samples.size / frame).toLong())
    }

    override fun delay(): Long {
        val t = track ?: return 0
        val sent = written.get()
        return try {
            // The frame the output presented last, and when: what comes
            // after it is still to be heard.
            val ts = AudioTimestamp()
            if (t.getTimestamp(ts)) {
                val since = (System.nanoTime() - ts.nanoTime) * rate / 1_000_000_000L
                maxOf(0L, sent - ts.framePosition - since)
            } else {
                // Before the first timestamp: what the track hasn't played.
                maxOf(0L, sent - (t.playbackHeadPosition.toLong() and 0xffffffffL))
            }
        } catch (e: IllegalStateException) {
            0L // closed meanwhile, on the stream's thread
        }
    }

    override fun devices(): List<Device> {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.UPSIDE_DOWN_CAKE) return emptyList()
        return UsbMixer.devices(audioManager())
    }

    override fun openDevice(id: String, f: Format, ahead: Long): Route {
        close()
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.UPSIDE_DOWN_CAKE) throw NativeUnsupportedException()
        val am = audioManager()
        val device = UsbMixer.find(am, id) ?: throw PhoneaudioException(PhoneaudioError.GONE, "no USB device $id")
        val mixer = am.getSupportedMixerAttributes(device).firstOrNull { UsbMixer.formatOf(it) == f }
            ?: throw IllegalArgumentException("the device lists no format of $f")
        val u = UsbRoute(am, device)
        try {
            val preferred = u.prefer(mixer)
            // The track's format is the mixer's exactly: Android plays a
            // track bit-perfect only then.
            val t = start(mixer.format, UsbMixer.frameOf(f), ahead)
            t.setPreferredDevice(device)
            t.play()
            val route = Route(
                preferred = preferred,
                bitPerfect = preferred && u.bitPerfect(),
                routed = t.routedDevice?.id == device.id,
            )
            usb = u
            return route
        } catch (e: Exception) {
            close()
            u.clear()
            throw e
        }
    }

    override fun watchDevices(changed: () -> Unit): AutoCloseable {
        val am = audioManager()
        val callback = object : AudioDeviceCallback() {
            override fun onAudioDevicesAdded(added: Array<out AudioDeviceInfo>) {
                if (added.any { it.isSink }) changed()
            }

            override fun onAudioDevicesRemoved(removed: Array<out AudioDeviceInfo>) {
                if (removed.any { it.isSink }) changed()
            }
        }
        am.registerAudioDeviceCallback(callback, Handler(Looper.getMainLooper()))
        // A DAC that MixMusic's own driver holds (#1209) is no audio
        // device of Android's: its USB host tells when it comes and goes.
        val context = Native.context
        val usb = object : BroadcastReceiver() {
            override fun onReceive(c: Context, intent: Intent) = changed()
        }
        val filter = IntentFilter(UsbManager.ACTION_USB_DEVICE_ATTACHED).apply {
            addAction(UsbManager.ACTION_USB_DEVICE_DETACHED)
        }
        context.registerReceiver(usb, filter, Context.RECEIVER_NOT_EXPORTED)
        return NativeCloser {
            am.unregisterAudioDeviceCallback(callback)
            runCatching { context.unregisterReceiver(usb) }
        }
    }

    override fun close() {
        val u = usb
        usb = null
        val t = track
        track = null
        if (t != null) {
            t.pause()
            t.flush()
            t.release()
        }
        u?.clear()
    }

    private fun audioManager(): AudioManager =
        Native.context.getSystemService(AudioManager::class.java) ?: throw NativeUnsupportedException()
}

// The USB audio devices of Android 14 and later, and the formats their
// mixers take (AudioMixerAttributes).
// Not Usb: on a disk that ignores case, as Windows' and macOS', its class
// file would be the USB entry point's (#1209), and one would replace the
// other.
@TargetApi(Build.VERSION_CODES.UPSIDE_DOWN_CAKE)
private object UsbMixer {
    fun isUsb(d: AudioDeviceInfo): Boolean =
        d.isSink && (d.type == AudioDeviceInfo.TYPE_USB_DEVICE || d.type == AudioDeviceInfo.TYPE_USB_HEADSET)

    // idOf is what tells the device from one time it's plugged in to the
    // next: Android's own ID changes each time.
    fun idOf(d: AudioDeviceInfo): String = "usb:" + d.productName

    fun devices(am: AudioManager): List<Device> =
        am.getDevices(AudioManager.GET_DEVICES_OUTPUTS).filter(::isUsb).distinctBy(::idOf).map { d ->
            Device(
                id = idOf(d),
                name = d.productName.toString(),
                formats = am.getSupportedMixerAttributes(d).mapNotNull(::formatOf),
            )
        }

    fun find(am: AudioManager, id: String): AudioDeviceInfo? =
        am.getDevices(AudioManager.GET_DEVICES_OUTPUTS).firstOrNull { isUsb(it) && idOf(it) == id }

    // formatOf is the mixer's format as Go takes it: null for an encoding
    // Go doesn't pack, as one of compressed audio.
    fun formatOf(m: AudioMixerAttributes): Format? {
        val f = m.format
        val bits: Long
        val float: Boolean
        when (f.encoding) {
            AudioFormat.ENCODING_PCM_16BIT -> { bits = 16; float = false }
            AudioFormat.ENCODING_PCM_24BIT_PACKED -> { bits = 24; float = false }
            AudioFormat.ENCODING_PCM_32BIT -> { bits = 32; float = false }
            AudioFormat.ENCODING_PCM_FLOAT -> { bits = 32; float = true }
            else -> return null
        }
        if (f.sampleRate <= 0 || f.channelCount <= 0) return null
        return Format(
            bits = bits,
            float = float,
            rate = f.sampleRate.toLong(),
            channels = f.channelCount.toLong(),
            bitPerfect = m.mixerBehavior == AudioMixerAttributes.MIXER_BEHAVIOR_BIT_PERFECT,
        )
    }

    // frameOf is the bytes of a frame of f.
    fun frameOf(f: Format): Int = (f.channels * (f.bits / 8)).toInt()
}

// UsbRoute is the mixer's format MixMusic asked Android for on a USB
// device, and what tells that the device is gone: Android clears the
// format as the device is unplugged, and removes the device.
@TargetApi(Build.VERSION_CODES.UPSIDE_DOWN_CAKE)
private class UsbRoute(private val am: AudioManager, private val device: AudioDeviceInfo) {
    @Volatile var gone = false
    private val executor = Executors.newSingleThreadExecutor()
    private val listener = AudioManager.OnPreferredMixerAttributesChangedListener { _, d, mixer ->
        if (d.id == device.id && mixer == null) gone = true
    }
    private val removed = object : AudioDeviceCallback() {
        override fun onAudioDevicesRemoved(removed: Array<out AudioDeviceInfo>) {
            if (removed.any { it.id == device.id }) gone = true
        }
    }

    // prefer asks Android's mixer to play to the device in mixer, and
    // reports whether it took it: it doesn't during a call, for one.
    fun prefer(mixer: AudioMixerAttributes): Boolean {
        am.addOnPreferredMixerAttributesChangedListener(executor, listener)
        am.registerAudioDeviceCallback(removed, Handler(Looper.getMainLooper()))
        return am.setPreferredMixerAttributes(media, device, mixer)
    }

    // bitPerfect reports whether the device's mixer reads back bit-perfect.
    fun bitPerfect(): Boolean =
        am.getPreferredMixerAttributes(media, device)?.mixerBehavior == AudioMixerAttributes.MIXER_BEHAVIOR_BIT_PERFECT

    // clear gives the device's mixer back to Android, and stops listening.
    fun clear() {
        // Each may fail where prefer failed before it, or the device is
        // gone, which Android cleared the format with.
        runCatching { am.removeOnPreferredMixerAttributesChangedListener(listener) }
        runCatching { am.unregisterAudioDeviceCallback(removed) }
        runCatching { am.clearPreferredMixerAttributes(media, device) }
        executor.shutdown()
    }
}
