package io.github.cerothen.themis.domain

/**
 * Turns what browsers show in their address bars into visits: cleans the text, ignores search
 * text that isn't an address, and records a page again only when it changes or after [repeatAfterMs].
 */
class WebVisitTracker(private val repeatAfterMs: Long = 30 * 60 * 1000L) {
    private var lastUrl: String? = null
    private var lastAt = 0L

    /** Returns the cleaned URL to record, or null if this text isn't a new visit. */
    fun observe(addressBar: String?, nowMs: Long): String? {
        val url = clean(addressBar) ?: return null
        if (url == lastUrl && nowMs - lastAt < repeatAfterMs) return null
        lastUrl = url
        lastAt = nowMs
        return url
    }

    companion object {
        private val host = Regex("^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+(:\\d+)?$")

        /** An address bar's text as a URL without scheme, or null when it isn't a web address. */
        fun clean(text: String?): String? {
            var t = text?.trim()?.takeIf { it.isNotEmpty() && ' ' !in it } ?: return null
            val scheme = t.substringBefore("://", "")
            if (scheme.isNotEmpty()) {
                if (scheme.lowercase() !in setOf("http", "https")) return null
                t = t.substringAfter("://")
            }
            val h = t.substringBefore('/').substringBefore('?').substringBefore('#').lowercase()
            if (!host.matches(h)) return null
            return (h + t.substring(h.length)).trimEnd('/').take(2000)
        }
    }
}
