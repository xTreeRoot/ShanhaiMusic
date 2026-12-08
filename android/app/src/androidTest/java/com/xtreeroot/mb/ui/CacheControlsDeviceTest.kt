package com.xtreeroot.mb.ui

import android.content.Intent
import android.graphics.Bitmap
import android.view.accessibility.AccessibilityNodeInfo
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.*
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.test.platform.app.InstrumentationRegistry
import com.xtreeroot.mb.MBApplication
import com.xtreeroot.mb.MainActivity
import com.xtreeroot.mb.music.Track
import com.xtreeroot.mb.ui.components.MBTheme
import java.io.File
import kotlinx.coroutines.*
import org.junit.Assert.*
import org.junit.Test

class CacheControlsDeviceTest {
    private val instrumentation = InstrumentationRegistry.getInstrumentation()
    private val automation = instrumentation.uiAutomation.also { automation ->
        automation.serviceInfo = automation.serviceInfo.apply { flags = flags or android.accessibilityservice.AccessibilityServiceInfo.FLAG_RETRIEVE_INTERACTIVE_WINDOWS }
    }
    private val app = instrumentation.targetContext.applicationContext as MBApplication

    @Test fun batchSelectionAddsOnlySelectedSongsWithoutStartingPlayback() = runBlocking {
        val tracks = listOf(Track("fixture", "one", "Evening Session", "Fixture Artist"), Track("fixture", "two", "Long Song Name for Layout Review", "Another Artist"))
        val dark = mutableStateOf(false)
        var plays = 0
        var queued = emptyList<Track>()
        val screen = instrumentation.startActivitySync(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) as MainActivity
        try {
            withContext(Dispatchers.Main) {
                screen.setContent {
                    MBTheme(dark.value) {
                        CompositionLocalProvider(LocalEnqueueTracks provides { queued = it }, LocalCachedTrackIds provides setOf(tracks[0].id), LocalMBEnglish provides true) {
                            Surface(Modifier.fillMaxSize()) {
                                Column(Modifier.safeDrawingPadding()) {
                                    SongListActions(tracks, play = { plays++ })
                                    tracks.forEach { track -> Column(Modifier.padding(16.dp)) { Text(track.title); TrackSubtitle(track) } }
                                }
                            }
                        }
                    }
                }
            }
            delay(2500)
            capture("android-before-controls.png")
            node("Cached")
            capture("android-cache-list-light.png")
            tap("More List Actions"); tap("Batch Actions"); tap("Select All")
            capture("android-cache-batch.png")
            tap("Add to Queue")
            withTimeout(5000) { while (queued.size != 2) delay(30) }
            assertEquals(tracks, queued)
            assertEquals(0, plays)
            withContext(Dispatchers.Main) { dark.value = true }
            delay(300); node("Cached"); capture("android-cache-list-dark.png")
        } finally { instrumentation.runOnMainSync { screen.finish() } }
    }

    private fun find(label: String): AccessibilityNodeInfo? {
        fun visit(node: AccessibilityNodeInfo): AccessibilityNodeInfo? {
            if (node.isVisibleToUser && (node.text?.toString()?.contains(label) == true || node.contentDescription?.toString()?.contains(label) == true)) return node
            return (0 until node.childCount).firstNotNullOfOrNull { node.getChild(it)?.let(::visit) }
        }
        return automation.windows.mapNotNull { it.root }.firstNotNullOfOrNull(::visit)
            ?: automation.rootInActiveWindow?.let(::visit)
    }
    private suspend fun node(label: String): AccessibilityNodeInfo = withTimeoutOrNull(8000) {
        var found = find(label)
        while (found == null) { delay(100); found = find(label) }
        found
    } ?: error("Missing UI: $label; root=${automation.rootInActiveWindow?.packageName}")
    private suspend fun tap(label: String) {
        val found = node(label)
        val target = generateSequence(found) { it.parent }.first { it.isClickable && it.isEnabled }
        assertTrue(target.performAction(AccessibilityNodeInfo.ACTION_CLICK)); delay(200)
    }
    private fun capture(name: String) {
        automation.waitForIdle(250,5000)
        val frame = checkNotNull(automation.takeScreenshot())
        try { File(app.cacheDir,name).outputStream().use { frame.compress(Bitmap.CompressFormat.PNG,100,it) } }
        finally { frame.recycle() }
    }
}
