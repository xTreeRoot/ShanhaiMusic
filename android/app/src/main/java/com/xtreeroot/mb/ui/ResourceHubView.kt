package com.xtreeroot.mb.ui

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import com.xtreeroot.mb.music.Track
import com.xtreeroot.mb.plugin.*
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.text.DateFormat
import java.util.Date

/** 资源插件的通用原生工作区，业务存储与搜索请求都留在插件。 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable internal fun ResourceHubView(source: PluginSource, play: (List<Track>, Track) -> Unit) {
    var library by remember(source) { mutableStateOf(ResourceLibrarySnapshot()) }
    var tab by remember(source) { mutableIntStateOf(0) }
    var query by remember(source) { mutableStateOf("") }
    var filter by remember(source) { mutableStateOf("") }
    var mediaType by remember(source) { mutableStateOf("") }
    var sort by remember(source) { mutableStateOf("seeders") }
    var searchSource by remember(source) { mutableStateOf("all") }
    var seeded by remember(source) { mutableStateOf(false) }
    var results by remember(source) { mutableStateOf<List<Track>?>(null) }
    var total by remember(source) { mutableIntStateOf(0) }
    var more by remember(source) { mutableStateOf(false) }
    var searchSources by remember(source) { mutableStateOf(emptyList<String>()) }
    var warnings by remember(source) { mutableStateOf(emptyList<String>()) }
    var downloads by remember(source) { mutableStateOf(emptyList<ResourceDownloadEntry>()) }
    var selected by remember(source) { mutableStateOf<Track?>(null) }
    var folder by remember(source) { mutableStateOf<String?>(null) }
    var folderName by remember(source) { mutableStateOf("") }
    var folderUrl by remember(source) { mutableStateOf("") }
    var folderResource by remember(source) { mutableStateOf<String?>(null) }
    var editFolder by remember(source) { mutableStateOf(false) }
    var busy by remember(source) { mutableStateOf(false) }
    var failure by remember(source) { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val playPlaylist = LocalPlaylistPlayback.current
    val tabs = listOf("发现", "目录", "收藏", "下载", "观看历史")
    fun size(value: Long) = android.text.format.Formatter.formatShortFileSize(context, value)
    fun matches(text: String) = text.contains(filter, ignoreCase = true)
    suspend fun perform(action: String = "snapshot", values: JSONObject = JSONObject(), append: Boolean = false, resume: Long = 0) {
        if (busy) return
        busy = true; failure = null
        try {
            val value = source.resourceLibrary(action, values)
            library = value
            value.searchTracks?.let { results = if (append) results.orEmpty() + it else it
                total = value.searchTotal; more = value.searchMore; searchSources = value.searchSources; warnings = value.warnings }
            value.downloads?.let { downloads = it }
            value.playable?.let { track ->
                val queue = value.queue.ifEmpty { listOf(track) }
                if (playPlaylist != null) playPlaylist(source.id + "/resource/" + track.resourceParentId, queue, track, null, resume, false)
                else play(queue, track)
                selected = null
            }
        } catch (cancelled: CancellationException) { throw cancelled }
        catch (error: Exception) { failure = error.message ?: "资源操作失败" }
        finally { busy = false }
    }
    fun change(action: String, values: JSONObject = JSONObject()) { scope.launch { perform(action, values) } }
    fun search(append: Boolean = false) {
        if (query.isBlank()) return
        scope.launch { perform("search", JSONObject().put("query", query).put("offset", if (append) results?.size ?: 0 else 0)
            .put("mediaType", mediaType).put("sort", sort).put("source", searchSource).put("hideNoSeeders", seeded), append) }
    }
    fun playFile(id: String, index: Int, position: Long) {
        scope.launch { perform("playFile", JSONObject().put("resourceId", id).put("fileIndex", index), resume = position) }
    }
    val row: @Composable (Track) -> Unit = { track ->
        ResourceHubRow(track, library.favorites.any { it.id == track.id }, busy,
            open = { selected = track }, favorite = {
                scope.launch {
                    if (!busy) { busy = true
                        try { source.resourceFavorite(track.sourceTrackId, library.favorites.none { it.id == track.id }); busy = false; perform() }
                        catch (cancelled: CancellationException) { throw cancelled }
                        catch (error: Exception) { failure = error.message }
                        finally { busy = false }
                    }
                }
            }, folders = library.folders, add = { value -> change("addToFolder", JSONObject().put("id", value.id).put("resourceId", track.sourceTrackId)) },
            create = { folder = null; folderName = track.title; folderUrl = ""; folderResource = track.sourceTrackId; editFolder = true },
            remove = if (tab == 1 && folder != null) ({ change("removeFromFolder", JSONObject().put("id", folder).put("resourceId", track.sourceTrackId)) }) else null)
    }
    LaunchedEffect(source) { perform() }
    LaunchedEffect(source, tab) {
        while (tab == 3) { perform("downloads"); delay(2000) }
    }
    Column(Modifier.fillMaxSize()) {
        LazyRow(contentPadding = PaddingValues(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            items(tabs.indices.toList()) { index -> FilterChip(selected = tab == index, onClick = { tab = index; filter = ""; mediaType = ""; change(if (index == 3) "downloads" else "snapshot") }, label = { Text(tabs[index]) }) }
        }
        OutlinedTextField(value = if (tab == 0) query else filter, onValueChange = { if (tab == 0) query = it else filter = it },
            modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp), singleLine = true,
            label = { Text(if (tab == 0) "关键词、磁力或 HTTPS 媒体地址" else "在${tabs[tab]}中搜索") },
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search), keyboardActions = KeyboardActions(onSearch = { if (tab == 0) search() }),
            trailingIcon = { if (tab == 0) TextButton(onClick = { search() }, enabled = !busy) { Text("搜索") } })
        if (busy) LinearProgressIndicator(Modifier.fillMaxWidth().padding(top = 8.dp))
        failure?.let { Text(it, Modifier.padding(16.dp), color = MaterialTheme.colorScheme.error) }
        if (library.undoAvailable) TextButton(onClick = { change("undo") }, enabled = !busy) { Text("撤销删除") }
        LazyColumn(Modifier.weight(1f), contentPadding = PaddingValues(16.dp, 8.dp, 16.dp, 100.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            when (tab) {
                0 -> {
                    item {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            ResourceChoice("类型", mediaType, listOf("" to "全部", "music" to "音乐", "video" to "视频", "mixed" to "混合", "other" to "其他")) { mediaType = it; search() }
                            ResourceChoice("排序", sort, listOf("seeders" to "做种数", "size" to "大小", "name" to "名称")) { sort = it; search() }
                            ResourceChoice("来源", searchSource, listOf("all" to "全部") + searchSources.map { it to it }) { searchSource = it; search() }
                        }
                        Row { Checkbox(checked = seeded, onCheckedChange = { seeded = it; search() }); Text("隐藏无做种资源", Modifier.padding(top = 12.dp)) }
                    }
                    if (results != null) {
                        item { TextButton(onClick = { results = null }) { Text("返回发现") }; Text("搜索结果 ${results?.size} / $total", style = MaterialTheme.typography.titleMedium) }
                        items(warnings) { Text(it, style = MaterialTheme.typography.bodySmall) }
                        items(results.orEmpty(), key = { it.id }) { row(it) }
                        if (results.isNullOrEmpty()) item { Text("没有匹配的资源") }
                        if (more) item { TextButton(onClick = { search(true) }, enabled = !busy) { Text("加载更多") } }
                    } else {
                        item { Row { Text("搜索历史", Modifier.weight(1f), style = MaterialTheme.typography.titleMedium); TextButton(onClick = { change("clearSearchHistory") }, enabled = !busy) { Text("清空") } } }
                        items(library.searchHistory, key = { it.id }) { entry -> Row {
                            TextButton(onClick = { query = entry.query; search() }, modifier = Modifier.weight(1f)) { Text(entry.label, maxLines = 2) }
                            TextButton(onClick = { change("removeSearchHistory", JSONObject().put("id", entry.id)) }) { Text("删除") }
                        } }
                        item { Text("常用目录", style = MaterialTheme.typography.titleMedium) }
                        items(library.folders.take(5), key = { "folder-" + it.id }) { value -> TextButton(onClick = { folder = value.id; tab = 1; if (value.resources.size == 1) selected = value.resources.first() }) { Text(value.name) } }
                        item { Text("最近收藏", style = MaterialTheme.typography.titleMedium) }
                        items(library.favorites.take(5), key = { "favorite-" + it.id }) { row(it) }
                    }
                }
                1 -> {
                    item { TextButton(onClick = { folder = null; folderName = ""; folderUrl = ""; folderResource = null; editFolder = true }) { Text("新建目录") } }
                    val current = library.folders.firstOrNull { it.id == folder }
                    if (current == null) items(library.folders.filter { matches(it.name) }, key = { it.id }) { value ->
                        OutlinedButton(onClick = { folder = value.id; if (value.resources.size == 1) selected = value.resources.first() }, modifier = Modifier.fillMaxWidth()) { Text("${value.name} · ${value.resources.size}") }
                    } else {
                        item { Row {
                            TextButton(onClick = { folder = null }) { Text("全部目录") }
                            TextButton(onClick = { folderName = current.name; editFolder = true }) { Text("重命名") }
                            TextButton(onClick = { change("removeFolder", JSONObject().put("id", current.id)); folder = null }) { Text("删除目录") }
                        }; Text(current.name, style = MaterialTheme.typography.titleLarge) }
                        items(current.resources.filter { matches(it.title) }, key = { it.id }) { row(it) }
                    }
                }
                2 -> {
                    items(library.favorites.filter { matches(it.title) }, key = { it.id }) { row(it) }
                    if (library.favorites.isEmpty()) item { Text("暂无收藏") }
                }
                3 -> {
                    items(downloads.filter { matches(it.resource.title) }, key = { it.resource.id }) { entry ->
                        row(entry.resource)
                        LinearProgressIndicator(progress = { entry.state.optDouble("progress", 0.0).toFloat().coerceIn(0f, 1f) }, modifier = Modifier.fillMaxWidth())
                        Text("${entry.state.optString("state")} · ${size(entry.state.optLong("downloaded"))} / ${size(entry.state.optLong("size"))} · ${size(entry.state.optLong("downloadRate"))}/s", style = MaterialTheme.typography.bodySmall)
                    }
                    if (downloads.isEmpty()) item { Text("暂无下载任务") }
                }
                4 -> {
                    item { Row {
                        ResourceChoice("类型", mediaType, listOf("" to "全部", "music" to "音乐", "video" to "视频")) { mediaType = it }
                        TextButton(onClick = { change("clearPlaybackHistory") }, enabled = !busy) { Text("清空观看历史") }
                    } }
                    val entries = library.playbackHistory.filter { matches(it.track.title) && (mediaType.isEmpty() || it.track.resourceType == mediaType) }
                    entries.groupBy { DateFormat.getDateInstance().format(Date(it.updatedAt)) }.forEach { (date, values) ->
                        item(key = date) { Text(date, style = MaterialTheme.typography.titleMedium) }
                        items(values, key = { it.id }) { entry ->
                            Column {
                                Text(entry.track.title, maxLines = 2)
                                Text("${resourceClock(entry.position)} / ${resourceClock(entry.duration)}", style = MaterialTheme.typography.bodySmall)
                                Row {
                                    TextButton(onClick = { playFile(entry.resourceId, entry.fileIndex, entry.position) }, enabled = !busy) { Text("继续播放") }
                                    TextButton(onClick = { change("removePlaybackHistory", JSONObject().put("id", entry.id)) }, enabled = !busy) { Text("删除") }
                                }
                            }
                        }
                    }
                    if (entries.isEmpty()) item { Text("暂无观看记录") }
                }
            }
        }
    }
    if (editFolder) AlertDialog(onDismissRequest = { editFolder = false }, title = { Text(if (folder == null) "新建目录" else "重命名目录") },
        text = { Column {
            OutlinedTextField(folderName, { folderName = it }, label = { Text("目录名称") })
            if (folder == null && folderResource == null) OutlinedTextField(folderUrl, { folderUrl = it }, label = { Text("可选：磁力或媒体地址") })
        } }, confirmButton = { TextButton(onClick = {
            change(if (folder == null) "createFolder" else "renameFolder", JSONObject().put("id", folder).put("name", folderName).put("url", folderUrl).put("resourceId", folderResource)); editFolder = false
        }, enabled = !busy && folderName.isNotBlank()) { Text("保存") } }, dismissButton = { TextButton(onClick = { editFolder = false }) { Text("取消") } })
    selected?.let { track -> ModalBottomSheet(onDismissRequest = { selected = null }) {
        ResourceHubDetail(track, source, busy, { index -> playFile(track.sourceTrackId, index, 0) })
    } }
}

@Composable private fun ResourceHubRow(track: Track, saved: Boolean, busy: Boolean, open: () -> Unit, favorite: () -> Unit,
                                     folders: List<ResourceFolder>, add: (ResourceFolder) -> Unit, create: () -> Unit, remove: (() -> Unit)?) {
    val context = LocalContext.current
    var menu by remember(track.id) { mutableStateOf(false) }
    ElevatedCard(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            TextButton(onClick = open, contentPadding = PaddingValues(0.dp)) { Text(track.title, maxLines = 3, style = MaterialTheme.typography.titleMedium) }
            Text(listOfNotNull(track.resourceType, track.resourceSize?.let { android.text.format.Formatter.formatShortFileSize(context, it) },
                track.resourceSeeders?.let { "做种 $it" }, track.resourceSources.joinToString(" / ").takeIf { it.isNotBlank() }).joinToString(" · "), style = MaterialTheme.typography.bodySmall)
            Row {
                TextButton(onClick = favorite, enabled = !busy) { Text(if (saved) "已收藏" else "收藏") }
                TextButton(onClick = open) { Text(if (track.resourceTransport == "stream") "播放详情" else "下载 / 文件") }
                Box { TextButton(onClick = { menu = true }) { Text("目录") }
                    DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                        folders.forEach { folder -> DropdownMenuItem(text = { Text(folder.name) }, onClick = { menu = false; add(folder) }) }
                        DropdownMenuItem(text = { Text("保存为新目录") }, onClick = { menu = false; create() })
                        if (remove != null) DropdownMenuItem(text = { Text("从目录移除") }, onClick = { menu = false; remove() })
                    }
                }
            }
        }
    }
}
@Composable private fun ResourceChoice(label: String, value: String, choices: List<Pair<String, String>>, choose: (String) -> Unit) {
    var expanded by remember { mutableStateOf(false) }
    Box {
        OutlinedButton(onClick = { expanded = true }) { Text(choices.firstOrNull { it.first == value }?.second ?: label) }
        DropdownMenu(expanded = expanded, onDismissRequest = { expanded = false }) { choices.forEach { (id, name) ->
            DropdownMenuItem(text = { Text(name) }, onClick = { expanded = false; choose(id) })
        } }
    }
}
private fun resourceClock(ms: Long) = "%02d:%02d".format(ms / 60_000, ms / 1_000 % 60)
