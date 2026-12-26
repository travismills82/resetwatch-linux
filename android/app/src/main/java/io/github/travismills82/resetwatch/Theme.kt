package io.github.travismills82.resetwatch

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.sin

@Immutable
data class Ink(
    val dark: Boolean,
    val canvas: Color,
    val panel: Color,
    val raised: Color,
    val line: Color,
    val text: Color,
    val muted: Color,
    val mint: Color,
    val blue: Color,
    val peach: Color,
    val violet: Color,
    val warning: Color,
    val danger: Color,
)

private val night = Ink(
    true, Color(0xff111925), Color(0xff1c2737), Color(0xff243246), Color(0xff314055),
    Color(0xfff1f5fb), Color(0xffabbcd1), Color(0xff62e1bc), Color(0xff8ec6ff),
    Color(0xffffb893), Color(0xffbcb0ff), Color(0xffffc27a), Color(0xffffa7a7)
)

private val day = Ink(
    false, Color(0xfff3f6fb), Color.White, Color(0xffe6eef8), Color(0xffd8e1ee),
    Color(0xff172538), Color(0xff51627b), Color(0xff08725c), Color(0xff215fa8),
    Color(0xffa6481f), Color(0xff6551ab), Color(0xff8b5007), Color(0xffb02036)
)

private val LocalInk = staticCompositionLocalOf { day }
val ink: Ink @Composable get() = LocalInk.current

@Composable
fun WatchTheme(mode: String, content: @Composable () -> Unit) {
    val dark = if (mode == "system") isSystemInDarkTheme() else mode == "dark"
    val p = if (dark) night else day
    val scheme = if (dark) darkColorScheme() else lightColorScheme()
    CompositionLocalProvider(LocalInk provides p) {
        MaterialTheme(
            colorScheme = scheme.copy(
                primary = p.mint, onPrimary = p.canvas, secondary = p.blue, surface = p.panel,
                onSurface = p.text, onBackground = p.text, background = p.canvas,
                surfaceVariant = p.raised, onSurfaceVariant = p.muted, outline = p.line,
                outlineVariant = p.line, error = p.danger, surfaceContainer = p.panel,
                surfaceContainerHigh = p.raised, surfaceContainerHighest = p.raised,
                secondaryContainer = p.mint.copy(alpha = .14f), onSecondaryContainer = p.mint
            ),
            content = content
        )
    }
}

@Composable
fun providerColor(name: String): Color = when (name) {
    "Codex" -> ink.blue
    "Claude" -> ink.peach
    "Anthropic" -> ink.warning
    "Sources" -> ink.violet
    else -> ink.mint
}

// Compact original glyphs for the four public sources and dashboard metrics.
@Composable
fun Badge(name: String, side: Int = 34) {
    val tint = providerColor(name)
    val shape = RoundedCornerShape((side * .31f).dp)
    Box(
        Modifier.size(side.dp).background(tint.copy(alpha = .115f), shape)
            .border(.75.dp, tint.copy(alpha = .13f), shape),
        contentAlignment = Alignment.Center
    ) {
        if (name == "Anthropic") {
            Text("A", fontFamily = FontFamily.Serif, color = tint, fontSize = 19.sp, fontWeight = FontWeight.Bold)
            return@Box
        }
        Canvas(Modifier.size((side * .6f).dp)) {
            val unit = size.width / 24f
            fun point(x: Float, y: Float) = Offset(x * unit, y * unit)
            fun line(x: Float, y: Float, x2: Float, y2: Float, width: Float = 2f) =
                drawLine(tint, point(x, y), point(x2, y2), width * unit, StrokeCap.Round)
            val pen = Stroke(width = 1.95f * unit, cap = StrokeCap.Round)
            when (name) {
                "Codex" -> {
                    line(4f, 5.5f, 10.5f, 12f, 2.5f)
                    line(10.5f, 12f, 4f, 18.5f, 2.5f)
                    line(12.8f, 18.5f, 20.5f, 18.5f, 2.5f)
                }
                "Claude" -> repeat(12) {
                    val a = PI * it / 6
                    val dx = cos(a).toFloat()
                    val dy = sin(a).toFloat()
                    val len = if (it % 2 == 0) 10.4f else 8.4f
                    line(12 + dx, 12 + dy, 12 + dx * len, 12 + dy * len, 2.2f)
                }
                "Sources" -> {
                    repeat(3) { n ->
                        val dy = 5f + n * 7
                        drawCircle(tint, 1.65f * unit, point(4f, dy))
                        line(9f, dy, 20f, dy)
                    }
                }
                "Banked" -> {
                    drawCircle(tint, 9.4f * unit, style = pen)
                    line(12f, 6.5f, 12f, 12f)
                    line(12f, 12f, 16f, 14.5f)
                }
                "OpenAI" -> repeat(6) {
                    val a = PI * it / 3
                    val x = 12 + 5.1 * cos(a)
                    val y = 12 + 5.1 * sin(a)
                    drawCircle(tint, 4.7f * unit, point(x.toFloat(), y.toFloat()), style = Stroke(1.4f * unit))
                }
                else -> {
                    drawArc(tint, 25f, 306f, false, point(3f, 3f), Size(18 * unit, 18 * unit), style = pen)
                    line(20f, 3f, 20f, 8f)
                    line(20f, 8f, 15f, 8f)
                }
            }
        }
    }
}
