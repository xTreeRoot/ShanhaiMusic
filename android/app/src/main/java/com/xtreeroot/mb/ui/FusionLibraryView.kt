package com.xtreeroot.mb.ui

import android.widget.Toast
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.painter.Painter
import androidx.compose.ui.graphics.vector.rememberVectorPainter
import androidx.compose.ui.unit.sp
import androidx.compose.ui.res.painterResource
import com.xtreeroot.mb.R
import com.xtreeroot.mb.ui.components.MBIconButton
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.xtreeroot.mb.MBApplication
import com.xtreeroot.mb.edge.*
import com.xtreeroot.mb.music.Track
import com.xtreeroot.mb.local.PortableAsset
import com.xtreeroot.mb.local.PortableImport
import com.xtreeroot.mb.local.localSourceId
import java.io.File
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import com.xtreeroot.mb.plugin.*
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch

internal class FusionLibraryModel(private val app: MBApplication, val binding: NodeBinding?, initial: FusionLibrary = FusionLibrary()) {
    var openedPlaylist by mutableStateOf<String?>(null)
    var openedPlatform by mutableStateOf<FusionLink?>(null)
    var doc by mutableStateOf(initial)
        private set
    var busy by mutableStateOf(false)
        private set
    var error by mutableStateOf<String?>(null)
        private set
    var artwork by mutableStateOf<Map<FusionRef, com.xtreeroot.mb.plugin.PluginImage>>(emptyMap())
        private set

