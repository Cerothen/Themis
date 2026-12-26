package io.github.cerothen.themis.agent

import android.content.Context
import android.content.Intent
import android.os.Bundle
import android.os.SystemClock
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import io.github.cerothen.themis.domain.ApkStamp
import io.github.cerothen.themis.domain.EnrollmentTicket
import java.io.File

/** The app's pages. Those with [admin] need the device PIN first. */
enum class Page(val admin: Boolean = false) {
    HOME, ASK, CHORES, BANK, GAMES, SIGN_IN, PRIVACY, PIN, LICENSES, SETUP, RECONNECT,
    ADMIN(true), PAUSE(true), STATUS(true), CONTROL(true),
}

/** Setup before enrolment; afterwards the child's Home and its pages, and Admin info behind the PIN. */
class MainActivity : ComponentActivity() {
    val app get() = AgentApp.from(this)
    private var page by mutableStateOf(Page.HOME)
    private var unlockedUntil = 0L
    /** The admin page that asked for the PIN. */
    private var next: Page? = null
    var ticket by mutableStateOf<EnrollmentTicket?>(null)
    var message by mutableStateOf<String?>(null)

    /** Android's VPN consent for the DNS filter (devices without Device Owner). */
    val vpnConsent = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { Thread { NetworkControl.reapply(applicationContext) }.start() }
    val permission = registerForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { AgentService.poke(this) }

    private val scanner = registerForActivityResult(ScanContract()) { r ->
        r.contents?.let { text ->
            ticket = EnrollmentTicket.parse(text)
            message = if (ticket == null) getString(R.string.setup_bad_qr) else null
        }
    }
    fun scan() = scanner.launch(ScanOptions().setDesiredBarcodeFormats(ScanOptions.QR_CODE).setBeepEnabled(false).setOrientationLocked(false))

    override fun onStart() {
        super.onStart()
        ChildPickerActivity.hush(this)
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        app.begin()
        // A preconfigured APK carries its enrolment ticket in the signing block.
        if (!app.store.enrolled) ticket = runCatching { ApkStamp.read(File(applicationInfo.sourceDir)) }.getOrNull()?.let(EnrollmentTicket::parse)
        show(intent)
        setContent {
            val lockout = Lockout.state(app.store)
            val setup = !app.store.enrolled && page != Page.LICENSES
            val locked = app.store.enrolled && lockout != Lockout.State.NORMAL && page != Page.RECONNECT && page != Page.PIN && !page.admin
            // The grid of games scrolls by itself.
            Themed(scroll = page != Page.GAMES || !app.store.enrolled || locked, scene = setup || locked) {
                BackHandler(enabled = page !in setOf(Page.HOME, Page.SETUP)) { back() }
                message?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                when {
                    setup -> SetupPage()
                    !app.store.enrolled -> LicensesPage()
                    locked -> LockoutPage(lockout)
                    else -> when (page) {
                        Page.HOME, Page.SETUP -> HomePage()
                        Page.ASK -> AskPage()
                        Page.CHORES -> ChoresPage()
                        Page.BANK -> BankPage()
                        Page.GAMES -> GamesPage()
                        Page.SIGN_IN -> SignInPage()
                        Page.PRIVACY -> PrivacyPage()
                        Page.PIN -> PinPage()
                        Page.LICENSES -> LicensesPage()
                        Page.RECONNECT -> ReconnectPage()
                        Page.ADMIN -> AdminPage()
                        Page.PAUSE -> PausePage()
                        Page.STATUS -> StatusPage()
                        Page.CONTROL -> ControlPage()
                    }
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        show(intent)
    }

    /** Opens the page an intent names. Admin pages are never opened from outside. */
    private fun show(i: Intent) {
        page = runCatching { Page.valueOf(i.getStringExtra(EXTRA_PAGE) ?: "") }.getOrNull()?.takeIf { !it.admin } ?: Page.HOME
    }

    fun go(to: Page) {
        message = null
        val ask = to.admin && !unlocked
        next = to.takeIf { ask }
        page = if (ask) Page.PIN else to
    }

    fun back() = go(if (page.admin && page != Page.ADMIN || page == Page.RECONNECT && unlocked) Page.ADMIN else Page.HOME)

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        @Suppress("DEPRECATION") super.onActivityResult(requestCode, resultCode, data)
        if (requestCode == HomeControl.REQUEST) app.home.chosen()
    }

    val unlocked get() = SystemClock.elapsedRealtime() < unlockedUntil

    fun unlock() {
        unlockedUntil = SystemClock.elapsedRealtime() + ADMIN_MS
        BlockerAccessibilityService.adminGrace()
        SignInHold.openForAdmin(this)
        app.enforcer.openForAdmin(ADMIN_MS)
        AgentService.poke(this)
        go(next ?: Page.ADMIN)
    }

    /** Opening the app syncs at once when it is set up. */
    override fun onResume() {
        super.onResume()
        app.store.behind = false
        DebugLog.d("Main") { "shown, page $page" }
        if (app.store.enrolled) runCatching { AgentService.checkinNow(this) }
        // The button on Android's page over a locked app leads here.
        AgentService.lockedTapped()
        if (page.admin && !unlocked) page = Page.HOME
    }

    override fun onStop() {
        super.onStop()
        // Leaving for a system settings screen keeps Admin info open for a while; a locked screen doesn't.
        if (!getSystemService(android.os.PowerManager::class.java).isInteractive) { unlockedUntil = 0; if (page.admin) page = Page.HOME }
    }

    companion object {
        private const val EXTRA_PAGE = "page"
        private const val ADMIN_MS = 10 * 60_000L

        fun intent(ctx: Context, page: Page): Intent = Intent(ctx, MainActivity::class.java).putExtra(EXTRA_PAGE, page.name)
            // One pending intent per page: extras alone don't tell them apart.
            .setAction("page." + page.name)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP)

        /** Opens [page] from the background, where Android allows it. */
        fun open(ctx: Context, page: Page = Page.HOME) { runCatching { ctx.startActivity(intent(ctx, page)) }.onFailure { DebugLog.w("Main", "could not open $page", it) } }
    }
}
