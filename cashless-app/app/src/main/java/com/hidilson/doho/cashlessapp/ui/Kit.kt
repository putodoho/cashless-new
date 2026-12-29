package com.hidilson.doho.cashlessapp.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

val Blue = Color(0xFF1D4ED8)
val Purple = Color(0xFF6D28D9)
val Green = Color(0xFF15803D)
val Amber = Color(0xFFB45309)
val Red = Color(0xFFB91C1C)
val Ink = Color(0xFF111827)
val Muted = Color(0xFF4B5563)
val Ground = Color(0xFFF3F4F6)

@Composable
fun CashlessTheme(content: @Composable () -> Unit) = MaterialTheme(
    colorScheme = lightColorScheme(primary = Blue, error = Red, background = Ground, surface = Color.White, onSurface = Ink),
    content = content,
)

@Composable
fun T(text: String, size: TextUnit = 18.sp, bold: Boolean = false, color: Color = Ink, center: Boolean = false, modifier: Modifier = Modifier, lines: Int = Int.MAX_VALUE) =
    Text(text, modifier, color, fontSize = size, fontWeight = if (bold) FontWeight.Bold else null, textAlign = if (center) TextAlign.Center else null,
        lineHeight = size * 1.25f, maxLines = lines, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)

/** Botão grande. Um só botão cheio por ecrã: é sempre o passo seguinte. */
@Composable
fun Big(text: String, onClick: () -> Unit, modifier: Modifier = Modifier, color: Color = Blue, filled: Boolean = true, enabled: Boolean = true, busy: Boolean = false) {
    val m = modifier.fillMaxWidth().heightIn(min = 60.dp)
    val shape = RoundedCornerShape(14.dp)
    val content: @Composable RowScope.() -> Unit = {
        if (busy) CircularProgressIndicator(Modifier.size(26.dp).semantics { contentDescription = "A processar" }, color = if (filled) Color.White else color, strokeWidth = 3.dp)
        else Text(text, fontSize = 20.sp, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center, lineHeight = 24.sp)
    }
    if (filled) Button(onClick, m, enabled && !busy, shape, ButtonDefaults.buttonColors(containerColor = color, disabledContainerColor = if (busy) color else Color(0xFFD1D5DB), disabledContentColor = Muted), contentPadding = PaddingValues(horizontal = 8.dp, vertical = 8.dp), content = content)
    else OutlinedButton(onClick, m, enabled && !busy, shape, ButtonDefaults.outlinedButtonColors(containerColor = Color.White, contentColor = color), border = BorderStroke(2.dp, if (enabled) color else Color(0xFFD1D5DB)), contentPadding = PaddingValues(horizontal = 8.dp, vertical = 8.dp), content = content)
}

@Composable
fun ErrorNote(text: String?) {
    if (text == null) return
    Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).background(Color(0xFFFEE2E2)).padding(14.dp).semantics { liveRegion = LiveRegionMode.Assertive },
        horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
        Icon(Icons.Default.Warning, null, tint = Red)
        T(text, 17.sp, bold = true, color = Color(0xFF7F1D1D))
    }
}

/** Estrutura comum: cabeçalho, conteúdo que desliza e acções sempre visíveis em baixo. */
@Composable
fun Page(
    title: String, color: Color, onBack: (() -> Unit)?, subtitle: String? = null, error: String? = null, scroll: Boolean = true,
    action: @Composable () -> Unit = {}, bottom: (@Composable ColumnScope.() -> Unit)? = null, content: @Composable ColumnScope.() -> Unit,
) {
    Column(Modifier.fillMaxSize().background(Ground)) {
        Row(Modifier.fillMaxWidth().background(color).statusBarsPadding().padding(horizontal = 8.dp).heightIn(min = 60.dp), verticalAlignment = Alignment.CenterVertically) {
            if (onBack != null) IconButton(onBack, Modifier.size(52.dp)) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Voltar", tint = Color.White) } else Spacer(Modifier.width(8.dp))
            Column(Modifier.weight(1f).padding(vertical = 6.dp)) {
                T(title, 20.sp, bold = true, color = Color.White, lines = 1)
                if (subtitle != null) T(subtitle, 15.sp, color = Color.White, lines = 1)
            }
            action()
        }
        Column(
            Modifier.weight(1f).fillMaxWidth().then(if (scroll) Modifier.verticalScroll(rememberScrollState()) else Modifier).padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            ErrorNote(error)
            content()
        }
        if (bottom != null) Column(Modifier.fillMaxWidth().background(Color.White).navigationBarsPadding().imePadding().padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp), content = bottom)
    }
}

