package com.xtreeroot.mb.torrent

import android.util.Base64
import android.system.Os
import androidx.test.platform.app.InstrumentationRegistry
import java.io.File
import java.net.URI
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.UUID
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.coroutines.withTimeoutOrNull
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test
import org.libtorrent4j.AddTorrentParams
import org.libtorrent4j.SessionManager
import org.libtorrent4j.SessionParams
import org.libtorrent4j.SettingsPack
import org.libtorrent4j.TorrentBuilder
import org.libtorrent4j.TorrentFlags
import org.libtorrent4j.TorrentInfo
import org.libtorrent4j.swig.error_code
import org.libtorrent4j.swig.create_torrent
import org.videolan.libvlc.LibVLC
import org.videolan.libvlc.Media
import org.videolan.libvlc.MediaPlayer

class TorrentRecoveryDeviceTest {
    @Test fun textPreviewDownloadsOnlyItsFile(): Unit = runBlocking {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val root = File(context.cacheDir, "bt-preview-" + UUID.randomUUID()).apply { mkdirs() }
        val folder = File(root, "seed/Book").apply { mkdirs() }
        val text = "测试文本\n".toByteArray()
        File(folder, "sample.txt").writeBytes(text)
        File(folder, "unselected.bin").writeBytes(ByteArray(256 * 1024) { (it % 251).toByte() })
        val info = TorrentInfo(TorrentBuilder().path(folder).pieceSize(16 * 1024).flags(create_torrent.v1_only).generate().entry().bencode())
        val seed = SessionManager(false)
        val engine = TorrentEngine(File(root, "client")) {}
        try {
            seed.start(SessionParams(SettingsPack().listenInterfaces("127.0.0.1:0").apply { setEnableDht(false) }))
            val error = error_code()
            val params = AddTorrentParams().apply {
                torrentInfo = info
                savePath = folder.parent!!
                flags = flags.and_(TorrentFlags.AUTO_MANAGED.or_(TorrentFlags.PAUSED).inv()).or_(TorrentFlags.SEED_MODE)
            }
            val handle = org.libtorrent4j.TorrentHandle(seed.swig().add_torrent(params.swig(), error))
            assertEquals(0, error.value())
            val port = withTimeout(10_000) {
                while (!handle.status().isSeeding || seed.swig().listen_port() == 0) delay(50)
                seed.swig().listen_port()
            }
            val id = info.infoHashes().best.toHex()
            val magnet = "magnet:?xt=urn:btih:$id&x.pe=127.0.0.1:$port"
            fun action(name: String) = engine.request(JSONObject().put("action", name).put("id", id).put("magnet", magnet)) as JSONObject
            action("inspect")
            val files = withTimeout(12_000) {
                var value = action("status").getJSONArray("files")
                while (value.length() == 0) { delay(80); value = action("status").getJSONArray("files") }
                (0 until value.length()).map(value::getJSONObject)
            }
            val index = files.first { it.getString("name").endsWith("/sample.txt") }.getInt("index")
            assertArrayEquals(text, engine.previewText(id, index, 64 * 1024))
            val state = action("status")
            assertEquals("complete", state.getString("state"))
            assertEquals(index, state.getJSONArray("selection").getInt(0))
            val remaining = state.getJSONArray("files").let { array -> (0 until array.length()).map(array::getJSONObject) }
                .first { it.getString("name").endsWith("/unselected.bin") }
            assertFalse(remaining.getBoolean("selected"))
            assertFalse(remaining.has("path"))
            assertTrue(remaining.getLong("downloaded") < 16 * 1024)
        } finally {
            engine.close()
            seed.stop()
            root.deleteRecursively()
        }
    }

