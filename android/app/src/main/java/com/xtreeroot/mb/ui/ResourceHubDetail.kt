package com.xtreeroot.mb.ui

import android.content.Intent
import android.content.ActivityNotFoundException
import android.content.Context
import android.widget.Toast
import android.webkit.MimeTypeMap
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.core.content.FileProvider
import com.xtreeroot.mb.music.Track
import com.xtreeroot.mb.plugin.PluginSource
import com.xtreeroot.mb.plugin.resourceLibrary
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import java.io.File
import java.io.DataInputStream
import java.nio.charset.Charset
import org.json.JSONArray
import org.json.JSONObject

@Composable internal fun ResourceHubDetail(track: Track, source: PluginSource, libraryBusy: Boolean, play: (Int) -> Unit,
    saved: Boolean, folders: List<ResourceFolder>, supportsFileSelection: Boolean, initialPreviewIndex: Int?, close: () -> Unit,
    favorite: () -> Unit, add: (ResourceFolder) -> Unit, create: (String) -> Unit, collectionChanged: () -> Unit, resolved: (JSONObject) -> Unit) {
    var state by remember(track.id) { mutableStateOf<JSONObject?>(null) }
    var busy by remember(track.id) { mutableStateOf(false) }
    var error by remember(track.id) { mutableStateOf<String?>(null) }
    var previewFile by remember(track.id) { mutableStateOf<JSONObject?>(null) }
    var textPreview by remember(track.id) { mutableStateOf<Pair<String, String>?>(null) }
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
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

    suspend fun update(action: String, polling: Boolean = false) {
        if (busy) return
        if (!polling) busy = true
        try { state = source.resourceAction(track.sourceTrackId, action); state?.let(resolved); error = null }
        catch (cancelled: CancellationException) { throw cancelled }
        catch (failure: Exception) { error = failure.message }
        finally { if (!polling) busy = false }
    }
    LaunchedEffect(track.id) {
        update("inspect")
        val files = state?.optJSONArray("files")
        if (initialPreviewIndex != null && files != null) {
            previewFile = (0 until files.length()).asSequence().map(files::getJSONObject)
                .firstOrNull { it.optInt("index") == initialPreviewIndex }
        }
        while (true) { delay(2000); if (previewFile == null && state?.optString("state") in listOf("metadata", "restoring", "checking", "saving", "downloading")) update("status", polling = true) }
    }
    val resolvedTitle = state?.takeIf { (it.optJSONArray("files")?.length() ?: 0) > 0 }?.optString("name")?.takeIf { it.isNotBlank() } ?: track.title
    fun localDownload(id: String, index: Int) {
        if (busy) return
        busy = true
        scope.launch {
            try {
                source.runtime.downloadTorrentFile(id, index)
                state = source.resourceAction(track.sourceTrackId, "status")
                error = null
                Toast.makeText(context, "已加入后台下载", Toast.LENGTH_SHORT).show()
            } catch (cancelled: CancellationException) { throw cancelled }
            catch (failure: Exception) { error = failure.message }
            finally { busy = false }
        }
    }
    LaunchedEffect(previewFile) {
        val file = previewFile ?: return@LaunchedEffect
        val id = state?.optString("id").orEmpty()
        val index = file.getInt("index")
        val name = file.getString("name").substringAfterLast('/')
        error = null
        try {
            val local = withContext(Dispatchers.IO) { source.runtime.localTorrentFile(file.optString("path")) }
            if (name.substringAfterLast('.', "").lowercase() in setOf("txt", "md", "log", "csv", "srt", "vtt")) {
                val limit = 64 * 1024
                val size = file.optLong("size")
                val bytes = when {
                    size == 0L -> byteArrayOf()
                    local != null -> withContext(Dispatchers.IO) {
                        ByteArray(minOf(limit.toLong(), local.length()).toInt()).also { buffer ->
                            DataInputStream(local.inputStream()).use { it.readFully(buffer) }
                        }
                    }
                    else -> source.runtime.previewTorrentText(id, index, limit)
                }
                val text = decodeResourceText(bytes)
                textPreview = name to if (size > limit) "$text\n\n仅预览前 64 KB" else text
            } else {
                val ready = local ?: withTimeoutOrNull(30_000) {
                    source.runtime.downloadTorrentFile(id, index)
                    var target: File? = null
                    while (target == null) {
                        val snapshot = source.resourceAction(track.sourceTrackId, "status")
                        state = snapshot
                        val status = snapshot.optString("state")
                        check(status !in setOf("paused", "error")) { snapshot.optString("error").ifBlank { "请继续下载后重新预览" } }
                        val files = snapshot.optJSONArray("files")
                        val match = (0 until (files?.length() ?: 0)).asSequence()
                            .map { files!!.getJSONObject(it) }.firstOrNull { it.optInt("index") == index }
                        target = withContext(Dispatchers.IO) { match?.let { source.runtime.localTorrentFile(it.optString("path")) } }
                        if (target == null) delay(800)
                    }
                    target
                }
                if (ready != null) openResourceDocument(context, ready)
                else Toast.makeText(context, "下载完成后可打开", Toast.LENGTH_SHORT).show()
            }
        } catch (cancelled: CancellationException) { throw cancelled }
        catch (failure: Exception) { error = failure.message ?: "无法打开这个文件" }
        finally { if (previewFile === file) previewFile = null }
    }
    textPreview?.let { (name, text) ->
        AlertDialog(onDismissRequest = { textPreview = null }, title = { Text(name) },
            text = { Text(text, Modifier.heightIn(max = 420.dp).verticalScroll(rememberScrollState())) },
            confirmButton = { TextButton(onClick = { textPreview = null }) { Text("完成") } })
    }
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
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                FilledTonalButton(onClick = favorite, enabled = !libraryBusy) {
                    Icon(painterResource(R.drawable.ic_bookmark), null, Modifier.size(18.dp))
                    Text(if (saved) "已收藏" else "收藏", Modifier.padding(start = 6.dp))
                }
                Box {
                    OutlinedButton(onClick = { organize = true }) { Text("整理到目录") }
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
            if (previewFile != null) Row(verticalAlignment = Alignment.CenterVertically) {
                Text("正在准备预览", Modifier.weight(1f), style = MaterialTheme.typography.bodySmall)
                TextButton(onClick = { previewFile = null }) { Text("取消预览") }
            }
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
            ResourceFileLine(file, busy || libraryBusy || savingFiles || previewFile != null, play,
                checked = if (selectingFiles) fileIndex in fileSelection else null,
                select = { fileSelection = if (fileIndex in fileSelection) fileSelection - fileIndex else fileSelection + fileIndex },
                open = if (source.manifest.torrent) ({ previewFile = file }) else null,
                download = if (source.manifest.torrent) ({ state?.optString("id")?.let { localDownload(it, fileIndex) } })
                    else ({ scope.launch { update("start") } }),
            )
        }
        item {
            val status = state?.optString("state").orEmpty()
            if (track.resourceTransport == "stream") {
                Button(onClick = { play(0) }, enabled = !libraryBusy, modifier = Modifier.fillMaxWidth()) { Text("在山海播放") }
            } else {
                state?.let { ResourceTransferProgress(it) }
                Text(resourceStateLabel(status), style = MaterialTheme.typography.bodySmall)
                state?.optString("error")?.takeIf { it.isNotBlank() }?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                if (status == "complete") Text("所选文件已下载，可在上方打开", style = MaterialTheme.typography.bodySmall)
                else if (status != "saving") Button(onClick = { scope.launch { update(when (status) { "downloading", "restoring", "checking" -> "pause"; "paused", "saveError" -> "resume"; else -> "start" }) } }, enabled = !busy, modifier = Modifier.fillMaxWidth()) {
                    Text(when (status) { "downloading", "restoring", "checking" -> "暂停下载"; "paused" -> "继续下载"; "saveError" -> "重试保存"; else -> "下载全部" })
                }
            }
            if (state?.optString("savePath")?.isNotBlank() == true) ResourceStorageButton(source, state!!)
            TextButton(onClick = { scope.launch { update("status") } }, enabled = !busy) { Text("刷新文件 / 进度") }
        }
    }
}

