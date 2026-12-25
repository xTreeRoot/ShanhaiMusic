package com.xtreeroot.mb.ui

import android.accessibilityservice.AccessibilityServiceInfo
import android.content.Intent
import android.graphics.Bitmap
import android.net.Uri
import org.json.JSONObject
import android.view.accessibility.AccessibilityNodeInfo
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Surface
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.Modifier
import androidx.test.platform.app.InstrumentationRegistry
import com.xtreeroot.mb.MBApplication
import com.xtreeroot.mb.MainActivity
import com.xtreeroot.mb.music.Track
import com.xtreeroot.mb.playback.PlaybackState
import com.xtreeroot.mb.playback.UniversalSessionPlayer
import com.xtreeroot.mb.playback.VideoFrameState
import com.xtreeroot.mb.playback.mediaItem
import com.xtreeroot.mb.plugin.PluginSource
import java.io.File
import java.util.UUID
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream
import kotlinx.coroutines.*
import org.junit.Assert.*
import org.junit.Test
import org.videolan.libvlc.Media

/** 使用独立合成插件验收原生资源页，不创建真实 BT 下载或修改已有资料库。 */
class ResourceLibraryDeviceTest {
    private val instrumentation = InstrumentationRegistry.getInstrumentation()
    private val app = instrumentation.targetContext.applicationContext as MBApplication

