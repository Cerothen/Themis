package io.github.cerothen.themis.agent

import android.content.Context
import android.graphics.BitmapFactory
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import io.github.cerothen.themis.domain.Branding
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.RulesBundle
import java.io.File

/** What this app is called: by the server's own name, else by the product's. */
fun brandName(ctx: Context): String =
    AgentApp.from(ctx).store.rules?.device?.branding?.name?.ifEmpty { null } ?: ctx.getString(R.string.app_name)

/**
 * Children's profile pictures and the server's logo, kept on the tablet so the child picker shows them offline. Each
 * file is named after the picture's hash from the rules bundle, so a changed picture is fetched
 * again and old files are removed.
 */
object Avatars {
    private fun dir(ctx: Context) = File(ctx.filesDir, "avatars").apply { mkdirs() }
    private fun file(ctx: Context, c: ChildRules) = c.avatar.takeIf { it.isNotEmpty() }?.let { File(dir(ctx), "${c.id}-${it.take(16)}.png") }

    suspend fun sync(ctx: Context, client: ServerClient, bundle: RulesBundle) {
        val children = bundle.children
        val logo = logoFile(ctx, bundle.device.branding)
        val keep = (children.mapNotNull { file(ctx, it) } + listOfNotNull(logo)).map { it.name }.toSet()
        dir(ctx).listFiles()?.filter { it.name !in keep }?.forEach { it.delete() }
        suspend fun fetch(f: File?, what: String, get: suspend () -> ByteArray?) {
            if (f == null || f.exists()) return
            runCatching { get() }
                .onSuccess { b -> if (b != null) File(f.path + ".tmp").apply { writeBytes(b) }.renameTo(f) }
                .onFailure { DebugLog.w("Avatars", "could not fetch $what", it) }
        }
        for (c in children) fetch(file(ctx, c), c.id) { client.avatar(c.id) }
        fetch(logo, "the logo") { client.logo() }
    }

    private fun logoFile(ctx: Context, b: Branding?) = b?.logo?.ifEmpty { null }?.let { File(dir(ctx), "logo-${it.take(16)}.png") }

    /** The server's logo, once it is here. */
    fun logo(ctx: Context, b: Branding?): ImageBitmap? =
        logoFile(ctx, b)?.takeIf { it.exists() }?.let { runCatching { BitmapFactory.decodeFile(it.path)?.asImageBitmap() }.getOrNull() }

    fun bitmap(ctx: Context, c: ChildRules): ImageBitmap? =
        file(ctx, c)?.takeIf { it.exists() }?.let { runCatching { BitmapFactory.decodeFile(it.path)?.asImageBitmap() }.getOrNull() }
}
