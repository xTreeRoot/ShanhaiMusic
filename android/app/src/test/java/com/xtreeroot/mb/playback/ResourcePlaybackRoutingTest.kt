package com.xtreeroot.mb.playback

import com.xtreeroot.mb.music.Track
import com.xtreeroot.mb.preferences.PlaybackMode
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ResourcePlaybackRoutingTest {
    @Test fun mixedFilesRouteOnPlaybackAndPausedRestorationDoesNotReopenVideo() {
        val route = ResourcePlaybackRouting()
        val video = Track("fixture", "video", "Video", "", resourceParentId = "mixed", resourceType = "video")
        val audio = video.copy(sourceTrackId = "audio", resourceType = "music")
        assertNull(route.update(video, false))
        assertEquals(PlaybackMode.Video, route.update(video, true))
        assertNull(route.update(video, true)) // Browsing away must stay closed during clock updates.
        assertEquals(PlaybackMode.Music, route.update(audio, true))
        assertNull(route.update(video, false))
        assertEquals(PlaybackMode.Video, route.update(video, true))
        assertNull(route.update(null, false))
        assertEquals(PlaybackMode.Video, route.update(video, true))
    }
}
