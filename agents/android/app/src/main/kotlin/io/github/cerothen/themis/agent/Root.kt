package io.github.cerothen.themis.agent

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlin.concurrent.thread

/**
 * Root, on devices whose owner has it. A parent gives it once, during setup ([ask]). From then on
 * it is used without a question to anybody, and only then: the first time it is refused, this app
 * stops using it. Asking is what opens the prompt of a root manager such as Magisk.
 */
object Root {
    private const val TAG = "Root"
    /** Android gives a receiver a minute. */
    private const val ASK_S = 45L
    private const val CHECK_S = 15L

    /** Whether a parent gave root and it hasn't been refused since. Asks nobody. */
    fun given(ctx: Context): Boolean = AgentApp.from(ctx).store.root

    /** Asks for root. Only where a parent is at the device. Null when it is given, else why not. */
    suspend fun ask(ctx: Context): String? = withContext(Dispatchers.IO) {
        val why = refused(ASK_S)
        DebugLog.i(TAG, if (why == null) "root was given" else "no root: $why")
        AgentApp.from(ctx).store.root = why == null
        why
    }

    /** Whether this device seems to be rooted, so that asking makes sense. Asks nobody. */
    fun likely(ctx: Context): Boolean = PATHS.any { File(it).exists() } || MANAGERS.any { runCatching { ctx.packageManager.getPackageInfo(it, 0) }.isSuccess }

    private val PATHS = listOf("/system/bin/su", "/system/xbin/su", "/sbin/su", "/debug_ramdisk/su")
    private val MANAGERS = listOf("com.topjohnwu.magisk", "me.weishu.kernelsu", "me.bmax.apatch")

    /** Whether root that was given still works; forgets it otherwise, so that no prompt comes up twice. */
    fun works(ctx: Context): Boolean {
        if (!given(ctx)) return false
        val why = refused(CHECK_S) ?: return true
        DebugLog.w(TAG, "root is no longer given: $why")
        AgentApp.from(ctx).store.root = false
        return false
    }

    /** Starts [command] as root, its errors among its output. Call [works] first. */
    fun process(ctx: Context, command: String): Process {
        if (!given(ctx)) throw IOException("root wasn't given to this app")
        return start(command)
    }

    private fun start(command: String): Process = ProcessBuilder("su", "-c", command).redirectErrorStream(true).start()

    private fun refused(seconds: Long): String? = try {
        val p = start("id")
        p.outputStream.close()
        var out = ""
        val reader = thread(name = "root") { runCatching { out = p.inputStream.bufferedReader().readText().trim() } }
        val ended = p.waitFor(seconds, TimeUnit.SECONDS)
        if (!ended) p.destroyForcibly()
        reader.join(1_000)
        when {
            "uid=0" in out -> null
            !ended -> "nobody answered"
            else -> out.lineSequence().firstOrNull().orEmpty().take(200).ifEmpty { "it was refused" }
        }
    } catch (e: IOException) {
        "this device has no root"
    }
}

/** Only adb's shell can send this, from the USB setup; the result is 1, or 2 with the reason as data. */
class RootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val result = goAsync()
        CoroutineScope(Dispatchers.IO).launch {
            val why = Root.ask(context.applicationContext)
            result.setResult(if (why == null) 1 else 2, why, null)
            result.finish()
        }
    }
}
