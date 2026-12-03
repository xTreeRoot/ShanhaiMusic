package com.xtreeroot.mb.torrent

import android.content.Context
import android.os.Handler
import android.os.HandlerThread
import android.os.ParcelFileDescriptor
import android.os.ProxyFileDescriptorCallback
import android.os.SystemClock
import android.os.storage.StorageManager
import android.system.ErrnoException
import android.system.OsConstants
import java.io.Closeable
import java.io.FileDescriptor
import java.util.concurrent.atomic.AtomicBoolean

/** 把 BT 文件暴露为可 seek 的只读描述符，让 VLC 直接读取已校验的分片。 */
internal class TorrentPlaybackInput(
    context: Context,
    size: Long,
    read: (offset: Long, limit: Int) -> ByteArray,
) : Closeable {
    private val stopped = AtomicBoolean()
    private val closed = AtomicBoolean()
    private val thread = HandlerThread("BT playback reader").apply { start() }
    private val stream: ParcelFileDescriptor
    val fileDescriptor: FileDescriptor get() = stream.fileDescriptor

    init {
        try {
            val storage = context.getSystemService(StorageManager::class.java)
            stream = storage.openProxyFileDescriptor(ParcelFileDescriptor.MODE_READ_ONLY, object : ProxyFileDescriptorCallback() {
                override fun onGetSize(): Long = size

                override fun onRead(offset: Long, count: Int, data: ByteArray): Int {
                    if (offset >= size) return 0
                    val target = minOf(count.toLong(), size - offset).toInt()
                    // FUSE 会把非 EOF 的短读补零，必须等分片到齐或返回错误。
                    var filled = 0
                    var deadline = SystemClock.elapsedRealtime() + 25_000
                    while (filled < target) {
                        if (stopped.get()) throw ErrnoException("BT playback", OsConstants.EIO)
                        if (SystemClock.elapsedRealtime() >= deadline) throw ErrnoException("BT playback", OsConstants.ETIMEDOUT)
                        val bytes = try { read(offset + filled, target - filled) }
                        catch (error: Exception) { throw ErrnoException("BT playback", OsConstants.EIO, error) }
                        if (bytes.isEmpty()) {
                            Thread.sleep(120)
                        } else {
                            bytes.copyInto(data, filled)
                            filled += bytes.size
                            deadline = SystemClock.elapsedRealtime() + 25_000
                        }
                    }
                    return filled
                }

                override fun onRelease() { thread.quitSafely() }
            }, Handler(thread.looper))
        } catch (error: Exception) {
            thread.quitSafely()
            throw error
        }
    }

    fun cancelReads() { stopped.set(true) }

    override fun close() {
        if (!closed.compareAndSet(false, true)) return
        cancelReads()
        try { stream.close() } finally { thread.quitSafely() }
    }

    companion object {
        private const val scheme = "mbbt"
        private const val authority = "playback"
        fun isAddress(url: java.net.URI): Boolean = url.scheme.equals(scheme, ignoreCase = true)
        fun isAddress(address: String): Boolean = address.startsWith("$scheme:", ignoreCase = true)
        fun address(token: String) = "$scheme://$authority/$token"
    }
}
