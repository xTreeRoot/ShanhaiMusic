package com.xtreeroot.mb.ui

import android.content.Intent
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.core.content.FileProvider
import com.xtreeroot.mb.music.Track
import com.xtreeroot.mb.plugin.PluginSource
import java.io.File
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONObject

/** 插件通用资源操作；搜索源和 BT 私有转换由插件执行。 */
@Composable internal fun ResourceDownloadPanel(track: Track, source: PluginSource) {
    var snapshot by remember(track.id) { mutableStateOf<JSONObject?>(null) }
    var favorite by remember(track.id) { mutableStateOf(false) }
    var canFavorite by remember(track.id) { mutableStateOf(false) }
    var busy by remember(track.id) { mutableStateOf(false) }
    var failure by remember(track.id) { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    fun size(value: Long): String = android.text.format.Formatter.formatShortFileSize(context, value)
    suspend fun update(action: String) {
        if (busy) return
        busy = true
        try { snapshot = source.resourceAction(track.sourceTrackId, action); failure = null }
        catch (cancelled: CancellationException) { throw cancelled }
        catch (error: Exception) { failure = error.message }
        finally { busy = false }
    }
    LaunchedEffect(track.id) {
        canFavorite = source.catalog.supports("like") && source.catalog.supports("isLiked")
        if (canFavorite) favorite = source.resourceIsFavorite(track.sourceTrackId)
        update("inspect")
        while (snapshot != null) { delay(2000); update("status") }
    }
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        val state = snapshot?.optString("state")
        val label = when (state) {
            "metadata" -> "正在获取文件列表"
            "ready" -> "等待下载"
            "downloading" -> "正在下载"
            "paused" -> "已暂停"
            "complete" -> "下载完成"
            "error" -> "下载出错"
            else -> "正在读取资源"
        }
        Text(label, style = MaterialTheme.typography.titleSmall)
        snapshot?.let { current ->
            LinearProgressIndicator(progress = { current.optDouble("progress", 0.0).toFloat().coerceIn(0f, 1f) }, modifier = Modifier.fillMaxWidth())
            Text("${size(current.optLong("downloaded"))} / ${size(current.optLong("size"))} · ${size(current.optLong("downloadRate"))}/s", style = MaterialTheme.typography.bodySmall)
            current.optString("error").takeIf(String::isNotBlank)?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        }
        Row {
            TextButton(onClick = { scope.launch { update(if (state == "paused") "resume" else "start") } }, enabled = !busy && state != "complete") {
                Text(if (state == "paused") "继续下载" else "下载到本机")
            }
            TextButton(onClick = { scope.launch { update("pause") } }, enabled = !busy && snapshot != null && state != "complete") { Text("暂停") }
        }
        if (canFavorite) TextButton(onClick = { scope.launch {
            try { source.resourceFavorite(track.sourceTrackId, !favorite); favorite = !favorite }
            catch (cancelled: CancellationException) { throw cancelled }
            catch (error: Exception) { failure = error.message }
        } }, enabled = !busy) { Text(if (favorite) "取消本地收藏" else "收藏到本地") }
        failure?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        snapshot?.optJSONArray("files")?.let { files ->
            for (i in 0 until files.length()) {
                val file = files.getJSONObject(i)
                Text(file.getString("name"), style = MaterialTheme.typography.bodySmall)
                Text("${size(file.getLong("downloaded"))} / ${size(file.getLong("size"))}", style = MaterialTheme.typography.labelSmall)
                file.optString("path").takeIf(String::isNotBlank)?.let { path ->
                    TextButton(onClick = {
                        runCatching {
                            val uri = FileProvider.getUriForFile(context, context.packageName + ".files", File(path))
                            context.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("application/octet-stream")
                                .putExtra(Intent.EXTRA_STREAM, uri).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION), null))
                        }.onFailure { failure = it.message }
                    }) { Text("导出已下载文件") }
                }
            }
        }
    }
}
