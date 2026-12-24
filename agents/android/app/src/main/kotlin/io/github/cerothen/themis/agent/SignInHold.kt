package io.github.cerothen.themis.agent

import android.app.Activity
import android.app.ActivityManager
import android.app.Application
import android.app.KeyguardManager
import android.app.admin.DevicePolicyManager
import android.content.Context
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.telecom.TelecomManager
import io.github.cerothen.themis.domain.HomeOwner

/**
 * "Must sign in": nothing but the sign-in page and the phone until a child signs in, or a parent
 * opens the device with its PIN or pauses the rules. With full control Android's lock task mode
 * takes away Home, Recents, notifications and quick settings; below that the page comes back
 * whenever something else is in front.
 *
 * The home screen that is locked down by a policy uses the same mode with more in it, so both are
 * here: Android has only one list of apps for it.
 */
object SignInHold : Application.ActivityLifecycleCallbacks {
    private const val TAG = "SignInHold"
    private const val ADMIN_MS = 10 * 60_000L
    private val main = Handler(Looper.getMainLooper())
    private var front: Activity? = null
    private var adminUntil = 0L
    private var shownWhileOff = false

    /** The device is held now. */
    @Volatile var held = false
        private set

    /** Only the apps of the home screen open. */
    @Volatile private var lockedDown = false

    fun wanted(app: AgentApp): Boolean = app.store.enrolled && app.store.rules?.mustSignIn == true && app.enforcer.childId() == null &&
        !app.enforcer.pausedNow() && Lockout.state(app.store) == Lockout.State.NORMAL && SystemClock.elapsedRealtime() >= adminUntil

    /** A parent entered the device PIN: the device is open for as long as Admin info is, or until the screen goes off. */
    fun openForAdmin(ctx: Context) { adminUntil = SystemClock.elapsedRealtime() + ADMIN_MS; leave(ctx) }

    fun screenOff() { adminUntil = 0; shownWhileOff = false }

    /** Puts the hold in force or lifts it; [foreground] is the app in front. */
    fun step(app: AgentApp, foreground: String?, screenOn: Boolean) {
        val want = wanted(app) && DeviceUsers.inFront(app)
        if (want != held) DebugLog.i(TAG, if (want) "held until somebody signs in" else "open")
        held = want
        lockedDown = !want && lockedDown(app)
        if (lockedDown) { allow(app, app.enforcer.openApps() + phoneApps(app) + app.packageName, HOME_FEATURES); main.post { front?.let(::enter) } }
        if (!want) { if (!lockedDown) leave(app); return }
        if (app.enforcer.ownsUser) allow(app, phoneApps(app) + app.packageName, FEATURES)
        main.post { front?.let(::enter) }
        // With the screen off it is put in front once, so that it is there when the device is unlocked.
        val show = if (screenOn) front == null && foreground !in phoneApps(app) && !app.getSystemService(KeyguardManager::class.java).isKeyguardLocked
        else !shownWhileOff.also { shownWhileOff = true }
        if (show) ChildPickerActivity.show(app)
    }

    /** Lifts the hold at once: Android doesn't let the page that did it close before that. */
    fun leave(ctx: Context) {
        held = false
        // A home screen that is locked down comes back with its own list at the next look at the rules.
        lockedDown = false
        val lift = Runnable {
            front?.let { if (locked(it)) runCatching { it.stopLockTask() }.onFailure { e -> DebugLog.w(TAG, "still held", e) } }
            // Last, because taking an app off the list closes its pages.
            if (AgentApp.from(ctx).enforcer.ownsUser) allow(ctx, emptySet(), 0)
        }
        if (Looper.myLooper() == Looper.getMainLooper()) lift.run() else main.post(lift)
    }

    /** Whether the policy's home screen is locked down and in force. */
    private fun lockedDown(app: AgentApp): Boolean = app.enforcer.ownsUser && app.store.enrolled && Lockout.state(app.store) == Lockout.State.NORMAL &&
        SystemClock.elapsedRealtime() >= adminUntil && DeviceUsers.inFront(app) && (app.home.owner(app.enforcer.policy()) as? HomeOwner.Own)?.lockedDown == true

    private fun allow(ctx: Context, apps: Set<String>, features: Int) {
        val dpm = ctx.getSystemService(DevicePolicyManager::class.java)
        val admin = AgentApp.from(ctx).enforcer.admin
        runCatching {
            if (Build.VERSION.SDK_INT >= 28 && apps.isNotEmpty() && dpm.getLockTaskFeatures(admin) != features) dpm.setLockTaskFeatures(admin, features)
            if (dpm.getLockTaskPackages(admin).toSet() == apps) return
            dpm.setLockTaskPackages(admin, apps.toTypedArray())
        }.onFailure { DebugLog.w(TAG, "lock task mode not available", it) }
    }

    /** Whatever takes part in a phone call: calls, above all emergency calls, always work. */
    private fun phoneApps(ctx: Context): Set<String> = PHONE + listOfNotNull(ctx.getSystemService(TelecomManager::class.java)?.defaultDialerPackage)

    private fun enter(a: Activity) {
        if (!held && !lockedDown || locked(a) || !a.getSystemService(DevicePolicyManager::class.java).isLockTaskPermitted(a.packageName)) return
        runCatching { a.startLockTask() }.onFailure { DebugLog.w(TAG, "not held", it) }
    }

    private fun locked(a: Activity) = a.getSystemService(ActivityManager::class.java).lockTaskModeState == ActivityManager.LOCK_TASK_MODE_LOCKED

    override fun onActivityResumed(activity: Activity) { front = activity; enter(activity) }
    override fun onActivityPaused(activity: Activity) { if (front === activity) front = null }
    override fun onActivityCreated(activity: Activity, savedInstanceState: Bundle?) = Unit
    override fun onActivityStarted(activity: Activity) = Unit
    override fun onActivityStopped(activity: Activity) = Unit
    override fun onActivitySaveInstanceState(activity: Activity, outState: Bundle) = Unit
    override fun onActivityDestroyed(activity: Activity) = Unit

    /** The lock screen and the power menu (with its emergency call) stay as they are. */
    private const val FEATURES = DevicePolicyManager.LOCK_TASK_FEATURE_KEYGUARD or DevicePolicyManager.LOCK_TASK_FEATURE_GLOBAL_ACTIONS
    /** Home, recent apps and notifications too; only quick settings are gone. */
    private const val HOME_FEATURES = FEATURES or DevicePolicyManager.LOCK_TASK_FEATURE_HOME or DevicePolicyManager.LOCK_TASK_FEATURE_OVERVIEW or
        DevicePolicyManager.LOCK_TASK_FEATURE_NOTIFICATIONS or DevicePolicyManager.LOCK_TASK_FEATURE_SYSTEM_INFO

    private val PHONE = setOf(
        "com.android.phone", "com.android.server.telecom", "com.android.emergency", "com.android.dialer", "com.android.incallui",
        "com.google.android.dialer", "com.samsung.android.dialer", "com.samsung.android.incallui", "com.samsung.android.app.telephonyui",
    )
}
