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
import android.provider.Settings
import android.telecom.TelecomManager
import io.github.cerothen.themis.domain.LedgerEntry
import io.github.cerothen.themis.domain.LedgerKind
import io.github.cerothen.themis.domain.TimeAccount
import io.github.cerothen.themis.domain.Policy
import io.github.cerothen.themis.domain.Verdict
import java.time.Instant
import java.time.LocalDateTime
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

    val isDeviceOwner: Boolean get() = dpm.isDeviceOwnerApp(ctx.packageName)
    val isAdminActive: Boolean get() = dpm.isAdminActive(admin)

    /** Whether this tablet can actually block apps (Device Owner, or the accessibility service on). */
    val canBlock: Boolean get() = isDeviceOwner || hasAccessibility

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
        isDeviceOwner -> Tier.DEVICE_OWNER
        isAdminActive && hasAccessibility -> Tier.DEVICE_ADMIN
        hasAccessibility -> Tier.ACCESSIBILITY
        hasUsageAccess -> Tier.USAGE_ACCESS
        else -> Tier.NOTIFY
    }

    fun capabilities(): List<Capability> {
        val t = tier
        fun cap(id: String, ok: Boolean, why: String) = Capability(id, ok, if (ok) null else why)
        return listOf(
            cap("usage.per_app_time", hasUsageAccess || hasAccessibility, "needs Usage access or Accessibility"),
            cap("usage.web_history_browser", hasAccessibility, "needs Accessibility"),
            cap("screen.remote_control", hasAccessibility, "needs Accessibility"),
            cap("calls.log", ctx.checkSelfPermission(android.Manifest.permission.READ_CALL_LOG) == android.content.pm.PackageManager.PERMISSION_GRANTED, "needs the call log permission (granted automatically with full control)"),
            cap("calls.incoming_rules", Build.VERSION.SDK_INT >= 29 && CallControl.holds(ctx, android.app.role.RoleManager.ROLE_CALL_SCREENING), "needs Android 10 and the call screening role (one tap in admin mode)"),
            cap("calls.outgoing_rules", Build.VERSION.SDK_INT >= 29 && CallControl.holds(ctx, android.app.role.RoleManager.ROLE_CALL_REDIRECTION), "needs Android 10 and the call redirection role (one tap in admin mode)"),
            cap("connectivity.dns_filter", isDeviceOwner || !NetworkControl.needsConsent(ctx), "needs the VPN permission (allowed on the tablet)"),
            cap("connectivity.wireguard", isDeviceOwner || !NetworkControl.needsConsent(ctx), "needs the VPN permission (allowed on the tablet)"),
            cap("blocking.app_block", t >= Tier.ACCESSIBILITY, "needs Accessibility or Device Owner"),
            cap("blocking.time_limits", t >= Tier.ACCESSIBILITY, "needs Accessibility or Device Owner"),
            cap("blocking.lock_now", isAdminActive || isDeviceOwner, "needs Device admin"),
            cap("blocking.status_bar", isDeviceOwner, "needs Device Owner"),
            cap("apps.self_update", isDeviceOwner, "needs Device Owner for silent updates"),
            cap("device.location", hasLocation(), "needs the Location permission (granted by Device Owner or allowed in admin mode)"),
        )
    }

    private fun hasLocation() = androidx.core.content.ContextCompat.checkSelfPermission(ctx, android.Manifest.permission.ACCESS_FINE_LOCATION) ==
        PackageManager.PERMISSION_GRANTED || androidx.core.content.ContextCompat.checkSelfPermission(ctx, android.Manifest.permission.ACCESS_COARSE_LOCATION) ==
        PackageManager.PERMISSION_GRANTED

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

    /** Packages the agent never blocks: itself, the launcher, the dialer, system UI, settings in admin use. */
    fun essentialPackages(): Set<String> {
        val out = mutableSetOf(ctx.packageName, "com.android.systemui", "android")
        pm.resolveActivity(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_HOME), PackageManager.MATCH_DEFAULT_ONLY)
            ?.activityInfo?.packageName?.let(out::add)
        ctx.getSystemService(TelecomManager::class.java)?.defaultDialerPackage?.let(out::add)
        listOf("com.android.emergency", "com.google.android.dialer", "com.android.phone").forEach(out::add)
        return out
    }

    /** Apps with a launcher icon: the ones a child can open, and so the ones worth suspending. */
    fun launchablePackages(): Set<String> =
        pm.queryIntentActivities(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER), 0)
            .mapTo(mutableSetOf()) { it.activityInfo.packageName }

    /** Whether the tablet asks who is using it at each unlock. */
    val asksForChild: Boolean get() = store.rules?.let { it.loginMode == "ask" && it.children.isNotEmpty() } == true

    /** Every installed app with its label, for the server's app picker. */
    @Suppress("DEPRECATION")
    fun installedApps(): List<ServerClient.InstalledApp> {
        val launchable = launchablePackages()
        return pm.getInstalledPackages(0).mapNotNull { p ->
            val ai = p.applicationInfo ?: return@mapNotNull null
            ServerClient.InstalledApp(
                `package` = p.packageName,
                label = ai.loadLabel(pm).toString().take(200),
                version = p.versionName?.take(100),
                system = ai.flags and android.content.pm.ApplicationInfo.FLAG_SYSTEM != 0,
                launchable = p.packageName in launchable,
            )
        }.sortedBy { it.`package` }
    }

    /** The current child: the stored choice, the device's default child, or the only child in the bundle. */
    fun childId(): String? {
        val r = store.rules
        if (asksForChild) return store.sessionChildId?.takeIf { id -> r?.child(id) != null }
        return store.childId?.takeIf { id -> r == null || r.child(id) != null }
            ?: r?.defaultChildId ?: r?.children?.singleOrNull()?.id
    }

    /** The policy now, or null when no rules have arrived (nothing to enforce yet). */
    fun policy(now: LocalDateTime = LocalDateTime.now()): Policy? {
        val bundle = store.rules ?: return null
        val cutoff = Instant.now().minus(30, ChronoUnit.DAYS).toString()
        val child = childId()
        val today = now.toLocalDate().toString()
        val used = if (child == null || bundle.child(child)?.appLimits.isNullOrEmpty()) emptyMap()
        else usedOn(child, today)
        return Policy(
            bundle = bundle,
            childId = child,
            now = now,
            entries = if (child == null) emptyList() else entriesFor(child).filter { it.occurredAt >= cutoff },
            essential = essentialPackages(),
            paused = System.currentTimeMillis() < store.pausedUntil,
            usedToday = used,
        )
    }

    /** Applies [policy]; returns whether [foreground] was blocked. */
    fun apply(policy: Policy?, foreground: String?): Boolean {
        val manual = store.manualSuspended - essentialPackages()
        val blocked = foreground != null && (foreground in manual || policy?.verdict(foreground) is Verdict.Block)
        if (isDeviceOwner) {
            val launchable = launchablePackages()
            val want = (policy?.suspendSet(launchable) ?: emptySet()) + manual
            val now = android.os.SystemClock.elapsedRealtime()
            val prev = lastSuspended
            // After a restart, and every 10 minutes, set every app's state outright instead of
            // only the changes, so nothing stays unblocked (or blocked) by mistake.
            val full = prev == null || now - lastFullSync > 10 * 60_000L
            val plan = io.github.cerothen.themis.domain.SuspendPlan.of(prev, want, launchable, full)
            val add = plan.suspend
            val remove = plan.unsuspend
            if (full) lastFullSync = now
            if (add.isNotEmpty()) dpm.setPackagesSuspended(admin, add.toTypedArray(), true)
                .takeIf { it.isNotEmpty() }?.let { android.util.Log.w("Enforcer", "could not suspend: ${it.joinToString()}") }
            if (remove.isNotEmpty()) dpm.setPackagesSuspended(admin, remove.toTypedArray(), false)
            lastSuspended = want
            val lockBar = policy?.lockStatusBar == true
            if (lockBar != lastStatusBarLocked) {
                dpm.setStatusBarDisabled(admin, lockBar)
                lastStatusBarLocked = lockBar
            }
        } else if (blocked && foreground != null) {
            val reason = (policy?.verdict(foreground) as? Verdict.Block)?.reason
            BlockerAccessibilityService.block(reason, appLabel(foreground))
        }
        return blocked
    }

    /** Lifts every restriction this agent placed, before Device Owner is released. */
    fun liftAll() {
        if (!isDeviceOwner) return
        dpm.setPackagesSuspended(admin, launchablePackages().toTypedArray(), false)
        dpm.setStatusBarDisabled(admin, false)
        lastSuspended = emptySet()
        lastStatusBarLocked = false
    }

    fun lockNow() { if (isAdminActive || isDeviceOwner) dpm.lockNow() }

    /** Removes Device Owner and device admin. Only reachable from admin mode. */
    @Suppress("DEPRECATION")
    fun releaseDeviceOwner() {
        liftAll()
        if (isDeviceOwner) dpm.clearDeviceOwnerApp(ctx.packageName)
        if (isAdminActive) dpm.removeActiveAdmin(admin)
    }

    /** The app in front: from the accessibility service when on, otherwise from usage events. */
    fun foregroundPackage(): String? {
        BlockerAccessibilityService.currentPackage?.let { return it }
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

    /** Appends `used` seconds to the ledger and prunes entries older than 30 days. */
    /** Queues an earning attempt for upload, numbered like ledger entries. */
    @Synchronized
    fun recordAttempt(make: (seq: Long, childId: String) -> io.github.cerothen.themis.domain.questions.Attempt) {
        val child = childId() ?: return
        val seq = store.nextSeq
        store.nextSeq = seq + 1
        store.attempts = (store.attempts + make(seq, child)).takeLast(2000)
    }

    /** Queues a browser visit for upload, numbered like ledger entries. */
    @Synchronized
    fun recordWebVisit(url: String, browser: String) {
        val child = childId() ?: return
        val seq = store.nextSeq
        store.nextSeq = seq + 1
        val v = io.github.cerothen.themis.domain.WebVisit(child, seq, url, browser, java.time.Instant.now().toString())
        store.web = (store.web + v).takeLast(3000)
    }

    @Synchronized
    fun dropWebVisits(seqs: Set<Long>) { store.web = store.web.filter { it.deviceSeq !in seqs } }

    @Synchronized
    fun dropAttempts(seqs: Set<Long>) { store.attempts = store.attempts.filter { it.deviceSeq !in seqs } }

    @Synchronized
    fun record(used: Map<String, Long>, kind: LedgerKind = LedgerKind.USED, forChild: String? = null) {
        if (used.isEmpty()) return
        val child = forChild ?: childId() ?: return
        val device = store.deviceId ?: return
        var seq = store.nextSeq
        val now = Instant.now()
        val cutoff = now.minus(30, ChronoUnit.DAYS).toString()
        val added = used.map { (ref, s) -> LedgerEntry(kind, s, ref, child, device, seq++, now.toString()) }
        store.ledger = store.ledger.filter { it.occurredAt >= cutoff } + added
        store.nextSeq = seq
    }

    /**
     * [child]'s time: this device's ledger plus the window totals from the child's other devices.
     * Limits belong to the child, not the device.
     */
    fun entriesFor(child: String): List<LedgerEntry> =
        store.ledger.filter { it.childId == child } + (store.shared?.child(child)?.entries() ?: emptyList())

    /** [child]'s foreground seconds per package on [day], on this device and their others. */
    fun usedOn(child: String, day: String): Map<String, Long> {
        val mine = store.usage.filter { it.day == day && it.childId == child }.associate { it.packageName to it.seconds }
        val others = store.shared?.child(child)?.usageOn(day) ?: emptyMap()
        return (mine.keys + others.keys).associateWith { (mine[it] ?: 0L) + (others[it] ?: 0L) }
    }

    /** [child]'s banked time, shared by all their devices. */
    fun bankBalance(child: String): Long {
        val sh = store.shared
        return TimeAccount.sharedBank(child, store.ledger, sh?.child(child)?.bankSeconds ?: 0, sh?.ledgerSeq ?: 0)
    }

    /**
     * Notes a limit the child went past because devices that were offline could not see each
     * other's time. Balances stay at 0; the server logs a warning once per window.
     */
    @Synchronized
    fun noteOveruse(policy: Policy?) {
        val child = policy?.child ?: return
        val shared = store.shared?.child(child.id) ?: return
        val found = mutableListOf<io.github.cerothen.themis.domain.Overuse>()
        policy.occurrence?.let { occ ->
            if (shared.ledger.any { it.ref == occ.ref }) {
                val over = TimeAccount.overBy(occ, entriesFor(child.id))
                if (over >= 60) found += io.github.cerothen.themis.domain.Overuse(child.id, occ.ref, over)
            }
        }
        val day = policy.now.toLocalDate().toString()
        val others = shared.usageOn(day)
        for (l in child.appLimits) {
            val pkgs = l.packageName?.let { setOf(it) } ?: l.groupId?.let { policy.bundle.group(it)?.packages } ?: continue
            if (pkgs.none { (others[it] ?: 0) > 0 }) continue
            val over = pkgs.sumOf { policy.usedToday[it] ?: 0L } - l.minutes * 60L
            if (over >= 60) found += io.github.cerothen.themis.domain.Overuse(child.id, (l.packageName?.let { "app:$it" } ?: "group:${l.groupId}") + "/$day", over)
        }
        if (found.isEmpty()) return
        val known = store.overuse.associateBy { it.childId + "|" + it.ref }.toMutableMap()
        var changed = false
        for (o in found) {
            val k = o.childId + "|" + o.ref
            if ((known[k]?.seconds ?: 0) < o.seconds) { known[k] = o.copy(sent = false); changed = true }
        }
        if (changed) store.overuse = known.values.toList().takeLast(50)
    }

    /** Marks overuse reports as sent at the amounts sent. */
    @Synchronized
    fun overuseSent(sent: List<io.github.cerothen.themis.domain.Overuse>) {
        store.overuse = store.overuse.map { o -> if (sent.any { it.childId == o.childId && it.ref == o.ref && it.seconds == o.seconds }) o.copy(sent = true) else o }
    }

    /** One ledger entry; [ref] null for bank-only changes made by a guardian. */
    @Synchronized
    fun recordOne(kind: LedgerKind, seconds: Long, ref: String?, child: String) {
        val device = store.deviceId ?: return
        val seq = store.nextSeq
        store.ledger = store.ledger + LedgerEntry(kind, seconds, ref, child, device, seq, Instant.now().toString())
        store.nextSeq = seq + 1
    }

    /**
     * Banks the child's window when it ends (unused earned time) and spends the bank when a
     * window that allows the bank runs out. Returns whether the ledger changed.
     */
    @Synchronized
    fun bankStep(policy: Policy?): Boolean {
        val child = policy?.child ?: return false
        val mine = entriesFor(child.id)
        val cur = policy.occurrence
        var changed = false
        val last = store.lastOccurrence?.split('|', limit = 2)
        if (last != null && last.size == 2 && last[0] == child.id && last[1] != cur?.ref) {
            val today = policy.now.toLocalDate()
            val ended = io.github.cerothen.themis.domain.ScheduleEvaluator.occurrences(child, today.minusDays(2), today).firstOrNull { it.ref == last[1] }
            if (ended != null && !TimeAccount.bankedAlready(ended, child.id, mine)) {
                val earned = TimeAccount.toBankAtEnd(ended, child.earning, mine)
                val s = earned + TimeAccount.unusedDraw(ended, mine, earned)
                if (s > 0) { recordOne(LedgerKind.BANKED, s, ended.ref, child.id); changed = true }
            }
        }
        store.lastOccurrence = cur?.let { "${child.id}|${it.ref}" }
        val spend = TimeAccount.bankToSpend(cur, child.id, entriesFor(child.id), bankAllowance(child.id, cur?.ref), bankBalance(child.id))
        if (spend > 0) { recordOne(LedgerKind.BANK_SPENT, spend, cur!!.ref, child.id); changed = true }
        return changed
    }

    /** Seconds of banked time the child chose to use in window [ref]. */
    fun bankAllowance(child: String, ref: String?): Long {
        val p = store.bankChoice?.split('|') ?: return 0
        return if (ref != null && p.size == 3 && p[0] == child && p[1] == ref) p[2].toLongOrNull() ?: 0 else 0
    }

    /** The child chooses to use [seconds] more banked time in window [ref]. */
    @Synchronized
    fun chooseBank(child: String, ref: String, seconds: Long) {
        store.bankChoice = "$child|$ref|${bankAllowance(child, ref) + seconds}"
        store.bankAsked = "$child|$ref"
    }
}
