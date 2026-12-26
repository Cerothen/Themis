package io.github.cerothen.themis.agent

import android.os.Environment
import io.github.cerothen.themis.domain.DeviceEvent
import io.github.cerothen.themis.domain.EnrollmentTicket
import io.github.cerothen.themis.domain.LedgerKind
import io.github.cerothen.themis.domain.LiveScreen
import io.github.cerothen.themis.domain.LocalTempWindow
import io.github.cerothen.themis.domain.Mode
import io.github.cerothen.themis.domain.PinHash
import io.github.cerothen.themis.domain.UntrustedServerException
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.annotation.ConscryptMode
import kotlin.random.Random
import java.io.File
import java.time.Instant

/**
 * The app's client against a real server with sample data (see `make test-agent-live`):
 * enrolment, checked answers, rules, time, events, commands and refusing a different server.
 * Skipped unless THEMIS_TEST_SERVER is set.
 */
@ConscryptMode(ConscryptMode.Mode.OFF)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], application = AgentApp::class)
class LiveServerTest {
    private val base = System.getenv("THEMIS_TEST_SERVER").orEmpty()
    private val app: AgentApp get() = RuntimeEnvironment.getApplication() as AgentApp
    private val http = OkHttpClient()
    private var cookie = ""

    private fun send(method: String, path: String, body: RequestBody?): ByteArray =
        http.newCall(Request.Builder().url("$base/api/v1$path").header("Cookie", cookie).header("Origin", base).method(method, body).build()).execute().use { r ->
            val out = r.body.bytes()
            check(r.isSuccessful) { "$method $path: ${r.code} ${out.decodeToString()}" }
            r.headers("Set-Cookie").firstOrNull()?.let { cookie = it.substringBefore(';') }
            out
        }

    private fun admin(method: String, path: String, body: String? = null): JsonElement {
        val text = send(method, path, body?.toRequestBody("application/json".toMediaType())).decodeToString()
        return if (text.isBlank()) JsonObject(emptyMap()) else Json.parseToJsonElement(text)
    }

    @Before
    fun signIn() {
        assumeTrue("no server", base.isNotEmpty())
        FakeKeystore.install()
        admin("POST", "/auth/login", """{"username":"demo","password":"demo-demo-demo"}""")
    }

    private fun enrol(): String = runBlocking {
        val t = admin("POST", "/enrollments", """{"os":"android"}""").jsonObject
        val ticket = EnrollmentTicket.parse(t["qr"]!!.jsonPrimitive.content)!!
        app.store.clear()
        app.store.serverUrl = base
        app.store.caFingerprint = ticket.caFingerprint
        app.client.reconfigure()
        app.client.enroll(ticket.token, "Test tablet")
        app.store.deviceId!!
    }

    private val status = DeviceStatus("device_owner", "America/Toronto", 80, "d99.01.010000", "14", 34, "", listOf(Capability("blocking.app_block", true)))

    /** Every game of the server comes with a picture, and the app stores and draws it. */
    @Test
    fun picturesOfBuiltInGames(): Unit = runBlocking {
        val id = enrol()
        fun list(path: String) = admin("GET", path).let { (it as? JsonObject)?.get("items")?.jsonArray ?: it.jsonArray }.map { it.jsonObject }
        val games = list("/games").filter { it["type"]!!.jsonPrimitive.content == "builtin" }.map { it["id"]!!.jsonPrimitive.content }
        val child = admin("POST", "/children", """{"name":"Pictures","grade":"3","arcade":[${games.joinToString { """{"gameId":"$it"}""" }}],"avatarKind":"symbol","avatarSymbol":"","reducedMotion":false,"colorblindMode":false,"highContrast":false}""").jsonObject["id"]!!.jsonPrimitive.content
        val policy = admin("POST", "/policies", """{"name":"Pictures","kind":"child","settings":{"games.arcade":true},"items":[]}""").jsonObject["id"]!!.jsonPrimitive.content
        admin("POST", "/locks", """{"kind":"child","id":"$child"}""")
        admin("PUT", "/children/$child/policies", """{"policyIds":["$policy"]}""")
        admin("POST", "/locks", """{"kind":"device","id":"$id"}""")
        admin("PUT", "/devices/$id/assignment", """{"loginMode":"default_child","defaultChildId":"$child","childIds":["$child"]}""")
        app.client.checkin(status)
        app.store.received = app.client.bundle()
        val stored = app.store.rules!!
        assertEquals(29, stored.customGames.size)
        Avatars.sync(app, app.client, stored)
        assertEquals(emptyList<String>(), stored.customGames.filter { Avatars.bitmap(app, it) == null }.map { it.gameId })
    }

