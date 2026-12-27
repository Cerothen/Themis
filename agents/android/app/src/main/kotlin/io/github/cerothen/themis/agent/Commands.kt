package io.github.cerothen.themis.agent

import android.content.Context
import io.github.cerothen.themis.domain.Nearby
import io.github.cerothen.themis.domain.RulesBundle
import io.github.cerothen.themis.domain.Trigger
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.longOrNull
import kotlinx.serialization.json.put
import java.util.concurrent.ConcurrentHashMap

/**
 * Runs the commands parents send. They are always fetched with a signed answer; each runs once,
 * and its result is sent again if the server didn't get it. Results are for the web console.
 */
class Commands(private val ctx: Context, private val scope: CoroutineScope, private val host: Host) {
    interface Host {
        val live: LiveShare
        val logs: LogStream
        val terminal: Terminal
        val notices: Notices
        val location: LocationReporter
        val volume: VolumeLimit
        val around: Surroundings
        /** Check in again now. */
        fun checkin()
        /** Look at the rules again now. */
        fun poke()
        suspend fun syncRules()
        suspend fun syncShared()
        /** The parent's own notice already told the child about this time. */
        fun toldAboutTime()
    }

    private class Result(val ok: Boolean, val body: JsonObject)

    private val app = AgentApp.from(ctx)
    private val running: MutableSet<String> = ConcurrentHashMap.newKeySet()
    private val done = ConcurrentHashMap<String, Result>()

    /** Fetches what is waiting and starts each new command on its own, so a long transfer holds nothing up. */
    suspend fun fetch() {
        val waiting = app.client.pendingCommands()
        done.keys.retainAll(waiting.mapTo(mutableSetOf()) { it.id })
        for (cmd in waiting) {
            if (!running.add(cmd.id)) continue
            DebugLog.i(TAG, "running ${cmd.kind} (${cmd.id})")
            scope.launch {
                try { handle(cmd) } finally { running -= cmd.id }
            }
        }
    }

    private suspend fun handle(cmd: Command) {
        if (cmd.kind == "offboard" || cmd.kind == "wipe") return end(cmd)
        val r = done[cmd.id] ?: try {
            Result(true, run(cmd))
        } catch (e: kotlinx.coroutines.CancellationException) {
            throw e
        } catch (e: Exception) {
            DebugLog.w(TAG, "${cmd.kind} failed", e)
            Result(false, buildJsonObject { put("error", e.message ?: e.javaClass.simpleName) })
        }
        if (r.ok) DebugLog.i(TAG, "${cmd.kind} done${(r.body["message"] as? JsonPrimitive)?.contentOrNull?.let { ": $it" } ?: ""}")
        done[cmd.id] = r
        host.poke()
        runCatching { app.client.commandResult(cmd.id, r.ok, r.body) }.onFailure { DebugLog.w(TAG, "result of ${cmd.kind} not sent yet", it) }
    }

    /** The same for a parent at the device, in another user of it. */
    suspend fun local(kind: String, payload: JsonObject): String? = (run(Command(id = "", kind = kind, payload = payload))["message"] as? JsonPrimitive)?.contentOrNull

    private fun message(text: String?) = buildJsonObject { text?.let { put("message", it) } }

