package com.hidilson.doho.cashlessapp.data

import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter

/** 125050 → "1 250,50 MZN". Só com inteiros, para nunca arredondar dinheiro. */
fun money(cents: Long): String {
    val abs = kotlin.math.abs(cents)
    val whole = (abs / 100).toString().reversed().chunked(3).joinToString(" ").reversed()
    return (if (cents < 0) "-" else "") + "$whole,${(abs % 100).toString().padStart(2, '0')} MZN"
}

private val dateFormat = DateTimeFormatter.ofPattern("dd/MM/yyyy HH:mm")

fun date(iso: String, zone: ZoneId = ZoneId.systemDefault()): String =
    runCatching { OffsetDateTime.parse(iso).atZoneSameInstant(zone).format(dateFormat) }.getOrDefault(iso)

/** Confere o último dígito do cartão, para apanhar erros antes de enviar. */
fun validCardNumber(n: String): Boolean = n.length == 12 && n.all(Char::isDigit) &&
    n.reversed().mapIndexed { i, c -> val d = c.digitToInt(); if (i % 2 == 1) d * 2 / 10 + d * 2 % 10 else d }.sum() % 10 == 0

fun groupDigits(n: String): String = n.chunked(4).joinToString(" ")

fun feeText(type: String, value: Long): String = when {
    value == 0L -> "sem taxa"
    type == "percent" -> "taxa de " + "${value / 100},${(value % 100).toString().padStart(2, '0')}".trimEnd('0').trimEnd(',') + "%"
    else -> "taxa de " + money(value)
}

fun typeName(type: String) = when (type) {
    "recharge" -> "Recarga"
    "purchase" -> "Compra"
    "refund" -> "Devolução"
    "reversal" -> "Cancelamento"
    else -> type
}