    suspend fun run(work: suspend () -> Unit): Boolean {
        if (busy) return false
        busy = true
        error = null
        try {
            work()
            return true
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (failure: Exception) {
            error = failure.localizedMessage ?: "操作失败"
            return false
        } finally {
            busy = false
        }
    }

    suspend fun update(change: ((FusionLibrary) -> FusionLibrary)? = null) {
        val node = checkNotNull(binding) { "请先接入山海服务" }
        doc = app.nodeClient.fusionLibrary(node, change) { app.settings.nodeBinding.value === node }
    }

    suspend fun fetchMedia(item: FusionTrack): Track = withContext(Dispatchers.IO) {
        val node = checkNotNull(binding) { "请先接入山海服务" }
        val media = checkNotNull(item.media) { "文件尚未同步到服务" }
        val id = media.reference.sha256
        val existing = try { app.local.audio(id); true }
        catch (cancelled: CancellationException) { throw cancelled }
        catch (_: Exception) { false }
        if (existing) return@withContext item.track().copy(sourceId = localSourceId, sourceTrackId = id)
        val owner = item.ref.device.toByteArray(Charsets.UTF_8).joinToString("") { "%02x".format(it) }
        val staged = File.createTempFile("shanhai-media-", ".${media.extension}", app.cacheDir)
        try {
            DeviceBackupTransfer(app.nodeClient, node).download(owner, media.reference, staged)
            check(app.settings.nodeBinding.value === node) { "山海服务连接已切换" }
            val asset = PortableAsset("mb-import-${id}.audio", media.reference.bytes, id)
            app.local.restoreImport(staged, PortableImport(id, item.title, asset, "", false, 0)).track
        } finally { staged.delete() }
    }

    fun plugin(source: String) = app.musicSource(source) as? PluginSource

    suspend fun loadArtwork() {
        val found = mutableMapOf<FusionRef, com.xtreeroot.mb.plugin.PluginImage>()
        val links = doc.links
        for ((id, sourceLinks) in links.groupBy { it.ref.source }) {
            val source = plugin(id) ?: continue
            try {
                val revision = source.mediaRevision
                val page = source.catalog.load(PluginCatalogRequest.Collection(PluginCollection.Playlists, ""), 0)
                val entities = page.sections.flatMap { it.entities }
                for (link in sourceLinks) {
                    val cover = entities.firstOrNull { it.id == link.ref.id }?.image
                        ?: if (link.artwork.isBlank()) source.fusionPlaylistPage(link.ref.id, 0).first
                            .firstOrNull { it.artworkUrl != null }?.let {
                                com.xtreeroot.mb.plugin.PluginImage(checkNotNull(it.artworkUrl), it.artworkHeaders)
                            } else null
                    check(source.mediaRevision == revision) { "平台账号已切换" }
                    if (cover != null) found[link.ref] = cover
                }
            } catch (cancelled: CancellationException) { throw cancelled }
            catch (_: Exception) { }
        }
        if (doc.links != links) return
        artwork = found
    }

    suspend fun platformPlaylists(source: String): List<FusionLink> {
        val plugin = checkNotNull(plugin(source)) { "此插件尚未安装或已停用" }
        val request = PluginCatalogRequest.Collection(PluginCollection.Playlists, "")
        val result = mutableListOf<PluginEntity>()
        var offset = 0
        repeat(200) {
            val page = plugin.catalog.load(request, offset, refresh = true)
            result += page.sections.flatMap { it.entities }.filter { it.kind == PluginEntityKind.Playlist }
            val next = page.nextOffset ?: return result.distinctBy { it.id }.map {
                FusionLink(FusionRef(source, it.id), it.title,
                    if (it.image?.headers.isNullOrEmpty()) fusionArtwork(it.image?.url) else "", it.trackCount)
            }
            require(next > offset) { "平台歌单分页无效" }
            offset = next
        }
        error("平台歌单目录过大")
    }

    suspend fun platformTracks(link: FusionLink): List<Track> {
        val plugin = checkNotNull(plugin(link.ref.source)) { "此插件尚未安装或已停用" }
        val revision = plugin.mediaRevision
        val result = mutableListOf<Track>()
        var offset = 0
        repeat(200) {
            val (tracks, continuation) = plugin.fusionPlaylistPage(link.ref.id, offset)
            check(plugin.mediaRevision == revision) { "平台账号已切换" }
            result += tracks
            require(result.size <= 2500) { "平台歌单超过当前容量" }
            val next = continuation ?: return result
            require(next > offset) { "平台歌单分页无效" }
            offset = next
        }
        error("平台歌单分页过多")
    }
}

@Composable
internal fun LibraryCards(cards: List<LibraryCard>, modifier: Modifier = Modifier) {
    BoxWithConstraints(modifier.fillMaxWidth()) {
        val columns = if (maxWidth < 540.dp) 2 else (maxWidth / 179.dp).toInt().coerceAtLeast(2)
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            cards.chunked(columns).forEach { row ->
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    row.forEach { card ->
                        OutlinedCard(onClick = card.open, modifier = Modifier.weight(1f),
                            shape = RoundedCornerShape(10.dp),
                            colors = CardDefaults.outlinedCardColors(containerColor = librarySurface()),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.55f))) {
                            Box(Modifier.fillMaxWidth().aspectRatio(2.06f), contentAlignment = Alignment.Center) {
                                if (card.artwork == null) {
                                    val accent = libraryAccent()
                                    Box(Modifier.fillMaxSize().background(accent.copy(alpha = 0.12f)), contentAlignment = Alignment.Center) {
                                        Icon(painterResource(R.drawable.ic_music_note), null, Modifier.size(24.dp), tint = accent)
                                    }
                                } else Artwork(card.artwork, card.headers, Modifier.fillMaxSize(), shape = RoundedCornerShape(0.dp))
                            }
                            Column(Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 7.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                Text(card.title, maxLines = 1, overflow = TextOverflow.Ellipsis,
                                    style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
                                Text(card.subtitle, maxLines = 1, overflow = TextOverflow.Ellipsis,
                                    style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        }
                    }
                    repeat(columns - row.size) { Spacer(Modifier.weight(1f)) }
                }
            }
        }
    }
}

internal data class LibraryCard(val title: String, val subtitle: String, val artwork: String?, val headers: Map<String, String> = emptyMap(), val open: () -> Unit)


