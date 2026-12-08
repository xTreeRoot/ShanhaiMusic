import MBFoundation
import SwiftUI

private struct CachedAudioIDsKey: EnvironmentKey {
    static let defaultValue: Set<String> = []
}

extension EnvironmentValues {
    var cachedAudioIDs: Set<String> {
        get { self[CachedAudioIDsKey.self] }
        set { self[CachedAudioIDsKey.self] = newValue }
    }
}

/// 由文件库发布的完整音频状态驱动，列表与详情共用同一标识。
struct CachedAudioBadge: View {
    @Environment(\.cachedAudioIDs) private var cachedIDs
    let track: Track

    var body: some View {
        if cachedIDs.contains(track.id) {
            Label("已缓存", systemImage: "checkmark.circle")
                .labelStyle(.titleAndIcon)
                .font(.caption2).foregroundStyle(.secondary)
                .accessibilityIdentifier("cached-audio-\(track.id)")
        }
    }
}
