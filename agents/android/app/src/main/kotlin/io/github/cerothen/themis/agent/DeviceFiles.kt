package io.github.cerothen.themis.agent

import android.content.Context
import android.os.Build
import android.os.Environment
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.addJsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.longOrNull
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonArray
import java.io.File
import java.io.IOException
import java.io.RandomAccessFile
import java.security.MessageDigest
import java.time.Instant

/**
 * Answers a parent's file commands in shared storage. Android keeps other apps' private folders
 * (/Android/data and /Android/obb on 11 and later) hidden from every app, this one included.
 */
object DeviceFiles {
    private const val CHUNK = 1 shl 20

    /** Whether shared storage is open to this app. */
    fun allowed(ctx: Context): Boolean =
        if (Build.VERSION.SDK_INT >= 30) Environment.isExternalStorageManager()
        else ctx.checkSelfPermission(android.Manifest.permission.WRITE_EXTERNAL_STORAGE) == android.content.pm.PackageManager.PERMISSION_GRANTED

    fun handles(kind: String) = kind.startsWith("file_")

    suspend fun run(ctx: Context, client: ServerClient, cmd: Command): JsonObject {
        if (!allowed(ctx)) throw IOException("File access isn't allowed on this device. Turn on \"All files access\" in its Admin info.")
        val p = cmd.payload as? JsonObject ?: throw IOException("no path given")
        fun text(k: String) = (p[k] as? JsonPrimitive)?.contentOrNull ?: throw IOException("$k is missing")
        val file = safe(ctx, text("path"))
        DebugLog.d("DeviceFiles") { "${cmd.kind} ${file.path}" }
        when (cmd.kind) {
            "file_list" -> return list(file)
            "file_mkdir" -> if (!file.isDirectory && !file.mkdirs()) throw IOException("the folder could not be created")
            "file_delete" -> {
                if (file.path == root().path) throw IOException("the whole storage can't be deleted")
                if (!file.exists()) throw IOException("it isn't there")
                if (!file.deleteRecursively()) throw IOException("some of it could not be deleted")
            }
            "file_get" -> text("transferId").let { id -> send(file) { at, total, part -> client.putChunk(id, at, total, part) } }
            "file_put" -> receive(client, text("transferId"), file, (p["size"] as? JsonPrimitive)?.longOrNull ?: 0, text("sha256"))
            else -> throw IOException("not supported by this app version")
        }
        return JsonObject(emptyMap())
    }

    private fun root() = Environment.getExternalStorageDirectory().canonicalFile

    /** Never this app's own files, however the path is written. */
    private fun safe(ctx: Context, path: String): File {
        val f = File(path).canonicalFile
        val own = ctx.dataDir.canonicalPath
        if (f.path == own || f.path.startsWith("$own/")) throw IOException("this folder is off limits")
        return f
    }

    private fun list(dir: File): JsonObject {
        val entries = dir.listFiles() ?: throw IOException(if (dir.isDirectory) "Android doesn't let apps read this folder" else "the folder isn't there")
        return buildJsonObject {
            putJsonArray("entries") {
                entries.sortedWith(compareBy({ !it.isDirectory }, { it.name.lowercase() })).take(5000).forEach { f ->
                    addJsonObject {
                        put("name", f.name)
                        put("dir", f.isDirectory)
                        put("size", if (f.isDirectory) 0 else f.length())
                        put("modified", Instant.ofEpochMilli(f.lastModified()).toString())
                    }
                }
            }
        }
    }

    /** Sends a file in parts; [put] answers with how much of it the server has. */
    suspend fun send(file: File, put: suspend (at: Long, total: Long, part: ByteArray) -> Long) {
        if (!file.isFile) throw IOException("the file isn't there")
        val total = file.length()
        RandomAccessFile(file, "r").use { f ->
            var at = 0L
            do {
                val buf = ByteArray(minOf(CHUNK.toLong(), total - at).toInt())
                f.seek(at)
                f.readFully(buf)
                val next = retry { put(at, total, buf) }
                if (next == at && total > 0) throw IOException("the transfer is stuck")
                at = next
            } while (at < total)
        }
    }

    private suspend fun receive(client: ServerClient, id: String, dest: File, size: Long, sha256: String) {
        dest.parentFile?.mkdirs()
        val part = File(dest.parentFile, ".${dest.name}.part")
        try {
            val md = MessageDigest.getInstance("SHA-256")
            part.outputStream().use { out ->
                var at = 0L
                while (at < size) {
                    val b = retry { client.getChunk(id, at) }
                    if (b.isEmpty()) throw IOException("the file ended early")
                    out.write(b)
                    md.update(b)
                    at += b.size
                }
            }
            if (md.digest().joinToString("") { "%02x".format(it) } != sha256.lowercase()) throw IOException("the file was damaged on the way")
            if (!part.renameTo(dest)) throw IOException("the file could not be saved there")
        } finally {
            part.delete()
        }
    }

    /** A dropped connection is tried again a few times; an answer from the server is final. */
    private suspend fun <T> retry(block: suspend () -> T): T {
        repeat(4) { n ->
            try { return block() } catch (e: HttpException) { throw e } catch (e: IOException) { kotlinx.coroutines.delay(2000L shl n) }
        }
        return block()
    }
}
