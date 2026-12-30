package com.hidilson.doho.cashlessapp

import android.app.Application
import android.media.AudioManager
import android.media.ToneGenerator
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.hidilson.doho.cashlessapp.data.*
import com.hidilson.doho.cashlessapp.device.*
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import java.io.IOException
import java.util.UUID

sealed interface Screen {
    data object Loading : Screen
    data class Offline(val message: String) : Screen
    data object Activate : Screen
    data object Login : Screen
    /** Há uma operação sem resposta: nada mais se faz até saber o que aconteceu. */
    data class Unconfirmed(val label: String) : Screen
    data object Home : Screen
    data object ScanQr : Screen
    data object TypeNumber : Screen
    data object Products : Screen
    data object Cart : Screen
    data object PurchasePin : Screen
    data object Hub : Screen
    data object Amount : Screen
    data object PayMethod : Screen
    data class Refund(val quote: RefundQuote) : Screen
    data object SetPin : Screen
    data class Movements(val title: String, val list: List<Transaction>) : Screen
    data class Movement(val t: Transaction) : Screen
    data class CancelReason(val t: Transaction) : Screen
    data class Approve(val t: Transaction, val reason: String) : Screen
    data class Done(val t: Transaction) : Screen
    /** Contagem da caixa, um método de cada vez. */
    data class Count(val step: Int) : Screen
    data object CountCheck : Screen
    data class CashClosed(val c: CashClosing) : Screen
    data object Menu : Screen
}

class AppModel(app: Application) : AndroidViewModel(app) {
    private val store = Store(app)
    private val api = Api(store)
    private val printer = Printer(app)
    private val tone = runCatching { ToneGenerator(AudioManager.STREAM_NOTIFICATION, 90) }.getOrNull()

    private val stack = mutableStateListOf<Screen>(Screen.Loading)
    val screen: Screen get() = stack.last()
    val canGoBack: Boolean get() = stack.size > 1 && !busy && screen !is Screen.Unconfirmed
    var busy by mutableStateOf(false); private set
    var error by mutableStateOf<String?>(null)
    var session by mutableStateOf<Session?>(null); private set

    // Atendimento em curso
    var ref by mutableStateOf<CardRef?>(null); private set
    var card by mutableStateOf<CardInfo?>(null); private set // null com ref preenchido = cartão novo
    val cart = mutableStateMapOf<String, Int>()
    var amount by mutableStateOf(0L)
    val counts = mutableStateMapOf<String, Long>()
    private var key = newKey()

    // Impressão
    val canPrint = printer.exists
    var printing by mutableStateOf<String?>(null); private set
    var printFailed by mutableStateOf(false); private set
    var internalIn by mutableIntStateOf(0); private set
    private var printNow = CompletableDeferred<Unit>()
    private var printJob: Job? = null
    var internalCopy by mutableStateOf(store.internalCopy); private set

    init { start() }

    private fun newKey() = UUID.randomUUID().toString()

    // ── Navegação ──

    private fun reset(s: Screen) { stack.clear(); stack.add(s); error = null }
    fun go(s: Screen) { error = null; stack.add(s) }
    fun back() { if (canGoBack) { error = null; stack.removeAt(stack.lastIndex); if (screen == Screen.Home) clearCard() } }

    private fun clearCard() { ref = null; card = null; cart.clear(); amount = 0; key = newKey() }

    fun home() {
        clearCard()
        reset(Screen.Home)
        // Actualiza preços e estado do evento sem fazer o operador esperar.
        val before = session
        viewModelScope.launch {
            // Se entretanto a caixa abriu ou fechou, esta resposta já está ultrapassada.
            runCatching { api.get<Session>("/pos/session") }.onSuccess { if (session === before) session = it }
        }
    }

    // ── Execução de pedidos ──

    private fun work(block: suspend () -> Unit) {
        if (busy) return
        busy = true
        error = null
        viewModelScope.launch {
            try {
                block()
            } catch (e: ApiException) {
                fail(e)
            } catch (_: IOException) {
                fail("Sem ligação à internet. Tente de novo.")
            } catch (_: com.google.gson.JsonParseException) {
                fail("Resposta inválida do servidor. Tente de novo.")
            } finally {
                busy = false
            }
        }
    }

