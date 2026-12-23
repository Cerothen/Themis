package io.github.cerothen.themis.agent

import android.app.Service
import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.os.Bundle
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.Message
import android.os.Messenger
import android.os.Process
import android.os.UserManager
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.json.JsonObject

/**
 * What belongs to the whole device can only be done by the copy of this app in the main user. A
 * parent in another user asks it from there: Android lets the device owner and the owners of the
 * users it made bind to each other's services, and nobody else.
 */
object MainUser {
    private const val TAG = "MainUser"
    private const val WAIT_MS = 120_000L
    internal const val OFFBOARD = "offboard"
    internal const val WIPE = "wipe"
    internal const val GRANT = "grant"
    internal const val UPDATE = "update_app"

    /** Has the main user's copy do [what]. Returns its note; throws when it could not. */
    suspend fun ask(ctx: Context, what: String): String = withContext(Dispatchers.Main) {
        val app = ctx.applicationContext
        val dpm = app.getSystemService(DevicePolicyManager::class.java)
        val admin = ComponentName(app, AdminReceiver::class.java)
        val failed = ctx.getString(R.string.main_unreachable)
        val main = runCatching { dpm.getBindDeviceAdminTargetUsers(admin) }.getOrDefault(emptyList()).firstOrNull() ?: throw IllegalStateException(failed)
        val answer = CompletableDeferred<Bundle>()
        val inbox = Messenger(Handler(Looper.getMainLooper()) { answer.complete(it.data); true })
        val link = object : ServiceConnection {
            override fun onServiceConnected(name: ComponentName, service: IBinder) {
                val m = Message.obtain().apply {
                    data = Bundle().apply { putString("what", what); putLong("user", ctx.getSystemService(UserManager::class.java).getSerialNumberForUser(Process.myUserHandle())) }
                    replyTo = inbox
                }
                runCatching { Messenger(service).send(m) }.onFailure { answer.completeExceptionally(IllegalStateException(failed)) }
            }
            // An update of the app ends both copies, erasing the device everything.
            override fun onServiceDisconnected(name: ComponentName) { answer.completeExceptionally(IllegalStateException(failed)) }
        }
        try {
            if (!dpm.bindDeviceAdminServiceAsUser(admin, Intent(app, MainUserService::class.java), link, Context.BIND_AUTO_CREATE, main)) throw IllegalStateException(failed)
            val a = withTimeoutOrNull(WAIT_MS) { answer.await() } ?: throw IllegalStateException(failed)
            a.getString("error")?.let { throw IllegalStateException(it) }
            a.getString("note").orEmpty()
        } finally {
            runCatching { app.unbindService(link) }
        }
    }
}

/** The main user's end of [MainUser]. Not exported, so only this app can reach it. */
class MainUserService : Service() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val inbox by lazy { Messenger(Handler(Looper.getMainLooper()) { take(it); true }) }

    override fun onBind(intent: Intent): IBinder = inbox.binder

    override fun onDestroy() { scope.cancel(); super.onDestroy() }

    private fun take(m: Message) {
        val what = m.data.getString("what").orEmpty()
        val user = m.data.getLong("user")
        val back = m.replyTo ?: return
        DebugLog.i("MainUser", "user $user asks for $what")
        scope.launch {
            val answer = Bundle()
            try { answer.putString("note", act(what, user)) } catch (e: Exception) { answer.putString("error", e.message ?: e.javaClass.simpleName) }
            runCatching { back.send(Message.obtain().apply { data = answer }) }
        }
    }

    private suspend fun act(what: String, user: Long): String? {
        check(AgentApp.from(this).enforcer.isDeviceOwner) { "The app in the main user does not control the device" }
        return when (what) {
            MainUser.OFFBOARD -> { later { Offboarding.offboard(it) }; null }
            MainUser.WIPE -> { later { Offboarding.wipe(it) }; null }
            MainUser.GRANT -> {
                val who = getSystemService(UserManager::class.java).getUserForSerialNumber(user) ?: throw IllegalArgumentException("There is no such user")
                check(DeviceUsers.grant(this, who)) { getString(R.string.grant_failed) }
                null
            }
            MainUser.UPDATE -> (AgentService.current ?: throw IllegalStateException(getString(R.string.main_unreachable))).forAccount(what, JsonObject(emptyMap()))
            else -> throw IllegalArgumentException("unknown request")
        }
    }

    /** After the answer went out, because this copy of the app is gone afterwards. */
    private fun later(act: (Context) -> Unit) {
        val app = applicationContext
        CoroutineScope(Dispatchers.IO).launch { delay(500); act(app) }
    }
}
