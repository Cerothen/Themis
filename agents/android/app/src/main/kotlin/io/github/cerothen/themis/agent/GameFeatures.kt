package io.github.cerothen.themis.agent

import android.Manifest
import android.app.Activity
import android.content.Intent
import android.content.pm.PackageManager
import android.hardware.camera2.CameraCharacteristics
import android.hardware.camera2.CameraManager
import android.os.Build
import android.os.Bundle
import android.speech.RecognitionListener
import android.speech.RecognizerIntent
import android.speech.SpeechRecognizer
import android.view.WindowManager
import io.github.cerothen.themis.domain.games.CustomPackage
import io.github.cerothen.themis.domain.games.GamePermission
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.floatOrNull
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/** Why a game's call was refused; [code] is what the game sees (docs/spec/game-packages.md). */
class GameRefusal(val code: String, message: String) : Exception(message) {
    companion object {
        const val NOT_ALLOWED = "NOT_ALLOWED"
        const val NOT_AVAILABLE = "NOT_AVAILABLE"
        const val FAILED = "FAILED"
    }
}

/**
 * What one running game may do beyond a web page: only the permissions a parent allowed, and only
 * while it is on the screen. [release] turns everything off again.
 */
class GameFeatures(
    private val activity: Activity,
    private val pkg: CustomPackage,
    private val tts: TtsSpeaker,
    /** Whether read-aloud is on for the child. */
    private val readAloud: Boolean,
    private val scope: CoroutineScope,
    /** Asks for one of the app's own Android permissions; true once it has it. */
    private val androidPermission: suspend (String) -> Boolean,
) {
    private val cameras get() = activity.getSystemService(CameraManager::class.java)
    private val torch: String? by lazy {
        runCatching { cameras.cameraIdList.firstOrNull { cameras.getCameraCharacteristics(it).get(CameraCharacteristics.FLASH_INFO_AVAILABLE) == true } }.getOrNull()
    }
    private var torchOn = false
    private var recognizer: SpeechRecognizer? = null

    /** The allowed permissions this device can honour, for MDMBridge.permissions. */
    fun available(): List<String> = pkg.permissions.filter {
        when (it) {
            GamePermission.SPEAK -> readAloud || pkg.requiresAudio
            GamePermission.LISTEN -> Build.VERSION.SDK_INT >= 31 && SpeechRecognizer.isOnDeviceRecognitionAvailable(activity)
            GamePermission.FLASHLIGHT -> torch != null
            GamePermission.CAMERA -> has(PackageManager.FEATURE_CAMERA_ANY)
            GamePermission.MICROPHONE -> has(PackageManager.FEATURE_MICROPHONE)
            GamePermission.LOCATION -> has(PackageManager.FEATURE_LOCATION)
            else -> true
        }
    }

    private fun has(feature: String) = activity.packageManager.hasSystemFeature(feature)

    /** Checks a permission and gets the Android one behind it, for the camera, microphone and location of the page. */
    suspend fun open(permission: String, android: String): Boolean = permission in available() && androidPermission(android)

    /** Runs one call of the game and gives [reply] the answer, or a [GameRefusal]. [word] hears each word read aloud. */
    fun request(name: String, args: JsonObject, word: (Int, Int) -> Unit, reply: (Result<JsonElement>) -> Unit) {
        scope.launch {
            reply(runCatching { run(name, args, word) }.onFailure { DebugLog.i(TAG, "${pkg.gameId}: $name refused: ${it.message}") })
        }
    }

    private suspend fun run(name: String, args: JsonObject, word: (Int, Int) -> Unit): JsonElement {
        fun arg(k: String) = args[k] as? JsonPrimitive
        if (name == "stopSpeaking") { tts.stop(); return JsonNull }
        if (name !in pkg.permissions) throw GameRefusal(GameRefusal.NOT_ALLOWED, "$name is not allowed for this game")
        if (name !in available()) throw GameRefusal(GameRefusal.NOT_AVAILABLE, "$name is not available here")
        when (name) {
            GamePermission.SPEAK -> suspendCancellableCoroutine { c ->
                tts.say(arg("text")?.content.orEmpty().take(2000), arg("rate")?.floatOrNull ?: 1f, { a, b -> scope.launch { word(a, b) } }) { if (c.isActive) c.resume(Unit) }
            }
            GamePermission.KEEP_AWAKE -> awake(arg("on")?.booleanOrNull == true)
            GamePermission.BRIGHTNESS -> bright(arg("level")?.floatOrNull?.coerceIn(0.01f, 1f))
            GamePermission.FLASHLIGHT -> torch(arg("on")?.booleanOrNull == true)
            GamePermission.LISTEN -> return buildJsonObject { put("text", JsonPrimitive(listen(arg("locale")?.content))) }
            else -> throw GameRefusal(GameRefusal.NOT_AVAILABLE, "$name has no call; use the web API")
        }
        return JsonNull
    }

    private fun awake(on: Boolean) {
        val f = WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON
        if (on) activity.window.addFlags(f) else activity.window.clearFlags(f)
    }

    private fun bright(level: Float?) {
        activity.window.attributes = activity.window.attributes.apply { screenBrightness = level ?: WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_NONE }
    }

    private fun torch(on: Boolean) {
        if (torchOn == on) return
        try { cameras.setTorchMode(torch!!, on) } catch (e: Exception) { throw GameRefusal(GameRefusal.FAILED, e.message ?: "flashlight") }
        torchOn = on
    }

    /** Listens once. Only the device's own recogniser is used, so nothing the child says leaves it. */
    private suspend fun listen(locale: String?): String {
        if (Build.VERSION.SDK_INT < 31) throw GameRefusal(GameRefusal.NOT_AVAILABLE, "needs Android 12")
        if (!androidPermission(Manifest.permission.RECORD_AUDIO)) throw GameRefusal(GameRefusal.NOT_AVAILABLE, "no access to the microphone")
        recognizer?.destroy()
        val r = SpeechRecognizer.createOnDeviceSpeechRecognizer(activity).also { recognizer = it }
        return suspendCancellableCoroutine { c ->
            r.setRecognitionListener(object : RecognitionListener {
                override fun onResults(results: Bundle) { if (c.isActive) c.resume(results.getStringArrayList(SpeechRecognizer.RESULTS_RECOGNITION)?.firstOrNull().orEmpty()) }
                override fun onError(error: Int) {
                    if (!c.isActive) return
                    if (error == SpeechRecognizer.ERROR_NO_MATCH || error == SpeechRecognizer.ERROR_SPEECH_TIMEOUT) c.resume("")
                    else c.resumeWithException(GameRefusal(GameRefusal.FAILED, "speech recogniser error $error"))
                }
                override fun onReadyForSpeech(params: Bundle?) {}
                override fun onBeginningOfSpeech() {}
                override fun onRmsChanged(rmsdB: Float) {}
                override fun onBufferReceived(buffer: ByteArray?) {}
                override fun onEndOfSpeech() {}
                override fun onPartialResults(partialResults: Bundle?) {}
                override fun onEvent(eventType: Int, params: Bundle?) {}
            })
            r.startListening(
                Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH).putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM)
                    .apply { locale?.let { putExtra(RecognizerIntent.EXTRA_LANGUAGE, it) } },
            )
            c.invokeOnCancellation { r.cancel() }
        }
    }

    /** Turns off whatever the game turned on. */
    fun release() {
        recognizer?.destroy()
        recognizer = null
        runCatching { torch(false) }
        awake(false)
        bright(null)
        tts.stop()
    }

    private companion object { const val TAG = "CustomGames" }
}
