package com.xtreeroot.mb.torrent

import android.content.Context
import android.content.Intent
import androidx.core.content.ContextCompat
import com.xtreeroot.mb.local.writeAtomic
import java.io.File
import java.io.RandomAccessFile
import java.net.URI
import java.util.UUID
import org.json.JSONArray
import org.json.JSONObject
import org.libtorrent4j.AddTorrentParams
import org.libtorrent4j.FileStorage
import org.libtorrent4j.Priority
import org.libtorrent4j.SessionManager
import org.libtorrent4j.SessionParams
import org.libtorrent4j.SettingsPack
import org.libtorrent4j.TorrentInfo
import org.libtorrent4j.TorrentStatus
import org.libtorrent4j.Entry
import org.libtorrent4j.swig.libtorrent
import org.libtorrent4j.swig.byte_vector
import org.libtorrent4j.swig.error_code
import java.nio.file.Files
import java.nio.file.StandardCopyOption
import android.os.SystemClock
import org.libtorrent4j.TorrentFlags
import org.libtorrent4j.TorrentHandle

/** 使用 libtorrent4j 的隔离会话；不含资源站点或搜索业务。 */
internal class TorrentEngine(directory: File, private val onDownloadStarted: () -> Unit = TorrentEngines::startService) {
    private val directory = directory.canonicalFile
    val destinations = TorrentDestinations(this.directory, TorrentEngines.context)
    private data class Task(val id: String, val magnet: String, var downloading: Boolean, var paused: Boolean,
        var handle: TorrentHandle, val localBytes: Long, val addedAt: Long = SystemClock.elapsedRealtime(),
        var metadataSaved: Boolean = false, var savedAt: Long = 0, var savedDone: Long = -1, var announcedAt: Long = 0,
        val streamDeadlines: MutableMap<Int, Long> = mutableMapOf())
    private val session = SessionManager(false)
    private val tasks = linkedMapOf<String, Task>()
    private var started = false
    private var sessionSavedAt = 0L
    private data class StreamFile(val id: String, val index: Int, val name: String, val size: Long)
    private val streams = linkedMapOf<URI, StreamFile>()

    private fun initialize() {
        if (started) return
        directory.mkdirs()
        val settings = SettingsPack().apply {
            setDhtBootstrapNodes("dht.libtorrent.org:25401,dht.transmissionbt.com:6881,router.bt.ouinet.work:6881")
            setEnableDht(true)
        }
        val params = runCatching { SessionParams(File(directory, "session-state.bin")) }.getOrElse { SessionParams() }
        session.start(params)
        session.applySettings(settings)
        session.listenInterfaces("0.0.0.0:0,[::]:0")
        started = true
        val state = File(directory, "tasks.json")
        if (state.isFile) {
            val entries = JSONArray(state.readText())
            for (i in 0 until entries.length()) {
                val item = entries.getJSONObject(i)
                val restored = add(item.getString("magnet"), item.optBoolean("downloading"), item.optBoolean("paused"))
                if (restored.downloading) destinations.preserveExisting(restored.id)
            }
        }
    }

    private fun add(magnet: String, downloading: Boolean, paused: Boolean): Task {
        require(magnet.startsWith("magnet:?") && magnet.length <= 65536) { "请输入完整的磁力链接" }
        val original = AddTorrentParams.parseMagnetUri(magnet)
        val hash = original.infoHashes.best
        require(!hash.isAllZeros) { "磁力链接缺少有效的资源哈希" }
        val id = hash.toHex()
        tasks[id]?.let { return it }
        var parameters = original
        val resume = File(directory, "$id.resume")
        if (resume.isFile) runCatching {
            val error = error_code()
            val restored = AddTorrentParams(libtorrent.read_resume_data_ex(byte_vector(resume.readBytes()), error))
            if (error.value() == 0 && restored.infoHashes.best == hash) parameters = restored
        }
        if (parameters.torrentInfo == null) runCatching {
            val info = TorrentInfo(File(directory, "$id.torrent"))
            if (info.infoHashes().best == hash) parameters.torrentInfo = info
        }
        val destination = File(directory, "downloads/$id").apply { mkdirs() }
        parameters.savePath = destination.absolutePath
        parameters.flags = parameters.flags.and_(TorrentFlags.AUTO_MANAGED.or_(TorrentFlags.PAUSED).or_(TorrentFlags.UPLOAD_MODE).or_(TorrentFlags.DEFAULT_DONT_DOWNLOAD).inv())
        if (paused) parameters.flags = parameters.flags.or_(TorrentFlags.PAUSED)
        if (!downloading) parameters.flags = parameters.flags.or_(TorrentFlags.DEFAULT_DONT_DOWNLOAD)
        parameters.torrentInfo?.let { info -> parameters.filePriorities(Array(info.numFiles()) { if (downloading) Priority.DEFAULT else Priority.IGNORE }) }
        val error = error_code()
        val handle = TorrentHandle(session.swig().add_torrent(parameters.swig(), error))
        require(error.value() == 0) { "无法添加下载：" + error.message() }
        val bytes = destination.walkTopDown().filter { it.isFile && !Files.isSymbolicLink(it.toPath()) }.take(10000).sumOf { it.length() }
        return Task(id, magnet, downloading, paused, handle, bytes).also { tasks[id] = it }
    }