    private suspend fun run(cmd: Command): JsonObject {
        val s = app.store
        val p = cmd.payload as? JsonObject ?: JsonObject(emptyMap())
        fun value(k: String) = p[k] as? JsonPrimitive
        fun text(k: String) = value(k)?.contentOrNull.orEmpty()
        fun need(k: String) = text(k).ifEmpty { throw IllegalArgumentException("$k is missing") }
        fun flag(k: String) = value(k)?.booleanOrNull == true
        if (DeviceFiles.handles(cmd.kind)) {
            host.notices.files()
            return withContext(Dispatchers.IO) { DeviceFiles.run(ctx, app.client, cmd) }.also { host.notices.files() }
        }
        when (cmd.kind) {
            "lock" -> {
                if (!app.enforcer.isAdminActive && !app.enforcer.isDeviceOwner) throw IllegalStateException("Locking the screen needs Device Owner or device admin")
                app.enforcer.lockNow()
            }
            "sync" -> host.checkin()
            "pause_restrictions" -> s.pausedUntil = value("until")?.longOrNull ?: System.currentTimeMillis() + (value("minutes")?.intOrNull ?: 60).coerceIn(1, 24 * 60) * 60_000L
            "resume_restrictions" -> { s.pausedUntil = 0; host.live.resumeRules() }
            "suspend_app" -> {
                require(need("package") != ctx.packageName) { "This app manages the device and can't be suspended" }
                require(need("package") != WakePush.keep(ctx)) { "The server wakes this device through that app, so it can't be suspended" }
                s.manualSuspended += need("package")
            }
            "unsuspend_app" -> s.manualSuspended -= need("package")
            "rotate_pin" -> host.syncRules()
            "answer_time_request" -> answered(text("childId"), flag("approved"), value("minutes")?.intOrNull ?: 0)
            "adjust_time" -> timeChanged(text("childId"), value("seconds")?.longOrNull ?: 0)
            "allow_install" -> allowInstall(need("childId"), need("package"), value("minutes")?.intOrNull ?: 30)
            "uninstall_app" -> return message(AppRemover.uninstall(ctx, need("package")))
            "install_app" -> return message(
                when (val source = need("source")) {
                    "file" -> {
                        val f = p["file"] as? JsonObject ?: throw IllegalArgumentException("file is missing")
                        fun of(k: String) = (f[k] as? JsonPrimitive)?.contentOrNull.orEmpty()
                        AppInstaller.file(ctx, need("id"), of("name").ifEmpty { of("fileName") }, of("sha256"))
                    }
                    "play" -> AppInstaller.fromStore(ctx, need("id"), text("name").ifEmpty { text("id") })
                    else -> throw IllegalArgumentException("Android can't install from $source")
                },
            )
            "backup_app" -> return AppBackup.run(ctx, cmd.id, need("package"))
            "start_terminal" -> host.terminal.start(need("terminalId"), text("prompt"), flag("elevate"))
            "set_lock_password" -> {
                LockPassword.set(ctx, text("password"))?.let { throw IllegalStateException(it) }
                return message(if (text("password").isEmpty()) "Screen lock removed" else "Screen lock set")
            }
            "unlock_screen" -> return message(Offboarding.unlockScreen(ctx))
            "update_app" -> when (val o = Updater.check(ctx, force = true)) {
                is Updater.Outcome.Refused -> throw IllegalStateException(o.message)
                else -> return message(o.message)
            }
            "ring" -> withContext(Dispatchers.Main) { Ringer.start(ctx) }
            "stop_ring" -> withContext(Dispatchers.Main) { Ringer.stop(ctx) }
            "set_volume" -> return message(host.volume.setOnce(value("percent")?.intOrNull ?: throw IllegalArgumentException("percent is missing")))
            "find_nearby" -> {
                host.around.allow(app.enforcer, setOf(Trigger.SEEN, Trigger.WIFI))
                val wifi = host.around.wifi()
                val networks = host.around.networksOnce()
                // Without Bluetooth the Wi-Fi is still an answer.
                val devices = runCatching { host.around.everything() }.getOrElse { if (wifi == null && networks.isEmpty()) throw it else emptyList() }
                return buildJsonObject {
                    put("bluetooth", RulesBundle.json.encodeToJsonElement(ListSerializer(Nearby.serializer()), devices))
                    put("networks", RulesBundle.json.encodeToJsonElement(ListSerializer(Nearby.serializer()), networks))
                    wifi?.let { put("wifi", RulesBundle.json.encodeToJsonElement(Nearby.serializer(), it)) }
                }
            }
            "locate" -> return message(
                withTimeoutOrNull(60_000L) {
                    suspendCancellableCoroutine { k -> host.location.locateNow { if (k.isActive) k.resumeWith(kotlin.Result.success(it)) } }
                } ?: "No location fix within a minute",
            )
            "create_user" -> return message(DeviceUsers.create(ctx, need("name").take(60)).also { host.checkin() })
            "remove_user" -> return message(DeviceUsers.remove(ctx, need("key")).also { host.checkin() })
            "switch_user" -> return message(DeviceUsers.switchTo(ctx, text("key")))
            "message" -> {
                if (flag("fullScreen")) AlertActivity.show(ctx, AlertActivity.Kind.MESSAGE, text("title"), text("body"))
                else AlertActivity.notify(ctx, text("title"), text("body"))
            }
            "start_live_share" -> {
                host.live.start(flag("control"), value("sound")?.booleanOrNull, value("pause")?.booleanOrNull, cmd.id)
                if (flag("control") && !SelfHelp.accessibility(ctx)) return message("View only until the accessibility service is on")
            }
            "stop_live_share" -> host.live.stop(cmd.id)
            "start_logs" -> if (!host.logs.start()) throw IllegalStateException("Only debug builds keep a log")
            "screenshot" -> {
                val jpeg = try {
                    app.enforcer.device.capturing { ScreenCapture.frame(ctx) }
                } finally {
                    if (!host.live.active) ScreenCapture.done(ctx)
                }
                host.notices.tell(ctx.getString(R.string.captured), ctx.getString(R.string.captured_text))
                val id = app.client.uploadScreenshot(cmd.id, jpeg)
                return buildJsonObject { put("screenshotId", id) }
            }
            else -> throw IllegalArgumentException("not supported by this app version")
        }
        return JsonObject(emptyMap())
    }

