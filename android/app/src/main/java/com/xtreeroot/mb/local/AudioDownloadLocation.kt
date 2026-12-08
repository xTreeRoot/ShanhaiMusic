package com.xtreeroot.mb.local

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.DocumentsContract
import java.io.File
import java.io.IOException
import org.json.JSONObject

/** 系统文件夹中的音频由宿主保存；索引记录各自地址，切换目录不移动旧文件。 */
internal interface ExternalAudioFiles {
    fun save(file: File, name: String): String?
    fun length(uri: String): Long
    fun copyTo(uri: String, file: File)
    fun delete(uri: String)
}

internal class AudioDownloadLocation(private val context: Context, private val config: File) : ExternalAudioFiles {
    private val resolver = context.contentResolver
    private var choice = if (config.isFile) JSONObject(config.readText()) else JSONObject()
    @Synchronized fun name(): String = choice.optString("name").ifBlank { "应用音频目录" }
    @Synchronized fun select(uri: Uri?) {
        val next = JSONObject()
        if (uri != null) {
            val parent = DocumentsContract.buildDocumentUriUsingTree(uri, DocumentsContract.getTreeDocumentId(uri))
            val name = resolver.query(parent, arrayOf(DocumentsContract.Document.COLUMN_DISPLAY_NAME, DocumentsContract.Document.COLUMN_FLAGS), null, null, null)?.use {
                require(it.moveToFirst() && it.getInt(1) and DocumentsContract.Document.FLAG_DIR_SUPPORTS_CREATE != 0) { "请选择可写入的文件夹" }
                it.getString(0)
            } ?: throw IOException("无法读取所选文件夹")
            resolver.takePersistableUriPermission(uri, Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION)
            next.put("tree", uri.toString()).put("name", name)
        }
        writeAtomic(config, next.toString())
        choice = next
    }
    override fun save(file: File, name: String): String? {
        val tree = synchronized(this) { choice.optString("tree").takeIf(String::isNotBlank)?.let(Uri::parse) } ?: return null
        val parent = DocumentsContract.buildDocumentUriUsingTree(tree, DocumentsContract.getTreeDocumentId(tree))
        val mime = if (name.endsWith("m4a")) "audio/mp4" else "audio/${name.substringAfterLast('.')}"
        val target = DocumentsContract.createDocument(resolver, parent, mime, name) ?: throw IOException("无法创建音频文件")
        try {
            val output = resolver.openOutputStream(target, "wt") ?: throw IOException("无法写入音频文件")
            output.use { file.inputStream().use { input -> input.copyTo(it) } }
            if (length(target.toString()) != file.length()) throw IOException("保存的音频不完整")
            return target.toString()
        } catch (error: Exception) { runCatching { DocumentsContract.deleteDocument(resolver,target) }; throw error }
    }
    override fun length(uri: String): Long = resolver.query(Uri.parse(uri), arrayOf(DocumentsContract.Document.COLUMN_SIZE), null,null,null)?.use {
        if (it.moveToFirst() && !it.isNull(0)) it.getLong(0) else -1
    } ?: -1
    override fun copyTo(uri: String, file: File) {
        val input = resolver.openInputStream(Uri.parse(uri)) ?: throw IOException("保存位置不可用")
        input.use { file.outputStream().use { output -> it.copyTo(output) } }
    }
    override fun delete(uri: String) { if (!DocumentsContract.deleteDocument(resolver,Uri.parse(uri))) throw IOException("无法移除音频文件") }
}
