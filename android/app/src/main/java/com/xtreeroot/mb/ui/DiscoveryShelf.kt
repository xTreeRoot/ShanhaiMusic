package com.xtreeroot.mb.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp

/** 单行横向浏览，直接使用分区中的原始播放索引。 */
@Composable
internal fun DiscoveryShelf(count: Int, itemKey: (Int) -> Any = { it }, content: @Composable (Int) -> Unit) {
    if (count == 0) return
    val width = 134.dp * LocalDensity.current.fontScale.coerceIn(1f, 1.5f)
    LazyRow(contentPadding = PaddingValues(horizontal = 20.dp), horizontalArrangement = Arrangement.spacedBy(14.dp)) {
        items(count, key = itemKey) { index -> Box(Modifier.width(width)) { content(index) } }
    }
}
