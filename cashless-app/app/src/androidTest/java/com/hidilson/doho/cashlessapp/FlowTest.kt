package com.hidilson.doho.cashlessapp

import android.graphics.Bitmap
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.test.platform.app.InstrumentationRegistry
import com.hidilson.doho.cashlessapp.device.Printer
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import java.io.File
import java.net.URL

/**
 * Percorre a app no aparelho contra uma API de teste (adb reverse tcp:8089).
 * Precisa dos argumentos code, user, uid e, nas vendas, number. A leitura NFC é simulada.
 */
class FlowTest {
    @get:Rule val rule = createAndroidComposeRule<MainActivity>()
    private val args = InstrumentationRegistry.getArguments()
    private fun arg(k: String) = args.getString(k)!!

    @Before fun quiet() { Printer.enabled = false; rule.mainClock.autoAdvance = true }

    /** Num telemóvel sem impressora não pode aparecer nada sobre impressão. */
    private fun printer() = rule.activity.model.canPrint
    private fun noPrintingOnPhone() { if (!printer()) for (x in listOf("mprimir", "impress", "Cópia interna")) rule.onAllNodesWithText(x, substring = true).assertCountEquals(0) }

    private fun see(text: String, ms: Long = 15000) = rule.waitUntil(ms) { rule.onAllNodesWithText(text, substring = true).fetchSemanticsNodes().isNotEmpty() }
    /**
     * Toque real no centro do botão; exige que esteja activo e visível.
     */
    private fun SemanticsNodeInteraction.press() { assertIsEnabled(); assertIsDisplayed(); performClick() }
    private fun tap(text: String) {
        val m = hasText(text, substring = true) and hasClickAction() and isEnabled()
        rule.waitUntil(15000) { rule.onAllNodes(m).fetchSemanticsNodes().isNotEmpty() }
        rule.onAllNodes(m).onFirst().press()
    }
    private fun product(name: String) { val m = hasText(name) and hasClickAction(); rule.waitUntil(15000) { rule.onAllNodes(m).fetchSemanticsNodes().isNotEmpty() }; rule.onNode(m).press() }
    private fun keys(s: String) = s.forEach { rule.onNode(hasContentDescription("$it") and hasClickAction()).press() }
    private fun nfc(uid: String, classic: Boolean = true) = rule.runOnUiThread { rule.activity.model.onNfc(uid, classic) }
    private fun fault(n: Int) = URL("http://localhost:8089/__drop?n=$n").readText()
    private fun shot(name: String) {
        rule.waitForIdle(); Thread.sleep(400)
        val b = InstrumentationRegistry.getInstrumentation().uiAutomation.takeScreenshot()
        File(rule.activity.getExternalFilesDir(null), "$name.png").outputStream().use { b.compress(Bitmap.CompressFormat.PNG, 90, it) }
    }

    /** Guarda o ecrã no momento da falha. */
    private fun kept(steps: () -> Unit) = try { steps() } catch (e: Throwable) { shot("falha"); throw e }

    private fun enter() {
        see("Activar este terminal")
        rule.onNode(hasSetTextAction()).performTextInput("ERRADO1234"); tap("Activar"); see("inválido")
        rule.onNode(hasSetTextAction()).performTextReplacement(arg("code")); tap("Activar")
        see("Password")
        rule.onAllNodes(hasSetTextAction())[0].performTextInput(arg("user"))
        rule.onAllNodes(hasSetTextAction())[1].performTextInput("password-1")
        tap("Entrar")
    }

