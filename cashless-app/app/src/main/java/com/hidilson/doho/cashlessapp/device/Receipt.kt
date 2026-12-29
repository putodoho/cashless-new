package com.hidilson.doho.cashlessapp.device

import com.hidilson.doho.cashlessapp.data.*

sealed interface Line {
    data class Text(val text: String, val size: Float = 18f, val bold: Boolean = false, val center: Boolean = false) : Line
    data class Row(val left: String, val right: String, val bold: Boolean = false, val size: Float = 18f) : Line
    data class Qr(val data: String) : Line
    data object Rule : Line
}

/** Conteúdo do recibo, separado da impressora para poder ser testado. */
fun receipt(t: Transaction, s: Session, copy: String? = null): List<Line> = buildList {
    copy?.let { add(Line.Text("*** $it ***", bold = true, center = true)) }
    add(Line.Text("E-TICKETS", 26f, bold = true, center = true))
    add(Line.Text(s.event.name, 20f, bold = true, center = true))
    add(Line.Text(typeName(t.type).uppercase(), 20f, center = true))
    add(Line.Text(date(t.createdAt), center = true))
    add(Line.Rule)
    t.last4?.let { add(Line.Row("Cartão", "**** $it")) }
    t.bar?.let { add(Line.Row("Bar", it)) }
    t.operator?.let { add(Line.Row("Operador", it)) }
    t.terminal?.let { add(Line.Row("Terminal", it)) }
    t.method?.let { add(Line.Row("Pagamento", it)) }
    if (!t.reference.isNullOrBlank()) add(Line.Row("Referência", t.reference))
    if (!t.reason.isNullOrBlank()) add(Line.Row("Motivo", t.reason))
    add(Line.Rule)
    t.items?.forEach { add(Line.Row("${it.quantity} x ${it.name}", money(it.total).removeSuffix(" MZN"))) }
    if (!t.items.isNullOrEmpty()) add(Line.Rule)
    if (t.type == "refund") {
        add(Line.Row("Saldo", money(t.amount)))
        add(Line.Row("Taxa", money(t.fee)))
        add(Line.Row("ENTREGUE", money(t.amount - t.fee), bold = true, size = 22f))
    } else {
        add(Line.Row("TOTAL", money(t.amount), bold = true, size = 22f))
    }
    add(Line.Row("Saldo do cartão", money(t.balanceAfter)))
    add(Line.Rule)
    if (t.type == "recharge") {
        val e = s.event
        add(Line.Text("Devolução do saldo: ${feeText(e.feeDuringType, e.feeDuring)} durante o evento, ${feeText(e.feeAfterType, e.feeAfter)} depois. " +
            "Peça até ${e.refundHours} horas após o fecho do evento. Depois disso, o saldo expira."))
    }
    if (t.type == "refund" && copy == INTERNAL) add(Line.Text("\nAssinatura do cliente:\n\n______________________________"))
    add(Line.Text("Ref. ${t.id.take(8)}", center = true))
}

fun codesSlip(c: CardCodes): List<Line> = listOf(
    Line.Text("E-TICKETS", 26f, bold = true, center = true),
    Line.Text("O SEU CARTÃO", 20f, bold = true, center = true),
    Line.Qr(c.qr),
    Line.Text(groupDigits(c.number), 24f, bold = true, center = true),
    Line.Rule,
    Line.Text("Guarde este papel como guarda dinheiro: com ele é possível gastar o seu saldo.", center = true),
)

const val CLIENT = "CÓPIA CLIENTE"
const val INTERNAL = "CÓPIA INTERNA"
