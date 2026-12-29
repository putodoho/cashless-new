package com.hidilson.doho.cashlessapp

import com.hidilson.doho.cashlessapp.data.*
import com.hidilson.doho.cashlessapp.device.*
import org.junit.Assert.*
import org.junit.Test
import java.time.ZoneId

class LogicTest {
    @Test fun moneyNeverRounds() {
        assertEquals("0,05 MZN", money(5))
        assertEquals("999,00 MZN", money(99900))
        assertEquals("1 250,50 MZN", money(125050))
        assertEquals("-12 345 678,90 MZN", money(-1234567890))
    }

    @Test fun cardNumberDetectsTypos() {
        val ok = "123456789015" // calculado à parte com o algoritmo de Luhn
        assertTrue(validCardNumber(ok))
        for (i in ok.indices) for (d in '0'..'9') if (d != ok[i]) assertFalse(validCardNumber(ok.replaceRange(i, i + 1, "$d")))
        assertFalse(validCardNumber("12345678901"))
    }

    @Test fun feesAreReadable() {
        assertEquals("taxa de 7,5%", feeText("percent", 750))
        assertEquals("taxa de 10%", feeText("percent", 1000))
        assertEquals("taxa de 0,05%", feeText("percent", 5))
        assertEquals("taxa de 25,00 MZN", feeText("fixed", 2500))
        assertEquals("sem taxa", feeText("fixed", 0))
    }

    @Test fun datesUseLocalTime() = assertEquals("30/12/2026 00:30", date("2026-12-29T22:30:00.123456Z", ZoneId.of("Africa/Maputo")))

    @Test fun typedMoneyIsExact() {
        assertEquals(125050L, cents("1250,5"))
        assertEquals(125005L, cents("1250,05"))
        assertEquals(125000L, cents("1250,"))
        assertEquals(0L, cents("0"))
        for (x in listOf("", ",", ",5", "1,234", "1,2,3", "-5", "123456789")) assertNull(x, cents(x))
        assertTrue(typing("") && typing("12,") && !typing(",") && !typing("1,234"))
    }

    @Test fun closingSlipShowsDifferencePerMethod() {
        val lines = closingSlip(CashClosing(lines = listOf(CashLine("Dinheiro", true, 200000, 50000, 72000, 7000, 171000, 170000), CashLine("M-Pesa", expected = 100, counted = 150))))
        assertTrue(lines.contains(Line.Row("Devoluções pagas", "-720,00 MZN")))
        assertTrue(lines.contains(Line.Row("Diferença", "falta 10,00 MZN", bold = true)))
        assertTrue(lines.contains(Line.Row("Diferença", "sobra 0,50 MZN", bold = true)))
        assertEquals(1, lines.count { it is Line.Row && it.left == "Troco inicial" })
    }

    @Test fun refundReceiptShowsFeeAndSignature() {
        val lines = receipt(Transaction(id = "abcdefgh-1", type = "refund", amount = 50000, fee = 5000), Session(), INTERNAL)
        assertTrue(lines.contains(Line.Row("ENTREGUE", "450,00 MZN", bold = true, size = 22f)))
        assertTrue(lines.any { it is Line.Text && it.text.contains("Assinatura") })
    }
}
