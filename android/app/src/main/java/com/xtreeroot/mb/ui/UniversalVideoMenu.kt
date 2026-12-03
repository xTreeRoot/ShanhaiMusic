package com.xtreeroot.mb.ui

import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.platform.LocalContext
import com.xtreeroot.mb.playback.UniversalSessionPlayer
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.videolan.libvlc.interfaces.IMedia
import java.io.File

@androidx.annotation.OptIn(androidx.media3.common.util.UnstableApi::class)
@Composable internal fun UniversalVideoMenu(player: UniversalSessionPlayer) {
    var expanded by remember { mutableStateOf(false) }
    var failure by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val picker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) scope.launch {
            var destination: File? = null
            try {
                val file = withContext(Dispatchers.IO) {
                    val directory = File(context.cacheDir, "subtitles").apply { mkdirs() }
                    val extension = context.contentResolver.query(uri, arrayOf(android.provider.OpenableColumns.DISPLAY_NAME), null, null, null)?.use { cursor ->
                        if (cursor.moveToFirst()) cursor.getString(0).substringAfterLast('.', "srt").lowercase() else "srt"
                    }.orEmpty().takeIf { it in listOf("srt", "ass", "ssa", "vtt") } ?: "srt"
                    val target = File.createTempFile("subtitle-", ".$extension", directory); destination = target
                    context.contentResolver.openInputStream(uri)?.use { input -> target.outputStream().use { output ->
                        val buffer = ByteArray(8192); var total = 0
                        while (true) { val size = input.read(buffer); if (size < 0) break; total += size; require(total <= 8 * 1024 * 1024) { "字幕文件不能超过 8 MB" }; output.write(buffer, 0, size) }
                    } } ?: error("无法读取字幕文件")
                    target
                }
                if (!player.decoder.addSlave(IMedia.Slave.Type.Subtitle, Uri.fromFile(file), true)) error("字幕加载失败")
                player.ownSubtitle(file)
            } catch (error: Exception) { destination?.delete(); failure = error.message }
        }
    }
    TextButton(onClick = { expanded = true }) { Text("播放设置") }
    DropdownMenu(expanded = expanded, onDismissRequest = { expanded = false }) {
        listOf(0.5f, 0.75f, 1f, 1.25f, 1.5f, 2f).forEach { speed ->
            DropdownMenuItem(text = { Text("${speed}×") }, onClick = { player.setPlaybackSpeed(speed); expanded = false })
        }
        HorizontalDivider()
        player.audioTracks().forEach { track -> DropdownMenuItem(text = { Text("音轨 · ${track.name}") }, onClick = { player.selectAudio(track.id); expanded = false }) }
        HorizontalDivider()
        DropdownMenuItem(text = { Text("关闭字幕") }, onClick = { player.selectSubtitle(-1); expanded = false })
        player.subtitles().forEach { track -> DropdownMenuItem(text = { Text("字幕 · ${track.name}") }, onClick = { player.selectSubtitle(track.id); expanded = false }) }
        DropdownMenuItem(text = { Text("导入字幕文件") }, onClick = { expanded = false; picker.launch(arrayOf("*/*")) })
        HorizontalDivider()
        listOf("自动", "16:9", "4:3", "1:1", "21:9").forEach { value -> DropdownMenuItem(text = { Text("比例 · $value") }, onClick = { player.aspect(value.takeUnless { it == "自动" }); expanded = false }) }
        DropdownMenuItem(text = { Text(if (player.hardware) "切换软件解码" else "切换硬件解码") }, onClick = { player.reloadHardware(!player.hardware); expanded = false })
    }
    if (failure != null) AlertDialog(onDismissRequest = { failure = null }, title = { Text("字幕加载失败") }, text = { Text(failure.orEmpty()) }, confirmButton = { TextButton(onClick = { failure = null }) { Text("好") } })
}
