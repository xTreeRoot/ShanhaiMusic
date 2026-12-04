package com.xtreeroot.mb.torrent

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.DocumentsContract
import com.xtreeroot.mb.local.writeAtomic
import java.io.File
import java.security.MessageDigest
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import org.json.JSONObject

/** 使用系统持久目录授权保存完成文件，不把 content URI 冒充本地路径交给 BT。 */
internal class TorrentDestinations(private val directory: File, private val context: Context?) {
    private val file = File(directory, "save-locations.json")
    private val document = if (file.isFile) JSONObject(file.readText()) else JSONObject()
    private val bindings = document.optJSONObject("tasks") ?: JSONObject().also { document.put("tasks", it) }
    private val jobs = mutableSetOf<String>()
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private fun save() = writeAtomic(file, document.toString())
    @Synchronized fun name(): String = document.optString("name").ifBlank { "山海下载目录" }
    @Synchronized fun select(uri: Uri?) {
        if (uri == null) { document.remove("tree"); document.remove("name") }
        else {
            val resolver = checkNotNull(context) { "无法访问系统文件服务" }.contentResolver
            val root = DocumentsContract.buildDocumentUriUsingTree(uri, DocumentsContract.getTreeDocumentId(uri))
            val name = resolver.query(root, arrayOf(DocumentsContract.Document.COLUMN_DISPLAY_NAME, DocumentsContract.Document.COLUMN_FLAGS), null, null, null)?.use {
                require(it.moveToFirst() && it.getInt(1) and DocumentsContract.Document.FLAG_DIR_SUPPORTS_CREATE != 0) { "请选择可写入的文件夹" }; it.getString(0)
            } ?: error("无法读取所选文件夹")
            resolver.takePersistableUriPermission(uri, Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION)
            document.put("tree", uri.toString()).put("name", name)
        }
        save()
    }
    @Synchronized fun preserveExisting(id: String) { if (!bindings.has(id)) { bindings.put(id, JSONObject()); save() } }
    @Synchronized fun bind(id: String) {
        if (bindings.has(id)) return
        bindings.put(id, JSONObject().put("tree", document.optString("tree"))); save()
    }
    @Synchronized fun retry(id: String): Boolean {
        val binding = bindings.optJSONObject(id) ?: return false
        val issue = binding.remove("issue") ?: return false
        try { save() } catch (error: Exception) { binding.put("issue", issue); throw error }
        return true
    }
    @Synchronized fun needsExport(id: String, selection: Set<Int>?): Boolean {
        val binding = bindings.optJSONObject(id) ?: return false
        val selected = selection?.sorted()?.let { org.json.JSONArray(it).toString() }.orEmpty()
        val changed = binding.optString("selection") != selected
        return binding.optString("tree").isNotBlank() && id !in jobs &&
            (changed || (!binding.optBoolean("completed") && !binding.has("issue")))
    }
    @Synchronized fun exported(id: String): Uri? = bindings.optJSONObject(id)?.takeIf { it.optBoolean("completed") }?.optString("folder")?.takeIf(String::isNotBlank)?.let(Uri::parse)
    @Synchronized fun active(): Boolean = jobs.isNotEmpty()
    @Synchronized fun decorate(snapshot: JSONObject): JSONObject {
        val id = snapshot.optString("id")
        val binding = bindings.optJSONObject(id) ?: return snapshot
        val tree = binding.optString("tree").takeIf(String::isNotBlank) ?: return snapshot
        val selection = snapshot.optJSONArray("selection")?.toString().orEmpty()
        if (binding.optString("selection") != selection) {
            if (id in jobs) return snapshot
            val previous = JSONObject(binding.toString())
            binding.put("selection", selection).remove("completed")
            binding.remove("issue")
            binding.remove("folder")
            try { save() } catch (error: Exception) { bindings.put(id, previous); throw error }
        }
        if (binding.optBoolean("completed")) binding.optString("folder").takeIf(String::isNotBlank)?.let { snapshot.put("savedFolderURI", it) }
        else if (snapshot.optString("state") == "complete") {
            if (binding.has("issue")) snapshot.put("state", "saveError").put("message", binding.getString("issue"))
            else {
                snapshot.put("state", "saving").put("message", "下载完成，正在保存到所选文件夹")
                if (jobs.add(id)) {
                    val files = snapshot.getJSONArray("files").let { array -> (0 until array.length()).map { JSONObject(array.getJSONObject(it).toString()) } }
                        .filter { selection.isEmpty() || it.optBoolean("selected") }
                    val title = snapshot.optString("name").ifBlank { files.firstOrNull()?.optString("name")?.substringBefore('/') ?: "下载的资源" }
                    scope.launch {
                        try { val folder = export(id, Uri.parse(tree), title, files); finish(id, folder, null) }
                        catch (_: Exception) { finish(id, null, "下载已完成，但保存到所选目录失败，请检查目录权限和空间后重试") }
                    }
                }
            }
        }
        return snapshot
    }
    @Synchronized private fun working(id: String, uri: Uri) { bindings.getJSONObject(id).put("working", uri.toString()); save() }
    @Synchronized private fun clearWorking(id: String) { bindings.getJSONObject(id).remove("working"); save() }
    @Synchronized private fun previousWorking(id: String): Uri? = bindings.getJSONObject(id).optString("working").takeIf(String::isNotBlank)?.let(Uri::parse)
    @Synchronized private fun finish(id: String, folder: Uri?, issue: String?) {
        val binding = bindings.getJSONObject(id)
        val prior = JSONObject(binding.toString())
        if (folder != null) binding.put("completed", true).put("folder", folder.toString()).remove("working")
        else binding.put("issue", issue)
        try { save() } catch (_: Exception) { bindings.put(id, prior.put("issue", "保存记录失败，原下载文件仍保留，可重试")) }
        jobs.remove(id)
    }
    private fun export(id: String, tree: Uri, title: String, files: List<JSONObject>): Uri {
        require(files.isNotEmpty()) { "下载文件尚未就绪" }
        val resolver = checkNotNull(context).contentResolver
        // working 只记录本任务自行创建的目录，失败和重启重试均不触碰用户的已有文件。
        previousWorking(id)?.let { require(DocumentsContract.deleteDocument(resolver, it)) { "无法清理上次未完成的保存" }; clearWorking(id) }
        val root = DocumentsContract.buildDocumentUriUsingTree(tree, DocumentsContract.getTreeDocumentId(tree))
        fun create(parent: Uri, name: String, mime: String): Uri = DocumentsContract.createDocument(resolver, parent, mime, name) ?: error("无法创建文件")
        val label = title.map { if (it.isISOControl() || it in "/\\:") '-' else it }.joinToString("")
            .trim { it.isWhitespace() || it == '.' }.take(60).ifBlank { "下载的资源" }
        val availableName = (1..999).asSequence().map { if (it == 1) label else "$label ($it)" }
            .firstOrNull { subdirectory(tree, root, it) == null } ?: error("下载文件夹重名过多")
        val folder = create(root, availableName, DocumentsContract.Document.MIME_TYPE_DIR)
        try {
            working(id, folder)
            val allowed = File(File(directory, "downloads").canonicalFile, id)
            for (file in files) {
                val source = File(file.getString("path")).canonicalFile
                val expected = file.getLong("size")
                require(source.isFile && source.length() == expected && source.toPath().startsWith(allowed.toPath())) { "原下载文件缺失或大小有变化" }
                val raw = file.getString("name").split('/', '\\')
                require(raw.isNotEmpty() && raw.none { it.isBlank() || it == "." || it == ".." }) { "文件路径无效" }
                val parts = if (raw.size > 1 && raw.first() == title) raw.drop(1) else raw
                var parent = folder
                for (part in parts.dropLast(1)) {
                    // 多个文件共享层级时，复用本次导出创建的目录。
                    parent = subdirectory(tree, parent, part) ?: create(parent, part, DocumentsContract.Document.MIME_TYPE_DIR)
                }
                val target = create(parent, parts.last(), "application/octet-stream")
                val digest = MessageDigest.getInstance("SHA-256")
                var written = 0L
                val output = resolver.openOutputStream(target, "wt") ?: error("无法写入文件")
                source.inputStream().use { input -> output.use { out ->
                    val buffer = ByteArray(1024 * 1024)
                    while (true) { val n = input.read(buffer); if (n < 0) break; out.write(buffer, 0, n); digest.update(buffer, 0, n); written += n }
                } }
                require(written == expected) { "保存不完整" }
                val verify = MessageDigest.getInstance("SHA-256")
                (resolver.openInputStream(target) ?: error("无法验证保存文件")).use { input ->
                    val buffer = ByteArray(1024 * 1024)
                    while (true) { val n = input.read(buffer); if (n < 0) break; verify.update(buffer, 0, n) }
                }
                require(digest.digest().contentEquals(verify.digest())) { "保存校验失败" }
            }
            return folder
        } catch (error: Exception) { runCatching { if (DocumentsContract.deleteDocument(resolver, folder)) clearWorking(id) }; throw error }
    }
    private fun subdirectory(tree: Uri, parent: Uri, name: String): Uri? {
        val resolver = checkNotNull(context).contentResolver
        val children = DocumentsContract.buildChildDocumentsUriUsingTree(tree, DocumentsContract.getDocumentId(parent))
        resolver.query(children, arrayOf(DocumentsContract.Document.COLUMN_DOCUMENT_ID, DocumentsContract.Document.COLUMN_DISPLAY_NAME, DocumentsContract.Document.COLUMN_MIME_TYPE), null, null, null)?.use {
            while (it.moveToNext()) if (it.getString(1) == name && it.getString(2) == DocumentsContract.Document.MIME_TYPE_DIR) return DocumentsContract.buildDocumentUriUsingTree(tree, it.getString(0))
        }
        return null
    }
}
