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
        fun bank(es: List<LedgerEntry>) = TimeAccount.bankOf("a", es)
        assertEquals(0L, TimeAccount.bankToSpend(occ, "a", listOf(gift, other), allowance = 600, bank = 900))
        val out = listOf(gift, other, e(LedgerKind.USED, 600))
        // No choice yet: nothing is drawn.
        assertEquals(0L, TimeAccount.bankToSpend(occ, "a", out, allowance = 0, bank = bank(out)))
        assertEquals(60L, TimeAccount.bankToSpend(occ, "a", out, allowance = 600, bank = bank(out)))
        // Up to the chosen amount, one minute at a time.
        val most = out + e(LedgerKind.BANK_SPENT, 570) + e(LedgerKind.USED, 570)
        assertEquals(30L, TimeAccount.bankToSpend(occ, "a", most, allowance = 600, bank = bank(most)))
        // Never more than the bank holds.
        assertEquals(20L, TimeAccount.bankToSpend(occ, "a", out, allowance = 600, bank = 20))
        assertEquals(0L, TimeAccount.bankToSpend(occ.copy(window = w.copy(allowBank = false)), "a", out, allowance = 600, bank = 900))
    }

    @Test
    fun offersTheBankNearTheEndAndReturnsUnusedDraws() {
        val gift = e(LedgerKind.BANKED, 900, ref = null)
        assertFalse(TimeAccount.shouldOfferBank(occ, listOf(gift), 900))
        assertTrue(TimeAccount.shouldOfferBank(occ, listOf(e(LedgerKind.USED, 500)), 900))
        assertFalse(TimeAccount.shouldOfferBank(occ, listOf(e(LedgerKind.USED, 500)), 0))
        // Drew 60 s, used 20 s of it: 40 s go back.
        assertEquals(40L, TimeAccount.unusedDraw(occ, listOf(e(LedgerKind.USED, 620), e(LedgerKind.BANK_SPENT, 60)), 0))
        assertTrue(TimeAccount.bankedAlready(occ, "a", listOf(e(LedgerKind.BANKED, 60))))
    }

    @Test
    fun theBankIsTheChildsAcrossDevices() {
        // Server: 900 s, counting this device's entries up to seq 2. Newer local entries add on.
        val local = listOf(
            LedgerEntry(LedgerKind.BANKED, 300, null, "a", "d", 2, "2026-12-15T09:00:00Z"),
            LedgerEntry(LedgerKind.BANK_SPENT, 60, occ.ref, "a", "d", 3, "2026-12-15T09:10:00Z"),
            LedgerEntry(LedgerKind.BANKED, 999, null, "b", "d", 4, "2026-12-15T09:10:00Z"),
        )
        assertEquals(840L, TimeAccount.sharedBank("a", local, 900, uploadedSeq = 2))
        assertEquals(0L, TimeAccount.sharedBank("a", local, 30, uploadedSeq = 2))
    }

    @Test
    fun windowTimeIsSharedAndNeverBelowZero() {
        // 4 min used here, 8 min on another device that was offline: 2 min over a 10 min window.
        val other = SharedChild("a", ledger = listOf(SharedLedger("used", occ.ref, 480, "2026-12-15T09:20:00Z"))).entries()
        val all = listOf(e(LedgerKind.USED, 240)) + other
        assertEquals(0L, TimeAccount.remaining(occ, all))
        assertEquals(120L, TimeAccount.overBy(occ, all))
        assertEquals(360L, TimeAccount.remaining(occ, listOf(e(LedgerKind.USED, 240))))
    }
}
