package io.github.cerothen.themis.agent

import android.app.Activity
import android.app.admin.DevicePolicyManager
import android.app.role.RoleManager
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ApplicationInfo
import android.content.pm.PackageManager
import android.os.Build
import android.provider.Settings
import io.github.cerothen.themis.domain.DeviceEvent
import io.github.cerothen.themis.domain.HomeCrashes
import io.github.cerothen.themis.domain.HomeOwner
import io.github.cerothen.themis.domain.Policy
import kotlinx.coroutines.flow.MutableStateFlow
import java.time.Instant

/**
 * Which home screen the device shows: this app's ([LauncherActivity]), another, or whichever the
 * person picks. With full control Android itself is told; below that the accessibility service
 * brings this app's back whenever another one appears.
 *
 * The home screen of this app is a part of the app that stays switched off until it is wanted, so
 * Android doesn't ask everybody which home screen to use.
 */
class HomeControl(private val ctx: Context, private val store: Store) {
    private val pm = ctx.packageManager
    private val dpm = ctx.getSystemService(DevicePolicyManager::class.java)
    private val app get() = AgentApp.from(ctx)
    private val own = ComponentName(ctx, LauncherActivity::class.java)
    /** Apart from the other settings, because it is written at once when the home screen comes and goes. */
    private val marks = ctx.getSharedPreferences("home", Context.MODE_PRIVATE)
    private var last: HomeOwner? = null

    /** Goes up when the home screen has to be drawn anew. */
    val changes = MutableStateFlow(0)
    private var drawn: Any? = null

    /** The home screens of the device other than this app's. Android's settings hold an empty one for the start of the device. */
    private fun others(): List<ComponentName> = pm.queryIntentActivities(HOME, PackageManager.MATCH_DEFAULT_ONLY)
        .filter { it.activityInfo.packageName != ctx.packageName && it.priority >= 0 && it.activityInfo.packageName != "com.android.settings" }
        .map { ComponentName(it.activityInfo.packageName, it.activityInfo.name) }

    fun packages(): Set<String> = others().mapTo(mutableSetOf()) { it.packageName }

    private fun builtIn(pkg: String) = runCatching { pm.getApplicationInfo(pkg, 0).flags and ApplicationInfo.FLAG_SYSTEM != 0 }.getOrDefault(false)

    /** Home screens that came with the device. They are never blocked: many also draw the recent apps. */
    fun builtIn(): Set<String> = packages().filterTo(mutableSetOf(), ::builtIn)

    /** Whether the home screen of this app keeps failing in this version of the app. */
    val failed: Boolean get() = marks.getInt(FAILED, 0) == BuildConfig.VERSION_CODE

    fun owner(policy: Policy?): HomeOwner = HomeOwner.of(policy, released = Lockout.state(store) == Lockout.State.RELEASED, failed = failed)

    /** Home screens somebody installed: blocked while this app's is the only one, or they could be opened like any app. */
    fun blocked(policy: Policy?): Set<String> = if (owner(policy) is HomeOwner.Own) packages() - builtIn() else emptySet()

    /** This app's home screen is offered to the person, or in force. */
    val enabled: Boolean get() = pm.getComponentEnabledSetting(own) == PackageManager.COMPONENT_ENABLED_STATE_ENABLED

    private fun enable(on: Boolean) {
        if (on == enabled) return
        pm.setComponentEnabledSetting(own, if (on) PackageManager.COMPONENT_ENABLED_STATE_ENABLED else PackageManager.COMPONENT_ENABLED_STATE_DISABLED, PackageManager.DONT_KILL_APP)
    }

    private val resolved: ComponentName? get() = pm.resolveActivity(HOME, PackageManager.MATCH_DEFAULT_ONLY)?.activityInfo?.let { ComponentName(it.packageName, it.name) }

    /** This app's home screen is the one Android opens. */
    val isHome: Boolean get() = resolved == own

    /** The other home screen that is due under [o]. */
    private fun other(o: HomeOwner.Other): ComponentName? = others().let { l -> l.firstOrNull { it.packageName == o.app } }

    /** Makes [policy]'s home screen the one in use. Goes before other home screens are blocked, because Android refuses that for the one in use. */
    @Synchronized
    fun apply(policy: Policy?) {
        val now = owner(policy)
        if (now == HomeOwner.Free && failed) marks.edit().remove(FAILED).apply()
        if (now != last) DebugLog.i(TAG, "home screen: $now")
        last = now
        if (app.enforcer.ownsUser) {
            when (now) {
                HomeOwner.Free -> { pin(null); enable(store.homeOffered) }
                is HomeOwner.Own -> { enable(true); pin(own) }
                // The device's own is whichever it had before; this app's must be out of the way for that.
                is HomeOwner.Other -> other(now).let { o -> if (o == null) enable(false); pin(o) }
            }
        } else enable(now is HomeOwner.Own || now is HomeOwner.Other && !failed && Lockout.state(store) != Lockout.State.RELEASED || now == HomeOwner.Free && store.homeOffered)
    }

    /** Goes after apps were blocked and opened; [foreground] is the app in front. */
    @Synchronized
    fun settle(policy: Policy?, foreground: String?) {
        val now = last ?: return
        // Whoever looks at a home screen sees the one that is due; an app in front goes on.
        val wrong = when (now) {
            HomeOwner.Free -> LauncherActivity.front && !enabled
            is HomeOwner.Own -> !LauncherActivity.front && foreground in packages()
            is HomeOwner.Other -> LauncherActivity.front
        }
        if (wrong) show(now)
        redraw(policy)
    }

