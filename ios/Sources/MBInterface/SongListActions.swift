import MBFoundation
import SwiftUI

private struct CacheDownloadsKey: EnvironmentKey { static let defaultValue: CacheDownloadModel? = nil }
extension EnvironmentValues {
    var cacheDownloads: CacheDownloadModel? {
        get { self[CacheDownloadsKey.self] }
        set { self[CacheDownloadsKey.self] = newValue }
    }
}

/// 歌曲列表共用三按钮工具栏，下载写入缓存，不切换播放队列。
struct SongListActions: View {
    let tracks: [Track]
    let play: () -> Void
    @Environment(\.stationPlayback) private var playback
    @Environment(\.cacheDownloads) private var downloads
    @State private var selecting = false
    @State private var selected = Set<String>()

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 10) {
                Button(action: play) { Label("播放全部", systemImage: "play.fill") }.buttonStyle(.borderedProminent)
                Button { downloads?.download(tracks) } label: { Label("下载", systemImage: "arrow.down.to.line") }
                    .buttonStyle(.bordered).disabled(downloads == nil || downloads?.active == true)
                Menu {
                    Button("批量操作", systemImage: "checklist") { selected = []; selecting = true }
                    Button("添加全部到播放列表", systemImage: "text.badge.plus") { for track in tracks { playback?.enqueue(track, next: false) } }
                } label: { Image(systemName: "ellipsis").frame(width: 28, height: 28) }
                    .buttonStyle(.bordered).accessibilityLabel("更多列表操作")
            }.labelStyle(.titleAndIcon).disabled(tracks.isEmpty)
            if let downloads, downloads.active {
                HStack {
                    Text("下载中 \(downloads.completed) / \(downloads.total)").font(.caption).foregroundStyle(.secondary)
                    Button("取消下载") { downloads.cancel() }.font(.caption)
                }
            } else if let message = downloads?.message { Text(message).font(.caption).foregroundStyle(.secondary) }
        }
        .sheet(isPresented: $selecting) {
            NavigationStack {
                List {
                    Button(selected.count == tracks.count ? "取消全选" : "全选") {
                        selected = selected.count == tracks.count ? [] : Set(tracks.map(\.id))
                    }
                    ForEach(tracks) { track in
                        Button {
                            if !selected.insert(track.id).inserted { selected.remove(track.id) }
                        } label: {
                            HStack { Image(systemName: selected.contains(track.id) ? "checkmark.circle.fill" : "circle"); TrackRow(track: track) }
                        }.buttonStyle(.plain)
                    }
                }
                .navigationTitle("批量操作")
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) { Button("完成") { selecting = false } }
                }
                .safeAreaInset(edge: .bottom) {
                    HStack {
                        Button("下载 \(selected.count) 首") { downloads?.download(chosen); selecting = false }
                            .buttonStyle(.borderedProminent).disabled(selected.isEmpty || downloads == nil || downloads?.active == true)
                        Spacer()
                        Button("添加到播放列表") { for track in chosen { playback?.enqueue(track, next: false) }; selecting = false }
                            .buttonStyle(.bordered).disabled(selected.isEmpty)
                    }.padding().background(.bar)
                }
            }
        }
    }
    private var chosen: [Track] { tracks.filter { selected.contains($0.id) } }
}
