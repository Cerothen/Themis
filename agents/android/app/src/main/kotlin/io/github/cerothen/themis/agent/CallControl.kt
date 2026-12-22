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
import androidx.annotation.RequiresApi
import io.github.cerothen.themis.domain.CallPolicy
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.DeviceEvent

/** Call log, the device's own number and call rules (see docs/spec/rules-and-time.md, "Calls"). */
object CallControl {
    private const val TAG = "CallControl"

    val PERMISSIONS = listOf(Manifest.permission.READ_CALL_LOG, Manifest.permission.READ_PHONE_STATE, Manifest.permission.READ_CONTACTS, Manifest.permission.READ_PHONE_NUMBERS)

    fun hasTelephony(ctx: Context) = ctx.packageManager.hasSystemFeature(PackageManager.FEATURE_TELEPHONY)

    private fun granted(ctx: Context, p: String) = ctx.checkSelfPermission(p) == PackageManager.PERMISSION_GRANTED

    /** Device Owner grants itself the phone permissions it needs. */
    fun selfGrant(e: Enforcer) {
        if (!e.isDeviceOwner) return
        for (p in PERMISSIONS) runCatching { e.grantSelf(p) }.onFailure { DebugLog.w(TAG, "could not grant $p", it) }
    }

    @SuppressLint("MissingPermission") // isEmergencyNumber needs none in practice; failures fall back below
    fun isEmergency(ctx: Context, n: String?): Boolean {
        if (n.isNullOrBlank()) return false
        if (Build.VERSION.SDK_INT >= 29) runCatching {
            if (ctx.getSystemService(TelephonyManager::class.java).isEmergencyNumber(n)) return true
        }
        return CallPolicy.isEmergency(n)
    }

    /** Call-log entries after [afterId], oldest first. Empty without the permission. */
    fun newCalls(ctx: Context, afterId: Long, childId: String?, limit: Int = 500): List<DeviceEvent> {
        if (!granted(ctx, Manifest.permission.READ_CALL_LOG)) return emptyList()
        val out = mutableListOf<DeviceEvent>()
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
                    out += DeviceEvent(
                        DeviceEvent.CALL, childId, java.time.Instant.ofEpochMilli(c.getLong(3)).toString(), seq = c.getLong(0),
                        number = number.take(40), direction = dir, durationS = c.getLong(4), emergency = isEmergency(ctx, number),
                    )
                }
            }
        }.onFailure { DebugLog.w(TAG, "call log", it) }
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
    fun rulesNow(ctx: Context): ChildRules? {
        val app = AgentApp.from(ctx)
        if (app.enforcer.pausedNow() || Lockout.state(app.store) == Lockout.State.RELEASED) return null
        return app.enforcer.rulesNow()?.takeIf { it.flag("calling.restrict_incoming") || it.flag("calling.restrict_outgoing") }
    }

    fun allows(ctx: Context, number: String?, incoming: Boolean): Boolean {
        val rules = rulesNow(ctx) ?: return true.also { DebugLog.d(TAG) { "${if (incoming) "incoming" else "outgoing"} call: no call rules in force" } }
        val app = AgentApp.from(ctx)
        val contact = isContact(ctx, number)
        val emergency = isEmergency(ctx, number)
        val ok = CallPolicy.allows(rules, number, incoming, contact, emergency, lastEmergencyAt(ctx, app.store), System.currentTimeMillis())
        DebugLog.i(TAG, "${if (ok) "allowed" else "blocked"} ${if (incoming) "incoming" else "outgoing"} call (number known: ${!number.isNullOrBlank()}, contact: $contact, emergency: $emergency)")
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