@Composable
internal fun FusionLibrarySections(model: FusionLibraryModel, connect: () -> Unit) {
    val context = LocalContext.current
    val app = context.applicationContext as MBApplication
    val installed by app.installedPlugins.collectAsStateWithLifecycle()
    val names = installed.filter { it.enabled }.associate { it.id to it.displayName }
    val scope = rememberCoroutineScope()
    LaunchedEffect(model.doc.links) { model.loadArtwork() }
    var create by remember { mutableStateOf(false) }
    var picker by remember { mutableStateOf(false) }
    var filter by remember { mutableStateOf("") }
    fun toast(value: String) { Toast.makeText(context, value, Toast.LENGTH_SHORT).show() }
    fun linked(action: () -> Unit) { if (model.binding == null) connect() else action() }
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(18.dp)) {
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            LibraryShelfHeading(mb("融合歌单", "Fusion Playlists"), mb("新建融合歌单", "New Fusion Playlist"), rememberVectorPainter(Icons.Default.Add)) { linked { create = true } }
            LibraryCards(model.doc.playlists.map { list ->
                LibraryCard(list.title, libraryItemCount(list.tracks.size, list.tracks.count { it.kind == "video" }),
                    list.artwork.ifBlank { null }) { model.openedPlaylist = list.id }
            })
        }
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            LibraryShelfHeading(mb("平台歌单", "Platform Playlists"), mb("添加平台歌单", "Add Platform Playlists"), painterResource(R.drawable.ic_plugin)) { linked { picker = true } }
            val platforms = model.doc.links.map { it.ref.source }.distinct()
            val active = filter.takeIf(platforms::contains).orEmpty()
            if (platforms.isNotEmpty()) Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                (listOf("") + platforms).forEach { id ->
                    LibraryFilterPill(if (id.isEmpty()) mb("全部", "All") else names[id] ?: id, active == id) { filter = id }
                }
            }
            if (model.doc.links.isEmpty()) {
                Text(mb("暂无平台歌单", "No Platform Playlists"), style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant)
            } else LibraryCards(model.doc.links.filter { active.isEmpty() || it.ref.source == active }.map { link ->
                val source = names[link.ref.source] ?: link.ref.source
                val subtitle = if (link.count > 0) source + " · " + mb("${link.count} 项", "${link.count} items") else source
                LibraryCard(link.title, subtitle, model.artwork[link.ref]?.url ?: link.artwork.ifBlank { null }, model.artwork[link.ref]?.headers.orEmpty()) { model.openedPlatform = link }
            })
            if (model.busy) LinearProgressIndicator(Modifier.fillMaxWidth())
            model.error?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error) }
        }
    }
    if (create) PlaylistNameDialog(mb("新建融合歌单", "New Fusion Playlist"), close = { create = false }) { name ->
        val id = fusionID()
        scope.launch {
            if (model.run { model.update { it.create(id, name.trim(), emptyList(), "") } }) { create = false; model.openedPlaylist = id; toast("歌单已创建") }
        }
    }
    if (picker) FusionPlatformPicker(model, names, close = { picker = false }, onSaved = { id ->
        picker = false
        model.openedPlaylist = id
        toast(if (id == null) "已加入资料库" else "已合并歌单")
    })
}

