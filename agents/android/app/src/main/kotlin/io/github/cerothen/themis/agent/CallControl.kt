package io.github.cerothen.themis.agent

import android.Manifest
import android.annotation.SuppressLint
import android.app.role.RoleManager
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.provider.CallLog
import android.provider.ContactsContract
import android.telecom.Call
import android.telecom.CallRedirectionService
import android.telecom.CallScreeningService
import android.telecom.PhoneAccountHandle
import android.telephony.SubscriptionManager
import android.telephony.TelephonyManager
import android.util.Log
import androidx.annotation.RequiresApi
import io.github.cerothen.themis.domain.CallPolicy
import io.github.cerothen.themis.domain.CallRules
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** Call log, the device's own number and call rules (see docs/spec/rules-and-time.md, "Calls"). */
object CallControl {
    private const val TAG = "CallControl"

    val PERMISSIONS = listOf(Manifest.permission.READ_CALL_LOG, Manifest.permission.READ_PHONE_STATE, Manifest.permission.READ_CONTACTS, Manifest.permission.READ_PHONE_NUMBERS)

    fun hasTelephony(ctx: Context) = ctx.packageManager.hasSystemFeature(PackageManager.FEATURE_TELEPHONY)

    private fun granted(ctx: Context, p: String) = ctx.checkSelfPermission(p) == PackageManager.PERMISSION_GRANTED

    /** Device Owner grants itself the phone permissions it needs. */
    fun selfGrant(e: Enforcer) {
        if (!e.isDeviceOwner) return
        for (p in PERMISSIONS) runCatching { e.grantSelf(p) }.onFailure { Log.w(TAG, "could not grant $p", it) }
    }

    @Serializable
    data class Upload(
        val id: Long,
        @SerialName("child_id") val childId: String? = null,
        val number: String,
        val direction: String,
        @SerialName("started_at") val startedAt: String,
        @SerialName("duration_s") val durationS: Long,
        val emergency: Boolean = false,
    )

    @SuppressLint("MissingPermission") // isEmergencyNumber needs none in practice; failures fall back below
    fun isEmergency(ctx: Context, n: String?): Boolean {
        if (n.isNullOrBlank()) return false
        if (Build.VERSION.SDK_INT >= 29) runCatching {
            if (ctx.getSystemService(TelephonyManager::class.java).isEmergencyNumber(n)) return true
        }
        return CallPolicy.isEmergency(n)
    }

    /** Call-log entries after [afterId], oldest first. Empty without the permission. */
    fun newCalls(ctx: Context, afterId: Long, childId: String?, limit: Int = 500): List<Upload> {
        if (!granted(ctx, Manifest.permission.READ_CALL_LOG)) return emptyList()
        val out = mutableListOf<Upload>()
        runCatching {
            ctx.contentResolver.query(
                CallLog.Calls.CONTENT_URI,
                arrayOf(CallLog.Calls._ID, CallLog.Calls.NUMBER, CallLog.Calls.TYPE, CallLog.Calls.DATE, CallLog.Calls.DURATION),
                "${CallLog.Calls._ID} > ?", arrayOf(afterId.toString()), "${CallLog.Calls._ID} ASC",
            )?.use { c ->
                while (c.moveToNext() && out.size < limit) {
                    val number = c.getString(1) ?: ""
                    val dir = when (c.getInt(2)) {
                        CallLog.Calls.INCOMING_TYPE, CallLog.Calls.ANSWERED_EXTERNALLY_TYPE -> "incoming"
                        CallLog.Calls.OUTGOING_TYPE -> "outgoing"
                        CallLog.Calls.REJECTED_TYPE -> "rejected"
                        CallLog.Calls.BLOCKED_TYPE -> "blocked"
                        else -> "missed"
                    }
                    out += Upload(c.getLong(0), childId, number.take(40), dir, java.time.Instant.ofEpochMilli(c.getLong(3)).toString(), c.getLong(4), isEmergency(ctx, number))
                }
            }
        }.onFailure { Log.w(TAG, "call log", it) }
        return out
    }

    /** When the latest outgoing emergency call was made (from the call log), or null. */
    fun lastEmergencyAt(ctx: Context, store: Store): Long? {
        var at = store.lastEmergencyCallAt.takeIf { it > 0 }
        if (granted(ctx, Manifest.permission.READ_CALL_LOG)) runCatching {
            val since = System.currentTimeMillis() - CallPolicy.EMERGENCY_LIFT_MS
            ctx.contentResolver.query(
                CallLog.Calls.CONTENT_URI, arrayOf(CallLog.Calls.NUMBER, CallLog.Calls.DATE),
                "${CallLog.Calls.TYPE} = ? AND ${CallLog.Calls.DATE} > ?", arrayOf(CallLog.Calls.OUTGOING_TYPE.toString(), since.toString()),
                "${CallLog.Calls.DATE} DESC",
            )?.use { c -> while (c.moveToNext()) if (isEmergency(ctx, c.getString(0))) { at = maxOf(at ?: 0, c.getLong(1)); break } }
        }
        return at
    }