    private fun handle(task: Task): TorrentHandle? = task.handle.takeIf { it.isValid }

    private fun writeBytes(file: File, bytes: ByteArray) {
        val temporary = File(file.parentFile, file.name + ".tmp")
        temporary.outputStream().use { it.write(bytes); it.fd.sync() }
        Files.move(temporary.toPath(), file.toPath(), StandardCopyOption.ATOMIC_MOVE, StandardCopyOption.REPLACE_EXISTING)
    }

    private fun checking(status: TorrentStatus) = status.state() in listOf(TorrentStatus.State.CHECKING_FILES, TorrentStatus.State.CHECKING_RESUME_DATA)

    private fun checkpoint(task: Task, force: Boolean = false) {
        val handle = handle(task) ?: return
        val info = handle.torrentFile() ?: return
        if (!task.metadataSaved) {
            val params = AddTorrentParams.parseMagnetUri(task.magnet).apply { torrentInfo = info }
            val bytes = Entry(libtorrent.write_torrent_file(params.swig(), libtorrent.getAllow_missing_piece_layer())).bencode()
            writeBytes(File(directory, "${task.id}.torrent"), bytes)
            task.metadataSaved = true
        }
        val status = handle.status(true)
        if (checking(status)) return // 核对期间不能用空位图覆盖已有分片。
        val now = SystemClock.elapsedRealtime()
        if (!force && !(status.isSeeding && task.savedDone != status.totalDone()) && now - task.savedAt < 5000) return
        if (!force && task.savedDone == status.totalDone() && now - task.savedAt < 30000) return
        val params = AddTorrentParams(handle.swig().get_resume_data(TorrentHandle.SAVE_INFO_DICT))
        writeBytes(File(directory, "${task.id}.resume"), AddTorrentParams.writeResumeDataBuf(params))
        task.savedAt = now; task.savedDone = status.totalDone()
    }

    private fun saveSession(force: Boolean = false) {
        val now = SystemClock.elapsedRealtime()
        if (!force && now - sessionSavedAt < 30000) return
        writeBytes(File(directory, "session-state.bin"), session.saveState())
        sessionSavedAt = now
    }

    private fun save() = writeAtomic(File(directory, "tasks.json"), JSONArray(tasks.values.map {
        JSONObject().put("magnet", it.magnet).put("downloading", it.downloading).put("paused", it.paused)
    }).toString())

