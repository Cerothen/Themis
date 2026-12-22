package io.github.cerothen.themis.agent

import android.app.admin.DeviceAdminReceiver
import android.app.admin.DevicePolicyManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.os.PersistableBundle
import android.os.UserHandle
import androidx.core.app.RemoteInput

class AdminReceiver : DeviceAdminReceiver() {
    override fun onEnabled(context: Context, intent: Intent) {
        DebugLog.i("Admin", "device admin on")
        // In a user account the app made: what it needs to enrol comes along.
        @Suppress("DEPRECATION")
        intent.getParcelableExtra<PersistableBundle>(DevicePolicyManager.EXTRA_PROVISIONING_ADMIN_EXTRAS_BUNDLE)?.let { DeviceUsers.received(context, it) }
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
        if (intent.action != Intent.ACTION_MY_PACKAGE_REPLACED) AgentApp.from(context).store.behind = false
        val ok = intent.action in setOf(Intent.ACTION_BOOT_COMPLETED, Intent.ACTION_LOCKED_BOOT_COMPLETED, Intent.ACTION_MY_PACKAGE_REPLACED)
        DebugLog.i("Boot", "${intent.action}; enrolled: ${AgentApp.from(context).store.enrolled}")
        if (ok && AgentApp.from(context).store.enrolled) AgentService.start(context)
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
