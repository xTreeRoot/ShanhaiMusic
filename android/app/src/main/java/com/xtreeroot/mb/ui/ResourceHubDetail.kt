package com.xtreeroot.mb.ui

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.xtreeroot.mb.music.Track
import com.xtreeroot.mb.plugin.PluginSource
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONObject

@Composable internal fun ResourceHubDetail(track: Track, source: PluginSource, libraryBusy: Boolean, play: (Int) -> Unit) {
    var state by remember(track.id) { mutableStateOf<JSONObject?>(null) }
    var busy by remember(track.id) { mutableStateOf(false) }
    var error by remember(track.id) { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    suspend fun update(action: String) {
        if (busy) return
        busy = true
        try { state = source.resourceAction(track.sourceTrackId, action); error = null }
        catch (cancelled: CancellationException) { throw cancelled }
        catch (failure: Exception) { error = failure.message }
        finally { busy = false }
    }
    LaunchedEffect(track.id) {
        update("inspect")
        while (true) { delay(2000); if (state?.optString("state") in listOf("metadata", "downloading")) update("status") }
    }
    LazyColumn(Modifier.fillMaxWidth().heightIn(max = 650.dp), contentPadding = PaddingValues(20.dp, 12.dp, 20.dp, 48.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        item {
            Text(track.title, style = MaterialTheme.typography.titleLarge)
            val status = state?.optString("state")
            if (track.resourceTransport != "stream") {
                LinearProgressIndicator(progress = { state?.optDouble("progress", 0.0)?.toFloat()?.coerceIn(0f, 1f) ?: 0f }, modifier = Modifier.fillMaxWidth().padding(vertical = 12.dp))
                TextButton(onClick = { scope.launch { update(when (status) { "downloading" -> "pause"; "paused" -> "resume"; else -> "start" }) } }, enabled = !busy && status != "complete") {
                    Text(when (status) { "downloading" -> "暂停下载"; "paused" -> "继续下载"; "complete" -> "已下载"; else -> "下载到本机" })
                }
            }
            TextButton(onClick = { scope.launch { update("status") } }, enabled = !busy) { Text("刷新文件 / 进度") }
            if (busy) CircularProgressIndicator()
            error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
            state?.optString("error")?.takeIf { it.isNotBlank() }?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        }
        val files = state?.optJSONArray("files")
        items(files?.length() ?: 0, key = { files!!.getJSONObject(it).getInt("index") }) { index ->
            val file = files!!.getJSONObject(index)
            Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
                Text(file.getString("name"), maxLines = 3)
                val kind = file.optString("mediaType")
                Text(kind, style = MaterialTheme.typography.bodySmall)
                if (kind in listOf("music", "video")) {
                    val ready = file.optString("path").isNotBlank() || file.optString("url").isNotBlank()
                    TextButton(onClick = { play(file.getInt("index")) }, enabled = ready && !libraryBusy) { Text(if (ready) "在山海播放" else "下载完成后可播放") }
                }
            }
        }
    }
}
