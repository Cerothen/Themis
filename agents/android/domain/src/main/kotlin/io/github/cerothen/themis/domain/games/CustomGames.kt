package io.github.cerothen.themis.domain.games

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject
import java.io.ByteArrayInputStream
import java.io.InputStream
import java.security.MessageDigest
import java.time.Duration
import java.time.Instant

/** A custom game package in the policy bundle. See docs/spec/custom-games.md. */
@Serializable
data class CustomPackage(
    /** The key in earning mixes and free-time lists: a built-in game's name, or custom:<id>. */
    val key: String = "",
    @SerialName("id") val gameId: String,
    val version: String,
    val packageHash: String,
    val name: String = "",
    val supportedGrades: List<String> = emptyList(),
    /** What it asked for and a parent allowed, as [GamePermission] names. */
    val permissions: List<String> = emptyList(),
    /** The only hosts it can reach; "*.example.org" covers the subdomains. */
    val hosts: List<String> = emptyList(),
    /** LANDSCAPE, PORTRAIT or ANY. */
    val orientation: String = "ANY",
    val locales: List<String> = listOf("en"),
    val showSkip: Boolean = true,
    val showMute: Boolean = false,
    val showPause: Boolean = false,
    val requiresAudio: Boolean = false,
    /** A game with no learning goal: it earns only when the earning profile allows arcade games. */
    val arcade: Boolean = false,
    /** Rounds solved faster than this earn nothing. */
    val minSeconds: Int = 10,
    /** The first Chrome version whose engine runs it; 0 is any. */
    val minChrome: Int = 0,
    /** Skipping it costs none of the skips an earning profile gives. */
    val freeSkips: Boolean = false,
    /** Names its picture: another picture has another one. Empty without a picture. */
    val preview: String = "",
    val settings: JsonObject = JsonObject(emptyMap()),
) {
    /** Whether the game may load from [host]. */
    fun reaches(host: String): Boolean = hosts.any { if (it.startsWith("*.")) host.endsWith(it.drop(1), ignoreCase = true) else host.equals(it, ignoreCase = true) }

    /**
     * The game's address: one per game and child, so that a browser keeps their storage apart.
     * ".invalid" never exists on the internet.
     */
    fun origin(childId: String): String = TarPackage.sha256("$childId|$gameId".toByteArray()).take(24) + ".invalid"

    /** What the page may load, as in the server's viewer (internal/games/replay.go). */
    fun csp(): String {
        val from = "'self' data: blob:" + hosts.joinToString("") { " https://$it wss://$it" }
        return "default-src $from; script-src 'self' blob: 'unsafe-inline' 'unsafe-eval' 'wasm-unsafe-eval'; style-src $from 'unsafe-inline'; worker-src 'self' blob:; " +
            "connect-src $from; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'"
    }

    /** Whether the package supports a child's grade (the bundle uses "JK", "SK", "1".."8"; packages "JK", "SK", "G1".."G8"). */
    fun supports(grade: String): Boolean = packageGrade(grade) in supportedGrades

    /** Whether a web view with this Chrome version runs it; an unknown one (0) gets the chance. */
    fun runsOn(chrome: Int): Boolean = chrome == 0 || chrome >= minChrome

    companion object {
        const val PREFIX = "custom:"
        fun packageGrade(grade: String): String = if (grade.firstOrNull()?.isDigit() == true) "G$grade" else grade.uppercase()
    }
}

/** What a game can ask for beyond a web page (docs/spec/game-packages.md). */
object GamePermission {
    const val SPEAK = "speak"
    const val LISTEN = "listen"
    const val VIBRATE = "vibrate"
    const val KEEP_AWAKE = "keepAwake"
    const val BRIGHTNESS = "brightness"
    const val FLASHLIGHT = "flashlight"
    const val CAMERA = "camera"
    const val MICROPHONE = "microphone"
    const val LOCATION = "location"
}