@Composable
internal fun FusionLibraryDetail(model: FusionLibraryModel, localTracks: Map<String, Track>, play: (List<Track>, Track) -> Unit) {
    val context = LocalContext.current
    val app = context.applicationContext as MBApplication
    val installed by app.installedPlugins.collectAsStateWithLifecycle()
    val names = installed.filter { it.enabled }.associate { it.id to it.displayName }
    val scope = rememberCoroutineScope()
    val list = model.doc.playlists.firstOrNull { it.id == model.openedPlaylist }
    val platform = model.openedPlatform
    fun leave() { model.openedPlaylist = null; model.openedPlatform = null }
    val removed = mb("已移除", "Removed")
    val unlinked = mb("已从资料库移除", "Removed from Library")
    fun toast(value: String) { Toast.makeText(context, value, Toast.LENGTH_SHORT).show() }
    BackHandler(onBack = ::leave)
    var kind by remember(list?.id, platform?.ref) { mutableStateOf(LibraryItemKind.All) }
    Column(Modifier.fillMaxSize()) {
        LibraryPageHeader(if (platform != null) mb("平台歌单", "Platform Playlists") else mb("融合歌单", "Fusion Playlists"), back = ::leave)
        if (model.busy) LinearProgressIndicator(Modifier.fillMaxWidth())
        model.error?.let { Text(it, Modifier.padding(horizontal = 16.dp), color = MaterialTheme.colorScheme.error) }
        if (list != null) {
            var rename by remember(list.id) { mutableStateOf(false) }
            var browse by remember(list.id) { mutableStateOf(false) }
            val visible = list.tracks.filter { kind.includes(it.kind == "video") }
            val available = visible.associate { item ->
                item.ref to when {
                    item.ref.device.isEmpty() -> item.track().takeIf { model.plugin(item.ref.source) != null }
                    item.ref.device == model.binding?.device -> localTracks[item.ref.id]
                    else -> null
                }
            }
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(start = 16.dp, end = 16.dp, bottom = 20.dp)) {
                item {
                    LibraryPlaylistBanner(list.title,
                        libraryItemCount(list.tracks.size, list.tracks.count { it.kind == "video" }) + " · " + mb("融合歌单", "Fusion Playlist"),
                        list.artwork.ifBlank { null }) {
                        LibraryActionIcon(mb("添加条目", "Add Tracks"), rememberVectorPainter(Icons.Default.Add),
                            LibraryActionTone.PrimaryCover, enabled = !model.busy) { browse = true }
                        LibraryMoreMenu(mb("歌单操作", "Playlist Actions"), banner = true) { close ->
                            DropdownMenuItem(text = { Text(mb("重命名", "Rename")) }, enabled = !model.busy, onClick = { close(); rename = true })
                        }
                    }
                    LibraryItemsHeading(kind) { kind = it }
                    val playable = available.values.filterNotNull().filterNot { it.isUnavailable }
                    SongListActions(playable, play = { playable.firstOrNull()?.let { play(playable, it) } })
                    if (visible.isEmpty()) EmptyMessage(mb("暂无条目", "No Playlist Items"))
                }
                items(visible, key = { it.ref.toString() }) { item ->
                    val track = available[item.ref]
                    val status = when {
                        track == null && item.media != null -> mb("服务文件 · 下载并播放", "Service file · Download and play")
                        item.ref.device.isNotEmpty() && track == null -> mb("源设备文件", "Source device file")
                        item.ref.device.isNotEmpty() -> mb("本机文件", "On this device")
                        track == null -> mb("需要插件", "Plugin required")
                        else -> mb("可从插件播放", "Plugin playback")
                    }
                    val source = when {
                        item.ref.device.isEmpty() -> names[item.ref.source] ?: item.ref.source
                        item.ref.device == model.binding?.device -> mb("本机", "Local")
                        else -> ""
                    }
                    LibraryMediaRow(item.track(), source, status, track != null,
                        !model.busy && (track != null || item.media != null), play = {
                        if (track != null) play(available.values.filterNotNull(), track)
                        else scope.launch {
                            var received: Track? = null
                            if (model.run { received = model.fetchMedia(item) }) received?.let { play(listOf(it), it) }
                        }
                    }) { close ->
                        DropdownMenuItem(text = { Text(mb("移除", "Remove")) }, enabled = !model.busy, onClick = {
                            close()
                            scope.launch {
                                if (model.run { model.update { it.edit(list.id) { row -> row.copy(tracks = row.tracks.filterNot { it.ref == item.ref }) } } })
                                    toast(removed)
                            }
                        })
                    }
                }
            }
            if (browse) FusionPlatformPicker(model, names, close = { browse = false }, onSaved = { browse = false }, target = list.id)
            if (rename) PlaylistNameDialog(mb("重命名歌单", "Rename Playlist"), list.title, close = { rename = false }) { name ->
                scope.launch {
                    if (model.run { model.update { current ->
                            require(current.playlists.none { it.id != list.id && it.title == name.trim() }) { "已经有同名歌单" }
                            current.edit(list.id) { row -> row.copy(title = name.trim()) }
                        } }) rename = false
                }
            }
        } else if (platform != null) {
            var tracks by remember(platform.ref) { mutableStateOf(emptyList<Track>()) }
            var selected by remember(platform.ref) { mutableStateOf<Track?>(null) }
            val source = names[platform.ref.source] ?: platform.ref.source
            val count = if (tracks.isEmpty() && platform.count > 0) mb("${platform.count} 项", "${platform.count} items")
                else libraryItemCount(tracks.size, tracks.count(Track::isLibraryVideo))
            val visible = tracks.filter { kind.includes(it.isLibraryVideo) }.distinctBy(Track::id)
            LaunchedEffect(platform.ref) { model.run { tracks = model.platformTracks(platform) } }
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(start = 16.dp, end = 16.dp, bottom = 20.dp)) {
                item {
                    LibraryPlaylistBanner(platform.title, "$count · $source", model.artwork[platform.ref]?.url ?: platform.artwork.ifBlank { null }, model.artwork[platform.ref]?.headers.orEmpty()) {
                        LibraryMoreMenu(mb("歌单操作", "Playlist Actions"), banner = true) { close ->
                            DropdownMenuItem(text = { Text(mb("从资料库移除", "Remove from Library")) }, enabled = !model.busy, onClick = {
                                close()
                                scope.launch {
                                    if (model.run { model.update { it.copy(links = it.links.filterNot { row -> row.ref == platform.ref }) } }) {
                                        leave()
                                        toast(unlinked)
                                    }
                                }
                            })
                        }
                    }
                    LibraryItemsHeading(kind) { kind = it }
                    SongListActions(visible, play = { visible.firstOrNull { !it.isUnavailable }?.let { play(visible, it) } })
                    if (!model.busy && model.error == null && visible.isEmpty()) EmptyMessage(mb("暂无条目", "No Playlist Items"))
                }
                items(visible, key = Track::id) { track ->
                    LibraryMediaRow(track, source, if (track.isUnavailable) mb("暂不可播", "Unavailable") else mb("可从插件播放", "Plugin playback"),
                        !track.isUnavailable, !track.isUnavailable, play = { play(visible, track) }) { close ->
                        DropdownMenuItem(text = { Text(mb("加入融合歌单", "Add to Fusion Playlist")) }, onClick = { close(); selected = track })
                    }
                }
            }
            selected?.let { FusionTrackPicker(model, it, false) { selected = null } }
        }
    }
}