    private fun show(o: HomeOwner) {
        val to = when {
            o is HomeOwner.Own -> own
            // Without full control Android still opens this app's on Home, which then passes on.
            o is HomeOwner.Other && !app.enforcer.ownsUser -> other(o) ?: others().sortedByDescending { builtIn(it.packageName) }.firstOrNull()
            else -> null
        }
        runCatching { ctx.startActivity(Intent(HOME).setComponent(to).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }.onFailure { DebugLog.w(TAG, "could not open $to", it) }
    }

    /** Without full control: this app's home screen was opened although another one is due. Whether it passed on. */
    fun passOn(): Boolean = owner(app.enforcer.policy()).let { o -> (o is HomeOwner.Other).also { if (it) show(o) } }

    /** Tells Android that Home always opens [to]; null leaves it to the person again. */
    private fun pin(to: ComponentName?) {
        val old = store.homePinned
        val new = to?.flattenToShortString()
        if (old == new && (new == null || resolved == to)) return
        runCatching {
            if (old == new) dpm.clearPackagePersistentPreferredActivities(app.enforcer.admin, to!!.packageName)
            // The new one first, so that there is never a moment without.
            if (to != null) dpm.addPersistentPreferredActivity(app.enforcer.admin, IntentFilter(Intent.ACTION_MAIN).apply { addCategory(Intent.CATEGORY_HOME); addCategory(Intent.CATEGORY_DEFAULT) }, to)
            listOfNotNull(old?.let(ComponentName::unflattenFromString)).filter { it.packageName != to?.packageName }
                .forEach { dpm.clearPackagePersistentPreferredActivities(app.enforcer.admin, it.packageName) }
            store.homePinned = new
            DebugLog.i(TAG, "Home opens ${new ?: "what the person chose"}")
        }.onFailure { DebugLog.w(TAG, "home screen", it) }
    }

    /** Gives the device its own home screen back, before this app lets go of it. */
    @Synchronized
    fun release() {
        val shown = LauncherActivity.front
        if (app.enforcer.ownsUser) pin(null)
        enable(false)
        store.homeOffered = false
        last = null
        if (shown) runCatching { ctx.startActivity(Intent(HOME).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }
    }

    /** The page is drawn again when something on it changed, not on every look at the rules. */
    private fun redraw(p: Policy?) {
        val now = p?.let { listOf(it.childId, it.blockReason, it.paused, it.bundle.revision, it.slot?.ref, it.remainingSeconds?.plus(it.usedOfRemaining), store.shared, store.events.size, store.manualSuspended) } ?: 0
        if (now == drawn) return
        drawn = now
        changes.value++
    }

    fun appsChanged() { HomeApps.clear(); changes.value++ }

    // --- By the person's own choice ----------------------------------------------------------------

    /** Whether to offer this app's home screen: the policy leaves the choice and it isn't in use. */
    val offers: Boolean get() = store.rules != null && !failed && !isHome && owner(app.enforcer.policy()) == HomeOwner.Free

    /** The policy wants this app's home screen, but only a person can tell Android so. */
    fun needsChoice(policy: Policy?): Boolean = !app.enforcer.ownsUser && !isHome && owner(policy) is HomeOwner.Own

    /** The person wants this app's home screen: Android's own question which one to use. */
    fun choose(a: Activity) {
        store.homeOffered = true
        enable(true)
        val roles = if (Build.VERSION.SDK_INT >= 29) a.getSystemService(RoleManager::class.java) else null
        val ask = if (Build.VERSION.SDK_INT >= 29 && roles?.isRoleAvailable(RoleManager.ROLE_HOME) == true && !roles.isRoleHeld(RoleManager.ROLE_HOME)) roles.createRequestRoleIntent(RoleManager.ROLE_HOME)
        else Intent(Settings.ACTION_HOME_SETTINGS)
        a.startActivityForResult(ask, REQUEST)
    }

    /** Back from Android's question. Without a yes the home screen isn't offered any further. */
    fun chosen() {
        if (isHome) return
        store.homeOffered = false
        if (owner(app.enforcer.policy()) == HomeOwner.Free) enable(false)
    }

    // --- When it fails ---------------------------------------------------------------------------------

    /** The home screen is on the screen, or no longer. Whatever ends the app meanwhile, that was a crash. */
    fun shown(on: Boolean) { marks.edit().putBoolean(SHOWN, on).let { if (on) it.commit() else it.apply() } }

    /** At the start of the app: whether the last one ended with the home screen in front, and too often. */
    fun started() {
        if (!marks.getBoolean(SHOWN, false)) return
        val (all, tooMany) = HomeCrashes.add(marks.getString(CRASHES, null)?.split(',')?.mapNotNull { it.toLongOrNull() }.orEmpty(), System.currentTimeMillis())
        marks.edit().putBoolean(SHOWN, false).putString(CRASHES, all.joinToString(",")).commit()
        DebugLog.w(TAG, "the home screen ended unexpectedly, ${all.size} times lately")
        if (!tooMany || failed) return
        marks.edit().putInt(FAILED, BuildConfig.VERSION_CODE).remove(CRASHES).commit()
        DebugLog.e(TAG, "back to the device's own home screen")
        if (store.enrolled) store.addEvent(DeviceEvent(DeviceEvent.HOME_FAILED, at = Instant.now().toString()))
        if (app.enforcer.ownsUser) pin(null)
        store.homeOffered = false
        enable(false)
    }

    companion object {
        private const val TAG = "Home"
        const val REQUEST = 11
        private const val SHOWN = "shown"
        private const val CRASHES = "crashes"
        private const val FAILED = "failed_version"
        private val HOME = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_HOME)
    }
}
