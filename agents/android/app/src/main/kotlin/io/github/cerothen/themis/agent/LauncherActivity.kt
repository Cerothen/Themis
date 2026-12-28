package io.github.cerothen.themis.agent

import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.Canvas
import android.os.Build
import android.os.Bundle
import android.telephony.TelephonyManager
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.PagerState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Card
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ColorMatrix
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.repeatOnLifecycle
import io.github.cerothen.themis.domain.BlockReason
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.DockButton
import io.github.cerothen.themis.domain.HomeLayout
import io.github.cerothen.themis.domain.HomeOwner
import io.github.cerothen.themis.domain.HomeScreen
import io.github.cerothen.themis.domain.Policy
import io.github.cerothen.themis.domain.Tile
import io.github.cerothen.themis.domain.TimeAccount
import io.github.cerothen.themis.domain.TimeBar
import io.github.cerothen.themis.domain.Verdict
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.text.Collator
import java.time.Duration
import java.util.concurrent.ConcurrentHashMap

/** An app on the home screen. */
data class HomeApp(val component: ComponentName, val label: String, val tile: Tile)

/** The device's apps with their names and pictures, read once until apps change. */
object HomeApps {
    private val names = ConcurrentHashMap<Pair<ComponentName, String>, String>()
    private val icons = ConcurrentHashMap<ComponentName, ImageBitmap>()
    private const val ICON_PX = 192

    fun clear() { names.clear(); icons.clear() }

    /** What appears under [p], by name. The order never depends on the rules, so apps keep their places. */
    fun list(ctx: Context, app: AgentApp, p: Policy): List<HomeApp> {
        val pm = ctx.packageManager
        val language = ctx.resources.configuration.locales[0].toLanguageTag()
        val byHand = app.store.manualSuspended
        // Other home screens only stand in the way here, except where the person may choose one.
        val homes = if (app.home.owner(p) == HomeOwner.Free) app.home.builtIn() else app.home.packages()
        return pm.queryIntentActivities(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER), 0).mapNotNull { r ->
            val a = r.activityInfo
            val tile = when (a.packageName) {
                ctx.packageName -> if (p.signInOnly) Tile.HIDDEN else Tile.OPEN
                in homes -> Tile.HIDDEN
                else -> HomeScreen.tile(p, a.packageName, app.enforcer.canBlock(a.packageName), a.packageName in byHand)
            }
            if (tile == Tile.HIDDEN) return@mapNotNull null
            val c = ComponentName(a.packageName, a.name)
            HomeApp(c, names.getOrPut(c to language) { if (c.packageName == ctx.packageName) brandName(ctx) else r.loadLabel(pm).toString() }, tile)
        }.distinctBy { it.component }.sortedWith(compareBy<HomeApp, String>(Collator.getInstance()) { it.label }.thenBy { it.component })
    }

    fun iconNow(c: ComponentName): ImageBitmap? = icons[c]

    fun icon(ctx: Context, c: ComponentName): ImageBitmap? = icons[c] ?: runCatching {
        val d = ctx.packageManager.getActivityIcon(c)
        val bmp = Bitmap.createBitmap(ICON_PX, ICON_PX, Bitmap.Config.ARGB_8888)
        d.setBounds(0, 0, ICON_PX, ICON_PX)
        d.draw(Canvas(bmp))
        bmp.asImageBitmap()
    }.getOrNull()?.also { icons[c] = it }
}

/** Everything the home screen shows at one moment. */
private class HomeView(
    val policy: Policy?,
    val apps: List<HomeApp>,
    val bar: TimeBar?,
    val bank: Long,
    val buttons: List<DockButton>,
    val lockout: Lockout.State,
) {
    val child: ChildRules? get() = policy?.child
}

/**
 * The home screen: the apps the rules allow, the time left, and the way to a call, to more time and to
 * the app's own pages. Turning the device or resizing the window doesn't start it anew, so the page of
 * apps, an open menu and the time bar stay as they are.
 */