internal val Track.isLibraryVideo: Boolean get() = resourceType == "video" || videoWidth > 0

@Composable
internal fun libraryItemCount(total: Int, videos: Int = 0): String {
    val songs = total - videos
    val songCount = mb("$songs 首歌", if (songs == 1) "1 song" else "$songs songs")
    val videoCount = mb("$videos 部视频", if (videos == 1) "1 video" else "$videos videos")
    return when {
        videos == 0 -> songCount
        songs == 0 -> videoCount
        else -> "$songCount · $videoCount"
    }
}

internal enum class LibraryItemKind(val chinese: String, val english: String) {
    All("全部", "All"), Audio("歌曲", "Songs"), Video("视频", "Videos");
    fun includes(video: Boolean): Boolean = this == All || (this == Video) == video
}

@Composable
internal fun LibraryItemsHeading(kind: LibraryItemKind, select: (LibraryItemKind) -> Unit) {
    Row(Modifier.fillMaxWidth().padding(top = 12.dp, bottom = 5.dp), verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(mb("歌单条目", "Playlist Items"), Modifier.weight(1f),
            style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
        LibraryItemKind.entries.forEach { LibraryFilterPill(mb(it.chinese, it.english), kind == it) { select(it) } }
    }
}

@Composable
internal fun LibraryPlaylistBanner(title: String, subtitle: String, artwork: String?, artworkHeaders: Map<String, String> = emptyMap(),
                                   actions: @Composable RowScope.() -> Unit) {
    Box(Modifier.fillMaxWidth().heightIn(min = 218.dp).clip(RoundedCornerShape(13.dp)).background(Color(0xFF35212E))) {
        if (artwork != null) {
            Artwork(artwork, artworkHeaders, Modifier.matchParentSize(), shape = RoundedCornerShape(0.dp))
            Box(Modifier.matchParentSize().background(Brush.verticalGradient(
                0f to Color(0x163B2934), 0.62f to Color(0xAD3B2934), 1f to Color(0xFF2A202A))))
        } else {
            Box(Modifier.matchParentSize().background(Brush.linearGradient(listOf(Color(0xFF894F55), Color(0xFF35212E)))))
        }
        Column(Modifier.align(Alignment.BottomStart).padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(title, color = Color(0xFFFFF8F1), fontSize = 34.sp, lineHeight = 39.sp, fontWeight = FontWeight.ExtraBold,
                maxLines = 2, overflow = TextOverflow.Ellipsis)
            Text(subtitle, color = Color(0xFFEFE4DD), style = MaterialTheme.typography.bodySmall)
            Row(Modifier.padding(top = 5.dp), horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically, content = actions)
        }
    }
}

internal enum class LibraryActionTone { Surface, Cover, PrimaryCover, Plain }

@Composable
internal fun LibraryActionIcon(label: String, icon: Painter, tone: LibraryActionTone = LibraryActionTone.Surface,
                               enabled: Boolean = true, click: () -> Unit) {
    val scheme = MaterialTheme.colorScheme
    val (fill, ink) = when (tone) {
        LibraryActionTone.Surface -> scheme.onSurface.copy(alpha = 0.055f) to scheme.onSurface
        LibraryActionTone.Cover -> Color.White.copy(alpha = 0.16f) to Color.White
        LibraryActionTone.PrimaryCover -> Color(0xFFFFF8EF) to Color(0xFF342329)
        LibraryActionTone.Plain -> Color.Transparent to scheme.onSurfaceVariant
    }
    MBIconButton(onClick = click, modifier = Modifier.size(44.dp), enabled = enabled,
        colors = IconButtonDefaults.iconButtonColors(containerColor = fill, contentColor = ink,
            disabledContainerColor = fill.copy(alpha = fill.alpha * 0.55f), disabledContentColor = ink.copy(alpha = 0.4f))) {
        Icon(icon, label, Modifier.size(18.dp))
    }
}

@Composable
private fun LibraryMediaRow(track: Track, source: String, status: String, ready: Boolean, enabled: Boolean, play: () -> Unit,
                            menu: @Composable ColumnScope.(() -> Unit) -> Unit) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Row(Modifier.weight(1f).heightIn(min = 51.dp).clickable(enabled = enabled, onClick = play),
            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(9.dp)) {
            Artwork(track, Modifier.size(36.dp))
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(track.title, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text(listOf(track.artist, if (track.isLibraryVideo) mb("视频", "Video") else mb("歌曲", "Song"), source).filter { it.isNotBlank() }.joinToString(" · "), maxLines = 2,
                    overflow = TextOverflow.Ellipsis, color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodySmall)
            }
        }
        Text(if (track.id in LocalCachedTrackIds.current) mb("已缓存", "Cached") else status, Modifier.padding(start = 6.dp).widthIn(max = 110.dp), maxLines = 2,
            overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.labelSmall,
            color = if (MaterialTheme.colorScheme.surface.luminance() < 0.5f) MaterialTheme.colorScheme.onSurfaceVariant
                else if (ready) Color(0xFF28624D) else Color(0xFF855A1F))
        LibraryMoreMenu(mb("曲目操作 ${track.title}", "Track Actions ${track.title}"), content = menu)
    }
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.55f))
}

