package io.github.cerothen.themis.agent

import android.content.Context
import android.graphics.BitmapFactory
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import io.github.cerothen.themis.domain.Branding
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.RulesBundle
import io.github.cerothen.themis.domain.games.CustomPackage
import java.io.File

/** What this app is called: by the server's own name, else by the product's. */
fun brandName(ctx: Context): String =
    AgentApp.from(ctx).store.rules?.device?.branding?.name?.ifEmpty { null } ?: ctx.getString(R.string.app_name)

/**
 * The pictures of children and games and the server's own, kept on the tablet so the child picker shows them offline. Each
 * file is named after the picture's hash from the rules bundle, so a changed picture is fetched
 * again and old files are removed.
 */
object Avatars {
    private fun dir(ctx: Context) = File(ctx.filesDir, "avatars").apply { mkdirs() }
    private fun file(ctx: Context, c: ChildRules) = c.avatar.takeIf { it.isNotEmpty() }?.let { File(dir(ctx), "${c.id}-${it.take(16)}.png") }

    private fun file(ctx: Context, g: CustomPackage) = g.preview.takeIf { hex.matches(it) }?.let { File(dir(ctx), "game-${it.take(32)}.jpg") }
    private val hex = Regex("[0-9a-f]{64}")

    suspend fun sync(ctx: Context, client: ServerClient, bundle: RulesBundle) {
        val children = bundle.children
        val brand = bundle.device.branding ?: Branding()
        val logo = brandFile(ctx, "logo", brand.logo)
        val wordmark = brandFile(ctx, "wordmark", brand.wordmark)
        val background = brandFile(ctx, "background", brand.picture)
        val keep = (children.mapNotNull { file(ctx, it) } + listOfNotNull(logo, wordmark, background) + bundle.customGames.mapNotNull { file(ctx, it) }).map { it.name }.toSet()
        dir(ctx).listFiles()?.filter { it.name !in keep }?.forEach { it.delete() }
        suspend fun fetch(f: File?, what: String, get: suspend () -> ByteArray?) {
            if (f == null || f.exists()) return
            runCatching { get() }
                .onSuccess { b -> if (b != null) File(f.path + ".tmp").apply { writeBytes(b) }.renameTo(f) }
                .onFailure { DebugLog.w("Avatars", "could not fetch $what", it) }
        }
        for (c in children) fetch(file(ctx, c), c.id) { client.avatar(c.id) }
        for (g in bundle.customGames) fetch(file(ctx, g), g.gameId) { client.gamePreview(g.gameId) }
        fetch(logo, "the logo") { client.logo() }
        fetch(wordmark, "the wordmark") { client.brandPicture("wordmark") }
        fetch(background, "the background") { client.brandPicture("background") }
    }

    private fun brandFile(ctx: Context, kind: String, hash: String) = hash.ifEmpty { null }?.let { File(dir(ctx), "$kind-${it.take(16)}.png") }
    private fun read(f: File?): ImageBitmap? = f?.takeIf { it.exists() }?.let { runCatching { BitmapFactory.decodeFile(it.path)?.asImageBitmap() }.getOrNull() }

    /** The server's own pictures, once they are here. */
    fun logo(ctx: Context, b: Branding): ImageBitmap? = read(brandFile(ctx, "logo", b.logo))
    fun wordmark(ctx: Context, b: Branding): ImageBitmap? = read(brandFile(ctx, "wordmark", b.wordmark))
    fun background(ctx: Context, b: Branding): ImageBitmap? = read(brandFile(ctx, "background", b.picture))

    fun bitmap(ctx: Context, c: ChildRules): ImageBitmap? = read(file(ctx, c))
    fun bitmap(ctx: Context, g: CustomPackage): ImageBitmap? = read(file(ctx, g))
}
