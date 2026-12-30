package com.hidilson.doho.cashlessapp.ui

import androidx.compose.animation.core.*
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Switch
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.hidilson.doho.cashlessapp.AppModel
import com.hidilson.doho.cashlessapp.BuildConfig
import com.hidilson.doho.cashlessapp.Screen
import com.hidilson.doho.cashlessapp.data.*

/** Vendas em azul, recargas em roxo: vê-se de longe em que terminal se está. */
private val AppModel.color get() = if (session?.isSales == false) Purple else Blue

@Composable
fun App(m: AppModel, nfcProblem: String?) = when (val s = m.screen) {
    Screen.Loading -> Box(Modifier.fillMaxSize().background(Ground), Alignment.Center) { CircularProgressIndicator() }
    is Screen.Offline -> Offline(m, s.message)
    Screen.Activate -> Activate(m)
    Screen.Login -> Login(m)
    is Screen.Unconfirmed -> Unconfirmed(m, s.label)
    Screen.Home -> Home(m, nfcProblem)
    Screen.ScanQr -> ScanQr(m)
    Screen.TypeNumber -> TypeNumber(m)
    Screen.Products -> Products(m)
    Screen.Cart -> Cart(m)
    Screen.PurchasePin -> PurchasePin(m)
    Screen.Hub -> Hub(m)
    Screen.Amount -> Amount(m)
    Screen.PayMethod -> PayMethod(m)
    is Screen.Refund -> Refund(m, s.quote)
    Screen.SetPin -> SetPin(m)
    is Screen.Movements -> Movements(m, s)
    is Screen.Movement -> Movement(m, s.t)
    is Screen.CancelReason -> CancelReason(m, s.t)
    is Screen.Approve -> Approve(m, s)
    is Screen.Done -> Done(m, s.t)
    is Screen.Count -> Count(m, s.step)
    Screen.CountCheck -> CountCheck(m)
    is Screen.CashClosed -> CashClosed(m, s.c)
    Screen.Menu -> MenuScreen(m)
}

// ── Entrada ──

@Composable
private fun Activate(m: AppModel) {
    var code by remember { mutableStateOf("") }
    Page("Activar este terminal", Blue, if (m.canGoBack) m::back else null, error = m.error, bottom = { Big("Activar", { m.activate(code) }, enabled = code.length >= 6, busy = m.busy) }) {
        T("Escreva o código que aparece no painel, em Terminais. Só é preciso fazer isto uma vez.")
        Input("Código de activação", code, { code = it.uppercase().filter(Char::isLetterOrDigit).take(12) }, caps = true)
    }
}

@Composable
private fun Login(m: AppModel) {
    var user by remember { mutableStateOf("") }
    var pass by remember { mutableStateOf("") }
    Page("Entrar", Blue, null, error = m.error, bottom = { Big("Entrar", { m.login(user, pass) }, enabled = user.isNotBlank() && pass.isNotEmpty(), busy = m.busy) }) {
        Input("Utilizador", user, { user = it }, last = false)
        Input("Password", pass, { pass = it }, password = true)
        Spacer(Modifier.height(8.dp))
        Big("Mudar de terminal", m::changeTerminal, filled = false, enabled = !m.busy)
    }
}

@Composable
private fun Offline(m: AppModel, message: String) = Page("Não foi possível começar", Blue, null, error = message, bottom = {
    Big("Tentar de novo", m::start)
    Big("Sair desta conta", m::logout, filled = false)
}) {}

@Composable
private fun Unconfirmed(m: AppModel, label: String) = Page("Aguarde", Red, null, error = m.error, bottom = { Big("Verificar agora", m::checkPending, color = Red, busy = m.busy) }) {
    T("Não sabemos se foi feita", 28.sp, bold = true)
    T(label, 22.sp, bold = true, color = Red)
    T("A internet falhou antes da resposta. Não repita a operação e não entregue nada.", 20.sp)
    T("Quando a internet voltar, toque em Verificar agora. A app diz se a operação foi feita ou não.", 20.sp)
}

// ── Início: encostar o cartão ──