private fun decodeResourceText(bytes: ByteArray): String {
    val bom = bytes.take(2).map(Byte::toUByte)
    if (bom == listOf(0xffu.toUByte(), 0xfeu.toUByte()) || bom == listOf(0xfeu.toUByte(), 0xffu.toUByte())) {
        return bytes.toString(Charsets.UTF_16)
    }
    val utf8 = bytes.toString(Charsets.UTF_8).removePrefix("\uFEFF")
    if ('\uFFFD' !in utf8.trimEnd('\uFFFD')) return utf8.trimEnd('\uFFFD')
    return bytes.toString(Charset.forName("GB18030"))
}

private fun openResourceDocument(context: Context, file: File) {
    val uri = FileProvider.getUriForFile(context, "${context.packageName}.files", file)
    val extension = file.extension.lowercase()
    val mime = MimeTypeMap.getSingleton().getMimeTypeFromExtension(extension)
        ?: if (extension == "epub") "application/epub+zip" else "application/octet-stream"
    val view = Intent(Intent.ACTION_VIEW).setDataAndType(uri, mime).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
    try { context.startActivity(view) }
    catch (_: ActivityNotFoundException) {
        val share = Intent(Intent.ACTION_SEND).setType(mime).putExtra(Intent.EXTRA_STREAM, uri)
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        context.startActivity(Intent.createChooser(share, "用其他 App 打开"))
    }
}
