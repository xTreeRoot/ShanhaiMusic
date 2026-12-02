package com.xtreeroot.mb.torrent

import com.xtreeroot.mb.plugin.PluginManifest
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class ResourceLinkTest {
    @Test fun acceptsStandardMagnetsAndRejectsFilePaths() {
        assertNotNull(resourceLink("magnet:?xt=urn:btih:" + "a".repeat(40)))
        assertNotNull(resourceLink("magnet:?xt=urn:btih:" + "A".repeat(32)))
        assertNotNull(resourceLink("magnet:?xt=urn:btmh:1220" + "a".repeat(64)))
        assertNull(resourceLink("magnet:?xt=urn:btih:broken"))
        assertNull(resourceLink("file:///etc/passwd"))
    }
    @Test fun networkPermissionDoesNotImplyTorrentPermission() {
        assertFalse(PluginManifest.parse(JSONObject("""{"id":"test","permissions":{"network":["*"]}}""")).torrent)
        assertTrue(PluginManifest.parse(JSONObject("""{"id":"test","permissions":{"torrent":true}}""")).torrent)
    }
}
