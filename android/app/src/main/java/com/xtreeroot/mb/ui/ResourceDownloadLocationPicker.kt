package com.xtreeroot.mb.ui

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Column
import androidx.compose.material3.*
import androidx.compose.runtime.*
import com.xtreeroot.mb.plugin.PluginSource
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** 系统目录选择仅由宿主处理，当前默认值只绑定新下载任务。 */
@Composable internal fun ResourceDownloadLocationPicker(source: PluginSource) {
    var name by remember(source) { mutableStateOf("山海下载目录") }
    var menu by remember { mutableStateOf(false) }
    var issue by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    fun select(uri: android.net.Uri?) { scope.launch {
        try { name = withContext(Dispatchers.IO) { source.runtime.selectResourceDownloadLocation(uri); source.runtime.resourceDownloadLocationName() }; issue = null }
        catch (error: Exception) { issue = error.message ?: "无法使用所选目录" }
    } }
    val picker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocumentTree()) { uri -> if (uri != null) select(uri) }
    LaunchedEffect(source) { name = withContext(Dispatchers.IO) { source.runtime.resourceDownloadLocationName() } }
    Column {
        TextButton(onClick = { menu = true }) { Text("默认保存位置：$name") }
        Text("新任务下载完成后会复制到所选文件夹。山海保留原文件供播放，旧任务位置不变。", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        DropdownMenu(menu, onDismissRequest = { menu = false }) {
            DropdownMenuItem(text = { Text("选择文件夹") }, onClick = { menu = false; picker.launch(null) })
            DropdownMenuItem(text = { Text("使用山海默认目录") }, onClick = { menu = false; select(null) })
        }
        issue?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
    }
}
