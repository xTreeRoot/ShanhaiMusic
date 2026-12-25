package com.xtreeroot.mb.ui.components

import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

// 冰蓝、深海两套底色配合根画布的光晕，主操作在两种模式下分别使用深青和亮青。
internal val mbLight = lightColorScheme(
    primary = Color(0xFF007684), onPrimary = Color.White, primaryContainer = Color(0xFFD0F3FF), onPrimaryContainer = Color(0xFF00455C),
    secondary = Color(0xFF476573), onSecondary = Color.White, secondaryContainer = Color(0xFFE0F0F5), onSecondaryContainer = Color(0xFF113649),
    tertiary = Color(0xFF11608A), onTertiary = Color.White,
    background = Color(0xFFEDF7FB), onBackground = Color(0xFF0B2339), surface = Color.White, onSurface = Color(0xFF0B2339),
    surfaceVariant = Color(0xFFE1EFF4), onSurfaceVariant = Color(0xFF465F6F),
    surfaceContainerLow = Color(0xFFF4FBFD), surfaceContainer = Color(0xFFE1EFF4),
    surfaceContainerHigh = Color(0xFFD9EBF1), surfaceContainerHighest = Color(0xFFCEE5EC),
    outline = Color(0xFF70919D), outlineVariant = Color(0xFFC9DFE6),
    error = Color(0xFFCC3030), errorContainer = Color(0xFFFBE4E4), onErrorContainer = Color(0xFF851919),
)
internal val mbDark = darkColorScheme(
    primary = Color(0xFF61E7F2), onPrimary = Color(0xFF052234), primaryContainer = Color(0xFF104D65), onPrimaryContainer = Color(0xFFD0F3FF),
    secondary = Color(0xFFC2D8E5), onSecondary = Color(0xFF142E42), secondaryContainer = Color(0xFF233F54), onSecondaryContainer = Color(0xFFE4F3FB),
    tertiary = Color(0xFF61E7F2), onTertiary = Color(0xFF052234),
    background = Color(0xFF071322), onBackground = Color(0xFFEFFAFF), surface = Color(0xFF16283A), onSurface = Color(0xFFEFFAFF),
    surfaceVariant = Color(0xFF1C3246), onSurfaceVariant = Color(0xFFB9CFDE),
    surfaceContainerLow = Color(0xFF101F32), surfaceContainer = Color(0xFF172B40),
    surfaceContainerHigh = Color(0xFF203950), surfaceContainerHighest = Color(0xFF2B445A),
    outline = Color(0xFF89A7BC), outlineVariant = Color(0xFF2E495E),
    error = Color(0xFFFFB4B4), errorContainer = Color(0xFF482424), onErrorContainer = Color(0xFFFFDADA),
)
private val mbTypography = Typography(
    headlineLarge = TextStyle(fontSize = 34.sp, lineHeight = 42.sp, fontWeight = FontWeight.Bold),
    titleLarge = TextStyle(fontSize = 22.sp, lineHeight = 28.sp, fontWeight = FontWeight.SemiBold),
    titleMedium = TextStyle(fontSize = 17.sp, lineHeight = 24.sp, fontWeight = FontWeight.SemiBold),
    titleSmall = TextStyle(fontSize = 15.sp, lineHeight = 22.sp, fontWeight = FontWeight.SemiBold),
    bodyLarge = TextStyle(fontSize = 16.sp, lineHeight = 24.sp),
    bodyMedium = TextStyle(fontSize = 14.sp, lineHeight = 20.sp),
    labelLarge = TextStyle(fontSize = 15.sp, lineHeight = 21.sp, fontWeight = FontWeight.Medium),
)

@Composable
internal fun MBTheme(dark: Boolean, accent: Color? = null, content: @Composable () -> Unit) {
    val base = if (dark) mbDark else mbLight
    val colors = if (accent == null) base else base.copy(primary = accent,
        onPrimary = if (accent.luminance() > 0.18f) Color.Black else Color.White)
    MaterialTheme(colorScheme = colors, typography = mbTypography,
        shapes = Shapes(extraSmall = RoundedCornerShape(8.dp), small = RoundedCornerShape(12.dp),
            medium = RoundedCornerShape(18.dp), large = RoundedCornerShape(24.dp), extraLarge = RoundedCornerShape(28.dp)),
        content = content)
}
