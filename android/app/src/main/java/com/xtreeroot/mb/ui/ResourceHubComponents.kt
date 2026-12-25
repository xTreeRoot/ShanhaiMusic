package com.xtreeroot.mb.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import com.xtreeroot.mb.R
import androidx.compose.ui.res.painterResource
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.painter.Painter
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.xtreeroot.mb.music.Track
import com.xtreeroot.mb.plugin.*
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONObject

@Composable internal fun resourceMediaIcon(kind: String?): Painter = when (kind) {
    "music" -> painterResource(R.drawable.ic_music_note); "video" -> painterResource(R.drawable.ic_watch_video); "image" -> painterResource(R.drawable.ic_library_album); else -> painterResource(R.drawable.ic_description)
}
internal fun resourceMediaName(kind: String?) = when (kind) {
    "music" -> "音乐"; "video" -> "视频"; "image" -> "图片"; "mixed" -> "混合"; "subtitle" -> "字幕"; "software" -> "软件"; "book" -> "图书"; "text" -> "文本"; else -> "其他"
}
internal fun resourceStateLabel(state: String) = when (state) {
    "saving" -> "正在保存到所选目录"; "saveError" -> "文件已下载，保存失败"; "metadata" -> "获取文件列表"; "restoring" -> "正在恢复本地文件"; "checking" -> "正在核对本地文件"; "ready" -> "等待下载"; "downloading" -> "正在下载"; "paused" -> "已暂停"; "complete" -> "下载完成"; "error" -> "下载失败"; else -> state
}
@Composable internal fun ResourceSectionHeading(title: String, action: String, click: () -> Unit) {
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Text(title, Modifier.weight(1f), style = MaterialTheme.typography.titleMedium)
        TextButton(onClick = click) { Text(action, style = MaterialTheme.typography.labelMedium) }
    }
}
@Composable internal fun ResourceFolderGrid(folders: List<ResourceFolder>, open: (ResourceFolder) -> Unit) {
    if (folders.isEmpty()) Text("还没有目录", color = MaterialTheme.colorScheme.onSurfaceVariant)
    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
        folders.chunked(2).forEach { row -> Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            row.forEach { folder ->
                OutlinedCard(onClick = { open(folder) }, modifier = Modifier.weight(1f), shape = RoundedCornerShape(12.dp), colors = CardDefaults.outlinedCardColors(containerColor = Color.Transparent)) {
                    Column(Modifier.fillMaxWidth().padding(13.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Icon(painterResource(R.drawable.ic_folder), null, tint = MaterialTheme.colorScheme.primary)
                        Text(folder.name, style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        Text("${folder.resources.size} 条资源", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
            if (row.size == 1) Spacer(Modifier.weight(1f))
        } }
    }
}
@Composable internal fun ResourceHistoryRow(entry: ResourcePlaybackEntry, busy: Boolean, play: () -> Unit, remove: (() -> Unit)?) {
    Surface(color = Color.Transparent) {
        Row(Modifier.fillMaxWidth().padding(vertical = 12.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Icon(resourceMediaIcon(entry.track.resourceType), null, tint = MaterialTheme.colorScheme.primary)
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(7.dp)) {
                Text(entry.track.title, style = MaterialTheme.typography.titleSmall, maxLines = 2)
                Text("${resourceTime(entry.position)} / ${resourceTime(entry.duration)}", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                if (entry.duration > 0) LinearProgressIndicator(progress = { (entry.position.toFloat() / entry.duration).coerceIn(0f, 1f) }, modifier = Modifier.fillMaxWidth().height(3.dp))
            }
            OutlinedButton(onClick = play, enabled = !busy, contentPadding = PaddingValues(10.dp,6.dp)) {
                Icon(Icons.Outlined.PlayArrow, null, Modifier.size(16.dp)); Text(if (entry.resumePosition > 0) "继续观看" else "再次播放",style = MaterialTheme.typography.labelMedium)
            }
            if (remove != null) IconButton(onClick = remove, enabled = !busy) { Icon(Icons.Outlined.Close, "删除观看记录") }
        }
    }
}
@Composable internal fun ResourceFileLine(file: JSONObject, busy: Boolean, play: (Int) -> Unit,
    checked: Boolean? = null, select: () -> Unit = {}, open: (() -> Unit)? = null, download: (() -> Unit)? = null) {
    val context = LocalContext.current
    val kind = file.optString("mediaType")
    val ready = file.optString("path").let { it.isNotBlank() && it != "null" } || file.optString("url").let { it.isNotBlank() && it != "null" }
    val av = kind in listOf("music", "video")
    val streaming = file.optBoolean("streamable")
    val selection = if (checked == true) Modifier.border(2.dp, MaterialTheme.colorScheme.primary, RoundedCornerShape(16.dp)) else Modifier
    Row(Modifier.fillMaxWidth().oceanPanel(16.dp).then(selection).padding(start = 10.dp, end = 4.dp, top = 9.dp, bottom = 9.dp),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        Icon(resourceMediaIcon(kind), null, tint = MaterialTheme.colorScheme.primary)
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(file.optString("name"), maxLines = 3, style = MaterialTheme.typography.bodyMedium)
            val status = if (ready) "已下载" else if (file.optBoolean("selected")) "已加入下载" else if (av && streaming) "可边下边播" else "未下载"
            Text("${resourceMediaName(kind)} · ${android.text.format.Formatter.formatShortFileSize(context, file.optLong("size"))} · $status", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        if (checked != null) {
            val label = (if (checked) "取消选择 " else "选择 ") + file.optString("name")
            Checkbox(checked = checked, onCheckedChange = { select() }, enabled = !busy,
                modifier = Modifier.semantics { contentDescription = label })
        } else if (av) IconButton(onClick = { play(file.getInt("index")) }, enabled = (ready || streaming) && !busy) {
            Icon(Icons.Outlined.PlayArrow, if (ready) "在山海播放" else if (streaming) "边下边播" else "下载完成后可播放")
        } else if (open != null) TextButton(onClick = open, enabled = !busy) { Text(if (ready) "打开" else "预览") }
        if (checked == null && !ready && !file.optBoolean("selected") && download != null) {
            IconButton(onClick = download, enabled = !busy) { Icon(painterResource(R.drawable.ic_download), "下载") }
        }
    }
}
@Composable internal fun ResourceFolderFiles(source: PluginSource, track: Track, libraryBusy: Boolean, open: () -> Unit, play: (Int) -> Unit,
    preview: (Int) -> Unit, remove: () -> Unit) {
    var state by remember(source, track.id) { mutableStateOf<JSONObject?>(null) }
    var busy by remember(source, track.id) { mutableStateOf(false) }
    var error by remember(source, track.id) { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    suspend fun update(action: String, polling: Boolean = false) {
        if (busy) return
        if (!polling) busy = true
        try { state = source.resourceAction(track.sourceTrackId, action); error = null }
        catch (cancelled: CancellationException) { throw cancelled }
        catch (failure: Exception) { error = failure.message }
        finally { if (!polling) busy = false }
    }
    LaunchedEffect(source, track.id) {
        update("inspect")
        while (true) { delay(2000); if (state?.optString("state") in listOf("metadata", "restoring", "checking", "saving", "downloading")) update("status", polling = true) }
    }
    Column {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(track.title, Modifier.weight(1f).clickable(onClick = open), style = MaterialTheme.typography.titleSmall)
            TextButton(onClick = open) { Text("查看文件") }
            TextButton(onClick = remove, enabled = !libraryBusy) { Text("移出目录") }
        }
        val files = state?.optJSONArray("files")
        for (index in 0 until (files?.length() ?: 0)) {
            val file = files!!.getJSONObject(index)
            ResourceFileLine(file, busy || libraryBusy, play, open = if (source.manifest.torrent) ({ preview(file.getInt("index")) }) else null)
        }
        if (busy && state == null) LinearProgressIndicator(Modifier.fillMaxWidth())
        error?.let { Text(it, color = MaterialTheme.colorScheme.error); TextButton(onClick = { scope.launch { update("inspect") } }) { Text("重试") } }
        if (state != null && (files?.length() ?: 0) == 0) Text("正在获取文件列表", style = MaterialTheme.typography.bodySmall)
    }
}
@Composable internal fun ResourceTaskRow(source: PluginSource, entry: ResourceDownloadEntry, open: () -> Unit, change: suspend (String) -> Unit) {
    val state = entry.state
    var busy by remember { mutableStateOf(false) }
    var removing by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    fun act(action: String) {
        scope.launch {
            if (busy) return@launch
            busy = true
            try { change(action); error = null }
            catch (cancelled: CancellationException) { throw cancelled }
            catch (failure: Exception) { error = failure.message }
            finally { busy = false }
        }
    }
    if (removing) AlertDialog(onDismissRequest = { removing = false }, title = { Text("删除下载任务？") }, text = { Text("已下载文件会保留") },
        confirmButton = { TextButton(onClick = { removing = false; act("remove") }) { Text("删除任务") } },
        dismissButton = { TextButton(onClick = { removing = false }) { Text("取消") } })
    Column(Modifier.padding(vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(entry.resource.title, Modifier.clickable(onClick = open), maxLines = 2, style = MaterialTheme.typography.titleSmall)
        ResourceTransferProgress(state)
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(resourceStateLabel(state.optString("state")), Modifier.weight(1f), style = MaterialTheme.typography.labelSmall)
            TextButton(onClick = {
                if (state.optString("state") in listOf("complete", "saving")) open()
                else act(when (state.optString("state")) { "paused", "saveError" -> "resume"; "downloading", "metadata", "restoring", "checking" -> "pause"; else -> "start" })
            }, enabled = !busy) { Text(when (state.optString("state")) { "complete", "saving" -> "文件"; "saveError" -> "重试保存"; "paused" -> "继续"; "downloading", "metadata", "restoring", "checking" -> "暂停"; else -> "重试" }) }
        }
        Row(verticalAlignment = Alignment.CenterVertically) {
            if (state.optString("savePath").isNotBlank()) ResourceStorageButton(source, state)
            Spacer(Modifier.weight(1f))
            IconButton(onClick = { removing = true }, enabled = !busy) { Icon(Icons.Outlined.Delete, "删除下载任务") }
        }
        error?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error) }
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = .4f))
    }
}
private fun resourceTime(ms: Long) = "%02d:%02d".format(ms / 60_000, ms / 1_000 % 60)

@Composable internal fun ResourceStorageButton(source: PluginSource, state: JSONObject) {
    val context = LocalContext.current
    var error by remember(source, state.optString("id")) { mutableStateOf<String?>(null) }
    TextButton(onClick = {
        runCatching {
            val exported = source.runtime.exportedResourceFolder(state.optString("id"))
            if (exported != null) context.startActivity(android.content.Intent(android.content.Intent.ACTION_VIEW).setDataAndType(exported, android.provider.DocumentsContract.Document.MIME_TYPE_DIR).addFlags(android.content.Intent.FLAG_GRANT_READ_URI_PERMISSION))
            else com.xtreeroot.mb.storage.ResourceDocumentsProvider.openFolder(context, source.id, state.optString("savePath"))
        }
            .onFailure { error = it.message ?: "无法打开系统文件应用" }
    }) { Icon(painterResource(R.drawable.ic_folder), null, Modifier.size(18.dp)); Spacer(Modifier.width(6.dp)); Text("在文件中显示") }
    error?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error) }
}

/** 核对、恢复与传输分别展示，未拿到文件布局时不显示下载 0%。 */
@Composable internal fun ResourceTransferProgress(state: JSONObject) {
    val status = state.optString("state")
    if (status == "checking") {
        LinearProgressIndicator(progress = { state.optDouble("checkProgress", 0.0).toFloat().coerceIn(0f, 1f) }, modifier = Modifier.fillMaxWidth().height(4.dp))
    } else if (status !in listOf("metadata", "restoring", "saving")) {
        LinearProgressIndicator(progress = { state.optDouble("progress", 0.0).toFloat().coerceIn(0f, 1f) }, modifier = Modifier.fillMaxWidth().height(4.dp))
        Text("${(state.optDouble("progress", 0.0) * 100).toInt()}% · ${android.text.format.Formatter.formatShortFileSize(LocalContext.current, state.optLong("downloadRate"))}/s", style = MaterialTheme.typography.labelSmall)
    }
    state.optString("message").takeIf { it.isNotBlank() }?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
}
