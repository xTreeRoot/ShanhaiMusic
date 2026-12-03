import MBFoundation
import SwiftUI

/// 显式传入当前快照，避免列表行的操作和标签保留旧资源数据。
struct ResourceHubTrackRow: View, Identifiable {
    struct ID: Hashable {
        let trackID: String
        let title: String
        let detail: String
        let saved: Bool
        let busy: Bool
        let downloading: Bool
    }
    nonisolated var id: ID { ID(trackID: track.id, title: track.title, detail: detail, saved: saved, busy: busy, downloading: downloading) }

    let track: Track
    let detail: String
    let saved: Bool
    let busy: Bool
    let downloading: Bool
    let open: () -> Void
    let favorite: () -> Void
    let primary: () -> Void

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 12) {
                Button(action: open) {
                    HStack(spacing: 12) {
                        Image(systemName: resourceSymbol(track.resourceType)).font(.title3).foregroundStyle(.secondary).frame(width: 40, height: 44)
                        VStack(alignment: .leading, spacing: 5) {
                            Text(track.title).font(.subheadline.weight(.semibold)).lineLimit(2).frame(maxWidth: .infinity, alignment: .leading)
                            Text(detail).font(.caption2).foregroundStyle(.secondary).lineLimit(2)
                        }
                    }.contentShape(Rectangle())
                }.buttonStyle(.plain).accessibilityLabel(track.title)
                Button(action: favorite) { Image(systemName: saved ? "bookmark.fill" : "bookmark").frame(width: 32, height: 44) }
                    .accessibilityLabel(saved ? "取消收藏" : "收藏").disabled(busy)
                Button(action: primary) {
                    Image(systemName: track.resourceParentID != nil ? "doc" : track.resourceTransport == "stream" ? "play.fill" : "arrow.down.to.line")
                        .frame(width: 32, height: 44)
                }.accessibilityLabel(track.resourceParentID != nil ? "查看文件" : track.resourceTransport == "stream" ? "播放" : "下载")
                    .disabled(busy || downloading)
            }.padding(.vertical, 8)
            Divider()
        }
    }
}
