package io.github.cerothen.themis.agent

import android.app.AppOpsManager
import android.app.admin.DevicePolicyManager
import android.app.usage.UsageEvents
import android.app.usage.UsageStatsManager
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.Process
import android.os.SystemClock
import android.provider.Settings
import android.telecom.TelecomManager
import io.github.cerothen.themis.domain.AppUsageDay
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.DeviceEvent
import io.github.cerothen.themis.domain.EarningProfile
import io.github.cerothen.themis.domain.Answer
import io.github.cerothen.themis.domain.ClickingThrough
import io.github.cerothen.themis.domain.LedgerEntry
import io.github.cerothen.themis.domain.LedgerKind
import io.github.cerothen.themis.domain.Mode
import io.github.cerothen.themis.domain.Policy
import io.github.cerothen.themis.domain.SettingsGuard
import io.github.cerothen.themis.domain.Slot
import io.github.cerothen.themis.domain.SuspendPlan
import io.github.cerothen.themis.domain.TimeAccount
import io.github.cerothen.themis.domain.Timeline
import io.github.cerothen.themis.domain.Trigger
import io.github.cerothen.themis.domain.Verdict
import java.time.Instant
import java.time.ZoneId
import java.time.temporal.ChronoUnit

/** Control tiers, lowest to highest, as the server names them. */
enum class Tier(val wire: String) {
    NOTIFY("notify"), USAGE_ACCESS("usage_access"), ACCESSIBILITY("accessibility"),
    DEVICE_ADMIN("device_admin"), DEVICE_OWNER("device_owner"),
}

/**
 * Applies the domain [Policy] with whatever the device allows: package suspension and status
 * bar lock as Device Owner, otherwise sending the child home from a blocked app through the
 * accessibility service.
 */
class Enforcer(private val ctx: Context, private val store: Store) {
    private val dpm = ctx.getSystemService(DevicePolicyManager::class.java)
    private val pm = ctx.packageManager
    val admin = ComponentName(ctx, AdminReceiver::class.java)
    private var lastSuspended: Set<String>? = null
    private var lastFullSync = 0L
    private var lastStatusBarLocked: Boolean? = null
    private val home get() = AgentApp.from(ctx).home
    /** Lockdowns, hardware and Wi-Fi, set as Device Owner. */
    val device = DeviceRules(ctx, store)
    /** A phone call is active: the microphone is never blocked during one. */
    @Volatile var inCall = false

    val isDeviceOwner: Boolean get() = dpm.isDeviceOwnerApp(ctx.packageName)
    /** Full control of this user account: as Device Owner, or as the owner of an account the Device Owner made. */
    val ownsUser: Boolean get() = isDeviceOwner || dpm.isProfileOwnerApp(ctx.packageName)
    val isAdminActive: Boolean get() = dpm.isAdminActive(admin)

    /** Whether this tablet can actually block apps (Device Owner, or the accessibility service on). */
    val canBlock: Boolean get() = ownsUser || hasAccessibility

    val hasUsageAccess: Boolean get() {
        val ops = ctx.getSystemService(AppOpsManager::class.java)
        @Suppress("DEPRECATION")
        val mode = if (Build.VERSION.SDK_INT >= 29) ops.unsafeCheckOpNoThrow(AppOpsManager.OPSTR_GET_USAGE_STATS, Process.myUid(), ctx.packageName)
        else ops.checkOpNoThrow(AppOpsManager.OPSTR_GET_USAGE_STATS, Process.myUid(), ctx.packageName)
        return mode == AppOpsManager.MODE_ALLOWED
    }

    val hasAccessibility: Boolean get() {
        val enabled = Settings.Secure.getString(ctx.contentResolver, Settings.Secure.ENABLED_ACCESSIBILITY_SERVICES) ?: return false
        return enabled.split(':').any { ComponentName.unflattenFromString(it)?.packageName == ctx.packageName }
    }

    val tier: Tier get() = when {
        ownsUser -> Tier.DEVICE_OWNER
        isAdminActive && hasAccessibility -> Tier.DEVICE_ADMIN
        hasAccessibility -> Tier.ACCESSIBILITY
        hasUsageAccess -> Tier.USAGE_ACCESS
        else -> Tier.NOTIFY
    }

