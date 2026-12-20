package com.github.fzn0x.mixmusic.internal.phonefiles

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.Build
import android.os.Environment
import android.os.storage.StorageManager
import dev.mygo.*
import java.io.File

// The implementation of package phonefiles on Android: the SD cards and USB
// drives, where the downloads may go (#1440). Backup is iOS's: Android's
// backup of an app's files leaves out what its manifest says, not what a
// file says.

fun makeBackup(): Backup = throw NativeUnsupportedException()

fun makeStorage(): Storage = RemovableStorage()

// The removable volumes, through the app's own folder on each, which
// getExternalFilesDirs makes as it gives it: an app may not make it itself
// from Android 11. A volume's name, state and kind come from
// StorageManager (API 24; MyGo's minSdk is 26).
private class RemovableStorage : Storage {
    override fun volumes(): List<Volume> {
        val context = Native.context
        val manager = context.getSystemService(StorageManager::class.java) ?: return emptyList()
        // An entry is null while its volume isn't mounted.
        return context.getExternalFilesDirs(null).filterNotNull().mapNotNull { dir ->
            val v = manager.getStorageVolume(dir) ?: return@mapNotNull null
            if (v.isPrimary || !v.isRemovable || v.state != Environment.MEDIA_MOUNTED) return@mapNotNull null
            Volume(
                id = v.uuid ?: "",
                name = v.getDescription(context) ?: "",
                folder = dir.absolutePath,
                free = dir.usableSpace,
                size = dir.totalSpace,
            )
        }
    }

    override fun free(path: String): Long {
        var f: File? = File(path)
        while (f != null && !f.exists()) f = f.parentFile
        return f?.usableSpace ?: 0L
    }

    // The media broadcasts, which the system sends with the volume's root
    // as their data: an eject before the unmount, which closes the files
    // the app has open there, else the system ends the app. Protected
    // broadcasts, which only the system sends: Android 13 and later ask a
    // receiver of the system's broadcasts to say it's exported.
    override fun onChange(changed: (String, Boolean) -> kotlin.Unit): AutoCloseable {
        val context = Native.context.applicationContext
        val receiver = object : BroadcastReceiver() {
            override fun onReceive(c: Context, intent: Intent) {
                val root = intent.data?.path ?: return
                changed(root, intent.action == Intent.ACTION_MEDIA_MOUNTED)
            }
        }
        val filter = IntentFilter().apply {
            addAction(Intent.ACTION_MEDIA_MOUNTED)
            addAction(Intent.ACTION_MEDIA_EJECT)
            addAction(Intent.ACTION_MEDIA_UNMOUNTED)
            addAction(Intent.ACTION_MEDIA_REMOVED)
            addAction(Intent.ACTION_MEDIA_BAD_REMOVAL)
            addDataScheme("file")
        }
        if (Build.VERSION.SDK_INT >= 33) {
            context.registerReceiver(receiver, filter, Context.RECEIVER_EXPORTED)
        } else {
            context.registerReceiver(receiver, filter)
        }
        return NativeCloser {
            try {
                context.unregisterReceiver(receiver)
            } catch (e: IllegalArgumentException) {
                // Not registered any more.
            }
        }
    }
}