@Composable
private fun Home(m: AppModel, nfcProblem: String?) {
    val s = m.session ?: return
    if (!s.canServe) return if (s.cash == null) OpenCash(m, s) else OtherCash(m, s, s.cash)
    Page(s.bar?.name ?: "Recargas", m.color, null, "${s.event.name} · ${s.terminal.code}", scroll = false,
        action = { IconButton({ m.go(Screen.Menu) }, Modifier.size(52.dp)) { Icon(Icons.Default.Menu, "Menu", tint = Color.White) } },
        bottom = {
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                Big("Ler QR", { m.go(Screen.ScanQr) }, Modifier.weight(1f), m.color, filled = false, enabled = !m.busy)
                Big("Número", { m.go(Screen.TypeNumber) }, Modifier.weight(1f), m.color, filled = false, enabled = !m.busy)
            }
        }) {
        ErrorNote(m.error)
        if (!s.isActive) ErrorNote(if (s.event.status == "closed") "O evento terminou. " + (if (s.isSales) "Já não é possível vender." else "Só devoluções.") else "O evento ainda não foi activado.")
        Column(Modifier.weight(1f).fillMaxWidth(), Arrangement.Center, Alignment.CenterHorizontally) {
            if (m.busy) CircularProgressIndicator(Modifier.size(96.dp), m.color, 8.dp) else TapPicture(m.color)
            Spacer(Modifier.height(24.dp))
            T(if (m.busy) "A ler…" else "Encoste o cartão", 34.sp, bold = true, center = true)
            nfcProblem?.let { T(it, 17.sp, color = Red, center = true) }
        }
    }
}

@Composable
private fun TapPicture(color: Color) {
    val wave by rememberInfiniteTransition(label = "ondas").animateFloat(0f, 3f, infiniteRepeatable(tween(1800, easing = LinearEasing)), label = "onda")
    Canvas(Modifier.size(210.dp, 170.dp)) {
        val u = size.width / 210
        for (i in 0..2) drawArc(color.copy(alpha = if (wave.toInt() >= i) 1f else 0.2f), -50f, 100f, false,
            Offset((70 + i * 6) * u - 50 * u * (1 + i * .45f) + 50 * u, 85 * u - 28 * u * (1 + i * .75f)), Size(56 * u * (1 + i * .75f), 56 * u * (1 + i * .75f)), style = Stroke(9 * u, cap = StrokeCap.Round))
        drawRoundRect(color, Offset(4 * u, 42 * u), Size(104 * u, 86 * u), CornerRadius(12 * u))
        drawRect(Color.White.copy(alpha = .35f), Offset(4 * u, 60 * u), Size(104 * u, 14 * u))
        drawRoundRect(Color(0xFFFCD34D), Offset(18 * u, 86 * u), Size(26 * u, 20 * u), CornerRadius(4 * u))
    }
}

@Composable
private fun ScanQr(m: AppModel) {
    var torch by remember { mutableStateOf(false) }
    Page("Aponte ao QR do cartão", m.color, m::back, error = m.error, scroll = false, bottom = { Big(if (torch) "Desligar luz" else "Ligar luz", { torch = !torch }, color = m.color, filled = false) }) {
        Box(Modifier.weight(1f).fillMaxWidth().clip(RoundedCornerShape(14.dp)).background(Color.Black), Alignment.Center) {
            QrCamera(torch) { m.open(CardRef("qr", it)) }
            Box(Modifier.size(220.dp).border(4.dp, Color.White, RoundedCornerShape(18.dp)))
            if (m.busy) CircularProgressIndicator(color = Color.White)
        }
    }
}

@Composable
private fun TypeNumber(m: AppModel) {
    var n by remember { mutableStateOf("") }
    val wrong = n.length == 12 && !validCardNumber(n)
    Page("Número do cartão", m.color, m::back, error = m.error ?: if (wrong) "Número errado. Confirme os dígitos." else null,
        bottom = { Big("Continuar", { m.open(CardRef("number", n)) }, color = m.color, enabled = validCardNumber(n), busy = m.busy) }) {
        Panel { T(if (n.isEmpty()) "0000 0000 0000" else groupDigits(n), 30.sp, bold = true, color = if (n.isEmpty()) Color(0xFF9CA3AF) else Ink, center = true, modifier = Modifier.fillMaxWidth()) }
        Keypad(n, 12, { n = it })
    }
}

