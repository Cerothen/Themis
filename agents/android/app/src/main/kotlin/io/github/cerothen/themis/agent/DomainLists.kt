package io.github.cerothen.themis.agent

import android.content.Context
import io.github.cerothen.themis.domain.RulesBundle
import io.github.cerothen.themis.domain.during
import java.io.File

/** Downloaded domain lists the rules name by hash, one domain per line in filesDir/lists/. */
object DomainLists {
    private val hash = Regex("^[0-9a-f]{16,64}$")
    private fun dir(ctx: Context) = File(ctx.filesDir, "lists").apply { mkdirs() }

    fun load(ctx: Context, h: String): Collection<String> =
        File(dir(ctx), h).takeIf { hash.matches(h) && it.isFile }?.useLines { l -> l.filter { it.isNotBlank() }.toList() } ?: emptyList()

    /** Fetches the lists that are missing and removes the ones no rule names. Returns whether any arrived. */
    suspend fun sync(ctx: Context, client: ServerClient, bundle: RulesBundle): Boolean {
        val want = (bundle.children + bundle.noChild).flatMap { c -> (listOf(c) + c.variants.map { c.during(it.active.toSet()) }).flatMap { v -> v.domains.flatMap { it.lists } } }.filter(hash::matches).toSet()
        dir(ctx).listFiles()?.filter { it.name !in want }?.forEach { it.delete() }
        var got = false
        for (h in want) {
            val f = File(dir(ctx), h)
            if (f.exists()) continue
            val tmp = File(f.path + ".tmp")
            client.domainList(h, tmp)
            got = tmp.renameTo(f) || got
        }
        return got
    }
}
