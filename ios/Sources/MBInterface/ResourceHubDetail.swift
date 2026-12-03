import MBFoundation
import SwiftUI

struct ResourceHubDetail: View {
    let source: PluginSource
    let track: Track
    let folders: [ResourceFolder]
    let saved: Bool
    let play: (String, Int, Int64) -> Void
    let saveFolder: (Track) -> Void
    let changed: () -> Void
    let resolved: (ResourceDownload) -> Void
    @State private var state: ResourceDownload?
    @State private var error: String?
    @State private var busy = false
    @State private var favorite: Bool?
    private var resolvedTrack: Track { state?.resolvedTrack(track) ?? track }
    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                Text(resolvedTrack.title).font(.title3.bold())
                HStack {
                    Button((favorite ?? saved) ? "已收藏" : "收藏", systemImage: (favorite ?? saved) ? "bookmark.fill" : "bookmark") {
                        Task {
                            do { let on = !(favorite ?? saved); try await source.resourceFavorite(id: track.sourceTrackID, on: on); favorite = on; changed() }
                            catch { self.error = error.localizedDescription }
                        }
                    }.disabled(busy)
                    Menu("整理到目录", systemImage: "folder.badge.plus") {
                        ForEach(folders) { folder in Button(folder.name) { Task {
                            do { _ = try await source.resourceLibrary("addToFolder", values: ["id": .string(folder.id), "resourceId": .string(track.sourceTrackID)]); changed() }
                            catch { self.error = error.localizedDescription }
                        } } }
                        Button("保存为新目录") { saveFolder(resolvedTrack) }
                    }
                }.buttonStyle(.plain).font(.subheadline)
                HStack { Text("文件列表").font(.headline); Spacer(); Text("\(state?.files.count ?? 0) 个文件").font(.caption).foregroundStyle(.secondary) }
                if let state, state.files.isEmpty, state.transport != "stream" {
                    Text("正在连接资源节点，获取名称与文件列表。暂时没有节点响应时可稍后重新解析。").font(.subheadline).foregroundStyle(.secondary)
                    Button("重新解析") { Task { await update("inspect") } }.disabled(busy)
                }
                ForEach(state?.files ?? []) { file in
                    ResourceHubFileRow(file: file, busy: busy, play: { play(track.sourceTrackID, file.index, 0) }, download: { Task { await update("start") } })
                }
                if let state {
                    if state.transport != "stream" { ProgressView(value: min(1, max(0, state.progress ?? 0))).tint(.red) }
                    Text(resourceStateName(state.state)).font(.caption).foregroundStyle(.secondary)
                    if state.savePath != nil { ResourceStorageButton(source: source, state: state) }
                    if let issue = state.error, !issue.isEmpty { Text(issue).foregroundStyle(.red) }
                }
                if let error { Text(error).font(.footnote).foregroundStyle(.red) }
                if busy { ProgressView() }
                HStack {
                    if let url = track.resourceURL { ShareLink("分享资源链接", item: url) }
                    Spacer()
                    Button("刷新") { Task { await update("status") } }.disabled(busy)
                }.font(.caption)
            }.padding(20)
        }.navigationTitle("资源详情")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .safeAreaInset(edge: .bottom) {
                Group {
                    if track.resourceTransport == "stream" {
                        Button("在山海播放", systemImage: "play.fill") { play(track.sourceTrackID, 0, 0) }
                    } else if state?.state == "complete" {
                        Text("下载完成 · 选择上面的音视频文件播放").font(.subheadline)
                    } else {
                        Button(downloadLabel, systemImage: state?.state == "downloading" ? "pause.fill" : "arrow.down.to.line") { Task { await update(downloadAction) } }.disabled(busy)
                    }
                }.buttonStyle(.borderedProminent).tint(.red).frame(maxWidth: .infinity).padding().background(.bar)
            }
            .task(id: track.id) {
                await update("inspect")
                while !Task.isCancelled {
                    do { try await Task.sleep(for: .seconds(2)) } catch { break }
                    if state?.state == "metadata" || state?.state == "downloading" { await update("status") }
                }
            }
    }
    private var downloadAction: String { state?.state == "downloading" ? "pause" : state?.state == "paused" ? "resume" : "start" }
    private var downloadLabel: String { state?.state == "downloading" ? "暂停" : state?.state == "paused" ? "继续下载" : "下载全部" }
    @MainActor private func update(_ action: String) async {
        guard !busy else { return }; busy = true; defer { busy = false }
        do {
            let value = try await source.resourceAction(id: track.sourceTrackID, action: action)
            guard !Task.isCancelled else { return }
            state = value; resolved(value); error = nil
        }
        catch is CancellationError {} catch { self.error = error.localizedDescription }
    }
}

func resourceSymbol(_ type: String?) -> String {
    switch type { case "music": "music.note"; case "video": "film"; case "image": "photo"; case "subtitle": "captions.bubble"; default: "doc" }
}
func resourceStateName(_ state: String) -> String {
    switch state { case "metadata": "正在获取文件列表"; case "ready": "等待下载"; case "downloading": "正在下载"; case "paused": "已暂停"; case "complete": "下载完成"; case "error": "下载失败"; default: state }
}

struct ResourceHubFileRow: View {
    let file: ResourceDownload.File
    let busy: Bool
    let play: () -> Void
    let download: () -> Void
    var body: some View {
        let ready = !(file.path ?? "").isEmpty || !(file.url ?? "").isEmpty
        let playable = file.mediaType == "music" || file.mediaType == "video"
        HStack(spacing: 12) {
            Image(systemName: resourceSymbol(file.mediaType)).foregroundStyle(.secondary)
            VStack(alignment: .leading, spacing: 5) {
                Text(file.name).font(.subheadline).lineLimit(3)
                Text("\(resourceTypeName(file.mediaType)) · \(ByteCountFormatter.string(fromByteCount: file.size, countStyle: .file)) · \(ready ? "已下载" : "未下载")").font(.caption2).foregroundStyle(.secondary)
                if playable && !ready { Text("下载完成后可播放").font(.caption2).foregroundStyle(.secondary) }
            }.frame(maxWidth: .infinity, alignment: .leading)
            if playable {
                Button(ready ? "播放" : "下载完成后可播放", systemImage: "play.fill", action: play).labelStyle(.iconOnly).disabled(!ready || busy)
            }
            if !ready { Button(action: download) { Image(systemName: "arrow.down.to.line").frame(width: 32, height: 44) }.accessibilityLabel("下载").disabled(busy) }
        }.padding(.vertical, 8)
        Divider()
    }
}