    @Test
    fun enrolsAndSyncs(): Unit = runBlocking {
        val id = enrol()
        val child = admin("GET", "/children").let { (it as? JsonObject)?.get("items")?.jsonArray ?: it.jsonArray }.first().jsonObject["id"]!!.jsonPrimitive.content
        admin("POST", "/locks", """{"kind":"device","id":"$id"}""")
        admin("PUT", "/devices/$id/assignment", """{"loginMode":"default_child","defaultChildId":"$child","childIds":["$child"]}""")

        val first = app.client.checkin(status)
        val b = app.client.bundle()
        assertEquals(first.revision, b.revision)
        assertEquals(id, b.device.id)
        assertEquals(child, b.device.defaultChildId)
        app.store.received = b
        assertEquals(child, app.enforcer.childId())
        val policy = app.enforcer.policy()!!
        assertNotNull(policy.child)
        assertNotNull(PinHash.decodeOrNull(b.device.overridePinHash))
        assertTrue(app.store.clock.contactAt > 0)

        // Time: what this device used comes back as the child's own on the server.
        app.enforcer.record(child, listOf(LedgerKind.USED to 120L, LedgerKind.EARNED to 60L), policy.slot?.ref ?: "outside/2026-01-01")
        val mine = app.store.ledger
        app.client.uploadLedger(mine)
        app.client.uploadLedger(mine) // repeats are ignored
        val shared = app.client.shared()
        assertEquals(mine.maxOf { it.seq }, shared.ledgerSeq)
        assertNotNull(shared.child(child))

        val now = Instant.now().toString()
        val day = policy.today.toString()
        val sent = listOf(
            DeviceEvent(DeviceEvent.USAGE, child, day = day, packageName = "com.example.game", seconds = 300),
            DeviceEvent(DeviceEvent.USAGE, child, day = day, packageName = "arcade:arithmetic", seconds = 60),
            DeviceEvent(DeviceEvent.DNS, child, day = day, domain = "example.com", app = "", queries = 3, blocked = 1),
            DeviceEvent(DeviceEvent.WEB, child, now, seq = app.store.takeSeq(), url = "https://example.com/a", browser = "com.android.chrome"),
            DeviceEvent(DeviceEvent.CALL, child, now, seq = 7, number = "555", direction = "incoming", durationS = 5, emergency = false),
            DeviceEvent(DeviceEvent.LOCATION, child, now, lat = 43.6, lon = -79.4, accuracyM = 10.0, history = true),
            DeviceEvent(DeviceEvent.OVERUSE, child, now, seconds = 120),
            DeviceEvent(DeviceEvent.SERVER_UNTRUSTED, at = now),
            DeviceEvent(DeviceEvent.APP_REQUEST, child, now, packageName = "com.example.app", label = "Example"),
        )
        assertEquals(ServerClient.EventsResult(sent.size, 0), app.client.sendEvents(sent))

        val until = Instant.now().plusSeconds(600).toString()
        val temp = LocalTempWindow(java.util.UUID.randomUUID().toString(), child, Mode.UNLIMITED, startsAt = now, endsAt = until)
        app.client.putTemp(temp)
        assertTrue(app.client.bundle().child(child)!!.segments.any { it.windowRef == temp.ref && it.mode == Mode.UNLIMITED })
        app.client.endTemp(temp.id)

        val hash = PinHash.create("4321").encode()
        app.client.putCredential(child, "pin", hash)
        assertEquals(hash, app.client.bundle().child(child)!!.credential!!.hash)

        app.client.putNow(NowReport(child, "limited", 60, "com.example.game"))
        assertTrue(app.client.gameStates(child).none { it.gameId == "none" })
        app.client.latestApp()
    }

