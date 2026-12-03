package com.xtreeroot.mb.ui

import androidx.compose.foundation.layout.*
import com.xtreeroot.mb.R
import androidx.compose.ui.res.painterResource
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import com.xtreeroot.mb.plugin.ResourceFolder
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.Alignment
import androidx.compose.ui.unit.dp
import com.xtreeroot.mb.music.Track
import com.xtreeroot.mb.plugin.PluginSource
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONObject

@Composable internal fun ResourceHubDetail(track: Track, source: PluginSource, libraryBusy: Boolean, play: (Int) -> Unit,
    saved: Boolean, folders: List<ResourceFolder>, close: () -> Unit, favorite: () -> Unit, add: (ResourceFolder) -> Unit, create: () -> Unit) {
    var state by remember(track.id) { mutableStateOf<JSONObject?>(null) }
    var busy by remember(track.id) { mutableStateOf(false) }
    var error by remember(track.id) { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    var organize by remember { mutableStateOf(false) }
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
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(track.title, Modifier.weight(1f), style = MaterialTheme.typography.titleLarge)
                IconButton(onClick = close) { Icon(Icons.Outlined.Close, "关闭详情") }
            }
            Row {
                TextButton(onClick = favorite, enabled = !libraryBusy) { Icon(if (saved) painterResource(R.drawable.ic_bookmark) else painterResource(R.drawable.ic_bookmark), null); Text(if (saved) "已收藏" else "收藏") }
                Box {
                    TextButton(onClick = { organize = true }) { Text("整理到目录") }
                    DropdownMenu(expanded = organize, onDismissRequest = { organize = false }) {
                        folders.forEach { folder -> DropdownMenuItem(text = { Text(folder.name) }, onClick = { organize = false; add(folder) }) }
                        DropdownMenuItem(text = { Text("保存为新目录") }, onClick = { organize = false; create() })
                    }
                }
            }
            Text("文件列表", style = MaterialTheme.typography.titleMedium)
            if (busy && state == null) CircularProgressIndicator()
            error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        }
        val files = state?.optJSONArray("files")
        items(files?.length() ?: 0, key = { files!!.getJSONObject(it).getInt("index") }) { index ->
            val file = files!!.getJSONObject(index)
            ResourceFileLine(file, busy || libraryBusy, play) { scope.launch { update("start") } }
        }
        item {
            val status = state?.optString("state").orEmpty()
            if (track.resourceTransport == "stream") {
                Button(onClick = { play(0) }, enabled = !libraryBusy, modifier = Modifier.fillMaxWidth()) { Text("在山海播放") }
            } else {
                LinearProgressIndicator(progress = { state?.optDouble("progress", 0.0)?.toFloat()?.coerceIn(0f, 1f) ?: 0f }, modifier = Modifier.fillMaxWidth().padding(vertical = 12.dp))
                Text(resourceStateLabel(status), style = MaterialTheme.typography.bodySmall)
                state?.optString("error")?.takeIf { it.isNotBlank() }?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                if (status == "complete") Text("下载完成 · 选择上面的音视频文件播放", style = MaterialTheme.typography.bodySmall)
                else Button(onClick = { scope.launch { update(when (status) { "downloading", "metadata" -> "pause"; "paused" -> "resume"; else -> "start" }) } }, enabled = !busy, modifier = Modifier.fillMaxWidth()) {
                    Text(when (status) { "downloading", "metadata" -> "暂停下载"; "paused" -> "继续下载"; else -> "下载全部" })
                }
            }
            if (state?.optString("savePath")?.isNotBlank() == true) ResourceStorageButton(source, state!!)
            TextButton(onClick = { scope.launch { update("status") } }, enabled = !busy) { Text("刷新文件 / 进度") }
        }
    }
}