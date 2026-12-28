package io.github.cerothen.themis.agent

import android.app.AlarmManager
import android.app.Notification
import android.app.PendingIntent
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.os.BatteryManager
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import android.os.SystemClock
import androidx.core.app.ServiceCompat
import io.github.cerothen.themis.domain.AppTimeline
import io.github.cerothen.themis.domain.AppUsageMeter
import io.github.cerothen.themis.domain.Away
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.CountdownLook
import io.github.cerothen.themis.domain.DeviceEvent
import io.github.cerothen.themis.domain.PinHash
import io.github.cerothen.themis.domain.Policy
import io.github.cerothen.themis.domain.Radios
import io.github.cerothen.themis.domain.SleepSchedule
import io.github.cerothen.themis.domain.Symbols
import io.github.cerothen.themis.domain.UntrustedServerException
import io.github.cerothen.themis.domain.Use
import io.github.cerothen.themis.domain.UsageMeter
import io.github.cerothen.themis.domain.Verdict
import io.github.cerothen.themis.domain.VolumeLimits
import io.github.cerothen.themis.domain.WifiHelp
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.json.JsonObject
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import java.security.cert.CertificateException
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.util.TimeZone
import javax.net.ssl.SSLException

/**
 * The always-running agent: shows the permanent managed-device notice, enforces the policy on a
 * tick and on every app switch, checks in (the intervals are settings) and keeps a WebSocket
 * open for news while the screen is on. To save battery the socket closes [SOCKET_LINGER_MS]
 * after the screen goes off (not while the screen is shared); then the server reaches the device
 * through a wake-up push (UnifiedPush or FCM), if set up, or at the next check-in.
 */
class AgentService : Service(), Commands.Host {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    private val wake = Channel<Unit>(Channel.CONFLATED)
    private val socketWake = Channel<Unit>(Channel.CONFLATED)
    /** Keep the socket open until this time (elapsedRealtime) even with the screen off. */
    @Volatile private var socketUntil = 0L
    private val socketWanted get() = screenOn || awakeForOthers || live.active || logs.active || SystemClock.elapsedRealtime() < socketUntil
    private val app get() = AgentApp.from(this)
    private val meter = UsageMeter()
    private val appUsage = AppUsageMeter()
    private val appTimeline = AppTimeline()
    /** When the next check-in is due (elapsed time); 0 asks for one now. */
    @Volatile private var nextCheckinAt = 0L
    @Volatile private var lastCheckinAt = 0L
    @Volatile private var socket: WebSocket? = null
    private val uploads = Mutex()
    private val rulesFetch = Mutex()

