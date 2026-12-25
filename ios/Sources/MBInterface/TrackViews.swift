import MBFoundation
import SwiftUI

struct ArtworkView: View {
    let track: Track
    var size: CGFloat = 52

    var body: some View {
        RemoteArtwork(track: track)
        .frame(width: size, height: size)
        .clipShape(RoundedRectangle(cornerRadius: size > 100 ? 24 : 10))
        .accessibilityHidden(true)
    }
}

struct VideoArtwork: View {
    let track: Track

    var body: some View {
        RemoteArtwork(track: track).aspectRatio(16 / 9, contentMode: .fit)
            .overlay(alignment: .bottomTrailing) {
                if track.durationMilliseconds > 0 {
                    Text(TimeLabel.string(milliseconds: track.durationMilliseconds)).font(.caption2.monospacedDigit())
                        .foregroundStyle(.white).padding(4).background(.black.opacity(0.7), in: RoundedRectangle(cornerRadius: 4)).padding(5)
                }
            }
            .clipShape(RoundedRectangle(cornerRadius: 8))
            .accessibilityHidden(true)
    }
}

struct VideoTrackGrid: View {
    let tracks: [Track]
    let select: ([Track], Int) -> Void
    let menu: (Track) -> AnyView
    var includeArtistInLabel = true

    var body: some View {
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 142), spacing: 12, alignment: .top)], spacing: 16) {
            ForEach(Array(tracks.enumerated()), id: \.offset) { index, track in
                Button { select(tracks, index) } label: {
                    VStack(alignment: .leading, spacing: 5) {
                        VideoArtwork(track: track)
                        Text(track.title).font(.subheadline.weight(.medium)).lineLimit(2)
                        HStack(spacing: 6) {
                            Text(track.artist).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                            CachedAudioBadge(track: track).fixedSize()
                        }
                    }.frame(maxWidth: .infinity, alignment: .leading)
                }.id(track.id).buttonStyle(.plain).contextMenu {
                    let video: Track = {
                        var item = track
                        item.resourceType = "video"
                        return item
                    }()
                    menu(video)
                }.accessibilityLabel(includeArtistInLabel ? "播放 \(track.title)，\(track.artist)" : "播放 \(track.title)")
            }
        }
    }
}

struct VideoTrackRow: View {
    @Environment(\.skinAccent) private var skinAccent
    let track: Track
    var selected = false

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            VideoArtwork(track: track).frame(width: 122)
            VStack(alignment: .leading, spacing: 5) {
                Text(track.title).font(.subheadline.weight(.medium)).lineLimit(2)
                    .foregroundStyle(selected ? skinAccent : .primary)
                HStack(spacing: 6) {
                    Text(track.artist).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                    CachedAudioBadge(track: track).fixedSize()
                }
            }.frame(maxWidth: .infinity, alignment: .leading)
        }.contentShape(Rectangle())
    }
}

/// 封面和 API/音频共用代理策略，图片上下文由音源随曲目提供。
struct RemoteArtwork: View {
    let track: Track
    @State private var image: Image?
    private struct Request: Hashable {
        let sourceID: String
        let url: URL?
        let headers: [String: String]
    }
    var body: some View {
        ZStack {
            MBTheme.artworkGradient
        }
        .overlay {
            GeometryReader { geometry in
                if let image {
                    image.resizable().scaledToFill().frame(width: geometry.size.width, height: geometry.size.height).clipped()
                        .accessibilityIdentifier("artwork-loaded-" + track.id)
                }
                else {
                    Image(TideArtwork.name(for: track)).resizable().scaledToFill()
                        .frame(width: geometry.size.width, height: geometry.size.height).clipped()
                        .accessibilityHidden(true)
                }
            }
        }
        .task(id: Request(sourceID: track.sourceID, url: track.artworkURL, headers: track.artworkHeaders)) {
            image = nil
            guard let url = track.artworkURL else { return }
            if url.isFileURL {
                let result = await Task.detached(priority: .utility) { try? Data(contentsOf: url) }.value
                guard !Task.isCancelled else { return }
                image = result.flatMap(decodedImage); return
            }
            do {
                let value = try await ArtworkCache.shared.data(url: url, sourceID: track.sourceID, headers: track.artworkHeaders)
                guard !Task.isCancelled else { return }
                image = decodedImage(value)
            } catch { /* 无封面时保留渐变占位。 */ }
        }
    }

    // 每次资源加载只解码一次，播放时钟更新不反复解码同一张封面。
    private func decodedImage(_ data: Data) -> Image? {
        #if os(iOS)
        guard let image = UIImage(data: data) else { return nil }
        return Image(uiImage: image)
        #else
        guard let image = NSImage(data: data) else { return nil }
        return Image(nsImage: image)
        #endif
    }
}

