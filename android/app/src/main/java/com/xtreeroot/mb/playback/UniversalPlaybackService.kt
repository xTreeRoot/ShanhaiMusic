package com.xtreeroot.mb.playback

import androidx.media3.session.MediaLibraryService
import androidx.media3.session.MediaSession
import androidx.media3.common.MediaItem
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture
import androidx.media3.common.util.UnstableApi
import androidx.annotation.OptIn
import com.xtreeroot.mb.MBApplication
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow

/** 资源媒体使用与普通播放相同的 Media3 会话接口，解码由 libVLC 执行。 */
@OptIn(UnstableApi::class)
internal class UniversalPlaybackService : MediaLibraryService() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var session: MediaLibrarySession? = null
    private var engine: UniversalSessionPlayer? = null
    override fun onCreate() {
        super.onCreate()
        val player = UniversalSessionPlayer(application as MBApplication, scope)
        engine = player
        (application as MBApplication).sleepTimer.bind(scope) { if (player.playWhenReady) player.pause() }
        session = MediaLibrarySession.Builder(this, player, object : MediaLibrarySession.Callback {
            override fun onAddMediaItems(mediaSession: MediaSession, controller: MediaSession.ControllerInfo, mediaItems: List<MediaItem>): ListenableFuture<List<MediaItem>> {
                if (controller.uid != applicationInfo.uid) return Futures.immediateFailedFuture(SecurityException())
                val app = application as MBApplication
                val canonical = mediaItems.map { item ->
                    val track = item.track()?.takeIf { it.resourceParentId != null && app.acceptsTrack(it) }
                        ?: return Futures.immediateFailedFuture(IllegalArgumentException("无效资源文件"))
                    track.mediaItem()
                }
                return Futures.immediateFuture(canonical)
            }
        }).build()
    }
    override fun onGetSession(controllerInfo: MediaSession.ControllerInfo): MediaLibrarySession? = session
    override fun onDestroy() { session?.release(); engine?.release(); session = null; engine = null; scope.cancel(); super.onDestroy() }
    companion object { val frames = MutableStateFlow<VideoFrameState?>(null) }
}