    override val logs by lazy { LogStream(this, app.client, scope) }
    override val terminal by lazy { Terminal(this, scope, notices) }
    override val notices by lazy { Notices(this) }
    override val live by lazy { LiveShare(this, scope, notices) }
    override val location by lazy { LocationReporter(this, app) { uploadDue = true; wake.trySend(Unit) } }
    override val around by lazy { Surroundings(this) }
    val triggers by lazy { TriggerWatch(app, around, { screenOn }) { wake.trySend(Unit) } }
    override val volume by lazy { VolumeLimit(this) }
    private val radios by lazy { RadioKeeper(this, app.enforcer) }
    private val commands by lazy { Commands(this, scope, this) }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        app.begin()
        running = this
        DebugLog.i(TAG, "service created")
        // First of all: Android ends an app that takes more than a few seconds to show this notice.
        val type = if (Build.VERSION.SDK_INT >= 34) ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE else 0
        ServiceCompat.startForeground(this, Notices.STATUS_ID, notices.status(app.enforcer.policy()), type)
        scope.launch { DebugLog.state(this@AgentService) }
        registerReceiver(screenReceiver, IntentFilter().apply {
            addAction(Intent.ACTION_SCREEN_OFF)
            addAction(Intent.ACTION_SCREEN_ON)
            addAction(Intent.ACTION_USER_PRESENT)
            addAction(Intent.ACTION_DREAMING_STARTED)
            addAction(Intent.ACTION_DREAMING_STOPPED)
            addAction(Intent.ACTION_USER_FOREGROUND)
            addAction(Intent.ACTION_USER_BACKGROUND)
            // For the log only.
            addAction(PowerManager.ACTION_DEVICE_IDLE_MODE_CHANGED)
            addAction(PowerManager.ACTION_POWER_SAVE_MODE_CHANGED)
            addAction(Intent.ACTION_POWER_CONNECTED)
            addAction(Intent.ACTION_POWER_DISCONNECTED)
        })
        runCatching { getSystemService(ConnectivityManager::class.java).registerDefaultNetworkCallback(networkBack) }
        scope.launch { runCatching { LockPassword.ensureToken(this@AgentService) } }
        scope.launch {
            LocationReporter.selfGrant(app.enforcer)
            CallControl.selfGrant(app.enforcer)
            around.allow(app.enforcer, emptySet())
            // An account that no computer set up has nobody else to allow it.
            if (Build.VERSION.SDK_INT >= 33 && app.enforcer.ownsUser) runCatching { app.enforcer.grantSelf(android.Manifest.permission.POST_NOTIFICATIONS) }
        }
        registerReceiver(appsReceiver, IntentFilter().apply {
            addAction(Intent.ACTION_PACKAGE_ADDED)
            addAction(Intent.ACTION_PACKAGE_REMOVED)
            addAction(Intent.ACTION_PACKAGE_CHANGED)
            addDataScheme("package")
        })
        // A new call (above all an emergency call) is uploaded at once, so parents hear quickly.
        runCatching {
            contentResolver.registerContentObserver(android.provider.CallLog.Calls.CONTENT_URI, true, object : android.database.ContentObserver(android.os.Handler(mainLooper)) {
                override fun onChange(selfChange: Boolean) { uploadDue = true; wake.trySend(Unit) }
            })
        }
        volume.start()
        radios.start()
        scope.launch { enforceLoop() }
        scope.launch { triggers.run() }
        triggers.look()
        scope.launch { socketLoop() }
        scope.launch { for (env in inputs) act(env) }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        // A null intent means that Android restarted the service after ending the process.
        if (intent == null) DebugLog.w(TAG, "restarted by Android")
        when (intent?.action) {
            ACTION_CHECKIN -> { keepAwake(this, SOCKET_LINGER_MS); checkin() }
            ACTION_DUE -> keepAwake(this, SYNC_AWAKE_MS) // the loop sees that it is time
            ACTION_UPLOAD -> uploadDue = true
        }
        wake.trySend(Unit)
        return START_STICKY
    }

    override fun onTaskRemoved(rootIntent: Intent?) {
        DebugLog.i(TAG, "the app was swiped away; the service goes on")
        super.onTaskRemoved(rootIntent)
    }

    override fun onTrimMemory(level: Int) {
        DebugLog.d(TAG) { "memory is short, level $level" }
        super.onTrimMemory(level)
    }

    override fun onDestroy() {
        DebugLog.w(TAG, "service destroyed")
        runCatching { unregisterReceiver(screenReceiver) }
        runCatching { getSystemService(ConnectivityManager::class.java).unregisterNetworkCallback(networkBack) }
        runCatching { unregisterReceiver(appsReceiver) }
        location.follow(null)
        volume.stop()
        radios.stop()
        running = null
        scope.cancel()
        socket?.close(1001, null)
        super.onDestroy()
    }

    private val networkBack = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(network: android.net.Network) { app.client.networkBack() }
    }

    override fun checkin() {
        nextCheckinAt = 0
        socketUntil = SystemClock.elapsedRealtime() + SOCKET_LINGER_MS
        socketWake.trySend(Unit)
        wake.trySend(Unit)
    }

    /** Does something for another user of the device: see [MainUser]. */
    suspend fun forAccount(kind: String, payload: JsonObject): String? = commands.local(kind, payload)

    override fun poke() { wake.trySend(Unit) }

    /** Check-ins since the screen went off, and whether the last one failed. */
    @Volatile private var asleepDone = 0
    private var failed = false

    /** Minutes until the next check-in, once [done] of them happened since the screen went off. */
    private fun checkinWait(done: Int): Int {
        val rules = app.enforcer.rulesNow() ?: return 5
        return if (screenOn) rules.int("device.checkin_screen_on_minutes", 5).coerceIn(1, 24 * 60)
        else SleepSchedule.minutes(rules.int("device.checkin_minutes", 20), rules.int("device.checkin_no_push_minutes", 30), done, push = app.store.wakeRegistered != null && !app.store.wakeUnreliable)
    }

    /**
     * Sets the next check-in. With the screen off the processor stops and no timer in this app
     * runs, so Android gets an alarm that also goes off in deep sleep.
     */
    private fun scheduleCheckin(minutes: Int) {
        nextCheckinAt = SystemClock.elapsedRealtime() + minutes * 60_000L
        if (screenOn) return
        val alarms = getSystemService(AlarmManager::class.java)
        val due = PendingIntent.getForegroundService(this, 0, Intent(this, AgentService::class.java).setAction(ACTION_DUE), PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
        runCatching {
            if (Build.VERSION.SDK_INT < 31 || alarms.canScheduleExactAlarms()) alarms.setExactAndAllowWhileIdle(AlarmManager.ELAPSED_REALTIME_WAKEUP, nextCheckinAt, due)
            else alarms.setAndAllowWhileIdle(AlarmManager.ELAPSED_REALTIME_WAKEUP, nextCheckinAt, due)
        }.onFailure { DebugLog.w(TAG, "could not set the alarm", it) }
    }

    /** The screen saver runs. */
    @Volatile private var dreaming = false

    /** This user account is on the screen and the screen is on. */
    private val screenOn get() = getSystemService(PowerManager::class.java).isInteractive && DeviceUsers.inFront(this)

    /** The main user's copy does what belongs to the whole device, so it is within reach while another user is on the screen. */
    private val awakeForOthers get() = app.store.accountOf == null && app.store.accounts.isNotEmpty() && getSystemService(PowerManager::class.java).isInteractive

    /**
     * An app came, went or was turned off: report the list, and see whether a push can still (or
     * now) wake this device, because the waits between check-ins depend on it.
     */
    private val appsReceiver = object : BroadcastReceiver() {
        private var source: String? = null
        private var known = false

        override fun onReceive(context: Context, intent: Intent) {
            val now = WakePush.source(context)
            val changed = known && now != source || !known && now != null && app.store.wakeRegistered == null
            source = now
            known = true
            app.home.appsChanged()
            val list = intent.action != Intent.ACTION_PACKAGE_CHANGED && !intent.getBooleanExtra(Intent.EXTRA_REPLACING, false)
            if (!list && !changed) return
            DebugLog.i(TAG, "${intent.action?.substringAfterLast('.')} ${intent.data?.schemeSpecificPart}; a push could come from ${now ?: "nowhere"}")
            checkin()
        }
    }

    /** The device can be woken by a push from now on, or no longer: the running wait changes with it. */
    private fun wakeChanged() {
        if (screenOn || nextCheckinAt == 0L || nextCheckinAt == Long.MAX_VALUE) return
        val left = lastCheckinAt + checkinWait(asleepDone) * 60_000L - SystemClock.elapsedRealtime()
        scheduleCheckin((left / 60_000L).toInt().coerceAtLeast(1))
        DebugLog.d(TAG) { "push ${if (app.store.wakeRegistered != null) "ready" else "gone"}: next check-in in ${(left / 60_000L).coerceAtLeast(1)} min" }
    }

    /** Forgets who signed in at screen off, and when another user account comes to the front; shared devices ask again at unlock. */
    private val screenReceiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            val e = app.enforcer
            val pm = getSystemService(PowerManager::class.java)
            DebugLog.i(TAG, "${intent.action?.substringAfterLast('.')}${if (pm.isDeviceIdleMode) ", dozing" else ""}${if (pm.isPowerSaveMode) ", battery saver" else ""}")
            when (intent.action) {
                Intent.ACTION_USER_FOREGROUND, Intent.ACTION_USER_PRESENT -> app.store.behind = false
                Intent.ACTION_USER_BACKGROUND -> app.store.behind = true
            }
            when (intent.action) {
                PowerManager.ACTION_DEVICE_IDLE_MODE_CHANGED, PowerManager.ACTION_POWER_SAVE_MODE_CHANGED, Intent.ACTION_POWER_CONNECTED, Intent.ACTION_POWER_DISCONNECTED -> return
                Intent.ACTION_DREAMING_STARTED, Intent.ACTION_DREAMING_STOPPED -> {
                    dreaming = intent.action == Intent.ACTION_DREAMING_STARTED
                    if (dreaming) stopCounting()
                    wake.trySend(Unit)
                    return
                }
                Intent.ACTION_SCREEN_OFF, Intent.ACTION_USER_BACKGROUND -> {
                    dreaming = false
                    stopCounting()
                    // The processor stays on until the connection is closed properly: otherwise the
                    // server would send into a dead one instead of waking the device with a push.
                    socketUntil = SystemClock.elapsedRealtime() + SCREEN_OFF_LINGER_MS
                    keepAwake(context, SCREEN_OFF_LINGER_MS + AFTER_SYNC_AWAKE_MS)
                    // Whoever was switched to is gone; a device with its own child is that child's again.
                    app.store.sessionChildId = null
                    SignInHold.screenOff()
                    app.enforcer.closeForAdmin()
                    asleepDone = 0
                    scheduleCheckin(checkinWait(0))
                }
                else -> {
                    // The child may have used another device meanwhile: fetch their shared time first.
                    BlockerAccessibilityService.service()?.touches?.used()
                    sharedDue = true
                    asleepDone = 0
                    nextCheckinAt = minOf(nextCheckinAt, lastCheckinAt + checkinWait(0) * 60_000L)
                    socketWake.trySend(Unit)
                    if (intent.action != Intent.ACTION_SCREEN_ON) askWho()
                    triggers.look()
                    if (Lockout.state(app.store) == Lockout.State.LOCKED) MainActivity.open(context)
                }
            }
            wake.trySend(Unit)
        }
    }

    private fun askWho() {
        if (DeviceUsers.inFront(this) && (app.enforcer.asksForChild && app.enforcer.childId() == null || SignInHold.wanted(app)) && Lockout.state(app.store) == Lockout.State.NORMAL) ChildPickerActivity.show(this)
    }

    /** Fetch the children's shared time at the next loop (screen on, or another device uploaded). */
    @Volatile private var sharedDue = false
    /** Something happened that parents should hear about now. */
    @Volatile private var uploadDue = false
    private var lastQuickUpload = 0L

    private suspend fun enforceLoop() {
        while (true) {
            try { tick() } catch (e: Exception) { DebugLog.w(TAG, "tick failed", e) }
            when {
                SystemClock.elapsedRealtime() >= nextCheckinAt -> whileLooking { syncAll() }
                else -> {
                    if (sharedDue) { sharedDue = false; runCatching { syncShared() }.onFailure { DebugLog.w(TAG, "shared time", it) } }
                    quickUpload()
                    if (app.enforcer.appsChanged && (screenOn || socket != null)) runCatching { reportApps() }.onFailure { DebugLog.w(TAG, "list of apps", it) }
                }
            }
            // Battery: a lingering socket closes once it is no longer wanted.
            if (socket != null && !socketWanted) { socket?.close(1000, "screen off"); DebugLog.i(TAG, "socket closed to save battery") }
            // Tick often while the screen is on so countdowns and blocks are prompt. With it off
            // nothing counts down, so wake only for the next check-in or a lingering socket.
            val wait = when {
                screenOn -> lastMinutes?.takeIf { it.runs }?.let { it.seconds * 1000 }?.coerceIn(1_000L, 15_000L) ?: 15_000L
                awakeForOthers -> 60_000L
                socket != null -> (socketUntil - SystemClock.elapsedRealtime()).coerceIn(1_000L, 60_000L)
                else -> (nextCheckinAt - SystemClock.elapsedRealtime()).coerceIn(15_000L, 5 * 60_000L)
            }
            withTimeoutOrNull(wait) { wake.receive() }
        }
    }

    /**
     * Goes on looking at the screen during [work]: a check-in can take minutes on a slow network or
     * with a large download, and what is used and what is allowed must not wait for it.
     */
    private suspend fun whileLooking(work: suspend () -> Unit) = coroutineScope {
        val looking = launch {
            while (true) {
                withTimeoutOrNull(if (screenOn) 15_000L else 60_000L) { wake.receive() }
                try { tick() } catch (e: CancellationException) { throw e } catch (e: Exception) { DebugLog.w(TAG, "tick failed", e) }
            }
        }
        try { work() } finally {
            looking.cancel()
            wake.trySend(Unit) // what woke it may also be something for the main loop
        }
    }

    private var lastTier: Tier? = null
    private var lastNoticeKey: String? = null
    private var lastRemaining: Long? = null
    private var lastRef: String? = null
    private var lastScope: Any? = null

    private var accessibilityGoneAt = SystemClock.elapsedRealtime()

    private suspend fun tick() {
        val e = app.enforcer
        val s = app.store
        withContext(Dispatchers.IO) { Lockout.tick(s) }
        helpWifi()
        // Lost control (e.g. accessibility turned off): check in now so parents hear about it.
        val tier = e.tier
        if (lastTier != null && tier < lastTier!!) nextCheckinAt = 0
        if (tier != lastTier) DebugLog.i(TAG, "control level: ${lastTier ?: "unknown"} to $tier")
        lastTier = tier
        // Android had time enough to start it by itself; one try in 10 minutes.
        if (BlockerAccessibilityService.service() != null || !e.hasAccessibility) accessibilityGoneAt = SystemClock.elapsedRealtime()
        else if (SystemClock.elapsedRealtime() - accessibilityGoneAt > 60_000) {
            accessibilityGoneAt = SystemClock.elapsedRealtime() + 540_000
            scope.launch(Dispatchers.IO) { runCatching { SelfHelp.accessibility(this@AgentService) }.onFailure { DebugLog.w(TAG, "accessibility", it) } }
        }
        val policy = e.policy()
        // The child, the rules, the lockout state or a pause changed: the VPN and location may too.
        val now = Triple(s.rules, e.childId(), Lockout.state(s))
        val scopeNow = Triple(now, WakePush.keep(this), policy?.paused == true) // the VPN leaves the push app out
        if (scopeNow != lastScope) {
            lastScope = scopeNow
            ChildPickerActivity.hush(this)
            triggers.look()
            scope.launch(Dispatchers.IO) { runCatching { NetworkControl.reapply(this@AgentService) }.onFailure { DebugLog.w(TAG, "network", it) } }
            withContext(Dispatchers.Main) { location.follow(e.rulesNow()) }
            if (now.third != Lockout.State.NORMAL) notices.tell(getString(R.string.lockout_title), getString(if (now.third == Lockout.State.LOCKED) R.string.notice_lockout else R.string.notice_released), Notices.LOCKOUT_ID, MainActivity.intent(this, Page.HOME))
        }
        offerBank(policy)
        // A free-time game runs inside this app but uses screen time: it counts as its own app.
        val game = EarningActivity.playing
        val front = if (!screenOn) null else e.foregroundPackage()
        e.inCall = front != null && front == getSystemService(android.telecom.TelecomManager::class.java)?.defaultDialerPackage
        // A notification or the charger lights the lock screen: the app under it isn't used, only one that shows on top of it.
        val locked = screenOn && getSystemService(android.app.KeyguardManager::class.java).isKeyguardLocked
        val fg = if (locked && BlockerAccessibilityService.focused() != front) null
            else if (!locked && screenOn && game != null && (front == null || front == packageName)) game else front
        val verdict = fg?.let { policy?.verdict(it) }
        // A screen saver counts as "interactive" for Android.
        val touches = BlockerAccessibilityService.service()?.touches
        touches?.chosenMs = Away.chosenMs(policy?.rules)
        use = if (dreaming) Use.LEFT else if (touches == null) Use.SURE else Away.use(touches.untouchedMs, touches.waitMs, fg != null && (fg == game || e.isGame(fg)),
            // A call by an app is no "music".
            getSystemService(android.media.AudioManager::class.java).let { it.isMusicActive || it.mode == android.media.AudioManager.MODE_IN_CALL || it.mode == android.media.AudioManager.MODE_IN_COMMUNICATION }, TouchWatch.controller())
        val away = use == Use.LEFT
        val counted = if (away) false else if (fg != null && fg == game) policy?.counting == true && policy.blockReason == null else verdict is Verdict.Allow && verdict.counted
        val used = recordUsage(fg.takeUnless { dreaming }, policy, counted, use)
        if (away && screenOn && !dreaming && !e.inCall && !live.active && policy != null && !policy.paused && Away.screenOff(policy.rules) && touches?.mayDarken() == true) {
            DebugLog.i(TAG, "nobody touches the screen, turning it off")
            e.screenOff()
        }
        val blockedNow = e.apply(policy, if (fg == game) null else fg, screenOn)
        SignInHold.step(app, fg, screenOn)
        if (now.third == Lockout.State.RELEASED) volume.set(VolumeLimits.NONE, screenOn = true)
        else volume.set(policy?.takeIf { !it.paused }?.let { VolumeLimits.of(it.rules) } ?: VolumeLimits.NONE, screenOn)
        radios.set(policy?.takeIf { !it.paused && now.third != Lockout.State.RELEASED }?.let { Radios.of(it.rules) } ?: Radios.FREE)
        countDown(policy, fg, counted, used)
        DebugLog.change(TAG) {
            "child ${policy?.childId ?: "nobody"}, window ${policy?.slot?.ref ?: "none"}, ${policy?.blockReason?.let { "locked: $it" } ?: if (policy == null) "no rules yet" else "open"}" +
                "${if (policy?.paused == true) ", paused" else ""}, app ${fg ?: "unknown"}${if (blockedNow) " blocked" else ""}${when (use) { Use.SURE -> ""; Use.DOUBT -> ", not touched for a while"; Use.LEFT -> ", left alone" }}${if (counted) ", counting" else ""}"
        }
        if (policy != null) e.noteOveruse(policy)
        val remaining = policy?.remainingSeconds
        // A new window starts its own countdown.
        if (policy?.slot?.ref == lastRef) Policy.warningsCrossed(lastRemaining, remaining).lastOrNull()?.let(notices::minutesLeft)
        lastRemaining = remaining
        lastRef = policy?.slot?.ref
        // Post the permanent notice again only when its text changes.
        val n = notices.status(policy)
        val key = listOf(n.extras.getCharSequence(Notification.EXTRA_TEXT), n.actions?.joinToString { it.title }).joinToString("|")
        if (key != lastNoticeKey) { lastNoticeKey = key; notices.postStatus(n) }
        reportNow(policy, fg)
    }

    private var lastMinutes: CountdownBar.Left? = null

    /**
     * The bar with the last minutes. The app's own pages say how much is left themselves, so it
     * keeps out of their way. [justUsed] seconds were used since [policy]
     * was made, less than 0 when time was given back.
     */
    private fun countDown(policy: Policy?, fg: String?, counted: Boolean, justUsed: Long) {
        val ownPage = fg == packageName && !LauncherActivity.front
        val hidden = !screenOn || policy == null || ownPage || Lockout.state(app.store) != Lockout.State.NORMAL ||
            getSystemService(android.app.KeyguardManager::class.java).isKeyguardLocked
        val look = if (hidden) null else CountdownLook.of(policy!!.rules)
        lastMinutes = look?.let { policy!!.ending(it.fullMs / 1000) }?.let {
            CountdownBar.Left(look, if (it.byClock) it.seconds else (it.seconds - justUsed).coerceAtLeast(0), it.byClock || counted)
        }
        BlockerAccessibilityService.service()?.countdown?.show(lastMinutes)
    }

    private var wifiHelp: WifiHelp? = null
    private var wifiTryAt = 0L

    /** Wi-Fi that somebody turned off keeps the rules old: see [WifiHelp]. */
    @Suppress("DEPRECATION") // still works for a device owner, and before Android 10 for every app
    private fun helpWifi() {
        if (!app.store.enrolled || !app.enforcer.isDeviceOwner && Build.VERSION.SDK_INT >= 29) return
        val wm = applicationContext.getSystemService(android.net.wifi.WifiManager::class.java) ?: return
        val now = SystemClock.elapsedRealtime()
        val old = wifiHelp ?: app.store.wifiHelp
        val clock = app.store.clock
        // The stored count is a few minutes behind at most.
        val silent = if (clock.contactAt == 0L) 0 else clock.silentMs + (now - clock.lastElapsed).coerceAtLeast(0)
        val (new, todo) = old.step(silent, now, screenOn, wm.isWifiEnabled, SyncStatus.running)
        wifiHelp = new
        val saved = app.store.wifiHelp
        if (todo != WifiHelp.Do.NOTHING || new.triedAt != saved.triedAt || new.leftMs == 0L != (saved.leftMs == 0L) || now - saved.lastElapsed !in 0..5 * 60_000L) app.store.wifiHelp = new
        if (todo != WifiHelp.Do.NOTHING && !(todo == WifiHelp.Do.TURN_OFF && radios.wanted.wifiOn)) {
            val done = runCatching { wm.setWifiEnabled(todo == WifiHelp.Do.TURN_ON) }.getOrDefault(false)
            DebugLog.i(TAG, "Wi-Fi ${if (todo == WifiHelp.Do.TURN_ON) "on: no contact for ${silent / 3_600_000} hours" else "off again"}, accepted: $done")
        }
        // While it is on because of this, a check-in is tried every minute until one works.
        if (new.leftMs > 0 && silent >= WifiHelp.AFTER_MS && !SyncStatus.running && now - wifiTryAt >= 60_000 &&
            getSystemService(android.net.ConnectivityManager::class.java).activeNetwork != null) { wifiTryAt = now; nextCheckinAt = 0 }
    }

    private var lastNow: NowReport? = null
    private var lastNowAt = 0L

    /** Tells the dashboard who is using the device and the time left, when that changes. */
    private fun reportNow(policy: Policy?, fg: String?) {
        val e = app.enforcer
        val child = e.childId()
        val state = when {
            Lockout.state(app.store) == Lockout.State.RELEASED -> "released"
            !screenOn -> "screen_off"
            policy == null -> "no_rules"
            policy.paused -> "paused"
            e.asksForChild && child == null -> "choose_child"
            policy.blockReason != null -> "locked"
            policy.remainingSeconds != null -> "limited"
            else -> "unlimited"
        }
        val remaining = policy?.remainingSeconds?.takeIf { state == "limited" }?.coerceAtLeast(0)
        val loud = volume.now().takeIf { app.client.takesVolume && DeviceUsers.inFront(this) }
        val now = NowReport(child, state, remaining, fg?.takeIf { it != packageName }, true.takeIf { !DeviceUsers.inFront(this) },
            policy?.plannedBank?.takeIf { remaining != null && it > 0 && app.client.takesBanked },
            policy?.usedOfRemaining?.takeIf { remaining != null && app.client.takesUsed }, loud?.first, loud?.second,
            app.store.active.sorted().takeIf { app.client.takesTriggers && it.isNotEmpty() },
            app.store.active.sorted().flatMap { id -> triggers.by[id].orEmpty().map { MetTrigger(id, it.kind, it.name.ifEmpty { null }) } }.takeIf { app.client.takesMet && it.isNotEmpty() })
        val last = lastNow
        val elapsed = SystemClock.elapsedRealtime() - lastNowAt
        val changed = last == null || last.copy(remainingSeconds = null, bankedSeconds = null, usedSeconds = null) != now.copy(remainingSeconds = null, bankedSeconds = null, usedSeconds = null)
        val minuteTick = last?.remainingSeconds != null && remaining != null && last.remainingSeconds / 60 != remaining / 60 && elapsed >= 55_000
        if (!changed && !minuteTick && elapsed < 10 * 60_000L) return
        lastNow = now
        lastNowAt = SystemClock.elapsedRealtime()
        scope.launch {
            try { app.client.putNow(now) } catch (ex: Exception) { lastNow = null; DebugLog.w(TAG, "now report failed", ex) }
        }
    }

    /**
     * Time per app, for app limits and Home. Our own screens and the system UI don't count. It
     * is kept on the device even when parents turned the usage report off, but not sent then.
     * Returns the seconds that this took from the window.
     */
    @Synchronized
    private fun recordUsage(fg: String?, policy: Policy?, counted: Boolean, use: Use): Long {
        val rules = policy?.rules
        // The screen may have gone off since the caller looked.
        val on = screenOn
        val clock = SystemClock.uptimeMillis()
        meter.observe(clock, counted, policy?.slot?.ref, on, use)
        val used = meter.drain()
        val (doubted, doubtedApps) = app.enforcer.doubtful
        val today = LocalDate.now()
        // This app's own home screen shows as used where other home screens do.
        val own = LauncherActivity.front && rules?.flag("time.count_system_apps") == true
        val pkg = fg?.takeUnless { !on || rules == null || it == packageName && !own || it == "com.android.systemui" || it == "android" }
        val child = app.enforcer.childId()
        appUsage.observe(clock, today.toString(), child, pkg.takeUnless { use == Use.LEFT }, use)
        app.store.appTimeOpen?.let { if (appTimeline.open == null) app.store.addAppTime(it) } // from before a restart
        appTimeline.observe(clock, Instant.now(), today.toString(), child, pkg, counted, use).forEach(app.store::addAppTime)
        appTimeline.open.let { if (it != app.store.appTimeOpen) app.store.appTimeOpen = it }
        val before = app.store.usage
        val after = appUsage.drainInto(before, recentDays())
        if (after != before) app.store.usage = after
        app.enforcer.doubtful = meter.held to appUsage.held
        app.enforcer.recordUsed(used)
        if (use == Use.LEFT && doubtedApps.isNotEmpty()) DebugLog.i(TAG, "left alone: ${doubted.values.sum()} s given back")
        val ref = policy?.slot?.ref ?: return 0
        return (used[ref] ?: 0) + (meter.held[ref] ?: 0) - (doubted[ref] ?: 0)
    }

    /** The screen went off: what was in front ends now and not at the next look, before the child who signed in is forgotten. */
    private fun stopCounting() { recordUsage(null, null, false, BlockerAccessibilityService.service()?.touches?.let { Away.atScreenOff(it.untouchedMs, it.waitMs) } ?: Use.SURE) }

    /** Whether somebody uses the device, as of the last look. */
    private var use = Use.SURE

    private fun recentDays() = LocalDate.now().let { d -> (0L..2L).mapTo(mutableSetOf()) { d.minusDays(it).toString() } }

    /** Asks the child once per window whether to use banked time, when the window is about to run out. */
    private fun offerBank(policy: Policy?) {
        val ref = policy?.slot?.ref ?: return
        val key = "${policy.childId}|$ref"
        // Nobody is there to answer; the page would also end the game.
        if (!screenOn || use != Use.SURE || app.store.bankAsked == key || !policy.offersBank()) return
        app.store.bankAsked = key
        MainActivity.open(this, Page.BANK)
        notices.offerBank()
    }

    // --- Talking to the server --------------------------------------------------------------

    /** One check-in: status, commands, rules and everything waiting to go up. */
    private suspend fun syncAll() {
        val s = app.store
        // A push or a change also starts a check-in; only those on schedule count for the waits.
        val scheduled = !screenOn && nextCheckinAt > 0
        nextCheckinAt = Long.MAX_VALUE // set to 0 meanwhile, it asks for another one right after this
        val done = if (scheduled) asleepDone + 1 else asleepDone
        var ok = false
        if (!screenOn) keepAwake(this, SYNC_AWAKE_MS)
        SyncStatus.running = true
        val began = SystemClock.elapsedRealtime()
        val name = getString(R.string.step_checkin)
        try {
            val r = app.client.checkin(status(checkinWait(done)))
            ok = true
            lastCheckinAt = SystemClock.elapsedRealtime()
            SyncStatus.record(name, null)
            SyncStatus.lastCheckinAt = System.currentTimeMillis()
            DebugLog.i(TAG, "checked in after ${SystemClock.elapsedRealtime() - began} ms: rules ${r.revision} (have ${s.rules?.revision ?: "none"}), ${r.pendingCommands} commands${s.handshake?.let { ", $it" } ?: ""}")
            if (s.untrustedUnreported) {
                s.untrustedUnreported = false
                s.addEvent(DeviceEvent(DeviceEvent.SERVER_UNTRUSTED, at = Instant.now().toString()))
            }
            runCatching { LockPassword.ensureToken(this) }
            if (r.pendingCommands > 0) step(R.string.step_commands) { commands.fetch() }
            if (r.handshake.updateAgent) {
                // This app is too old for the server's rules: the cached ones stay until it is updated.
                step(R.string.step_update) { Updater.check(this, force = false) }
                return
            }
            if (s.rulesOutdated(r.revision, appVersion())) step(R.string.step_rules) { syncRules() }
            // Tried again at every check-in, so a download that failed once isn't stuck until the rules change.
            else s.rules?.let { downloads() }
            if (scheduled && SleepSchedule.locates(asleepDone)) {
                DebugLog.i(TAG, "location for this check-in: ${location.freshFix()}")
            }
            step(R.string.step_upload) { upload() }
            step(R.string.step_shared) { syncShared() }
            step(R.string.step_games) {
                while (true) {
                    // Read before the rounds: a round is always stored before its id is revoked.
                    val ids = s.revokedSessions.take(1000)
                    val all = s.customSessions
                    val list = all.take(500)
                    val revoked = if (list.size == all.size) ids else emptyList() // the server must have the rounds to mark them
                    if (list.isEmpty() && revoked.isEmpty()) break
                    app.client.uploadCustomSessions(list, revoked)
                    s.dropCustomSessions(list.mapTo(mutableSetOf()) { it.id })
                    s.dropRevoked(revoked.toSet())
                }
                GameStates.uploadPending(this, app.client)
            }
            step(R.string.step_apps) { reportApps() }
            step(R.string.step_wake) { WakePush.sync(this, r.wake) }
            scope.launch(Dispatchers.IO) { SelfHelp.run(this@AgentService) }
            if (app.enforcer.rulesNow()?.flag("device.auto_update", true) != false) step(R.string.step_update) { Updater.check(this, force = false) }
        } catch (e: RevokedException) {
            // A parent removed this device from the server: let go of it.
            DebugLog.i(TAG, "removed by the server")
            withContext(Dispatchers.IO) { Offboarding.offboard(this@AgentService) }
        } catch (e: Exception) {
            SyncStatus.record(name, e)
            DebugLog.w(TAG, "check-in failed", e)
            if (untrusted(e)) warnUntrusted()
        } finally {
            SyncStatus.running = false
            if (scheduled && asleepDone + 1 == done) asleepDone = done
            // A single failure (Wi-Fi still waking up) is tried again soon, a lost network at the usual pace.
            val min = if (!ok && !failed) minOf(RETRY_MINUTES, checkinWait(asleepDone)) else checkinWait(asleepDone)
            failed = !ok
            if (nextCheckinAt != 0L) scheduleCheckin(min)
            // After a push the connection stays a little longer for what comes next.
            if (!screenOn) keepAwake(this, maxOf(0, socketUntil - SystemClock.elapsedRealtime()) + AFTER_SYNC_AWAKE_MS, shorten = true)
            DebugLog.d(TAG) { "next check-in in $min min${if (screenOn) "" else ", asleep, $asleepDone done"}" }
        }
    }

    private suspend fun step(name: Int, block: suspend () -> Unit) = SyncStatus.step(getString(name)) { block() }

    /** Whether [e] means that something answered in the server's place. A Wi-Fi sign-in page doesn't count. */
    private fun untrusted(e: Exception): Boolean {
        if (e is UntrustedServerException) return true
        if (e !is SSLException || generateSequence<Throwable>(e) { it.cause }.none { it is CertificateException }) return false
        val cm = getSystemService(ConnectivityManager::class.java)
        return cm.getNetworkCapabilities(cm.activeNetwork)?.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) == true
    }

    /** At most once an hour, so the child can tell a parent. */
    private fun warnUntrusted() {
        app.store.untrustedUnreported = true
        val now = System.currentTimeMillis()
        if (now - app.store.untrustedToldAt in 0 until 3_600_000L) return
        app.store.untrustedToldAt = now
        notices.tell(getString(R.string.untrusted_title), getString(R.string.untrusted_text), Notices.UNTRUSTED_ID)
    }

    private fun appVersion(): String? = packageManager.getPackageInfo(packageName, 0).versionName

    private fun status(nextCheckinMinutes: Int): DeviceStatus {
        val e = app.enforcer
        val battery = getSystemService(BatteryManager::class.java).getIntProperty(BatteryManager.BATTERY_PROPERTY_CAPACITY)
        return DeviceStatus(
            controlTier = e.tier.wire,
            timezone = TimeZone.getDefault().id,
            battery = battery.takeIf { it in 0..100 },
            agentVersion = appVersion(),
            osVersion = Build.VERSION.RELEASE,
            sdk = Build.VERSION.SDK_INT,
            phoneNumber = CallControl.ownNumber(this),
            capabilities = e.capabilities(),
            debug = BuildConfig.DEBUG,
            logs = true,
            users = DeviceUsers.report(this),
            signedBy = Updater.ownSigners(this).firstOrNull(),
            webEngine = WebEngine.version(this),
            nextCheckinMinutes = nextCheckinMinutes,
            pushApp = WakePush.report(this),
            packageName = packageName,
            root = Root.given(this),
            updateProblem = Updater.problem(this)?.let { ReportedUpdateProblem(it.version, it.reason, it.adb, it.message) },
            otherAgents = OtherAgents.check(this),
        )
    }

    override suspend fun syncRules() = rulesFetch.withLock {
        val s = app.store
        if (s.handshake == "update_agent") return@withLock
        val b = app.client.bundle()
        s.received = b
        triggers.look()
        s.rulesBy = appVersion()
        QuickCheck.prune(s)
        DebugLog.i(TAG, "rules ${b.revision} stored: ${b.children.size} children, asks who: ${b.asks}")
        SyncStatus.lastRulesChangeAt = System.currentTimeMillis()
        // The rules carry these windows now.
        s.localTemp = s.localTemp.filter { !it.uploaded }
        wake.trySend(Unit)
        downloads()
        // Finding the picture behind a hash is slow, so it is done once, ahead of the sign-in screen.
        val hashes = b.children.mapNotNull { it.credential?.takeIf { c -> c.kind == "symbol" }?.hash }
        val known = s.symbols.filterKeys { it in hashes }
        s.symbols = known + (hashes - known.keys).mapNotNull { h -> PinHash.decodeOrNull(h)?.let(Symbols::find)?.let { h to it } }
        if (screenOn) askWho()
    }

    /** Lists, pictures and games the rules name. */
    private suspend fun downloads() {
        val b = app.store.received ?: return
        step(R.string.step_lists) { if (DomainLists.sync(this, app.client, b)) DnsFilterService.listsVersion++ }
        step(R.string.step_pictures) { Avatars.sync(this, app.client, b) }
        step(R.string.step_custom_games) { CustomGameFiles.sync(this, app.client, b.customGames) }
    }

    @Volatile private var toldTimeAt = -60_000L
    override fun toldAboutTime() { toldTimeAt = SystemClock.elapsedRealtime() }

    /** The children's time from their other devices, and what parents gave or took. */
    override suspend fun syncShared() {
        val before = app.store.shared
        val after = app.client.shared()
        app.store.shared = after
        wake.trySend(Unit)
        val child = app.enforcer.childId() ?: return
        val old = before.child(child) ?: return
        if (SystemClock.elapsedRealtime() - toldTimeAt < 60_000) return
        fun sum(s: io.github.cerothen.themis.domain.SharedChild, kind: String) = s.ledger.filter { it.kind == kind }.sumOf { it.seconds }
        val new = after.child(child) ?: return
        val more = sum(new, "granted") - sum(old, "granted")
        val less = sum(new, "taken") - sum(old, "taken")
        if (more >= 60) notices.tell(getString(R.string.time_more, more / 60), null)
        if (less >= 60) notices.tell(getString(R.string.time_less, less / 60), null)
    }

    /**
     * While a child with limits uses this device, send its time every minute so their other
     * devices see it (they are told and fetch it). Otherwise uploads wait for the check-in,
     * unless something happened that parents should hear about now.
     */
    private suspend fun quickUpload() {
        val now = SystemClock.elapsedRealtime()
        val limited = screenOn && now - lastQuickUpload >= 60_000 && app.enforcer.policy()?.let { p -> p.child != null && (p.counting || p.rules.software.any { it.limitMinutes > 0 }) } == true
        if (!limited && !uploadDue) return
        val due = uploadDue
        runCatching { upload() }.onFailure {
            DebugLog.w(TAG, "quick upload", it)
            // News for parents can't wait for a check-in hours from now.
            if (due && nextCheckinAt - now > RETRY_MINUTES * 60_000L) scheduleCheckin(RETRY_MINUTES)
        }
    }

    private var sentTotals: Set<DeviceEvent> = emptySet()

    private suspend fun upload() = uploads.withLock {
        uploadDue = false
        lastQuickUpload = SystemClock.elapsedRealtime()
        val s = app.store
        // Windows first: the time used in them needs them on the server.
        for (w in s.localTemp.filter { !it.uploaded }) { app.client.putTemp(w); s.markTempUploaded(setOf(w.id)) }
        while (true) {
            val pending = s.ledger.filter { it.seq > s.uploadedSeq }.sortedBy { it.seq }.take(1000)
            if (pending.isEmpty()) break
            app.client.uploadLedger(pending)
            s.uploadedSeq = pending.last().seq
        }
        val rules = app.enforcer.rulesNow()
        calls(rules)
        val totals = totals(rules)
        val fresh = totals - sentTotals
        for (part in fresh.chunked(1000)) app.client.sendEvents(part)
        sentTotals = totals
        if (rules?.flag("software.report_usage", true) == false) { if (s.appTimes.isNotEmpty()) s.appTimes = emptyList() }
        else if (app.client.takesAppTimes) {
            while (true) {
                val done = s.appTimes.take(1000)
                if (done.isEmpty()) break
                app.client.sendEvents(done.map { it.event() })
                s.dropAppTimes(done)
            }
            // The one that goes on is sent again as it grows.
            s.appTimeOpen?.let { app.client.sendEvents(listOf(it.event())) }
        }
        while (true) {
            val events = s.events.take(1000)
            if (events.isEmpty()) break
            app.client.sendEvents(events).let { if (it.rejected > 0) DebugLog.w(TAG, "${it.rejected} events were not accepted", null) }
            s.dropEvents(events)
        }
    }

    /** New entries of the call log, when parents want it. Emergency calls always count. */
    private fun calls(rules: ChildRules?) {
        val s = app.store
        // First run: start from the newest call so old history isn't sent.
        if (s.uploadedCallId < 0) s.uploadedCallId = CallControl.newCalls(this, 0, null, Int.MAX_VALUE).maxOfOrNull { it.seq ?: 0 } ?: 0
        val calls = CallControl.newCalls(this, s.uploadedCallId, app.enforcer.childId())
        if (calls.isEmpty()) return
        calls.lastOrNull { it.emergency == true && it.direction == "outgoing" }?.at?.let { s.lastEmergencyCallAt = maxOf(s.lastEmergencyCallAt, Instant.parse(it).toEpochMilli()) }
        for (c in calls) if (c.emergency == true || rules?.flag("calling.log", true) != false) s.addEvent(c)
        s.uploadedCallId = calls.maxOf { it.seq ?: 0 }
    }

    /** The last days' running totals; the server keeps the highest it saw. */
    private fun totals(rules: ChildRules?): Set<DeviceEvent> {
        val s = app.store
        val days = recentDays()
        app.dnsLog.drainInto(s.dns, days).let { if (it != s.dns) s.dns = it }
        val usage = if (rules?.flag("software.report_usage", true) == false) emptyList()
        else s.usage.map { DeviceEvent(DeviceEvent.USAGE, it.childId, day = it.day, packageName = it.packageName, seconds = it.seconds) }
        val dns = if (rules?.flag("web.history", true) == false) emptyList()
        else s.dns.sortedByDescending { it.day }.take(5000).map { DeviceEvent(DeviceEvent.DNS, it.childId, day = it.day, domain = it.domain, app = it.app, queries = it.queries, blocked = it.blocked) }
        return (usage + dns).toSet()
    }

    /** Sends the installed-app list when it has changed since the last report. */
    private suspend fun reportApps() {
        app.enforcer.appsChanged = false
        val apps = app.enforcer.installedApps()
        val hash = apps.hashCode()
        if (hash == app.store.appsHash) return
        val missing = app.client.putApps(apps)
        for (pkg in missing.take(200)) {
            val png = app.enforcer.iconPng(pkg) ?: continue
            runCatching { app.client.putIcon(pkg, png) }.onFailure { DebugLog.w(TAG, "icon upload failed for $pkg", it) }
        }
        app.store.appsHash = hash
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
                    override fun onOpen(webSocket: WebSocket, response: Response) { backoff = 5_000L; SyncStatus.socketConnected = true; DebugLog.i(TAG, "socket open") }
                    override fun onMessage(webSocket: WebSocket, text: String) { onSocketMessage(text) }
                    override fun onClosed(webSocket: WebSocket, code: Int, reason: String) { DebugLog.i(TAG, "socket closed: $code $reason"); closed.trySend(Unit) }
                    override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) { DebugLog.w(TAG, "socket lost: ${t.message ?: t.javaClass.simpleName}${response?.let { " (HTTP ${it.code})" } ?: ""}"); closed.trySend(Unit) }
                })
                closed.receive()
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                DebugLog.w(TAG, "socket failed", e)
            }
            socket = null
            SyncStatus.socketConnected = false
            if (!socketWanted) { backoff = 5_000L; continue }
            if (live.active) backoff = 1_000L // a parent is waiting
            withTimeoutOrNull(backoff) { socketWake.receive() }
            backoff = (backoff * 2).coerceAtMost(5 * 60_000L)
        }
    }

    /** Messages are hints only: what they announce is fetched with a signed answer. */
    private fun onSocketMessage(text: String) {
        val env = runCatching { app.client.json.decodeFromString(Envelope.serializer(), text) }.getOrNull() ?: return
        // Keys and taps are played one after the other, in the order they came.
        if (env.type == "live_input") inputs.trySend(env) else scope.launch { act(env) }
    }

    private val inputs = Channel<Envelope>(Channel.UNLIMITED)

    private suspend fun act(env: Envelope) {
        if (env.type != "ping" && env.type != "live_input") DebugLog.d(TAG) { "server says ${env.type}" }
        try {
            when (env.type) {
                "command" -> commands.fetch()
                "rules.changed" -> syncRules()
                "time.changed" -> { syncShared(); syncRules() }
                "app.updated" -> checkin()
                "live_input" -> if (live.active && live.control) env.data?.let { RemoteControl.perform(this, app.client.json.decodeFromJsonElement(RemoteInput.serializer(), it)) }
                "ping" -> socket?.send(app.client.json.encodeToString(Envelope.serializer(), Envelope("pong", env.id)))
            }
        } catch (e: Exception) {
            DebugLog.w(TAG, "after ${env.type}", e)
        }
    }

    companion object {
        private const val TAG = "AgentService"
        private const val SOCKET_LINGER_MS = 2 * 60_000L
        private const val SCREEN_OFF_LINGER_MS = 30_000L
        private const val ACTION_CHECKIN = "checkin"
        private const val ACTION_UPLOAD = "upload"
        private const val ACTION_DUE = "due"
        private const val RETRY_MINUTES = 5
        private const val SYNC_AWAKE_MS = 3 * 60_000L
        private const val AFTER_SYNC_AWAKE_MS = 10_000L

        private var awake: PowerManager.WakeLock? = null
        private var awakeUntil = 0L

        /**
         * Keeps the processor running for [ms], or for as long as an earlier call asked for unless
         * [shorten]. It ends by itself.
         */
        @Synchronized
        fun keepAwake(ctx: Context, ms: Long, shorten: Boolean = false) {
            val now = SystemClock.elapsedRealtime()
            awakeUntil = if (shorten) now + ms else maxOf(awakeUntil, now + ms)
            val lock = awake ?: ctx.applicationContext.getSystemService(PowerManager::class.java)
                .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "themis:checkin").apply { setReferenceCounted(false) }.also { awake = it }
            lock.acquire(awakeUntil - now)
        }

        fun start(ctx: Context) = ctx.startForegroundService(Intent(ctx, AgentService::class.java))

        @Volatile private var running: AgentService? = null

        /** Re-evaluates now (app switch, settings change). */
        fun poke(ctx: Context) {
            val r = running
            if (r != null) r.wake.trySend(Unit) else if (AgentApp.from(ctx).store.enrolled) start(ctx)
        }

        val current get() = running
        fun wakeChanged() { running?.wakeChanged() }

        /** Somebody tapped an app that is locked: a policy with triggers may open it. */
        fun lockedTapped() { running?.triggers?.tapped() }

        fun checkinNow(ctx: Context) = ctx.startForegroundService(Intent(ctx, AgentService::class.java).setAction(ACTION_CHECKIN))

        /** Sends what is waiting now, such as a request for more time. */
        fun uploadNow(ctx: Context) = ctx.startForegroundService(Intent(ctx, AgentService::class.java).setAction(ACTION_UPLOAD))

        /** Local midnight tonight, for "pause until tomorrow". */
        fun tomorrowMillis(): Long = LocalDate.now().plusDays(1).atStartOfDay(ZoneId.systemDefault()).toInstant().toEpochMilli()
    }
}
