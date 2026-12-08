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
    var pages: PlaybackPageLoader? = nil
    var collectionID: String? = nil
    let play: () -> Void
    @Environment(\.stationPlayback) private var playback
    @Environment(\.cacheDownloads) private var downloads
    @State private var selecting = false
    @State private var selected = Set<String>()
    @State private var batchTracks: [Track] = []
    @State private var readingSelection = false
    @State private var selectionIssue: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 10) {
                Button(action: play) { Label("播放全部", systemImage: "play.fill") }.buttonStyle(.borderedProminent)
                Button { downloads?.download(tracks, pages: pages, collectionID: collectionID) } label: { Label("下载", systemImage: "arrow.down.to.line") }
                    .buttonStyle(.bordered).disabled(downloads == nil)
                Menu {
                    Button("批量操作", systemImage: "checklist") { selected = []; batchTracks = tracks; selecting = true }
                    Button("添加全部到播放列表", systemImage: "text.badge.plus") { for track in tracks { playback?.enqueue(track, next: false) } }
                } label: { Image(systemName: "ellipsis").frame(width: 28, height: 28) }
                    .buttonStyle(.bordered).accessibilityLabel("更多列表操作")
            }.labelStyle(.titleAndIcon).disabled(tracks.isEmpty)
            if let downloads, downloads.active {
                HStack {
                    Text(downloads.readingPages ? "正在读取完整歌单…" : "下载中 \(downloads.completed) / \(downloads.total)").font(.caption).foregroundStyle(.secondary)
                    Button { downloads.cancel() } label: { Text("取消下载").font(.caption).frame(minHeight: 44) }.buttonStyle(.borderless)
                }
            } else if let message = downloads?.message { Text(message).font(.caption).foregroundStyle(.secondary) }
        }
        .sheet(isPresented: $selecting) {
            NavigationStack {
                List {
                    if readingSelection { ProgressView("正在读取完整歌单…") }
                    if let selectionIssue { Text(selectionIssue).foregroundStyle(.red); Button("重试") { Task { await loadSelection() } } }
                    Button(selected.count == batchTracks.count ? "取消全选" : "全选") {
                        selected = selected.count == batchTracks.count ? [] : Set(batchTracks.map(\.id))
                    }.disabled(readingSelection)
                    ForEach(batchTracks) { track in
                        Button {
                            if !selected.insert(track.id).inserted { selected.remove(track.id) }
                        } label: {
                            HStack { Image(systemName: selected.contains(track.id) ? "checkmark.circle.fill" : "circle"); TrackRow(track: track) }
                        }.buttonStyle(.plain)
                    }
                }
                .navigationTitle("批量操作")
                .task { await loadSelection() }
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) { Button("完成") { selecting = false } }
                }
                .safeAreaInset(edge: .bottom) {
                    HStack {
                        Button("下载 \(selected.count) 首") { downloads?.download(chosen); selecting = false }
                            .buttonStyle(.borderedProminent).disabled(selected.isEmpty || downloads == nil || readingSelection)
                        Spacer()
                        Button("添加到播放列表") { for track in chosen { playback?.enqueue(track, next: false) }; selecting = false }
                            .buttonStyle(.bordered).disabled(selected.isEmpty)
                    }.padding().background(.bar)
                }
            }
        }
    }
    private func loadSelection() async {
        readingSelection = true; selectionIssue = nil
        defer { readingSelection = false }
        do { batchTracks = try await PlaybackPageLoader.collect(tracks, pages: pages) }
        catch { if !Task.isCancelled { selectionIssue = error.localizedDescription } }
    }
    private var chosen: [Track] { batchTracks.filter { selected.contains($0.id) } }
}