// ── Vender ──

@Composable
private fun Products(m: AppModel) {
    val balance = m.card?.balance ?: 0
    val all = m.session?.products.orEmpty()
    val categories = remember(all) { all.map { it.category }.filter { it.isNotBlank() }.distinct() }
    var category by remember { mutableStateOf<String?>(null) }
    val short = m.total - balance
    Page("Saldo: ${money(balance).removeSuffix(" MZN")}", m.color, m::back, "Cartão •••• ${m.card?.card?.number?.takeLast(4)}", m.error, scroll = false,
        action = { Box(Modifier.heightIn(min = 52.dp).clickable(onClick = m::movements).padding(horizontal = 10.dp), Alignment.Center) { T("Movimentos", 15.sp, bold = true, color = Color.White) } },
        bottom = {
            if (short > 0) T("Faltam ${money(short)} no cartão", 18.sp, bold = true, color = Red)
            Big(if (m.cart.isEmpty()) "Toque nos produtos" else "Ver pedido · ${money(m.total)}", { m.go(Screen.Cart) }, color = m.color, enabled = m.cart.isNotEmpty())
        }) {
        if (categories.size > 1) Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()), Arrangement.spacedBy(8.dp)) {
            for (c in listOf(null) + categories) {
                val on = c == category
                Box(Modifier.clip(RoundedCornerShape(24.dp)).background(if (on) m.color else Color.White).clickable { category = c }.heightIn(min = 46.dp).padding(horizontal = 18.dp), Alignment.Center) {
                    T(c ?: "Tudo", 17.sp, bold = true, color = if (on) Color.White else Ink)
                }
            }
        }
        if (all.isEmpty()) T("Este bar ainda não tem produtos. Fale com o supervisor.")
        LazyVerticalGrid(GridCells.Fixed(2), Modifier.weight(1f), horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            items(all.filter { category == null || it.category == category }, key = { it.id }) { p ->
                val n = m.cart[p.id] ?: 0
                Column(Modifier.fillMaxWidth().height(112.dp).clip(RoundedCornerShape(14.dp)).background(Color.White)
                    .then(if (n > 0) Modifier.border(3.dp, m.color, RoundedCornerShape(14.dp)) else Modifier).clickable { m.change(p.id, 1) }.padding(12.dp)) {
                    T(p.name, 18.sp, bold = true, lines = 2)
                    Spacer(Modifier.weight(1f))
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        T(money(p.price).removeSuffix(" MZN").removeSuffix(",00"), 19.sp, bold = true, color = m.color, modifier = Modifier.weight(1f))
                        if (n > 0) Box(Modifier.size(36.dp).clip(CircleShape).background(m.color), Alignment.Center) { T("$n", 18.sp, bold = true, color = Color.White) }
                    }
                }
            }
        }
    }
}

@Composable
private fun Cart(m: AppModel) {
    val balance = m.card?.balance ?: 0
    LaunchedEffect(m.cart.isEmpty()) { if (m.cart.isEmpty()) m.back() }
    Page("Pedido", m.color, m::back, error = m.error, scroll = false, bottom = {
        Pair("Saldo do cartão", money(balance))
        if (m.total > balance) T("Faltam ${money(m.total - balance)}. Retire produtos ou peça ao cliente para recarregar.", 17.sp, bold = true, color = Red)
        Big("Cobrar ${money(m.total)}", { m.buy() }, color = Green, enabled = m.total in 1..balance, busy = m.busy)
    }) {
        LazyColumn(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            items(m.lines, key = { it.first.id }) { (p, n) ->
                Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(14.dp)).background(Color.White).padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) { T(p.name, 18.sp, bold = true, lines = 2); T(money(p.price * n), 17.sp, color = Muted) }
                    Step("−", "Menos ${p.name}", m.color) { m.change(p.id, -1) }
                    T("$n", 22.sp, bold = true, center = true, modifier = Modifier.width(40.dp))
                    Step("+", "Mais ${p.name}", m.color) { m.change(p.id, 1) }
                }
            }
        }
    }
}

@Composable
private fun Step(text: String, label: String, color: Color, onClick: () -> Unit) =
    Box(Modifier.size(52.dp).clip(CircleShape).background(Ground).clickable(onClick = onClick).semantics { contentDescription = label }, Alignment.Center) { T(text, 28.sp, bold = true, color = color) }