@Composable
internal fun LibraryMoreMenu(label: String, banner: Boolean = false, content: @Composable ColumnScope.(() -> Unit) -> Unit) {
    var expanded by remember { mutableStateOf(false) }
    Box {
        LibraryActionIcon(label, rememberVectorPainter(Icons.Default.MoreVert),
            if (banner) LibraryActionTone.Cover else LibraryActionTone.Plain) { expanded = true }
        DropdownMenu(expanded, { expanded = false }) { content { expanded = false } }
    }
}

@Composable
internal fun librarySurface(): Color {
    val surface = MaterialTheme.colorScheme.surface
    return if (surface.luminance() > 0.5f) Color(0xFFFFFDFA) else surface
}

@Composable
private fun libraryAccent(): Color =
    if (MaterialTheme.colorScheme.surface.luminance() > 0.5f) Color(0xFF9F2237) else Color(0xFFF3A8B0)

@Composable
private fun LibraryFilterPill(label: String, selected: Boolean, click: () -> Unit) {
    val accent = libraryAccent()
    Text(label, Modifier.clip(CircleShape).background(if (selected) accent.copy(alpha = 0.12f) else Color.Transparent)
        .selectable(selected, onClick = click).padding(horizontal = 8.dp, vertical = 6.dp),
        style = MaterialTheme.typography.labelMedium,
        color = if (selected) accent else MaterialTheme.colorScheme.onSurfaceVariant)
}