    /** A parent answered a request for more time. The server already recorded any time it gave. */
    private suspend fun answered(childId: String, approved: Boolean, minutes: Int) {
        if (childId == app.enforcer.childId() || !app.enforcer.asksForChild) {
            if (approved) host.notices.tell(ctx.getString(R.string.time_more, minutes), ctx.getString(R.string.time_yes))
            else host.notices.tell(ctx.getString(R.string.time_not_now), ctx.getString(R.string.time_no))
        }
        host.toldAboutTime()
        host.syncShared()
        host.syncRules() // outside a limited window the time is a temporary window in the rules
    }

    private suspend fun timeChanged(childId: String, seconds: Long) {
        val min = Math.abs(seconds) / 60
        if (childId == app.enforcer.childId() && min > 0) host.notices.tell(ctx.getString(if (seconds > 0) R.string.time_more else R.string.time_less, min), null)
        host.toldAboutTime()
        host.syncShared()
    }

    /** Opens the store for one app after a parent approved it. */
    private suspend fun allowInstall(childId: String, pkg: String, minutes: Int) {
        app.store.installWindow = InstallWindow(childId, pkg, System.currentTimeMillis() + minutes.coerceIn(1, 24 * 60) * 60_000L)
        host.syncRules()
        val store = ShareActivity.storePage(ctx, pkg)
        host.notices.tell(ctx.getString(R.string.install_yes), ctx.getString(R.string.install_yes_text, minutes), Notices.INSTALL_ID, store)
    }

    /**
     * Offboard or erase. The server forgets the device once it has the result, so the result
     * goes first; if it can't be sent, the command waits for the next check-in.
     */
    private suspend fun end(cmd: Command) {
        val wipe = cmd.kind == "wipe"
        if (wipe && !app.enforcer.isDeviceOwner && !app.enforcer.isAdminActive) {
            runCatching { app.client.commandResult(cmd.id, false, buildJsonObject { put("error", "Erasing needs Device Owner or device admin") }) }
            return
        }
        val how = when {
            wipe -> "Erasing the device"
            Offboarding.canRemoveSilently(ctx) -> "Removing the app unattended over wireless debugging"
            else -> "Control released; the device asks for one tap to finish removing the app"
        }
        try {
            app.client.commandResult(cmd.id, true, message(how))
        } catch (e: Exception) {
            DebugLog.w(TAG, "could not confirm ${cmd.kind}; it is tried again at the next check-in", e)
            return
        }
        DebugLog.w(TAG, how)
        withContext(Dispatchers.IO) { if (wipe) Offboarding.wipe(ctx) else Offboarding.offboard(ctx) }
    }

    private companion object { const val TAG = "Commands" }
}
