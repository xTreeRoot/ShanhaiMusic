package com.xtreeroot.mb.storage

import android.content.Context
import android.content.Intent
import android.database.Cursor
import android.database.MatrixCursor
import android.net.Uri
import android.os.CancellationSignal
import android.os.ParcelFileDescriptor
import android.provider.DocumentsContract
import android.provider.DocumentsProvider
import android.webkit.MimeTypeMap
import com.xtreeroot.mb.R
import java.io.File
import java.io.FileNotFoundException

/** 只把插件的下载内容交给系统文件应用，账号、收藏和续传状态不在浏览范围内。 */
class ResourceDocumentsProvider : DocumentsProvider() {
    override fun onCreate() = true
    private val appContext get() = requireNotNull(context)

    override fun queryRoots(projection: Array<out String>?): Cursor = MatrixCursor(projection ?: rootColumns).apply {
        row(mapOf(DocumentsContract.Root.COLUMN_ROOT_ID to rootId, DocumentsContract.Root.COLUMN_DOCUMENT_ID to rootDocument,
            DocumentsContract.Root.COLUMN_TITLE to "山海下载", DocumentsContract.Root.COLUMN_ICON to R.drawable.ic_download,
            DocumentsContract.Root.COLUMN_FLAGS to (DocumentsContract.Root.FLAG_LOCAL_ONLY or DocumentsContract.Root.FLAG_SUPPORTS_IS_CHILD),
            DocumentsContract.Root.COLUMN_AVAILABLE_BYTES to appContext.filesDir.freeSpace))
    }
    override fun queryDocument(documentId: String, projection: Array<out String>?): Cursor = MatrixCursor(projection ?: documentColumns).apply { document(documentId) }
    override fun queryChildDocuments(parentDocumentId: String, projection: Array<out String>?, sortOrder: String?): Cursor = MatrixCursor(projection ?: documentColumns).apply {
        if (parentDocumentId == rootDocument) {
            File(appContext.filesDir, "plugins/data").listFiles().orEmpty().filter { it.isDirectory }.forEach {
                runCatching { downloadRoot(appContext, it.name) }.getOrNull()?.takeIf(File::isDirectory)?.let { _ -> document(it.name + ":") }
            }
        } else {
            val parent = resolve(parentDocumentId)
            if (!parent.isDirectory) throw FileNotFoundException("不是下载目录")
            parent.listFiles().orEmpty().sortedWith(compareBy<File>({ !it.isDirectory }, { it.name.lowercase() })).forEach { child ->
                val id = parentDocumentId + (if (parentDocumentId.endsWith(':')) "" else "/") + child.name
                // 跳过指向下载目录外部的符号链接。
                runCatching { resolve(id) }.getOrNull()?.let { document(id) }
            }
        }
    }
    override fun openDocument(documentId: String, mode: String, signal: CancellationSignal?): ParcelFileDescriptor {
        signal?.throwIfCanceled()
        if (mode != "r") throw FileNotFoundException("下载目录只提供读取")
        val file = resolve(documentId)
        if (!file.isFile) throw FileNotFoundException("文件不存在")
        return ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY)
    }
    override fun isChildDocument(parentDocumentId: String, documentId: String): Boolean = runCatching {
        if (parentDocumentId == rootDocument) { resolve(documentId); documentId != rootDocument }
        else { val parent = resolve(parentDocumentId); val child = resolve(documentId); child != parent && child.toPath().startsWith(parent.toPath()) }
    }.getOrDefault(false)

    override fun findDocumentPath(parentDocumentId: String?, childDocumentId: String): DocumentsContract.Path {
        if (parentDocumentId != null && parentDocumentId != childDocumentId && !isChildDocument(parentDocumentId, childDocumentId)) throw FileNotFoundException()
        if (childDocumentId == rootDocument) return DocumentsContract.Path(rootId, listOf(rootDocument))
        resolve(childDocumentId)
        val source = childDocumentId.substringBefore(':')
        val parts = childDocumentId.substringAfter(':').split('/').filter(String::isNotEmpty)
        val path = mutableListOf(rootDocument, "$source:")
        parts.indices.forEach { path += "$source:" + parts.take(it + 1).joinToString("/") }
        return DocumentsContract.Path(rootId, path.dropWhile { parentDocumentId != null && it != parentDocumentId })
    }
    private fun resolve(id: String): File {
        val source = id.substringBefore(':'); if (':' !in id) throw FileNotFoundException()
        val root = downloadRoot(appContext, source); val relative = id.substringAfter(':')
        if (relative.startsWith('/') || relative.split('/').any { it == ".." || it == "." } || '\u0000' in relative) throw FileNotFoundException()
        val target = File(root, relative).canonicalFile
        if (!target.toPath().startsWith(root.toPath()) || !target.exists()) throw FileNotFoundException()
        return target
    }
    private fun MatrixCursor.document(id: String) {
        if (id == rootDocument) {
            row(mapOf(DocumentsContract.Document.COLUMN_DOCUMENT_ID to id, DocumentsContract.Document.COLUMN_DISPLAY_NAME to "山海下载",
                DocumentsContract.Document.COLUMN_MIME_TYPE to DocumentsContract.Document.MIME_TYPE_DIR, DocumentsContract.Document.COLUMN_FLAGS to 0))
            return
        }
        val file = resolve(id)
        row(mapOf(DocumentsContract.Document.COLUMN_DOCUMENT_ID to id,
            DocumentsContract.Document.COLUMN_DISPLAY_NAME to if (id.endsWith(':')) id.dropLast(1) else file.name,
            DocumentsContract.Document.COLUMN_MIME_TYPE to if (file.isDirectory) DocumentsContract.Document.MIME_TYPE_DIR else (MimeTypeMap.getSingleton().getMimeTypeFromExtension(file.extension.lowercase()) ?: "application/octet-stream"),
            DocumentsContract.Document.COLUMN_FLAGS to 0, DocumentsContract.Document.COLUMN_SIZE to if (file.isFile) file.length() else null,
            DocumentsContract.Document.COLUMN_LAST_MODIFIED to file.lastModified()))
    }
    private fun MatrixCursor.row(values: Map<String, Any?>) { addRow(columnNames.map { values[it] }.toTypedArray()) }

    companion object {
        private const val rootId = "downloads"
        private const val rootDocument = "root"
        private val rootColumns = arrayOf(DocumentsContract.Root.COLUMN_ROOT_ID, DocumentsContract.Root.COLUMN_DOCUMENT_ID, DocumentsContract.Root.COLUMN_TITLE,
            DocumentsContract.Root.COLUMN_ICON, DocumentsContract.Root.COLUMN_FLAGS, DocumentsContract.Root.COLUMN_AVAILABLE_BYTES)
        private val documentColumns = arrayOf(DocumentsContract.Document.COLUMN_DOCUMENT_ID, DocumentsContract.Document.COLUMN_DISPLAY_NAME,
            DocumentsContract.Document.COLUMN_MIME_TYPE, DocumentsContract.Document.COLUMN_FLAGS, DocumentsContract.Document.COLUMN_SIZE, DocumentsContract.Document.COLUMN_LAST_MODIFIED)
        private fun downloadRoot(context: Context, source: String): File {
            if (!source.matches(Regex("[A-Za-z0-9._-]+")) || source == "." || source == "..") throw FileNotFoundException()
            val data = File(context.filesDir, "plugins/data").canonicalFile
            val plugin = File(data, source).canonicalFile
            val root = File(plugin, "torrent/downloads").canonicalFile
            if (plugin == data || !plugin.toPath().startsWith(data.toPath()) || !root.toPath().startsWith(plugin.toPath())) throw FileNotFoundException()
            return root
        }
        fun folderUri(context: Context, source: String, path: String): Uri {
            val root = downloadRoot(context, source); val folder = File(path).canonicalFile
            if (!folder.isDirectory || !folder.toPath().startsWith(root.toPath())) throw FileNotFoundException("下载目录暂不可用，请刷新后重试")
            val relative = root.toPath().relativize(folder.toPath()).joinToString("/")
            return DocumentsContract.buildDocumentUri(context.packageName + ".downloads", "$source:$relative")
        }
        fun openFolder(context: Context, source: String, path: String) {
            val uri = folderUri(context, source, path)
            val view = Intent(Intent.ACTION_VIEW).setDataAndType(uri, DocumentsContract.Document.MIME_TYPE_DIR).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            try { context.startActivity(view) }
            catch (_: android.content.ActivityNotFoundException) { context.startActivity(browseIntent(context, source, path)) }
        }
        fun browseIntent(context: Context, source: String, path: String): Intent = Intent(Intent.ACTION_OPEN_DOCUMENT_TREE)
            .putExtra(DocumentsContract.EXTRA_INITIAL_URI, folderUri(context, source, path))
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
    }
}
