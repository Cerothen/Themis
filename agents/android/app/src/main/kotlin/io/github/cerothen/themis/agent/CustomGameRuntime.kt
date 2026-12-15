package io.github.cerothen.themis.agent

import android.annotation.SuppressLint
import android.content.Context
import android.os.Handler
import android.os.Looper
import android.webkit.JavascriptInterface
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.viewinterop.AndroidView
import androidx.webkit.WebViewAssetLoader
import androidx.webkit.WebViewClientCompat
import io.github.cerothen.themis.domain.games.CustomPackage
import io.github.cerothen.themis.domain.games.PackageException
import io.github.cerothen.themis.domain.games.TarPackage
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.ByteArrayInputStream
import java.io.File

/** Custom game packages on disk: filesDir/custom_games/<id>/<version>/. See docs/spec/custom-games.md. */
object CustomGameFiles {
    private val idRe = Regex("^[a-z0-9]+(-[a-z0-9]+)*$")
    private val versionRe = Regex("^[0-9A-Za-z][0-9A-Za-z.+-]{0,31}$")
    private const val HASH_FILE = ".package_hash"

    private fun root(ctx: Context) = File(ctx.filesDir, "custom_games")
    fun dir(ctx: Context, p: CustomPackage) = File(root(ctx), "${p.gameId}/${p.version}")
    private fun safe(p: CustomPackage) = idRe.matches(p.gameId) && p.gameId.length <= 64 && versionRe.matches(p.version)

    /** Whether the package is unpacked and matches its hash. */
    fun ready(ctx: Context, p: CustomPackage) = safe(p) && File(dir(ctx, p), HASH_FILE).let { it.isFile && it.readText() == p.packageHash }

    /** Downloads missing packages, checks and unpacks them, and removes versions no longer listed. */
    suspend fun sync(ctx: Context, client: ServerClient, pkgs: List<CustomPackage>) = withContext(Dispatchers.IO) {
        var failed: Throwable? = null
        for (p in pkgs) {
            val key = "${p.gameId} ${p.version}"
            if (!safe(p)) { SyncStatus.downloads[key] = "Failed: unsafe id or version"; continue }
            if (ready(ctx, p)) { SyncStatus.downloads[key] = "Ready"; continue }
            SyncStatus.downloads[key] = "Downloading"
            runCatching { install(ctx, client, p) }
                .onSuccess { SyncStatus.downloads[key] = "Ready" }
                .onFailure { e ->
                    failed = e
                    SyncStatus.downloads[key] = "Failed: ${e.message ?: e.javaClass.simpleName}"
                    android.util.Log.w("CustomGames", "install $key", e)
                }
        }
        SyncStatus.downloads.keys.retainAll(pkgs.map { "${it.gameId} ${it.version}" }.toSet())
        val keep = pkgs.filter { safe(it) }.map { dir(ctx, it).canonicalPath }.toSet()
        root(ctx).listFiles()?.forEach { g ->
            g.listFiles()?.forEach { v -> if (v.canonicalPath !in keep) v.deleteRecursively() }
            if (g.list().isNullOrEmpty()) g.delete()
        }
        failed?.let { throw it }
    }

    private suspend fun install(ctx: Context, client: ServerClient, p: CustomPackage) {
        val tmp = File(ctx.cacheDir, "custom_game.tar")
        client.downloadCustomGame(p.gameId, p.version, tmp)
        val bytes = tmp.readBytes().also { tmp.delete() }
        if (TarPackage.sha256(bytes) != p.packageHash) throw PackageException("hash mismatch for ${p.gameId} ${p.version}")
        val files = TarPackage.unpack(bytes)
        val staging = File(root(ctx), ".staging").apply { deleteRecursively(); mkdirs() }
        val base = staging.canonicalPath + File.separator
        for ((name, data) in files) {
            val f = File(staging, name)
            if (!f.canonicalPath.startsWith(base)) throw PackageException("unsafe path $name")
            f.parentFile?.mkdirs()
            f.writeBytes(data)
        }
        File(staging, HASH_FILE).writeText(p.packageHash)
        val dest = dir(ctx, p)
        dest.deleteRecursively()
        dest.parentFile?.mkdirs()
        if (!staging.renameTo(dest)) throw PackageException("could not move ${p.gameId} into place")
    }
}

