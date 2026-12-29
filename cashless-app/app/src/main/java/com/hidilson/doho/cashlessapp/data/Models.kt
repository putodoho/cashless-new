package com.hidilson.doho.cashlessapp.data

import androidx.annotation.Keep
import com.google.gson.annotations.SerializedName

@Keep data class User(val id: String = "", val username: String = "", val name: String = "", val role: String = "")
@Keep data class LoginResult(val token: String = "", val user: User = User())
@Keep data class Terminal(val id: String = "", val code: String = "", val type: String = "")
@Keep data class ActivateResult(@SerializedName("terminal_key") val key: String = "", val terminal: Terminal = Terminal())
@Keep data class Bar(val id: String = "", val name: String = "")

@Keep data class Event(
    val id: String = "", val name: String = "", val status: String = "",
    @SerializedName("max_recharge_cents") val maxRecharge: Long = 0,
    @SerializedName("refund_window_hours") val refundHours: Int = 0,
    @SerializedName("fee_during_type") val feeDuringType: String = "",
    @SerializedName("fee_during_value") val feeDuring: Long = 0,
    @SerializedName("fee_after_type") val feeAfterType: String = "",
    @SerializedName("fee_after_value") val feeAfter: Long = 0,
)

@Keep data class Product(
    @SerializedName("product_id") val id: String = "", val name: String = "", val category: String = "",
    @SerializedName("price_cents") val price: Long = 0,
)

@Keep data class Method(
    val id: String = "", val name: String = "",
    @SerializedName("requires_reference") val needsReference: Boolean = false,
    @SerializedName("for_recharge") val forRecharge: Boolean = false,
    @SerializedName("for_refund") val forRefund: Boolean = false,
)

@Keep data class Session(
    val user: User = User(), val terminal: Terminal = Terminal(), val event: Event = Event(), val bar: Bar? = null,
    val products: List<Product>? = null,
    @SerializedName("payment_methods") val methods: List<Method>? = null,
    val cash: Cash? = null,
) {
    val isSales get() = terminal.type == "sales"
    val isActive get() = event.status == "active"
    /** Nas recargas, só o operador que abriu a caixa mexe em dinheiro. */
    val canServe get() = isSales || cash?.mine == true
}

/** Caixa aberta neste terminal. O servidor não diz quanto devia ter: isso só se sabe depois de contar. */
@Keep data class Cash(
    val id: String = "", val mine: Boolean = false,
    @SerializedName("operator_name") val operator: String = "",
    @SerializedName("opening_cents") val opening: Long = 0,
    @SerializedName("opened_at") val openedAt: String = "",
    val methods: List<CashMethod> = emptyList(),
)
@Keep data class CashMethod(val id: String = "", val name: String = "", @SerializedName("is_cash") val isCash: Boolean = false)
@Keep data class CashOpened(val cash: Cash? = null)

@Keep data class CashLine(
    val name: String = "",
    @SerializedName("is_cash") val isCash: Boolean = false,
    @SerializedName("opening_cents") val opening: Long = 0,
    @SerializedName("recharged_cents") val recharged: Long = 0,
    @SerializedName("refunded_cents") val refunded: Long = 0,
    @SerializedName("reversed_cents") val reversed: Long = 0,
    @SerializedName("expected_cents") val expected: Long = 0,
    @SerializedName("counted_cents") val counted: Long = 0,
) { val difference get() = counted - expected }

@Keep data class CashClosing(
    val id: String = "",
    @SerializedName("operator_name") val operator: String = "",
    @SerializedName("terminal_code") val terminal: String = "",
    @SerializedName("event_name") val event: String = "",
    @SerializedName("opened_at") val openedAt: String = "",
    @SerializedName("closed_at") val closedAt: String = "",
    @SerializedName("missing_cents") val missing: Long = 0,
    @SerializedName("extra_cents") val extra: Long = 0,
    val lines: List<CashLine> = emptyList(),
)

@Keep data class CardRef(val by: String, val value: String)
@Keep data class Card(val id: String = "", @SerializedName("card_number") val number: String = "", val status: String = "")

@Keep data class CardInfo(
    val card: Card = Card(),
    @SerializedName("has_pin") val hasPin: Boolean = false,
    @SerializedName("has_wallet") val hasWallet: Boolean = false,
    @SerializedName("balance_cents") val balance: Long = 0,
    val transactions: List<Transaction> = emptyList(),
)

@Keep data class Item(
    @SerializedName("product_name") val name: String = "", val quantity: Int = 0,
    @SerializedName("unit_price_cents") val unitPrice: Long = 0,
    @SerializedName("total_cents") val total: Long = 0,
)

@Keep data class Transaction(
    val id: String = "", val type: String = "",
    @SerializedName("amount_cents") val amount: Long = 0,
    @SerializedName("delta_cents") val delta: Long = 0,
    @SerializedName("balance_after_cents") val balanceAfter: Long = 0,
    @SerializedName("fee_cents") val fee: Long = 0,
    val reference: String? = null, val reason: String? = null,
    @SerializedName("reversed_by_id") val reversedBy: String? = null,
    @SerializedName("created_at") val createdAt: String = "",
    @SerializedName("operator_name") val operator: String? = null,
    @SerializedName("terminal_code") val terminal: String? = null,
    @SerializedName("bar_name") val bar: String? = null,
    @SerializedName("method_name") val method: String? = null,
    @SerializedName("card_last4") val last4: String? = null,
    val items: List<Item>? = null,
)

@Keep data class OperationResult(val transaction: Transaction? = null)
@Keep data class TransactionList(val transactions: List<Transaction> = emptyList())
@Keep data class CardCodes(@SerializedName("card_number") val number: String = "", @SerializedName("qr_code") val qr: String = "")

@Keep data class RefundQuote(
    @SerializedName("balance_cents") val balance: Long = 0,
    @SerializedName("fee_cents") val fee: Long = 0,
    @SerializedName("payout_cents") val payout: Long = 0,
)

/** Operação enviada cuja resposta ainda não chegou. */
@Keep data class Pending(val key: String, val label: String, val terminalId: String? = null)
