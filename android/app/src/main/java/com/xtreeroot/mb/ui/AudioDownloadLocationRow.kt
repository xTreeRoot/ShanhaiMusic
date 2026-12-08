package com.xtreeroot.mb.ui

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.platform.LocalContext
import com.xtreeroot.mb.MBApplication
import com.xtreeroot.mb.ui.components.MBDropdownMenu
import com.xtreeroot.mb.ui.components.MBFormRow
import com.xtreeroot.mb.ui.components.MBMenuItem
import com.xtreeroot.mb.ui.components.MBTextButton
import androidx.compose.foundation.layout.Box
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** 系统目录授权只影响新写入的音频；旧文件保留各自的位置。 */
@Composable
internal fun AudioDownloadLocationRow() {
    val app = LocalContext.current.applicationContext as MBApplication
    val scope = rememberCoroutineScope()
    var name by remember { mutableStateOf(app.audioDownloadLocation.name()) }
    var error by remember { mutableStateOf<String?>(null) }
    var menu by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    fun select(uri: android.net.Uri?) {
        scope.launch {
            busy = true
            try {
                withContext(Dispatchers.IO) { app.audioDownloadLocation.select(uri) }
                name = app.audioDownloadLocation.name(); error = null
            } catch (failure: Exception) { error = failure.localizedMessage }
            finally { busy = false }
        }
    }
    val picker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocumentTree()) { uri -> if (uri != null) select(uri) }
    MBFormRow(mb("下载位置", "Download Location"), detail = error ?: if (name == "应用音频目录") mb("应用音频目录", "App Audio Folder") else name, trailing = {
        Box {
            MBTextButton(enabled = !busy, onClick = { menu = true }) { Text(mb("更改", "Change")) }
            MBDropdownMenu(menu, { menu = false }) {
                MBMenuItem(text = { Text(mb("选择文件夹", "Choose Folder")) }, onClick = { menu = false; picker.launch(null) })
                MBMenuItem(text = { Text(mb("使用应用音频目录", "Use App Audio Folder")) }, onClick = { menu = false; select(null) })
            }
        }
    })
}
