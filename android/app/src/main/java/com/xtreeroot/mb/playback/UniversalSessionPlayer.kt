package com.xtreeroot.mb.playback

import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioManager
import android.net.Uri
import android.os.Looper
import android.view.SurfaceView
import android.view.TextureView
import androidx.annotation.OptIn
import androidx.media3.common.*
import androidx.media3.common.util.UnstableApi
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture
import com.xtreeroot.mb.MBApplication
import com.xtreeroot.mb.music.PlaybackSource
import com.xtreeroot.mb.music.toMetadataJson
import com.xtreeroot.mb.music.toTrackMetadata
import org.json.JSONArray
import org.json.JSONObject
import com.xtreeroot.mb.plugin.PluginSource
import com.xtreeroot.mb.plugin.recordResourcePlayback
import com.xtreeroot.mb.torrent.TorrentPlaybackInput
import kotlinx.coroutines.*
import org.videolan.libvlc.LibVLC
import org.videolan.libvlc.Media
import org.videolan.libvlc.MediaPlayer
import org.videolan.libvlc.util.VLCVideoLayout

/** libVLC owns decoding; Media3 exposes the existing queue, notification and transport contract. */
@OptIn(UnstableApi::class)
internal class UniversalSessionPlayer(private val app: MBApplication, private val scope: CoroutineScope) : SimpleBasePlayer(Looper.getMainLooper()) {
    private val library = LibVLC(app, arrayListOf("--network-caching=1200", "--no-video-title-show"))
    val decoder = MediaPlayer(library)
    private var items = emptyList<MediaItem>()
    private var index = 0
    private var prepared = false
    private var wanted = false
    private var status = Player.STATE_IDLE
    private var failure: PlaybackException? = null
    private var pending = 0L
    private var generation = 0L
    private var load: Job? = null
    private var torrentInput: TorrentPlaybackInput? = null
    private var repeat = Player.REPEAT_MODE_OFF
    private var shuffled = false
    private var volumeValue = 1f
    private var speed = 1f
    private var disposed = false
    var hardware = true
    private val storage = app.getSharedPreferences("universal-session", android.content.Context.MODE_PRIVATE)
    private val subtitleFiles = mutableListOf<java.io.File>()
    fun ownSubtitle(file: java.io.File) { subtitleFiles.add(file) }
    private var currentLayout: VLCVideoLayout? = null
    private val audioManager = app.getSystemService(AudioManager::class.java)
    private var focusResume = false
    private val focus = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN)
        .setAudioAttributes(AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA).setContentType(AudioAttributes.CONTENT_TYPE_MOVIE).build())
        .setOnAudioFocusChangeListener { change ->
            when (change) {
                AudioManager.AUDIOFOCUS_LOSS -> { focusResume = false; pause() }
                AudioManager.AUDIOFOCUS_LOSS_TRANSIENT -> { focusResume = wanted; pause() }
                AudioManager.AUDIOFOCUS_LOSS_TRANSIENT_CAN_DUCK -> decoder.volume = (volumeValue * 25).toInt()
                AudioManager.AUDIOFOCUS_GAIN -> { decoder.volume = (volumeValue * 100).toInt(); if (focusResume) { focusResume = false; play() } }
            }
        }.build()
    init {
        try {
            storage.getString("queue", null)?.let { text ->
                val value = JSONObject(text); val list = value.getJSONArray("tracks")
                items = (0 until list.length()).map { list.getJSONObject(it).toTrackMetadata().mediaItem() }
                index = value.optInt("index").coerceIn(0, (items.size - 1).coerceAtLeast(0)); pending = value.optLong("position").coerceAtLeast(0)
            }
        } catch (_: Exception) { items = emptyList(); index = 0 }
        decoder.setEventListener { event ->
            if (disposed) return@setEventListener
            when (event.type) {
                MediaPlayer.Event.Playing -> { status = Player.STATE_READY; decoder.volume = if (wanted) (volumeValue * 100).toInt() else 0; if (pending > 0) { decoder.time = pending; pending = 0 }; decoder.rate = speed; if (!wanted) decoder.pause() }
                MediaPlayer.Event.Buffering -> status = if (event.buffering < 100f) Player.STATE_BUFFERING else Player.STATE_READY
                MediaPlayer.Event.EncounteredError -> { failure = PlaybackException("libVLC 无法播放此资源", null, PlaybackException.ERROR_CODE_DECODING_FAILED); status = Player.STATE_IDLE; wanted = false }
                MediaPlayer.Event.EndReached -> {
                    record()
                    if (repeat == Player.REPEAT_MODE_ONE) { decoder.time = 0; decoder.play() }
                    else if (index + 1 < items.size || repeat == Player.REPEAT_MODE_ALL) {
                        index = if (shuffled && items.size > 1) (items.indices.filter { it != index }).random() else (index + 1) % items.size
                        pending = 0; prepareMedia()
                    } else { status = Player.STATE_ENDED; wanted = false }
                }
            }
            publish()
        }
        scope.launch {
            var ticks = 0
            while (isActive && !disposed) { delay(500); if (prepared) { publish(); if (++ticks % 10 == 0) record() } }
        }
    }
    override fun getState(): State {
        // SimpleBasePlayer 在 handleRelease 后仍读取一次状态，不能再碰已释放的 VLC 对象。
        if (disposed) return State.Builder().build()
        val commands = Player.Commands.Builder().addAll(Player.COMMAND_PLAY_PAUSE, Player.COMMAND_PREPARE, Player.COMMAND_STOP, Player.COMMAND_RELEASE,
            Player.COMMAND_SEEK_IN_CURRENT_MEDIA_ITEM, Player.COMMAND_SEEK_TO_MEDIA_ITEM, Player.COMMAND_SEEK_TO_NEXT_MEDIA_ITEM,
            Player.COMMAND_SEEK_TO_PREVIOUS_MEDIA_ITEM, Player.COMMAND_SEEK_TO_NEXT, Player.COMMAND_SEEK_TO_PREVIOUS,
            Player.COMMAND_GET_CURRENT_MEDIA_ITEM, Player.COMMAND_GET_TIMELINE, Player.COMMAND_GET_METADATA,
            Player.COMMAND_SET_MEDIA_ITEM, Player.COMMAND_CHANGE_MEDIA_ITEMS, Player.COMMAND_GET_VOLUME, Player.COMMAND_SET_VOLUME,
            Player.COMMAND_SET_SPEED_AND_PITCH, Player.COMMAND_SET_REPEAT_MODE, Player.COMMAND_SET_SHUFFLE_MODE, Player.COMMAND_SET_VIDEO_SURFACE).build()
        val playlist = items.mapIndexed { at, item -> MediaItemData.Builder(item.mediaId).setMediaItem(item)
            .setIsSeekable(true).setDurationUs(if (at == index && decoder.length > 0) decoder.length * 1000 else C.TIME_UNSET).build() }
        return State.Builder().setAvailableCommands(commands).setPlaylist(playlist).setCurrentMediaItemIndex(if (items.isEmpty()) C.INDEX_UNSET else index)
            .setPlayWhenReady(wanted, Player.PLAY_WHEN_READY_CHANGE_REASON_USER_REQUEST).setPlaybackState(if (items.isEmpty()) Player.STATE_IDLE else status)
            .setIsLoading(items.isNotEmpty() && status == Player.STATE_BUFFERING).setPlayerError(failure).setRepeatMode(repeat).setShuffleModeEnabled(shuffled)
            .setContentPositionMs { if (prepared && pending == 0L) decoder.time.coerceAtLeast(0) else pending }
            .setVolume(volumeValue).setPlaybackParameters(PlaybackParameters(speed)).build()
    }
    private fun done(): ListenableFuture<*> = Futures.immediateVoidFuture()
    override fun handleSetPlayWhenReady(playWhenReady: Boolean): ListenableFuture<*> {
        wanted = playWhenReady
        if (playWhenReady && audioManager.requestAudioFocus(focus) != AudioManager.AUDIOFOCUS_REQUEST_GRANTED) wanted = false
        if (prepared) { if (wanted) decoder.play() else { record(); decoder.pause() } }
        return done()
    }
    override fun handlePrepare(): ListenableFuture<*> { prepareMedia(); return done() }
    override fun handleStop(): ListenableFuture<*> { record(); load?.cancel(); generation++; stopDecoder(); status = Player.STATE_IDLE; prepared = false; wanted = false; audioManager.abandonAudioFocusRequest(focus); return done() }
    override fun handleRelease(): ListenableFuture<*> { record(); subtitleFiles.forEach { it.delete() }; subtitleFiles.clear(); disposed = true; generation++; load?.cancel(); torrentInput?.cancelReads(); decoder.setEventListener(null); decoder.detachViews(); decoder.release(); closeTorrentInput(); library.release(); audioManager.abandonAudioFocusRequest(focus); UniversalPlaybackService.frames.value = null; return done() }
    override fun handleSetMediaItems(mediaItems: MutableList<MediaItem>, startIndex: Int, startPositionMs: Long): ListenableFuture<*> {
        record(); items = mediaItems.filter { it.track()?.resourceParentId != null }; index = startIndex.coerceIn(0, (items.size - 1).coerceAtLeast(0)); pending = startPositionMs.coerceAtLeast(0)
        stopDecoder(); prepared = false; status = Player.STATE_IDLE; return done()
    }
    override fun handleSeek(mediaItemIndex: Int, positionMs: Long, seekCommand: Int): ListenableFuture<*> {
        if (mediaItemIndex !in items.indices) return done()
        if (mediaItemIndex != index || status == Player.STATE_ENDED) { record(); index = mediaItemIndex; pending = positionMs.coerceAtLeast(0); prepareMedia() }
        else { pending = positionMs.coerceAtLeast(0); if (prepared) { decoder.time = pending; pending = 0 } }
        return done()
    }
    override fun handleSetRepeatMode(repeatMode: Int): ListenableFuture<*> { repeat = repeatMode; return done() }
    override fun handleSetShuffleModeEnabled(shuffleModeEnabled: Boolean): ListenableFuture<*> { shuffled = shuffleModeEnabled; return done() }
    override fun handleSetVolume(volume: Float): ListenableFuture<*> { volumeValue = volume; decoder.volume = (volume * 100).toInt(); return done() }
    override fun handleSetPlaybackParameters(playbackParameters: PlaybackParameters): ListenableFuture<*> { speed = playbackParameters.speed; decoder.rate = speed; return done() }
    override fun handleSetVideoOutput(videoOutput: Any): ListenableFuture<*> {
        decoder.vlcVout.detachViews()
        when (videoOutput) { is SurfaceView -> decoder.vlcVout.setVideoView(videoOutput); is TextureView -> decoder.vlcVout.setVideoView(videoOutput); else -> return done() }
        decoder.vlcVout.attachViews(); return done()
    }
    override fun handleClearVideoOutput(videoOutput: Any?): ListenableFuture<*> { decoder.vlcVout.detachViews(); return done() }
    override fun handleAddMediaItems(index: Int, mediaItems: MutableList<MediaItem>): ListenableFuture<*> { val value = items.toMutableList(); value.addAll(index, mediaItems.filter { it.track()?.resourceParentId != null }); items = value; return done() }
    override fun handleMoveMediaItems(fromIndex: Int, toIndex: Int, newIndex: Int): ListenableFuture<*> {
        val current = items.getOrNull(index)?.mediaId; val value = items.toMutableList(); val moved = value.subList(fromIndex, toIndex).toList(); value.subList(fromIndex, toIndex).clear(); value.addAll(newIndex, moved); items = value; index = items.indexOfFirst { it.mediaId == current }.coerceAtLeast(0); return done()
    }
    override fun handleRemoveMediaItems(fromIndex: Int, toIndex: Int): ListenableFuture<*> {
        val current = items.getOrNull(index)?.mediaId; val value = items.toMutableList(); value.subList(fromIndex, toIndex).clear(); items = value
        val remaining = items.indexOfFirst { it.mediaId == current }
        if (remaining >= 0) index = remaining else { index = index.coerceAtMost((items.size - 1).coerceAtLeast(0)); pending = 0; if (items.isNotEmpty()) prepareMedia() else { stopDecoder(); prepared = false; wanted = false; status = Player.STATE_IDLE } }
        return done()
    }
    private fun prepareMedia() {
        val track = items.getOrNull(index)?.track() ?: return
        load?.cancel(); val revision = ++generation; failure = null; status = Player.STATE_BUFFERING; prepared = false
        load = scope.launch {
            var opening: TorrentPlaybackInput? = null
            try {
                val resource = withContext(Dispatchers.IO) {
                    val source = app.playbackSource(track.sourceId) as? PlaybackSource ?: error("音源不存在")
                    val resolved = source.audio(track.sourceTrackId)
                    if (TorrentPlaybackInput.isAddress(resolved.url)) {
                        val plugin = source as? PluginSource ?: error("无效的 BT 播放来源")
                        opening = plugin.openTorrentPlayback(app, resolved.url)
                    }
                    resolved
                }
                ensureActive(); if (revision != generation) return@launch
                if (torrentInput != null) stopDecoder()
                val media = opening?.let { Media(library, it.fileDescriptor) } ?: Media(library, Uri.parse(resource.url))
                try {
                    media.setHWDecoderEnabled(hardware, true)
                    if (opening != null) media.addOption(":file-caching=1200")
                    if (pending > 0) media.addOption(":start-time=${pending / 1000.0}")
                    for ((name, value) in resource.headers) when (name.lowercase()) {
                        "user-agent" -> media.addOption(":http-user-agent=$value")
                        "referer" -> media.addOption(":http-referrer=$value")
                        "cookie" -> media.addOption(":http-cookie=$value")
                        else -> error("libVLC 不支持此请求头：$name")
                    }
                    decoder.media = media
                    torrentInput = opening
                    opening = null
                } finally { media.release() }
                prepared = true; decoder.volume = 0; decoder.play(); publish()
            } catch (cancelled: CancellationException) { throw cancelled }
            catch (error: Exception) { if (revision == generation) { failure = PlaybackException(error.message ?: "资源播放失败", error, PlaybackException.ERROR_CODE_IO_UNSPECIFIED); status = Player.STATE_IDLE; wanted = false; publish() } }
            finally { opening?.let { runCatching(it::close) } }
        }
    }
    private fun closeTorrentInput() { torrentInput?.let { runCatching(it::close) }; torrentInput = null }
    private fun stopDecoder() {
        torrentInput?.cancelReads()
        try { decoder.stop() } finally { closeTorrentInput() }
    }
    private fun publish() {
        if (disposed) return
        invalidateState()
        val track = items.getOrNull(index)?.track()
        UniversalPlaybackService.frames.value = track?.takeIf { it.resourceType == "video" }?.let {
            VideoFrameState(it.id, player = this, loading = status == Player.STATE_BUFFERING, error = failure?.message, universal = this)
        }
    }
    private fun record() {
        val savedPosition = if (pending > 0) pending else decoder.time.coerceAtLeast(0)
        val savedTracks = items.mapNotNull { it.track() }
        storage.edit().putString("queue", JSONObject().put("tracks", JSONArray(savedTracks.map { it.toMetadataJson() }))
            .put("index", index).put("position", savedPosition).toString()).apply()
        val track = items.getOrNull(index)?.track() ?: return
        val source = app.playbackSource(track.sourceId) as? PluginSource ?: return
        val position = if (pending > 0) pending else decoder.time.coerceAtLeast(0); val duration = decoder.length.coerceAtLeast(0)
        scope.launch { try { source.recordResourcePlayback(track, position, duration) } catch (cancelled: CancellationException) { throw cancelled } catch (_: Exception) {} }
    }
    fun attach(layout: VLCVideoLayout) { if (disposed || currentLayout === layout) return; decoder.detachViews(); currentLayout = layout; decoder.attachViews(layout, null, true, true) }
    fun detach(layout: VLCVideoLayout) { if (!disposed && currentLayout === layout) { decoder.detachViews(); currentLayout = null } }
    fun audioTracks(): Array<MediaPlayer.TrackDescription> = decoder.audioTracks ?: emptyArray()
    fun subtitles(): Array<MediaPlayer.TrackDescription> = decoder.spuTracks ?: emptyArray()
    fun selectAudio(id: Int) { decoder.setAudioTrack(id) }
    fun selectSubtitle(id: Int) { decoder.setSpuTrack(id) }
    fun aspect(value: String?) { decoder.aspectRatio = value }
    fun reloadHardware(value: Boolean) { pending = decoder.time.coerceAtLeast(0); hardware = value; prepareMedia() }
}