    private fun snapshot(task: Task): JSONObject {
        val handle = handle(task)
        val status = handle?.status(true)
        val result = JSONObject().put("id", task.id).put("magnet", task.magnet)
            .put("name", status?.name() ?: task.id).put("downloaded", status?.totalDone() ?: 0)
            .put("downloadRate", status?.downloadPayloadRate() ?: 0).put("uploadRate", status?.uploadPayloadRate() ?: 0)
            .put("peers", status?.numPeers() ?: 0).put("savePath", File(directory, "downloads/${task.id}").absolutePath)
        val files = JSONArray()
        val info = handle?.torrentFile()
        val checking = status?.let(::checking) == true
        var state = if (info == null) { if (task.localBytes > 0) "restoring" else "metadata" } else if (checking) "checking" else if (task.downloading) "downloading" else "ready"
        result.put("localBytes", task.localBytes)
        if (info == null) result.put("metadataWaitSeconds", (SystemClock.elapsedRealtime() - task.addedAt) / 1000)
        if (checking) result.put("checkProgress", status?.progress())
        if (info != null) {
            val storage = info.files()
            val progress = handle.fileProgress(TorrentHandle.PIECE_GRANULARITY)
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
                val regular = !storage.fileFlags(index).and_(FileStorage.FLAG_SYMLINK).non_zero()
                if (regular && length > 0) item.put("streamable", true)
                if (!checking && regular && complete == length && file.isFile) item.put("path", file.absolutePath)
                files.put(item)
            }
            result.put("size", size).put("progress", if (size > 0) done.toDouble() / size else 1.0)
            if (done >= size && !checking) state = "complete"
            checkpoint(task)
        }
        if (task.paused && state != "complete") state = "paused"
        status?.errorCode()?.takeIf { it.value != 0 }?.let { state = "error"; result.put("error", it.message) }
        return destinations.decorate(result.put("files", files).put("state", state))
    }

    private fun start(task: Task) {
        if (!task.downloading) {
            // 元数据会话可能已被 peer 标为 finished，恢复完整传输时重建相同任务的句柄。
            val params = AddTorrentParams.parseMagnetUri(task.magnet)
            task.handle.torrentFile()?.let { params.torrentInfo = it }
            params.savePath = File(directory, "downloads/${task.id}").absolutePath
            params.flags = params.flags.and_(TorrentFlags.AUTO_MANAGED.or_(TorrentFlags.PAUSED)
                .or_(TorrentFlags.UPLOAD_MODE).or_(TorrentFlags.DEFAULT_DONT_DOWNLOAD).inv())
            params.torrentInfo?.let { params.filePriorities(Array(it.numFiles()) { Priority.DEFAULT }) }
            session.remove(task.handle)
            val error = error_code()
            task.handle = TorrentHandle(session.swig().add_torrent(params.swig(), error))
            check(error.value() == 0) { "无法开始下载：" + error.message() }
            task.streamDeadlines.clear()
        }
        destinations.bind(task.id)
        task.downloading = true
        task.paused = false
        task.handle.resume()
        AddTorrentParams.parseMagnetUri(task.magnet).peers().forEach { task.handle.swig().connect_peer(it.swig()) }
        task.handle.forceReannounce()
        save()
        onDownloadStarted()
    }

    private fun openStream(task: Task, index: Int): JSONObject {
        val info = task.handle.torrentFile() ?: error("文件列表尚未就绪，请稍后刷新")
        val storage = info.files()
        require(index in 0 until storage.numFiles() && !storage.padFileAt(index)
            && !storage.fileFlags(index).and_(FileStorage.FLAG_SYMLINK).non_zero()) { "无效的 BT 文件" }
        val size = storage.fileSize(index)
        require(size > 0 && !storage.fileAbsolutePath(index)) { "无效的 BT 文件" }
        val status = task.handle.status(true)
        val complete = !checking(status) && task.handle.fileProgress(TorrentHandle.PIECE_GRANULARITY)[index] == size
        if (!complete && (!task.downloading || task.paused)) start(task)
        val file = StreamFile(task.id, index, storage.filePath(index), size)
        streams.entries.firstOrNull { it.value == file }?.let { return JSONObject().put("url", it.key.toString()) }
        if (streams.size >= 128) streams.remove(streams.keys.first())
        val url = TorrentPlaybackInput.address(UUID.randomUUID().toString())
        streams[URI(url)] = file
        return JSONObject().put("url", url)
    }

    @Synchronized private fun readStream(url: URI, offset: Long, limit: Int): ByteArray {
        val file = streams[url] ?: error("播放资源已关闭")
        val task = tasks[file.id] ?: error("下载任务不存在")
        val handle = task.handle
        val storage = handle.torrentFile()?.files() ?: error("文件列表尚未就绪")
        require(file.index in 0 until storage.numFiles() && offset in 0 until file.size)
        val status = handle.status(true)
        status.errorCode()?.takeIf { it.value != 0 }?.let { error(it.message) }
        if (checking(status)) return ByteArray(0)
        val absolute = storage.fileOffset(file.index) + offset
        val pieceLength = storage.pieceLength()
        val piece = (absolute / pieceLength).toInt()
        if (!handle.havePiece(piece)) {
            check(!task.paused) { "下载已暂停" }
            val now = SystemClock.elapsedRealtime()
            val deadlines = task.streamDeadlines.iterator()
            while (deadlines.hasNext()) {
                val entry = deadlines.next()
                if (now - entry.value >= 2000 || handle.havePiece(entry.key)) {
                    handle.resetPieceDeadline(entry.key); deadlines.remove()
                }
            }
            if (piece !in task.streamDeadlines && task.streamDeadlines.size < 8) {
                handle.setPieceDeadline(piece, 0); task.streamDeadlines[piece] = now
            }
            return ByteArray(0)
        }
        val root = File(directory, "downloads").canonicalFile
        val parent = File(root, file.id)
        val payload = File(parent, file.name).canonicalFile
        require(payload.toPath().startsWith(parent.toPath()) && payload.isFile) { "无效的 BT 文件位置" }
        val bytes = ByteArray(minOf(file.size - offset, pieceLength - absolute % pieceLength, limit.toLong()).toInt())
        RandomAccessFile(payload, "r").use { it.seek(offset); it.readFully(bytes) }
        return bytes
    }

    @Synchronized fun ownsStream(url: URI): Boolean = url in streams

    @Synchronized fun openPlayback(context: Context, url: URI): TorrentPlaybackInput {
        val file = streams[url] ?: error("播放资源已关闭")
        return TorrentPlaybackInput(context, file.size) { offset, count -> readStream(url, offset, count) }
    }

    @Synchronized fun stopPlaybackStreams() = streams.clear()

    @Synchronized fun request(input: JSONObject): Any {
        initialize()
        saveSession()
        val action = input.getString("action")
        if (action == "list") return JSONArray(tasks.values.map(::snapshot))
        val task = if (action in setOf("inspect", "start") && input.has("magnet")) add(input.getString("magnet"), action == "start", false)
            else tasks[input.getString("id")] ?: error("下载任务不存在")
        when (action) {
            "stream" -> return openStream(task, input.getInt("index"))
            "start" -> start(task)
            "resume" -> {
                if (destinations.retry(task.id)) return snapshot(task)
                start(task)
            }
            "pause" -> { pause(task); checkpoint(task, true) }
            "remove" -> {
                handle(task)?.let(session::remove)
                streams.entries.removeIf { it.value.id == task.id }
                tasks.remove(task.id); save()
                return JSONObject().put("removed", true)
            }
            "inspect", "status" -> {
                if (action == "inspect" && !task.paused && handle(task)?.torrentFile() == null && SystemClock.elapsedRealtime() - task.announcedAt >= 15000) {
                    handle(task)?.forceDHTAnnounce(); handle(task)?.forceReannounce(); task.announcedAt = SystemClock.elapsedRealtime()
                }
            }
            else -> error("不支持的下载操作")
        }
        save()
        return snapshot(task)
    }

    @Synchronized fun active(): Boolean {
        if (!started) return false
        var transferring = false
        for (task in tasks.values) {
            checkpoint(task)
            val complete = handle(task)?.status(true)?.isSeeding == true
            if (complete && destinations.needsExport(task.id)) snapshot(task)
            if (task.downloading && !task.paused && !complete) transferring = true
        }
        saveSession()
        return destinations.active() || transferring
    }
    private fun pause(task: Task) {
        task.paused = true
        task.streamDeadlines.clear()
        handle(task)?.let { it.clearPieceDeadlines(); it.pause() }
    }
    @Synchronized fun pauseAll() { tasks.values.forEach { pause(it); checkpoint(it, true) }; if (started) { save(); saveSession(true) } }
    @Synchronized fun close() {
        if (!started) return
        stopPlaybackStreams()
        tasks.values.forEach { checkpoint(it, true) }; saveSession(true); session.stop(); started = false; tasks.clear()
    }
}

internal object TorrentEngines {
    internal var context: Context? = null
    private val engines = java.util.concurrent.ConcurrentHashMap<String, TorrentEngine>()
    fun configure(context: Context) { this.context = context.applicationContext }
    fun forDirectory(directory: File): TorrentEngine = engines.computeIfAbsent(directory.canonicalPath) { TorrentEngine(directory) }
    fun startService() { context?.let { ContextCompat.startForegroundService(it, Intent(it, TorrentDownloadService::class.java)) } }
    fun active(): Boolean = engines.values.any(TorrentEngine::active)
    fun pauseAll() { engines.values.forEach(TorrentEngine::pauseAll) }
}