    private fun fail(message: String) {
        error = message
        tone?.startTone(ToneGenerator.TONE_PROP_NACK, 250)
    }

    private fun fail(e: ApiException) {
        when (e.code) {
            "terminal_invalid" -> { store.terminalKey = null; reset(Screen.Activate) }
            "unauthenticated" -> { store.token = null; reset(Screen.Login) }
        }
        fail(e.message ?: "Erro")
    }

    fun start() {
        when {
            store.terminalKey == null -> reset(Screen.Activate)
            store.token == null -> reset(Screen.Login)
            else -> {
                reset(Screen.Loading)
                viewModelScope.launch {
                    try {
                        session = api.get("/pos/session")
                        val p = store.pending
                        if (p != null) reset(Screen.Unconfirmed(p.label)) else { clearCard(); reset(Screen.Home) }
                    } catch (e: ApiException) {
                        when (e.status) {
                            401 -> {}
                            // Utilizador errado para este terminal: volta à entrada com a explicação.
                            403 -> { store.token = null; reset(Screen.Login) }
                            else -> reset(Screen.Offline(e.message ?: "Erro"))
                        }
                        fail(e)
                    } catch (_: IOException) {
                        reset(Screen.Offline("Sem ligação ao servidor. Verifique a internet."))
                    }
                }
            }
        }
    }

    fun activate(code: String) = work {
        store.terminalKey = api.post<ActivateResult>("/terminals/activate", mapOf("activation_code" to code.trim())).key
        start()
    }

    /** A chave actual só é substituída quando o código novo for aceite. */
    fun changeTerminal() {
        val p = store.pending
        if (p != null) fail("Entre primeiro neste terminal para confirmar: ${p.label}.") else go(Screen.Activate)
    }

    fun login(username: String, password: String) = work {
        store.token = api.post<LoginResult>("/auth/login", mapOf("username" to username.trim(), "password" to password)).token
        start()
    }

    fun logout() { store.token = null; session = null; clearCard(); reset(Screen.Login) }

    // ── Cartão ──

    fun onNfc(uid: String, isClassic: Boolean) {
        val here = screen
        if (session?.canServe == false) return // a caixa está fechada: o ecrã já o diz
        if (here == Screen.Home || here is Screen.Done || here == Screen.Hub || here == Screen.ScanQr || here == Screen.TypeNumber) {
            open(CardRef("nfc", uid), isClassic)
        }
    }

    fun open(r: CardRef, isClassic: Boolean = false) = work {
        val s = session ?: return@work
        val found = try {
            api.post<CardInfo>("/pos/cards/lookup", r)
        } catch (e: ApiException) {
            if (e.code != "card_not_found") throw e
            null
        }
        if (found == null) {
            if (s.isSales) return@work fail("Cartão sem registo. O cliente deve ir primeiro ao balcão de recargas.")
            if (r.by != "nfc") return@work fail("Cartão não encontrado. Confirme ou encoste o cartão.")
            if (!isClassic) return@work fail("Este cartão não é da Etickets.")
            if (!s.isActive) return@work fail("O evento não está activo. Não é possível registar cartões.")
        } else if (found.card.status != "active") {
            return@work fail("Cartão bloqueado. Fale com o supervisor.")
        }
        clearCard()
        ref = r
        card = found
        tone?.startTone(ToneGenerator.TONE_PROP_BEEP, 120)
        reset(Screen.Home)
        go(if (found == null) Screen.Amount else if (s.isSales) Screen.Products else Screen.Hub)
    }

    // ── Compra ──

    val lines: List<Pair<Product, Int>> get() = session?.products.orEmpty().mapNotNull { p -> cart[p.id]?.let { p to it } }
    val total: Long get() = lines.sumOf { (p, n) -> p.price * n }

    fun change(productId: String, by: Int) {
        if (busy) return
        val n = (cart[productId] ?: 0) + by
        if (n <= 0) cart.remove(productId) else if (n <= 99) cart[productId] = n
    }

    fun buy(pin: String? = null) {
        val body = mapOf(
            "idempotency_key" to key, "card" to ref, "expected_total_cents" to total, "pin" to pin.orEmpty(),
            "items" to lines.map { (p, n) -> mapOf("product_id" to p.id, "quantity" to n) },
        )
        send("/pos/purchases", body, "Compra de ${money(total)}") { e ->
            when (e.code) {
                "pin_required" -> { go(Screen.PurchasePin); true }
                "price_changed", "product_unavailable" -> {
                    session = api.get("/pos/session")
                    cart.keys.retainAll(session?.products.orEmpty().map { it.id }.toSet())
                    false
                }
                else -> false
            }
        }
    }