    fun capabilities(): List<Capability> {
        val t = tier
        val around = Surroundings(ctx)
        fun cap(id: String, ok: Boolean, why: String) = Capability(id, ok, if (ok) null else why)
        fun owned(id: String, minSdk: Int) = when {
            !ownsUser -> Capability(id, false, "needs Device Owner")
            !isDeviceOwner && id !in ACCOUNT_CAN -> Capability(id, false, "set for the whole device by its main user")
            else -> cap(id, Build.VERSION.SDK_INT >= minSdk, "needs a newer Android version")
        }
        return listOf(
            cap("usage.per_app_time", hasUsageAccess || hasAccessibility, "needs Usage access or Accessibility"),
            cap("usage.web_history_browser", hasAccessibility, "needs Accessibility"),
            cap("screen.remote_control", hasAccessibility, "needs Accessibility"),
            cap("screen.live_pause", hasAccessibility, "needs Accessibility"),
            ScreenSound.missing(ctx).let { cap("screen.live_sound", it == null, it.orEmpty()) },
            cap("calls.log", ctx.checkSelfPermission(android.Manifest.permission.READ_CALL_LOG) == android.content.pm.PackageManager.PERMISSION_GRANTED, "needs the call log permission (granted automatically with full control)"),
            cap("calls.incoming_rules", Build.VERSION.SDK_INT >= 29 && CallControl.holds(ctx, android.app.role.RoleManager.ROLE_CALL_SCREENING), "needs Android 10 and the call screening role (one tap in admin mode)"),
            cap("calls.outgoing_rules", Build.VERSION.SDK_INT >= 29 && CallControl.holds(ctx, android.app.role.RoleManager.ROLE_CALL_REDIRECTION), "needs Android 10 and the call redirection role (one tap in admin mode)"),
            cap("connectivity.dns_filter", ownsUser || !NetworkControl.needsConsent(ctx), "needs the VPN permission (allowed on the device)"),
            cap("connectivity.wireguard", ownsUser || !NetworkControl.needsConsent(ctx), "needs the VPN permission (allowed on the device)"),
            cap("blocking.app_block", t >= Tier.ACCESSIBILITY, "needs Accessibility or Device Owner"),
            cap("blocking.time_limits", t >= Tier.ACCESSIBILITY, "needs Accessibility or Device Owner"),
            cap("blocking.lock_now", isAdminActive || ownsUser, "needs Device admin"),
            cap("blocking.screen_off_untouched", hasAccessibility && (isAdminActive || ownsUser || Build.VERSION.SDK_INT >= 28), "needs Accessibility, and Device admin before Android 9"),
            cap("device.screen_timeout", isDeviceOwner && Build.VERSION.SDK_INT >= 28, if (isDeviceOwner) "needs Android 9 or later" else "needs Device Owner"),
            cap("blocking.kiosk", ownsUser, "needs Device Owner"),
            cap("home.launcher", t >= Tier.ACCESSIBILITY, "needs Accessibility or Device Owner"),
            cap("home.app_grid", true, ""),
            cap("home.handover", t >= Tier.ACCESSIBILITY, "needs Accessibility or Device Owner"),
            cap("blocking.status_bar", ownsUser, "needs Device Owner"),
            cap("apps.self_update", isDeviceOwner || Root.given(ctx) || Offboarding.canRemoveSilently(ctx), "needs Device Owner, or wireless debugging approved in the USB setup, for updates without a tap"),
            cap("device.location", hasLocation(), "needs the Location permission (granted by Device Owner or allowed in Admin info)"),
            cap("location.history", hasLocation(), "needs the Location permission"),
            cap("places.geofence", hasLocation(), "needs the Location permission"),
            cap("files.browse", DeviceFiles.allowed(ctx), "needs access to all files (part of the USB setup, or one tap in Admin info)"),
            cap("files.transfer", DeviceFiles.allowed(ctx), "needs access to all files"),
            cap("files.delete", DeviceFiles.allowed(ctx), "needs access to all files"),
            cap("apps.install_remote", true, ""),
            cap("device.terminal", true, ""),
            cap("device.volume_limit", !ctx.getSystemService(android.media.AudioManager::class.java).isVolumeFixed, "the volume of this device can't be changed"),
            around.missing(Trigger.CONNECTED).let { cap("trigger.bluetooth_connected", it == null, it.orEmpty()) },
            around.missing(Trigger.SEEN).let { cap("trigger.bluetooth_seen", it == null, it.orEmpty()) },
            around.missing(Trigger.WIFI).let { cap("trigger.wifi", it == null, it.orEmpty()) },
            around.missing(Trigger.WIFI_SEEN).let { cap("trigger.wifi_seen", it == null, it.orEmpty()) },
            cap("trigger.charging", true, ""),
            cap("trigger.no_internet", true, ""),
            cap("connectivity.safe_search", ownsUser || !NetworkControl.needsConsent(ctx), "needs the VPN permission"),
        ) + OWNER_ONLY.map { (id, minSdk) ->
            owned(id, minSdk)
        } + listOf(
            cap("device.manage_users", isDeviceOwner && DeviceUsers.supported, if (isDeviceOwner) "this device only has one user" else "needs Device Owner in the device's main user"),
            cap("device.user_apps", t >= Tier.ACCESSIBILITY, "needs Accessibility or Device Owner"),
        ) + HARDWARE.map { (id, feature) ->
            when {
                !pm.hasSystemFeature(feature.first) -> Capability(id, false, "this device doesn't have it")
                else -> owned(id, feature.second)
            }
        }
    }

