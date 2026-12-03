import MBFoundation
import SwiftUI

struct ResourceHubDetail: View {
    let source: PluginSource
    let track: Track
    let folders: [ResourceFolder]
    let saved: Bool
    let supportsFileSelection: Bool
    let play: (String, Int, Int64) -> Void
    let saveFolder: (Track) -> Void
    let changed: () -> Void
    let resolved: (ResourceDownload) -> Void
    @State private var state: ResourceDownload?
    @State private var error: String?
    @State private var busy = false
    @State private var favorite: Bool?
    @State private var selectingFiles = false
    @State private var fileSelection: Set<Int> = []
    @State private var savingFiles = false
    @State private var namingFolder = false
    @State private var folderName = ""
    @State private var savedFilesMessage: String?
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
                transferControls
                HStack {
                    Text("文件列表").font(.headline)
                    Spacer()
                    Text(selectingFiles ? "已选 \(fileSelection.count) 项" : "\(state?.files.count ?? 0) 个文件")
                        .font(.caption).foregroundStyle(.secondary)
                    if supportsFileSelection, track.resourceParentID == nil, state?.files.isEmpty == false {
                        Button(selectingFiles ? "取消选择" : "选择文件") {
                            selectingFiles.toggle()
                            fileSelection.removeAll()
                            savedFilesMessage = nil
                        }.buttonStyle(.bordered).font(.caption).disabled(savingFiles)
                    }
                }
                if selectingFiles {
                    HStack {
                        Button("收藏所选") { saveFiles("favoriteFiles") }
                        Menu("整理所选到目录") {
                            ForEach(folders) { folder in Button(folder.name) { saveFiles("addToFolder", folder: folder.id) } }
                            Button("新建目录") { folderName = resolvedTrack.title; namingFolder = true }
                        }
                    }.buttonStyle(.bordered).disabled(fileSelection.isEmpty || savingFiles)
                }
                if let savedFilesMessage { Text(savedFilesMessage).font(.caption).foregroundStyle(.secondary) }
                if let state, state.files.isEmpty, state.transport != "stream" {
                    Text("正在连接资源节点，获取名称与文件列表。暂时没有节点响应时可稍后重新解析。").font(.subheadline).foregroundStyle(.secondary)
                    Button("重新解析") { Task { await update("inspect") } }.disabled(busy)
                }
                ForEach(state?.files ?? []) { file in
                    ResourceHubFileRow(file: file, busy: busy || savingFiles, play: { play(track.sourceTrackID, file.index, 0) },
                        download: { Task { await update("start") } }, selected: fileSelection.contains(file.index),
                        select: selectingFiles ? {
                            if !fileSelection.insert(file.index).inserted { fileSelection.remove(file.index) }
                        } : nil)
                }
                if let state, state.savePath != nil { ResourceStorageButton(source: source, state: state) }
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
            .alert("新建目录", isPresented: $namingFolder) {
                TextField("目录名称", text: $folderName)
                Button("取消", role: .cancel) {}
                Button("保存") { saveFiles("createFolder", name: folderName) }
                    .disabled(folderName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
            .task(id: track.id) {
                await update("inspect")
                while !Task.isCancelled {
                    do { try await Task.sleep(for: .seconds(2)) } catch { break }
                    if state?.isActive == true { await update("status") }
                }
            }
    }
    @ViewBuilder private var transferControls: some View {
        if track.resourceTransport == "stream" {
            Button("在山海播放", systemImage: "play.fill") { play(track.sourceTrackID, 0, 0) }
                .buttonStyle(.borderedProminent)
        } else if let state {
            VStack(alignment: .leading, spacing: 6) {
                HStack {
                    Text(resourceStateName(state.state)).font(.caption).foregroundStyle(.secondary)
                    Spacer()
                    if state.state != "complete" && state.state != "saving" {
                        Button(downloadLabel, systemImage: state.canPauseTransfer ? "pause.fill" : "arrow.down.to.line") {
                            Task { await update(downloadAction) }
                        }
                        .buttonStyle(.bordered).font(.subheadline).tint(.red).disabled(busy || savingFiles)
                        .accessibilityIdentifier("resource-inline-transfer")
                    }
                }
                if state.state == "checking" {
                    ProgressView(value: min(1, max(0, state.checkProgress ?? 0))).tint(.red)
                } else if !state.isPreparing && state.state != "complete" {
                    ProgressView(value: min(1, max(0, state.progress ?? 0))).tint(.red)
                }
                if let message = state.message, !message.isEmpty {
                    Text(message).font(.footnote).foregroundStyle(.secondary).accessibilityIdentifier("resource-transfer-message")
                }
                if let issue = state.error, !issue.isEmpty { Text(issue).foregroundStyle(.red) }
            }
        }
    }

    private func saveFiles(_ action: String, folder: String? = nil, name: String? = nil) {
        guard !fileSelection.isEmpty, !savingFiles else { return }
        let indices = fileSelection.sorted()
        var values: [String: PluginJSON] = ["resourceId": .string(track.sourceTrackID),
            "fileIndices": .array(indices.map { .number(Double($0)) })]
        if let folder { values["id"] = .string(folder) }
        if let name { values["name"] = .string(name) }
        savingFiles = true
        Task {
            defer { savingFiles = false }
            do {
                _ = try await source.resourceLibrary(action, values: values)
                savedFilesMessage = action == "favoriteFiles" ? "已收藏 \(indices.count) 个文件" : "已保存 \(indices.count) 个文件到目录"
                fileSelection.removeAll(); selectingFiles = false; error = nil; changed()
            } catch { self.error = error.localizedDescription }
        }
    }

    private var downloadAction: String { state?.canPauseTransfer == true ? "pause" : ["paused", "saveError"].contains(state?.state ?? "") ? "resume" : "start" }
    private var downloadLabel: String { state?.canPauseTransfer == true ? "暂停" : state?.state == "saveError" ? "重试保存" : state?.state == "paused" ? "继续下载" : track.resourceParentID == nil ? "下载全部" : "下载原资源" }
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
    switch state { case "metadata": "正在获取文件列表"; case "saving": "正在保存到所选目录"; case "saveError": "文件已下载，保存失败"; case "restoring": "正在恢复本地文件"; case "checking": "正在核对本地文件"; case "ready": "等待下载"; case "downloading": "正在下载"; case "paused": "已暂停"; case "complete": "下载完成"; case "error": "下载失败"; default: state }
}

struct ResourceHubFileRow: View {
    let file: ResourceDownload.File
    let busy: Bool
    let play: () -> Void
    let download: () -> Void
    var selected = false
    var select: (() -> Void)?
    var body: some View {
        let ready = !(file.path ?? "").isEmpty || !(file.url ?? "").isEmpty
        let streaming = file.streamable == true
        let playable = file.mediaType == "music" || file.mediaType == "video"
        HStack(spacing: 12) {
            Image(systemName: resourceSymbol(file.mediaType)).foregroundStyle(.secondary)
            VStack(alignment: .leading, spacing: 5) {
                Text(file.name).font(.subheadline).lineLimit(3)
                Text("\(resourceTypeName(file.mediaType)) · \(ByteCountFormatter.string(fromByteCount: file.size, countStyle: .file)) · \(ready ? "已下载" : streaming ? "可边下边播" : "未下载")").font(.caption2).foregroundStyle(.secondary)
                if playable && !ready && !streaming { Text("下载完成后可播放").font(.caption2).foregroundStyle(.secondary) }
            }.frame(maxWidth: .infinity, alignment: .leading)
            if let select {
                Button(action: select) {
                    Image(systemName: selected ? "checkmark.square.fill" : "square").frame(width: 40, height: 44)
                }.buttonStyle(.plain).foregroundStyle(selected ? Color.red : .secondary)
                    .accessibilityLabel(selected ? "取消选择 \(file.name)" : "选择 \(file.name)")
                    .accessibilityAddTraits(selected ? .isSelected : []).disabled(busy)
            } else if playable {
                Button(ready ? "播放" : streaming ? "边下边播" : "下载完成后可播放", systemImage: "play.fill", action: play)
                    .labelStyle(.iconOnly).disabled((!ready && !streaming) || busy)
            }
            if select == nil && !ready { Button(action: download) { Image(systemName: "arrow.down.to.line").frame(width: 32, height: 44) }.accessibilityLabel("下载").disabled(busy) }
        }.padding(.vertical, 8)
        Divider()
    }
}
