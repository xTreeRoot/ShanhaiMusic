package com.xtreeroot.mb.torrent

import android.content.Context
import android.content.Intent
import androidx.core.content.ContextCompat
import com.xtreeroot.mb.local.writeAtomic
import java.io.File
import org.json.JSONArray
import org.json.JSONObject
import org.libtorrent4j.AddTorrentParams
import org.libtorrent4j.Priority
import org.libtorrent4j.SessionManager
import org.libtorrent4j.Sha1Hash
import org.libtorrent4j.TorrentFlags
import org.libtorrent4j.TorrentHandle

/** 使用 libtorrent4j 的隔离会话；不含资源站点或搜索业务。 */
internal class TorrentEngine(directory: File) {
    private val directory = directory.canonicalFile
    private data class Task(val id: String, val magnet: String, var downloading: Boolean, var paused: Boolean)
    private val session = SessionManager(false)
    private val tasks = linkedMapOf<String, Task>()
    private var started = false

    private fun initialize() {
        if (started) return
        directory.mkdirs()
        session.start()
        session.listenInterfaces("0.0.0.0:0,[::]:0")
        started = true
        val state = File(directory, "tasks.json")
        if (state.isFile) {
            val entries = JSONArray(state.readText())
            for (i in 0 until entries.length()) {
                val item = entries.getJSONObject(i)
                add(item.getString("magnet"), item.optBoolean("downloading"), item.optBoolean("paused"))
            }
        }
    }

    private fun add(magnet: String, downloading: Boolean, paused: Boolean): Task {
        require(magnet.startsWith("magnet:?") && magnet.length <= 65536) { "请输入完整的磁力链接" }
        val parameters = AddTorrentParams.parseMagnetUri(magnet)
        val hash = parameters.infoHashes.best
        require(!hash.isAllZeros) { "磁力链接缺少有效的资源哈希" }
        val id = hash.toHex()
        tasks[id]?.let { return it }
        val destination = File(directory, "downloads/$id").apply { mkdirs() }
        val flags = if (downloading) TorrentFlags.UPDATE_SUBSCRIBE else TorrentFlags.UPLOAD_MODE.or_(TorrentFlags.DEFAULT_DONT_DOWNLOAD)
        session.download(magnet, destination, flags)
        return Task(id, magnet, downloading, paused).also { tasks[id] = it }
    }

    private fun handle(task: Task): TorrentHandle? = session.find(Sha1Hash.parseHex(task.id))?.takeIf { it.isValid }

    private fun configure(task: Task, handle: TorrentHandle) {
        handle.unsetFlags(TorrentFlags.AUTO_MANAGED)
        if (task.downloading) {
            handle.unsetFlags(TorrentFlags.UPLOAD_MODE.or_(TorrentFlags.DEFAULT_DONT_DOWNLOAD))
            handle.torrentFile()?.let { handle.prioritizeFiles(Array(it.numFiles()) { Priority.DEFAULT }) }
        }
        if (task.paused) handle.pause() else handle.resume()
    }

    private fun save() = writeAtomic(File(directory, "tasks.json"), JSONArray(tasks.values.map {
        JSONObject().put("magnet", it.magnet).put("downloading", it.downloading).put("paused", it.paused)
    }).toString())

    private fun snapshot(task: Task): JSONObject {
        val handle = handle(task)
        if (handle != null) configure(task, handle)
        val status = handle?.status(true)
        val result = JSONObject().put("id", task.id).put("magnet", task.magnet)
            .put("name", status?.name() ?: task.id).put("downloaded", status?.totalDone() ?: 0)
            .put("downloadRate", status?.downloadPayloadRate() ?: 0).put("uploadRate", status?.uploadPayloadRate() ?: 0)
            .put("peers", status?.numPeers() ?: 0).put("savePath", File(directory, "downloads/${task.id}").absolutePath)
        val files = JSONArray()
        val info = handle?.torrentFile()
        var state = if (info == null) "metadata" else if (task.downloading) "downloading" else "ready"
        if (info != null) {
            val storage = info.files()
            val progress = handle.fileProgress()
            var done = 0L
            var size = 0L
            for (index in 0 until storage.numFiles()) {
                if (storage.padFileAt(index)) continue
                val relative = storage.filePath(index)
                val parent = File(directory, "downloads/${task.id}").canonicalFile
                val file = File(parent, relative).canonicalFile
                require(file.toPath().startsWith(parent.toPath())) { "种子包含不安全的文件路径" }
                val length = storage.fileSize(index)
                val complete = progress.getOrElse(index) { 0L }
                done += complete; size += length
                val item = JSONObject().put("index", index).put("name", relative).put("size", length).put("downloaded", complete)
                if (complete == length && file.isFile) item.put("path", file.absolutePath)
                files.put(item)
            }
            result.put("size", size).put("progress", if (size > 0) done.toDouble() / size else 1.0)
            if (done >= size) state = "complete"
        }
        if (task.paused && state != "complete") state = "paused"
        status?.errorCode()?.takeIf { it.value != 0 }?.let { state = "error"; result.put("error", it.message) }
        return result.put("files", files).put("state", state)
    }

    @Synchronized fun request(input: JSONObject): Any {
        initialize()
        val action = input.getString("action")
        if (action == "list") return JSONArray(tasks.values.map(::snapshot))
        val task = if (action in setOf("inspect", "start") && input.has("magnet")) add(input.getString("magnet"), action == "start", false)
            else tasks[input.getString("id")] ?: error("下载任务不存在")
        when (action) {
            "start", "resume" -> {
                if (!task.downloading) {
                    handle(task)?.let(session::remove)
                    session.download(task.magnet, File(directory, "downloads/${task.id}"), TorrentFlags.UPDATE_SUBSCRIBE)
                }
                task.downloading = true; task.paused = false; TorrentEngines.startService()
            }
            "pause" -> task.paused = true
            "remove" -> {
                handle(task)?.let(session::remove)
                tasks.remove(task.id); save()
                return JSONObject().put("removed", true)
            }
            "inspect", "status" -> Unit
            else -> error("不支持的下载操作")
        }
        save()
        return snapshot(task)
    }

    @Synchronized fun active(): Boolean = started && tasks.values.any { it.downloading && !it.paused && handle(it)?.status(true)?.isSeeding != true }
    @Synchronized fun pauseAll() { tasks.values.forEach { it.paused = true; handle(it)?.pause() }; if (started) save() }
}

internal object TorrentEngines {
    private var context: Context? = null
    private val engines = java.util.concurrent.ConcurrentHashMap<String, TorrentEngine>()
    fun configure(context: Context) { this.context = context.applicationContext }
    fun forDirectory(directory: File): TorrentEngine = engines.getOrPut(directory.canonicalPath) { TorrentEngine(directory) }
    fun startService() { context?.let { ContextCompat.startForegroundService(it, Intent(it, TorrentDownloadService::class.java)) } }
    fun active(): Boolean = engines.values.any(TorrentEngine::active)
    fun pauseAll() { engines.values.forEach(TorrentEngine::pauseAll) }
}
