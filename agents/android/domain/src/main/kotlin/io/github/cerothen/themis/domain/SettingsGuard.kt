package io.github.cerothen.themis.domain

/**
 * Keeps a child out of the system screens that would switch the agent off below Device Owner:
 * its accessibility toggle, device admin, app info (force stop, clear data, uninstall) and the
 * uninstall prompt. A screen is guarded when it belongs to one of [PACKAGES] and shows the
 * agent's name. Rules paused with the override PIN lift the guard, so a parent can get in.
 */
object SettingsGuard {
    val PACKAGES = setOf(
        "com.android.settings",
        "com.samsung.android.settings",
        "com.google.android.packageinstaller",
        "com.android.packageinstaller",
        "com.samsung.accessibility",
        "com.google.android.marvin.talkback",
        "com.miui.securitycenter",
        "com.coloros.safecenter",
    )

    /** Minimum gap between two looks at the same screen, in milliseconds. */
    const val THROTTLE_MS = 400L

    fun watches(pkg: String, paused: Boolean, hasRules: Boolean): Boolean = hasRules && !paused && pkg in PACKAGES

    /** True when any [texts] on screen names the agent ([appName], case-insensitive, whole word). */
    fun showsAgent(texts: Sequence<CharSequence?>, appName: String): Boolean {
        if (appName.isBlank()) return false
        val word = Regex("(^|\\W)" + Regex.escape(appName) + "($|\\W)", RegexOption.IGNORE_CASE)
        return texts.any { it != null && word.containsMatchIn(it) }
    }
}