    // ── Recarga e devolução ──

    fun recharge(method: Method, reference: String) = send(
        "/pos/recharges",
        mapOf("idempotency_key" to key, "card" to ref, "amount_cents" to amount, "payment_method_id" to method.id,
            "reference" to reference, "register_if_new" to (card == null)),
        "Recarga de ${money(amount)}",
    )

    fun quoteRefund() = work { go(Screen.Refund(api.post("/pos/refunds/quote", mapOf("card" to ref)))) }

    fun refund(q: RefundQuote, method: Method, reference: String) = send(
        "/pos/refunds",
        mapOf("idempotency_key" to key, "card" to ref, "payment_method_id" to method.id, "reference" to reference, "expected_payout_cents" to q.payout),
        "Devolução de ${money(q.payout)}",
    )

    // ── Caixa ──

    /** Repetir com a mesma chave nunca abre duas caixas. */
    fun openCash(opening: Long) = work {
        try {
            val cash = api.post<CashOpened>("/pos/cash/open", mapOf("idempotency_key" to key, "opening_cents" to opening)).cash
            session = session?.copy(cash = cash)
        } catch (e: ApiException) {
            if (e.code != "idempotency_conflict" && e.code != "cash_already_open") throw e
            // A resposta anterior perdeu-se, mas a caixa abriu: mostra a que está aberta.
            session = api.get("/pos/session")
            home()
            val c = session?.cash
            return@work fail(if (c?.mine == true) "A caixa já estava aberta com ${money(c.opening)} de troco." else e.message ?: "Erro")
        }
        home()
        tone?.startTone(ToneGenerator.TONE_PROP_ACK, 250)
    }

    fun startCount() = work {
        session = api.get("/pos/session")
        counts.clear()
        if (session?.cash?.mine != true) { home(); return@work fail("A caixa já está fechada.") }
        go(if (session?.cash?.methods.isNullOrEmpty()) Screen.CountCheck else Screen.Count(0))
    }

    fun count(step: Int, value: Long) {
        val methods = session?.cash?.methods ?: return
        counts[methods[step].id] = value
        go(if (step < methods.lastIndex) Screen.Count(step + 1) else Screen.CountCheck)
    }

    /** Sem resposta, basta tocar de novo: o servidor devolve o mesmo fecho. */
    fun closeCash() = work {
        val c = session?.cash ?: return@work
        val body = mapOf("counts" to c.methods.map { mapOf("payment_method_id" to it.id, "counted_cents" to counts[it.id]) })
        val done = try {
            api.post<CashClosing>("/pos/cash/${c.id}/close", body)
        } catch (e: ApiException) {
            if (e.code != "cash_already_closed") throw e
            session = session?.copy(cash = null)
            home()
            return@work fail("Esta caixa já tinha sido fechada. Toque em Último fecho para ver.")
        }
        session = session?.copy(cash = null)
        counts.clear()
        showClosing(done)
        tone?.startTone(ToneGenerator.TONE_PROP_ACK, 250)
        print(closingSlip(done), null)
    }

    fun lastClosing() = work { showClosing(api.get("/pos/cash/last")) }
    private fun showClosing(c: CashClosing) { reset(Screen.Home); go(Screen.CashClosed(c)) }
    fun reprint(c: CashClosing) = print(closingSlip(c, "2ª VIA"), null)

    // ── Cancelamento ──

    fun cancel(t: Transaction, reason: String, supervisor: String = "", pin: String = "") = send(
        "/pos/transactions/${t.id}/reverse",
        mapOf("idempotency_key" to key, "reason" to reason, "supervisor_username" to supervisor.trim(), "supervisor_pin" to pin),
        "Cancelamento de ${money(t.amount)}",
    ) { e -> if (e.code == "approval_required") { go(Screen.Approve(t, reason)); true } else false }