/** One played puzzle, uploaded for the session log and replays. */
@Serializable
data class CustomSession(
    val id: String,
    val childId: String,
    val gameId: String,
    val version: String,
    val packageHash: String,
    val grade: String,
    /** The full 64-bit seed as an unsigned decimal string. */
    val seed: String,
    val settings: JsonObject,
    val replayStateJson: String,
    val passed: Boolean,
    val awardedSeconds: Long,
    val playedAt: String,
    // Spec 2.0 graded result, as the game reported it; never used for the reward.
    val score: Double? = null,
    val maxScore: Double? = null,
    val stars: Int? = null,
    val durationMs: Long? = null,
    val telemetry: JsonObject? = null,
    /** The child asked for another puzzle instead. */
    val skipped: Boolean = false,
    /** Played as a free-time game. */
    val arcade: Boolean = false,
)

/**
 * Decides whether a submitAnswer earns anything. The game only says "passed"; the host pays the
 * child's usual reward when the puzzle was open at least minSeconds and the child didn't leave.
 */
object CustomReward {
    fun eligible(passed: Boolean, loadedAt: Instant, submittedAt: Instant, minSeconds: Int, leftScreen: Boolean): Boolean =
        passed && !leftScreen && Duration.between(loadedAt, submittedAt).seconds >= minSeconds
}

class PackageException(message: String) : Exception(message)

/** Reads a .tar package safely. Mirrors the server's checks (internal/games/store.go). */
object TarPackage {
    const val MAX_UNPACKED = 15 * 1024 * 1024
    const val MAX_FILES = 1000

    fun sha256(b: ByteArray): String = MessageDigest.getInstance("SHA-256").digest(b).joinToString("") { "%02x".format(it) }

    /** Returns (relative path, bytes) for every file, wrapper folder stripped. Throws [PackageException]. */
    fun unpack(bytes: ByteArray, maxUnpacked: Int = MAX_UNPACKED, maxFiles: Int = MAX_FILES): List<Pair<String, ByteArray>> {
        val input = ByteArrayInputStream(bytes)
        val files = mutableListOf<Pair<String, ByteArray>>()
        var total = 0L
        var longName: String? = null
        var paxPath: String? = null
        val header = ByteArray(512)
        while (true) {
            if (!readFully(input, header)) break
            if (header.all { it == 0.toByte() }) break
            val size = octal(header, 124, 12)
            if (size < 0 || size > maxUnpacked) throw PackageException("package unpacks to more than ${maxUnpacked shr 20} MB")
            val type = header[156].toInt().toChar()
            val data = ByteArray(size.toInt())
            if (!readFully(input, data)) throw PackageException("truncated archive")
            val pad = ((512 - size % 512) % 512).toInt()
            // Not skipNBytes: that is Java 12+ and missing on Android before 14.
            if (pad > 0 && !readFully(input, ByteArray(pad))) throw PackageException("truncated archive")
            var name = longName ?: paxPath ?: headerName(header)
            when (type) {
                'L' -> { longName = String(data, Charsets.UTF_8).trimEnd('\u0000'); continue }
                'x' -> { paxPath = paxValue(data, "path"); continue }
                'g' -> continue
                '5' -> { longName = null; paxPath = null; continue }
                '0', '\u0000', '7' -> {}
                else -> throw PackageException("$name: only plain files and folders are allowed")
            }
            longName = null
            paxPath = null
            name = clean(name) ?: throw PackageException("unsafe path in archive: $name")
            if (name.isEmpty()) continue
            val base = name.substringAfterLast('/')
            if (base == ".DS_Store" || base.startsWith("._")) continue
            total += size
            if (total > maxUnpacked) throw PackageException("package unpacks to more than ${maxUnpacked shr 20} MB")
            if (files.size >= maxFiles) throw PackageException("package has more than $maxFiles files")
            files += name to data
        }
        val out = stripWrapper(files)
        if (out.map { it.first }.toSet().size != out.size) throw PackageException("a file appears twice in the archive")
        if (out.none { it.first == "manifest.json" }) throw PackageException("manifest.json is missing")
        if (out.none { it.first == "index.html" }) throw PackageException("index.html is missing")
        return out
    }

