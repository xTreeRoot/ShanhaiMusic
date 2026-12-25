package com.xtreeroot.mb.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.ui.res.painterResource
import com.xtreeroot.mb.R
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.Alignment
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.text.style.TextOverflow
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.xtreeroot.mb.MBApplication
import com.xtreeroot.mb.music.Track
import com.xtreeroot.mb.ui.components.MBAlertDialog
import com.xtreeroot.mb.ui.components.MBDropdownMenu
import com.xtreeroot.mb.ui.components.MBMenuItem
import com.xtreeroot.mb.ui.components.MBTextButton

internal val LocalEnqueueTracks = staticCompositionLocalOf<(List<Track>) -> Unit> { {} }

/** 列表顶部的播放、主动缓存和批量入口；只处理当前列表，不触发播放副作用。 */
@Composable
internal fun SongListActions(tracks: List<Track>, play: () -> Unit, shuffle: (() -> Unit)? = null, pages: com.xtreeroot.mb.playback.PlaybackPages? = null, collectionID: String? = null) {
    val app = LocalContext.current.applicationContext as MBApplication
    val active by app.offline.transfers.collectAsStateWithLifecycle()
    val reading by app.offline.readingCacheLists.collectAsStateWithLifecycle()
    val failure by app.offline.error.collectAsStateWithLifecycle()
    val enqueue = LocalEnqueueTracks.current
    var menu by remember { mutableStateOf(false) }
    var selecting by remember { mutableStateOf(false) }
    var batchTracks by remember { mutableStateOf(tracks) }
    var readingSelection by remember { mutableStateOf(false) }
    var selectionIssue by remember { mutableStateOf<String?>(null) }
    var selected by remember { mutableStateOf(emptySet<String>()) }
    LaunchedEffect(selecting) {
        if (!selecting) return@LaunchedEffect
        readingSelection = true; selectionIssue = null
        try { batchTracks = com.xtreeroot.mb.local.collectCacheTracks(tracks,pages) }
        catch (cancelled: kotlinx.coroutines.CancellationException) { throw cancelled }
        catch (error: Exception) { selectionIssue = error.localizedMessage }
        finally { readingSelection = false }
    }
    val pending = tracks.filter { it.id in active }
    Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp)) {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            Button(onClick = play, modifier = Modifier.weight(1f).heightIn(min = 48.dp),
                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 8.dp), enabled = tracks.isNotEmpty()) {
                Icon(Icons.Default.PlayArrow, null, Modifier.size(18.dp)); Text(mb("播放全部", "Play All"))
            }
            val download = { app.offline.cacheAll(tracks, pages, collectionID) }
            if (shuffle != null) {
                FilledTonalIconButton(onClick = shuffle, enabled = tracks.isNotEmpty()) {
                    Icon(painterResource(R.drawable.ic_shuffle), mb("随机播放", "Shuffle Play"), Modifier.size(20.dp))
                }
            }
            FilledTonalIconButton(onClick = { download() }, enabled = tracks.isNotEmpty()) {
                Icon(painterResource(R.drawable.ic_download), mb("下载", "Download"), Modifier.size(20.dp))
            }
            Box {
                FilledTonalIconButton(onClick = { menu = true }) { Icon(Icons.Default.MoreVert, mb("更多列表操作", "More List Actions")) }
                MBDropdownMenu(menu, { menu = false }) {
                    MBMenuItem(text = { Text(mb("批量操作", "Batch Actions")) }, onClick = { menu = false; selected = emptySet(); batchTracks = tracks; selecting = true })
                    MBMenuItem(text = { Text(mb("添加全部到播放列表", "Add All to Queue")) }, onClick = { menu = false; enqueue(tracks) })
                }
            }
        }
        failure?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
        if (pending.isNotEmpty() || reading.isNotEmpty()) Row(verticalAlignment = Alignment.CenterVertically) {
            Text(if (reading.isNotEmpty()) mb("正在读取完整歌单…", "Reading the complete playlist…") else mb("下载中 ${pending.size} 首", "Downloading ${pending.size} songs"), style = MaterialTheme.typography.bodySmall)
            MBTextButton(onClick = { app.offline.cancelCacheDownloads() }) { Text(mb("取消下载", "Cancel Download")) }
        }
    }
    if (selecting) MBAlertDialog(onDismissRequest = { selecting = false }, title = { Text(mb("批量操作", "Batch Actions")) }, text = {
        Column {
            if (readingSelection) LinearProgressIndicator(Modifier.fillMaxWidth())
            selectionIssue?.let { Text(it,color=MaterialTheme.colorScheme.error) }
            MBTextButton(enabled = !readingSelection, onClick = { selected = if (selected.size == batchTracks.size) emptySet() else batchTracks.mapTo(mutableSetOf()) { it.id } }) {
                Text(if (selected.size == batchTracks.size) mb("取消全选", "Clear Selection") else mb("全选", "Select All"))
            }
            LazyColumn(Modifier.heightIn(max = 320.dp)) {
                items(batchTracks.distinctBy { it.id }, key = { it.id }) { track ->
                    Row(Modifier.fillMaxWidth().heightIn(min = 56.dp).clickable {
                        selected = if (track.id in selected) selected - track.id else selected + track.id
                    }, horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(track.id in selected, null)
                        Artwork(track, Modifier.size(40.dp))
                        Column(Modifier.weight(1f).padding(vertical = 8.dp)) {
                            Text(track.title, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            TrackSubtitle(track)
                        }
                    }
                }
            }
        }
    }, confirmButton = {
        MBTextButton(enabled = selected.isNotEmpty() && !readingSelection, onClick = { batchTracks.filter { it.id in selected }.forEach(app.offline::cache); selecting = false }) { Text(mb("下载", "Download")) }
    }, dismissButton = {
        MBTextButton(enabled = selected.isNotEmpty(), onClick = { enqueue(batchTracks.filter { it.id in selected }); selecting = false }) { Text(mb("添加到播放列表", "Add to Queue")) }
    })
}
