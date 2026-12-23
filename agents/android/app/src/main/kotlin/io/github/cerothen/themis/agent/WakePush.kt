package io.github.cerothen.themis.agent

import android.content.Context
import com.google.firebase.FirebaseApp
import com.google.firebase.FirebaseOptions
import com.google.firebase.messaging.FirebaseMessaging
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import kotlinx.coroutines.CancellationException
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
 * Lets the server wake this tablet between check-ins. FCM is used when the server has a
 * Firebase project set up and Google Play services are present; otherwise, or when FCM gives no
 * token, UnifiedPush when a distributor app (e.g. ntfy) is installed. Wake messages carry nothing but "wake"; the tablet then checks in.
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

    /** The app a push would come through: Google Play services when the server uses Firebase, else a UnifiedPush app. */
    fun source(ctx: Context): String? {
        val google = "com.google.android.gms".takeIf { playServices(ctx) }
        return if (AgentApp.from(ctx).store.wakeFcm != null) google ?: distributor(ctx) else distributor(ctx) ?: google
    }

    /**
     * The UnifiedPush app that wakes this device, or will after the next check-in. It must keep
     * running and stay connected whatever the rules say, or the server can't wake the device.
     * None while FCM does that: a push app is then an app like any other.
     */
    fun keep(ctx: Context): String? {
        val store = AgentApp.from(ctx).store
        return store.wakeRegistered?.takeIf { it.startsWith("unifiedpush:") }?.substringAfter(':')
            ?: if (store.wakeOffered) runCatching { distributor(ctx) }.getOrNull() else null
    }

    /** What the server should know about the UnifiedPush app in use. */
    fun report(ctx: Context): PushApp? {
        val pkg = AgentApp.from(ctx).store.wakeRegistered?.takeIf { it.startsWith("unifiedpush:") }?.substringAfter(':') ?: return null
        val pm = ctx.packageManager
        val name = runCatching { pm.getApplicationLabel(pm.getApplicationInfo(pkg, 0)).toString() }.getOrDefault(pkg)
        return PushApp(name.take(200), limited = !ctx.getSystemService(android.os.PowerManager::class.java).isIgnoringBatteryOptimizations(pkg))
    }

    /** Called after each check-in with what the server offers. Registers, switches or removes the wake target. */
    suspend fun sync(ctx: Context, offer: ServerClient.WakeOffer?) {
        val app = ctx.applicationContext as AgentApp
        val store = app.store
        val vapid = offer?.unifiedPushVapid
        val fcm = offer?.fcm?.takeIf { playServices(ctx) }
        if (fcm != null) {
            val want = "fcm:${fcm.projectId}:${fcm.appId}"
            if (want == store.wakeRegistered && offer.registered == "fcm") { store.wakeOffered = false; store.wakeUnreliable = offer.unreliable; return }
            try {
                registerFcm(ctx, fcm, want)
                store.wakeOffered = false
                return
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                DebugLog.w(TAG, "no wake-up by FCM; a UnifiedPush app is used if there is one, and FCM tried again at the next check-in", e)
                dropFcm(store)
            }
        }
        store.wakeOffered = vapid != null
        val dist = if (vapid != null) distributor(ctx) else null
        val want = dist?.let { "unifiedpush:$it" }
        val failing = offer?.unreliable == true
        if (failing != store.wakeUnreliable) {
            store.wakeUnreliable = failing
            DebugLog.w(TAG, if (failing) "wake-ups don't arrive: checking in as without a push" else "wake-ups arrive again")
        }
        // Registering again has the push app connect anew.
        if (want == store.wakeRegistered && want?.substringBefore(':') == offer?.registered && !(failing && want != null)) return
        DebugLog.i(TAG, "wake-up by ${dist ?: "nothing: only check-ins"} (was ${store.wakeRegistered?.substringBefore(':') ?: "nothing"}; server offers UnifiedPush: ${vapid != null}, FCM: ${offer?.fcm != null}; Play services: ${playServices(ctx)})")
        dropFcm(store)
        if (dist != null) {
            if (store.wakeRegistered?.startsWith("fcm:") == true) store.wakeRegistered = null
            UnifiedPush.register(ctx, INSTANCE, ctx.getString(R.string.wake_channel), vapid) // the endpoint arrives in UnifiedPushWakeService
        } else {
            leaveUnifiedPush(ctx, store)
            if (offer?.registered != null) runCatching { app.client.deleteWake() }
            store.wakeRegistered = null
        }
    }

    /** Registers with FCM; a push app used until now is let go only once that worked. */
    private suspend fun registerFcm(ctx: Context, fcm: ServerClient.FcmOffer, want: String) {
        val app = ctx.applicationContext as AgentApp
        val store = app.store
        DebugLog.i(TAG, "wake-up by FCM (was ${store.wakeRegistered?.substringBefore(':') ?: "nothing"})")
        store.wakeFcm = app.client.json.encodeToString(ServerClient.FcmOffer.serializer(), fcm)
        if (!ensureFirebase(ctx, fcm)) return
        FirebaseMessaging.getInstance().isAutoInitEnabled = true
        val token = suspendCancellableCoroutine { c ->
            FirebaseMessaging.getInstance().token.addOnCompleteListener { t ->
                if (t.isSuccessful) c.resume(t.result) else c.resumeWithException(t.exception ?: IllegalStateException("no FCM token"))
            }
        }
        app.client.putWake(ServerClient.WakeTarget("fcm", token))
        leaveUnifiedPush(ctx, store)
        store.wakeRegistered = want
    }

    private fun leaveUnifiedPush(ctx: Context, store: Store) {
        if (store.wakeRegistered?.startsWith("unifiedpush:") == true) runCatching { UnifiedPush.unregister(ctx, INSTANCE) }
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

    /** FCM took over: late news from a push app doesn't matter any more. */
    internal fun byFcm(app: AgentApp) = app.store.wakeRegistered?.startsWith("fcm:") == true

    internal fun lost(ctx: Context) {
        val app = ctx.applicationContext as AgentApp
        if (byFcm(app)) return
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
        if (WakePush.byFcm(AgentApp.from(this))) return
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
