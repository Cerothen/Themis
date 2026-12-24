package io.github.cerothen.themis.domain

/**
 * Keeps a child out of the system screens that would switch the agent off below Device Owner:
 * its accessibility toggle, device admin, app info (force stop, clear data, uninstall) and the
 * uninstall prompt. A screen is guarded when it belongs to one of [PACKAGES] and shows the
 * agent's name. While the rules are paused only the uninstall prompt is guarded.
 */
object SettingsGuard {
    /** They ask before an app is removed, installed or updated. */
    private val INSTALLERS = setOf("com.google.android.packageinstaller", "com.android.packageinstaller")

    val PACKAGES = INSTALLERS + setOf(
        "com.android.settings",
        "com.samsung.android.settings",
        "com.samsung.accessibility",
        "com.google.android.marvin.talkback",
        "com.miui.securitycenter",
        "com.coloros.safecenter",
    )

    /** Minimum gap between two looks at the same screen, in milliseconds. */
    const val THROTTLE_MS = 400L

    /** Whether to look at [pkg]. During a pause the agent's own update ([updating]) can be confirmed. */
    fun watches(pkg: String, paused: Boolean, updating: Boolean = false): Boolean =
        if (paused) pkg in INSTALLERS && !updating else pkg in PACKAGES

    /** True when any [texts] on screen names the agent ([appName], case-insensitive, whole word). */
    fun showsAgent(texts: Sequence<CharSequence?>, appName: String): Boolean {
        if (appName.isBlank()) return false
        val word = Regex("(^|\\W)" + Regex.escape(appName) + "($|\\W)", RegexOption.IGNORE_CASE)
        return texts.any { it != null && word.containsMatchIn(it) }
    }
}
