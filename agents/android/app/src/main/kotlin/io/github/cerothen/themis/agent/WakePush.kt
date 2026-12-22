package io.github.cerothen.themis.agent

import android.content.Context
import com.google.firebase.FirebaseApp
import com.google.firebase.FirebaseOptions
import com.google.firebase.messaging.FirebaseMessaging
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import org.unifiedpush.android.connector.FailedReason
import org.unifiedpush.android.connector.PushService
import org.unifiedpush.android.connector.UnifiedPush
import org.unifiedpush.android.connector.data.PushEndpoint
import org.unifiedpush.android.connector.data.PushMessage
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/**
 * Lets the server wake this tablet between check-ins. UnifiedPush is used when a distributor app
 * (e.g. ntfy) is installed; otherwise FCM when the server has a Firebase project set up and Google
 * Play services are present. Wake messages carry nothing but "wake"; the tablet then checks in.
 * Check-ins keep working without either.
 */
object WakePush {
    private const val TAG = "WakePush"
    private const val INSTANCE = "default"
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    /** Starts Firebase from the stored server values, so FCM messages can be received after a cold start. */
    fun initFirebase(ctx: Context) {
        val app = ctx.applicationContext as AgentApp
        val f = app.store.wakeFcm?.let { runCatching { app.client.json.decodeFromString(ServerClient.FcmOffer.serializer(), it) }.getOrNull() } ?: return
        runCatching { ensureFirebase(ctx, f) }.onFailure { DebugLog.w(TAG, "firebase init", it) }
    }

    private fun ensureFirebase(ctx: Context, f: ServerClient.FcmOffer): Boolean {
        val opts = FirebaseOptions.Builder().setProjectId(f.projectId).setApplicationId(f.appId).setApiKey(f.apiKey).setGcmSenderId(f.senderId).build()
        val current = FirebaseApp.getApps(ctx).firstOrNull { it.name == FirebaseApp.DEFAULT_APP_NAME }
        if (current == null) {
            FirebaseApp.initializeApp(ctx, opts)
            return true
        }
        // A different project needs a process restart to take over; the next start uses the stored values.
        return current.options == opts
    }

    private fun playServices(ctx: Context) =
        runCatching { ctx.packageManager.getApplicationInfo("com.google.android.gms", 0).enabled }.getOrDefault(false)

    private fun distributor(ctx: Context): String? =
        UnifiedPush.getAckDistributor(ctx) ?: UnifiedPush.getDistributors(ctx).firstOrNull()?.also { UnifiedPush.saveDistributor(ctx, it) }

    /** The app a push would come through: a UnifiedPush app, else Google Play services. */
    fun source(ctx: Context): String? = distributor(ctx) ?: "com.google.android.gms".takeIf { playServices(ctx) }

    /** Called after each check-in with what the server offers. Registers, switches or removes the wake target. */
    suspend fun sync(ctx: Context, offer: ServerClient.WakeOffer?) {
        val app = ctx.applicationContext as AgentApp
        val store = app.store
        val vapid = offer?.unifiedPushVapid
        val dist = if (vapid != null) distributor(ctx) else null
        val fcm = offer?.fcm?.takeIf { dist == null && playServices(ctx) }
        val want = when {
            dist != null -> "unifiedpush:$dist"
            fcm != null -> "fcm:${fcm.projectId}:${fcm.appId}"
            else -> null
        }
        val kind = want?.substringBefore(':')
        if (want == store.wakeRegistered && kind == offer?.registered) return
        DebugLog.i(TAG, "wake-up by ${kind ?: "nothing: only check-ins"} (was ${store.wakeRegistered?.substringBefore(':') ?: "nothing"}; server offers UnifiedPush: ${vapid != null}, FCM: ${offer?.fcm != null}; Play services: ${playServices(ctx)})")
        if (want == null || !want.startsWith("fcm:")) dropFcm(store)
        if (want == null || !want.startsWith("unifiedpush:")) runCatching { if (store.wakeRegistered?.startsWith("unifiedpush:") == true) UnifiedPush.unregister(ctx, INSTANCE) }
        when {
            want == null -> {
                if (offer?.registered != null) runCatching { app.client.deleteWake() }
                store.wakeRegistered = null
            }
            dist != null -> UnifiedPush.register(ctx, INSTANCE, ctx.getString(R.string.wake_channel), vapid) // the endpoint arrives in UnifiedPushWakeService
            fcm != null -> {
                store.wakeFcm = app.client.json.encodeToString(ServerClient.FcmOffer.serializer(), fcm)
                if (!ensureFirebase(ctx, fcm)) return
                FirebaseMessaging.getInstance().isAutoInitEnabled = true
                val token = suspendCancellableCoroutine { c ->
                    FirebaseMessaging.getInstance().token.addOnCompleteListener { t ->
                        if (t.isSuccessful) c.resume(t.result) else c.resumeWithException(t.exception ?: IllegalStateException("no FCM token"))
                    }
                }
                app.client.putWake(ServerClient.WakeTarget("fcm", token))
                store.wakeRegistered = want
            }
        }
    }