class LauncherActivity : ComponentActivity() {
    private val app get() = AgentApp.from(this)
    /** Goes up with every press of Home while this is in front: back to the first apps. */
    private var pressed by mutableIntStateOf(0)

    override fun onCreate(savedInstanceState: Bundle?) {
        app.begin()
        app.home.shown(true)
        val clear = SystemBarStyle.dark(android.graphics.Color.TRANSPARENT)
        enableEdgeToEdge(clear, clear)
        if (Build.VERSION.SDK_INT >= 29) window.isNavigationBarContrastEnforced = false
        super.onCreate(savedInstanceState)
        setContent { BrandTheme { Page() } }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        pressed++
    }

    override fun onResume() {
        super.onResume()
        front = true
        app.home.shown(true)
        app.store.behind = false
        if (!app.home.passOn()) AgentService.poke(this)
    }

    override fun onPause() {
        front = false
        app.home.shown(false)
        super.onPause()
    }

    private fun view(): HomeView {
        val e = app.enforcer
        val p = e.policy()
        val child = p?.child
        val lockout = if (app.store.enrolled) Lockout.state(app.store) else Lockout.State.NORMAL
        val bank = p?.freeBank ?: 0
        val buttons = buildList {
            if (canCall()) add(DockButton.CALL)
            if (p == null || lockout == Lockout.State.LOCKED) return@buildList
            if (child == null) { if (e.asksForChild) add(DockButton.SIGN_IN); return@buildList }
            if (p.earning != null) add(DockButton.EARN)
            if (p.rules.flag("time.allow_requests", true) && (p.blockReason != null || p.remainingSeconds != null)) add(DockButton.ASK)
            if (Chores.today(app, p).isNotEmpty()) add(DockButton.CHORES)
            if (freeGames(this@LauncherActivity, app, child).isNotEmpty()) add(DockButton.GAMES)
            if (bank > 0 || p.plannedBank > 0 || child.earnings.isNotEmpty()) add(DockButton.BANK)
            if (e.canSwitchChild) add(DockButton.SWITCH)
        }
        return HomeView(p, if (p == null || lockout == Lockout.State.LOCKED) emptyList() else HomeApps.list(this, app, p), p?.let(TimeBar::of), bank, buttons, lockout)
    }

    /** Whether this device makes phone calls; many tablets with a SIM card only use its data. */
    private fun canCall(): Boolean = CallControl.hasTelephony(this) &&
        @Suppress("DEPRECATION") getSystemService(TelephonyManager::class.java)?.isVoiceCapable == true &&
        packageManager.resolveActivity(Intent(Intent.ACTION_DIAL), PackageManager.MATCH_DEFAULT_ONLY) != null

    private fun open(page: Page) = startActivity(MainActivity.intent(this, page))

