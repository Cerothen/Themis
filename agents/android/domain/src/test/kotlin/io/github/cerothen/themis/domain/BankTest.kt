package io.github.cerothen.themis.domain

import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test
import java.time.LocalDateTime

class BankTest {
    private val w = Window(0x7f, "09:00", "10:00", Mode.FLEXIBLE, limitMinutes = 10, allowEarning = true, allowBank = true)
    private val occ = Occurrence(Schedule("s", windows = listOf(w)), 0, w, LocalDateTime.of(2026, 12, 15, 9, 0), LocalDateTime.of(2026, 12, 15, 10, 0))
    private var seq = 1L
    private fun e(kind: LedgerKind, s: Long, ref: String? = occ.ref, child: String = "a") =
        LedgerEntry(kind, s, ref, child, "d", seq++, "2026-12-15T09:30:00Z")

    @Test
    fun drawsOnlyWhatTheChildChoseAndOnlyAsItIsUsed() {
        val gift = e(LedgerKind.BANKED, 900, ref = null)
        val other = e(LedgerKind.BANKED, 5000, ref = null, child = "b")
        // Time left in the window: nothing drawn yet, even with a choice made.
        assertEquals(0L, TimeAccount.bankToSpend(occ, "a", listOf(gift, other), allowance = 600))
        val out = listOf(gift, other, e(LedgerKind.USED, 600))
        // No choice yet: nothing is drawn.
        assertEquals(0L, TimeAccount.bankToSpend(occ, "a", out, allowance = 0))
        assertEquals(60L, TimeAccount.bankToSpend(occ, "a", out, allowance = 600))
        // Up to the chosen amount, one minute at a time.
        val most = out + e(LedgerKind.BANK_SPENT, 570) + e(LedgerKind.USED, 570)
        assertEquals(30L, TimeAccount.bankToSpend(occ, "a", most, allowance = 600))
        assertEquals(0L, TimeAccount.bankToSpend(occ.copy(window = w.copy(allowBank = false)), "a", out, allowance = 600))
    }

    @Test
    fun offersTheBankNearTheEndAndReturnsUnusedDraws() {
        val gift = e(LedgerKind.BANKED, 900, ref = null)
        assertFalse(TimeAccount.shouldOfferBank(occ, "a", listOf(gift)))
        assertTrue(TimeAccount.shouldOfferBank(occ, "a", listOf(gift, e(LedgerKind.USED, 500))))
        assertFalse(TimeAccount.shouldOfferBank(occ, "a", listOf(e(LedgerKind.USED, 500))))
        // Drew 60 s, used 20 s of it: 40 s go back.
        assertEquals(40L, TimeAccount.unusedDraw(occ, listOf(e(LedgerKind.USED, 620), e(LedgerKind.BANK_SPENT, 60)), 0))
        assertTrue(TimeAccount.bankedAlready(occ, "a", listOf(e(LedgerKind.BANKED, 60))))
    }
}