    /** Pictures of a live view go over the open web socket once a signed answer allowed it. */
    @Test
    fun sendsPicturesOverTheSocket(): Unit = runBlocking {
        val id = enrol()
        val open = kotlinx.coroutines.CompletableDeferred<Unit>()
        val ws = app.client.openSocket(object : okhttp3.WebSocketListener() {
            override fun onOpen(webSocket: okhttp3.WebSocket, response: okhttp3.Response) { open.complete(Unit) }
        })
        open.await()
        assertTrue(app.client.sendLiveFrame(byteArrayOf(1)).run { keepSharing && tiles })
        app.store.serverUrl = "http://127.0.0.1:1" // a request would fail now
        assertTrue(app.client.sendLiveFrame(byteArrayOf(1, 2)).run { keepSharing && tiles && !whole })
        // What changed in a picture that the server doesn't have isn't shown to anybody.
        assertTrue(app.client.sendLiveFrame(LiveScreen.message(1, 1, 640, 400, IntArray(0), ByteArray(0))).run { keepSharing && whole })
        app.store.serverUrl = base
        assertEquals(2, send("GET", "/devices/$id/live", null).size)
        app.client.stopLive()
        ws.cancel()
    }

    @Test
    fun runsCommands(): Unit = runBlocking {
        val id = enrol()
        app.client.checkin(status)
        val sent = admin("POST", "/devices/$id/commands", """{"kind":"message","payload":{"title":"Hi","body":"There"}}""").jsonObject["id"]!!.jsonPrimitive.content
        val got = app.client.pendingCommands().single()
        assertEquals(sent, got.id)
        app.client.commandResult(got.id, true, buildJsonObject { put("message", "ok") })
        assertTrue(app.client.pendingCommands().isEmpty())
        assertTrue(app.client.checkin(status).pendingCommands == 0)
    }

    @Test
    @Config(sdk = [29])
    fun movesFilesBothWays(): Unit = runBlocking {
        shadowOf(app).grantPermissions(android.Manifest.permission.WRITE_EXTERNAL_STORAGE)
        val id = enrol()
        app.client.checkin(status)
        val root = Environment.getExternalStorageDirectory().canonicalFile
        val bytes = Random(1).nextBytes(2_500_000) // more than two chunks
        val form = MultipartBody.Builder().setType(MultipartBody.FORM).addFormDataPart("path", "$root/in.bin")
            .addFormDataPart("file", "in.bin", bytes.toRequestBody("application/octet-stream".toMediaType())).build()
        send("POST", "/devices/$id/uploads", form)
        val up: String
        DeviceFiles.run(app, app.client, app.client.pendingCommands().single().also { up = it.id })
        app.client.commandResult(up, true, JsonObject(emptyMap()))
        assertArrayEquals(bytes, root.resolve("in.bin").readBytes())

        val t = admin("POST", "/devices/$id/transfers", """{"path":"$root/in.bin"}""").jsonObject["id"]!!.jsonPrimitive.content
        DeviceFiles.run(app, app.client, app.client.pendingCommands().single())
        assertArrayEquals(bytes, send("GET", "/transfers/$t/content", null))
    }

