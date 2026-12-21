package io.github.cerothen.themis.agent

import android.content.Context
import android.graphics.BitmapFactory
import android.util.Log
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import io.github.cerothen.themis.domain.ChildRules
import java.io.File

/**
 * Children's profile pictures, kept on the tablet so the child picker shows them offline. Each
 * file is named after the picture's hash from the rules bundle, so a changed picture is fetched
 * again and old files are removed.
 */
object Avatars {
    private fun dir(ctx: Context) = File(ctx.filesDir, "avatars").apply { mkdirs() }
    private fun file(ctx: Context, c: ChildRules) = c.avatar.takeIf { it.isNotEmpty() }?.let { File(dir(ctx), "${c.id}-${it.take(16)}.png") }

    suspend fun sync(ctx: Context, client: ServerClient, children: List<ChildRules>) {
        val keep = children.mapNotNull { file(ctx, it)?.name }.toSet()
        dir(ctx).listFiles()?.filter { it.name !in keep }?.forEach { it.delete() }
        for (c in children) {
            val f = file(ctx, c) ?: continue
            if (f.exists()) continue
            runCatching { client.avatar(c.id) }
                .onSuccess { b -> if (b != null) File(f.path + ".tmp").apply { writeBytes(b) }.renameTo(f) }
                .onFailure { Log.w("Avatars", "could not fetch ${c.id}", it) }
        }
    }

    fun bitmap(ctx: Context, c: ChildRules): ImageBitmap? =
        file(ctx, c)?.takeIf { it.exists() }?.let { runCatching { BitmapFactory.decodeFile(it.path)?.asImageBitmap() }.getOrNull() }
}