    @Test fun historySearchFileReadinessFoldersAndPlaybackHistoryDeletion(): Unit = runBlocking {
        enableWindows()
        val id = "resource-ui-${UUID.randomUUID()}"
        val storage = File(app.filesDir, "plugins/data/$id/torrent/downloads/验收下载").apply { mkdirs() }
        File(storage,"storage-check.txt").writeText("System storage regression")
        val candidate = app.plugins.prepareArchive { archive -> ZipOutputStream(archive.outputStream()).use { zip ->
            val script = """
                const track={id:'resource',name:'混合资源验收',resourceType:'mixed'};
                const watched={id:'file',name:'已观看视频',resourceParentId:'resource',resourceFileIndex:0,resourceType:'video'};
                let history=[{id:'file',resourceId:'resource',fileIndex:0,track:watched,position:42000,duration:90000,updatedAt:1796200000000}];
                let removed=[],undo=false,state='downloading',taskExists=true,metadataMode=false,metadataInspects=0;
                let folders=[{id:'folder',name:'示例资源目录',resources:[track]}], favorites=[track];
                const pinnedVideo={id:'resource-file:resource:0',name:'未完成视频.mkv',resourceParentId:'resource',resourceFileIndex:0,resourceType:'video'};
                export function resourceLibrary(input){
                  if(input.action==='clearPlaybackHistory'){removed=history;history=[];undo=true;}
                  if(input.action==='undo'){history=removed;undo=false;}
                  if(input.action==='favoriteFiles'){
                    if(input.resourceId!=='resource'||String(input.fileIndices)!=='0')throw new Error('选中文件错误');
                    favorites=[track,pinnedVideo];
                  }
                  const result={searchHistory:[{id:'query',query:'历史关键词',label:'历史关键词'}],favorites,folders,playbackHistory:history,undoAvailable:undo,supportsFileSelection:true};
                  if(input.action==='search'&&input.query==='paging-fixture'){
                    const tracks=input.offset?[{...track,id:'page-end',name:'第二页验收条目'}]:Array.from({length:24},(_,i)=>({...track,id:'page-'+i,name:'分页验收条目 '+i}));
                    return {...result,searchResult:{tracks,total:25,more:!input.offset}};
                  }
                  if(input.action==='search'){metadataMode=String(input.query||'').startsWith('magnet:');metadataInspects=0;const tracks=input.query==='no-results'||(input.mediaType&&input.mediaType!=='mixed')?[]:[metadataMode?{...track,name:'正在解析磁力信息…'}:track];
                    result.searchResult={tracks,total:tracks.length,more:false,resourceSources:metadataMode?[]:[
                      {name:'Fixture A',state:'complete'},{name:'Fixture B',state:'complete'}
                    ]};}
                  if(input.action==='downloads')result.downloads=taskExists?[{resource:track,state:{id:'resource',state,progress:.5,downloadRate:1024,files:[]}}]:[];
                  return result;
                }
                export function resourceAction({action}){
                  if(metadataMode){if(action==='start')throw new Error('仅解析时不能下载内容');if(action==='inspect')metadataInspects++;
                    if(metadataInspects<2)return {id:'resource',name:'bare-hash',state:'metadata',files:[]};
                    return {id:'resource',name:'真实资源名称',state:'ready',files:[{index:0,name:'解析后的视频.mkv',size:100,downloaded:0,mediaType:'video',streamable:true}]};}
                  if(action==='remove'){taskExists=false;return {id:'resource',state:'removed',files:[]};}if(action==='pause')state='paused';if(action==='resume'||action==='start')state='downloading';return {id:'resource',state,progress:.5,downloadRate:1024,files:[{index:0,name:'未完成视频.mkv',mediaType:'video',size:100,downloaded:50},{index:1,name:'原声音乐.flac',mediaType:'music',size:50,downloaded:0},{index:2,name:'封面.jpg',mediaType:'image',size:10,downloaded:0}]};}
            """.trimIndent().replace("progress:.5,", "savePath:${JSONObject.quote(storage.absolutePath)},progress:.5,")
            for ((name, content) in listOf("plugin.json" to """{"id":"$id","name":"资源库验收","version":"1.0.0","main":"index.js"}""", "index.js" to script)) {
                zip.putNextEntry(ZipEntry(name)); zip.write(content.toByteArray()); zip.closeEntry()
            }
        } }
        app.plugins.install(candidate)
        var activity: MainActivity? = null
        try {
            app.refreshPlugins()
            val source = app.playbackSource(id) as PluginSource
            activity = instrumentation.startActivitySync(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) as MainActivity
            withContext(Dispatchers.Main) { activity.setContent {
                com.xtreeroot.mb.ui.components.MBTheme(InstrumentationRegistry.getArguments().getString("theme") != "light") { androidx.compose.material3.Scaffold { padding ->
                    Surface(Modifier.padding(padding)) { ResourceHubView(source) { _, _ -> fail("未完成文件不得触发播放") } }
                } }
            } }
            await("历史关键词")
            val navigationBounds = android.graphics.Rect().also { await("发现").getBoundsInScreen(it) }
            val searchBounds = android.graphics.Rect().also { allNodes().first { it.isEditable }.getBoundsInScreen(it) }
            assertTrue(navigationBounds.bottom <= searchBounds.top)
            assertTrue(nodes("资源库验收").isEmpty())
            capture("android-resource-discover.png")
            val emptySearch = android.os.Bundle().apply { putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, "no-results") }
            assertTrue(allNodes().first { it.isEditable }.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, emptySearch))
            await("no-results"); tapOnScreen("搜索资源"); await("搜索结果 · 0 条"); await("2 个来源已完成")
            await("没有找到相关资源"); await("软件"); await("做种最多")
            assertTrue(allNodes().any { it.isEditable && it.isVisibleToUser })
            assertTrue(nodes("关闭详情").isEmpty())
            capture("android-resource-inline-no-results.png")
            tap("清除筛选"); await("历史关键词")
            tap("历史关键词"); await("搜索结果 · 1 条")
            tap("软件"); await("搜索结果 · 0 条")
            tap("全部"); await("搜索结果 · 1 条")
            tap("混合资源验收"); await("未完成视频.mkv")
            val unavailable = await("下载完成后可播放")
            assertFalse(generateSequence(unavailable) { it.parent }.first { it.isClickable }.isEnabled)
            capture("android-resource-file-readiness.png")
            tap("选择文件"); tap("选择 未完成视频.mkv"); tap("收藏所选"); await("已收藏 1 个文件")
            capture("android-resource-file-favorite.png")
            tap("关闭详情")
            tapResourceTab("收藏"); await("未完成视频.mkv")
            assertTrue(nodes("原声音乐.flac").isEmpty())
            assertTrue(nodes("全部").isEmpty())
            tapResourceTab("目录"); await("示例资源目录"); tap("示例资源目录"); await("未完成视频.mkv")
            assertFalse(allNodes().any { it.isEditable && it.isVisibleToUser })
            capture("android-resource-folder-files.png")
            await("原声音乐.flac"); await("封面.jpg")
            tapResourceTab("下载"); await("暂停"); tap("暂停"); await("继续"); tap("继续"); await("暂停")
            assertFalse(allNodes().any { it.isEditable && it.isVisibleToUser })
            tap("全部暂停"); await("继续")
            val expected = android.graphics.Rect().also { await("混合资源验收").getBoundsInScreen(it) }
            repeat(15) {
                assertTrue("后台刷新不能显示整页加载条", nodes("正在加载资源").isEmpty())
                val current = android.graphics.Rect().also { await("混合资源验收").getBoundsInScreen(it) }
                assertEquals("刷新不能挪动下载行", expected.top, current.top)
                delay(250)
            }
            capture("android-resource-download-controls.png")
            tapOnScreen("在文件中显示")
            val filesApp = await("storage-check.txt", 30_000).packageName
            capture("android-resource-system-files.png")
            // 仅在文件窗口仍有焦点时返回，避免山海恢复界面前重复返回到桌面。
            val automation = instrumentation.uiAutomation
            repeat(6) {
                if (automation.rootInActiveWindow?.packageName == filesApp && filesApp != app.packageName) {
                    automation.performGlobalAction(android.accessibilityservice.AccessibilityService.GLOBAL_ACTION_BACK)
                    automation.waitForIdle(350, 5_000)
                }
            }
            await("继续")
            tapResourceTab("收藏"); await("混合资源验收")
            tap("观看历史"); await("已观看视频")
            tap("清空观看历史"); await("暂无观看记录")
            assertTrue(nodes("撤销删除").isEmpty())
            capture("android-resource-watch-history.png")
            tapResourceTab("下载"); await("继续")
            tap("删除下载任务"); await("已下载文件会保留"); tap("取消"); await("继续")
            tap("删除下载任务"); tap("删除任务"); await("暂无下载任务")
            delay(2500); assertTrue(nodes("暂无下载任务").isNotEmpty())
            assertTrue(File(storage, "storage-check.txt").isFile)
            capture("android-resource-task-removed.png")
            tapResourceTab("发现")
            await("搜索资源")
            val input = withTimeout(10_000) {
                var field = allNodes().firstOrNull { it.isEditable && it.isVisibleToUser }
                while (field == null) {
                    delay(50)
                    field = allNodes().firstOrNull { it.isEditable && it.isVisibleToUser }
                }
                field
            }
            val text = android.os.Bundle().apply { putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, "magnet:?xt=urn:btih:" + "1".repeat(40)) }
            assertTrue(input.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, text))
            tapOnScreen("搜索资源"); await("重新解析")
            await("正在解析磁力信息…"); capture("android-resource-metadata-waiting.png")
            tap("重新解析"); await("真实资源名称"); await("解析后的视频.mkv")
            assertTrue(generateSequence(await("边下边播")) { it.parent }.first { it.isClickable }.isEnabled)
            capture("android-resource-metadata-resolved.png")
            tap("关闭详情"); await("真实资源名称")
            tap("清空搜索"); await("历史关键词")
            assertTrue(nodes("清空搜索").isEmpty())
            assertTrue(nodes("搜索结果 · 1 条").isEmpty())
            capture("android-resource-search-cleared.png")
            val paging = android.os.Bundle().apply { putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, "paging-fixture") }
            assertTrue(allNodes().first { it.isEditable }.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, paging))
            tapOnScreen("搜索资源")
            await("分页验收条目 0")
            assertTrue(nodes("第二页验收条目").isEmpty())
            repeat(12) {
                if (nodes("第二页验收条目").isEmpty()) {
                    allNodes().firstOrNull { it.isVisibleToUser && it.isScrollable }
                        ?.performAction(AccessibilityNodeInfo.ACTION_SCROLL_FORWARD)
                    delay(350)
                }
            }
            await("第二页验收条目")
            capture("android-resource-next-page.png")
        } catch (error: Throwable) {
            capture("android-resource-failure.png")
            File(app.cacheDir, "android-resource-failure-nodes.txt").writeText(allNodes().joinToString("\n") { "${it.className} | ${it.text} | ${it.contentDescription}" })
            throw error
        } finally {
            withContext(Dispatchers.Main) { activity?.finish() }
            app.plugins.installed().filter { it.id == id }.forEach { app.plugins.remove(it) }; app.refreshPlugins()
            storage.parentFile?.parentFile?.parentFile?.takeIf { it.name == id }?.deleteRecursively()
        }
    }

    @Test fun systemFilesProviderStaysInsideDownloadsAndDoesNotAllowWrites() {
        val id = "resource-files-" + UUID.randomUUID()
        val data = File(app.filesDir,"plugins/data/$id").apply { mkdirs() }
        val folder = File(data,"torrent/downloads/task").apply { mkdirs() }
        val visible = File(folder,"public.txt").apply { writeText("download only") }
        val privateFile = File(data,"storage.json").apply { writeText("private state") }
        try {
            val provider = com.xtreeroot.mb.storage.ResourceDocumentsProvider
            val uri = android.provider.DocumentsContract.buildDocumentUri(app.packageName + ".downloads", "$id:task/public.txt")
            assertEquals("download only", app.contentResolver.openInputStream(uri)!!.bufferedReader().use { it.readText() })
            assertTrue(runCatching { app.contentResolver.openOutputStream(uri)?.close() }.isFailure)
            assertTrue(runCatching { provider.folderUri(app,id,data.absolutePath) }.isFailure)
            val escape = android.provider.DocumentsContract.buildDocumentUri(app.packageName + ".downloads", "$id:../../storage.json")
            assertTrue(runCatching { app.contentResolver.openInputStream(escape)?.close() }.isFailure)
            val alias = File(folder,"alias")
            java.nio.file.Files.createSymbolicLink(alias.toPath(), privateFile.toPath())
            val aliasUri = android.provider.DocumentsContract.buildDocumentUri(app.packageName + ".downloads", "$id:task/alias")
            assertTrue(runCatching { app.contentResolver.openInputStream(aliasUri)?.close() }.isFailure)
            assertEquals("download only", visible.readText()); assertEquals("private state", privateFile.readText())
        } finally { data.deleteRecursively() }
    }

    @Test fun nativeVlcDecodesSeeksAndKeepsItsSurfaceAcrossFullscreen() = runBlocking {
        enableWindows()
        val activity = instrumentation.startActivitySync(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) as MainActivity
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
        val storage = app.getSharedPreferences("universal-session", 0)
        val previous = storage.getString("queue", null)
        val clip = File(app.cacheDir, "resource-vlc-${UUID.randomUUID()}.mp4")
        var engine: UniversalSessionPlayer? = null
        try {
            instrumentation.context.assets.open("video-vlc.mp4").use { input -> clip.outputStream().use(input::copyTo) }
            withContext(Dispatchers.Main) {
                val player = UniversalSessionPlayer(app, scope).also { engine = it }
                val mediaLibrary = org.videolan.libvlc.LibVLC(app, arrayListOf("--no-video-title-show"))
                try {
                    val media = Media(mediaLibrary, Uri.fromFile(clip))
                    try { player.decoder.media = media } finally { media.release() }
                } finally { mediaLibrary.release() }
                val full = mutableStateOf(false)
                val track = Track("resource-vlc", "file", "VLC 全屏验收", "验收", resourceType = "video", resourceParentId = "resource")
                player.setMediaItem(track.mediaItem())
                activity.setContent { com.xtreeroot.mb.ui.components.MBTheme(true) {
                    CompositionLocalProvider(LocalMBEnglish provides true) { Surface(Modifier.fillMaxSize()) {
                        VideoStage(VideoFrameState(track.id, player = player, universal = player, loading = false),
                            PlaybackState(tracks = listOf(track), index = 0), toggle = {}, seek = { player.decoder.time = it }, retry = {},
                            fullScreen = full.value, setFullScreen = { full.value = it })
                    } }
                } }
            }
            await("Fullscreen")
            withContext(Dispatchers.Main) { engine!!.play(); engine!!.decoder.play() }
            withTimeout(15_000) { while (withContext(Dispatchers.Main) { engine!!.decoder.time } < 100) delay(50) }
            withContext(Dispatchers.Main) {
                assertTrue(engine!!.audioTracks().isNotEmpty())
                engine!!.decoder.time = 500
                engine!!.decoder.rate = 1.25f
                assertEquals(1.25f, engine!!.decoder.rate, 0.01f)
            }
            withTimeout(5_000) { while (withContext(Dispatchers.Main) { engine!!.decoder.time } < 550) delay(50) }
            tap("Fullscreen"); await("Exit Fullscreen"); await("VLC 全屏验收")
            nodes("Got it").firstOrNull()?.performAction(AccessibilityNodeInfo.ACTION_CLICK)
            delay(300)
            capture("android-resource-vlc-fullscreen.png")
            tap("Exit Fullscreen"); await("Fullscreen")
            assertFalse(nodes("Exit Fullscreen").any())
        } catch (error: Throwable) {
            capture("android-resource-vlc-failure.png")
            File(app.cacheDir, "android-resource-vlc-failure-nodes.txt").writeText(allNodes().joinToString("\n") { "${it.className} | ${it.text} | ${it.contentDescription}" })
            throw error
        } finally {
            withContext(Dispatchers.Main) { activity.finish(); engine?.release(); scope.cancel() }
            storage.edit().apply { if (previous == null) remove("queue") else putString("queue", previous) }.commit()
            clip.delete()
        }
    }

    private fun enableWindows() { instrumentation.uiAutomation.serviceInfo = instrumentation.uiAutomation.serviceInfo.apply {
        flags = flags or AccessibilityServiceInfo.FLAG_RETRIEVE_INTERACTIVE_WINDOWS
    } }
    private fun allNodes(): List<AccessibilityNodeInfo> {
        fun visit(node: AccessibilityNodeInfo): List<AccessibilityNodeInfo> = listOf(node) + (0 until node.childCount).flatMap { node.getChild(it)?.let(::visit).orEmpty() }
        val automation = instrumentation.uiAutomation
        return (listOfNotNull(automation.rootInActiveWindow) + automation.windows.filter { it.isActive || it.isFocused }.mapNotNull { it.root }).flatMap(::visit)
    }
    private fun nodes(text: String) = allNodes().filter { it.isVisibleToUser && (it.text?.toString() == text || it.contentDescription?.toString() == text) }
    private suspend fun await(text: String, timeoutMillis: Long = 10_000): AccessibilityNodeInfo = try { withTimeout(timeoutMillis) {
        while (true) { nodes(text).firstOrNull()?.let { return@withTimeout it }; delay(25) }; error("unreachable")
    } } catch (error: TimeoutCancellationException) { throw AssertionError("Missing: $text", error) }
    // 跨应用启动使用真实触摸事件，避免无触摸的可访问动作触发后台启动限制。
    private suspend fun tapOnScreen(label: String) {
        val bounds = android.graphics.Rect().also { await(label).getBoundsInScreen(it) }
        val downTime = android.os.SystemClock.uptimeMillis()
        for (action in listOf(android.view.MotionEvent.ACTION_DOWN, android.view.MotionEvent.ACTION_UP)) {
            val event = android.view.MotionEvent.obtain(downTime, android.os.SystemClock.uptimeMillis(), action, bounds.exactCenterX(), bounds.exactCenterY(), 0)
            event.source = android.view.InputDevice.SOURCE_TOUCHSCREEN
            try { assertTrue(instrumentation.uiAutomation.injectInputEvent(event, true)) } finally { event.recycle() }
            delay(60)
        }
    }
    private suspend fun tapResourceTab(label: String) {
        withTimeout(10_000) {
            while (true) {
                for (node in allNodes().filter { it.text?.toString() == label }) {
                    val target = generateSequence(node) { it.parent }.firstOrNull { it.isClickable }
                    if (target?.performAction(AccessibilityNodeInfo.ACTION_CLICK) == true) { delay(150); return@withTimeout }
                }
                delay(50)
            }
        }
    }
    private suspend fun tap(text: String) { try { withTimeout(10_000) {
        while (nodes(text).none { node -> generateSequence(node) { it.parent }.firstOrNull { it.isClickable && it.isEnabled }?.performAction(AccessibilityNodeInfo.ACTION_CLICK) == true }) delay(25)
    } } catch (error: TimeoutCancellationException) { throw AssertionError("Could not click: $text", error) } }
    private fun capture(name: String) {
        val image = checkNotNull(instrumentation.uiAutomation.takeScreenshot())
        try { File(app.cacheDir, name).outputStream().use { image.compress(Bitmap.CompressFormat.PNG, 100, it) } } finally { image.recycle() }
    }
}
