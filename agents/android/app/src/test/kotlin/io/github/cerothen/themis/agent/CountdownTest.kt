package io.github.cerothen.themis.agent

import android.graphics.Bitmap
import android.graphics.Canvas
import android.view.MotionEvent
import android.view.View
import android.view.WindowManager
import io.github.cerothen.themis.domain.CountdownLook
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import org.robolectric.annotation.ConscryptMode
import org.robolectric.annotation.GraphicsMode
import org.robolectric.shadow.api.Shadow
import org.robolectric.shadows.ShadowLooper
import org.robolectric.shadows.ShadowWindowManagerImpl
import java.io.File
import java.util.concurrent.TimeUnit

/** The bar with the last minutes. It draws into build/screens. */
@ConscryptMode(ConscryptMode.Mode.OFF)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], application = AgentApp::class, qualifiers = "w800dp-h1280dp-xhdpi")
class CountdownTest {
    private val app get() = RuntimeEnvironment.getApplication() as AgentApp
    private val service by lazy { Robolectric.buildService(BlockerAccessibilityService::class.java).create().get() }
    private val look = CountdownLook(300_000, 60_000)

    @Before
    fun setUp() {
        FakeKeystore.install()
        app.store.clear()
    }

    private fun bars(): List<View> =
        Shadow.extract<ShadowWindowManagerImpl>(service.getSystemService(WindowManager::class.java)).views.filter { it.javaClass.name.contains("CountdownBar") }

    private fun show(seconds: Long, runs: Boolean = true): View {
        service.countdown.show(CountdownBar.Left(look, seconds, runs))
        ShadowLooper.idleMainLooper()
        return bars().single()
    }

    private fun picture(v: View, name: String? = null): Bitmap {
        val p = v.layoutParams
        v.layout(0, 0, p.width, p.height)
        val b = Bitmap.createBitmap(p.width, p.height, Bitmap.Config.ARGB_8888).also { v.draw(Canvas(it)) }
        if (name != null) File("build/screens").apply { mkdirs() }.resolve("$name.png").outputStream().use { b.compress(Bitmap.CompressFormat.PNG, 100, it) }
        return b
    }

    @Test
    fun `it comes, counts by itself and goes`() {
        val first = picture(show(290), "countdown-1")
        val x = first.width / 8
        val y = first.height / 2
        assertEquals(look.color(290_000, true), first.getPixel(x, y))
        ShadowLooper.idleMainLooper(140, TimeUnit.SECONDS)
        val later = picture(bars().single(), "countdown-2")
        assertNotEquals("the end of the bar is empty", first.getPixel(first.width * 3 / 4, y), later.getPixel(first.width * 3 / 4, y))
        picture(show(200, runs = false), "countdown-3")
        val held = picture(show(45, runs = false), "countdown-4")
        ShadowLooper.idleMainLooper(10, TimeUnit.SECONDS)
        assertTrue("time that stands still looks the same", held.sameAs(picture(bars().single())))
        val on = picture(show(45), "countdown-5")
        ShadowLooper.idleMainLooper(500, TimeUnit.MILLISECONDS)
        assertNotEquals("it flashes", on.getPixel(on.width * 3 / 4, y), picture(bars().single(), "countdown-6").getPixel(on.width * 3 / 4, y))
        service.countdown.show(null)
        ShadowLooper.idleMainLooper()
        assertEquals(emptyList<View>(), bars())
    }

    @Test
    fun `it stays where it was dragged`() {
        val v = show(200)
        val p = v.layoutParams as WindowManager.LayoutParams
        assertEquals("in the middle at first", (1600 - p.width) / 2, p.x)
        val (x, y) = p.x to p.y
        fun touch(action: Int, dx: Int, dy: Int) = MotionEvent.obtain(0, 0, action, x + 50f + dx, y + 20f + dy, 0).let { v.dispatchTouchEvent(it); it.recycle() }
        touch(MotionEvent.ACTION_DOWN, 0, 0)
        touch(MotionEvent.ACTION_MOVE, -200, 900)
        touch(MotionEvent.ACTION_UP, -200, 900)
        assertEquals(x - 200 to y + 900, p.x to p.y)
        service.countdown.show(null)
        val again = show(100).layoutParams as WindowManager.LayoutParams
        assertTrue(kotlin.math.abs(again.x - (x - 200)) <= 1 && kotlin.math.abs(again.y - (y + 900)) <= 1)
    }
}