@Composable
private fun PurchasePin(m: AppModel) {
    var pin by remember { mutableStateOf("") }
    LaunchedEffect(m.error) { if (m.error != null) pin = "" }
    Page("PIN do cliente", m.color, m::back, "Compra de ${money(m.total)}", m.error, bottom = { Big("Cobrar ${money(m.total)}", { m.buy(pin) }, color = Green, enabled = pin.length >= 4, busy = m.busy) }) {
        T("Passe o terminal ao cliente para escrever o PIN. Se ele tiver o cartão, volte ao início e encoste-o: não precisa de PIN.")
        PinDots(pin.length)
        Keypad(pin, 6, { pin = it }, !m.busy)
    }
}

// ── Balcão de recargas ──

@Composable
private fun Hub(m: AppModel) {
    val c = m.card ?: return
    val active = m.session?.isActive == true
    val nfc = m.ref?.by == "nfc"
    Page("Cartão •••• ${c.card.number.takeLast(4)}", m.color, m::back, error = m.error) {
        Panel { T("Saldo", color = Muted); T(money(c.balance), 36.sp, bold = true) }
        if (active) Big("Recarregar", { m.go(Screen.Amount) }, color = m.color, enabled = !m.busy)
        Big("Movimentos e cancelar", m::movements, color = m.color, filled = false, enabled = !m.busy)
        if (!nfc) T(if (m.canPrint) "Para devolver saldo, definir PIN ou imprimir o QR, encoste o cartão." else "Para devolver saldo ou definir PIN, encoste o cartão.", color = Muted)
        Big("Devolver saldo", m::quoteRefund, color = m.color, filled = !active, enabled = nfc && c.balance > 0 && !m.busy)
        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Big(if (c.hasPin) "Mudar PIN" else "Definir PIN", { m.go(Screen.SetPin) }, Modifier.weight(1f), m.color, false, nfc && !m.busy)
            if (m.canPrint) Big("Imprimir QR", m::printCodes, Modifier.weight(1f), m.color, false, nfc && !m.busy)
        }
    }
}

@Composable
private fun Amount(m: AppModel) {
    val max = m.session?.event?.maxRecharge ?: 0
    var text by remember { mutableStateOf(if (m.amount > 0) (m.amount / 100).toString() else "") }
    val cents = (text.toLongOrNull() ?: 0) * 100
    Page(if (m.card == null) "Cartão novo" else "Recarregar", m.color, m::back, m.card?.let { "Saldo: ${money(it.balance)}" } ?: "Fica registado com esta recarga",
        error = if (cents > max) "O máximo por recarga é ${money(max)}." else m.error,
        bottom = { Big("Continuar", { m.amount = cents; m.go(Screen.PayMethod) }, color = m.color, enabled = cents in 1..max) }) {
        Panel { T(if (cents == 0L) "Quanto?" else money(cents), 36.sp, bold = true, color = if (cents == 0L) Color(0xFF6B7280) else Ink, center = true, modifier = Modifier.fillMaxWidth()) }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            for (v in listOf(100, 200, 500, 1000)) Box(Modifier.weight(1f).height(52.dp).clip(RoundedCornerShape(12.dp)).background(m.color).clickable { text = "$v" }, Alignment.Center) { T("$v", 20.sp, bold = true, color = Color.White) }
        }
        Keypad(text, 6, { text = it.trimStart('0') })
    }
}

/** Escolha do método, comum à recarga e à devolução. */
@Composable
private fun Methods(list: List<Method>, chosen: Method?, reference: String, color: Color, onChoose: (Method) -> Unit, onReference: (String) -> Unit) {
    if (list.isEmpty()) T("Este evento não tem métodos de pagamento. Fale com o administrador.", color = Red)
    for (x in list) {
        val on = x.id == chosen?.id
        Row(Modifier.fillMaxWidth().heightIn(min = 60.dp).clip(RoundedCornerShape(14.dp)).background(Color.White)
            .border(BorderStroke(if (on) 3.dp else 1.dp, if (on) color else Color(0xFFD1D5DB)), RoundedCornerShape(14.dp)).clickable { onChoose(x) }.padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
            T(x.name, 20.sp, bold = true, modifier = Modifier.weight(1f))
            if (on) Icon(Icons.Default.Check, "Escolhido", tint = color)
        }
    }
    if (chosen?.needsReference == true) Input("Código de confirmação (${chosen.name})", reference, { onReference(it.take(100)) }, caps = true)
}