    private fun dropFcm(store: Store) {
        if (store.wakeFcm == null) return
        store.wakeFcm = null
        runCatching {
            FirebaseMessaging.getInstance().isAutoInitEnabled = false
            FirebaseMessaging.getInstance().deleteToken()
        }
    }

    internal fun register(ctx: Context, target: ServerClient.WakeTarget, registered: String) {
        val app = ctx.applicationContext as AgentApp
        scope.launch {
            runCatching { app.client.putWake(target) }
                .onSuccess { app.store.wakeRegistered = registered; AgentService.wakeChanged(); DebugLog.i(TAG, "registered for ${target.kind}") }
                .onFailure { DebugLog.w(TAG, "register wake target", it) }
        }
    }

    internal fun woken(ctx: Context) {
        DebugLog.i(TAG, "woken by the server")
        AgentService.keepAwake(ctx, 60_000)
        runCatching { AgentService.checkinNow(ctx) }.onFailure { DebugLog.w(TAG, "start check-in", it) }
    }

    internal fun lost(ctx: Context) {
        val app = ctx.applicationContext as AgentApp
        DebugLog.w(TAG, "the push app dropped the registration")
        app.store.wakeRegistered = null
        AgentService.wakeChanged()
        scope.launch { runCatching { app.client.deleteWake() } }
    }
}

/** FCM wake-ups. Firebase is set up at runtime from the server's values, never from a bundled config. */
class FcmWakeService : FirebaseMessagingService() {
    override fun onNewToken(token: String) {
        val app = applicationContext as AgentApp
        val reg = app.store.wakeRegistered ?: return
        if (reg.startsWith("fcm:")) WakePush.register(this, ServerClient.WakeTarget("fcm", token), reg)
    }

    override fun onMessageReceived(message: RemoteMessage) {
        if (message.data["wake"] != null) WakePush.woken(this)
    }
}

/** UnifiedPush wake-ups (Web Push encrypted, decrypted by the connector library). */
class UnifiedPushWakeService : PushService() {
    override fun onNewEndpoint(endpoint: PushEndpoint, instance: String) {
        val keys = endpoint.pubKeySet ?: return DebugLog.w("WakePush", "UnifiedPush endpoint without Web Push keys; not used")
        val dist = UnifiedPush.getAckDistributor(this) ?: return
        WakePush.register(this, ServerClient.WakeTarget("unifiedpush", endpoint.url, keys.pubKey, keys.auth), "unifiedpush:$dist")
    }

    override fun onMessage(message: PushMessage, instance: String) {
        if (message.decrypted) WakePush.woken(this)
    }

    override fun onRegistrationFailed(reason: FailedReason, instance: String) {
        DebugLog.w("WakePush", "UnifiedPush registration failed: $reason")
    }

    override fun onUnregistered(instance: String) = WakePush.lost(this)
}
