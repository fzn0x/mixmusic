package com.github.fzn0x.mixmusic.internal.phoneaudio

import android.media.AudioAttributes
import android.media.AudioFormat
import android.media.AudioTimestamp
import android.media.AudioTrack
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.concurrent.atomic.AtomicLong

// The audio output of Android phones and tablets: an AudioTrack of float
// stereo, for music, which Go's stream writes its periods to from its own
// thread, waiting while the track holds Open's ahead.

fun makeOutput(): Output = TrackOutput()

private class TrackOutput : Output {
    @Volatile private var track: AudioTrack? = null
    @Volatile private var rate = 48000L
    // written counts the frames written since Open.
    private val written = AtomicLong()

    override fun open(rate: Long, ahead: Long) {
        close()
        val format = AudioFormat.Builder()
            .setSampleRate(rate.toInt())
            .setChannelMask(AudioFormat.CHANNEL_OUT_STEREO)
            .setEncoding(AudioFormat.ENCODING_PCM_FLOAT)
            .build()
        val least = AudioTrack.getMinBufferSize(rate.toInt(), AudioFormat.CHANNEL_OUT_STEREO, AudioFormat.ENCODING_PCM_FLOAT)
        val t = AudioTrack.Builder()
            .setAudioAttributes(
                AudioAttributes.Builder()
                    .setUsage(AudioAttributes.USAGE_MEDIA)
                    .setContentType(AudioAttributes.CONTENT_TYPE_MUSIC)
                    .build(),
            )
            .setAudioFormat(format)
            .setBufferSizeInBytes(maxOf(least, (ahead * 8).toInt()))
            .setTransferMode(AudioTrack.MODE_STREAM)
            .build()
        t.play()
        this.rate = rate
        written.set(0)
        track = t
    }

    override fun write(samples: ByteArray) {
        val t = track ?: throw PhoneaudioException(PhoneaudioError.CLOSED)
        val b = ByteBuffer.wrap(samples).order(ByteOrder.nativeOrder())
        while (b.hasRemaining()) {
            // It waits while the track is full.
            val n = t.write(b, b.remaining(), AudioTrack.WRITE_BLOCKING)
            if (n < 0) {
                // The track is gone, as when the output's device was.
                throw PhoneaudioException(PhoneaudioError.STOPPED, "AudioTrack.write: $n")
            }
        }
        written.addAndGet((samples.size / 8).toLong())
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

    override fun close() {
        val t = track ?: return
        track = null
        t.pause()
        t.flush()
        t.release()
    }
}
