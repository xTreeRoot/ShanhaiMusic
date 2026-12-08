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
internal fun SongListActions(tracks: List<Track>, play: () -> Unit, shuffle: (() -> Unit)? = null) {
    val app = LocalContext.current.applicationContext as MBApplication
    val active by app.offline.transfers.collectAsStateWithLifecycle()
    val failure by app.offline.error.collectAsStateWithLifecycle()
    val enqueue = LocalEnqueueTracks.current
    var menu by remember { mutableStateOf(false) }
    var selecting by remember { mutableStateOf(false) }
    var selected by remember { mutableStateOf(emptySet<String>()) }
    val pending = tracks.filter { it.id in active }
    Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp)) {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            FilledTonalButton(onClick = play, enabled = tracks.isNotEmpty()) {
                Icon(Icons.Default.PlayArrow, null, Modifier.size(18.dp)); Text(mb("播放全部", "Play All"))
            }
            OutlinedButton(onClick = { tracks.filterNot { it.isUnavailable }.forEach(app.offline::cache) }, enabled = tracks.isNotEmpty() && pending.isEmpty()) {
                Icon(painterResource(R.drawable.ic_download), null, Modifier.size(18.dp)); Text(mb("下载", "Download"))
            }
            Box {
                IconButton(onClick = { menu = true }) { Icon(Icons.Default.MoreVert, mb("更多列表操作", "More List Actions")) }
                MBDropdownMenu(menu, { menu = false }) {
                    MBMenuItem(text = { Text(mb("批量操作", "Batch Actions")) }, onClick = { menu = false; selected = emptySet(); selecting = true })
                    MBMenuItem(text = { Text(mb("添加全部到播放列表", "Add All to Queue")) }, onClick = { menu = false; enqueue(tracks) })
                    if (shuffle != null) MBMenuItem(text = { Text(mb("随机播放", "Shuffle Play")) }, onClick = { menu = false; shuffle() })
                }
            }
        }
        failure?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
        if (pending.isNotEmpty()) Row(verticalAlignment = Alignment.CenterVertically) {
            Text(mb("下载中 ${pending.size} 首", "Downloading ${pending.size} songs"), style = MaterialTheme.typography.bodySmall)
            MBTextButton(onClick = { pending.forEach { app.offline.cancel(it.id) } }) { Text(mb("取消下载", "Cancel Download")) }
        }
    }
    if (selecting) MBAlertDialog(onDismissRequest = { selecting = false }, title = { Text(mb("批量操作", "Batch Actions")) }, text = {
        Column {
            MBTextButton(onClick = { selected = if (selected.size == tracks.size) emptySet() else tracks.mapTo(mutableSetOf()) { it.id } }) {
                Text(if (selected.size == tracks.size) mb("取消全选", "Clear Selection") else mb("全选", "Select All"))
            }
            LazyColumn(Modifier.heightIn(max = 320.dp)) {
                items(tracks.distinctBy { it.id }, key = { it.id }) { track ->
                    Row(Modifier.fillMaxWidth().clickable { selected = if (track.id in selected) selected - track.id else selected + track.id }, verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(track.id in selected, null)
                        Column(Modifier.weight(1f).padding(vertical = 8.dp)) {
                            Text(track.title, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            TrackSubtitle(track)
                        }
                    }
                }
            }
        }
    }, confirmButton = {
        MBTextButton(enabled = selected.isNotEmpty(), onClick = { tracks.filter { it.id in selected }.forEach(app.offline::cache); selecting = false }) { Text(mb("下载", "Download")) }
    }, dismissButton = {
        MBTextButton(enabled = selected.isNotEmpty(), onClick = { enqueue(tracks.filter { it.id in selected }); selecting = false }) { Text(mb("添加到播放列表", "Add to Queue")) }
    })
}