    /** Whether [number] is in the device's contacts. */
    fun isContact(ctx: Context, number: String?): Boolean {
        if (number.isNullOrBlank() || !granted(ctx, Manifest.permission.READ_CONTACTS)) return false
        return runCatching {
            ctx.contentResolver.query(Uri.withAppendedPath(ContactsContract.PhoneLookup.CONTENT_FILTER_URI, Uri.encode(number)),
                arrayOf(ContactsContract.PhoneLookup._ID), null, null, null)?.use { it.count > 0 } ?: false
        }.getOrDefault(false)
    }

    /** The SIM's own number when the system knows it, "" when there is none. */
    @Suppress("DEPRECATION")
    @SuppressLint("MissingPermission", "HardwareIds") // checked just below; shown to guardians only
    fun ownNumber(ctx: Context): String? {
        if (!hasTelephony(ctx)) return null
        if (!granted(ctx, Manifest.permission.READ_PHONE_NUMBERS) || !granted(ctx, Manifest.permission.READ_PHONE_STATE)) return null
        return runCatching {
            if (Build.VERSION.SDK_INT >= 33) {
                val sm = ctx.getSystemService(SubscriptionManager::class.java)
                sm.activeSubscriptionInfoList.orEmpty().firstNotNullOfOrNull { s -> sm.getPhoneNumber(s.subscriptionId).takeIf { it.isNotBlank() } } ?: ""
            } else ctx.getSystemService(TelephonyManager::class.java).line1Number ?: ""
        }.getOrNull()
    }

    /** The rules for whoever uses the device now; null when calls aren't restricted. */
    fun rulesNow(ctx: Context): CallRules? {
        val app = AgentApp.from(ctx)
        val child = app.enforcer.childId() ?: return null
        if (System.currentTimeMillis() < app.store.pausedUntil) return null
        return app.store.rules?.child(child)?.calls
    }

    fun allows(ctx: Context, number: String?, incoming: Boolean): Boolean {
        val rules = rulesNow(ctx) ?: return true
        val app = AgentApp.from(ctx)
        val ok = CallPolicy.allows(rules, number, incoming, isContact(ctx, number), isEmergency(ctx, number), lastEmergencyAt(ctx, app.store), System.currentTimeMillis())
        if (!ok) Log.i(TAG, "blocked ${if (incoming) "incoming" else "outgoing"} call")
        return ok
    }

    /** Roles a user must accept once (Android 10+): screening for incoming, redirection for outgoing. */
    @RequiresApi(29)
    fun roleIntent(ctx: Context, role: String): Intent? {
        val rm = ctx.getSystemService(RoleManager::class.java)
        if (!rm.isRoleAvailable(role) || rm.isRoleHeld(role)) return null
        return rm.createRequestRoleIntent(role)
    }

    @RequiresApi(29)
    fun holds(ctx: Context, role: String) = ctx.getSystemService(RoleManager::class.java).let { it.isRoleAvailable(role) && it.isRoleHeld(role) }
}

/** Rejects incoming calls the rules don't allow. Needs the call-screening role. */
@RequiresApi(29)
class CallScreen : CallScreeningService() {
    override fun onScreenCall(details: Call.Details) {
        val incoming = details.callDirection == Call.Details.DIRECTION_INCOMING
        val number = details.handle?.schemeSpecificPart
        val ok = !incoming || CallControl.allows(this, number, incoming = true)
        respondToCall(
            details,
            CallResponse.Builder().setDisallowCall(!ok).setRejectCall(!ok).setSkipCallLog(false).setSkipNotification(!ok).build(),
        )
    }
}

/** Cancels outgoing calls the rules don't allow. Needs the call-redirection role. Emergency calls never reach it. */
@RequiresApi(29)
class CallGate : CallRedirectionService() {
    override fun onPlaceCall(handle: Uri, initialPhoneAccount: PhoneAccountHandle, allowInteractiveResponse: Boolean) {
        if (CallControl.allows(this, handle.schemeSpecificPart, incoming = false)) placeCallUnmodified() else cancelCall()
    }
}