    private fun hasLocation() = androidx.core.content.ContextCompat.checkSelfPermission(ctx, android.Manifest.permission.ACCESS_FINE_LOCATION) ==
        PackageManager.PERMISSION_GRANTED || androidx.core.content.ContextCompat.checkSelfPermission(ctx, android.Manifest.permission.ACCESS_COARSE_LOCATION) ==
        PackageManager.PERMISSION_GRANTED

    /** Device Owner only, Android 11 and newer: switches location on. */
    fun locationOn() { if (Build.VERSION.SDK_INT >= 30) dpm.setLocationEnabled(admin, true) }

    /** Device Owner only: grants this app one of its own runtime permissions. */
    fun grantSelf(permission: String) {
        if (dpm.getPermissionGrantState(admin, ctx.packageName, permission) == DevicePolicyManager.PERMISSION_GRANT_STATE_GRANTED) return
        dpm.setPermissionGrantState(admin, ctx.packageName, permission, DevicePolicyManager.PERMISSION_GRANT_STATE_GRANTED)
    }

    /** An app's launcher icon as a 96 px PNG for the server, or null if it can't be drawn or is too big. */
    fun iconPng(pkg: String): ByteArray? = runCatching {
        val d = ctx.packageManager.getApplicationIcon(pkg)
        val bmp = android.graphics.Bitmap.createBitmap(96, 96, android.graphics.Bitmap.Config.ARGB_8888)
        d.setBounds(0, 0, 96, 96)
        d.draw(android.graphics.Canvas(bmp))
        val out = java.io.ByteArrayOutputStream()
        bmp.compress(android.graphics.Bitmap.CompressFormat.PNG, 100, out)
        bmp.recycle()
        out.toByteArray().takeIf { it.size <= 64 * 1024 }
    }.getOrNull()

    private fun appLabel(pkg: String): String? = runCatching {
        ctx.packageManager.getApplicationLabel(ctx.packageManager.getApplicationInfo(pkg, 0)).toString()
    }.getOrNull()

    /** Until when (elapsed time) a parent who gave the device PIN may use Android's settings here. */
    @Volatile private var adminUntil = 0L

    /** A parent entered the device PIN: Android's settings open although the rules block them, for what Admin info sends them to. */
    fun openForAdmin(ms: Long) { adminUntil = SystemClock.elapsedRealtime() + ms }
    fun closeForAdmin() { adminUntil = 0 }

    /** Android's own pages that Admin info leads to, while a parent has it open. */
    private fun adminApps(): Set<String> = if (SystemClock.elapsedRealtime() >= adminUntil) emptySet() else SettingsGuard.PACKAGES + SYSTEM_PAGES + settingsApp

    /** The app with Android's settings; some brands have their own. */
    private val settingsApp: String get() = pm.resolveActivity(Intent(Settings.ACTION_SETTINGS), PackageManager.MATCH_DEFAULT_ONLY)?.activityInfo?.packageName ?: "com.android.settings"

    /** Whether Android's settings open for whoever uses the device now. */
    val settingsOpen: Boolean get() = settingsApp !in held(setOf(settingsApp))

