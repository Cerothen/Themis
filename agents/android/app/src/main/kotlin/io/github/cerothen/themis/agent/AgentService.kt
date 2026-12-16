package io.github.cerothen.themis.agent

import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.IntentFilter
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.BatteryManager
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import android.os.SystemClock
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import io.github.cerothen.themis.domain.LedgerKind
import io.github.cerothen.themis.domain.Policy
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.withContext
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import kotlinx.serialization.json.put
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import io.github.cerothen.themis.domain.UsageMeter
import java.time.LocalDate
import java.time.ZoneId
import java.util.TimeZone

/**
 * The always-running agent: shows the permanent managed-device notice, enforces the policy on a
 * tick and on every app switch, checks in (every 5 min with the screen on, 20 min with it off)
 * and keeps a WebSocket open for commands while the screen is on. To save battery the socket
 * closes [SOCKET_LINGER_MS] after the screen goes off (not during a live session); then the
 * server reaches the device through a wake-up push (UnifiedPush or FCM), if set up, or at the
 * next check-in. A wake-up reopens the socket for [SOCKET_LINGER_MS].
 */
class AgentService : Service() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    private val wake = Channel<Unit>(Channel.CONFLATED)
    private val socketWake = Channel<Unit>(Channel.CONFLATED)
    /** Keep the socket open until this time (elapsedRealtime) even with the screen off. */
    @Volatile private var socketUntil = 0L
    private fun keepSocket() { socketUntil = SystemClock.elapsedRealtime() + SOCKET_LINGER_MS; socketWake.trySend(Unit) }
    private val socketWanted get() = screenOn || live?.isActive == true || SystemClock.elapsedRealtime() < socketUntil
    private val app get() = AgentApp.from(this)
    private val meter = UsageMeter()
    private var lastRemaining: Long? = null
    private var nextCheckinAt = 0L
    @Volatile private var socket: WebSocket? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        running = this
        val type = if (Build.VERSION.SDK_INT >= 34) ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE else 0
        ServiceCompat.startForeground(this, NOTIFY_ID, notice(null), type)
        registerReceiver(screenReceiver, IntentFilter().apply {
            addAction(Intent.ACTION_SCREEN_OFF)
            addAction(Intent.ACTION_SCREEN_ON)
            addAction(Intent.ACTION_USER_PRESENT)
        })
        scope.launch { runCatching { LockPassword.ensureToken(this@AgentService) } }
        scope.launch { runCatching { NetworkControl.reapply(this@AgentService) } }
        scope.launch { enforceLoop() }
        scope.launch { socketLoop() }
        LocationReporter.selfGrant(this, app.enforcer)
        CallControl.selfGrant(app.enforcer)
        // A new call (above all an emergency call) is uploaded at once, so parents hear quickly.
        runCatching {
            contentResolver.registerContentObserver(android.provider.CallLog.Calls.CONTENT_URI, true, object : android.database.ContentObserver(android.os.Handler(mainLooper)) {
                override fun onChange(selfChange: Boolean) { nextCheckinAt = 0; wake.trySend(Unit) }
            })
        }
        location.start()
    }

    private val location by lazy { LocationReporter(this, scope, app.client) }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_CHECKIN) { nextCheckinAt = 0; keepSocket() }
        wake.trySend(Unit)
        return START_STICKY
    }

    /** Shared tablets: forget the child at screen off and ask again at unlock. */
    private val screenReceiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            // The child may have used another device meanwhile: fetch their shared time first.
            if (intent.action == Intent.ACTION_SCREEN_ON || intent.action == Intent.ACTION_USER_PRESENT) { sharedDue = true; wake.trySend(Unit); socketWake.trySend(Unit) }
            if (intent.action == Intent.ACTION_SCREEN_OFF) keepSocket()
            val e = app.enforcer
            if (!e.asksForChild) return
            when (intent.action) {
                Intent.ACTION_SCREEN_OFF -> app.store.sessionChildId = null
                Intent.ACTION_USER_PRESENT -> if (e.childId() == null) ChildPickerActivity.show(context)
            }
            wake.trySend(Unit)
        }
    }

    override fun onDestroy() { runCatching { unregisterReceiver(screenReceiver) }; running = null; scope.cancel(); socket?.close(1001, null); super.onDestroy() }

    private val screenOn get() = getSystemService(PowerManager::class.java).isInteractive

    /** Fetch the children's shared time at the next loop (screen on, or another device uploaded). */
    @Volatile private var sharedDue = false
    private var lastQuickUpload = 0L

    private suspend fun enforceLoop() {
        while (true) {
            try { tick() } catch (e: Exception) { Log.w(TAG, "tick failed", e) }
            if (SystemClock.elapsedRealtime() >= nextCheckinAt) checkin()
            else {
                if (sharedDue) { sharedDue = false; runCatching { syncShared() }.onFailure { Log.w(TAG, "shared time", it) } }
                quickUpload()
            }
            // Battery: a lingering socket closes once it is no longer wanted.
            if (socket != null && !socketWanted) { socket?.close(1000, "screen off"); DebugLog.i(TAG, "socket closed to save battery") }
            // Tick often while the screen is on so countdowns and blocks are prompt. With it off
            // nothing counts down, so wake only for the next check-in or a lingering socket.
            val wait = when {
                screenOn -> 15_000L
                socket != null -> 60_000L
                else -> (nextCheckinAt - SystemClock.elapsedRealtime()).coerceIn(15_000L, 5 * 60_000L)
            }
            withTimeoutOrNull(wait) { wake.receive() }
        }
    }

    private var lastTier: Tier? = null
    private var lastNoticeKey: String? = null

    private fun tick() {
        val e = app.enforcer
        // Lost control (e.g. accessibility turned off): check in now so guardians hear about it.
        val tier = e.tier
        if (lastTier != null && tier < lastTier!!) nextCheckinAt = 0
        lastTier = tier
        var policy = e.policy()
        if (e.bankStep(policy)) policy = e.policy()
        offerBank(policy)
        // An arcade game runs inside this app but uses screen time: count it as its own "app".
        val arcade = ArcadeActivity.playing?.let(ArcadeActivity::packageOf)
        val fg = if (!screenOn) null else e.foregroundPackage().let { p -> if (arcade != null && (p == null || p == packageName)) arcade else p }
        val verdict = fg?.let { policy?.verdict(it) }
        val counted = verdict is io.github.cerothen.themis.domain.Verdict.Allow && verdict.counted
        meter.observe(SystemClock.elapsedRealtime(), counted, policy?.occurrence?.ref, screenOn)
        e.record(meter.drain())
        recordUsage(fg)
        e.apply(policy, fg)
        e.noteOveruse(policy)
        val remaining = policy?.remainingSeconds
        Policy.warningsCrossed(lastRemaining, remaining).forEach(::warn)
        lastRemaining = remaining
        // Re-post the permanent notice only when its text changes.
        val n = notice(policy)
        val key = "${n.extras.getCharSequence(Notification.EXTRA_TITLE)}|${n.extras.getCharSequence(Notification.EXTRA_TEXT)}"
        if (key != lastNoticeKey) { lastNoticeKey = key; getSystemService(NotificationManager::class.java).notify(NOTIFY_ID, n) }
        reportNow(policy, fg)
    }

    private var lastNow: NowReport? = null
    private var lastNowAt = 0L

    /** Tells the dashboard who is using the tablet and the time left, when that changes. */
    private fun reportNow(policy: Policy?, fg: String?) {
        val e = app.enforcer
        val child = e.childId()
        val state = when {
            !screenOn -> "screen_off"
            System.currentTimeMillis() < app.store.pausedUntil || policy?.paused == true -> "paused"
            e.asksForChild && child == null -> "choose_child"
            policy == null -> "no_rules"
            policy.blockReason != null -> "locked"
            policy.remainingSeconds != null -> "limited"
            else -> "unlimited"
        }
        val remaining = policy?.remainingSeconds?.takeIf { state == "limited" }?.coerceAtLeast(0)
        val now = NowReport(child, state, remaining, fg?.takeIf { screenOn && it != packageName })
        val last = lastNow
        val elapsed = SystemClock.elapsedRealtime() - lastNowAt
        val changed = last == null || last.copy(remainingSeconds = null) != now.copy(remainingSeconds = null)
        val minuteTick = last?.remainingSeconds != null && remaining != null && last.remainingSeconds / 60 != remaining / 60 && elapsed >= 55_000
        if (!changed && !minuteTick && elapsed < 10 * 60_000L) return
        lastNow = now
        lastNowAt = SystemClock.elapsedRealtime()
        scope.launch {
            try { app.client.putNow(now) } catch (ex: Exception) { lastNow = null; Log.w(TAG, "now report failed", ex) }
        }
    }

    private val appUsage = io.github.cerothen.themis.domain.AppUsageMeter()

    /** Per-app screen time for the usage report. Our own screens and the system UI don't count. */
    private fun recordUsage(fg: String?) {
        val today = LocalDate.now()
        val pkg = fg?.takeUnless { it == packageName || it == "com.android.systemui" || it == "android" }
        appUsage.observe(SystemClock.elapsedRealtime(), today.toString(), app.enforcer.childId(), pkg)
        val keep = (0L..2L).map { today.minusDays(it).toString() }.toSet()
        val before = app.store.usage
        val after = appUsage.drainInto(before, keep)
        if (after != before) app.store.usage = after
    }

    private suspend fun checkin() {
        val s = app.store
        SyncStatus.running = true
        try {
            val r = app.client.checkin(status())
            SyncStatus.record("Check-in", null)
            SyncStatus.lastCheckinAt = System.currentTimeMillis()
            runCatching { LockPassword.ensureToken(this) }
            s.checkinScreenOnSec = r.checkinScreenOnSec
            s.checkinScreenOffSec = r.checkinScreenOffSec
            SyncStatus.step("Commands") { if (r.pendingCommands > 0 && socket == null) app.client.pendingCommands().forEach { handle(it, viaSocket = false) } }
            SyncStatus.step("Rules") { syncRules() }
            // Retried every check-in, so a download that failed once is not stuck until the rules change.
            s.rules?.let { b ->
                SyncStatus.step("Custom games") { CustomGameFiles.sync(this, app.client, b.customGames) }
                SyncStatus.step("Profile pictures") { Avatars.sync(this, app.client, b.children) }
            }
            SyncStatus.step("Upload time, usage and history") { uploadLedger(); lastQuickUpload = SystemClock.elapsedRealtime() }
            SyncStatus.step("Time from other devices") { syncShared() }
            SyncStatus.step("Upload custom game sessions") { uploadCustomSessions() }
            SyncStatus.step("Saved game progress") { GameStates.uploadPending(this, app.client) }
            SyncStatus.step("Installed apps") { reportApps() }
            location.start()
            SyncStatus.step("Location") { location.flush() }
            SyncStatus.step("Wake-up setup") { WakePush.sync(this, r.wake) }
            SyncStatus.step("App update check") { Updater.check(this, force = false).also { Log.i(TAG, "update check: ${it.message}") } }
        } catch (e: Exception) {
            SyncStatus.record("Check-in", e)
            Log.w(TAG, "check-in failed", e)
        } finally {
            SyncStatus.running = false
        }
        val sec = if (screenOn) s.checkinScreenOnSec else s.checkinScreenOffSec
        nextCheckinAt = SystemClock.elapsedRealtime() + sec * 1000L
    }

    /** Sends the installed-app list when it has changed since the last report. */
    private suspend fun reportApps() {
        val apps = app.enforcer.installedApps()
        val hash = 31 * apps.hashCode() + 2 // + 2: report once more after the update that added icons
        if (hash == app.store.appsHash) return
        val missing = app.client.putApps(apps)
        for (pkg in missing.take(200)) {
            val png = app.enforcer.iconPng(pkg) ?: continue
            runCatching { app.client.putIcon(pkg, png) }.onFailure { Log.w(TAG, "icon upload failed for $pkg", it) }
        }
        app.store.appsHash = hash
    }

    /** The children's time from their other devices (limits and the bank are per child). */
    private suspend fun syncShared() {
        app.client.sharedTime()?.let { app.store.shared = it; wake.trySend(Unit) }
    }

    /**
     * While a child with limits uses this device, send its time every minute so their other
     * devices see it (they are told and fetch it). Otherwise uploads wait for the check-in.
     */
    private suspend fun quickUpload() {
        val now = SystemClock.elapsedRealtime()
        if (!screenOn || now - lastQuickUpload < 60_000) return
        val p = app.enforcer.policy() ?: return
        val limited = p.child != null && (p.remainingSeconds != null || p.child!!.appLimits.isNotEmpty())
        if (!limited) return
        lastQuickUpload = now
        runCatching { uploadLedger() }.onFailure { Log.w(TAG, "quick upload", it) }
    }

    private suspend fun uploadLedger() {
        val s = app.store
        val pending = s.ledger.filter { it.deviceSeq > s.uploadedSeq }.take(1000)
        val attempts = s.attempts.take(500)
        val usage = s.usage
        val web = s.web.take(1000)
        val today = LocalDate.now()
        val dns = app.dnsLog.drainInto(s.dns, (0L..2L).map { today.minusDays(it).toString() }.toSet()).also { s.dns = it }
            .sortedByDescending { it.day }.take(5000)
        val temp = s.localTemp.filter { !it.uploaded }
        // First run: start from the newest call so old history isn't uploaded.
        if (s.uploadedCallId < 0) s.uploadedCallId = CallControl.newCalls(this, 0, null, Int.MAX_VALUE).maxOfOrNull { it.id } ?: 0
        val calls = CallControl.newCalls(this, s.uploadedCallId, app.enforcer.childId())
        calls.lastOrNull { it.emergency && it.direction == "outgoing" }?.let { s.lastEmergencyCallAt = maxOf(s.lastEmergencyCallAt, java.time.Instant.parse(it.startedAt).toEpochMilli()) }
        val overuse = s.overuse.filter { !it.sent }
        if (pending.isEmpty() && attempts.isEmpty() && usage.isEmpty() && web.isEmpty() && dns.isEmpty() && temp.isEmpty() && calls.isEmpty() && overuse.isEmpty()) return
        app.client.uploadLedger(pending, attempts, usage, web, dns, temp.map(ServerClient.UploadTempWindow::of), calls, overuse)
        if (overuse.isNotEmpty()) app.enforcer.overuseSent(overuse)
        if (calls.isNotEmpty()) s.uploadedCallId = calls.maxOf { it.id }
        if (temp.isNotEmpty()) s.markTempUploaded(temp.map { it.window.id }.toSet())
        if (web.isNotEmpty()) app.enforcer.dropWebVisits(web.map { it.deviceSeq }.toSet())
        if (pending.isNotEmpty()) s.uploadedSeq = pending.maxOf { it.deviceSeq }
        if (attempts.isNotEmpty()) app.enforcer.dropAttempts(attempts.map { it.deviceSeq }.toSet())
    }

    private suspend fun uploadCustomSessions() {
        val items = app.store.customSessions.take(500)
        if (items.isEmpty()) return
        app.client.uploadCustomSessions(items)
        app.store.dropCustomSessions(items.map { it.id }.toSet())
    }

    private suspend fun syncRules() {
        val s = app.store
        app.client.rules(s.rules?.revision)?.let {
            s.rules = it
            SyncStatus.lastRulesChangeAt = System.currentTimeMillis()
            runCatching { Avatars.sync(this, app.client, it.children) }
            runCatching { CustomGameFiles.sync(this, app.client, it.customGames) }.onFailure { e -> Log.w(TAG, "custom games", e) }
            NetworkControl.apply(this, it.network)
            wake.trySend(Unit)
            if (screenOn && app.enforcer.asksForChild && app.enforcer.childId() == null) ChildPickerActivity.show(this)
        }
    }

    fun status(): DeviceStatus {
        val e = app.enforcer
        val battery = getSystemService(BatteryManager::class.java).getIntProperty(BatteryManager.BATTERY_PROPERTY_CAPACITY)
        return DeviceStatus(
            controlTier = e.tier.wire,
            timezone = TimeZone.getDefault().id,
            battery = battery.takeIf { it in 0..100 },
            appVersion = packageManager.getPackageInfo(packageName, 0).versionName,
            osVersion = Build.VERSION.RELEASE,
            sdk = Build.VERSION.SDK_INT,
            phoneNumber = CallControl.ownNumber(this),
            capabilities = e.capabilities(),
        )
    }

    // --- WebSocket -------------------------------------------------------------------------

    private suspend fun socketLoop() {
        var backoff = 5_000L
        while (true) {
            // Battery: no socket with the screen off; a wake-up push or check-in covers that time.
            while (!socketWanted) socketWake.receive()
            val closed = Channel<Unit>(1)
            try {
                socket = app.client.openSocket(object : WebSocketListener() {
                    override fun onOpen(webSocket: WebSocket, response: Response) { backoff = 5_000L; SyncStatus.socketConnected = true }
                    override fun onMessage(webSocket: WebSocket, text: String) { scope.launch { onSocketMessage(text) } }
                    override fun onClosed(webSocket: WebSocket, code: Int, reason: String) { closed.trySend(Unit) }
                    override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) { closed.trySend(Unit) }
                })
                closed.receive()
            } catch (e: Exception) {
                Log.w(TAG, "socket failed", e)
            }
            socket = null
            SyncStatus.socketConnected = false
            if (!socketWanted) { backoff = 5_000L; continue }
            withTimeoutOrNull(backoff) { socketWake.receive() }
            backoff = (backoff * 2).coerceAtMost(5 * 60_000L)
        }
    }

    private suspend fun onSocketMessage(text: String) {
        val env = runCatching { app.client.json.decodeFromString(Envelope.serializer(), text) }.getOrNull() ?: return
        when (env.type) {
            "command" -> env.data?.let { handle(app.client.json.decodeFromJsonElement(Command.serializer(), it), viaSocket = true) }
            "rules.changed" -> runCatching { syncRules() }
            "time.changed" -> runCatching { syncShared() }
            "live_input" -> if (live?.isActive == true && liveControl) env.data?.let {
                runCatching { RemoteControl.perform(this, app.client.json.decodeFromJsonElement(RemoteInput.serializer(), it)) }
            }
            "app.updated" -> runCatching { Updater.check(this, force = false) }
            "ping" -> send(Envelope("pong", env.id))
        }
    }

    private fun send(env: Envelope) { socket?.send(app.client.json.encodeToString(Envelope.serializer(), env)) }

    // --- Commands ---------------------------------------------------------------------------

    private suspend fun handle(cmd: Command, viaSocket: Boolean) {
        if (cmd.kind == "offboard" || cmd.kind == "wipe") return endEnrollment(cmd)
        val s = app.store
        val p = cmd.payload as? JsonObject
        fun str(k: String) = p?.get(k)?.jsonPrimitive?.content
        var extra: JsonObject? = null
        val result: Pair<Boolean, String?> = try {
            when (cmd.kind) {
                "lock" -> { app.enforcer.lockNow(); true to null }
                "sync" -> { nextCheckinAt = 0; true to null }
                "pause_restrictions" -> {
                    val min = p?.get("minutes")?.jsonPrimitive?.int ?: 60
                    s.pausedUntil = System.currentTimeMillis() + min * 60_000L; true to null
                }
                "resume_restrictions" -> { s.pausedUntil = 0; true to null }
                "suspend_app" -> { s.manualSuspended = s.manualSuspended + str("package")!!; true to null }
                "unsuspend_app" -> { s.manualSuspended = s.manualSuspended - str("package")!!; true to null }
                "rotate_pin" -> { syncRules(); true to null }
                "answer_time_request" -> {
                    val approved = p?.get("approved")?.jsonPrimitive?.content == "true"
                    val minutes = p?.get("minutes")?.jsonPrimitive?.int ?: 0
                    val note = answerTimeRequest(str("childId"), approved, minutes)
                    extra = buildJsonObject { put("message", note) }
                    true to null
                }
                "adjust_time" -> {
                    val secs = p?.get("seconds")?.jsonPrimitive?.long ?: 0L
                    val why = adjustTime(str("childId"), secs, str("note"))
                    if (why.second) { extra = buildJsonObject { put("message", why.first) }; true to null } else false to why.first
                }
                "adjust_bank" -> {
                    val why = adjustBank(str("childId"), p?.get("seconds")?.jsonPrimitive?.long ?: 0L, str("note"))
                    if (why.second) { extra = buildJsonObject { put("message", why.first) }; true to null } else false to why.first
                }
                "install_app" -> {
                    val msg = AppInstaller.install(
                        this, str("apkId")!!, str("package")!!, str("label")?.ifEmpty { null } ?: str("package")!!,
                        str("sha256")!!, p?.get("minSdk")?.jsonPrimitive?.int ?: 0,
                    )
                    extra = buildJsonObject { put("message", msg) }; true to null
                }
                "uninstall_app" -> { val msg = AppInstaller.uninstall(this, str("package")!!); extra = buildJsonObject { put("message", msg) }; true to null }
                "set_lock_password" -> {
                    val why = LockPassword.set(this, str("password") ?: "")
                    if (why != null) false to why
                    else { extra = buildJsonObject { put("message", if (str("password").isNullOrEmpty()) "Screen lock removed" else "Screen lock set") }; true to null }
                }
                "unlock_screen" -> { val note = Offboarding.unlockScreen(this@AgentService); extra = buildJsonObject { put("message", note) }; true to null }
                "update_app" -> when (val o = Updater.check(this, force = true)) {
                    is Updater.Outcome.Refused -> false to o.message
                    else -> { extra = buildJsonObject { put("message", o.message) }; true to null }
                }
                "ring" -> { withContext(Dispatchers.Main) { Ringer.start(this@AgentService) }; true to null }
                "stop_ring" -> { withContext(Dispatchers.Main) { Ringer.stop(this@AgentService) }; true to null }
                "locate" -> {
                    val note = kotlinx.coroutines.withTimeoutOrNull(60_000L) {
                        kotlinx.coroutines.suspendCancellableCoroutine { k -> location.locateNow { if (k.isActive) k.resumeWith(Result.success(it)) } }
                    } ?: "No location fix within a minute"
                    extra = buildJsonObject { put("message", note) }; true to null
                }
                "message" -> {
                    val title = str("title").orEmpty()
                    val body = str("body").orEmpty()
                    if (p?.get("fullScreen")?.jsonPrimitive?.content == "true") AlertActivity.show(this, AlertActivity.Kind.MESSAGE, title, body)
                    else AlertActivity.notify(this, title, body)
                    true to null
                }
                "start_live_share" -> {
                    val control = p?.get("control")?.jsonPrimitive?.booleanOrNull == true
                    val canControl = control && RemoteControl.available()
                    startLive(canControl)
                    if (control && !canControl) extra = buildJsonObject { put("message", "View only: control needs the accessibility service on") }
                    true to null
                }
                "stop_live_share" -> { live?.cancel(); true to null }
                "screenshot" -> {
                    val jpeg = try {
                        ScreenCapture.frame(this)
                    } finally {
                        if (live?.isActive != true) ScreenCapture.done(this)
                    }
                    tellChild("Your screen was captured", "A parent asked for a screenshot of this tablet.")
                    val id = app.client.uploadScreenshot(cmd.id, jpeg)
                    extra = buildJsonObject { put("screenshotId", id) }
                    true to null
                }
                else -> false to "not supported by this app version yet"
            }
        } catch (e: Exception) {
            false to (e.message ?: e.javaClass.simpleName)
        }
        wake.trySend(Unit)
        val res: JsonObject? = result.second?.let { buildJsonObject { put("error", it) } } ?: extra
        val data: JsonElement = buildJsonObject {
            put("ok", result.first)
            res?.let { put("result", it) }
        }
        if (viaSocket && socket != null) send(Envelope("ack", cmd.id, data))
        else runCatching { app.client.ack(cmd.id, result.first, res) }
    }

    // --- Notifications ----------------------------------------------------------------------

    private fun notice(policy: Policy?): Notification {
        val open = PendingIntent.getActivity(this, 0, TodayActivity.intent(this), PendingIntent.FLAG_IMMUTABLE)
        val paused = System.currentTimeMillis() < app.store.pausedUntil || policy?.paused == true
        val who = app.enforcer.childId()?.let { id -> app.store.rules?.child(id)?.name }
        val detail = when {
            paused -> "Restrictions paused"
            app.enforcer.asksForChild && who == null -> "Choose who is using this tablet"
            policy == null -> "Waiting for rules"
            policy.blockReason != null && !app.enforcer.canBlock -> "Apps should be locked, but this tablet can't block them. Turn on Accessibility or set up Device Owner"
            policy.blockReason != null -> "Apps are locked right now"
            policy.remainingSeconds != null -> "${(policy.remainingSeconds!! + 59) / 60} min left"
            else -> "No limit right now"
        }
        val earn = policy?.occurrence?.window?.earns == true && policy.child?.earning != null
        return NotificationCompat.Builder(this, AgentApp.CH_STATUS)
            .setSmallIcon(R.drawable.ic_shield)
            .setContentTitle("This device is managed and its screen can be viewed")
            .setContentText(if (who != null) "$who · $detail" else detail)
            .apply {
                if (earn) addAction(0, "Earn time", PendingIntent.getActivity(this@AgentService, 1, EarningActivity.intent(this@AgentService), PendingIntent.FLAG_IMMUTABLE))
                val short = policy?.child != null && (policy.blockReason != null || (policy.remainingSeconds ?: Long.MAX_VALUE) < 15 * 60)
                if (short && !paused && policy?.child != null &&
                    io.github.cerothen.themis.domain.TimeAccount.shouldOfferBank(policy.occurrence, app.enforcer.entriesFor(policy.child!!.id), app.enforcer.bankBalance(policy.child!!.id), 15 * 60)
                ) addAction(0, "Use banked time", PendingIntent.getActivity(this@AgentService, 5, BankActivity.intent(this@AgentService), PendingIntent.FLAG_IMMUTABLE))
                if (short && !paused) addAction(0, "Ask for more time", PendingIntent.getActivity(this@AgentService, 2, AskTimeActivity.intent(this@AgentService), PendingIntent.FLAG_IMMUTABLE))
            }
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setContentIntent(open)
            .setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_IMMEDIATE)
            .build()
    }

    /**
     * Offboard or erase. The server forgets the device once it has the acknowledgement, so the
     * ack goes first, over HTTP so it isn't lost when the socket closes.
     */
    private suspend fun endEnrollment(cmd: Command) {
        if (cmd.kind == "wipe" && !app.enforcer.isDeviceOwner && !app.enforcer.isAdminActive) {
            runCatching { app.client.ack(cmd.id, false, buildJsonObject { put("error", "Erasing needs Device Owner or device admin") }) }
            return
        }
        val how = when {
            cmd.kind == "wipe" -> "Erasing the tablet"
            Offboarding.canRemoveSilently(this) -> "Removing the app unattended over wireless debugging"
            else -> "Control released; the tablet asks for one tap to finish removing the app"
        }
        try {
            app.client.ack(cmd.id, true, buildJsonObject { put("message", how) })
        } catch (e: Exception) {
            Log.w(TAG, "could not confirm ${cmd.kind}; will retry at next check-in", e)
            return
        }
        socket?.close(1000, null)
        if (cmd.kind == "wipe") Offboarding.wipe(this) else Offboarding.offboard(this)
    }

    // --- Live share --------------------------------------------------------------------------

    private var live: Job? = null
    @Volatile private var liveControl = false

    private fun liveNotice(control: Boolean) = NotificationCompat.Builder(this, AgentApp.CH_ALERTS)
        .setSmallIcon(R.drawable.ic_shield)
        .setContentTitle(if (control) "A parent is controlling this screen" else "Your screen is being shared")
        .setContentText(if (control) "A parent can see and tap this screen." else "A parent is watching this tablet's screen.")
        .setOngoing(true)
        .setOnlyAlertOnce(!control)
        .build()

    /**
     * Sends about one frame a second until the server says nobody is watching, a stop command
     * arrives, or [LIVE_MAX_MS] passes. The child sees an ongoing notice the whole time.
     */
    private fun startLive(control: Boolean = false) {
        liveControl = control
        val nm = getSystemService(NotificationManager::class.java)
        if (live?.isActive == true) { nm.notify(LIVE_ID, liveNotice(control)); return }
        nm.notify(LIVE_ID, liveNotice(control))
        live = scope.launch {
            val until = SystemClock.elapsedRealtime() + LIVE_MAX_MS
            try {
                var failures = 0
                while (SystemClock.elapsedRealtime() < until && failures < 3) {
                    val started = SystemClock.elapsedRealtime()
                    val keep = runCatching {
                        app.client.sendLiveFrame(ScreenCapture.frame(this@AgentService, maxSide = 1024, quality = 50)).also { failures = 0 }
                    }.getOrElse { e -> Log.w(TAG, "live frame failed", e); failures++; true }
                    if (!keep) break
                    delay((1000 - (SystemClock.elapsedRealtime() - started)).coerceAtLeast(350))
                }
            } finally {
                liveControl = false
                nm.cancel(LIVE_ID)
                ScreenCapture.done(this@AgentService)
                withContext(NonCancellable) { runCatching { app.client.stopLive() } }
            }
        }
    }

    /**
     * Applies a parent's answer. Approved minutes extend the child's current limited window; when
     * no limited window is running (no access, outside windows) apps unlock for that long instead.
     */
    private fun answerTimeRequest(childId: String?, approved: Boolean, minutes: Int): String {
        app.store.pendingTimeRequest = null
        val name = childId?.let { app.store.rules?.child(it)?.name }
        if (!approved || minutes <= 0) {
            tellChild("Not this time", "A parent said no to more time${name?.let { " for $it" } ?: ""}.")
            return "Child told no"
        }
        val p = app.enforcer.policy()
        val occ = p?.occurrence
        val limited = occ != null && p.childId == childId &&
            (occ.window.mode == io.github.cerothen.themis.domain.Mode.FIXED || occ.window.mode == io.github.cerothen.themis.domain.Mode.FLEXIBLE)
        val how = if (limited) {
            app.enforcer.record(mapOf(occ!!.ref to minutes * 60L), io.github.cerothen.themis.domain.LedgerKind.GRANTED, childId)
            "Added $minutes min to the current window"
        } else {
            app.store.pausedUntil = maxOf(app.store.pausedUntil, System.currentTimeMillis()) + minutes * 60_000L
            "Unlocked apps for $minutes min"
        }
        wake.trySend(Unit)
        tellChild("You got $minutes more minutes", "A parent said yes${name?.let { ", $it" } ?: ""}.")
        return how
    }

    /**
     * A guardian's bonus or penalty. Inside a limited window it changes that window; outside one
     * a bonus unlocks apps for that long and a penalty has nothing to take. Returns (message, ok).
     */
    private fun adjustTime(childId: String?, seconds: Long, note: String?): Pair<String, Boolean> {
        if (childId == null || seconds == 0L) return "No child or no minutes" to false
        val p = app.enforcer.policy()
        val occ = p?.occurrence?.takeIf { p.childId == childId }
        val a = io.github.cerothen.themis.domain.TimeAccount.adjustment(occ, seconds, app.enforcer.entriesFor(childId))
        fun min(s: Long) = if (s % 60 == 0L) "${s / 60}" else "%.2f".format(java.util.Locale.ROOT, s / 60.0).trimEnd('0')
        val shown = min(Math.abs(seconds))
        val how = when {
            a != null -> {
                app.enforcer.record(mapOf(a.ref to a.seconds), a.kind, childId)
                if (seconds > 0) "Added $shown min to the current window" else "Took ${min(a.seconds)} min from the current window"
            }
            seconds > 0 -> {
                app.store.pausedUntil = maxOf(app.store.pausedUntil, System.currentTimeMillis()) + seconds * 1000L
                "Unlocked apps for $shown min"
            }
            else -> return "No time-limited window to take time from right now" to false
        }
        wake.trySend(Unit)
        val why = note?.takeIf { it.isNotBlank() }
        if (seconds > 0) tellChild("You got $shown more minutes", why ?: "A parent gave you extra time.")
        else tellChild("$shown minutes taken away", why ?: "A parent took away some time.")
        return how to true
    }

    /** Asks the child once per window whether to use banked time, when the window is about to run out. */
    private fun offerBank(policy: Policy?) {
        val child = policy?.child ?: return
        val occ = policy.occurrence ?: return
        if (!screenOn || policy.paused) return
        val key = "${child.id}|${occ.ref}"
        if (app.store.bankAsked == key) return
        if (!io.github.cerothen.themis.domain.TimeAccount.shouldOfferBank(occ, app.enforcer.entriesFor(child.id), app.enforcer.bankBalance(child.id))) return
        app.store.bankAsked = key
        runCatching { startActivity(BankActivity.intent(this)) }
        val n = NotificationCompat.Builder(this, AgentApp.CH_ALERTS)
            .setSmallIcon(R.drawable.ic_shield)
            .setContentTitle("Use banked time?")
            .setContentText("Your time is almost up. Tap to choose how much banked time to use.")
            .setContentIntent(PendingIntent.getActivity(this, 4, BankActivity.intent(this), PendingIntent.FLAG_IMMUTABLE))
            .setAutoCancel(true)
            .build()
        getSystemService(NotificationManager::class.java).notify(CAPTURE_ID, n)
    }

    /** A guardian adds to (positive) or removes from (negative) a child's bank (older servers send this as a command). */
    private fun adjustBank(childId: String?, seconds: Long, note: String?): Pair<String, Boolean> {
        if (childId == null || seconds == 0L) return "No child or no minutes" to false
        val bank = app.enforcer.bankBalance(childId)
        val amount = if (seconds > 0) seconds else minOf(-seconds, bank)
        if (amount <= 0) return "The bank is already empty" to false
        app.enforcer.recordOne(if (seconds > 0) LedgerKind.BANKED else LedgerKind.EXPIRED, amount, null, childId)
        fun min(s: Long) = if (s % 60 == 0L) "${s / 60}" else "%.2f".format(java.util.Locale.ROOT, s / 60.0).trimEnd('0')
        val left = app.enforcer.bankBalance(childId)
        val why = note?.takeIf { it.isNotBlank() }
        if (seconds > 0) tellChild("${min(amount)} minutes added to your bank", why ?: "A parent added time to your bank.")
        else tellChild("${min(amount)} minutes taken from your bank", why ?: "A parent took time from your bank.")
        nextCheckinAt = 0 // upload the new balance soon
        wake.trySend(Unit)
        return (if (seconds > 0) "Added ${min(amount)} min" else "Removed ${min(amount)} min") + "; bank now ${min(left)} min" to true
    }

    /** A one-off notice to whoever holds the tablet, such as when their screen was captured. */
    private fun tellChild(title: String, text: String) {
        val n = NotificationCompat.Builder(this, AgentApp.CH_ALERTS)
            .setSmallIcon(R.drawable.ic_shield)
            .setContentTitle(title)
            .setContentText(text)
            .setAutoCancel(true)
            .build()
        getSystemService(NotificationManager::class.java).notify(CAPTURE_ID, n)
    }

    private fun warn(minutes: Int) {
        val n = NotificationCompat.Builder(this, AgentApp.CH_ALERTS)
            .setSmallIcon(R.drawable.ic_shield)
            .setContentTitle(if (minutes == 1) "1 minute left" else "$minutes minutes left")
            .setAutoCancel(true)
            .build()
        getSystemService(NotificationManager::class.java).notify(WARN_ID, n)
    }

    companion object {
        private const val TAG = "AgentService"
        private const val NOTIFY_ID = 1
        private const val WARN_ID = 2
        private const val CAPTURE_ID = 3
        private const val LIVE_ID = 5
        private const val LIVE_MAX_MS = 15 * 60_000L
        private const val SOCKET_LINGER_MS = 2 * 60_000L
        private const val ACTION_CHECKIN = "checkin"

        fun start(ctx: Context) = ctx.startForegroundService(Intent(ctx, AgentService::class.java))

        @Volatile private var running: AgentService? = null

        /** Re-evaluates now (app switch, settings change). */
        fun poke(ctx: Context) {
            val r = running
            if (r != null) r.wake.trySend(Unit) else if (AgentApp.from(ctx).store.enrolled) start(ctx)
        }

        fun checkinNow(ctx: Context) =
            ctx.startForegroundService(Intent(ctx, AgentService::class.java).setAction(ACTION_CHECKIN))

        /** Local midnight tonight, for "pause until tomorrow". */
        fun tomorrowMillis(): Long = LocalDate.now().plusDays(1).atStartOfDay(ZoneId.systemDefault()).toInstant().toEpochMilli()
    }
}