    /** A clean relative path, or null when it is absolute or climbs out. */
    fun clean(name: String): String? {
        if (name.startsWith("/") || name.contains('\\') || name.contains('\u0000')) return null
        val parts = mutableListOf<String>()
        for (p in name.split('/')) {
            when (p) {
                "", "." -> {}
                ".." -> return null
                else -> parts += p
            }
        }
        return parts.joinToString("/")
    }

    private fun stripWrapper(files: List<Pair<String, ByteArray>>): List<Pair<String, ByteArray>> {
        if (files.any { it.first == "manifest.json" }) return files
        val tops = files.map { it.first.substringBefore('/', "") }.toSet()
        if (tops.size != 1 || tops.first().isEmpty()) return files
        val top = tops.first() + "/"
        return files.map { it.first.removePrefix(top) to it.second }
    }

    private fun headerName(h: ByteArray): String {
        val name = cString(h, 0, 100)
        val magic = cString(h, 257, 6)
        val prefix = if (magic.startsWith("ustar")) cString(h, 345, 155) else ""
        return if (prefix.isEmpty()) name else "$prefix/$name"
    }

    private fun cString(b: ByteArray, off: Int, len: Int): String {
        var end = off
        while (end < off + len && b[end] != 0.toByte()) end++
        return String(b, off, end - off, Charsets.UTF_8)
    }

    private fun octal(b: ByteArray, off: Int, len: Int): Long {
        if (b[off].toInt() and 0x80 != 0) return -1 // base-256 sizes are far beyond our cap
        val s = cString(b, off, len).trim()
        return if (s.isEmpty()) 0 else s.toLongOrNull(8) ?: throw PackageException("bad size field in archive")
    }

    private fun paxValue(data: ByteArray, key: String): String? {
        val text = String(data, Charsets.UTF_8)
        var i = 0
        while (i < text.length) {
            val sp = text.indexOf(' ', i).takeIf { it > i } ?: return null
            val len = text.substring(i, sp).toIntOrNull() ?: return null
            if (len <= 0 || i + len > text.length) return null
            val rec = text.substring(sp + 1, i + len).trimEnd('\n')
            val (k, v) = rec.split('=', limit = 2).let { if (it.size == 2) it[0] to it[1] else return null }
            if (k == key) return v
            i += len
        }
        return null
    }

    private fun readFully(input: InputStream, buf: ByteArray): Boolean {
        var n = 0
        while (n < buf.size) {
            val r = input.read(buf, n, buf.size - n)
            if (r < 0) return false
            n += r
        }
        return true
    }
}

/** A game's graded result (spec 2.0 submitAnswer resultObj). Only reported; the host decides the reward. */
data class CustomResult(
    val score: Double? = null,
    val maxScore: Double? = null,
    val stars: Int? = null,
    val durationMs: Long? = null,
    val telemetry: JsonObject? = null,
    /** The right answer in words, for the child who missed it. */
    val answer: String? = null,
) {
    companion object {
        private val json = kotlinx.serialization.json.Json { ignoreUnknownKeys = true }

        /** Reads what a game passed to submitAnswer: a JSON object (or text holding one); anything else gives an empty result. */
        fun parse(text: String): CustomResult {
            val o = runCatching { json.parseToJsonElement(text) as? JsonObject }.getOrNull() ?: return CustomResult()
            fun num(k: String) = (o[k] as? kotlinx.serialization.json.JsonPrimitive)?.takeIf { !it.isString }?.content?.toDoubleOrNull()?.takeIf { it.isFinite() }
            return CustomResult(
                score = num("score"),
                maxScore = num("maxScore"),
                stars = num("stars")?.toInt()?.takeIf { it in 0..5 },
                durationMs = num("durationMs")?.toLong()?.takeIf { it >= 0 },
                telemetry = (o["telemetry"] as? JsonObject)?.takeIf { it.toString().length <= 16384 },
                answer = (o["answer"] as? kotlinx.serialization.json.JsonPrimitive)?.takeIf { it.isString }?.content?.trim()?.take(200)?.ifEmpty { null },
            )
        }
    }
}

