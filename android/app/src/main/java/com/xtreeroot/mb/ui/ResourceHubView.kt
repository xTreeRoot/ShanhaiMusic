package com.xtreeroot.mb.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.clickable
import androidx.compose.foundation.shape.RoundedCornerShape
import com.xtreeroot.mb.R
import androidx.compose.ui.res.painterResource
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.Alignment
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import com.xtreeroot.mb.music.Track
import com.xtreeroot.mb.plugin.*
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.text.DateFormat
import java.util.Date

/** 资源插件的通用原生工作区，业务存储与搜索请求都留在插件。 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable internal fun ResourceHubView(source: PluginSource, initialQuery: String = "", play: (List<Track>, Track) -> Unit) {
    val colors = MaterialTheme.colorScheme
    val dark = colors.surface.luminance() < .5f
    MaterialTheme(colorScheme = colors.copy(primary = if (dark) Color(0xFFFF7D89) else Color(0xFFD92F43),
        onPrimary = if (dark) Color(0xFF3B0710) else Color.White,
        primaryContainer = if (dark) Color(0xFF4B1924) else Color(0xFFFCE7EB),
        onPrimaryContainer = if (dark) Color(0xFFFFD9DE) else Color(0xFF8B1427))) {
        ResourceHubContent(source, initialQuery, play)
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable private fun ResourceHubContent(source: PluginSource, initialQuery: String, play: (List<Track>, Track) -> Unit) {
    var library by remember(source) { mutableStateOf(ResourceLibrarySnapshot()) }
    var tab by remember(source) { mutableIntStateOf(0) }
    var query by remember(source) { mutableStateOf(initialQuery) }
    var submittedQuery by remember(source) { mutableStateOf("") }
    var searchMediaType by remember(source) { mutableStateOf("") }
    var filter by remember(source) { mutableStateOf("") }
    var mediaType by remember(source) { mutableStateOf("") }
    var sort by remember(source) { mutableStateOf("seeders") }
    var searchSource by remember(source) { mutableStateOf("all") }
    var seeded by remember(source) { mutableStateOf(false) }
    var searchRevision by remember(source) { mutableIntStateOf(0) }
    var searchJob by remember(source) { mutableStateOf<Job?>(null) }
    var results by remember(source) { mutableStateOf<List<Track>?>(null) }
    var total by remember(source) { mutableIntStateOf(0) }
    var more by remember(source) { mutableStateOf(false) }
    var searchSources by remember(source) { mutableStateOf(emptyList<String>()) }
    var completedSources by remember(source) { mutableIntStateOf(0) }
    var warnings by remember(source) { mutableStateOf(emptyList<String>()) }
    var downloads by remember(source) { mutableStateOf(emptyList<ResourceDownloadEntry>()) }
    var selected by remember(source) { mutableStateOf<Track?>(null) }
    var folder by remember(source) { mutableStateOf<String?>(null) }
    var folderName by remember(source) { mutableStateOf("") }
    var folderUrl by remember(source) { mutableStateOf("") }
    var folderResource by remember(source) { mutableStateOf<String?>(null) }
    var renameId by remember(source) { mutableStateOf<String?>(null) }
    var historyEditor by remember(source) { mutableStateOf(false) }
    var editFolder by remember(source) { mutableStateOf(false) }
    var refreshing by remember(source) { mutableStateOf(false) }
    var downloadRevision by remember(source) { mutableIntStateOf(0) }
    var busy by remember(source) { mutableStateOf(false) }
    var failure by remember(source) { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val focus = LocalFocusManager.current
    val playPlaylist = LocalPlaylistPlayback.current
    val tabs = listOf("发现", "目录", "收藏", "下载", "观看历史")
    fun size(value: Long) = android.text.format.Formatter.formatShortFileSize(context, value)
    fun matches(text: String) = text.contains(filter, ignoreCase = true)
    suspend fun perform(action: String = "snapshot", values: JSONObject = JSONObject(), append: Boolean = false, resume: Long = 0, background: Boolean = false, openDirectLink: Boolean = false) {
        if (busy || background && refreshing) return
        val revision = downloadRevision
        val queryRevision = searchRevision
        if (background) refreshing = true else { busy = true; failure = null }
        try {
            val value = source.resourceLibrary(action, values)
            if (action == "search" && queryRevision != searchRevision) return
            if (background) {
                if (revision == downloadRevision) value.downloads?.let { downloads = it }
                return
            }
            library = value
            if (action == "createFolder") folder = null
            if (action in listOf("createFolder", "renameFolder")) { editFolder = false; folderResource = null; renameId = null; tab = 1; filter = "" }
            if (action == "removeFolder") folder = null
            value.searchTracks?.let { results = if (append) results.orEmpty() + it else it
                total = value.searchTotal; more = value.searchMore; searchSources = value.searchSources; completedSources = value.completedSearchSources; warnings = value.warnings
                val term = values.optString("query")
                if (tab == 0 && openDirectLink && it.size == 1 && (term.startsWith("magnet:", ignoreCase = true) ||
                        term.startsWith("https://", ignoreCase = true) && it[0].resourceTransport == "stream")) selected = it[0]
            }
            value.downloads?.let { downloads = it }
            value.playable?.let { track ->
                val queue = value.queue.ifEmpty { listOf(track) }
                if (playPlaylist != null) playPlaylist(source.id + "/resource/" + track.resourceParentId, queue, track, null, resume, false)
                else play(queue, track)
                selected = null
            }
        } catch (cancelled: CancellationException) { throw cancelled }
        catch (error: Exception) { if (action != "search" || queryRevision == searchRevision) failure = error.message ?: "资源操作失败" }
        finally { if (background) refreshing = false else if (action != "search" || queryRevision == searchRevision) busy = false }
    }
    fun change(action: String, values: JSONObject = JSONObject()) { scope.launch { perform(action, values) } }
    fun clearSearch() {
        searchRevision++
        searchJob?.let { it.cancel(); searchJob = null; busy = false }
        query = ""; submittedQuery = ""; results = null; more = false; total = 0
        searchSources = emptyList(); completedSources = 0; warnings = emptyList(); failure = null
        searchMediaType = ""; sort = "seeders"; searchSource = "all"; seeded = false
    }
    fun search(append: Boolean = false, refine: Boolean = false) {
        val term = (if (append || refine) submittedQuery else query).trim()
        if (term.isBlank() || busy) return
        focus.clearFocus()
        if (!append && !refine && term != submittedQuery) {
            searchMediaType = ""; searchSource = "all"; seeded = false
        }
        submittedQuery = term
        val revision = ++searchRevision
        val values = JSONObject().put("query", term).put("offset", if (append) results?.size ?: 0 else 0)
            .put("mediaType", searchMediaType).put("sort", sort).put("source", searchSource).put("hideNoSeeders", seeded)
        searchJob = scope.launch {
            perform("search", values, append, openDirectLink = !append && !refine)
            if (revision == searchRevision) searchJob = null
        }
    }
    fun playFile(id: String, index: Int, position: Long) {
        scope.launch { perform("playFile", JSONObject().put("resourceId", id).put("fileIndex", index), resume = position) }
    }
    suspend fun updateTask(track: Track, action: String) {
        downloadRevision++
        val state = source.resourceAction(track.sourceTrackId, action)
        downloads = if (action == "remove") downloads.filterNot { it.resource.id == track.id }
            else downloads.map { if (it.resource.id == track.id) ResourceDownloadEntry(it.resource, state) else it }
    }
    val row: @Composable (Track) -> Unit = { track ->
        ResourceHubRow(track, library.favorites.any { it.id == track.id }, busy,
            open = { selected = track }, primary = {
                if (track.resourceParentId != null) selected = track
                else if (track.resourceTransport == "stream") playFile(track.sourceTrackId, 0, 0)
                else scope.launch { try { source.resourceAction(track.sourceTrackId, "start") } catch (cancelled: CancellationException) { throw cancelled } catch (error: Exception) { failure = error.message } }
            }, favorite = {
                scope.launch {
                    if (!busy) { busy = true
                        try { source.resourceFavorite(track.sourceTrackId, library.favorites.none { it.id == track.id }); busy = false; perform() }
                        catch (cancelled: CancellationException) { throw cancelled }
                        catch (error: Exception) { failure = error.message }
                        finally { busy = false }
                    }
                }
            }, folders = library.folders, add = { value -> change("addToFolder", JSONObject().put("id", value.id).put("resourceId", track.sourceTrackId)) },
            create = { renameId = null; folderName = track.title; folderUrl = ""; folderResource = track.sourceTrackId; editFolder = true },
            remove = if (tab == 1 && folder != null) ({ change("removeFromFolder", JSONObject().put("id", folder).put("resourceId", track.sourceTrackId)) }) else null)
    }
    LaunchedEffect(source) {
        perform()
        if (submittedQuery.isEmpty() && query.isNotBlank()) search()
    }
    LaunchedEffect(source, tab) {
        while (tab == 3) { perform("downloads", background = true); delay(2000) }
    }
    Column(Modifier.fillMaxSize()) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp), verticalAlignment = Alignment.CenterVertically) {
            for (index in 0..3) {
                val selectedTab = tab == index
                Column(Modifier.weight(1f)) {
                    TextButton(onClick = { tab = index; filter = ""; mediaType = ""; change(if (index == 3) "downloads" else "snapshot") },
                        modifier = Modifier.fillMaxWidth().semantics { this.selected = selectedTab }, contentPadding = PaddingValues(0.dp),
                        colors = ButtonDefaults.textButtonColors(contentColor = if (selectedTab) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant)) {
                        Text(tabs[index], style = MaterialTheme.typography.labelLarge)
                    }
                    HorizontalDivider(thickness = 2.dp, color = if (selectedTab) MaterialTheme.colorScheme.primary else Color.Transparent)
                }
            }
            IconButton(onClick = { tab = 4; filter = ""; mediaType = ""; change("snapshot") }, modifier = Modifier.size(40.dp)) {
                Icon(painterResource(R.drawable.ic_library_recent), "观看历史")
            }
            IconButton(onClick = { renameId = null; folderName = ""; folderUrl = ""; folderResource = null; editFolder = true }, modifier = Modifier.size(40.dp)) {
                Icon(Icons.Outlined.Add, "新建目录")
            }
        }
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = .4f))
        Spacer(Modifier.height(8.dp))
        OutlinedTextField(value = if (tab == 0) query else filter, onValueChange = { if (tab == 0) query = it else filter = it },
            modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp), singleLine = true,
            shape = RoundedCornerShape(12.dp),
            colors = OutlinedTextFieldDefaults.colors(focusedContainerColor = MaterialTheme.colorScheme.onSurface.copy(alpha = .035f),
                unfocusedContainerColor = MaterialTheme.colorScheme.onSurface.copy(alpha = .035f)),
            leadingIcon = { Icon(Icons.Outlined.Search, null) },
            placeholder = { Text(if (tab == 0) "搜索资源，或粘贴磁力链接" else if (tab == 1 && folder != null) "搜索目录里的文件" else "在${tabs[tab]}中搜索", style = MaterialTheme.typography.bodyMedium) },
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search), keyboardActions = KeyboardActions(onSearch = { if (tab == 0) search() }),
            trailingIcon = {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    if ((if (tab == 0) query else filter).isNotEmpty()) IconButton(
                        onClick = { if (tab == 0) clearSearch() else filter = "" },
                        modifier = Modifier.size(36.dp)
                    ) { Icon(Icons.Outlined.Close, "清空搜索", Modifier.size(18.dp)) }
                    if (tab == 0) Button(onClick = { search() }, enabled = !busy && query.isNotBlank(),
                        modifier = Modifier.padding(end = 7.dp).semantics { contentDescription = "搜索资源" },
                        shape = RoundedCornerShape(8.dp), contentPadding = PaddingValues(horizontal = 12.dp)) { Text("搜索") }
                }
            })
        if (busy) LinearProgressIndicator(Modifier.fillMaxWidth().padding(top = 8.dp).semantics { contentDescription = "正在加载资源" })
        failure?.let { Text(it, Modifier.padding(16.dp), color = MaterialTheme.colorScheme.error) }
        LazyColumn(Modifier.weight(1f), contentPadding = PaddingValues(20.dp, 12.dp, 20.dp, 24.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            when (tab) {
                0 -> {
                    if (results != null) {
                        item {
                            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                Text("搜索结果 · $total 条", style = MaterialTheme.typography.bodySmall)
                                if (completedSources > 0) Text("$completedSources 个来源已完成",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = if (MaterialTheme.colorScheme.surface.luminance() < .5f) Color(0xFF7BDBA8) else Color(0xFF1D7352))
                            }
                        }
                        item {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                LazyRow(Modifier.weight(1f), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                    items(listOf("" to "全部", "music" to "音乐", "video" to "视频", "software" to "软件")) { (kind, label) ->
                                        val chosen = searchMediaType == kind
                                        val shape = RoundedCornerShape(8.dp)
                                        Text(label, Modifier.clip(shape)
                                            .background(if (chosen) MaterialTheme.colorScheme.primaryContainer else Color.Transparent)
                                            .clickable(enabled = !busy, role = Role.Button) { searchMediaType = kind; search(refine = true) }
                                            .semantics { this.selected = chosen }
                                            .padding(horizontal = 8.dp, vertical = 10.dp),
                                            color = if (chosen) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                                            style = MaterialTheme.typography.bodyMedium)
                                    }
                                }
                                var options by remember { mutableStateOf(false) }
                                Box {
                                    OutlinedButton(onClick = { options = true }, enabled = !busy, shape = RoundedCornerShape(8.dp),
                                        contentPadding = PaddingValues(horizontal = 9.dp)) {
                                        Text(when (sort) { "size" -> "体积最小"; "name" -> "按名称"; else -> "做种最多" })
                                        Icon(Icons.Outlined.ArrowDropDown, null, Modifier.size(18.dp))
                                    }
                                    DropdownMenu(expanded = options, onDismissRequest = { options = false }) {
                                        for ((key, label) in listOf("seeders" to "做种最多", "size" to "体积最小", "name" to "按名称")) {
                                            DropdownMenuItem(text = { Text(label) }, onClick = { options = false; sort = key; search(refine = true) })
                                        }
                                        HorizontalDivider()
                                        for ((key, label) in listOf("all" to "全部来源") + searchSources.map { it to it }) {
                                            DropdownMenuItem(text = { Text(label) }, onClick = { options = false; searchSource = key; search(refine = true) })
                                        }
                                        DropdownMenuItem(text = { Text(if (seeded) "显示无做种资源" else "只看有做种") },
                                            onClick = { options = false; seeded = !seeded; search(refine = true) })
                                    }
                                }
                            }
                            HorizontalDivider()
                        }
                        items(warnings) { Text(it, style = MaterialTheme.typography.bodySmall) }
                        items(results.orEmpty(), key = { it.id }) { row(it) }
                        if (results.isNullOrEmpty()) item {
                            Column(Modifier.fillMaxWidth().padding(top = 36.dp, bottom = 24.dp),
                                horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
                                Icon(Icons.Outlined.Search, null, Modifier.size(36.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
                                Text("没有找到相关资源", style = MaterialTheme.typography.titleMedium)
                                Text("试试英文名称，或减少关键词。", textAlign = TextAlign.Center, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                OutlinedButton(onClick = { clearSearch() }) { Text("清除筛选") }
                            }
                        }
                        if (more) item { TextButton(onClick = { search(true) }, enabled = !busy) { Text("加载更多") } }
                    } else {
                        item {
                            LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                                item { Text("最近", style = MaterialTheme.typography.labelSmall) }
                                items(library.searchHistory.take(3), key = { it.id }) { entry ->
                                    SuggestionChip(onClick = { query = entry.query; search() }, label = { Text(entry.label, maxLines = 1, modifier = Modifier.widthIn(max = 160.dp)) })
                                }
                                item { IconButton(onClick = { historyEditor = true }) { Icon(Icons.Outlined.MoreVert, "管理搜索历史") } }
                            }
                        }
                        library.playbackHistory.firstOrNull()?.let { entry ->
                            item {
                                ResourceSectionHeading("继续观看", "观看历史") { tab = 4; mediaType = ""; filter = ""; change("snapshot") }
                                ResourceHistoryRow(entry, busy, { playFile(entry.resourceId, entry.fileIndex, entry.resumePosition) }, null)
                            }
                        }
                        item {
                            ResourceSectionHeading("我的目录", "全部目录") { tab = 1; folder = null; filter = "" }
                            ResourceFolderGrid(library.folders.take(4)) { folder = it.id; filter = ""; tab = 1 }
                        }
                        item { ResourceSectionHeading("最近收藏", "全部收藏") { tab = 2; filter = ""; mediaType = "" } }
                        items(library.favorites.take(2), key = { "favorite-" + it.id }) { row(it) }
                    }
                }
                1 -> {
                    val current = library.folders.firstOrNull { it.id == folder }
                    if (current == null) item { ResourceFolderGrid(library.folders.filter { matches(it.name) }) { folder = it.id; filter = "" } }
                    else {
                        item {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                TextButton(onClick = { folder = null; filter = "" }) { Text("全部目录") }
                                Spacer(Modifier.weight(1f))
                                TextButton(onClick = { renameId = current.id; folderName = current.name; editFolder = true }) { Text("重命名") }
                                TextButton(onClick = { change("removeFolder", JSONObject().put("id", current.id)) }) { Text("删除目录") }
                            }
                            Text(current.name, style = MaterialTheme.typography.titleLarge)
                        }
                        item { ResourceChoice("类型", mediaType, listOf("" to "全部", "music" to "音乐", "video" to "视频", "image" to "图片", "other" to "其他")) { mediaType = it } }
                        val visible = current.resources.filter {
                            it.resourceParentId == null || (matches(it.title) && (mediaType.isEmpty() || it.resourceType == mediaType))
                        }
                        items(visible, key = { it.id }) { track ->
                            if (track.resourceParentId != null) row(track)
                            else ResourceFolderFiles(source, track, filter, mediaType, busy, { selected = track },
                                { playFile(track.sourceTrackId, it, 0) }, { change("removeFromFolder", JSONObject().put("id", current.id).put("resourceId", track.sourceTrackId)) })
                        }
                        if (current.resources.isEmpty()) item { Text("目录还是空的，可在资源详情中整理到此目录", color = MaterialTheme.colorScheme.onSurfaceVariant) }
                    }
                }
                2 -> {
                    items(library.favorites.filter { matches(it.title) }, key = { it.id }) { row(it) }
                    if (library.favorites.none { matches(it.title) }) item {
                        Text("没有匹配的资源")
                        if (filter.isNotBlank()) TextButton(onClick = { query = filter; filter = ""; mediaType = ""; tab = 0; search() }) { Text("全网搜这个词") }
                    }
                }
                3 -> {
                    if (source.manifest.torrent) item { ResourceDownloadLocationPicker(source) }
                    item {
                        ResourceSectionHeading("${downloads.size} 个任务", "全部暂停") {
                            scope.launch {
                                try {
                                    for (entry in downloads.filter { it.state.optString("state") in listOf("metadata", "restoring", "checking", "downloading") }) updateTask(entry.resource, "pause")
                                    perform("downloads", background = true)
                                } catch (cancelled: CancellationException) { throw cancelled }
                                catch (error: Exception) { failure = error.message }
                            }
                        }
                    }
                    items(downloads.filter { matches(it.resource.title) }, key = { it.resource.id }) { entry ->
                        ResourceTaskRow(source, entry, { selected = entry.resource }, change = { action -> updateTask(entry.resource, action) })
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
                            ResourceHistoryRow(entry, busy,
                                { playFile(entry.resourceId, entry.fileIndex, entry.resumePosition) },
                                { change("removePlaybackHistory", JSONObject().put("id", entry.id)) })
                        }
                    }
                    if (entries.isEmpty()) item { Text("暂无观看记录") }
                }
            }
        }

    }
    if (editFolder) AlertDialog(onDismissRequest = { editFolder = false }, title = { Text(if (renameId == null) "新建目录" else "重命名目录") },
        text = { Column {
            OutlinedTextField(folderName, { folderName = it }, label = { Text("目录名称") })
            if (renameId == null && folderResource == null) OutlinedTextField(folderUrl, { folderUrl = it }, label = { Text("可选：磁力或媒体地址") })
            failure?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        } }, confirmButton = { TextButton(onClick = {
            change(if (renameId == null) "createFolder" else "renameFolder", JSONObject().put("id", renameId).put("name", folderName).put("url", folderUrl).put("resourceId", folderResource))
        }, enabled = !busy && folderName.isNotBlank()) { Text("保存") } }, dismissButton = { TextButton(onClick = { editFolder = false }) { Text("取消") } })
    if (historyEditor) ModalBottomSheet(onDismissRequest = { historyEditor = false }) {
        LazyColumn(Modifier.fillMaxWidth().heightIn(max = 500.dp), contentPadding = PaddingValues(20.dp)) {
            item { Text("搜索历史", style = MaterialTheme.typography.titleLarge) }
            items(library.searchHistory, key = { it.id }) { entry -> Row(verticalAlignment = Alignment.CenterVertically) {
                TextButton(onClick = { query = entry.query; tab = 0; historyEditor = false; search() }, modifier = Modifier.weight(1f)) { Text(entry.label, maxLines = 2) }
                IconButton(onClick = { change("removeSearchHistory", JSONObject().put("id", entry.id)) }, enabled = !busy) { Icon(Icons.Outlined.Close, "删除历史") }
            } }
            item { TextButton(onClick = { change("clearSearchHistory") }, enabled = !busy) { Text("清空搜索历史") } }
        }
    }
    selected?.let { track -> ModalBottomSheet(onDismissRequest = { selected = null }) {
        ResourceHubDetail(track, source, busy, { index -> playFile(track.sourceTrackId, index, 0) }, library.favorites.any { it.id == track.id }, library.folders,
            library.supportsFileSelection, close = { selected = null }, favorite = { scope.launch { try { source.resourceFavorite(track.sourceTrackId, library.favorites.none { it.id == track.id }); perform() } catch (error: Exception) { failure = error.message } } },
            add = { value -> change("addToFolder", JSONObject().put("id", value.id).put("resourceId", track.sourceTrackId)) },
            create = { name -> selected = null; renameId = null; folderName = name; folderUrl = ""; folderResource = track.sourceTrackId; editFolder = true },
            collectionChanged = { change("snapshot") },
            resolved = { state ->
                if ((state.optJSONArray("files")?.length() ?: 0) > 0 && state.optString("name").isNotBlank()) {
                    val files = state.getJSONArray("files")
                    val kinds = (0 until files.length()).map { files.getJSONObject(it).optString("mediaType") }.filter { it in listOf("music", "video") }.toSet()
                    val kind = if (kinds.size > 1) "mixed" else kinds.firstOrNull() ?: track.resourceType
                    results = results?.map { if (it.id == track.id) it.copy(title = state.getString("name"), resourceSize = state.optLong("size", it.resourceSize ?: 0), resourceType = kind) else it }
                }
            })
    } }
}

@Composable private fun ResourceHubRow(track: Track, saved: Boolean, busy: Boolean, open: () -> Unit, primary: () -> Unit, favorite: () -> Unit,
                                     folders: List<ResourceFolder>, add: (ResourceFolder) -> Unit, create: () -> Unit, remove: (() -> Unit)?) {
    val context = LocalContext.current
    var menu by remember(track.id) { mutableStateOf(false) }
    Column {
        Row(Modifier.fillMaxWidth().padding(vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
            Surface(shape = RoundedCornerShape(10.dp), color = Color.Transparent) {
                Icon(resourceMediaIcon(track.resourceType), null, Modifier.padding(10.dp).size(22.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            Spacer(Modifier.width(12.dp))
            Column(Modifier.weight(1f).clickable(onClick = open), verticalArrangement = Arrangement.spacedBy(5.dp)) {
                Text(track.title, maxLines = 2, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.titleSmall)
                Text(listOfNotNull(resourceMediaName(track.resourceType), track.resourceSize?.let { android.text.format.Formatter.formatShortFileSize(context, it) },
                    track.resourceSeeders?.let { "$it 做种" }, track.resourceSources.joinToString(" · ").takeIf { it.isNotBlank() }).joinToString(" · "),
                    maxLines = 2, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            IconButton(onClick = favorite, enabled = !busy) { Icon(painterResource(R.drawable.ic_bookmark), if (saved) "取消收藏" else "收藏", tint = if (saved) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant) }
            IconButton(onClick = primary, enabled = !busy) {
                when {
                    track.resourceParentId != null -> Icon(painterResource(R.drawable.ic_description), "查看文件")
                    track.resourceTransport == "stream" -> Icon(painterResource(R.drawable.ic_watch_video), "播放")
                    else -> Icon(painterResource(R.drawable.ic_download), "下载")
                }
            }
            Box {
                IconButton(onClick = { menu = true }) { Icon(Icons.Outlined.MoreVert, "资源操作") }
                DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                    DropdownMenuItem(text = { Text(if (track.resourceTransport == "stream") "播放 / 文件" else "下载 / 文件") }, onClick = { menu = false; open() })
                    folders.forEach { value -> DropdownMenuItem(text = { Text("整理到 ${value.name}") }, onClick = { menu = false; add(value) }) }
                    DropdownMenuItem(text = { Text("保存为新目录") }, onClick = { menu = false; create() })
                    if (remove != null) DropdownMenuItem(text = { Text("从目录移除") }, onClick = { menu = false; remove() })
                }
            }
        }
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = .4f))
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
