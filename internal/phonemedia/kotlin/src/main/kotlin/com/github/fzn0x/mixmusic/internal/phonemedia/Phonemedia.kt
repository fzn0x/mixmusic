package com.github.fzn0x.mixmusic.internal.phonemedia

import android.Manifest
import android.content.pm.PackageManager
import android.os.Build
import android.os.Handler
import android.os.Looper
import dev.mygo.*
import kotlin.coroutines.resume
import kotlinx.coroutines.suspendCancellableCoroutine

// The implementation of package phonemedia on Android: the permission to
// read the songs in the phone's shared storage, READ_MEDIA_AUDIO from
// Android 13, READ_EXTERNAL_STORAGE before. The app's manifest declares
// both (mygo.config.ts).

fun makeAccess(): Access = AudioAccess()

private class AudioAccess : Access {
    private val permission =
        if (Build.VERSION.SDK_INT >= 33) Manifest.permission.READ_MEDIA_AUDIO
        else Manifest.permission.READ_EXTERNAL_STORAGE

    override fun granted(): Boolean =
        Native.context.checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED

    override suspend fun ask(): Boolean {
        if (granted()) return true
        return suspendCancellableCoroutine { cont ->
            // The request needs the activity, on the main thread.
            Handler(Looper.getMainLooper()).post {
                PluginHost.requestPermissions(arrayOf(permission)) { granted ->
                    if (cont.isActive) cont.resume(granted)
                }
            }
        }
    }
}