    /**
     * Envia uma operação de dinheiro. Sem resposta, repete com a mesma chave, por isso
     * nunca cobra duas vezes. Se continuar sem resposta, bloqueia a app em "Unconfirmed".
     * [onRefused] devolve true se já tratou a recusa.
     */
    private fun send(path: String, body: Map<String, Any?>, label: String, onRefused: suspend (ApiException) -> Boolean = { false }) = work {
        store.pending = Pending(key, label, session?.terminal?.id)
        var unsure = false
        for (wait in listOf(0L, 1000L, 3000L)) {
            delay(wait)
            try {
                val t = api.post<Transaction>(path, body)
                store.pending = null
                return@work done(t)
            } catch (e: ApiException) {
                // Um 401 depois de uma tentativa sem resposta não prova que ela falhou.
                if (e.status == 401 && unsure) throw e
                store.pending = null
                if (onRefused(e)) return@work
                throw e
            } catch (_: IOException) {
                unsure = true
                error = "Ligação lenta. A tentar de novo, aguarde…"
            } catch (_: com.google.gson.JsonParseException) {
                unsure = true
            }
        }
        reset(Screen.Unconfirmed(label))
        tone?.startTone(ToneGenerator.TONE_PROP_NACK, 250)
    }

    /** Pergunta ao servidor se a operação foi feita. Não a repete. */
    fun checkPending() = work {
        val p = store.pending ?: return@work home()
        // O servidor só conhece as operações deste terminal: noutro diria, sem razão, que não foi feita.
        if (p.terminalId != null && p.terminalId != session?.terminal?.id) {
            store.pending = null
            home()
            return@work fail("${p.label} foi pedida noutro terminal. Confirme no painel se foi feita.")
        }
        val t = api.get<OperationResult>("/pos/operations/${p.key}").transaction
        store.pending = null
        if (t != null) return@work done(t)
        home()
        fail("${p.label} NÃO foi feita. Pode repetir.")
    }

    private fun done(t: Transaction) {
        clearCard()
        reset(Screen.Done(t))
        tone?.startTone(ToneGenerator.TONE_PROP_ACK, 250)
        printReceipts(t, internal = (t.type == "purchase" || t.type == "refund") && internalCopy)
    }

    // ── Consultas ──

    fun movements() { card?.let { go(Screen.Movements("Movimentos do cartão", it.transactions)) } }
    fun mine() = work { go(Screen.Movements("O que fiz neste terminal", api.get<TransactionList>("/pos/transactions").transactions)) }

    fun savePin(pin: String) = work {
        api.post<Map<String, Any>>("/pos/cards/pin", mapOf("card" to ref, "pin" to pin))
        card = card?.copy(hasPin = true)
        stack.removeAt(stack.lastIndex)
        tone?.startTone(ToneGenerator.TONE_PROP_ACK, 250)
    }

    // ── Impressão ──

    fun toggleInternalCopy() { internalCopy = !internalCopy; store.internalCopy = internalCopy }
    fun printInternalNow() { printNow.complete(Unit) }

    fun reprint(t: Transaction) = printReceipts(t, internal = false, label = "2ª VIA")

    fun printCodes() = work {
        val codes = api.post<CardCodes>("/pos/cards/codes", ref!!)
        if (!printer.print(codesSlip(codes))) fail("Não foi possível imprimir. Verifique a impressora.")
    }

    private fun printReceipts(t: Transaction, internal: Boolean, label: String = CLIENT) {
        val s = session ?: return
        print(receipt(t, s, label), if (internal) receipt(t, s, INTERNAL) else null)
    }

    private fun print(first: List<Line>, internal: List<Line>?) {
        if (!canPrint) return
        val previous = printJob
        printJob = viewModelScope.launch {
            printNow.complete(Unit) // uma cópia ainda à espera imprime já
            previous?.join()
            printNow = CompletableDeferred()
            printFailed = false
            printing = "A imprimir…"
            var ok = printer.print(first)
            if (ok && internal != null) {
                printing = null
                // Tempo para rasgar o recibo do cliente.
                for (n in 5 downTo 1) {
                    internalIn = n
                    if (withTimeoutOrNull(1000) { printNow.await() } != null) break
                }
                internalIn = 0
                printing = "A imprimir cópia interna…"
                ok = printer.print(internal)
            }
            printing = null
            printFailed = !ok
        }
    }

    override fun onCleared() { tone?.release() }
}