@Composable
private fun PayMethod(m: AppModel) {
    val e = m.session?.event ?: return
    val list = m.session?.methods.orEmpty().filter { it.forRecharge }
    var chosen by remember { mutableStateOf(list.singleOrNull()) }
    var reference by remember { mutableStateOf("") }
    Page("Como paga o cliente?", m.color, m::back, "Recarga de ${money(m.amount)}", m.error, bottom = {
        Big("Já recebi ${money(m.amount)}", { chosen?.let { m.recharge(it, reference.trim()) } }, color = Green, busy = m.busy,
            enabled = chosen != null && (chosen?.needsReference != true || reference.isNotBlank()))
    }) {
        Methods(list, chosen, reference, m.color, { chosen = it; reference = "" }, { reference = it })
        T("Avise o cliente: devolução com ${feeText(e.feeDuringType, e.feeDuring)} durante o evento e ${feeText(e.feeAfterType, e.feeAfter)} depois, até ${e.refundHours} horas após o fecho.", 16.sp, color = Muted)
    }
}

@Composable
private fun Refund(m: AppModel, q: RefundQuote) {
    val list = m.session?.methods.orEmpty().filter { it.forRefund }
    var chosen by remember { mutableStateOf(list.singleOrNull()) }
    var reference by remember { mutableStateOf("") }
    Page("Devolver saldo", m.color, m::back, error = m.error ?: if (q.payout <= 0) "A taxa é igual ou maior que o saldo. Não há nada a devolver." else null, bottom = {
        Big("Devolver ${money(q.payout)}", { chosen?.let { m.refund(q, it, reference.trim()) } }, color = Green, busy = m.busy,
            enabled = q.payout > 0 && chosen != null && (chosen?.needsReference != true || reference.isNotBlank()))
    }) {
        Panel {
            Pair("Saldo", money(q.balance))
            Pair("Taxa", "− " + money(q.fee))
            Pair("Cliente recebe", money(q.payout), bold = true, size = 21.sp)
        }
        T("Entregue o dinheiro só depois de aparecer o ecrã verde.", bold = true)
        Methods(list, chosen, reference, m.color, { chosen = it; reference = "" }, { reference = it })
    }
}

@Composable
private fun SetPin(m: AppModel) {
    var first by remember { mutableStateOf<String?>(null) }
    var pin by remember { mutableStateOf("") }
    var wrong by remember { mutableStateOf(false) }
    Page(if (first == null) "PIN novo" else "Repita o PIN", m.color, m::back, error = m.error ?: if (wrong) "Os PIN não são iguais. Comece de novo." else null, bottom = {
        Big(if (first == null) "Continuar" else "Guardar PIN", {
            when (first) {
                null -> { first = pin; pin = ""; wrong = false }
                pin -> m.savePin(pin)
                else -> { first = null; pin = ""; wrong = true }
            }
        }, color = m.color, enabled = pin.length >= 4, busy = m.busy)
    }) {
        T("Passe o terminal ao cliente. O PIN tem 4 a 6 números e serve para compras maiores sem o cartão.")
        PinDots(pin.length)
        Keypad(pin, 6, { pin = it }, !m.busy)
    }
}

// ── Caixa ──

@Composable
private fun MenuButton(m: AppModel) = IconButton({ m.go(Screen.Menu) }, Modifier.size(52.dp)) { Icon(Icons.Default.Menu, "Menu", tint = Color.White) }

/** Valor em grande, tal como está a ser escrito. */
@Composable
private fun Typed(text: String, minus: Boolean = false) = Panel {
    T(if (text.isEmpty()) "0,00 MZN" else (if (minus) "− " else "") + (cents(text)?.let(::money) ?: text), 34.sp, bold = true,
        color = if (text.isEmpty()) Color(0xFF9CA3AF) else Ink, center = true, modifier = Modifier.fillMaxWidth())
}

