package io.github.cerothen.themis.agent

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import android.os.Build
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull

/**
 * Pairs the app with this device's own wireless debugging without anyone typing a code. A computer
 * on the cable opened the pairing and sends its name and password (docs/spec/device-onboarding.md, Path B).
 */
object CablePairing {
    private const val TAG = "CablePairing"

    /** Null when the app is paired now, else why not. */
    suspend fun pair(ctx: Context, service: String, code: String): String? {
        val had = LocalAdb.hasKey(ctx)
        val why = try {
            val info = withTimeoutOrNull(20_000) { find(ctx, service) }
            if (info == null) "the device's own pairing wasn't found" else withContext(Dispatchers.IO) {
                LocalAdb(ctx).use { adb ->
                    when {
                        !adb.pair(info.host.hostAddress!!, info.port, code) -> "the pairing was refused"
                        !adb.connectHere(ctx, 15_000) -> "paired, but there was no connection"
                        else -> null
                    }
                }
            }
        } catch (e: Exception) {
            DebugLog.w(TAG, "pairing failed", e)
            e.message ?: e.javaClass.simpleName
        }
        DebugLog.i(TAG, why ?: "paired")
        // A key that nobody trusts would only make every later use wait in vain.
        if (why != null && !had) LocalAdb.forgetKey(ctx)
        return why
    }

    @Suppress("DEPRECATION")
    private suspend fun find(ctx: Context, service: String): NsdServiceInfo {
        val nsd = ctx.getSystemService(NsdManager::class.java)
        val found = CompletableDeferred<NsdServiceInfo>()
        val listener = object : NsdManager.DiscoveryListener {
            override fun onServiceFound(info: NsdServiceInfo) {
                if (info.serviceName != service) return
                nsd.resolveService(info, object : NsdManager.ResolveListener {
                    override fun onResolveFailed(i: NsdServiceInfo, error: Int) = DebugLog.w(TAG, "could not resolve the pairing: $error")
                    override fun onServiceResolved(i: NsdServiceInfo) {
                        if (i.host?.hostAddress in SelfPromotion.localAddresses()) found.complete(i)
                    }
                })
            }
            override fun onServiceLost(info: NsdServiceInfo) {}
            override fun onDiscoveryStarted(type: String) {}
            override fun onDiscoveryStopped(type: String) {}
            override fun onStartDiscoveryFailed(type: String, error: Int) { found.completeExceptionally(IllegalStateException("searching for the pairing failed: $error")) }
            override fun onStopDiscoveryFailed(type: String, error: Int) {}
        }
        nsd.discoverServices(SelfPromotion.PAIRING_SERVICE, NsdManager.PROTOCOL_DNS_SD, listener)
        try { return found.await() } finally { runCatching { nsd.stopServiceDiscovery(listener) } }
    }
}

/** Only adb's shell can send this; the result is 1, or 2 with the reason as data. */
class CablePairingReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val service = intent.getStringExtra("service") ?: return
        val code = intent.getStringExtra("code") ?: return
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) return
        val result = goAsync()
        CoroutineScope(Dispatchers.Default).launch {
            val why = CablePairing.pair(context.applicationContext, service, code)
            result.setResult(if (why == null) 1 else 2, why, null)
            result.finish()
        }
    }
}
