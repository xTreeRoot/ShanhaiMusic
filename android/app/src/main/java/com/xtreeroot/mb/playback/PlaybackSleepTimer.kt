package com.xtreeroot.mb.playback

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/** 由进程持有计时任务。两个播放服务只在自身生命周期内接收暂停事件。所有调用都在主线程。 */
internal class PlaybackSleepTimer(private val scope: CoroutineScope, private val now: () -> Long = System::currentTimeMillis) {
    private val target = MutableStateFlow<Long?>(null)
    val deadline = target.asStateFlow()
    private val listeners = mutableSetOf<() -> Unit>()
    private var timer: Job? = null

    fun bind(service: CoroutineScope, pause: () -> Unit) = service.launch {
        listeners.add(pause)
        try {
            awaitCancellation()
        } finally {
            listeners.remove(pause)
            if (listeners.isEmpty()) set(null)
        }
    }

    fun set(minutes: Int?) {
        timer?.cancel()
        timer = null
        if (minutes == null || minutes <= 0) {
            target.value = null
            return
        }
        val duration = minutes * 60_000L
        target.value = now() + duration
        timer = scope.launch {
            delay(duration)
            target.value = null
            listeners.toList().forEach { it() }
        }
    }
}
