package io.github.cerothen.themis.domain

import org.junit.jupiter.api.Assertions.assertEquals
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
    fun spendsBankOnlyWhenTheWindowRunsOutAndOnlyThisChildsBank() {
        val guardianGift = e(LedgerKind.BANKED, 900, ref = null)
        val other = e(LedgerKind.BANKED, 5000, ref = null, child = "b")
        assertEquals(0L, TimeAccount.bankToSpend(occ, "a", listOf(guardianGift, other)))
        val spent = listOf(guardianGift, other, e(LedgerKind.USED, 600))
        assertEquals(300L, TimeAccount.bankToSpend(occ, "a", spent))
        val almost = spent + e(LedgerKind.BANK_SPENT, 300) + e(LedgerKind.USED, 300) + e(LedgerKind.EXPIRED, 500, ref = null)
        assertEquals(100L, TimeAccount.bankToSpend(occ, "a", almost))
        assertEquals(0L, TimeAccount.bankToSpend(occ.copy(window = w.copy(allowBank = false)), "a", spent))
    }

    @Test
    fun marksABankedWindow() {
        assertTrue(TimeAccount.bankedAlready(occ, "a", listOf(e(LedgerKind.BANKED, 60))))
    }
}
