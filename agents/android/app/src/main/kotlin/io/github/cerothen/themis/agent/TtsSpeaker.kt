package io.github.cerothen.themis.agent

import android.content.Context
import android.speech.tts.TextToSpeech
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
                onReady()
            }
        }
    }

    /** Says [text] as written (a spelling word). */
    fun say(text: String) {
        if (ready) tts?.speak(text, TextToSpeech.QUEUE_FLUSH, null, "say")
    }

    /** Reads a question; symbols become words so maths sounds right. */
    fun read(text: String) = say(spoken(text))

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
