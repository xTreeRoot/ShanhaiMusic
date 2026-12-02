package com.xtreeroot.mb.torrent

import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Intent
import android.os.IBinder
import androidx.core.app.NotificationCompat
import com.xtreeroot.mb.MainActivity
import kotlinx.coroutines.*

/** 前台传输通知与下载生命周期；遵守 Android 的前台服务超时。 */
internal class TorrentDownloadService : Service() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    override fun onBind(intent: Intent?): IBinder? = null
    override fun onCreate() {
        super.onCreate()
        getSystemService(NotificationManager::class.java).createNotificationChannel(NotificationChannel("bt-downloads", "BT 下载", NotificationManager.IMPORTANCE_LOW))
        val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        startForeground(4112, NotificationCompat.Builder(this, "bt-downloads").setSmallIcon(android.R.drawable.stat_sys_download)
            .setContentTitle("山海 BT 下载").setContentText("正在下载文件，可返回山海查看进度").setContentIntent(open).setOngoing(true).build())
        scope.launch {
            delay(3000)
            while (TorrentEngines.active()) delay(3000)
            stopSelf()
        }
    }
    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int = START_NOT_STICKY
    override fun onTimeout(startId: Int, fgsType: Int) { TorrentEngines.pauseAll(); stopSelf() }
    override fun onDestroy() { scope.cancel(); super.onDestroy() }
}
