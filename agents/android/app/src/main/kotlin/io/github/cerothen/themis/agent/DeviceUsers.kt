package io.github.cerothen.themis.agent

import android.app.admin.DevicePolicyManager
import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.PersistableBundle
import android.os.Process
import android.os.UserHandle
import android.os.UserManager
import android.provider.Settings
import androidx.core.content.edit
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

/**
 * User accounts of the device. An app only reaches the account it runs in, so as Device Owner in
 * the main one it makes the others with a copy of itself as their owner. Each copy enrols with a
 * ticket from the main one, below the same device, and then works like an agent of its own.
 * Accounts made by other means can only be listed. See docs/spec/device-onboarding.md.
 */
object DeviceUsers {
    private const val TAG = "DeviceUsers"
    private const val SETUP = "setup"
    private const val JOIN_JOB = 1

    /** What an account needs to become part of the device. */
    @Serializable
    private data class Setup(
        val server: String, val token: String, val ca: String, val tls: String, val anyCertificate: Boolean,
        val device: String, val name: String, val apps: List<String>,
    )

    val supported: Boolean get() = UserManager.supportsMultipleUsers()

    /** The number Android's own commands name this account by; there is no public way to read it. */
    val myId: Int get() = Process.myUserHandle().hashCode()

    private fun users(ctx: Context) = ctx.getSystemService(UserManager::class.java)
    private fun dpm(ctx: Context) = ctx.getSystemService(DevicePolicyManager::class.java)
    private fun admin(ctx: Context) = ComponentName(ctx, AdminReceiver::class.java)

    /** Android's number for the account, which is never used again for another one. */
    private fun key(ctx: Context, user: UserHandle = Process.myUserHandle()) = users(ctx).getSerialNumberForUser(user).toString()

    /** Whether this account is the one on the screen. */
    fun inFront(ctx: Context): Boolean =
        if (Build.VERSION.SDK_INT >= 31) users(ctx).isUserForeground else !AgentApp.from(ctx).store.behind

    /** Every account the app can see, or null from an account that is not the device's main one. */
    fun report(ctx: Context): List<ReportedUser>? {
        val app = AgentApp.from(ctx)
        if (app.store.accountOf != null) return null
        val made = app.store.accounts.filterKeys { users(ctx).getUserForSerialNumber(it.toLong()) != null }
        if (made != app.store.accounts) app.store.accounts = made
        val seen = if (app.enforcer.isDeviceOwner && Build.VERSION.SDK_INT >= 28) dpm(ctx).getSecondaryUsers(admin(ctx)).map { key(ctx, it) } else emptyList()
        return listOf(ReportedUser(key(ctx), "", "main", app.enforcer.canBlock)) +
            made.map { (key, name) -> ReportedUser(key, name, "user", true) } +
            (seen - made.keys).map { ReportedUser(it, "", "user", false) }
    }

    /** Makes an account called [name] that this app controls. Returns a note for the parent. */
    suspend fun create(ctx: Context, name: String): String = withContext(Dispatchers.IO) {
        val app = AgentApp.from(ctx)
        val s = app.store
        check(app.enforcer.isDeviceOwner) { "Adding users needs Device Owner in the device's main user" }
        check(supported) { "This device only has one user" }
        val setup = Setup(
            s.serverUrl!!, app.client.accountTicket(), s.caFingerprint.orEmpty(), s.tlsFingerprint.orEmpty(), s.anyCertificate,
            s.deviceId!!, name, app.enforcer.launchablePackages().toList(),
        )
        val extras = PersistableBundle().apply { putString(SETUP, Json.encodeToString(Setup.serializer(), setup)) }
        // Accounts of one device can only work together when both ends name the same affiliation.
        dpm(ctx).setAffiliationIds(admin(ctx), setOf(setup.device))
        var flags = DevicePolicyManager.SKIP_SETUP_WIZARD
        if (Build.VERSION.SDK_INT >= 28) flags = flags or DevicePolicyManager.LEAVE_ALL_SYSTEM_APPS_ENABLED
        val user = app.enforcer.device.addingUser { dpm(ctx).createAndManageUser(admin(ctx), name, admin(ctx), extras, flags) }
            ?: throw IllegalStateException("Android refused to add a user")
        s.accounts += key(ctx, user) to name
        DebugLog.i(TAG, "made account ${key(ctx, user)}")
        val started = Build.VERSION.SDK_INT >= 28 && dpm(ctx).startUserInBackground(admin(ctx), user) == UserManager.USER_OPERATION_SUCCESS
        val ready = grant(ctx, user)
        "Added $name." + (if (started) "" else " It is set up when somebody opens it for the first time.") +
            if (ready) "" else " Usage access has to be allowed once in the new user: its home page asks for it."
    }

