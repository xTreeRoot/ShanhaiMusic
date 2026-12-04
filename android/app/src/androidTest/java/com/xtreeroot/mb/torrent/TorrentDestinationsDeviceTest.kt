package com.xtreeroot.mb.torrent

import android.content.Intent
import android.net.Uri
import android.os.ParcelFileDescriptor
import android.provider.DocumentsContract
import android.view.accessibility.AccessibilityNodeInfo
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.material3.Button
import androidx.compose.material3.Text
import androidx.test.platform.app.InstrumentationRegistry
import com.xtreeroot.mb.MainActivity
import java.io.File
import java.util.UUID
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeout
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class TorrentDestinationsDeviceTest {
    private val instrumentation = InstrumentationRegistry.getInstrumentation()

    @Test fun systemTreeGrantExportsVerifiedPayloadAndKeepsTheOriginal(): Unit = runBlocking {
        val context = instrumentation.targetContext
        val label = "MB-SAF-" + UUID.randomUUID()
        val root = File(context.cacheDir, label).apply { mkdirs() }
        val systemPath = "/sdcard/Download/$label"
        val temp = DocumentsContract.buildDocumentUri("com.android.externalstorage.documents", "primary:Download/$label")
        val resolver = context.contentResolver
        var activity: MainActivity? = null
        var grant: Uri? = null
        var exportFolder: Uri? = null
        var engine: TorrentEngine? = null
        try {
            shell("mkdir $systemPath")
            val chosen = CompletableDeferred<Uri?>()
            val owner = instrumentation.startActivitySync(
                Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            ) as MainActivity
            activity = owner
            withContext(Dispatchers.Main) {
                owner.setContent {
                    val picker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocumentTree()) { chosen.complete(it) }
                    Button(onClick = { picker.launch(temp) }) { Text("选测试保存目录") }
                }
            }
            tap("选测试保存目录")
            tap("Use this folder", "使用此文件夹", "使用这个文件夹")
            tap("Allow", "允许")
            val uri = withTimeout(8_000) { requireNotNull(chosen.await()) { "系统没有授予选择的文件夹" } }
            grant = uri
            assertEquals("primary:Download/$label", DocumentsContract.getTreeDocumentId(uri))

            val hash = "3aa1809532a83cdf644795b16a4c760b5320011b"
            val payload = "recovery fixture payload\n".toByteArray()
            val source = File(root, "downloads/$hash/fixture.bin").apply { parentFile!!.mkdirs(); writeBytes(payload) }
            val metadata = "ZDQ6aW5mb2Q2Omxlbmd0aGkyNWU0Om5hbWUxMTpmaXh0dXJlLmJpbjEyOnBpZWNlIGxlbmd0aGkxNjM4NGU2OnBpZWNlczIwOme4P8p78e5zSkegHWQO5857URNLZWU="
            File(root, "$hash.torrent").writeBytes(android.util.Base64.decode(metadata, android.util.Base64.DEFAULT))
            File(root, "tasks.json").writeText(JSONArray().put(JSONObject().put("magnet", "magnet:?xt=urn:btih:$hash")
                .put("downloading", true).put("paused", false)).toString())
            val transfer = TorrentEngine(root) {}
            engine = transfer
            val destinations = transfer.destinations
            destinations.preserveExisting("old")
            destinations.select(uri)
            assertEquals(label, destinations.name())
            assertTrue(resolver.persistedUriPermissions.any { it.uri == uri && it.isReadPermission && it.isWritePermission })
            destinations.bind(hash)
            destinations.select(null)
            assertEquals("山海下载目录", destinations.name())
            transfer.request(JSONObject().put("action", "list"))
            val folder = withTimeout(10_000) {
                var saved = destinations.exported(hash)
                while (saved == null) {
                    transfer.active()
                    delay(50)
                    saved = destinations.exported(hash)
                }
                saved
            }
            assertNotNull(folder)
            exportFolder = folder
            val folderName = resolver.query(folder!!, arrayOf(DocumentsContract.Document.COLUMN_DISPLAY_NAME), null, null, null)
                ?.use { cursor -> if (cursor.moveToFirst()) cursor.getString(0) else null }
            assertEquals("fixture.bin", folderName)
            val children = DocumentsContract.buildChildDocumentsUriUsingTree(uri, DocumentsContract.getDocumentId(folder))
            val document = resolver.query(children, arrayOf(DocumentsContract.Document.COLUMN_DOCUMENT_ID,
                DocumentsContract.Document.COLUMN_DISPLAY_NAME), null, null, null)?.use { cursor ->
                assertTrue(cursor.moveToFirst())
                assertEquals("fixture.bin", cursor.getString(1))
                DocumentsContract.buildDocumentUriUsingTree(uri, cursor.getString(0))
            } ?: error("无法读取导出的文件")
            assertArrayEquals(payload, resolver.openInputStream(document)!!.use { it.readBytes() })
            assertArrayEquals(payload, source.readBytes())
            assertNull(destinations.exported("old"))
            assertEquals(folder, TorrentDestinations(root, context).exported(hash))
        } finally {
            engine?.close()
            exportFolder?.let { runCatching { DocumentsContract.deleteDocument(resolver, it) } }
            grant?.let {
                runCatching { resolver.releasePersistableUriPermission(it, Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION) }
            }
            shell("rmdir $systemPath")
            withContext(Dispatchers.Main) { activity?.finish() }
            root.deleteRecursively()
        }
    }

    private fun shell(command: String) {
        ParcelFileDescriptor.AutoCloseInputStream(instrumentation.uiAutomation.executeShellCommand(command))
            .use { it.readBytes() }
    }

    private suspend fun tap(vararg labels: String) = withTimeout(12_000) {
        fun find(node: AccessibilityNodeInfo): AccessibilityNodeInfo? {
            if (labels.any { it.equals(node.text?.toString(), ignoreCase = true) }) return node
            return (0 until node.childCount).firstNotNullOfOrNull { index -> node.getChild(index)?.let(::find) }
        }
        while (true) {
            val node = instrumentation.uiAutomation.rootInActiveWindow?.let(::find)
            if (generateSequence(node) { it.parent }.firstOrNull { it.isEnabled && it.isClickable }
                    ?.performAction(AccessibilityNodeInfo.ACTION_CLICK) == true) return@withTimeout
            delay(50)
        }
    }
}
