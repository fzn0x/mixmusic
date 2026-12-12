package com.github.fzn0x.mixmusic.internal.phoneaudio

import android.Manifest
import android.content.pm.PackageManager
import android.media.AudioFormat
import android.media.AudioRecord
import android.media.MediaRecorder
import dev.mygo.Native
import java.nio.ByteBuffer
import java.nio.ByteOrder

// The microphone of Android phones and tablets, as song recognition hears
// the room through it (#1305): an AudioRecord of float mono, read on a
// thread of its own in pieces of 10 ms, which Go's callback gets as they
// come. It records only between Open and Close, and Open checks the
// permission first: Go asks the user before (RECORD_AUDIO is in
// mygo.config.ts), and a refusal here is REFUSED, not a silent record.

fun makeMicrophone(): Microphone = RecordMicrophone()

private class RecordMicrophone : Microphone {
    @Volatile private var record: AudioRecord? = null
    private var thread: Thread? = null

    @Synchronized
    override fun open(rate: Long, heard: (ByteArray) -> Unit) {
        close()
        val context = Native.context
        if (context.checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
            throw PhoneaudioException(PhoneaudioError.MICROPHONE_REFUSED, "RECORD_AUDIO is not granted")
        }
        val format = AudioFormat.Builder()
            .setSampleRate(rate.toInt())
            .setChannelMask(AudioFormat.CHANNEL_IN_MONO)
            .setEncoding(AudioFormat.ENCODING_PCM_FLOAT)
            .build()
        // A piece is 10 ms of 4-byte samples; the buffer holds a few.
        val piece = (rate / 100).toInt() * 4
        val min = AudioRecord.getMinBufferSize(rate.toInt(), AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_FLOAT)
        if (min <= 0) throw PhoneaudioException(PhoneaudioError.NO_MICROPHONE, "AudioRecord.getMinBufferSize: $min")
        val r = try {
            AudioRecord.Builder()
                .setAudioSource(MediaRecorder.AudioSource.MIC)
                .setAudioFormat(format)
                .setBufferSizeInBytes(maxOf(min, piece * 8))
                .build()
        } catch (e: SecurityException) {
            throw PhoneaudioException(PhoneaudioError.MICROPHONE_REFUSED, e.message ?: "refused")
        } catch (e: UnsupportedOperationException) {
            throw PhoneaudioException(PhoneaudioError.NO_MICROPHONE, e.message ?: "no microphone")
        }
        if (r.state != AudioRecord.STATE_INITIALIZED) {
            r.release()
            throw PhoneaudioException(PhoneaudioError.MICROPHONE_BUSY, "AudioRecord did not initialize")
        }
        try {
            r.startRecording()
        } catch (e: IllegalStateException) {
            r.release()
            throw PhoneaudioException(PhoneaudioError.MICROPHONE_BUSY, e.message ?: "busy")
        }
        if (r.recordingState != AudioRecord.RECORDSTATE_RECORDING) {
            r.release()
            throw PhoneaudioException(PhoneaudioError.MICROPHONE_BUSY, "another app holds the microphone")
        }
        record = r
        thread = Thread({
            val samples = FloatArray(piece / 4)
            val bytes = ByteBuffer.allocate(piece).order(ByteOrder.nativeOrder())
            while (record === r) {
                val n = r.read(samples, 0, samples.size, AudioRecord.READ_BLOCKING)
                if (n <= 0) break
                bytes.clear()
                bytes.asFloatBuffer().put(samples, 0, n)
                heard(bytes.array().copyOf(n * 4))
            }
        }, "mixmusic-microphone").also { it.start() }
    }

    @Synchronized
    override fun close() {
        val r = record ?: return
        record = null
        try {
            r.stop()
        } catch (_: IllegalStateException) {
        }
        r.release()
        thread?.join(500)
        thread = null
    }
}
