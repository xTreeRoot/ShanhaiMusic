package com.xtreeroot.mb.playback

import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class PlaybackSleepTimerTest {
    @Test fun replacingAndCancellingCannotPauseLaterPlayback() = runTest {
        val timer = PlaybackSleepTimer(this) { testScheduler.currentTime }
        var pauses = 0
        val first = timer.bind(backgroundScope) { pauses++ }
        runCurrent()
        timer.set(1)
        timer.set(2)
        advanceTimeBy(61_000)
        assertEquals(0, pauses)
        assertEquals(120_000L, timer.deadline.value)
        timer.set(null)
        advanceTimeBy(60_000)
        assertEquals(0, pauses)
        timer.set(1)
        timer.bind(backgroundScope) { pauses += 10 }
        runCurrent()
        first.cancel()
        advanceTimeBy(60_001)
        assertEquals(10, pauses)
        assertNull(timer.deadline.value)
    }
}