    @Test fun playRangeFromRateLimitedSeedBeforeDownloadFinishes(): Unit = runBlocking {
        val root = File(InstrumentationRegistry.getInstrumentation().targetContext.cacheDir, "bt-stream-" + UUID.randomUUID()).apply { mkdirs() }
        // 延长样本并给解码器预读留出带宽，仍然必须在有限速的完整下载结束前开播。
        val payload = ByteArray(4 * 1024 * 1024) { (it % 251).toByte() }
        ByteBuffer.wrap(payload).order(ByteOrder.LITTLE_ENDIAN).apply {
            put("RIFF".toByteArray()).putInt(payload.size - 8).put("WAVEfmt ".toByteArray())
            putInt(16).putShort(1).putShort(1).putInt(8000).putInt(16000).putShort(2).putShort(16)
            put("data".toByteArray()).putInt(payload.size - 44)
        }
        val fixture = File(root, "seed/sample.wav").apply { parentFile!!.mkdirs(); writeBytes(payload) }
        val info = TorrentInfo(TorrentBuilder().path(fixture).pieceSize(16 * 1024).flags(create_torrent.v1_only).generate().entry().bencode())
        val seed = SessionManager(false)
        val engine = TorrentEngine(File(root, "client")) {}
        try {
            seed.start(SessionParams(SettingsPack().listenInterfaces("127.0.0.1:0").apply { setEnableDht(false) }))
            val error = error_code()
            val params = AddTorrentParams().apply {
                torrentInfo = info
                savePath = fixture.parent!!
                flags = flags.and_(TorrentFlags.AUTO_MANAGED.or_(TorrentFlags.PAUSED).inv()).or_(TorrentFlags.SEED_MODE)
            }
            val handle = org.libtorrent4j.TorrentHandle(seed.swig().add_torrent(params.swig(), error))
            assertEquals(0, error.value())
            handle.setUploadLimit(128 * 1024)
            val port = withTimeout(10_000) {
                while (!handle.status().isSeeding || seed.swig().listen_port() == 0) delay(50)
                seed.swig().listen_port()
            }
            val hash = info.infoHashes().best.toHex()
            val magnet = "magnet:?xt=urn:btih:$hash&x.pe=127.0.0.1:$port"
            fun perform(action: String, setup: JSONObject.() -> Unit = {}): JSONObject =
                engine.request(JSONObject().put("action", action).put("id", hash).apply(setup)) as JSONObject
            perform("inspect") { put("magnet", magnet) }
            val metadataReady = withTimeoutOrNull(12_000) {
                while (perform("status").getJSONArray("files").length() == 0) delay(80)
                true
            }
            assertEquals("local seed metadata", true, metadataReady)
            assertEquals(0L, perform("status").getLong("downloaded"))
            val playable = perform("stream") { put("index", 0) }
            val context = InstrumentationRegistry.getInstrumentation().targetContext
            engine.openPlayback(context, URI(playable.getString("url"))).use { input ->
                for (offset in listOf(12, 2_700_000)) {
                    val actual = ByteArray(96)
                    assertEquals(actual.size, Os.pread(input.fileDescriptor, actual, 0, actual.size, offset.toLong()))
                    assertArrayEquals(payload.copyOfRange(offset, offset + actual.size), actual)
                    assertTrue(perform("status").getLong("downloaded") < payload.size)
                }
                val library = LibVLC(context, arrayListOf("--aout=dummy", "--vout=dummy"))
                val player = MediaPlayer(library)
                try {
                    val media = Media(library, input.fileDescriptor)
                    try { player.media = media } finally { media.release() }
                    player.play()
                    val started = withTimeoutOrNull(20_000) {
                        while (player.time < 200) delay(50)
                        true
                    }
                    assertEquals("VLC clock advanced through the incomplete descriptor", true, started)
                    assertTrue(perform("status").getLong("downloaded") < payload.size)
                } finally {
                    input.cancelReads()
                    player.stop()
                    player.release()
                    library.release()
                }
            }
        } finally {
            engine.close()
            seed.stop()
            root.deleteRecursively()
        }
    }

    @Test fun cachedMetadataAndCompletedFilesSurviveOfflineRestart(): Unit = runBlocking {
        val root = File(InstrumentationRegistry.getInstrumentation().targetContext.cacheDir, "bt-recovery-" + UUID.randomUUID()).apply { mkdirs() }
        val hash = "3aa1809532a83cdf644795b16a4c760b5320011b"
        val payload = "recovery fixture payload\n".toByteArray()
        val destination = File(root, "downloads/$hash").apply { mkdirs() }
        File(destination, "fixture.bin").writeBytes(payload)
        File(root, "$hash.torrent").writeBytes(Base64.decode("ZDQ6aW5mb2Q2Omxlbmd0aGkyNWU0Om5hbWUxMTpmaXh0dXJlLmJpbjEyOnBpZWNlIGxlbmd0aGkxNjM4NGU2OnBpZWNlczIwOme4P8p78e5zSkegHWQO5857URNLZWU=", Base64.DEFAULT))
        File(root, "tasks.json").writeText(JSONArray().put(JSONObject().put("magnet", "magnet:?xt=urn:btih:$hash").put("downloading", true).put("paused", false)).toString())
        var engine: TorrentEngine? = null
        try {
            for (pass in 0..1) {
                engine = TorrentEngine(root)
                var snapshot = JSONObject()
                for (attempt in 0 until 100) {
                    snapshot = (engine.request(JSONObject().put("action", "list")) as JSONArray).getJSONObject(0)
                    if (snapshot.getString("state") == "complete") break
                    delay(50)
                }
                assertEquals("complete", snapshot.getString("state"))
                assertEquals(1, snapshot.getJSONArray("files").length())
                assertEquals(payload.size.toLong(), snapshot.getLong("downloaded"))
                assertArrayEquals(payload, File(destination, "fixture.bin").readBytes())
                val url = URI((engine.request(JSONObject().put("action", "stream").put("id", hash).put("index", 0)) as JSONObject).getString("url"))
                assertTrue(engine.ownsStream(url))
                engine.openPlayback(InstrumentationRegistry.getInstrumentation().targetContext, url).use { input ->
                    val bytes = ByteArray(9)
                    assertEquals(bytes.size, Os.pread(input.fileDescriptor, bytes, 0, bytes.size, 3))
                    assertArrayEquals(payload.copyOfRange(3, 12), bytes)
                }
                engine.close()
                assertFalse(engine.ownsStream(url))
                engine = null
                assertTrue(File(root, "$hash.resume").isFile)
                if (pass == 0) assertTrue(File(root, "$hash.torrent").delete())
            }
        } finally { engine?.close(); root.deleteRecursively() }
    }
}
