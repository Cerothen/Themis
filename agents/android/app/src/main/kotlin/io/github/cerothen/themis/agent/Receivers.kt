package io.github.cerothen.themis.agent

import android.app.admin.DeviceAdminReceiver
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.os.UserHandle
import androidx.core.app.RemoteInput

/**
 * Also runs before the account is unlocked: that is when Android hands a new user account its
 * extras, once, and it would wait for the account's next start if the app could not take them.
 */
class AdminReceiver : DeviceAdminReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (AgentApp.from(context).unlocked) return super.onReceive(context, intent)
        if (intent.action == ACTION_DEVICE_ADMIN_ENABLED) DeviceUsers.keep(context, intent)
    }

    override fun onEnabled(context: Context, intent: Intent) {
        DebugLog.i("Admin", "device admin on")
        DeviceUsers.keep(context, intent)
        DeviceUsers.resume(context)
        AgentService.poke(context)
    }

    override fun onUserRemoved(context: Context, intent: Intent, removedUser: UserHandle) {
        DebugLog.i("Admin", "a user account was removed")
        if (AgentApp.from(context).store.enrolled) AgentService.checkinNow(context)
    }

    override fun onDisabled(context: Context, intent: Intent) = DebugLog.w("Admin", "device admin off")
}

/** Restarts the agent after boot and after the app updates itself. */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        // Any app may send something here by name; only what Android itself announces counts.
        if (intent.action !in setOf(Intent.ACTION_BOOT_COMPLETED, Intent.ACTION_LOCKED_BOOT_COMPLETED, Intent.ACTION_MY_PACKAGE_REPLACED)) return
        AgentApp.from(context).begin()
        // A new account starts behind the one that made it; any other start is somebody opening the account.
        if (intent.action != Intent.ACTION_MY_PACKAGE_REPLACED && AgentApp.from(context).store.pendingAccount == null) AgentApp.from(context).store.behind = false
        DebugLog.i("Boot", "${intent.action}; enrolled: ${AgentApp.from(context).store.enrolled}")
        if (AgentApp.from(context).store.enrolled) AgentService.start(context)
    }
}

/** Receives the wireless debugging pairing code typed into the notification's reply field. */
class PairingCodeReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val code = RemoteInput.getResultsFromIntent(intent)?.getCharSequence(KEY_CODE)?.toString()?.trim() ?: return
        SelfPromotion.onPairingCode(context, code)
    }

    companion object { const val KEY_CODE = "code" }
}