@Composable
private fun OpenCash(m: AppModel, s: Session) {
    var text by remember { mutableStateOf("") }
    val value = cents(text)
    Page("Abrir caixa", m.color, null, "${s.event.name} · ${s.terminal.code}", m.error, action = { MenuButton(m) }, bottom = {
        Big(if (value == null) "Escreva o troco" else "Abrir com ${money(value)}", { value?.let(m::openCash) }, color = m.color, enabled = value != null, busy = m.busy)
    }) {
        T("Quanto dinheiro tem para trocos? Se não tiver nenhum, escreva 0.", 20.sp)
        Typed(text)
        Keypad(text, 11, { if (typing(it)) text = it }, !m.busy, comma = true)
    }
}

@Composable
private fun OtherCash(m: AppModel, s: Session, c: Cash) = Page("Caixa ocupada", m.color, null, "${s.event.name} · ${s.terminal.code}", m.error, action = { MenuButton(m) }, bottom = {
    Big("Verificar de novo", m::start, color = m.color, busy = m.busy)
    Big("Sair", m::logout, color = Red, filled = false, enabled = !m.busy)
}) {
    T("A caixa deste terminal foi aberta por ${c.operator}.", 24.sp, bold = true)
    T("${c.operator} tem de entrar e fechar a caixa antes de outro operador começar. Se já não estiver no evento, fale com o supervisor.", 20.sp)
}

@Composable
private fun Count(m: AppModel, step: Int) {
    val methods = m.session?.cash?.methods ?: return
    val x = methods.getOrNull(step) ?: return
    // key: cada método começa com o campo limpo.
    key(step) {
        var text by remember { mutableStateOf("") }
        var minus by remember { mutableStateOf(false) }
        val value = cents(text)
        Page("Contar ${x.name}", m.color, m::back, if (methods.size > 1) "${step + 1} de ${methods.size}" else null, m.error, bottom = {
            Big(if (value == null) "Escreva o valor" else "Continuar", { value?.let { m.count(step, if (minus) -it else it) } }, color = m.color, enabled = value != null)
        }) {
            T(if (x.isCash) "Conte todo o dinheiro da gaveta, incluindo o troco inicial." else "Veja no ${x.name} quanto entrou, menos o que saiu, desde que abriu a caixa.", 19.sp)
            Typed(text, minus)
            Keypad(text, 11, { if (typing(it)) text = it }, comma = true)
            if (!x.isCash) Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(14.dp)).background(Color.White).clickable { minus = !minus }.padding(horizontal = 16.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                T("Saiu mais do que entrou", modifier = Modifier.weight(1f))
                Switch(minus, { minus = it })
            }
        }
    }
}

@Composable
private fun CountCheck(m: AppModel) {
    val c = m.session?.cash ?: return
    Page("Confirme a contagem", m.color, m::back, error = m.error, bottom = { Big("Fechar caixa", m::closeCash, color = Red, busy = m.busy) }) {
        Panel { for (x in c.methods) Pair(x.name, money(m.counts[x.id] ?: 0), bold = true, size = 21.sp) }
        T("Depois de fechar já não pode corrigir. Se tiver dúvidas, volte atrás e conte de novo.", 20.sp)
    }
}

@Composable
private fun CashClosed(m: AppModel, c: CashClosing) {
    val color = if (c.missing > 0) Red else if (c.extra > 0) Amber else Green
    Page("Caixa fechada", color, null, "${c.operator} · ${date(c.closedAt)}", m.error, bottom = {
        if (m.canPrint) Big(m.printing ?: "Imprimir de novo", { m.reprint(c) }, color = m.color, filled = false, enabled = m.printing == null)
        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Big("Nova caixa", m::home, Modifier.weight(1f), m.color, filled = false)
            Big("Sair", m::logout, Modifier.weight(1f), m.color)
        }
    }) {
        if (m.printFailed) ErrorNote("O talão não foi impresso. A caixa está fechada.")
        T(listOfNotNull(if (c.missing > 0) "Falta ${money(c.missing)}" else null, if (c.extra > 0) "Sobra ${money(c.extra)}" else null)
            .joinToString("\n").ifEmpty { "Tudo certo" }, 32.sp, bold = true, color = color, center = true, modifier = Modifier.fillMaxWidth())
        for (l in c.lines) Panel {
            T(l.name, 20.sp, bold = true)
            Pair("Devia ter", money(l.expected))
            Pair("Contou", money(l.counted), bold = true)
            if (l.difference != 0L) T(differenceText(l.difference).replaceFirstChar(Char::uppercase), bold = true, color = if (l.difference < 0) Red else Amber)
        }
    }
}