@Composable
fun Panel(modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) =
    Column(modifier.fillMaxWidth().clip(RoundedCornerShape(14.dp)).background(Color.White).padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp), content = content)

@Composable
fun Pair(label: String, value: String, bold: Boolean = false, size: TextUnit = 18.sp) =
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        T(label, size, color = Muted)
        Text(value, Modifier.weight(1f), Ink, fontSize = size, fontWeight = if (bold) FontWeight.Bold else null, textAlign = TextAlign.End)
    }

/** Teclado próprio: teclas grandes, sempre no mesmo sítio e sem abrir o teclado do Android. */
@Composable
fun Keypad(value: String, max: Int, onChange: (String) -> Unit, enabled: Boolean = true, comma: Boolean = false) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        for (row in listOf("123", "456", "789", if (comma) ",0<" else "C0<")) Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            for (k in row) Box(
                Modifier.weight(1f).height(54.dp).clip(RoundedCornerShape(12.dp)).background(Color.White)
                    .clickable(enabled, onClickLabel = null) {
                        when (k) { 'C' -> onChange(""); '<' -> onChange(value.dropLast(1)); else -> if (value.length < max) onChange(value + k) }
                    }.semantics { contentDescription = when (k) { 'C' -> "Limpar"; '<' -> "Apagar"; ',' -> "Vírgula"; else -> k.toString() } },
                contentAlignment = Alignment.Center,
            ) { T(when (k) { 'C' -> "Limpar"; '<' -> "Apagar"; else -> k.toString() }, if (k.isDigit() || k == ',') 26.sp else 16.sp, bold = true) }
        }
    }
}

@Composable
fun PinDots(length: Int) = Row(Modifier.fillMaxWidth().padding(vertical = 8.dp).semantics { contentDescription = "$length dígitos escritos" },
    horizontalArrangement = Arrangement.spacedBy(14.dp, Alignment.CenterHorizontally)) {
    repeat(6) { Box(Modifier.size(20.dp).clip(CircleShape).background(if (it < length) Ink else Color(0xFFD1D5DB))) }
}

@Composable
fun Input(label: String, value: String, onChange: (String) -> Unit, password: Boolean = false, last: Boolean = true, caps: Boolean = false, digits: Boolean = false) = OutlinedTextField(
    value, onChange, Modifier.fillMaxWidth(), label = { Text(label, fontSize = 16.sp) }, singleLine = true,
    textStyle = androidx.compose.ui.text.TextStyle(fontSize = 20.sp),
    visualTransformation = if (password) androidx.compose.ui.text.input.PasswordVisualTransformation() else androidx.compose.ui.text.input.VisualTransformation.None,
    keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(
        autoCorrectEnabled = false,
        capitalization = if (caps) androidx.compose.ui.text.input.KeyboardCapitalization.Characters else androidx.compose.ui.text.input.KeyboardCapitalization.None,
        keyboardType = if (digits) androidx.compose.ui.text.input.KeyboardType.NumberPassword else if (password) androidx.compose.ui.text.input.KeyboardType.Password else androidx.compose.ui.text.input.KeyboardType.Text,
        imeAction = if (last) androidx.compose.ui.text.input.ImeAction.Done else androidx.compose.ui.text.input.ImeAction.Next,
    ),
)
