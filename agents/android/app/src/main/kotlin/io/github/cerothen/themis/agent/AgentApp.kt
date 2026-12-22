package io.github.cerothen.themis.agent

import android.app.Application
import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context

class AgentApp : Application() {
    val store by lazy { Store(this) }
    val client by lazy { ServerClient(store, packageManager.getPackageInfo(packageName, 0).versionName ?: "") }
    val enforcer by lazy { Enforcer(this, store) }
    /** DNS filter lookups not yet merged into [Store.dns]. */
    val dnsLog = io.github.cerothen.themis.domain.DnsLog()

    override fun onCreate() {
        super.onCreate()
        DebugLog.init(this)
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannels(
            listOf(
                // The managed-device notice must stay visible; low importance keeps it quiet.
                NotificationChannel(CH_STATUS, getString(R.string.ch_status), NotificationManager.IMPORTANCE_LOW),
                NotificationChannel(CH_ALERTS, getString(R.string.ch_alerts), NotificationManager.IMPORTANCE_HIGH),
                NotificationChannel(CH_SETUP, getString(R.string.ch_setup), NotificationManager.IMPORTANCE_HIGH),
            ),
        )
        WakePush.initFirebase(this)
        if (store.enrolled) AgentService.start(this) else DeviceUsers.resume(this)
    }

    companion object {
        const val CH_STATUS = "status"
        const val CH_ALERTS = "alerts"
        const val CH_SETUP = "setup"
        fun from(ctx: Context) = ctx.applicationContext as AgentApp
    }
}
