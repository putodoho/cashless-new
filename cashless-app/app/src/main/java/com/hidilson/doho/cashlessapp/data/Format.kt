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

/** "1250,5" → 125050. Devolve null se ainda não houver um valor. Trabalha sobre texto para não arredondar. */
fun cents(text: String): Long? {
    if (!typing(text) || text.isEmpty() || text.startsWith(",")) return null
    val (whole, part) = (text.split(",") + "").let { it[0] to it[1] }
    return whole.toLong() * 100 + part.padEnd(2, '0').toLong()
}

/** O que se pode ir escrevendo no teclado de dinheiro. */
fun typing(text: String) = text.matches(Regex("""\d{0,8}|\d{1,8},\d{0,2}"""))

/** "certo", "falta 5,00 MZN" ou "sobra 5,00 MZN". */
fun differenceText(cents: Long) = when {
    cents == 0L -> "certo"
    cents < 0 -> "falta " + money(-cents)
    else -> "sobra " + money(cents)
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
