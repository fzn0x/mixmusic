package com.github.fzn0x.mixmusic.internal.phonemedia

import android.app.Activity
import android.app.PendingIntent
import android.app.RecoverableSecurityException
import android.content.ContentUris
import android.content.Intent
import android.content.pm.PackageManager
import android.media.MediaScannerConnection
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.Process
import android.provider.MediaStore
import dev.mygo.*
import java.io.File
import kotlin.coroutines.resume
import kotlinx.coroutines.suspendCancellableCoroutine

// The implementation of Edits on Android: the leave to change the songs of
// other apps (#1237). Android 11 and later ask once for a list of songs,
// with MediaStore.createWriteRequest; Android 10 asks as a song is written,
// with the RecoverableSecurityException it throws. The prompt is the
// system's own, which an Activity of this module (WriteRequestActivity)
// starts, as the host's startForResult takes an Intent, not an IntentSender.

fun makeEdits(): Edits = SongEdits()

/** Shows the prompt of a PendingIntent of the system and finishes with its result. */
class WriteRequestActivity : Activity() {
    @Suppress("DEPRECATION")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (savedInstanceState != null) return // the prompt is up, and answers here
        val pending = intent.getParcelableExtra<PendingIntent>("request")
        if (pending == null) {
            setResult(RESULT_CANCELED)
            finish()
            return
        }
        startIntentSenderForResult(pending.intentSender, 1, null, 0, 0, 0)
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        setResult(resultCode)
        finish()
    }
}

private class SongEdits : Edits {
    private val context get() = Native.context

    override suspend fun ask(paths: List<String>): Boolean {
        if (Build.VERSION.SDK_INT < 29) return false
        // Android 10 asks as each song is written.
        if (Build.VERSION.SDK_INT < 30) return true
        val uris = paths.map { uriOf(it) ?: return false }
        val missing = uris.filter {
            context.checkUriPermission(it, Process.myPid(), Process.myUid(), Intent.FLAG_GRANT_WRITE_URI_PERMISSION) !=
                PackageManager.PERMISSION_GRANTED
        }
        if (missing.isEmpty()) return true
        return prompt(MediaStore.createWriteRequest(context.contentResolver, missing))
    }

    override suspend fun replace(path: String, from: String) {
        val uri = uriOf(path) ?: throw IllegalStateException("the song isn't in the phone's media library")
        try {
            copy(uri, from)
        } catch (e: RecoverableSecurityException) {
            if (Build.VERSION.SDK_INT < 29 || !prompt(e.userAction.actionIntent)) throw e
            copy(uri, from)
        }
        MediaScannerConnection.scanFile(context, arrayOf(path), null, null)
    }

    /** Writes the file at from over the song of uri, which the system lets MixMusic change. */
    private fun copy(uri: Uri, from: String) {
        val out = context.contentResolver.openOutputStream(uri, "wt")
            ?: throw IllegalStateException("the system opens no file for the song")
        out.use { o -> File(from).inputStream().use { it.copyTo(o) } }
    }

    /**
     * The song at path in MediaStore, null when the library doesn't hold it.
     * MediaStore names files by their real path (/storage/emulated/0/...),
     * and the app by the link to it (/sdcard/...): both are tried.
     */
    private fun uriOf(path: String): Uri? {
        val base = MediaStore.Audio.Media.EXTERNAL_CONTENT_URI
        @Suppress("DEPRECATION")
        val column = MediaStore.MediaColumns.DATA
        for (p in listOf(File(path).canonicalPath, path).distinct()) {
            context.contentResolver.query(base, arrayOf(MediaStore.MediaColumns._ID), "$column = ?", arrayOf(p), null)?.use {
                if (it.moveToFirst()) return ContentUris.withAppendedId(base, it.getLong(0))
            }
        }
        return null
    }

    /** Shows the system's prompt, and reports whether the user allowed it. */
    private suspend fun prompt(request: PendingIntent): Boolean = suspendCancellableCoroutine { cont ->
        // The prompt starts from the activity, on the main thread.
        Handler(Looper.getMainLooper()).post {
            val intent = Intent(context, WriteRequestActivity::class.java).putExtra("request", request)
            try {
                PluginHost.startForResult(intent) { code, _ ->
                    if (cont.isActive) cont.resume(code == Activity.RESULT_OK)
                }
            } catch (e: Exception) {
                if (cont.isActive) cont.resume(false)
            }
        }
    }
}
