package io.github.cerothen.themis.domain

/**
 * Makes the messages that carry a live view's sound: [MARK], the samples per second (4 bytes, lowest
 * first), then the samples (one channel, 16 bits, lowest byte first). Silence isn't sent, apart from
 * an empty message now and then which says that sound is on.
 */
class LiveSound {
    private var saidAt: Long? = null

    /** The message for the first [n] of [samples], or null when there is nothing to tell. */
    fun message(samples: ShortArray, n: Int, nowMs: Long): ByteArray? {
        val silent = (0 until n).all { samples[it] == 0.toShort() }
        if (silent && saidAt.let { it != null && nowMs - it < REPEAT_MS }) return null
        saidAt = nowMs
        val count = if (silent) 0 else n
        val out = ByteArray(HEAD + 2 * count)
        MARK.toByteArray(Charsets.US_ASCII).copyInto(out)
        for (i in 0 until 4) out[MARK.length + i] = (RATE shr (8 * i)).toByte()
        for (i in 0 until count) {
            val v = samples[i].toInt()
            out[HEAD + 2 * i] = v.toByte()
            out[HEAD + 2 * i + 1] = (v shr 8).toByte()
        }
        return out
    }

    companion object {
        const val MARK = "SND1"
        const val RATE = 24_000
        /** Samples in one message: a tenth of a second. */
        const val CHUNK = RATE / 10
        private const val HEAD = 8
        private const val REPEAT_MS = 2_000L
    }
}