struct TrackProblemAccessibility: ViewModifier {
    @Environment(\.stationPlayback) private var playback
    @Environment(\.cachedAudioIDs) private var cachedIDs
    let track: Track
    var enabled = true

    func body(content: Content) -> some View {
        let problem = enabled ? (playback?.trackProblem(for: track) ?? track.declaredProblem) : nil
        content.accessibilityValue([problem?.label, cachedIDs.contains(track.id) ? String(localized: "已缓存") : nil].compactMap { $0 }.joined(separator: "，"))
    }
}

struct TrackRow: View {
    @Environment(\.skinAccent) private var skinAccent
    @Environment(\.stationPlayback) private var playback
    let track: Track
    var selected = false
    var position: Int? = nil

    var body: some View {
        let problem = playback?.trackProblem(for: track) ?? track.declaredProblem
        let selected = selected || (position != nil && playback?.queue.current?.id == track.id)
        HStack(spacing: 10) {
            if let position {
                Group {
                    if selected {
                        Image(systemName: "waveform").foregroundStyle(skinAccent).accessibilityHidden(true)
                    } else {
                        Text(String(format: "%02d", position)).font(.caption.monospacedDigit()).foregroundStyle(.secondary)
                    }
                }.frame(minWidth: 22)
            }
            ArtworkView(track: track, size: 48)
            VStack(alignment: .leading, spacing: 5) {
                Text(track.title).font(.body.weight(.medium)).lineLimit(2)
                    .foregroundStyle(selected ? skinAccent : .primary)
                HStack(spacing: 6) {
                    Text(track.artist.isEmpty ? "未知作者" : track.artist).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                    CachedAudioBadge(track: track).fixedSize()
                }
                if let problem {
                    Text(problem.label).font(.caption.weight(.medium)).foregroundStyle(skinAccent)
                }
            }
            Spacer(minLength: 0)
            if track.durationMilliseconds > 0 {
                Text(TimeLabel.string(milliseconds: track.durationMilliseconds))
                    .font(.caption.monospacedDigit()).foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 5)
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}


/// 同一条目在列表、迷你播放器和大封面中使用相同的缺图插画。
private enum TideArtwork {
    static let covers = ["TideMoon", "TideForest", "TideValley", "TideEclipse", "TideRose", "TideDusk", "TideSunset"]
    static func name(for track: Track) -> String {
        if track.sourceID == "demo" || track.localMetadata?.folderID == "preview" {
            switch track.sourceTrackID {
            case "rain": return "TideForest"
            case "city": return "TideEclipse"
            case "night": return "TideMoon"
            default: break
            }
        }
        let index = track.id.utf8.reduce(0) { ($0 * 31 + Int($1)) % covers.count }
        return covers[index]
    }
}

struct CollectionLandscape<Info: View>: View {
    let title: String
    let artwork: Track?
    @ViewBuilder let info: () -> Info

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title).font(.title.bold()).lineLimit(3)
            info().font(.subheadline).foregroundStyle(.white.opacity(0.88))
        }.foregroundStyle(.white).padding(20)
            .frame(maxWidth: .infinity, minHeight: 210, alignment: .bottomLeading)
            .background {
                ZStack {
                    if let artwork, artwork.artworkURL != nil {
                        RemoteArtwork(track: artwork)
                    } else {
                        Color.clear.overlay { Image("TideValley").resizable().scaledToFill() }
                    }
                    LinearGradient(stops: [
                        .init(color: .clear, location: 0.18),
                        .init(color: Color(red: 0.02, green: 0.06, blue: 0.12).opacity(0.95), location: 1)
                    ], startPoint: .top, endPoint: .bottom)
                }.clipped().accessibilityHidden(true)
            }
            .clipShape(RoundedRectangle(cornerRadius: 22, style: .continuous))
    }
}

struct TrackCollectionSummary: View {
    let tracks: [Track]
    let title: String
    var artwork: Track? = nil
    var subtitle = ""
    var more = false
    private var duration: String? {
        guard !more, !tracks.isEmpty else { return nil }
        var sum: Int64 = 0
        for track in tracks {
            let ms = track.durationMilliseconds
            guard ms > 0, sum <= Int64.max - ms else { return nil }
            sum += ms
        }
        return TimeLabel.string(milliseconds: sum)
    }
    var body: some View {
        CollectionLandscape(title: title, artwork: artwork ?? tracks.first(where: { $0.artworkURL != nil })) {
            if !subtitle.isEmpty && subtitle != title { Text(subtitle).lineLimit(2) }
            HStack(spacing: 12) {
                Text(more ? "已加载 \(tracks.count) 首" : "\(tracks.count) 首")
                if let duration { Label(duration, systemImage: "clock").monospacedDigit() }
            }
        }
    }
}
