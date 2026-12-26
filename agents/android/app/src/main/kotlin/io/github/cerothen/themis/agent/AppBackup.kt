package io.github.cerothen.themis.agent

import android.content.Context
import android.content.pm.ApplicationInfo
import android.content.pm.PackageManager
import android.os.PowerManager
import io.github.cerothen.themis.domain.ApkBundle
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import java.io.File
import java.io.IOException
import java.util.zip.CRC32
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream

/**
 * Sends an app's installer to the server for the backup_app command. Every app may read these files;
 * an app's data is closed to all others. Nothing is changed or signed again, so stores still update a copy.
 */
object AppBackup {
    private const val AWAKE_MS = 60 * 60_000L

    suspend fun run(ctx: Context, commandId: String, pkg: String): JsonObject = withContext(Dispatchers.IO) {
        val info = try {
            ctx.packageManager.getApplicationInfo(pkg, 0)
        } catch (_: PackageManager.NameNotFoundException) {
            throw IOException("this app isn't installed any more")
        }
        val parts = parts(info)
        // The same name after a restart, so that nothing is left behind.
        val packed = File(ctx.cacheDir, "backup-$commandId.apks")
        val awake = ctx.getSystemService(PowerManager::class.java).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "themis:backup")
        awake.acquire(AWAKE_MS)
        try {
            val file = parts.values.singleOrNull() ?: packed.also {
                if (ctx.cacheDir.usableSpace < parts.values.sumOf(File::length) + (50L shl 20)) throw IOException("there isn't enough free space on the device to pack this app")
                pack(parts, it)
            }
            val sha256 = Updater.sha256(file)
            val client = AgentApp.from(ctx).client
            DeviceFiles.send(file) { at, total, part -> client.putBackup(commandId, at, total, part) }
            buildJsonObject { put("sha256", sha256) }
        } finally {
            packed.delete()
            if (awake.isHeld) awake.release()
        }
    }

    /** The files an app is installed as, the main one first, by their names in an .apks file. */
    internal fun parts(info: ApplicationInfo): Map<String, File> {
        val splits = info.splitPublicSourceDirs.orEmpty()
        val names = info.splitNames.orEmpty()
        return linkedMapOf(ApkBundle.entry(null) to File(info.publicSourceDir)) +
            splits.mapIndexed { i, path -> ApkBundle.entry(names.getOrNull(i) ?: "$i") to File(path) }.sortedBy { it.first }
    }

    /** Packs [parts] uncompressed and without times: the same app always gives the same file. */
    internal fun pack(parts: Map<String, File>, to: File) = ZipOutputStream(to.outputStream().buffered()).use { zip ->
        zip.setMethod(ZipOutputStream.STORED)
        for ((name, file) in parts) {
            val crc = CRC32()
            var size = 0L
            file.inputStream().use { s ->
                val buf = ByteArray(1 shl 16)
                while (true) { val n = s.read(buf); if (n < 0) break; crc.update(buf, 0, n); size += n }
            }
            zip.putNextEntry(ZipEntry(name).also { it.size = size; it.compressedSize = size; it.crc = crc.value; it.time = 315_619_200_000L })
            file.inputStream().use { it.copyTo(zip) }
            zip.closeEntry()
        }
    }
}
