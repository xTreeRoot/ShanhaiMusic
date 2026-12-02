package com.xtreeroot.mb.torrent

import androidx.test.platform.app.InstrumentationRegistry
import com.xtreeroot.mb.plugin.PluginManifest
import com.xtreeroot.mb.plugin.PluginRuntime
import com.xtreeroot.mb.plugin.PluginSource
import java.io.File
import java.util.UUID
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

/** 在真实 Android 运行时加载发版插件，验证 QuickJS → JNI → libtorrent。 */
class TorrentPluginDeviceTest {
    @Test fun packagedPluginRunsSearchFavoritesAndNativeMetadata() = runBlocking {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val app = instrumentation.targetContext
        val root = File(app.cacheDir, "bt-test-" + UUID.randomUUID()).apply { mkdirs() }
        val code = File(root, "code").apply { mkdirs() }
        val data = File(root, "data")
        for (name in listOf("index.js", "plugin.json")) {
            instrumentation.context.assets.open("BitTorrentPlugin/$name").use { input -> File(code, name).outputStream().use(input::copyTo) }
        }
        val manifest = PluginManifest.parse(JSONObject(File(code, "plugin.json").readText()))
        val runtime = PluginRuntime(app.assets, code, data, manifest)
        try {
            val source = PluginSource(manifest, runtime)
            val magnet = "magnet:?xt=urn:btih:" + "a".repeat(40) + "&dn=LocalTest"
            val result = source.search(magnet, 1)
            assertEquals(1, result.tracks.size)
            assertEquals(magnet, result.tracks.first().resourceUrl)
            runtime.invoke("like", JSONObject().put("id", "a".repeat(40)).put("on", true))
            val favorite = runtime.invoke("liked", JSONObject().put("offset", 0)) as JSONObject
            assertEquals(1, favorite.getJSONArray("tracks").length())
            val snapshot = source.resourceAction("a".repeat(40), "inspect")
            assertEquals("metadata", snapshot.getString("state"))
            assertEquals(0, snapshot.getLong("downloaded"))
            assertTrue(snapshot.getString("savePath").startsWith(data.canonicalPath))
            assertEquals("paused", source.resourceAction("a".repeat(40), "pause").getString("state"))
        } finally { runtime.close(); root.deleteRecursively() }
    }
}
