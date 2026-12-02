import MBFoundation
import SwiftUI

struct ResourceHubDetail: View {
    let source: PluginSource
    let track: Track
    let folders: [ResourceFolder]
    let play: (String, Int, Int64) -> Void
    let saveFolder: (Track) -> Void
    @State private var state: ResourceDownload?
    @State private var error: String?
    @State private var busy = false
    var body: some View {
        List {
            Section {
                Text(track.title).font(.headline)
                if let url = track.resourceURL { ShareLink("分享资源链接", item: url) }
                HStack {
                    if track.resourceTransport != "stream" {
                        Button(downloadLabel) { Task { await update(downloadAction) } }.disabled(busy || state?.state == "complete")
                    }
                    Button("刷新") { Task { await update("status") } }.disabled(busy)
                }
                if let state {
                    if state.transport != "stream" { ProgressView(value: min(1, max(0, state.progress ?? 0))) }
                    Text(state.state).font(.caption).foregroundStyle(.secondary)
                    if let issue = state.error, !issue.isEmpty { Text(issue).foregroundStyle(.red) }
                }
                if let error { Text(error).foregroundStyle(.red) }
                if busy { ProgressView() }
                Menu("添加到目录") {
                    ForEach(folders) { folder in Button(folder.name) { Task {
                        do { _ = try await source.resourceLibrary("addToFolder", values: ["id": .string(folder.id), "resourceId": .string(track.sourceTrackID)]) }
                        catch { self.error = error.localizedDescription }
                    } } }
                    Button("保存为新目录") { saveFolder(track) }
                }
            }
            Section("文件") {
                ForEach(state?.files ?? []) { file in
                    VStack(alignment: .leading, spacing: 6) {
                        Text(file.name).lineLimit(3)
                        Text("\(resourceTypeName(file.mediaType)) · \(ByteCountFormatter.string(fromByteCount: file.size, countStyle: .file))").font(.caption).foregroundStyle(.secondary)
                        if file.mediaType == "music" || file.mediaType == "video" {
                            let ready = file.path != nil || file.url != nil
                            Button(ready ? "在山海播放" : "下载完成后可播放", systemImage: "play.circle") { play(track.sourceTrackID, file.index, 0) }.disabled(!ready)
                        }
                    }.padding(.vertical, 4)
                }
            }
        }.navigationTitle("资源详情")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .task(id: track.id) {
                await update("inspect")
                while !Task.isCancelled {
                    do { try await Task.sleep(for: .seconds(2)) } catch { break }
                    if state?.state == "metadata" || state?.state == "downloading" { await update("status") }
                }
            }
    }
    private var downloadAction: String { state?.state == "downloading" ? "pause" : state?.state == "paused" ? "resume" : "start" }
    private var downloadLabel: String { state?.state == "downloading" ? "暂停" : state?.state == "paused" ? "继续下载" : state?.state == "complete" ? "已下载" : "下载到本机" }
    @MainActor private func update(_ action: String) async {
        guard !busy else { return }; busy = true; defer { busy = false }
        do { state = try await source.resourceAction(id: track.sourceTrackID, action: action); error = nil }
        catch is CancellationError {} catch { self.error = error.localizedDescription }
    }
}