/** What a game may call, as window.MDMBridge. Calls arrive on a WebView thread and are handed to the main thread. */
class GameBridge(
    private val ready: () -> Unit,
    private val say: (String) -> Unit,
    private val submit: (Boolean, String) -> Unit,
    private val skip: () -> Unit,
) {
    private val main = Handler(Looper.getMainLooper())

    @JavascriptInterface fun onReady() { main.post(ready) }

    @JavascriptInterface fun speak(text: String?) { text?.take(2000)?.let { t -> main.post { say(t) } } }

    @JavascriptInterface fun submitAnswer(passed: Boolean, replayStateJson: String?) {
        val state = (replayStateJson ?: "").take(65536)
        main.post { submit(passed, state) }
    }

    @JavascriptInterface fun requestSkip() { main.post(skip) }
}

private const val HOST = "appassets.androidplatform.net"
private const val ORIGIN = "https://$HOST"
private const val CSP = "default-src 'self' $ORIGIN; img-src 'self' $ORIGIN data:; media-src 'self' $ORIGIN; script-src 'self' $ORIGIN; " +
    "style-src 'self' $ORIGIN 'unsafe-inline'; font-src 'self' $ORIGIN; connect-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'"

private fun blocked(code: Int) = WebResourceResponse("text/plain", "utf-8", code, if (code == 403) "Blocked" else "Not found", emptyMap(), ByteArrayInputStream(ByteArray(0)))

/**
 * Runs a custom game offline: assets only from the unpacked package through WebViewAssetLoader,
 * every other host dropped, a strict CSP on every response, no file, content or location access.
 * [config] is the JSON passed to window.MDM.init.
 */
@SuppressLint("SetJavaScriptEnabled")
@Composable
fun CustomGameView(pkg: CustomPackage, config: String, bridge: GameBridge, modifier: Modifier = Modifier) {
    AndroidView(
        modifier = modifier,
        factory = { ctx ->
            val prefix = "/games/${pkg.gameId}/${pkg.version}/"
            val loader = WebViewAssetLoader.Builder().setDomain(HOST)
                .addPathHandler(prefix, WebViewAssetLoader.InternalStoragePathHandler(ctx, CustomGameFiles.dir(ctx, pkg))).build()
            WebView(ctx).apply {
                settings.apply {
                    javaScriptEnabled = true
                    allowFileAccess = false
                    allowContentAccess = false
                    setGeolocationEnabled(false)
                    javaScriptCanOpenWindowsAutomatically = false
                    setSupportMultipleWindows(false)
                    domStorageEnabled = false
                    cacheMode = WebSettings.LOAD_NO_CACHE
                    mediaPlaybackRequiresUserGesture = false
                    setSupportZoom(false)
                }
                isVerticalScrollBarEnabled = pkg.viewportPolicy != "SINGLE_SCREEN_LOCKED"
                webChromeClient = WebChromeClient() // denies permission and location prompts by default
                webViewClient = object : WebViewClientCompat() {
                    override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse {
                        val url = request.url
                        if (url.scheme != "https" || url.host != HOST || url.path?.startsWith(prefix) != true) return blocked(403)
                        val r = loader.shouldInterceptRequest(url) ?: return blocked(404)
                        r.responseHeaders = (r.responseHeaders ?: emptyMap()) + mapOf("Content-Security-Policy" to CSP, "X-Content-Type-Options" to "nosniff")
                        return r
                    }

                    override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest) = true

                    // A crashed or killed renderer must not take the app down; the child can skip or reopen.
                    override fun onRenderProcessGone(view: WebView, detail: android.webkit.RenderProcessGoneDetail): Boolean {
                        (view.parent as? android.view.ViewGroup)?.removeView(view)
                        view.destroy()
                        return true
                    }

                    override fun onPageFinished(view: WebView, url: String) {
                        view.evaluateJavascript(
                            "(function(c){var n=0;(function go(){if(window.MDM&&typeof window.MDM.init==='function'){window.MDM.init(c)}" +
                                "else if(++n<100){setTimeout(go,50)}})()})($config)",
                            null,
                        )
                    }
                }
                addJavascriptInterface(bridge, "MDMBridge")
                loadUrl("$ORIGIN${prefix}index.html")
            }
        },
        onRelease = { it.removeJavascriptInterface("MDMBridge"); it.destroy() },
    )
}
