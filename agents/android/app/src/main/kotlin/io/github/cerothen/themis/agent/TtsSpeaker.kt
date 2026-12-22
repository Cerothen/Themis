package io.github.cerothen.themis.agent

import android.content.Context
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import java.util.Locale

/**
 * Offline text to speech for the earning games: Android's on-device engine, Canadian English.
 * [ready] is Compose state, so a speaker button enables itself once the engine is up. Maths
 * symbols are spoken as words. Call [shutdown] when the screen goes away.
 */
class TtsSpeaker(ctx: Context, onReady: () -> Unit = {}) {
    var ready by mutableStateOf(false)
        private set
    private var tts: TextToSpeech? = null

    init {
        tts = TextToSpeech(ctx.applicationContext) { status ->
            ready = status == TextToSpeech.SUCCESS
            if (ready) {
                tts?.language = Locale.CANADA
                tts?.setOnUtteranceProgressListener(object : UtteranceProgressListener() {
                    override fun onStart(id: String?) {}
                    override fun onDone(id: String?) = finished(id)
                    override fun onStop(id: String?, interrupted: Boolean) = finished(id)
                    @Deprecated("Deprecated in Java") override fun onError(id: String?) = finished(id)
                })
                onReady()
            }
        }
    }

    private val waiting = java.util.concurrent.ConcurrentHashMap<String, () -> Unit>()
    private var count = 0

    private fun finished(id: String?) { id?.let(waiting::remove)?.invoke() }

    /** Says [text] as written (a spelling word). [done] is called once it was said, stopped or can't be. */
    fun say(text: String, done: () -> Unit = {}) {
        val id = "say${++count}"
        waiting[id] = done
        if (!ready || tts?.speak(text, TextToSpeech.QUEUE_FLUSH, null, id) != TextToSpeech.SUCCESS) finished(id)
    }

    fun stop() { tts?.stop() }

    /** Reads a question; symbols become words so maths sounds right. */
    fun read(text: String, done: () -> Unit = {}) = say(spoken(text), done)

    fun shutdown() {
        tts?.shutdown()
        tts = null
        ready = false
    }

    companion object {
        fun spoken(text: String) = text.replace("×", " times ").replace("÷", " divided by ").replace("−", " minus ").replace("+", " plus ")
            .replace("=", " equals ").replace("?", " what number ").replace("¢", " cents").replace("°", " degrees")
    }
}
