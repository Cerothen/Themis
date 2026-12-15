package io.github.cerothen.themis.agent

import android.app.admin.DeviceAdminReceiver
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import androidx.core.app.RemoteInput

class AdminReceiver : DeviceAdminReceiver() {
    override fun onEnabled(context: Context, intent: Intent) = AgentService.poke(context)
}

/** Restarts the agent after boot and after the app updates itself. */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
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
