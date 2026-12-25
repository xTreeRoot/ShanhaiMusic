package com.xtreeroot.mb.ui

import androidx.compose.foundation.Image
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.ui.layout.ContentScale
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.remember
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import com.xtreeroot.mb.music.Track
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.material3.Icon
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.xtreeroot.mb.R

@Composable
internal fun Modifier.oceanPanel(radius: Dp = 20.dp): Modifier {
    val shape = RoundedCornerShape(radius)
    val surface = MaterialTheme.colorScheme.surface
    val rim = Color.White.copy(alpha = if (surface.luminance() < 0.5f) 0.13f else 0.8f)
    return clip(shape).background(skinSurface()).border(1.dp, rim, shape)
}

@Composable
internal fun OceanOrb(size: Dp) {
    Image(painterResource(R.drawable.ocean_orb), contentDescription = null, Modifier.size(size))
}

@Composable
internal fun NoSources(openPlugins: () -> Unit) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(vertical = 32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(24.dp, Alignment.CenterVertically)) {
        OceanOrb(178.dp)
        Text(mb("没有可用音源", "No available sources"), style = MaterialTheme.typography.titleLarge)
        Button(onClick = openPlugins, modifier = Modifier.heightIn(min = 48.dp)) {
            Text(mb("管理插件", "Manage plugins"))
        }
    }
}

private val covers = intArrayOf(R.drawable.tide_moon, R.drawable.tide_forest, R.drawable.tide_valley,
    R.drawable.tide_eclipse, R.drawable.tide_rose, R.drawable.tide_dusk, R.drawable.tide_sunset)

@Composable
internal fun OceanCover(modifier: Modifier, key: String) {
    val index = remember(key) { key.toByteArray().fold(0) { n, byte -> (n * 31 + (byte.toInt() and 255)) % covers.size } }
    Image(painterResource(covers[index]), null, modifier, contentScale = ContentScale.Crop)
}

@Composable
internal fun DiscoveryFeature(section: String, track: Track, count: Int, play: () -> Unit) {
    Box(Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 6.dp)
        .clip(RoundedCornerShape(24.dp)).trackRowInput(track, true, null, false, play = play)) {
        Image(painterResource(R.drawable.tide_surf), null, Modifier.matchParentSize(), contentScale = ContentScale.Crop)
        Box(Modifier.matchParentSize().background(Brush.verticalGradient(listOf(Color(0x0A000000), Color(0x92021321)))))
        Column(Modifier.fillMaxWidth().heightIn(min = 184.dp).padding(18.dp), verticalArrangement = Arrangement.SpaceBetween) {
            Text(section.ifBlank { mb("发现", "Discover") }, Modifier.clip(CircleShape).background(Color(0x44000711))
                .border(1.dp, Color.White.copy(alpha = .28f), CircleShape).padding(horizontal = 10.dp, vertical = 5.dp),
                color = Color.White, style = MaterialTheme.typography.labelMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Row(Modifier.fillMaxWidth().padding(top = 28.dp), verticalAlignment = Alignment.Bottom) {
                Column(Modifier.weight(1f).padding(end = 12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text(track.title, style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold,
                        maxLines = 2, overflow = TextOverflow.Ellipsis, color = Color.White)
                    Text(listOf(track.artist, localSongCount(count)).filter { it.isNotBlank() }.joinToString("  ·  "),
                        style = MaterialTheme.typography.bodyMedium, maxLines = 1, overflow = TextOverflow.Ellipsis, color = Color.White)
                }
                Box(Modifier.size(46.dp).background(Color.White, CircleShape), contentAlignment = Alignment.Center) {
                    Icon(Icons.Default.PlayArrow, mb("播放精选", "Play featured"), Modifier.size(27.dp), tint = Color(0xFF092339))
                }
            }
        }
    }
}

@Composable
internal fun CollectionLandscape(title: String, subtitle: String, address: String?, headers: Map<String, String>,
                                 count: String? = null, duration: String? = null) {
    Box(Modifier.fillMaxWidth().clip(RoundedCornerShape(22.dp)), contentAlignment = Alignment.BottomStart) {
        if (address.isNullOrBlank()) {
            Image(painterResource(R.drawable.tide_valley), null, Modifier.matchParentSize(), contentScale = ContentScale.Crop)
        } else Artwork(address, headers, Modifier.matchParentSize())
        Box(Modifier.matchParentSize().background(Brush.verticalGradient(.18f to Color.Transparent, 1f to Color(0xF306101F))))
        Column(Modifier.fillMaxWidth().heightIn(min = 210.dp).padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp, Alignment.Bottom)) {
            if (title.isNotBlank()) Text(title, color = Color.White, style = MaterialTheme.typography.headlineMedium,
                fontWeight = FontWeight.Bold, maxLines = 3, overflow = TextOverflow.Ellipsis)
            if (subtitle.isNotBlank() && subtitle != title) Text(subtitle, color = Color.White.copy(alpha = .88f),
                style = MaterialTheme.typography.bodyMedium, maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (count != null) Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(count, color = Color.White, style = MaterialTheme.typography.bodyMedium)
                if (duration != null) Text(duration, color = Color.White.copy(alpha = .86f),
                    style = MaterialTheme.typography.bodyMedium)
            }
        }
    }
}

@Composable
internal fun CollectionSummary(tracks: List<Track>, title: String = "", subtitle: String = "",
                               artwork: String? = tracks.firstOrNull()?.artworkUrl,
                               headers: Map<String, String> = tracks.firstOrNull()?.artworkHeaders.orEmpty(),
                               more: Boolean = false) {
    val duration = remember(tracks, more) {
        if (more || tracks.isEmpty()) return@remember null
        var total = 0L
        for (track in tracks) {
            if (track.durationMs <= 0 || Long.MAX_VALUE - total < track.durationMs) return@remember null
            total += track.durationMs
        }
        timeLabel(total)
    }
    val count = if (more) mb("已加载 " + tracks.size + " 首", tracks.size.toString() + " songs loaded")
        else localSongCount(tracks.size)
    Box(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp)) {
        CollectionLandscape(title, subtitle, artwork, headers, count, duration)
    }
}