    /** Brings the account with [key] to the screen, or the main one without a key. */
    suspend fun switchTo(ctx: Context, key: String): String = withContext(Dispatchers.IO) {
        check(AgentApp.from(ctx).enforcer.isDeviceOwner) { "Switching users needs Device Owner in the device's main user" }
        val user = if (key.isEmpty()) Process.myUserHandle() else key.toLongOrNull()?.let(users(ctx)::getUserForSerialNumber) ?: throw IllegalArgumentException("There is no such user")
        val main = user == Process.myUserHandle()
        check(dpm(ctx).switchUser(admin(ctx), user.takeUnless { main })) { "Android refused to switch users" }
        // Android answers before it is done.
        repeat(60) { if (inFront(ctx) == main) return@withContext "Switched"; delay(500) }
        throw IllegalStateException("The device did not switch within 30 seconds")
    }

    /** Removes an account and everything in it. */
    suspend fun remove(ctx: Context, key: String): String {
        val app = AgentApp.from(ctx)
        check(app.enforcer.isDeviceOwner) { "Removing users needs Device Owner in the device's main user" }
        val user = key.toLongOrNull()?.let(users(ctx)::getUserForSerialNumber) ?: throw IllegalArgumentException("There is no such user")
        check(user != Process.myUserHandle()) { "The main user can't be removed" }
        // Android keeps the user that is on the screen.
        if (!inFront(ctx)) switchTo(ctx, "")
        check(dpm(ctx).removeUser(admin(ctx), user)) { "Android refused to remove the user" }
        app.store.accounts -= key
        return "Removed the user"
    }

    /** The accounts that can be opened from this one: the others from the main one, and the main one from the others. */
    fun others(ctx: Context): List<Pair<String, () -> Unit>> {
        val app = AgentApp.from(ctx)
        val dpm = dpm(ctx)
        return when {
            app.store.accountOf != null && Build.VERSION.SDK_INT >= 28 && app.enforcer.ownsUser ->
                listOf(ctx.getString(R.string.main_account) to { dpm.logoutUser(admin(ctx)); Unit })
            app.enforcer.isDeviceOwner -> app.store.accounts.mapNotNull { (key, name) ->
                users(ctx).getUserForSerialNumber(key.toLong())?.let { user -> name to { dpm.switchUser(admin(ctx), user); Unit } }
            }
            else -> emptyList()
        }
    }

    // --- In the new account -----------------------------------------------------------------

    /** Storage that can be read before the account is unlocked. */
    private fun early(ctx: Context) = ctx.createDeviceProtectedStorageContext().getSharedPreferences(SETUP, Context.MODE_PRIVATE)

    /** The new account starts for the first time, maybe still locked: keeps the extras of [create], which come in [intent] itself. */
    fun keep(ctx: Context, intent: Intent) {
        intent.getStringExtra(SETUP)?.let { early(ctx).edit(commit = true) { putString(SETUP, it) } }
    }

    /** Moves what [keep] got to the app's own storage. */
    private fun take(ctx: Context) {
        val text = early(ctx).getString(SETUP, null) ?: return
        val s = AgentApp.from(ctx).store
        if (!s.enrolled) {
            DebugLog.i(TAG, "this is a new account of a device")
            s.pendingAccount = text
            s.behind = true
        }
        early(ctx).edit(commit = true) { clear() }
    }

