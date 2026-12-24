package io.github.cerothen.themis.agent

/** Third-party software shipped in the app, shown on the open-source licenses screen. */
object Licenses {
    /** [texts] name files in assets/licenses/ shown in full on the licenses screen. */
    data class Entry(val name: String, val license: String, val source: String, val texts: List<String> = listOf("Apache-2.0.txt"))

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
            listOf("LGPL-3.0.txt", "GPL-3.0.txt"),
        ),
        Entry("Apache Commons Net", "Apache License 2.0", "https://github.com/apache/commons-net"),
        Entry("Conscrypt", "Apache License 2.0. Contains BoringSSL code under the OpenSSL and ISC licenses.", "https://github.com/google/conscrypt"),
        Entry("Bouncy Castle", "MIT License", "https://www.bouncycastle.org", listOf("MIT-BouncyCastle.txt")),
        Entry(
            "WireGuard Android tunnel library",
            "Apache License 2.0. Contains wireguard-go (MIT License) and the Go runtime (BSD 3-Clause License).",
            "https://git.zx2c4.com/wireguard-android",
            listOf("Apache-2.0.txt", "MIT-wireguard-go.txt", "BSD-3-Go.txt"),
        ),
        Entry("Outfit (font of the headings)", "SIL Open Font License 1.1", "https://github.com/Outfitio/Outfit-Fonts", listOf("OFL-1.1-Outfit.txt")),
        Entry("Tabler Icons (buttons of the home screen)", "MIT License", "https://github.com/tabler/tabler-icons", listOf("MIT-Tabler.txt")),
        Entry("UnifiedPush Android connector", "Apache License 2.0", "https://codeberg.org/UnifiedPush/android-connector"),
        Entry("Tink (used by the UnifiedPush connector)", "Apache License 2.0", "https://github.com/tink-crypto/tink-java"),
        Entry("Firebase Cloud Messaging and Firebase common", "Apache License 2.0", "https://github.com/firebase/firebase-android-sdk"),
        Entry(
            "Google Play services client libraries (used by Firebase Cloud Messaging)",
            "Android Software Development Kit License (not open source). Only used when the server turns on FCM wake-ups.",
            "https://developer.android.com/studio/terms",
            emptyList(),
        ),
    )
}
