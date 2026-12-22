package io.github.cerothen.themis.agent

import android.Manifest
import android.annotation.SuppressLint
import android.content.Context
import android.os.Handler
import android.os.Looper
import android.webkit.CookieManager
import android.webkit.GeolocationPermissions
import android.webkit.JavascriptInterface
import android.webkit.PermissionRequest
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import androidx.compose.runtime.Composable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.viewinterop.AndroidView
import androidx.webkit.ServiceWorkerClientCompat
import androidx.webkit.ServiceWorkerControllerCompat
import androidx.webkit.WebViewAssetLoader
import androidx.webkit.WebViewClientCompat
import androidx.webkit.WebViewFeature
import io.github.cerothen.themis.domain.games.CustomPackage
import io.github.cerothen.themis.domain.games.GamePermission
import io.github.cerothen.themis.domain.games.PackageException
import io.github.cerothen.themis.domain.games.TarPackage
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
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
        DebugLog.i(TAG, "sync: ${pkgs.size} package(s) in rules: ${pkgs.joinToString { "${it.gameId} ${it.version}" }}")
        for (p in pkgs) {
            val key = "${p.gameId} ${p.version}"
            if (!safe(p)) { SyncStatus.downloads[key] = "Failed: unsafe id or version"; DebugLog.w(TAG, "$key: unsafe id or version"); continue }
            if (ready(ctx, p)) { SyncStatus.downloads[key] = "Ready"; continue }
            SyncStatus.downloads[key] = "Downloading"
            DebugLog.i(TAG, "$key: downloading, expect hash ${p.packageHash}")
            runCatching { install(ctx, client, p) }
                .onSuccess { SyncStatus.downloads[key] = "Ready"; DebugLog.i(TAG, "$key: installed") }
                .onFailure { e ->
                    failed = e
                    SyncStatus.downloads[key] = "Failed: ${e.message ?: e.javaClass.simpleName}"
                    DebugLog.e(TAG, "$key: install failed", e)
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
        val got = TarPackage.sha256(bytes)
        DebugLog.i(TAG, "${p.gameId} ${p.version}: downloaded ${bytes.size} bytes, hash $got")
        if (got != p.packageHash) throw PackageException("hash mismatch for ${p.gameId} ${p.version}: got $got")
        val files = TarPackage.unpack(bytes)
        DebugLog.i(TAG, "${p.gameId} ${p.version}: ${files.size} file(s): ${files.take(30).map { it.first }.joinToString()}")
        if (files.none { it.first == "index.html" }) DebugLog.w(TAG, "${p.gameId} ${p.version}: no index.html at the package root")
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

/** What a game can ask of the host (spec 1.x and 2.0). Called on the main thread. */
interface GameHost {
    fun ready()
    fun submit(passed: Boolean, result: String)
    fun skip()
    /** A call that waits for an answer: speak, listen, flashlight and so on. */
    fun request(name: String, args: JsonObject, word: (Int, Int) -> Unit, reply: (Result<JsonElement>) -> Unit)
    fun save(state: String) {}
    fun progress(data: String) {}
    fun haptic(style: String) {}
    /** [crash]: it broke down by itself, rather than told about a problem. */
    fun error(message: String, fatal: Boolean, crash: Boolean) {}
}

/**
 * The app's side of shared/games/host.js: the script turns every MDMBridge call and MDM_* message
 * into one JSON message for [post]. Calls arrive on a WebView thread and are handed to the main thread.
 */
class GameBridge(private val controller: GameController, private val host: GameHost) {
    private val main = Handler(Looper.getMainLooper())

    @JavascriptInterface fun post(json: String?) {
        val m = runCatching { kotlinx.serialization.json.Json.parseToJsonElement((json ?: "").take(200_000)) as? JsonObject }.getOrNull()
        if (m == null) { DebugLog.w(TAG, "bridge: unreadable message ${(json ?: "null").take(300)}"); return }
        val type = (m["type"] as? JsonPrimitive)?.content
        if (type != "progress" && type != "save") DebugLog.i(TAG, "bridge: ${(json ?: "").take(500)}")
        fun str(k: String) = (m[k] as? JsonPrimitive)?.content ?: ""
        fun bool(k: String) = str(k) == "true"
        main.post {
            when (str("type")) {
                "ready" -> host.ready()
                "submit" -> host.submit(bool("passed"), str("result").take(65536))
                "skip" -> host.skip()
                "speak" -> ask(str("id"), "speak", JsonObject(listOf("text", "rate").mapNotNull { k -> m[k]?.let { k to it } }.toMap()))
                "request" -> ask(str("id"), str("name"), m["args"] as? JsonObject ?: JsonObject(emptyMap()))
                "save" -> str("state").takeIf { it.length <= 65536 }?.let(host::save)
                "progress" -> host.progress(str("data").take(4096))
                "haptic" -> host.haptic(str("style"))
                "error" -> host.error(str("message").take(500), bool("fatal"), bool("crash"))
            }
        }
    }

    private fun ask(id: String, name: String, args: JsonObject) = host.request(name, args, { a, b -> controller.word(id, a, b) }) { controller.reply(id, it) }
}

/**
 * The Chrome version the web view is made from, which decides which games run here. It is asked for
 * once per web view version: asking loads all of it.
 */
object WebEngine {
    private val chromeRe = Regex("Chrome/(\\d+)")

    fun version(ctx: Context): Int = runCatching {
        val p = androidx.webkit.WebViewCompat.getCurrentWebViewPackage(ctx) ?: return 0
        val prefs = ctx.getSharedPreferences("web_engine", Context.MODE_PRIVATE)
        val key = "${p.packageName} ${p.versionName}"
        if (prefs.getString("for", null) == key) return prefs.getInt("chrome", 0)
        // The package's own version number isn't always Chrome's: some makers count their own.
        val v = chromeRe.find(android.webkit.WebSettings.getDefaultUserAgent(ctx))?.groupValues?.get(1)?.toIntOrNull() ?: 0
        prefs.edit().putString("for", key).putInt("chrome", v).apply()
        DebugLog.i(TAG, "web view $key, Chrome $v")
        v
    }.getOrDefault(0)
}

/** Sends the host's commands to a running game (MDM_PAUSE, MDM_RESUME, MDM_MUTE, MDM_DESTROY). */
class GameController {
    internal var view: WebView? = null
    var muted = false
        set(v) { field = v; send("""{"type":"MDM_MUTE","muted":$v}""") }

    /** The voice reached a word of what the game asked it to read. */
    fun word(id: String, start: Int, end: Int) { id.toLongOrNull()?.let { send("""{"type":"MDM_WORD","id":$it,"start":$start,"end":$end}""") } }

    /** Answers a call of the game. */
    fun reply(id: String, r: Result<JsonElement>) {
        val e = r.exceptionOrNull()
        send(buildJsonObject {
            put("type", JsonPrimitive("MDM_REPLY"))
            put("id", JsonPrimitive(id.toLongOrNull()))
            put("ok", JsonPrimitive(e == null))
            if (e == null) put("value", r.getOrThrow())
            else {
                put("code", JsonPrimitive((e as? GameRefusal)?.code ?: GameRefusal.FAILED))
                put("message", JsonPrimitive(e.message))
            }
        }.toString())
    }

    fun pause() = send("""{"type":"MDM_PAUSE"}""")
    fun resume() = send("""{"type":"MDM_RESUME"}""")
    fun destroy() = send("""{"type":"MDM_DESTROY"}""")
    private fun send(cmd: String) { view?.evaluateJavascript("window.__themisHost&&window.__themisHost.send($cmd)", null) }
}

private const val TAG = "CustomGames"
private const val HOST_SCRIPT = "__themis_host.js"
private val headRe = Regex("<head[^>]*>", RegexOption.IGNORE_CASE)

private fun blocked(code: Int) = WebResourceResponse("text/plain", "utf-8", code, if (code == 403) "Blocked" else "Not found", emptyMap(), ByteArrayInputStream(ByteArray(0)))

/** A service worker would outlive the game and load past shouldInterceptRequest: give them no network. */
private fun noServiceWorkers() {
    if (!WebViewFeature.isFeatureSupported(WebViewFeature.SERVICE_WORKER_BASIC_USAGE)) return
    ServiceWorkerControllerCompat.getInstance().setServiceWorkerClient(object : ServiceWorkerClientCompat() {
        override fun shouldInterceptRequest(request: WebResourceRequest) = blocked(403)
    })
}

/**
 * Runs a game in a sandbox: its files come from the unpacked package through WebViewAssetLoader, at
 * an address of its own ([CustomPackage.origin]), so its storage is too. Every host a parent didn't
 * allow is dropped, both here and by the CSP on every response, and camera, microphone and location
 * answer only through [features]. index.html gets shared/games/host.js first, which gives the game window.MDMBridge.
 * [config] is the JSON passed to window.MDM.init.
 */
@SuppressLint("SetJavaScriptEnabled")
@Composable
fun CustomGameView(pkg: CustomPackage, childId: String, config: String, bridge: GameBridge, controller: GameController, features: GameFeatures, modifier: Modifier = Modifier) {
    val scope = rememberCoroutineScope()
    AndroidView(
        modifier = modifier,
        factory = { ctx ->
            val host = pkg.origin(childId)
            val csp = pkg.csp()
            noServiceWorkers()
            val dir = CustomGameFiles.dir(ctx, pkg)
            val loader = WebViewAssetLoader.Builder().setDomain(host)
                .addPathHandler("/", WebViewAssetLoader.InternalStoragePathHandler(ctx, dir)).build()
            val hostJs by lazy { ctx.assets.open("host.js").use { it.readBytes() } }
            WebView(ctx).apply {
                // Compose gives an AndroidView WRAP_CONTENT layout params, and a WebView sized that way
                // reports 100vh as 0 (its height would depend on its content). MATCH_PARENT fixes vh.
                layoutParams = android.view.ViewGroup.LayoutParams(android.view.ViewGroup.LayoutParams.MATCH_PARENT, android.view.ViewGroup.LayoutParams.MATCH_PARENT)
                settings.apply {
                    javaScriptEnabled = true
                    allowFileAccess = false
                    allowContentAccess = false
                    setGeolocationEnabled(GamePermission.LOCATION in pkg.permissions)
                    blockNetworkLoads = pkg.hosts.isEmpty()
                    javaScriptCanOpenWindowsAutomatically = false
                    setSupportMultipleWindows(false)
                    domStorageEnabled = true
                    cacheMode = WebSettings.LOAD_NO_CACHE
                    mediaPlaybackRequiresUserGesture = false
                    setSupportZoom(false)
                    // Games lay themselves out for one screen; the system font size would push them off it.
                    textZoom = 100
                    builtInZoomControls = false
                }
                CookieManager.getInstance().setAcceptThirdPartyCookies(this, false)
                webChromeClient = object : WebChromeClient() {
                    override fun onPermissionRequest(request: PermissionRequest) {
                        scope.launch {
                            val ok = request.resources.filter {
                                when (it) {
                                    PermissionRequest.RESOURCE_VIDEO_CAPTURE -> features.open(GamePermission.CAMERA, Manifest.permission.CAMERA)
                                    PermissionRequest.RESOURCE_AUDIO_CAPTURE -> features.open(GamePermission.MICROPHONE, Manifest.permission.RECORD_AUDIO)
                                    else -> false
                                }
                            }
                            DebugLog.i(TAG, "${pkg.gameId} asks for ${request.resources.joinToString()}: ${ok.size} allowed")
                            if (ok.size == request.resources.size) request.grant(ok.toTypedArray()) else request.deny()
                        }
                    }

                    override fun onGeolocationPermissionsShowPrompt(origin: String, callback: GeolocationPermissions.Callback) {
                        scope.launch { callback.invoke(origin, features.open(GamePermission.LOCATION, Manifest.permission.ACCESS_FINE_LOCATION), false) }
                    }

                    override fun onConsoleMessage(m: android.webkit.ConsoleMessage): Boolean {
                        val line = "console ${m.messageLevel()}: ${m.message()} (${m.sourceId()?.substringAfterLast('/')}:${m.lineNumber()})"
                        if (m.messageLevel() == android.webkit.ConsoleMessage.MessageLevel.ERROR) DebugLog.e(TAG, line) else DebugLog.i(TAG, line)
                        return true
                    }
                }
                webViewClient = object : WebViewClientCompat() {
                    override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? {
                        val url = request.url
                        if (url.scheme != "https" || url.host != host) {
                            if (url.scheme == "https" && pkg.reaches(url.host.orEmpty())) return null
                            DebugLog.w(TAG, "blocked: $url")
                            return blocked(403)
                        }
                        val rel = url.path.orEmpty().removePrefix("/")
                        val headers = mapOf("Content-Security-Policy" to csp, "X-Content-Type-Options" to "nosniff")
                        if (rel == HOST_SCRIPT) return WebResourceResponse("text/javascript", "utf-8", 200, "OK", headers, ByteArrayInputStream(hostJs))
                        if (rel == "index.html") {
                            val f = File(dir, "index.html")
                            if (!f.isFile) { DebugLog.e(TAG, "index.html missing in ${dir.path}: ${dir.list()?.joinToString()}"); return blocked(404) }
                            val html = f.readText()
                            val tag = "<script src=\"$HOST_SCRIPT\"></script>"
                            val out = headRe.find(html)?.let { html.substring(0, it.range.last + 1) + tag + html.substring(it.range.last + 1) } ?: (tag + html)
                            return WebResourceResponse("text/html", "utf-8", 200, "OK", headers, ByteArrayInputStream(out.toByteArray()))
                        }
                        val r = loader.shouldInterceptRequest(url) ?: run {
                            if (rel != "favicon.ico") DebugLog.w(TAG, "not found in the package: $rel")
                            return blocked(404)
                        }
                        r.responseHeaders = (r.responseHeaders ?: emptyMap()) + headers
                        return r
                    }

                    override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest) = true

                    // A crashed or killed renderer must not take the app down; the child can skip or retry.
                    override fun onReceivedError(view: WebView, request: WebResourceRequest, error: androidx.webkit.WebResourceErrorCompat) {
                        val what = if (WebViewFeature.isFeatureSupported(WebViewFeature.WEB_RESOURCE_ERROR_GET_DESCRIPTION)) error.description else "?"
                        DebugLog.e(TAG, "load error ${request.url}: $what")
                    }

                    override fun onReceivedHttpError(view: WebView, request: WebResourceRequest, response: WebResourceResponse) {
                        if (request.url.path != "/favicon.ico") DebugLog.w(TAG, "HTTP ${response.statusCode} for ${request.url}")
                    }

                    override fun onRenderProcessGone(view: WebView, detail: android.webkit.RenderProcessGoneDetail): Boolean {
                        DebugLog.e(TAG, "renderer gone, crashed=${detail.didCrash()}")
                        (view.parent as? android.view.ViewGroup)?.removeView(view)
                        if (controller.view === view) controller.view = null
                        view.destroy()
                        bridge.post("""{"type":"error","message":"The game stopped unexpectedly","fatal":true,"crash":true}""")
                        return true
                    }

                    override fun onPageFinished(view: WebView, url: String) {
                        DebugLog.i(TAG, "page finished $url, starting the game")
                        DebugLog.i(TAG, "view ${view.width}x${view.height} px")
                        view.evaluateJavascript("window.__themisHost&&window.__themisHost.start($config)", null)
                        if (controller.muted) controller.muted = true
                    }
                }
                if (WebViewFeature.isFeatureSupported(WebViewFeature.WEB_VIEW_RENDERER_CLIENT_BASIC_USAGE)) {
                    androidx.webkit.WebViewCompat.setWebViewRenderProcessClient(this, object : androidx.webkit.WebViewRenderProcessClient() {
                        override fun onRenderProcessUnresponsive(view: WebView, renderer: androidx.webkit.WebViewRenderProcess?) {
                            bridge.post("""{"type":"error","message":"The game doesn't answer","fatal":false,"crash":true}""")
                        }
                        override fun onRenderProcessResponsive(view: WebView, renderer: androidx.webkit.WebViewRenderProcess?) {}
                    })
                }
                addJavascriptInterface(bridge, "__themisNative")
                controller.view = this
                DebugLog.i(TAG, "loading ${pkg.gameId} ${pkg.version} from ${dir.path} (WebView ${androidx.webkit.WebViewCompat.getCurrentWebViewPackage(ctx)?.versionName})")
                // Load only once the view has a size: a page loaded into an unlaid-out WebView keeps
                // 100vh at 0, so games built on it lay out with no height.
                val url = "https://$host/index.html"
                if (width > 0 && height > 0) loadUrl(url)
                else addOnLayoutChangeListener(object : android.view.View.OnLayoutChangeListener {
                    override fun onLayoutChange(v: android.view.View, l: Int, t: Int, r: Int, b: Int, ol: Int, ot: Int, or: Int, ob: Int) {
                        if (r - l <= 0 || b - t <= 0) return
                        v.removeOnLayoutChangeListener(this)
                        DebugLog.i(TAG, "laid out ${r - l}x${b - t} px, loading")
                        (v as WebView).loadUrl(url)
                    }
                })
            }
        },
        onRelease = {
            controller.destroy()
            if (controller.view === it) controller.view = null
            it.removeJavascriptInterface("__themisNative")
            it.destroy()
        },
    )
}
