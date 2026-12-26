package io.github.cerothen.themis.agent

/** The prompt of Android's shell: a symbol for its kind, an arrow, who and where, and the folder. */
internal object ShellPrompt {
    const val ADB = "🤖"
    const val APP = "📱"
    const val ROOT = "👑"
    private val NAME = Regex("[\\p{L}\\p{N}._-]+@[\\p{L}\\p{N}._-]+")

    /**
     * What an interactive shell reads through ENV at its start; it then removes that file.
     * \001 encloses what the shell must not count as columns. Symbols are drawn into spaces that it
     * did count, because programs disagree on how wide they are.
     */
    fun setup(symbol: String, name: String): String {
        val who = name.takeIf { it.matches(NAME) } ?: "admin@device"
        return """
            [ -r /system/etc/mkshrc ] && . /system/etc/mkshrc
            PS1=$'\001\r\001\e[32m\001     \001\e7\e[5D$symbol\e8\e7\e[2D❯\e8\001$who\001\e[0m\001:${'$'}PWD # '
            rm -f "${'$'}ENV"; unset ENV
        """.trimIndent().toByteArray().joinToString("", postfix = "\n") { b ->
            // The adb library counts characters instead of bytes, so only ASCII may go through it.
            if (b >= 0) b.toInt().toChar().toString() else "\\" + (b.toInt() and 0xff).toString(8)
        }
    }
}