@Composable
internal fun LibraryShelfHeading(title: String, action: String? = null, icon: Painter? = null, click: (() -> Unit)? = null) {
    Row(Modifier.fillMaxWidth().heightIn(min = 32.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(title, Modifier.weight(1f), style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
        if (action != null && icon != null && click != null) LibraryActionIcon(action, icon, click = click)
    }
}

@Composable
private fun FusionPlatformPicker(model: FusionLibraryModel, names: Map<String, String>, close: () -> Unit, onSaved: (String?) -> Unit, target: String? = null) {
    val scope = rememberCoroutineScope()
    var choices by remember { mutableStateOf(emptyList<FusionLink>()) }
    var checked by remember { mutableStateOf(emptyList<FusionLink>()) }
    var source by remember { mutableStateOf("") }
    var merging by remember { mutableStateOf(false) }
    if (merging) PlaylistNameDialog(mb("合并平台歌单", "Merge Platform Playlists"), close = { merging = false }) { name ->
        val id = fusionID()
        scope.launch {
            if (model.run {
                    val tracks = checked.flatMap { model.platformTracks(it).map { track -> track.fusionTrack() } }
                    model.update { it.create(id, name.trim(), tracks, checked.first().artwork) }
                }) onSaved(id) else merging = false
        }
    } else AlertDialog(onDismissRequest = { if (!model.busy) close() }, title = { Text(if (target == null) mb("添加平台歌单", "Add Platform Playlists") else mb("添加歌曲", "Add Songs")) }, text = {
        Column {
            Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                names.forEach { (id, name) ->
                    FilterChip(source == id, { source = id; choices = emptyList(); scope.launch { model.run { choices = model.platformPlaylists(id) } } },
                        label = { Text(name) }, enabled = !model.busy)
                }
            }
            Column(Modifier.heightIn(max = 320.dp).verticalScroll(rememberScrollState())) {
                choices.forEach { chosen ->
                    val selected = checked.any { it.ref == chosen.ref }
                    Row(Modifier.fillMaxWidth().clickable {
                        checked = if (selected) checked.filterNot { it.ref == chosen.ref } else checked + chosen
                    }, verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(selected, null, Modifier.padding(12.dp))
                        Text(chosen.title)
                    }
                }
            }
            Text(mb("已选 ${checked.size} 份歌单", "${checked.size} selected"), style = MaterialTheme.typography.bodySmall)
            model.error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        }
    }, confirmButton = {
        if (target != null) TextButton(enabled = checked.isNotEmpty() && !model.busy, onClick = { scope.launch {
            if (model.run {
                val tracks = checked.flatMap { model.platformTracks(it).map { track -> track.fusionTrack() } }
                model.update { current -> current.edit(target) { row -> row.copy(tracks = (row.tracks + tracks).distinctBy(FusionTrack::ref)) } }
            }) onSaved(target)
        } }) { Text(mb("添加到当前融合歌单", "Add to This Fusion Playlist")) }
        else TextButton(enabled = checked.size > 1 && !model.busy, onClick = { merging = true }) { Text(mb("合并为一个歌单", "Merge Playlists")) }
    }, dismissButton = {
        if (target != null) TextButton(enabled = !model.busy, onClick = close) { Text(mb("取消", "Cancel")) }
        else
        TextButton(enabled = checked.isNotEmpty() && !model.busy, onClick = { scope.launch {
            if (model.run { model.update { it.copy(links = (it.links + checked).distinctBy(FusionLink::ref)) } }) onSaved(null)
        } }) { Text(mb("分别加入资料库", "Add Separately")) }
    })
}

@Composable
internal fun FusionTrackPicker(model: FusionLibraryModel, track: Track, local: Boolean, close: () -> Unit) {
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    var creating by remember { mutableStateOf(false) }
    LaunchedEffect(model) { model.run { model.update() } }
    suspend fun save(id: String, title: String? = null) {
        val item = track.fusionTrack(if (local) model.binding?.device else null)
        var added = false
        if (model.run {
                model.update { library ->
                    if (title != null) library.create(id, title.trim(), listOf(item), "").also { added = true }
                    else library.edit(id) { list ->
                        added = list.tracks.none { it.ref == item.ref }; list.copy(tracks = (list.tracks + item).distinctBy(FusionTrack::ref))
                    }
                }
            }) {
            Toast.makeText(context, if (added) "已加入融合歌单" else "已经在歌单中", Toast.LENGTH_SHORT).show()
            close()
        }
    }
    if (creating) PlaylistNameDialog(mb("新建融合歌单", "New Fusion Playlist"), close = { creating = false }) { title ->
        scope.launch { save(fusionID(), title) }
    } else AlertDialog(onDismissRequest = { if (!model.busy) close() }, title = { Text(mb("加入融合歌单", "Add to Fusion Playlist")) }, text = {
        Column(Modifier.heightIn(max = 360.dp).verticalScroll(rememberScrollState())) {
            model.doc.playlists.forEach { list ->
                TextButton(enabled = !model.busy, onClick = { scope.launch { save(list.id) } }) { Text(list.title) }
            }
            model.error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        }
    }, confirmButton = { TextButton(enabled = !model.busy && model.binding != null, onClick = { creating = true }) { Text(mb("新建歌单", "New Playlist")) } },
        dismissButton = { TextButton(onClick = close) { Text(mb("取消", "Cancel")) } })
}

@Composable
private fun FusionBrowsePicker(model: FusionLibraryModel, playlist: FusionPlaylist, localTracks: List<Track>, close: () -> Unit) {
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    var selectedSource by remember { mutableStateOf<FusionRef?>(null) }
    var remoteTracks by remember { mutableStateOf(emptyList<Track>()) }
    var selected by remember { mutableStateOf(emptyList<FusionTrack>()) }
    val entries = if (selectedSource == null) localTracks else remoteTracks
    AlertDialog(onDismissRequest = { if (!model.busy) close() }, title = { Text(mb("添加条目", "Add Tracks")) }, text = {
        Column {
            Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                FilterChip(selectedSource == null, { selectedSource = null }, { Text(mb("本机文件", "On This Device")) }, enabled = !model.busy)
                model.doc.links.forEach { link ->
                    FilterChip(selectedSource == link.ref, {
                        selectedSource = link.ref
                        remoteTracks = emptyList()
                        scope.launch { model.run { remoteTracks = model.platformTracks(link) } }
                    }, { Text(link.title, maxLines = 1) }, enabled = !model.busy)
                }
            }
            LazyColumn(Modifier.heightIn(max = 300.dp)) {
                items(entries.distinctBy(Track::id), key = Track::id) { track ->
                    val item = track.fusionTrack(if (selectedSource == null) model.binding?.device else null)
                    val checked = selected.any { it.ref == item.ref }
                    Row(Modifier.fillMaxWidth().clickable {
                        selected = if (checked) selected.filterNot { it.ref == item.ref } else selected + item
                    }, verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(checked, null, Modifier.padding(10.dp))
                        Text(item.title)
                    }
                }
            }
            if (model.busy) LinearProgressIndicator(Modifier.fillMaxWidth())
            model.error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        }
    }, confirmButton = {
        TextButton(enabled = selected.isNotEmpty() && !model.busy, onClick = { scope.launch {
            if (model.run { model.update { it.edit(playlist.id) { row -> row.copy(tracks = (row.tracks + selected).distinctBy(FusionTrack::ref)) } } }) {
                Toast.makeText(context, "歌单已保存", Toast.LENGTH_SHORT).show()
                close()
            }
        } }) { Text(mb("加入歌单", "Add Tracks")) }
    }, dismissButton = { TextButton(enabled = !model.busy, onClick = close) { Text(mb("取消", "Cancel")) } })
}