// ── Movimentos e cancelamento ──

@Composable
private fun Movements(m: AppModel, s: Screen.Movements) = Page(s.title, m.color, m::back, error = m.error, scroll = false) {
    if (s.list.isEmpty()) T("Ainda não há movimentos.", color = Muted)
    LazyColumn(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        items(s.list, key = { it.id }) { t ->
            Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(14.dp)).background(Color.White).clickable { m.go(Screen.Movement(t)) }.padding(14.dp), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    T(typeName(t.type) + if (t.reversedBy != null) " (cancelada)" else "", 18.sp, bold = true, color = if (t.reversedBy != null) Red else Ink)
                    T(listOfNotNull(date(t.createdAt), t.bar).joinToString(" · "), 15.sp, color = Muted, lines = 1)
                }
                T((if (t.delta > 0) "+" else "−") + money(t.amount).removeSuffix(" MZN"), 19.sp, bold = true, color = if (t.delta > 0) Green else Ink)
            }
        }
    }
}

@Composable
private fun Movement(m: AppModel, t: Transaction) {
    val canCancel = m.session?.isSales == false && m.session?.isActive == true && t.reversedBy == null && (t.type == "purchase" || t.type == "recharge")
    Page(typeName(t.type), m.color, m::back, date(t.createdAt), m.error, bottom = if (!m.canPrint && !canCancel) null else { {
        if (m.canPrint) Big(m.printing ?: "Imprimir 2ª via", { m.reprint(t) }, color = m.color, filled = false, enabled = m.printing == null)
        if (canCancel) Big("Cancelar esta ${typeName(t.type).lowercase()}", { m.go(Screen.CancelReason(t)) }, color = Red)
    } }) {
        if (t.reversedBy != null) ErrorNote("Já foi cancelada.")
        Panel {
            t.items?.forEach { Pair("${it.quantity} × ${it.name}", money(it.total)) }
            Pair("Total", money(t.amount), bold = true, size = 21.sp)
            if (t.fee > 0) Pair("Taxa", money(t.fee))
            Pair("Saldo depois", money(t.balanceAfter))
        }
        Panel {
            t.bar?.let { Pair("Bar", it) }
            t.operator?.let { Pair("Operador", it) }
            t.terminal?.let { Pair("Terminal", it) }
            t.method?.let { Pair("Pagamento", it) }
            if (!t.reference.isNullOrBlank()) Pair("Referência", t.reference)
            if (!t.reason.isNullOrBlank()) Pair("Motivo", t.reason)
        }
    }
}

@Composable
private fun CancelReason(m: AppModel, t: Transaction) {
    var other by remember { mutableStateOf<String?>(null) }
    Page("Porquê cancelar?", m.color, m::back, "${typeName(t.type)} de ${money(t.amount)}", m.error, bottom = if (other == null) null else {
        { Big("Cancelar ${money(t.amount)}", { m.cancel(t, other!!.trim()) }, color = Red, enabled = other!!.trim().length >= 3, busy = m.busy) }
    }) {
        if (t.type == "recharge") T("Devolva ao cliente ${money(t.amount)} só depois do ecrã verde.", bold = true)
        if (other == null) {
            for (r in if (t.type == "purchase") listOf("Pedido errado", "Produto em falta", "Cliente desistiu") else listOf("Valor errado", "Pagamento não recebido", "Cartão errado"))
                Big(r, { m.cancel(t, r) }, color = Red, filled = false, enabled = !m.busy)
            Big("Outro motivo", { other = "" }, color = m.color, filled = false, enabled = !m.busy)
            if (m.busy) CircularProgressIndicator(Modifier.align(Alignment.CenterHorizontally))
        } else Input("Motivo", other!!, { other = it.take(200) })
    }
}

