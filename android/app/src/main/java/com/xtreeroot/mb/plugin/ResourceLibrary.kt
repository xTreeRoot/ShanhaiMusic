package com.xtreeroot.mb.plugin

import com.xtreeroot.mb.music.Track
import org.json.JSONArray
import org.json.JSONObject

internal data class ResourceSearchEntry(val id: String, val query: String, val label: String)
internal data class ResourceFolder(val id: String, val name: String, val resources: List<Track>)
internal data class ResourcePlaybackEntry(val id: String, val resourceId: String, val fileIndex: Int, val track: Track,
                                        val position: Long, val duration: Long, val updatedAt: Long) {
    val resumePosition: Long get() = if (duration > 0 && position.toDouble() / duration >= .97) 0 else position
}
internal data class ResourceDownloadEntry(val resource: Track, val state: JSONObject)
internal data class ResourceLibrarySnapshot(
    val searchHistory: List<ResourceSearchEntry> = emptyList(), val folders: List<ResourceFolder> = emptyList(),
    val favorites: List<Track> = emptyList(), val playbackHistory: List<ResourcePlaybackEntry> = emptyList(), val undoAvailable: Boolean = false,
    val supportsFileSelection: Boolean = false,
    val searchTracks: List<Track>? = null, val searchTotal: Int = 0, val searchMore: Boolean = false,
    val searchSources: List<String> = emptyList(), val completedSearchSources: Int = 0, val warnings: List<String> = emptyList(),
    val playable: Track? = null, val queue: List<Track> = emptyList(), val downloads: List<ResourceDownloadEntry>? = null,
)
private fun JSONObject.objects(key: String): List<JSONObject> = optJSONArray(key)?.let { array ->
    (0 until array.length()).mapNotNull(array::optJSONObject)
}.orEmpty()
private fun JSONObject.strings(key: String): List<String> = optJSONArray(key)?.let { array ->
    (0 until array.length()).mapNotNull { array.opt(it) as? String }
}.orEmpty()

/** 通用资源库操作，不在宿主加入任何站点或来源标识。 */
internal suspend fun PluginSource.resourceLibrary(action: String = "snapshot", values: JSONObject = JSONObject()): ResourceLibrarySnapshot {
    val value = runtime.invoke("resourceLibrary", values.put("action", action)) as? JSONObject ?: throw PluginException("资源库返回格式错误")
    val search = value.optJSONObject("searchResult")
    val sources = search?.objects("resourceSources").orEmpty()
    return ResourceLibrarySnapshot(
        searchHistory = value.objects("searchHistory").map { ResourceSearchEntry(it.getString("id"), it.getString("query"), it.optString("label", it.getString("query"))) },
        folders = value.objects("folders").map { ResourceFolder(it.getString("id"), it.getString("name"), tracks(it.optJSONArray("resources") ?: JSONArray())) },
        favorites = tracks(value.optJSONArray("favorites") ?: JSONArray()),
        playbackHistory = value.objects("playbackHistory").mapNotNull { entry ->
            entry.optJSONObject("track")?.let { track(it) }?.let { track -> ResourcePlaybackEntry(entry.getString("id"), entry.getString("resourceId"),
                entry.getInt("fileIndex"), track, entry.optLong("position"), entry.optLong("duration"), entry.optLong("updatedAt")) }
        },
        undoAvailable = value.optBoolean("undoAvailable"),
        supportsFileSelection = value.optBoolean("supportsFileSelection"),
        searchTracks = search?.let { tracks(it.optJSONArray("tracks") ?: JSONArray()) },
        searchTotal = search?.optInt("total") ?: 0, searchMore = search?.optBoolean("more") == true,
        searchSources = sources.map { it.getString("name") }, completedSearchSources = sources.count { it.optString("state") == "complete" },
        warnings = search?.strings("warnings").orEmpty(),
        playable = value.optJSONObject("playable")?.let { track(it) }, queue = tracks(value.optJSONArray("queue") ?: JSONArray()),
        downloads = value.optJSONArray("downloads")?.let { value.objects("downloads").mapNotNull { entry ->
            entry.optJSONObject("resource")?.let { track(it) }?.let { track -> ResourceDownloadEntry(track, entry.getJSONObject("state")) }
        } },
    )
}
internal suspend fun PluginSource.recordResourcePlayback(track: Track, position: Long, duration: Long) {
    if (track.resourceParentId == null) return
    val value = JSONObject().put("id", track.sourceTrackId).put("name", track.title).put("resourceParentId", track.resourceParentId)
        .put("resourceType", track.resourceType).put("resourceFileIndex", track.resourceFileIndex)
    runtime.invoke("resourceLibrary", JSONObject().put("action", "recordPlayback").put("id", track.sourceTrackId)
        .put("track", value).put("position", position.coerceAtLeast(0)).put("duration", duration.coerceAtLeast(0)))
}