    @Test fun recharge() = kept {
        enter(); see("Quanto dinheiro tem"); nfc(arg("uid")); see("Quanto dinheiro tem"); shot("c1-abrir")
        // A resposta da abertura perde-se: repetir não abre outra caixa.
        keys("2000"); fault(99); tap("Abrir com 2 000,00"); see("Sem ligação", 60000); fault(0); tap("Abrir com 2 000,00")
        see("Encoste o cartão"); shot("r1-inicio")
        nfc("11223344", classic = false); see("não é da Etickets")
        nfc(arg("uid")); see("Cartão novo"); tap("500"); shot("r2-valor"); tap("Continuar")
        see("Como paga"); tap("Dinheiro"); shot("r3-metodo")
        Printer.enabled = true
        tap("Já recebi"); see("Recarregado"); see("500,00 MZN"); shot("r4-feito"); noPrintingOnPhone(); see("Encoste o próximo"); Printer.enabled = false
        // O próximo cartão pode ser encostado sem tocar em nada.
        nfc(arg("uid")); see("Movimentos e cancelar"); see("500,00 MZN"); noPrintingOnPhone(); shot("r5-cartao")

        // Rede: a primeira resposta perde-se e a app repete sozinha. Só pode contar uma vez.
        tap("Recarregar"); keys("100"); tap("Continuar"); tap("M-Pesa")
        rule.onNode(hasSetTextAction()).performTextInput("ABC123")
        fault(1); tap("Já recebi"); see("Saldo do cartão: 600,00", 40000)

        // Rede: todas as respostas se perdem. A app bloqueia e depois descobre que foi feita.
        nfc(arg("uid")); tap("Recarregar"); keys("50"); tap("Continuar"); tap("Dinheiro")
        fault(99); tap("Já recebi"); see("Não sabemos se foi feita", 80000); shot("r6-rede")
        nfc("55667788"); see("Não sabemos"); fault(0); tap("Verificar agora"); see("Saldo do cartão: 650,00")

        nfc(arg("uid")); tap("Definir PIN"); keys("1234"); tap("Continuar"); keys("9999"); tap("Guardar PIN"); see("não são iguais")
        keys("1234"); tap("Continuar"); keys("1234"); tap("Guardar PIN"); see("Mudar PIN")

        // Cancelar 50 não exige supervisor; cancelar 500 exige.
        tap("Movimentos e cancelar"); shot("r7-movimentos"); rule.onAllNodes(hasText("Recarga") and hasClickAction()).onFirst().press()
        tap("Cancelar esta recarga"); tap("Valor errado"); see("Cancelado"); see("600,00")
        nfc(arg("uid")); tap("Movimentos e cancelar"); rule.onAllNodes(hasText("+500,00") and hasClickAction()).onFirst().press()
        tap("Cancelar esta recarga"); tap("Valor errado"); see("Chame o supervisor"); shot("r8-supervisor")
        rule.onAllNodes(hasSetTextAction())[0].performTextInput(arg("super")); rule.onAllNodes(hasSetTextAction())[1].performTextInput("0000"); tap("Aprovar"); see("PIN incorrecto")
        rule.onNodeWithContentDescription("Voltar").press(); see("Porquê"); rule.onNodeWithContentDescription("Voltar").press()
        rule.onNodeWithContentDescription("Voltar").press(); rule.onNodeWithContentDescription("Voltar").press()

        tap("Devolver saldo"); see("Cliente recebe"); tap("Dinheiro"); shot("r9-devolver"); see("540,00 MZN")
        tap("Devolver 540,00"); see("Entregue ao cliente"); see("Saldo do cartão: 0,00")
        // Deixa saldo para o teste de vendas.
        tap("Próximo cliente"); nfc(arg("uid")); tap("Recarregar"); tap("1000"); tap("Continuar"); tap("Dinheiro"); tap("Já recebi"); see("1 000,00 MZN")

        // Fecho. Dinheiro: 2000 + 500 + 50 − 50 − 540 + 1000 = 2960. M-Pesa: 100.
        tap("Próximo cliente"); see("Encoste o cartão"); rule.onNodeWithContentDescription("Menu").press(); noPrintingOnPhone(); shot("c2-menu")
        tap("Fechar caixa"); see("Contar Dinheiro"); keys("2950"); rule.onNodeWithContentDescription("Vírgula").press(); keys("50"); see("2 950,50 MZN"); shot("c3-contar"); tap("Continuar")
        see("Contar M-Pesa"); keys("100"); tap("Saiu mais"); see("− 100,00"); tap("Saiu mais"); shot("c4-mpesa"); tap("Continuar")
        see("Confirme a contagem"); rule.onAllNodesWithText("2 960", substring = true).assertCountEquals(0); shot("c5-confirmar")
        Printer.enabled = true
        fault(99); tap("Fechar caixa"); see("Sem ligação", 60000); fault(0); tap("Fechar caixa")
        see("Caixa fechada"); see("Falta 9,50 MZN"); see("2 960,00 MZN"); if (printer()) see("Imprimir de novo", 30000) else noPrintingOnPhone(); shot("c6-fechada"); Printer.enabled = false
        tap("Nova caixa"); see("Quanto dinheiro tem")
        rule.onNodeWithContentDescription("Menu").press(); tap("Último fecho"); see("Falta 9,50 MZN"); tap("Sair"); see("Password")
    }

    @Test fun sale() = kept {
        enter(); see("Encoste o cartão"); shot("v1-inicio")
        nfc("99887766"); see("Cartão sem registo")
        nfc(arg("uid")); see("Saldo: 1 000,00"); product("Cerveja 2M"); product("Cerveja 2M"); product("Água"); shot("v2-produtos")
        tap("Ver pedido"); see("Cobrar 250,50"); shot("v3-pedido")
        Printer.enabled = true
        tap("Cobrar"); see("Pago"); shot("v4-pago"); if (printer()) see("Cópia interna em") else noPrintingOnPhone(); see("Encoste o próximo", 20000); Printer.enabled = false
        see("749,50 MZN")

        // Por número: com um dígito errado nem deixa continuar; acima do limite pede PIN.
        tap("Próximo cliente"); tap("Número")
        val n = arg("number"); keys(n.dropLast(1) + (n.last().digitToInt() + 1) % 10); see("Número errado"); shot("v5-numero")
        rule.onNodeWithContentDescription("Apagar").press(); keys("${n.last()}"); tap("Continuar")
        see("Saldo: 749,50"); repeat(6) { product("Cerveja 2M") }; tap("Ver pedido"); tap("Cobrar"); see("PIN do cliente"); shot("v6-pin")
        keys("1111"); tap("Cobrar"); see("PIN incorrecto"); keys("1234")
        fault(1); tap("Cobrar"); see("Saldo do cartão: 149,50", 40000)

        nfc(arg("uid")); product("Caipirinha"); see("Faltam 100,50"); tap("Ver pedido"); rule.onNode(hasText("Cobrar", substring = true) and hasClickAction()).assertIsNotEnabled(); shot("v7-falta")
        rule.onNodeWithContentDescription("Voltar").press(); tap("Movimentos"); see("Compra"); rule.onAllNodes(hasText("Compra") and hasClickAction()).onFirst().press()
        if (printer()) see("Imprimir 2ª via") else { see("Saldo depois"); noPrintingOnPhone() }; rule.onAllNodesWithText("Cancelar esta", substring = true).assertCountEquals(0)
        rule.onNodeWithContentDescription("Voltar").press(); rule.onNodeWithContentDescription("Voltar").press(); rule.onNodeWithContentDescription("Voltar").press()
        tap("Ler QR"); Thread.sleep(2500); shot("v8-qr"); tap("Ligar luz"); Thread.sleep(2000); shot("v9-luz"); rule.onNodeWithContentDescription("Voltar").press(); see("Encoste o cartão")
    }
}