    /** The home screen in use; null while Android has none chosen. */
    private val homeApp: String? get() =
        pm.resolveActivity(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_HOME), PackageManager.MATCH_DEFAULT_ONLY)?.activityInfo?.packageName

    /**
     * Whether [pkg] is part of the system and not something a child chose to use: the home screen,
     * the settings, and preinstalled apps without an icon. The server's reports go by the same
     * (`devices.PartOfSystem`), and it tells about apps that only the child's other devices have.
     */
    private fun partOfSystem(pkg: String, elsewhere: Set<String>): Boolean {
        val info = runCatching { pm.getApplicationInfo(pkg, 0) }.getOrNull() ?: return pkg in elsewhere
        if (pkg == homeApp || pkg == settingsApp || pkg in home.builtIn()) return true
        return info.flags and android.content.pm.ApplicationInfo.FLAG_SYSTEM != 0 &&
            pm.queryIntentActivities(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER).setPackage(pkg), 0).isEmpty()
    }

    /** Packages the agent never blocks: itself, the home screen in use and those that came with the device, the phone app and emergency apps, the system UI. */
    fun essentialPackages(): Set<String> {
        val out = mutableSetOf(ctx.packageName, "com.android.systemui", "android")
        homeApp?.let(out::add)
        out += home.builtIn()
        ctx.getSystemService(TelecomManager::class.java)?.defaultDialerPackage?.let(out::add)
        listOf("com.android.emergency", "com.google.android.dialer", "com.android.phone").forEach(out::add)
        return out
    }

    /** Apps with a launcher icon: the ones a child can open, and so the ones worth suspending. */
    fun launchablePackages(): Set<String> =
        pm.queryIntentActivities(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER), 0)
            .mapTo(mutableSetOf()) { it.activityInfo.packageName }

    /** Whether somebody else can take over the device until the next lock. */
    val canSwitchChild: Boolean get() = asksForChild || (store.rules?.children?.size ?: 0) > 1

    /** Whether children choose who they are at each unlock. */
    val asksForChild: Boolean get() = store.rules?.let { it.asks && it.children.isNotEmpty() } == true

    /** Every installed app with its label, for the server's app picker. */
    @Suppress("DEPRECATION")
    fun installedApps(): List<ServerClient.InstalledApp> {
        val launchable = launchablePackages()
        val manual = store.manualSuspended
        val held = held(launchable)
        val wakeApp = WakePush.keep(ctx)
        val homes = home.packages()
        return pm.getInstalledPackages(0).mapNotNull { p ->
            val ai = p.applicationInfo ?: return@mapNotNull null
            ServerClient.InstalledApp(
                `package` = p.packageName,
                label = ai.loadLabel(pm).toString().take(200),
                version = p.versionName?.take(100),
                system = ai.flags and android.content.pm.ApplicationInfo.FLAG_SYSTEM != 0,
                launchable = p.packageName in launchable,
                state = when {
                    p.packageName in held -> if (p.packageName in manual) "suspended" else "blocked"
                    ai.flags and android.content.pm.ApplicationInfo.FLAG_SUSPENDED != 0 -> "suspended"
                    !ai.enabled -> "disabled"
                    else -> null
                },
                wakes = true.takeIf { p.packageName == wakeApp },
                category = CATEGORIES[ai.category] ?: "game".takeIf { ai.flags and android.content.pm.ApplicationInfo.FLAG_IS_GAME != 0 },
                home = true.takeIf { p.packageName in homes },
            )
        }.sortedBy { it.`package` }
    }

    /** Who uses the device: whoever signed in since the last lock, or on a device that doesn't ask, its own child. */
    fun childId(): String? {
        val r = store.rules ?: return null
        return r.current(store.sessionChildId)?.id
    }

    /** The rules in force: the current child's, or the device's own with nobody signed in. */
    fun rulesNow(): ChildRules? = store.rules?.let { r -> childId()?.let(r::child) ?: r.noChild }

    /** A parent paused the rules for as long as they control the screen. Never stored, so a restart ends it; see [LiveShare]. */
    @Volatile var pausedLive = false

    /** Paused by the override PIN or a command. */
    private val pausedByHand get() = pausedLive || System.currentTimeMillis() < store.pausedUntil

    /** The same, or by a temporary window. */
    fun pausedNow(): Boolean = pausedByHand || policy()?.paused == true

    /** When the pause going on ends by the clock, and by the time since the start of the device, which nobody can change. */
    private var pauseEnd: Pair<Long, Long>? = null

    /** The pause of [policy] took its time, but the clock was set back and doesn't show it. */
    private fun pauseRanOut(policy: Policy): Boolean {
        if (pausedLive) return false
        val end = maxOf(store.pausedUntil, policy.slot?.takeIf { it.mode == Mode.PAUSE }?.endsAt?.toEpochMilli() ?: 0)
        val now = SystemClock.elapsedRealtime()
        val known = pauseEnd?.takeIf { it.first == end } ?: (end to now + end - System.currentTimeMillis()).also { pauseEnd = it }
        return now >= known.second
    }

    /** The policy now, or null when no rules have arrived (nothing to enforce yet). */
    fun policy(now: Instant = Instant.now()): Policy? {
        val bundle = store.rules ?: return null
        val child = childId()
        val zone = ZoneId.systemDefault()
        val elsewhere = child?.let(store.shared::child)?.usage.orEmpty().filter { it.system }.mapTo(mutableSetOf()) { it.packageName }
        return Policy(
            bundle = bundle,
            childId = child,
            now = now,
            zone = zone,
            entries = if (child == null) emptyList() else entriesFor(child),
            essential = essentialPackages(),
            paused = pausedByHand,
            usedToday = if (child == null) emptyMap() else usedOn(child, now.atZone(zone).toLocalDate().toString()),
            localTemp = store.localTemp,
            extraAllowed = adminApps() + if (installsOpen(child)) setOf(PLAY_STORE) else emptySet(),
            // This app's home screen counts like any other; its pages, such as the learning games, don't.
            launcher = setOfNotNull(homeApp).minus(ctx.packageName) + if (LauncherActivity.front) setOf(ctx.packageName) else emptySet(),
            ownHome = ctx.packageName,
            system = { partOfSystem(it, elsewhere) },
            bank = if (child == null) 0 else bankBalance(child),
            bankAllowance = { if (child == null) 0 else bankAllowance(child, it) },
        )
    }

    /** A parent approved an app: the store may install it for a while. */
    fun installsOpen(child: String?): Boolean = store.installWindow?.let { it.childId == child && System.currentTimeMillis() < it.until } == true

    private fun callActive() = inCall ||
        ctx.getSystemService(android.media.AudioManager::class.java).mode.let { it == android.media.AudioManager.MODE_IN_CALL || it == android.media.AudioManager.MODE_IN_COMMUNICATION }

    /** The apps among [launchable] that nobody can use right now, by the rules, the lockout or a parent's command. */
    private fun held(launchable: Set<String>, policy: Policy? = policy()): Set<String> = when {
        Lockout.state(store) == Lockout.State.RELEASED || !canBlock -> emptySet()
        Lockout.state(store) == Lockout.State.LOCKED -> launchable - essentialPackages() - adminApps()
        policy?.paused == true -> emptySet()
        else -> policy?.suspendSet(launchable).orEmpty() + (store.manualSuspended + home.blocked(policy) - essentialPackages() - adminApps())
    } - setOfNotNull(if (ownsUser) WakePush.keep(ctx) else null)

    /** Every app that isn't blocked now, those without an icon included: apps open parts of the system, such as the file picker. */
    @Suppress("DEPRECATION")
    fun openApps(): Set<String> = pm.getInstalledApplications(0).mapTo(mutableSetOf()) { it.packageName } - held(launchablePackages()) - home.packages()

    /** Whether the device lets this app block [pkg]. */
    fun canBlock(pkg: String): Boolean = pkg !in store.unblockable

    /** Apps were blocked or opened since the list of apps was last reported. */
    @Volatile var appsChanged = false

    /** Applies [policy]; returns whether [foreground] was blocked. */
    fun apply(policy: Policy?, foreground: String?, screenOn: Boolean): Boolean {
        val lockout = Lockout.state(store)
        if (lockout == Lockout.State.RELEASED) { liftAll(); home.apply(policy); home.settle(policy, foreground); return false }
        if (policy != null) home.apply(policy)
        val open = essentialPackages() + adminApps()
        val locked = lockout == Lockout.State.LOCKED
        // Nothing holds during a pause; only this app can't be removed.
        val paused = policy?.paused == true && !locked
        val manual = if (paused) emptySet() else store.manualSuspended - open
        val blocked = foreground != null &&
            (if (locked) foreground !in open else foreground in manual || policy?.verdict(foreground) is Verdict.Block)
        // The push app that wakes this device is never suspended, or the server couldn't reach the
        // device until its next check-in. It runs on in the background; the rules hold on the screen.
        val wakeApp = WakePush.keep(ctx)
        if (ownsUser) {
            val launchable = launchablePackages()
            val want = held(launchable, policy)
            val now = SystemClock.elapsedRealtime()
            val prev = lastSuspended
            // After a restart, and every 10 minutes, set every app's state outright instead of
            // only the changes, so nothing stays unblocked (or blocked) by mistake.
            val full = prev == null || now - lastFullSync > 10 * 60_000L
            val plan = SuspendPlan.of(prev, want, launchable + home.packages(), full)
            if (full) lastFullSync = now
            if (prev != want) DebugLog.i(TAG, "blocked apps: ${want.size} of ${launchable.size}" +
                (want - prev.orEmpty()).takeIf { it.isNotEmpty() }?.let { "; now blocked: ${it.sorted().joinToString()}" }.orEmpty() +
                (prev.orEmpty() - want).takeIf { it.isNotEmpty() }?.let { "; now open: ${it.sorted().joinToString()}" }.orEmpty())
            if (plan.suspend.isNotEmpty()) dpm.setPackagesSuspended(admin, plan.suspend.toTypedArray(), true)
                .let { refused ->
                    if (refused.isNotEmpty()) DebugLog.w(TAG, "could not suspend: ${refused.joinToString()}")
                    val known = store.unblockable - plan.suspend + refused
                    if (known != store.unblockable) { store.unblockable = known; home.appsChanged() }
                }
            if (plan.unsuspend.isNotEmpty()) dpm.setPackagesSuspended(admin, plan.unsuspend.toTypedArray(), false)
            if (prev != null && prev != want) appsChanged = true
            lastSuspended = want
            val lockBar = !locked && (policy?.lockStatusBar == true || SignInHold.wanted(AgentApp.from(ctx)))
            if (lockBar != lastStatusBarLocked) {
                DebugLog.i(TAG, "status bar ${if (lockBar) "locked" else "open"}, accepted: ${statusBar(lockBar)}")
                lastStatusBarLocked = lockBar
            }
            if (full) dpm.setShortSupportMessage(admin, ctx.getString(R.string.support_message, brandName(ctx)))
            policy?.let {
                // Installs are held only while someone could tap Install, so apps still update overnight.
                val hold = screenOn && !it.paused && it.rules.flag("software.install_requests") && !installsOpen(it.childId)
                device.apply(it.rules, paused, paused && pauseRanOut(it), callActive(), hold, wakeApp.takeUnless { paused }, full)
            }
            if (blocked && foreground == wakeApp) {
                ctx.startActivity(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_HOME).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                if (locked) MainActivity.open(ctx)
                else BlockedActivity.show(ctx, policy?.verdict(foreground) as? Verdict.Block, appLabel(foreground))
            }
        } else if (blocked && foreground != null) {
            if (locked) { BlockerAccessibilityService.goHome(); MainActivity.open(ctx) }
            else {
                val why = policy?.verdict(foreground) as? Verdict.Block
                BlockerAccessibilityService.block(why, appLabel(foreground))
            }
        }
        if (policy != null) home.settle(policy, foreground)
        lifted = false
        return blocked
    }

    /** Another account may only do this from Android 9 on. */
    private fun statusBar(locked: Boolean) = (isDeviceOwner || Build.VERSION.SDK_INT >= 28) && runCatching { dpm.setStatusBarDisabled(admin, locked) }.getOrDefault(false)

    private var lifted = false

    /** Lifts every restriction this agent placed. Stays Device Owner. */
    fun liftAll() {
        if (!ownsUser || lifted) return
        DebugLog.i(TAG, "lifting every restriction")
        // Home screens may have no icon of their own, so they aren't among the launchable apps.
        dpm.setPackagesSuspended(admin, (launchablePackages() + home.packages()).toTypedArray(), false)
        statusBar(false)
        device.lift()
        dpm.setShortSupportMessage(admin, null)
        lastSuspended = null
        lastStatusBarLocked = null
        lifted = true
    }

    fun lockNow() { if (isAdminActive || ownsUser) dpm.lockNow() }

    /** Turns the screen off, also without device admin. */
    fun screenOff() {
        if (isAdminActive || ownsUser) dpm.lockNow()
        else if (Build.VERSION.SDK_INT >= 28) BlockerAccessibilityService.service()?.performGlobalAction(android.accessibilityservice.AccessibilityService.GLOBAL_ACTION_LOCK_SCREEN)
    }

    /** Removes Device Owner and device admin. Only reachable from Admin info and offboarding. */
    @Suppress("DEPRECATION")
    fun releaseDeviceOwner() {
        home.release()
        OtherAgents.letGo(ctx)
        lifted = false
        liftAll()
        if (isDeviceOwner) dpm.clearDeviceOwnerApp(ctx.packageName)
        else if (ownsUser) dpm.clearProfileOwner(admin)
        if (isAdminActive) dpm.removeActiveAdmin(admin)
    }

    /** Whether [pkg] calls itself a game. */
    fun isGame(pkg: String): Boolean = runCatching {
        val ai = ctx.packageManager.getApplicationInfo(pkg, 0)
        @Suppress("DEPRECATION") // older games only have the flag
        ai.category == android.content.pm.ApplicationInfo.CATEGORY_GAME || ai.flags and android.content.pm.ApplicationInfo.FLAG_IS_GAME != 0
    }.getOrDefault(false)

    /** The app in front: from the accessibility service when on, otherwise from usage events. */
    fun foregroundPackage(): String? {
        BlockerAccessibilityService.front()?.let { return it }
        if (!hasUsageAccess) return null
        val usm = ctx.getSystemService(UsageStatsManager::class.java)
        val end = System.currentTimeMillis()
        val events = usm.queryEvents(end - 60 * 60 * 1000, end)
        val e = UsageEvents.Event()
        var last: String? = null
        while (events.hasNextEvent()) {
            events.getNextEvent(e)
            if (e.eventType == UsageEvents.Event.ACTIVITY_RESUMED) last = e.packageName
        }
        return last
    }

    // --- The child's time ----------------------------------------------------------------------

    /** Records [amounts] for [child]. Entries are kept 10 days here; the server holds the history. */
    @Synchronized
    fun record(child: String, amounts: List<Pair<LedgerKind, Long>>, ref: String?) {
        val todo = amounts.filter { it.second > 0 || it.first == LedgerKind.REVOKED || it.first == LedgerKind.REVOKED_WINDOW }
        if (todo.isEmpty()) return
        val now = Instant.now().truncatedTo(ChronoUnit.SECONDS)
        val cutoff = now.minus(10, ChronoUnit.DAYS).toString()
        val sent = store.uploadedSeq
        store.ledger = store.ledger.filter { it.at >= cutoff || it.seq > sent } +
            todo.map { (kind, s) -> LedgerEntry(kind, s, ref, child, store.takeSeq(), now.toString()) }
    }

    /** Foreground seconds per window, from the meter. */
    fun recordUsed(used: Map<String, Long>) {
        val child = childId() ?: return
        for ((ref, s) in used) record(child, listOf(LedgerKind.USED to s), ref)
    }

    /**
     * Seconds the child in front of the device used per window, and per app, while nobody touched
     * it. They count like any others but aren't noted yet, because most of it is given back
     * when it turns out that the device was left alone ([io.github.cerothen.themis.domain.Use]).
     */
    @Volatile var doubtful: Pair<Map<String, Long>, List<AppUsageDay>> = emptyMap<String, Long>() to emptyList()

    /**
     * [child]'s time: this device's ledger plus the window totals from the child's other devices
     * and parents. Limits belong to the child, not the device. Granted time left unused has
     * lapsed, and gives way to a later window.
     */
    fun entriesFor(child: String): List<LedgerEntry> {
        val now = Instant.now()
        val held = if (child != childId()) emptyList() else doubtful.first.map { (ref, s) -> LedgerEntry(LedgerKind.USED, s, ref, child, 0, now.toString()) }
        val all = store.ledger.filter { it.childId == child } + held + (store.shared.child(child)?.entries() ?: emptyList())
        val rules = store.rules?.child(child) ?: return all
        return TimeAccount.lapse(all, now) { Timeline.grantWindow(rules, it, now, ZoneId.systemDefault(), store.localTemp) }
    }

    /** [child]'s foreground seconds per package on [day], on this device and their others. */
    fun usedOn(child: String, day: String): Map<String, Long> {
        val mine = (store.usage + doubtful.second).filter { it.day == day && it.childId == child }.groupingBy { it.packageName }.fold(0L) { n, x -> n + x.seconds }
        val others = store.shared.child(child)?.usageOn(day) ?: emptyMap()
        return (mine.keys + others.keys).associateWith { (mine[it] ?: 0L) + (others[it] ?: 0L) }
    }

    /** [child]'s banked time, shared by all their devices. */
    fun bankBalance(child: String): Long =
        TimeAccount.bank(store.ledger.filter { it.childId == child }, store.shared.child(child)?.bankSeconds ?: 0, store.shared.ledgerSeq)

    /** Credits [seconds] a child earned in the current window. */
    fun earn(child: String, slot: Slot, profile: EarningProfile, seconds: Long) = record(child, TimeAccount.earned(slot, profile, seconds), slot.ref)

    /**
     * Notes an answer in the current window. When the child has only been clicking through, takes
     * back the time that brought, ends earning for this window and tells parents.
     */
    @Synchronized
    fun clickedThrough(slot: Slot, profile: EarningProfile, answer: Answer): Boolean {
        val child = answer.childId
        store.answers = store.answers.filter { it.childId != child || it.ref == answer.ref } + answer
        val bad = ClickingThrough.find(store.answers.filter { it.childId == child })
        if (bad.isEmpty()) return false
        val change = TimeAccount.revoked(slot, profile, bad.sumOf { it.earned }, bankBalance(child), entriesFor(child))
        record(child, listOf(change), slot.ref)
        store.revokeSessions(bad.map { it.id })
        store.answers = store.answers.filter { it.childId != child }
        store.addEvent(DeviceEvent(DeviceEvent.EARNING_REVOKED, child, Instant.now().toString(), seconds = change.second, questions = bad.size))
        DebugLog.i("Earning", "clicked through ${bad.size} answers, ${change.second} s revoked")
        return true
    }

    /**
     * Tells parents once per window when a child went past a limit because devices that were
     * offline could not see each other's time. Balances stay at 0.
     */
    fun noteOveruse(policy: Policy) {
        val child = policy.childId ?: return
        val slot = policy.slot ?: return
        val key = "$child|${slot.ref}"
        if (store.overuseTold == key) return
        val over = TimeAccount.overBy(slot, entriesFor(child))
        if (over < 60) return
        store.overuseTold = key
        store.addEvent(DeviceEvent(DeviceEvent.OVERUSE, child, Instant.now().toString(), seconds = over))
    }

    /**
     * Returns banked time the child drew but didn't use when a window ends, and draws more while
     * a window that allows it runs on banked time. Returns whether the ledger changed.
     */
    @Synchronized
    fun bankStep(policy: Policy): Boolean {
        val child = policy.child ?: return false
        val slot = policy.slot
        var changed = false
        val last = store.lastWindow
        if (last != null && (last.childId != child.id || last.ref != slot?.ref)) {
            val mine = entriesFor(last.childId)
            val ended = Slot(last.segment, last.segment.startsAt, last.segment.endsAt, last.ref)
            // Another of the child's devices may still be in this window; only its end settles it.
            val over = policy.now >= last.segment.endsAt || last.childId == child.id
            if (over && !TimeAccount.settled(ended, mine)) {
                val back = TimeAccount.unusedDraw(ended, mine, policy.bundle.child(last.childId)?.earnings?.get(last.segment.earningId))
                if (back > 0) { record(last.childId, listOf(LedgerKind.BANKED to back), last.ref); changed = true }
            }
        }
        val now = slot?.takeIf { it.mode == io.github.cerothen.themis.domain.Mode.TIME_LIMITED }?.let { LastWindow(child.id, it.ref, it.segment) }
        if (now != last) store.lastWindow = now
        val spend = entriesFor(child.id).let { mine ->
            TimeAccount.bankToSpend(slot, mine, TimeAccount.planned(slot, mine, policy.earning, bankAllowance(child.id, slot?.ref), bankBalance(child.id)), policy.dailyRemaining)
        }
        if (spend > 0) { record(child.id, listOf(LedgerKind.BANK_SPENT to spend), slot!!.ref); changed = true }
        return changed
    }

    /** Seconds of banked time the child chose to use in window [ref]. */
    fun bankAllowance(child: String, ref: String?): Long {
        val p = store.bankChoice?.split('|') ?: return 0
        return if (ref != null && p.size == 3 && p[0] == child && p[1] == ref) p[2].toLongOrNull() ?: 0 else 0
    }

    /**
     * The child adds [seconds] of banked time to window [ref], or puts them back when negative.
     * Only what isn't drawn yet can go back; of a minute already begun the rest returns when the window ends.
     */
    @Synchronized
    fun changeBank(child: String, ref: String, seconds: Long) {
        val p = policy()?.takeIf { it.childId == child && it.slot?.ref == ref && TimeAccount.usesBank(it.slot) } ?: return
        store.bankChoice = "$child|$ref|${p.bankAdded - p.plannedBank + (p.plannedBank + seconds).coerceIn(0, p.bank)}"
        store.bankAsked = "$child|$ref"
    }

    /** Whether to offer the child their banked time in the current window. */
    fun offersBank(policy: Policy?, soonSeconds: Long = 120): Boolean {
        val child = policy?.childId ?: return false
        return !policy.paused && policy.plannedBank == 0L && TimeAccount.shouldOfferBank(policy.slot, entriesFor(child), policy.freeBank, policy.dailyRemaining, soonSeconds)
    }

    companion object {
        private const val TAG = "Enforcer"
        const val PLAY_STORE = "com.android.vending"

        /** What the server calls Android's kinds of apps. */
        private val CATEGORIES = listOf("game", "audio", "video", "image", "social", "news", "maps", "productivity", "accessibility").withIndex().associate { it.index to it.value }

        /** Pages Android shows for a question asked from its settings or by this app. */
        private val SYSTEM_PAGES = setOf("com.android.permissioncontroller", "com.google.android.permissioncontroller", "com.android.vpndialogs")

        /** Matrix features that only need Device Owner, with their first Android version. */
        private val OWNER_ONLY = mapOf(
            "device.block_accounts" to 26, "device.block_add_user" to 26, "device.block_safe_boot" to 26, "device.block_factory_reset" to 26,
            "device.auto_time" to 26, "device.block_unknown_sources" to 26, "device.block_usb_debugging" to 26, "apps.install_requests" to 26,
            "connectivity.block_airplane" to 28, "connectivity.block_wifi_config" to 26, "wifi.provision" to 26, "wifi.block" to 26,
            "hardware.microphone" to 26, "hardware.mobile_data" to 26, "hardware.external_storage" to 26, "hardware.tethering" to 26,
            "hardware.usb_file_transfer" to 26, "hardware.screen_capture" to 26, "integrity.release_on_expiry" to 26,
        )

        /** Those that the owner of a single user account can set for that account. */
        private val ACCOUNT_CAN = setOf("device.block_accounts", "device.block_unknown_sources", "device.block_usb_debugging", "apps.install_requests",
            "hardware.camera", "hardware.screen_capture", "integrity.release_on_expiry")

        /** Features that also need the hardware itself. */
        private val HARDWARE = mapOf(
            "hardware.camera" to (PackageManager.FEATURE_CAMERA_ANY to 26),
            "hardware.bluetooth" to (PackageManager.FEATURE_BLUETOOTH to 26),
            "connectivity.bluetooth_power" to (PackageManager.FEATURE_BLUETOOTH to 26),
            "connectivity.keep_wifi_on" to (PackageManager.FEATURE_WIFI to 26),
            "hardware.nfc" to (PackageManager.FEATURE_NFC to 35),
        )
    }
}
