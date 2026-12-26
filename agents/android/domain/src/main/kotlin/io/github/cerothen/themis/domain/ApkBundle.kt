package io.github.cerothen.themis.domain

/** What to install from a file that holds an app in several parts (.apks, .apkm, .xapk). */
object ApkBundle {
    private val ABIS = listOf("arm64_v8a", "armeabi_v7a", "armeabi", "x86_64", "x86")

    /** The entries among [names] to install together on a device that runs [abis], best first. */
    fun parts(names: List<String>, abis: List<String>): List<String> {
        val all = candidates(names)
        val best = abis.map { it.replace('-', '_') }.firstOrNull { abi -> all.any { abiOf(it) == abi } }
        return all.filter { abiOf(it).let { abi -> abi == null || abi == best } }
    }

    /** The processors a file is made for when none of them is among [abis], else null. */
    fun otherProcessor(names: List<String>, abis: List<String>): String? {
        val made = candidates(names).mapNotNull(::abiOf).distinct()
        return made.joinToString().takeIf { made.isNotEmpty() && abis.none { it.replace('-', '_') in made } }
    }

    /** What an app's part is called in a file made of the parts a device has; [split] is null for the main one. */
    fun entry(split: String?) = if (split == null) "base.apk" else "split_$split.apk"

    private fun candidates(names: List<String>): List<String> {
        val apks = names.filter { it.endsWith(".apk", ignoreCase = true) }
        // Google's bundletool puts whole apps for old devices beside the parts.
        return apks.filter { it.startsWith("splits/") }.ifEmpty { apks.filter { it.substringAfterLast('/') == "universal.apk" } }.ifEmpty { apks }
    }

    /** The processor a part is for, such as split_config.arm64_v8a.apk; null when it is for all. */
    private fun abiOf(entry: String): String? {
        val name = entry.substringAfterLast('/').substringBeforeLast('.').replace('-', '_')
        return ABIS.firstOrNull { name.endsWith("_$it") || name.endsWith(".$it") }
    }

    private val WORDS = setOf(
        "install", "installieren", "installer", "installa", "instalar", "installeren", "installeer", "installera", "installér", "asenna", "zainstaluj",
        "instalovat", "nainštalovať", "inštalovať", "telepítés", "instalează", "instalați", "инсталиране", "установить", "встановити", "εγκατάσταση", "yükle",
        "インストール", "설치", "安装", "安裝", "ติดตั้ง", "cài đặt", "instal", "تثبيت", "התקנה", "इंस्टॉल करें",
    )

    /** Whether [text] is what stores write on their Install button. */
    fun isInstallWord(text: CharSequence?): Boolean = text != null && text.length <= 20 && text.trim().toString().lowercase() in WORDS
}
