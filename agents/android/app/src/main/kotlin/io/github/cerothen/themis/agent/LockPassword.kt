package io.github.cerothen.themis.agent

import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Context
import android.util.Base64
import java.security.SecureRandom

/**
 * Sets, changes or removes the tablet's screen lock PIN or password for a parent (Device Owner
 * only). Android needs a reset token registered in advance, and when the tablet already has a
 * screen lock the token only becomes active after the next unlock with it.
 */
object LockPassword {
    private fun dpm(ctx: Context) = ctx.getSystemService(DevicePolicyManager::class.java)
    private fun admin(ctx: Context) = ComponentName(ctx, AdminReceiver::class.java)

    /** Registers a reset token once (Device Owner only). Cheap to call often. */
    fun ensureToken(ctx: Context) {
        val dpm = dpm(ctx)
        if (!dpm.isDeviceOwnerApp(ctx.packageName)) return
        val store = AgentApp.from(ctx).store
        val admin = admin(ctx)
        runCatching {
            if (store.lockResetToken != null && dpm.isResetPasswordTokenActive(admin)) return
            if (store.lockResetToken == null) {
                val token = ByteArray(32).also(SecureRandom()::nextBytes)
                if (dpm.setResetPasswordToken(admin, token)) store.lockResetToken = Base64.encodeToString(token, Base64.NO_WRAP)
                else DebugLog.w("LockPassword", "Android refused the reset token")
            }
        }.onFailure { DebugLog.w("LockPassword", "reset token", it) }
    }

    /**
     * Applies [password] (digits only for a PIN; empty removes the screen lock). Returns null on
     * success, otherwise why it failed.
     */
    fun set(ctx: Context, password: String): String? {
        val dpm = dpm(ctx)
        if (!dpm.isDeviceOwnerApp(ctx.packageName)) return "Changing the screen lock needs Device Owner"
        ensureToken(ctx)
        val admin = admin(ctx)
        val token = AgentApp.from(ctx).store.lockResetToken?.let { Base64.decode(it, Base64.NO_WRAP) }
            ?: return "Android refused to register a reset token"
        if (!dpm.isResetPasswordTokenActive(admin)) {
            return "The device already has a screen lock: unlock it once with it, then try again (Android activates the reset token at the next unlock)"
        }
        val ok = try {
            dpm.resetPasswordWithToken(admin, password.ifEmpty { null }, token, 0)
        } catch (e: IllegalArgumentException) {
            return "Android refused the password: ${e.message ?: "too simple for this device's policy"}"
        }
        return if (ok) null else "Android refused the password (it may be too short or too simple)"
    }
}
