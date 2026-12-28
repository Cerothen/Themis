package io.github.cerothen.themis.agent

import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.os.SystemClock
import androidx.core.app.NotificationCompat
import io.github.cerothen.themis.domain.BlockReason
import io.github.cerothen.themis.domain.Policy

/** The notifications a child sees. */
class Notices(private val ctx: Context) {
    private val app = AgentApp.from(ctx)
    private val nm = ctx.getSystemService(NotificationManager::class.java)

    private fun builder(channel: String, title: String, text: String? = null) = NotificationCompat.Builder(ctx, channel)
        .setSmallIcon(R.drawable.ic_notification)
        .setContentTitle(title)
        .setContentText(text)
        .setStyle(text?.let { NotificationCompat.BigTextStyle().bigText(it) })

    private fun open(code: Int, intent: Intent) = PendingIntent.getActivity(ctx, code, intent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)

    /**
     * The permanent managed-device notice. Everything that lasts is told here, such as a parent
     * watching the screen; other notifications are about something that happened and can be dismissed.
     */
    fun status(policy: Policy?): Notification {
        val e = app.enforcer
        val child = policy?.child
        val paused = policy?.paused == true
        val lockout = Lockout.state(app.store)
        val left = policy?.remainingSeconds
        val detail = when {
            lockout == Lockout.State.RELEASED -> ctx.getString(R.string.notice_released)
            lockout == Lockout.State.LOCKED -> ctx.getString(R.string.notice_lockout)
            app.store.handshake == "update_agent" -> ctx.getString(R.string.notice_update_agent)
            policy == null -> ctx.getString(R.string.waiting_for_rules)
            paused -> ctx.getString(R.string.paused)
            e.asksForChild && child == null -> ctx.getString(R.string.choose_who)
            policy.blockReason != null && !e.canBlock -> ctx.getString(R.string.notice_cannot_block)
            policy.blockReason != null -> ctx.getString(R.string.locked_now)
            left != null -> ctx.getString(R.string.min_left, (left + 59) / 60) + if (policy.bankedSeconds > 0) " · " + ctx.getString(R.string.from_bank, ctx.duration(policy.bankedSeconds)) else ""
            else -> ctx.getString(R.string.no_limit_now)
        }
        val short = child != null && !paused && (policy.blockReason != null || (left ?: Long.MAX_VALUE) < 15 * 60)
        val usual = if (child != null) "${child.name} · $detail" else detail
        val watched = watched()
        return builder(AgentApp.CH_STATUS, ctx.getString(R.string.notice_title), if (watched == null) usual else "$watched\n$usual")
            .apply {
                if (policy?.earning != null) addAction(0, ctx.getString(R.string.earn_time), open(1, EarningActivity.intent(ctx)))
                if (short && policy.offersBank(15 * 60)) addAction(0, ctx.getString(R.string.use_bank), open(2, MainActivity.intent(ctx, Page.BANK)))
                if (short && policy!!.rules.flag("time.allow_requests", true)) addAction(0, ctx.getString(R.string.ask_time), open(3, MainActivity.intent(ctx, Page.ASK)))
            }
            .setOngoing(true)
            // Of its own, or Android bundles it with the one-off notices, which then can't be swiped away together.
            .setGroup("status")
            .setOnlyAlertOnce(true)
            .setContentIntent(open(0, MainActivity.intent(ctx, Page.HOME)))
            .setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_IMMEDIATE)
            .build()
    }

    fun postStatus(n: Notification) = nm.notify(STATUS_ID, n)

    /** A one-off notice, such as when the screen was captured. */
    fun tell(title: String, text: String?, id: Int = TELL_ID, intent: Intent? = null) =
        nm.notify(id, builder(AgentApp.CH_ALERTS, title, text).setAutoCancel(true).apply { intent?.let { setContentIntent(open(100 + id, it)) } }.build())

    fun minutesLeft(minutes: Int) = tell(ctx.getString(R.string.min_left, minutes), null, WARN_ID)

    fun offerBank() = tell(ctx.getString(R.string.use_bank_q), ctx.getString(R.string.use_bank_tap), BANK_ID, MainActivity.intent(ctx, Page.BANK))

    /** A parent sees ([control] false) or controls the screen, or has stopped (null), and may hear it. The permanent notice says so. */
    fun live(control: Boolean?, sound: Boolean = false) { liveNow = control; soundNow = control != null && sound; AgentService.poke(ctx) }

    /** A parent looks through files; that ends by itself two minutes after the last request. */
    fun files() { filesUntil = SystemClock.elapsedRealtime() + FILES_MS; AgentService.poke(ctx) }

    /** How many terminals parents have open. */
    fun terminal(open: Int) { terminals = open; AgentService.poke(ctx) }

    /** What a parent is doing on this device right now. */
    private fun watched(): String? = listOfNotNull(
        liveNow?.let { ctx.getString(if (it) R.string.live_control_text else R.string.live_view_text) },
        ctx.getString(R.string.live_sound_text).takeIf { soundNow },
        ctx.getString(R.string.files_text).takeIf { SystemClock.elapsedRealtime() < filesUntil },
        ctx.getString(R.string.terminal_text).takeIf { terminals > 0 },
    ).joinToString(" ").ifEmpty { null }

    companion object {
        /** The only notification that can't be dismissed; [ScreenProjection] shares it. */
        const val STATUS_ID = 1
        private const val FILES_MS = 120_000L
        @Volatile private var liveNow: Boolean? = null
        @Volatile private var soundNow = false
        @Volatile private var terminals = 0
        @Volatile private var filesUntil = 0L
        private const val WARN_ID = 2
        const val TELL_ID = 3
        private const val BANK_ID = 4
        const val UNTRUSTED_ID = 8
        const val INSTALL_ID = 9
        const val LOCKOUT_ID = 11

        /** Why something can't be used, in the child's words. [source] is the rule's name, shown when parents allow it. */
        fun why(ctx: Context, reason: BlockReason?, source: String?): String {
            val text = ctx.getString(
                when (reason) {
                    BlockReason.NO_CHILD -> R.string.why_no_child
                    BlockReason.OUTSIDE_WINDOWS -> R.string.why_outside
                    BlockReason.NO_ACCESS -> R.string.why_no_access
                    BlockReason.TIME_UP -> R.string.why_time_up
                    BlockReason.DAILY_LIMIT -> R.string.why_daily
                    BlockReason.APP_LIMIT -> R.string.why_app_limit
                    BlockReason.NOT_IN_ACCOUNT -> R.string.why_not_in_account
                    BlockReason.ALWAYS_BLOCKED, null -> R.string.why_blocked
                },
            )
            return if (source.isNullOrBlank()) text else text + "\n" + ctx.getString(R.string.why_rule, source)
        }
    }
}