/** What a child's settings pass to games (spec 2.0 accessibilityPrefs). */
@Serializable
data class GameAccessibility(
    val reducedMotion: Boolean = false,
    val colorblindMode: Boolean = false,
    val highContrast: Boolean = false,
)

/** Safe-area insets in CSS pixels. */
data class Insets(val top: Int = 0, val bottom: Int = 0, val left: Int = 0, val right: Int = 0)

/** Builds the config passed to window.MDM.init: spec 2.0 fields plus the 1.x ones, so both kinds of package read it. */
object CustomConfig {
    fun build(
        seed: String,
        grade: String,
        settings: JsonObject,
        locale: String,
        widthDp: Int,
        heightDp: Int,
        savedState: JsonObject = JsonObject(emptyMap()),
        accessibility: GameAccessibility = GameAccessibility(),
        insets: Insets = Insets(),
        replayMode: Boolean = false,
        permissions: List<String> = emptyList(),
    ): JsonObject = kotlinx.serialization.json.buildJsonObject {
        put("seed", kotlinx.serialization.json.JsonPrimitive(seed))
        put("grade", kotlinx.serialization.json.JsonPrimitive(grade))
        put("locale", kotlinx.serialization.json.JsonPrimitive(locale))
        put("levelIndex", kotlinx.serialization.json.JsonPrimitive(0))
        put("settings", settings)
        put("contentPayload", kotlinx.serialization.json.JsonArray(emptyList()))
        put("permissions", kotlinx.serialization.json.JsonArray(permissions.map { kotlinx.serialization.json.JsonPrimitive(it) }))
        put("savedState", savedState)
        put("accessibilityPrefs", kotlinx.serialization.json.buildJsonObject {
            put("reducedMotion", kotlinx.serialization.json.JsonPrimitive(accessibility.reducedMotion))
            put("colorblindMode", kotlinx.serialization.json.JsonPrimitive(accessibility.colorblindMode))
            put("highContrast", kotlinx.serialization.json.JsonPrimitive(accessibility.highContrast))
        })
        put("safeAreaInsets", kotlinx.serialization.json.buildJsonObject {
            put("top", kotlinx.serialization.json.JsonPrimitive(insets.top))
            put("bottom", kotlinx.serialization.json.JsonPrimitive(insets.bottom))
            put("left", kotlinx.serialization.json.JsonPrimitive(insets.left))
            put("right", kotlinx.serialization.json.JsonPrimitive(insets.right))
        })
        put("replayMode", kotlinx.serialization.json.JsonPrimitive(replayMode))
        put("replayState", kotlinx.serialization.json.JsonNull) // 1.x
        put("viewport", kotlinx.serialization.json.buildJsonObject { // 1.x
            put("width", kotlinx.serialization.json.JsonPrimitive(widthDp))
            put("height", kotlinx.serialization.json.JsonPrimitive(heightDp))
        })
    }

    /** The first of the package's locales that matches the device language, else the package's first. */
    fun locale(deviceTag: String, supported: List<String>): String {
        val lang = deviceTag.substringBefore('-').lowercase()
        return supported.firstOrNull { it.equals(deviceTag, ignoreCase = true) }
            ?.let { deviceTag }
            ?: supported.firstOrNull { it.substringBefore('-').lowercase() == lang }?.let { deviceTag }
            ?: supported.firstOrNull() ?: "en"
    }
}
