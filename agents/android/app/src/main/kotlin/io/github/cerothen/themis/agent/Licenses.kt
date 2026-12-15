package io.github.cerothen.themis.agent

/** Third-party software shipped in the app, shown on the open-source licenses screen. */
object Licenses {
    data class Entry(val name: String, val license: String, val source: String)

    val entries = listOf(
        Entry("AndroidX and Jetpack Compose", "Apache License 2.0", "https://android.googlesource.com/platform/frameworks/support"),
        Entry("Kotlin, kotlinx.coroutines, kotlinx.serialization", "Apache License 2.0", "https://github.com/JetBrains/kotlin"),
        Entry("OkHttp", "Apache License 2.0", "https://github.com/square/okhttp"),
        Entry("ZXing and zxing-android-embedded", "Apache License 2.0", "https://github.com/journeyapps/zxing-android-embedded"),
        Entry("libadb-android", "Apache License 2.0 (dual licensed with GPL-3.0-or-later; used under Apache 2.0)", "https://github.com/MuntashirAkon/libadb-android"),
        Entry(
            "spake2-android",
            "GNU Lesser General Public License 3.0. Linked unmodified; you may replace it with a modified version. " +
                "Contains BoringSSL code under the OpenSSL and ISC licenses.",
            "https://github.com/MuntashirAkon/spake2-java",
        ),
        Entry("Conscrypt", "Apache License 2.0. Contains BoringSSL code under the OpenSSL and ISC licenses.", "https://github.com/google/conscrypt"),
        Entry("Bouncy Castle", "MIT License", "https://www.bouncycastle.org"),
    )
}
