package com.xtreeroot.mb.edge

import com.xtreeroot.mb.music.Track
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import org.json.JSONArray
import org.json.JSONObject
import java.net.URI
import java.util.UUID

internal data class FusionRef(val source: String, val id: String, val device: String = "") {
    fun json() = JSONObject().put("source", source).put("id", id).also { if (device.isNotEmpty()) it.put("device", device) }
}

internal data class FusionMedia(val reference: DeviceBackupReference, val extension: String) {
    init { require(Regex("[a-z0-9]{1,8}").matches(extension)) }
    fun json() = reference.encode().put("extension", extension)
    companion object {
        fun parse(value: JSONObject) = FusionMedia(DeviceBackupReference(value.optString("index"), value.optString("platform"),
            value.optLong("created"), value.optLong("bytes"), value.optString("sha256"), 0), value.getString("extension"))
    }
}

internal data class FusionTrack(val ref: FusionRef, val title: String, val artist: String = "", val kind: String = "",
                               val artwork: String = "", val duration: Long = 0, val media: FusionMedia? = null) {
    fun json() = ref.json().put("title", title).put("artist", artist).put("kind", kind).put("artwork", artwork).put("duration", duration)
        .also { if (media != null) it.put("media", media.json()) }
    fun track() = Track(ref.source, ref.id, title, artist, artwork.ifBlank { null }, duration,
        resourceType = kind.takeIf { it == "video" })
}

internal data class FusionLink(val ref: FusionRef, val title: String, val artwork: String = "", val count: Int = 0) {
    fun json() = ref.json().put("title", title).put("artwork", artwork).put("count", count)
}

internal data class FusionPlaylist(val id: String, val title: String, val tracks: List<FusionTrack> = emptyList(), val artwork: String = "") {
    fun json() = JSONObject().put("id", id).put("title", title).put("artwork", artwork).put("tracks", JSONArray(tracks.map(FusionTrack::json)))
}

internal data class FusionLibrary(val playlists: List<FusionPlaylist> = emptyList(), val links: List<FusionLink> = emptyList()) {
    fun json() = JSONObject().put("version", 1).put("playlists", JSONArray(playlists.map(FusionPlaylist::json)))
        .put("links", JSONArray(links.map(FusionLink::json)))

    fun create(id: String, title: String, tracks: List<FusionTrack>, artwork: String): FusionLibrary {
        if (playlists.any { it.id == id }) return this
        require(playlists.none { it.title == title }) { "已经有同名歌单" }
        return copy(playlists = playlists + FusionPlaylist(id, title, tracks.distinctBy(FusionTrack::ref), artwork))
    }

    fun edit(id: String, operation: (FusionPlaylist) -> FusionPlaylist): FusionLibrary {
        require(playlists.any { it.id == id }) { "歌单不存在" }
        return copy(playlists = playlists.map { if (it.id == id) operation(it) else it })
    }

    companion object {
        private fun JSONObject.ref() = FusionRef(getString("source"), getString("id"), optString("device"))
        private fun JSONObject.objects(key: String): List<JSONObject> = getJSONArray(key).let { rows ->
            List(rows.length()) { rows.getJSONObject(it) }
        }

        fun parse(value: JSONObject): FusionLibrary {
            require(value.getInt("version") == 1)
            return FusionLibrary(value.objects("playlists").map { item ->
                FusionPlaylist(item.getString("id"), item.getString("title"), item.objects("tracks").map { track ->
                    FusionTrack(track.ref(), track.getString("title"), track.optString("artist"), track.optString("kind"),
                        track.optString("artwork"), track.optLong("duration"), track.optJSONObject("media")?.let(FusionMedia::parse))
                }, item.optString("artwork"))
            }, value.objects("links").map { FusionLink(it.ref(), it.getString("title"), it.optString("artwork"), it.optInt("count")) })
        }
    }
}

internal fun fusionArtwork(raw: String?): String = raw?.takeIf {
    val uri = runCatching { URI(it) }.getOrNull()
    uri != null && uri.scheme == "https" && uri.host != null && uri.userInfo == null &&
        uri.rawQuery == null && uri.rawFragment == null && it.toByteArray().size <= 2048
}.orEmpty()

internal fun Track.fusionTrack(device: String? = null) = FusionTrack(
    FusionRef(if (device != null) "local" else sourceId, if (device != null) id else sourceTrackId, device.orEmpty()),
    title, artist, if (resourceType == "video" || videoWidth > 0) "video" else "audio",
    if (artworkHeaders.isEmpty()) fusionArtwork(artworkUrl) else "", durationMs.coerceAtLeast(0),
)

internal fun fusionID() = UUID.randomUUID().toString().replace("-", "")

internal suspend fun NodeClient.fusionLibrary(binding: NodeBinding, change: ((FusionLibrary) -> FusionLibrary)? = null,
                                              currentBinding: () -> Boolean = { true }): FusionLibrary {
    val key = PlatformDataKey("app", "fusion-library")
    val codec = PlatformDataCodec(binding.recoveryKey, binding.space)
    repeat(5) {
        currentCoroutineContext().ensureActive()
        if (!currentBinding()) throw kotlinx.coroutines.CancellationException()
        val record = read(binding, key)
        val current = when (record) {
            PlatformRecord.Missing -> FusionLibrary()
            is PlatformRecord.Deleted -> throw NodeException(NodeFailure.Deleted, 410)
            is PlatformRecord.Present -> FusionLibrary.parse(codec.open(key, 1, record.envelope).getJSONObject("value"))
        }
        if (change == null) return current
        val updated = change(current)
        if (updated == current) return current
        val body = JSONObject().put("value", updated.json())
        require(body.toString().toByteArray(Charsets.UTF_8).size <= 95 * 1024) { "歌单资料超过节点容量" }
        val envelope = codec.seal(key, 1, body)
        currentCoroutineContext().ensureActive()
        if (!currentBinding()) throw kotlinx.coroutines.CancellationException()
        try {
            if (record is PlatformRecord.Present) replace(binding, key, record.tag, envelope) else create(binding, key, envelope)
            return updated
        } catch (failure: NodeException) {
            if (failure.failure !in setOf(NodeFailure.Conflict, NodeFailure.Retryable)) throw failure
        }
    }
    throw NodeException(NodeFailure.Conflict, 412)
}