    private fun open(a: HomeApp, p: Policy?) {
        if (a.tile == Tile.CLOSED) {
            // The rules may have changed since the page was drawn.
            val why = p?.let { app.enforcer.policy()?.verdict(a.component.packageName) } as? Verdict.Block
            if (why != null) return BlockedActivity.show(this, why, a.label)
        }
        runCatching {
            startActivity(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER).setComponent(a.component).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_RESET_TASK_IF_NEEDED))
        }.onFailure { DebugLog.w(TAG, "could not open ${a.component}", it); Toast.makeText(this, getString(R.string.home_gone, a.label), Toast.LENGTH_LONG).show() }
    }

    private fun press(b: DockButton) {
        when (b) {
            DockButton.CALL -> dial()
            DockButton.SIGN_IN -> ChildPickerActivity.show(this)
            DockButton.EARN -> startActivity(EarningActivity.intent(this))
            DockButton.ASK -> open(Page.ASK)
            DockButton.CHORES -> open(Page.CHORES)
            DockButton.GAMES -> open(Page.GAMES)
            DockButton.BANK -> open(Page.BANK)
            DockButton.SWITCH -> {
                if (app.enforcer.asksForChild) { app.store.sessionChildId = null; AgentService.poke(this) }
                ChildPickerActivity.show(this)
            }
            DockButton.MORE -> Unit
        }
    }

    // --- The page -------------------------------------------------------------------------------------

    @Composable
    private fun Page() {
        BackHandler { } // there is nothing behind the home screen
        var tick by remember { mutableIntStateOf(0) }
        LaunchedEffect(Unit) {
            repeatOnLifecycle(Lifecycle.State.STARTED) {
                launch { app.home.changes.collect { tick++ } }
                // The time bar moves once a minute, and only while somebody can see it.
                while (true) { delay(60_000); tick++ }
            }
        }
        val language = LocalConfiguration.current.locales[0]
        val view by produceState<HomeView?>(null, tick, language) { value = withContext(Dispatchers.Default) { view() } }
        /** The first app in view, which stays in view when the number of apps on a page changes. */
        var first by rememberSaveable { mutableIntStateOf(0) }
        /** The open menu: [MENU_CHILD], [MENU_MORE] or none. */
        var menu by rememberSaveable { mutableStateOf("") }
        LaunchedEffect(pressed) { if (pressed > 0) { first = 0; menu = "" } }

        Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
            BoxWithConstraints(Modifier.fillMaxSize()) {
                Crossfade(maxHeight > maxWidth, animationSpec = tween(400), label = "background") { BrandScene(tall = it, quiet = true) }
            }
            BoxWithConstraints(Modifier.fillMaxSize().safeDrawingPadding()) {
                val text = LocalDensity.current.fontScale
                val layout = HomeLayout.of(maxWidth.value.toInt(), maxHeight.value.toInt(), text)
                val v = view ?: return@BoxWithConstraints
                val (shown, more) = HomeLayout.dock(v.buttons, layout.dockRoom)
                val dock = @Composable { m: Modifier -> if (shown.isNotEmpty()) Dock(shown, v, layout, m) { if (it == DockButton.MORE) menu = MENU_MORE else press(it) } }
                Row(Modifier.fillMaxSize().padding(horizontal = HomeLayout.EDGE.dp)) {
                    Column(Modifier.weight(1f).fillMaxHeight(), horizontalAlignment = Alignment.CenterHorizontally) {
                        Top(v, layout, Modifier.padding(top = HomeLayout.EDGE.dp).width(layout.gridWidth.dp).height(HomeLayout.topHeight(layout.dockAtSide, text).dp)) { menu = MENU_CHILD }
                        BoxWithConstraints(Modifier.weight(1f).fillMaxWidth().padding(top = if (layout.dockAtSide) 6.dp else 14.dp), contentAlignment = Alignment.TopCenter) {
                            if (v.apps.isEmpty() || v.lockout == Lockout.State.LOCKED) Empty(v) else Apps(v, layout, maxHeight, first, pressed) { first = it }
                        }
                        // The bar keeps its room without a button in it, so that the apps stay where they are.
                        if (!layout.dockAtSide) Box(Modifier.padding(bottom = HomeLayout.EDGE.dp).height(HomeLayout.dockHeight(text).dp)) { dock(Modifier) }
                    }
                    if (layout.dockAtSide) Box(Modifier.fillMaxHeight().padding(start = HomeLayout.EDGE.dp).width(HomeLayout.SIDE.dp), contentAlignment = Alignment.Center) { dock(Modifier.width(HomeLayout.SIDE.dp)) }
                }
                when (menu) {
                    MENU_CHILD -> ChildMenu(v) { menu = "" }
                    MENU_MORE -> if (more.isEmpty()) menu = "" else Menu(null, onClose = { menu = "" }) {
                        more.forEach { b -> MenuLine(stringResource(label(b)), icon(b)) { menu = ""; press(b) } }
                    }
                }
            }
        }
    }

    /** The child, and the time left. */
    @Composable
    private fun Top(v: HomeView, layout: HomeLayout, modifier: Modifier, onChild: () -> Unit) {
        val low = layout.dockAtSide
        Row(modifier, verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            val child = v.child
            val wide = layout.gridWidth >= 640
            Row(
                Modifier.then(if (wide) Modifier.weight(1f) else Modifier).clip(RoundedCornerShape(24.dp)).clickable(role = Role.Button, onClick = onChild).testTag("child"),
                verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                if (child != null) ChildAvatar(child, if (low) 40.dp else 48.dp)
                else Box(Modifier.size(if (low) 40.dp else 48.dp).clip(CircleShape).background(Glass), contentAlignment = Alignment.Center) { BrandLogo(26.dp) }
                if (wide) Text(if (child != null) stringResource(R.string.hi, child.name) else brandName(this@LauncherActivity), style = MaterialTheme.typography.headlineSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            Time(v, low, (if (wide) Modifier.width(400.dp) else Modifier.weight(1f)).fillMaxHeight())
        }
    }

    @Composable
    private fun Time(v: HomeView, low: Boolean, modifier: Modifier) {
        val p = v.policy
        val day = p?.slot?.takeUnless { it.extra }?.endsAt?.takeIf { Duration.between(p.now, it) < Duration.ofHours(20) }
        val until = day?.let { stringResource(R.string.until, clock(it)) }.orEmpty()
        val usedUp = p != null && (p.blockReason == BlockReason.TIME_UP || p.blockReason == BlockReason.DAILY_LIMIT)
        val bar = v.bar?.takeIf { p?.paused == false && (usedUp || p.blockReason == null) }
        val title = when {
            v.lockout == Lockout.State.LOCKED -> stringResource(R.string.locked)
            p == null -> stringResource(R.string.waiting_for_rules)
            p.paused -> stringResource(R.string.paused)
            v.child == null -> stringResource(if (app.enforcer.asksForChild) R.string.choose_who else R.string.nobody_signed_in)
            usedUp -> stringResource(R.string.home_used_up)
            p.blockReason != null -> stringResource(R.string.locked_now)
            bar != null -> stringResource(R.string.home_left, duration(bar.minutes * 60))
            else -> stringResource(R.string.no_limit_now)
        }
        val side = if (usedUp && v.bank >= 60) stringResource(R.string.home_banked, duration(v.bank)) else until
        Column(
            modifier.clip(RoundedCornerShape(16.dp)).background(Glass).clickable(role = Role.Button) { open(Page.HOME) }
                .semantics(mergeDescendants = true) { }.testTag("time").padding(horizontal = 14.dp, vertical = if (low) 6.dp else 11.dp),
            verticalArrangement = Arrangement.spacedBy(if (low) 4.dp else 8.dp, Alignment.CenterVertically),
        ) {
            // Where both don't fit, the time left is what counts.
            FlowRow(Modifier.fillMaxWidth(), itemVerticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween, maxLines = 1) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text(title, style = MaterialTheme.typography.bodyLarge.copy(fontSize = 15.sp, fontWeight = FontWeight.SemiBold), maxLines = if (bar == null && !low) 2 else 1, overflow = TextOverflow.Ellipsis)
                    if (bar != null && !usedUp && p!!.bankedSeconds > 0) PiggyBank(18.dp)
                }
                if (side.isNotEmpty()) Text(side, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
            }
            if (bar != null) Bar(bar, if (low) 12.dp else 16.dp)
        }
    }

    /** A bordered bar that empties as time is used; its last ten minutes are red. */
    @Composable
    private fun Bar(bar: TimeBar, height: Dp) {
        val share by animateFloatAsState(bar.share, tween(700), label = "time left")
        val fill = if (bar.low) Low else MaterialTheme.colorScheme.tertiary
        val border = MaterialTheme.colorScheme.onSurface.copy(alpha = if (bar.left == 0L) 0.7f else 1f)
        Spacer(
            Modifier.fillMaxWidth().height(height).testTag("bar").drawBehind {
                val line = 2.dp.toPx()
                drawRoundRect(border, Offset(line / 2, line / 2), Size(size.width - line, size.height - line), CornerRadius(size.height / 2), style = Stroke(line))
                val gap = line + 1.5.dp.toPx()
                val h = size.height - 2 * gap
                val w = (size.width - 2 * gap) * share
                // Never thinner than it is high, or its round ends would turn into a sliver.
                if (share > 0f) drawRoundRect(fill, Offset(if (layoutDirection == LayoutDirection.Rtl) size.width - gap - maxOf(w, h) else gap, gap), Size(maxOf(w, h), h), CornerRadius(h / 2))
            },
        )
    }

    @Composable
    private fun Empty(v: HomeView) {
        val ask = v.policy != null && v.child == null && app.enforcer.asksForChild && v.lockout == Lockout.State.NORMAL
        Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(16.dp, Alignment.CenterVertically)) {
            if (v.policy == null) Waiting(stringResource(R.string.waiting_for_rules))
            else {
                BrandLogo(64.dp)
                Text(stringResource(if (v.lockout == Lockout.State.LOCKED) R.string.notice_lockout else if (ask) R.string.choose_who else R.string.home_no_apps), Modifier.widthIn(max = 420.dp), textAlign = TextAlign.Center)
            }
            if (ask) Button(onClick = { ChildPickerActivity.show(this@LauncherActivity) }) { Text(stringResource(R.string.choose)) }
            else OutlinedButton(onClick = { open(Page.HOME) }) { Text(brandName(this@LauncherActivity)) }
        }
    }

    /** Pages of apps to swipe through. */
    @Composable
    private fun Apps(v: HomeView, layout: HomeLayout, height: Dp, first: Int, pressed: Int, onFirst: (Int) -> Unit) {
        val pages = layout.pages(v.apps.size)
        val apps by rememberUpdatedState(v.apps)
        val inView by rememberUpdatedState(first)
        val state = key(layout.perPage) { remember { PagerState(layout.pageOf(first).coerceIn(0, pages - 1)) { layout.pages(apps.size) } } }
        LaunchedEffect(state) {
            snapshotFlow { state.settledPage }.collect { if (it != layout.pageOf(inView)) onFirst(it * layout.perPage) }
        }
        LaunchedEffect(pressed) { if (pressed > 0) state.animateScrollToPage(0) }
        val dots = 20.dp // kept free with a single page too
        val cell = minOf((height - dots) / layout.rows, (HomeLayout.cellHeight(layout.icon, LocalDensity.current.fontScale) * 1.35f).dp)
        Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally) {
            HorizontalPager(state, Modifier.weight(1f).width(layout.gridWidth.dp).testTag("apps"), verticalAlignment = Alignment.Top) { page ->
                Column(Modifier.fillMaxSize()) {
                    v.apps.drop(page * layout.perPage).take(layout.perPage).chunked(layout.columns).forEach { row ->
                        Row(Modifier.fillMaxWidth().height(cell)) {
                            row.forEach { a -> key(a.component) { AppTile(a, layout.icon.dp, Modifier.width((layout.gridWidth.toFloat() / layout.columns).dp).fillMaxHeight()) { open(a, v.policy) } } }
                        }
                    }
                }
            }
            if (pages <= 1) Spacer(Modifier.height(dots)) else {
                val at = stringResource(R.string.home_page, state.currentPage + 1, pages)
                Row(Modifier.height(dots).clearAndSetSemantics { contentDescription = at }, horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                    repeat(pages) { Box(Modifier.size(8.dp).clip(CircleShape).background(MaterialTheme.colorScheme.onSurface.copy(alpha = if (it == state.currentPage) 1f else 0.35f))) }
                }
            }
        }
    }

    @Composable
    private fun AppTile(a: HomeApp, icon: Dp, modifier: Modifier, onClick: () -> Unit) {
        val closed = a.tile == Tile.CLOSED
        val said = if (closed) stringResource(R.string.home_closed, a.label) else a.label
        val picture by produceState(HomeApps.iconNow(a.component), a.component) { if (value == null) value = withContext(Dispatchers.IO) { HomeApps.icon(this@LauncherActivity, a.component) } }
        Column(
            modifier.clip(RoundedCornerShape(16.dp)).testTag(a.component.packageName).clickable(role = Role.Button, onClick = onClick).clearAndSetSemantics { contentDescription = said }.padding(top = 4.dp),
            horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            Box(Modifier.size(icon)) {
                val m = Modifier.fillMaxSize()
                picture?.let { Image(it, contentDescription = null, modifier = if (closed) m.alpha(0.45f) else m, colorFilter = if (closed) Grey else null) }
                    ?: Box(m.clip(RoundedCornerShape(16.dp)).background(Glass))
                if (closed) Box(
                    Modifier.align(Alignment.BottomEnd).size(icon * 0.36f).clip(CircleShape).background(MaterialTheme.colorScheme.onSurface),
                    contentAlignment = Alignment.Center,
                ) { Icon(painterResource(R.drawable.ic_home_lock), null, Modifier.size(icon * 0.24f), tint = MaterialTheme.colorScheme.background) }
            }
            Text(
                a.label, Modifier.fillMaxWidth().padding(horizontal = 2.dp).alpha(if (closed) 0.6f else 1f), textAlign = TextAlign.Center, maxLines = 2, overflow = TextOverflow.Ellipsis,
                style = MaterialTheme.typography.labelMedium.copy(fontSize = if (icon >= 60.dp) 14.sp else 12.sp, lineHeight = 16.sp, letterSpacing = 0.sp, shadow = Shadow(Color.Black.copy(alpha = 0.6f), blurRadius = 6f)),
                color = MaterialTheme.colorScheme.onBackground,
            )
        }
    }

    private fun label(b: DockButton) = when (b) {
        DockButton.CALL -> R.string.dock_call
        DockButton.SIGN_IN -> R.string.dock_sign_in
        DockButton.EARN -> R.string.dock_earn
        DockButton.ASK -> R.string.dock_ask
        DockButton.CHORES -> R.string.chores
        DockButton.GAMES -> R.string.dock_games
        DockButton.BANK -> R.string.dock_bank
        DockButton.SWITCH -> R.string.dock_switch
        DockButton.MORE -> R.string.dock_more
    }

    private fun icon(b: DockButton) = when (b) {
        DockButton.CALL -> R.drawable.ic_home_call
        DockButton.SIGN_IN -> R.drawable.ic_home_sign_in
        DockButton.EARN -> R.drawable.ic_home_earn
        DockButton.ASK -> R.drawable.ic_home_ask
        DockButton.CHORES -> R.drawable.ic_home_chores
        DockButton.GAMES -> R.drawable.ic_home_games
        DockButton.BANK -> R.drawable.ic_home_bank
        DockButton.SWITCH -> R.drawable.ic_home_people
        DockButton.MORE -> R.drawable.ic_home_more
    }

    /** The bar with the buttons: a row, or a column at the side of a low screen. */
    @Composable
    private fun Dock(buttons: List<DockButton>, v: HomeView, layout: HomeLayout, modifier: Modifier, onPress: (DockButton) -> Unit) {
        val text = LocalDensity.current.fontScale.coerceIn(1f, 1.3f)
        val shape = modifier.clip(RoundedCornerShape(20.dp)).background(Glass).testTag("dock")
        val button = @Composable { b: DockButton, m: Modifier ->
            // Free-time games use screen time like any app.
            val on = b != DockButton.GAMES || v.policy?.blockReason == null
            Column(
                m.clip(RoundedCornerShape(16.dp)).clickable(role = Role.Button) { onPress(b) }.alpha(if (on) 1f else 0.45f).testTag("dock-${b.name}"),
                horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(2.dp, Alignment.CenterVertically),
            ) {
                Box(Modifier.size(32.dp).then(if (b == DockButton.CALL) Modifier.clip(CircleShape).background(Call) else Modifier), contentAlignment = Alignment.Center) {
                    Icon(painterResource(icon(b)), null, Modifier.size(if (b == DockButton.CALL) 20.dp else 24.dp), tint = MaterialTheme.colorScheme.onSurface)
                }
                Text(stringResource(label(b)), style = MaterialTheme.typography.labelMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        if (layout.dockAtSide) Column(shape.padding(vertical = 4.dp)) { buttons.forEach { button(it, Modifier.fillMaxWidth().height((HomeLayout.BUTTON_HEIGHT * text).dp - 1.dp)) } }
        else BoxWithConstraints(Modifier.widthIn(max = layout.gridWidth.dp), contentAlignment = Alignment.BottomCenter) {
            val each = minOf(112.dp, (maxWidth - 8.dp) / buttons.size)
            Row(shape.height(HomeLayout.dockHeight(LocalDensity.current.fontScale).dp).padding(4.dp)) { buttons.forEach { button(it, Modifier.width(each).fillMaxHeight()) } }
        }
    }

    // --- Menus ---------------------------------------------------------------------------------------

    @Composable
    private fun ChildMenu(v: HomeView, onClose: () -> Unit) = Menu(v.child, onClose) {
        fun then(act: () -> Unit) = { onClose(); act() }
        if (app.enforcer.canSwitchChild && v.lockout == Lockout.State.NORMAL) MenuLine(stringResource(if (v.child == null) R.string.dock_sign_in else R.string.switch_child), R.drawable.ic_home_people, then { press(DockButton.SWITCH) })
        if (v.child?.flag("login.child_can_change", true) == true && app.enforcer.canSwitchChild) MenuLine(stringResource(R.string.my_sign_in), R.drawable.ic_home_sign_in, then { open(Page.SIGN_IN) })
        DeviceUsers.others(this@LauncherActivity).forEach { (name, go) -> MenuLine(stringResource(R.string.open_account, name), R.drawable.ic_home_people, then { runCatching(go).onFailure { DebugLog.w(TAG, "account", it) } }) }
        MenuLine(brandName(this@LauncherActivity), R.drawable.ic_notification, then { open(Page.HOME) })
        MenuLine(stringResource(R.string.admin), R.drawable.ic_home_lock, then { open(Page.PIN) })
    }

    @Composable
    private fun Menu(child: ChildRules?, onClose: () -> Unit, lines: @Composable () -> Unit) = Dialog(onDismissRequest = onClose) {
        Card(Modifier.widthIn(max = 360.dp).fillMaxWidth().testTag("menu")) {
            Column(Modifier.verticalScroll(rememberScrollState()).padding(vertical = 12.dp)) {
                if (child != null) Row(Modifier.padding(horizontal = 20.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    ChildAvatar(child, 44.dp)
                    Text(child.name, style = MaterialTheme.typography.titleLarge)
                }
                lines()
            }
        }
    }

    @Composable
    private fun MenuLine(name: String, icon: Int, onClick: () -> Unit) = Row(
        Modifier.fillMaxWidth().clickable(role = Role.Button, onClick = onClick).heightIn(min = 52.dp).padding(horizontal = 22.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Icon(painterResource(icon), null, Modifier.size(24.dp))
        Text(name, style = MaterialTheme.typography.bodyLarge)
    }

    companion object {
        private const val TAG = "HomeScreen"
        private const val MENU_CHILD = "child"
        private const val MENU_MORE = "more"
        /** Dark glass under text, so that it reads on every background, a family's own picture too. */
        private val Glass = Color(0xD9021412)
        private val Call = Color(0xFF2E9E5B)
        private val Low = Color(0xFFE5484D)
        private val Grey = ColorFilter.colorMatrix(ColorMatrix().apply { setToSaturation(0f) })

        /** The home screen is what the person looks at. */
        @Volatile var front = false
            private set
    }
}