@Composable
private fun Approve(m: AppModel, s: Screen.Approve) {
    var user by remember { mutableStateOf("") }
    var pin by remember { mutableStateOf("") }
    LaunchedEffect(m.error) { if (m.error != null) pin = "" }
    Page("Chame o supervisor", m.color, m::back, "Cancelar ${money(s.t.amount)}", m.error, bottom = {
        Big("Aprovar", { m.cancel(s.t, s.reason, user, pin) }, color = Red, enabled = user.isNotBlank() && pin.length >= 4, busy = m.busy)
    }) {
        Input("Utilizador do supervisor", user, { user = it }, last = false)
        // Campo normal: o teclado do Android, aberto para o nome, taparia o nosso teclado de números.
        Input("PIN do supervisor", pin, { pin = it.filter(Char::isDigit).take(6) }, password = true, digits = true)
    }
}

// ── Resultado ──

@Composable
private fun Done(m: AppModel, t: Transaction) = Column(Modifier.fillMaxSize().background(Green).systemBarsPadding().padding(20.dp), Arrangement.spacedBy(12.dp), Alignment.CenterHorizontally) {
    Column(Modifier.weight(1f).fillMaxWidth(), Arrangement.spacedBy(10.dp, Alignment.CenterVertically), Alignment.CenterHorizontally) {
        Box(Modifier.size(110.dp).clip(CircleShape).background(Color.White), Alignment.Center) { Icon(Icons.Default.Check, null, Modifier.size(76.dp), Green) }
        T(when (t.type) { "purchase" -> "Pago"; "recharge" -> "Recarregado"; "refund" -> "Entregue ao cliente"; else -> "Cancelado" }, 32.sp, bold = true, color = Color.White, center = true)
        T(money(t.amount - t.fee), 44.sp, bold = true, color = Color.White, center = true)
        T("Saldo do cartão: ${money(t.balanceAfter)}", 21.sp, color = Color.White, center = true)
        Spacer(Modifier.height(8.dp))
        T(when {
            m.printFailed -> "O recibo não foi impresso. A operação está feita."
            m.internalIn > 0 -> "Cópia interna em ${m.internalIn}…"
            else -> m.printing ?: "Encoste o próximo cartão"
        }, 19.sp, bold = true, color = Color.White, center = true)
        m.error?.let { ErrorNote(it) }
    }
    if (m.internalIn > 0) Big("Imprimir cópia interna já", m::printInternalNow, color = Green, filled = false)
    else if (m.canPrint) Big("Imprimir de novo", { m.reprint(t) }, color = Green, filled = false, enabled = m.printing == null)
    Big("Próximo cliente", m::home, color = Color(0xFF14532D), busy = m.busy)
}

@Composable
private fun MenuScreen(m: AppModel) {
    val s = m.session ?: return
    var leaving by remember { mutableStateOf(false) }
    Page("Menu", m.color, m::back, error = m.error) {
        Panel {
            Pair("Operador", s.user.name.ifBlank { s.user.username })
            Pair("Terminal", s.terminal.code)
            Pair("Evento", s.event.name)
            Pair("Versão", BuildConfig.VERSION_NAME)
        }
        if (s.cash?.mine == true) {
            Panel { Pair("Caixa aberta", date(s.cash.openedAt)); Pair("Troco inicial", money(s.cash.opening)) }
            Big("Fechar caixa", m::startCount, color = m.color, busy = m.busy)
        }
        if (!s.isSales) Big("Último fecho", m::lastClosing, color = m.color, filled = false, enabled = !m.busy)
        Big("O que fiz neste terminal", m::mine, color = m.color, filled = false, enabled = !m.busy)
        if (m.canPrint) Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(14.dp)).background(Color.White).clickable(onClick = m::toggleInternalCopy).padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
            T("Imprimir cópia interna de vendas e devoluções", modifier = Modifier.weight(1f))
            Switch(m.internalCopy, { m.toggleInternalCopy() })
        }
        if (leaving) { T(if (s.cash?.mine == true) "A sua caixa continua aberta e ninguém mais pode usar este terminal. Quer mesmo sair sem a fechar?" else "Quer mesmo sair?", bold = true); Big("Sim, sair", m::logout, color = Red) } else Big("Sair", { leaving = true }, color = Red, filled = false)
    }
}
