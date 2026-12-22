package io.github.cerothen.themis.agent

import android.content.Context
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import java.util.Locale
import java.util.concurrent.ConcurrentHashMap

/** Offline text to speech for games: Android's own engine, in English. Call [shutdown] when the screen goes away. */
class TtsSpeaker(ctx: Context) {
    private var ready = false
    private var starting = true
    private var tts: TextToSpeech? = null
    /** Asked for before the engine was up: what to say, and who waits for it. */
    private var early: Pair<() -> Unit, () -> Unit>? = null
    private val waiting = ConcurrentHashMap<String, () -> Unit>()
    private var count = 0

    init {
        tts = TextToSpeech(ctx.applicationContext) { status ->
            ready = status == TextToSpeech.SUCCESS
            starting = false
            if (ready) {
                tts?.language = Locale.CANADA
                runCatching { clearestVoice()?.let { tts?.voice = it } }
                tts?.setOnUtteranceProgressListener(object : UtteranceProgressListener() {
                    override fun onStart(id: String?) {}
                    override fun onDone(id: String?) = finished(id)
                    override fun onStop(id: String?, interrupted: Boolean) = finished(id)
                    @Deprecated("Deprecated in Java") override fun onError(id: String?) = finished(id)
                })
            }
            early?.first?.invoke()
            early = null
        }
    }

    /** The best English voice on the device, Canadian or American before others: a word must be easy to make out. */
    private fun clearestVoice() = tts?.voices.orEmpty()
        .filter { it.locale.language == "en" && !it.isNetworkConnectionRequired && TextToSpeech.Engine.KEY_FEATURE_NOT_INSTALLED !in it.features.orEmpty() }
        .maxWithOrNull(compareBy({ it.quality }, { when (it.locale.country) { "CA" -> 2; "US" -> 1; else -> 0 } }, { it.name }))

    private fun finished(id: String?) { id?.let(waiting::remove)?.invoke() }

    /** Says [text], [rate] times as fast as usual. [done] is called once it was said, stopped or can't be. */
    fun say(text: String, rate: Float = 1f, done: () -> Unit = {}) {
        // The voice takes a moment to start; a game may already want to say something.
        if (starting) { early?.second?.invoke(); early = { say(text, rate, done) } to done; return }
        val id = "say${++count}"
        waiting[id] = done
        tts?.setSpeechRate(rate.coerceIn(0.3f, 2f))
        if (!ready || tts?.speak(text, TextToSpeech.QUEUE_FLUSH, null, id) != TextToSpeech.SUCCESS) finished(id)
    }

    fun stop() { tts?.stop() }

    fun shutdown() {
        tts?.shutdown()
        tts = null
        ready = false
    }
}
