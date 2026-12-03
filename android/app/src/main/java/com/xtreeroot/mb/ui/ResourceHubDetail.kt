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
import com.xtreeroot.mb.plugin.resourceLibrary
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject

@Composable internal fun ResourceHubDetail(track: Track, source: PluginSource, libraryBusy: Boolean, play: (Int) -> Unit,
    saved: Boolean, folders: List<ResourceFolder>, supportsFileSelection: Boolean, close: () -> Unit, favorite: () -> Unit, add: (ResourceFolder) -> Unit, create: (String) -> Unit, collectionChanged: () -> Unit, resolved: (JSONObject) -> Unit) {
    var state by remember(track.id) { mutableStateOf<JSONObject?>(null) }
    var busy by remember(track.id) { mutableStateOf(false) }
    var error by remember(track.id) { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    var organize by remember { mutableStateOf(false) }
    var selectingFiles by remember(track.id) { mutableStateOf(false) }
    var fileSelection by remember(track.id) { mutableStateOf(emptySet<Int>()) }
    var savingFiles by remember(track.id) { mutableStateOf(false) }
    var selectedFolderMenu by remember(track.id) { mutableStateOf(false) }
    var namingFolder by remember(track.id) { mutableStateOf(false) }
    var folderName by remember(track.id) { mutableStateOf("") }
    var savedFilesMessage by remember(track.id) { mutableStateOf<String?>(null) }

    fun saveFiles(action: String, folder: String? = null, name: String? = null) {
        if (fileSelection.isEmpty() || savingFiles) return
        val indices = fileSelection.sorted()
        val values = JSONObject().put("resourceId", track.sourceTrackId).put("fileIndices", JSONArray(indices))
        if (folder != null) values.put("id", folder)
        if (name != null) values.put("name", name)
        savingFiles = true
        scope.launch {
            try {
                source.resourceLibrary(action, values)
                savedFilesMessage = if (action == "favoriteFiles") "已收藏 ${indices.size} 个文件" else "已保存 ${indices.size} 个文件到目录"
                fileSelection = emptySet(); selectingFiles = false; error = null; collectionChanged()
            } catch (cancelled: CancellationException) { throw cancelled }
            catch (failure: Exception) { error = failure.message }
            finally { savingFiles = false }
        }
    }

    suspend fun update(action: String) {
        if (busy) return
        busy = true
        try { state = source.resourceAction(track.sourceTrackId, action); state?.let(resolved); error = null }
        catch (cancelled: CancellationException) { throw cancelled }
        catch (failure: Exception) { error = failure.message }
        finally { busy = false }
    }
    LaunchedEffect(track.id) {
        update("inspect")
        while (true) { delay(2000); if (state?.optString("state") in listOf("metadata", "restoring", "checking", "saving", "downloading")) update("status") }
    }
    val resolvedTitle = state?.takeIf { (it.optJSONArray("files")?.length() ?: 0) > 0 }?.optString("name")?.takeIf { it.isNotBlank() } ?: track.title
    if (namingFolder) AlertDialog(onDismissRequest = { namingFolder = false }, title = { Text("新建目录") },
        text = { OutlinedTextField(folderName, { folderName = it }, label = { Text("目录名称") }, singleLine = true) },
        confirmButton = { TextButton(enabled = folderName.isNotBlank(), onClick = { namingFolder = false; saveFiles("createFolder", name = folderName) }) { Text("保存") } },
        dismissButton = { TextButton(onClick = { namingFolder = false }) { Text("取消") } })

    LazyColumn(Modifier.fillMaxWidth().heightIn(max = 650.dp), contentPadding = PaddingValues(20.dp, 12.dp, 20.dp, 48.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        item {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(resolvedTitle, Modifier.weight(1f), style = MaterialTheme.typography.titleLarge)
                IconButton(onClick = close) { Icon(Icons.Outlined.Close, "关闭详情") }
            }
            Row {
                TextButton(onClick = favorite, enabled = !libraryBusy) { Icon(if (saved) painterResource(R.drawable.ic_bookmark) else painterResource(R.drawable.ic_bookmark), null); Text(if (saved) "已收藏" else "收藏") }
                Box {
                    TextButton(onClick = { organize = true }) { Text("整理到目录") }
                    DropdownMenu(expanded = organize, onDismissRequest = { organize = false }) {
                        folders.forEach { folder -> DropdownMenuItem(text = { Text(folder.name) }, onClick = { organize = false; add(folder) }) }
                        DropdownMenuItem(text = { Text("保存为新目录") }, onClick = { organize = false; create(resolvedTitle) })
                    }
                }
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("文件列表", Modifier.weight(1f), style = MaterialTheme.typography.titleMedium)
                if (selectingFiles) Text("已选 ${fileSelection.size} 项", style = MaterialTheme.typography.labelSmall)
                if (supportsFileSelection && track.resourceParentId == null && (state?.optJSONArray("files")?.length() ?: 0) > 0) {
                    TextButton(onClick = {
                        selectingFiles = !selectingFiles; fileSelection = emptySet(); savedFilesMessage = null
                    }, enabled = !savingFiles) { Text(if (selectingFiles) "取消选择" else "选择文件") }
                }
            }
            if (selectingFiles) Row(verticalAlignment = Alignment.CenterVertically) {
                TextButton(onClick = { saveFiles("favoriteFiles") }, enabled = fileSelection.isNotEmpty() && !savingFiles) { Text("收藏所选") }
                Box {
                    TextButton(onClick = { selectedFolderMenu = true }, enabled = fileSelection.isNotEmpty() && !savingFiles) { Text("整理所选到目录") }
                    DropdownMenu(expanded = selectedFolderMenu, onDismissRequest = { selectedFolderMenu = false }) {
                        folders.forEach { folder ->
                            DropdownMenuItem(text = { Text(folder.name) }, onClick = { selectedFolderMenu = false; saveFiles("addToFolder", folder.id) })
                        }
                        DropdownMenuItem(text = { Text("新建目录") }, onClick = { selectedFolderMenu = false; folderName = resolvedTitle; namingFolder = true })
                    }
                }
            }
            savedFilesMessage?.let { Text(it, style = MaterialTheme.typography.bodySmall) }
            if (busy && state == null) CircularProgressIndicator()
            if (state != null && (state?.optJSONArray("files")?.length() ?: 0) == 0 && track.resourceTransport != "stream") {
                Text("正在连接资源节点，获取名称与文件列表。暂时没有节点响应时可稍后重新解析。", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                TextButton(onClick = { scope.launch { update("inspect") } }, enabled = !busy) { Text("重新解析") }
            }
            error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        }
        val files = state?.optJSONArray("files")
        items(files?.length() ?: 0, key = { files!!.getJSONObject(it).getInt("index") }) { index ->
            val file = files!!.getJSONObject(index)
            val fileIndex = file.getInt("index")
            ResourceFileLine(file, busy || libraryBusy || savingFiles, play,
                checked = if (selectingFiles) fileIndex in fileSelection else null,
                select = { fileSelection = if (fileIndex in fileSelection) fileSelection - fileIndex else fileSelection + fileIndex }
            ) { scope.launch { update("start") } }
        }
        item {
            val status = state?.optString("state").orEmpty()
            if (track.resourceTransport == "stream") {
                Button(onClick = { play(0) }, enabled = !libraryBusy, modifier = Modifier.fillMaxWidth()) { Text("在山海播放") }
            } else {
                state?.let { ResourceTransferProgress(it) }
                Text(resourceStateLabel(status), style = MaterialTheme.typography.bodySmall)
                state?.optString("error")?.takeIf { it.isNotBlank() }?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                if (status == "complete") Text("下载完成 · 选择上面的音视频文件播放", style = MaterialTheme.typography.bodySmall)
                else if (status != "saving") Button(onClick = { scope.launch { update(when (status) { "downloading", "restoring", "checking" -> "pause"; "paused", "saveError" -> "resume"; else -> "start" }) } }, enabled = !busy, modifier = Modifier.fillMaxWidth()) {
                    Text(when (status) { "downloading", "restoring", "checking" -> "暂停下载"; "paused" -> "继续下载"; "saveError" -> "重试保存"; else -> "下载全部" })
                }
            }
            if (state?.optString("savePath")?.isNotBlank() == true) ResourceStorageButton(source, state!!)
            TextButton(onClick = { scope.launch { update("status") } }, enabled = !busy) { Text("刷新文件 / 进度") }
        }
    }
}