    /**
     * Enrols an account whose device handed it a ticket. As a job, because Android pauses an app
     * without a service in the background seconds after it was started.
     */
    fun resume(ctx: Context) {
        take(ctx)
        if (AgentApp.from(ctx).store.pendingAccount == null) return
        val jobs = ctx.getSystemService(JobScheduler::class.java)
        if (jobs.getPendingJob(JOIN_JOB) != null) return // starting the job also brings the app here
        val job = JobInfo.Builder(JOIN_JOB, ComponentName(ctx, JoinJob::class.java))
            .setOverrideDeadline(0).setBackoffCriteria(10_000, JobInfo.BACKOFF_POLICY_EXPONENTIAL).setPersisted(true).build()
        if (jobs.schedule(job) != JobScheduler.RESULT_SUCCESS) DebugLog.w(TAG, "Android refused the job that enrols this account")
    }

    /** One try to enrol. Returns false when a later one can work, such as when the server can't be reached. */
    internal suspend fun join(app: AgentApp): Boolean {
        val text = app.store.pendingAccount
        if (text == null || app.store.enrolled) return true
        return try {
            enrol(app, text)
            true
        } catch (e: HttpException) {
            DebugLog.w(TAG, "the server refused this account", e)
            if (e.code !in 400..499 || e.code == 429) return false // a proxy without its server, or too many tries
            // The ticket is used or too old: the device's main account has to make this one again.
            app.store.pendingAccount = null
            true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            DebugLog.w(TAG, "could not enrol this account yet", e)
            false
        }
    }

    private suspend fun enrol(app: AgentApp, text: String) {
        val setup = Json.decodeFromString(Setup.serializer(), text)
        val s = app.store
        s.caFingerprint = setup.ca.ifEmpty { null }
        s.tlsFingerprint = setup.tls.ifEmpty { null }
        s.anyCertificate = setup.anyCertificate
        s.serverUrl = setup.server
        app.client.reconfigure()
        if (app.enforcer.ownsUser) prepare(app, setup)
        s.accountOf = setup.device
        app.client.enroll(setup.token, setup.name, key(app))
        s.pendingAccount = null
        DebugLog.i(TAG, "this account is enrolled")
        AgentService.start(app)
    }

    /** Joins the device's other accounts and gets the apps its main one has. */
    private fun prepare(app: Context, setup: Setup) {
        val dpm = dpm(app)
        val admin = admin(app)
        dpm.setAffiliationIds(admin, setOf(setup.device))
        dpm.setProfileName(admin, setup.name)
        for (pkg in setup.apps) runCatching {
            if (Build.VERSION.SDK_INT >= 28) dpm.installExistingPackage(admin, pkg) else dpm.enableSystemApp(admin, pkg)
        }
    }

    /**
     * Allows usage access, accessibility and the rest in [user] over the device's own wireless
     * debugging, when this app may turn it on. Returns whether it worked.
     */
    fun grant(ctx: Context, user: UserHandle): Boolean {
        if (!Offboarding.canRemoveSilently(ctx)) return false
        val id = user.hashCode() // the user's id; there is no public way to read it
        return try {
            Settings.Global.putInt(ctx.contentResolver, "adb_wifi_enabled", 1)
            LocalAdb(ctx).use { adb ->
                if (!adb.connectHere(ctx, 20_000)) return false
                for (c in SelfPromotion.commands(ctx, id)) DebugLog.i(TAG, "$c: ${adb.shell(c).ifEmpty { "ok" }}")
                true
            }
        } catch (e: Exception) {
            DebugLog.w(TAG, "could not allow usage access in the new account", e)
            false
        } finally {
            runCatching { Settings.Global.putInt(ctx.contentResolver, "adb_wifi_enabled", 0) }
        }
    }
}

/** Runs [DeviceUsers.join] until it is settled; Android tries again later when it was not. */
class JoinJob : JobService() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    override fun onStartJob(params: JobParameters): Boolean {
        scope.launch { jobFinished(params, !DeviceUsers.join(AgentApp.from(this@JoinJob))) }
        return true
    }

    override fun onStopJob(params: JobParameters): Boolean {
        scope.cancel()
        return true
    }
}
