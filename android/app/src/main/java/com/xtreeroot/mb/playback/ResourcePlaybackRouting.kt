package com.xtreeroot.mb.playback

import com.xtreeroot.mb.music.Track
import com.xtreeroot.mb.preferences.PlaybackMode

/** Route each mixed-resource file once; a restored paused video waits for playback. */
internal class ResourcePlaybackRouting {
    private var presented: String? = null
    fun update(track: Track?, playing: Boolean): PlaybackMode? {
        if (track?.resourceParentId == null) { presented = null; return null }
        if (track.id == presented) return null
        if (track.resourceType == "video" && !playing) return null
        presented = track.id
        return if (track.resourceType == "video") PlaybackMode.Video else PlaybackMode.Music
    }
}