    /** An app in several parts arrives in the library as one file that this app can install again. */
    @Test
    fun backsUpAnApp(): Unit = runBlocking {
        val id = enrol()
        app.client.checkin(status)
        val dir = File(app.cacheDir, "installed").apply { mkdirs() }
        val apk = File("../../../server/internal/app/testdata/small.apk")
        val pkg = "com.example.game"
        val extra = File(dir, "split_config.arm64_v8a.apk").apply { writeBytes(Random(2).nextBytes(2_500_000)) }
        val info = android.content.pm.PackageInfo().apply {
            packageName = pkg
            applicationInfo = android.content.pm.ApplicationInfo().apply {
                packageName = pkg
                publicSourceDir = apk.path
                sourceDir = apk.path
                splitNames = arrayOf("config.arm64_v8a")
                splitPublicSourceDirs = arrayOf(extra.path)
            }
        }
        shadowOf(app.packageManager).installPackage(info)
        app.client.putApps(listOf(ServerClient.InstalledApp(pkg, "Small", launchable = true)))
        val sent = admin("POST", "/devices/$id/commands", """{"kind":"backup_app","payload":{"package":"$pkg"}}""").jsonObject["id"]!!.jsonPrimitive.content
        app.client.commandResult(sent, true, AppBackup.run(app, app.client.pendingCommands().single().id, pkg))

        val r = admin("GET", "/devices/$id/commands/$sent").jsonObject
        assertEquals(r.toString(), "done", r["status"]!!.jsonPrimitive.content)
        val file = r["result"]!!.jsonObject["fileId"]!!.jsonPrimitive.content
        admin("POST", "/devices/$id/commands", """{"kind":"install_app","payload":{"source":"file","id":"$file"}}""")
        val back = File(dir, "back.apks").also { app.client.downloadAppFile(file, it) }
        java.util.zip.ZipFile(back).use { zip ->
            assertEquals(listOf("base.apk", "split_config.arm64_v8a.apk"), zip.entries().asSequence().map { it.name }.toList())
            assertArrayEquals(apk.readBytes(), zip.getInputStream(zip.getEntry("base.apk")).readBytes())
            assertArrayEquals(extra.readBytes(), zip.getInputStream(zip.getEntry("split_config.arm64_v8a.apk")).readBytes())
        }
        assertTrue("nothing stays behind", app.cacheDir.list().orEmpty().none { it.startsWith("backup-") })
    }

    @Test
    fun sendsItsLogWhileSomebodyReads(): Unit = runBlocking {
        val id = enrol()
        app.client.checkin(status.copy(debug = true))
        fun page(after: String = "") = admin("GET", "/devices/$id/logs$after").jsonObject
        fun JsonObject.lines() = (get("lines") as? kotlinx.serialization.json.JsonArray).orEmpty().map { it.jsonPrimitive.content }
        page()
        DebugLog.i("Test", "kept from before")
        val stream = LogStream(app, app.client, this, everyMs = 50)
        assertTrue(stream.start())
        try {
            suspend fun waitFor(text: String, after: () -> String = { "" }) = kotlinx.coroutines.withTimeout(15_000) {
                while (true) { val p = page(after()); if (p.lines().any { text in it }) return@withTimeout p; kotlinx.coroutines.delay(100) }
                @Suppress("UNREACHABLE_CODE") error("")
            }
            val first = waitFor("kept from before")
            DebugLog.i("Test", "while reading")
            val next = waitFor("while reading") { "?epoch=${first["epoch"]}&after=${first["next"]}" }
            assertTrue("only what is new", next.lines().none { "kept from before" in it })
        } finally {
            stream.stop()
        }
    }

    @Test
    fun refusesAnotherServer(): Unit = runBlocking {
        enrol()
        app.client.checkin(status)
        app.store.caFingerprint = "00".repeat(32)
        app.store.serverChain = null
        app.client.reconfigure()
        val e = runCatching { app.client.checkin(status) }.exceptionOrNull()
        assertTrue("$e", e is UntrustedServerException)
        assertTrue(app.store.untrustedUnreported)
    }

    @Test
    fun letsGoWhenRemoved(): Unit = runBlocking {
        val id = enrol()
        app.client.checkin(status)
        val pin = admin("GET", "/devices/$id/pin").jsonObject["pin"]!!.jsonPrimitive.content
        admin("DELETE", "/devices/$id?pin=$pin")
        app.client.reconfigure()
        val e = runCatching { app.client.checkin(status) }.exceptionOrNull()
        assertTrue("$e", e is RevokedException || e is NotAcceptedException)
    }
}
