import MBFoundation
import QuickLook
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
    var initialPreviewIndex: Int? = nil
    @State private var state: ResourceDownload?
    @State private var error: String?
    @State private var busy = false
    @State private var transferRevision = 0
    @State private var downloadToast: String?
    @State private var preview: ResourceFilePreview?
    @State private var previewing: ResourceDownload.File?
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
            VStack(alignment: .leading, spacing: 12) {
                Text(resolvedTrack.title).font(.title3.bold()).textSelection(.enabled)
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
                }.buttonStyle(.bordered).buttonBorderShape(.capsule).font(.subheadline)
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
                        download: { Task { await update("start", file: file) } }, transferState: state?.transferState(for: file),
                        preview: { previewing = file }, selected: fileSelection.contains(file.index),
                        select: selectingFiles ? {
                            if !fileSelection.insert(file.index).inserted { fileSelection.remove(file.index) }
                        } : nil)
                }
                if let state, state.savePath != nil,
                   state.transferRequested != false || state.files.contains(where: { $0.path != nil }) {
                    ResourceStorageButton(source: source, state: state)
                }
                if let error { Text(error).font(.footnote).foregroundStyle(.red) }
                if busy { ProgressView() }
                if previewing != nil {
                    HStack { ProgressView("正在准备预览"); Spacer(); Button("取消") { previewing = nil } }.font(.caption)
                }
                HStack {
                    if let url = track.resourceURL { ShareLink("分享资源链接", item: url) }
                    Spacer()
                    Button("刷新") { Task { await update("status") } }.disabled(busy)
                }.font(.caption)
            }.padding(20)
        }.modifier(SkinSurface()).resourceDownloadToast($downloadToast).navigationTitle("资源详情")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .alert("新建目录", isPresented: $namingFolder) {
                TextField("目录名称", text: $folderName)
                Button("取消", role: .cancel) {}
                Button("保存") { saveFiles("createFolder", name: folderName) }
                    .disabled(folderName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
            .sheet(item: $preview) { ResourceFilePreviewSheet(preview: $0) }
            .task(id: previewing?.index) {
                if let file = previewing { await preparePreview(file) }
            }
            .task(id: track.id) {
                await update("inspect")
                if let index = initialPreviewIndex { previewing = state?.files.first(where: { $0.index == index }) }
                while !Task.isCancelled {
                    do { try await Task.sleep(for: .seconds(2)) } catch { break }
                    await update("status", polling: true)
                }
            }
    }

    @MainActor private func preparePreview(_ file: ResourceDownload.File) async {
        guard let state else { return }
        defer { if !Task.isCancelled { previewing = nil } }
        let name = (file.name as NSString).lastPathComponent
        do {
            if ["txt", "log", "csv", "md", "srt", "vtt"].contains((name as NSString).pathExtension.lowercased()) {
                let content = try await source.resourceTextPreview(file, transferID: state.id)
                try Task.checkCancellation()
                preview = ResourceFilePreview(title: name, url: await source.resourcePreviewFile(file), text: content.text, truncated: content.truncated)
                return
            }
            if let url = await source.resourcePreviewFile(file) {
                preview = ResourceFilePreview(title: name, url: url)
                return
            }
            await update("start", file: file)
            if error != nil { return }
            for _ in 0..<30 {
                try await Task.sleep(for: .seconds(1))
                let fresh = try await source.resourceAction(id: track.sourceTrackID, action: "status")
                guard !["waitingForWiFi", "waitingForApp", "paused", "error"].contains(fresh.state) else { return }
                if let downloaded = fresh.files.first(where: { $0.index == file.index }), let url = await source.resourcePreviewFile(downloaded) {
                    preview = ResourceFilePreview(title: name, url: url)
                    return
                }
            }
            downloadToast = "\(name) 下载完成后可打开"
        } catch is CancellationError {} catch { self.error = error.localizedDescription }
    }
    @ViewBuilder private var transferControls: some View {
        if track.resourceTransport == "stream" {
            Button("在山海播放", systemImage: "play.fill") { play(track.sourceTrackID, 0, 0) }
                .modifier(AccentButton())
        } else if let state {
            VStack(alignment: .leading, spacing: 6) {
                HStack {
                    Text(resourceStateName(state.state)).font(.caption).foregroundStyle(.secondary)
                    Spacer()
                    if state.state != "complete" && state.state != "saving" {
                        Button(downloadLabel, systemImage: state.canPauseTransfer ? "pause.fill" : "arrow.down.to.line") {
                            Task { await update(downloadAction) }
                        }
                        .buttonStyle(.bordered).font(.subheadline).disabled(busy || savingFiles)
                        .accessibilityIdentifier("resource-inline-transfer")
                    }
                }
                if state.state == "checking" {
                    ProgressView(value: min(1, max(0, state.checkProgress ?? 0)))
                } else if state.transferRequested != false && !state.isPreparing && state.state != "complete" {
                    ProgressView(value: min(1, max(0, state.progress ?? 0)))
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
    private var downloadLabel: String { state?.canPauseTransfer == true ? "暂停" : state?.state == "saveError" ? "重试保存" : state?.state == "paused" ? "继续下载" : track.resourceParentID == nil ? "下载全部" : "下载文件" }
    @MainActor private func update(_ action: String, file: ResourceDownload.File? = nil, polling: Bool = false) async {
        guard !busy else { return }
        if !polling { transferRevision += 1; busy = true }
        let revision = transferRevision
        defer { if !polling { busy = false } }
        do {
            let index = action == "start" ? file?.index ?? track.resourceFileIndex : nil
            let value = try await source.resourceAction(id: track.sourceTrackID, action: action, fileIndex: index)
            guard !Task.isCancelled, revision == transferRevision else { return }
            if state != value { state = value; resolved(value) }
            if action == "start", let file { downloadToast = resourceDownloadFeedback(file: file, state: value.state) }
            if !polling { error = nil }
        }
        catch is CancellationError {} catch { if !polling { self.error = error.localizedDescription } }
    }
}

func resourceSymbol(_ type: String?) -> String {
    switch type { case "music": "music.note"; case "video": "film"; case "image": "photo"; case "subtitle": "captions.bubble"; default: "doc" }
}
func resourceStateName(_ state: String) -> String {
    switch state { case "metadata": "正在获取文件列表"; case "saving": "正在保存到所选目录"; case "saveError": "文件已下载，保存失败"; case "restoring": "正在恢复本地文件"; case "checking": "正在核对本地文件"; case "ready": "等待下载"; case "downloading": "正在下载"; case "stalled": "等待资源节点"; case "paused": "已暂停"; case "waitingForWiFi": "等待 Wi-Fi"; case "waitingForApp": "待回到山海后继续"; case "complete": "下载完成"; case "error": "下载失败"; default: state }
}

func resourceDownloadFeedback(file: ResourceDownload.File, state: String) -> String {
    let name = (file.name as NSString).lastPathComponent
    switch state {
    case "waitingForWiFi", "waitingForApp", "stalled", "error", "paused": return "\(name) · \(resourceStateName(state))"
    case "complete", "saving", "saveError": return "\(name) 已下载"
    default: return "\(name) 后台下载中"
    }
}

extension View {
    func resourceDownloadToast(_ message: Binding<String?>) -> some View {
        overlay(alignment: .bottom) {
            if let text = message.wrappedValue {
                Text(text).font(.footnote).lineLimit(2).padding(.horizontal, 16).padding(.vertical, 10)
                    .background(.regularMaterial, in: Capsule()).padding(16).allowsHitTesting(false)
                    .accessibilityIdentifier("resource-download-toast")
            }
        }.task(id: message.wrappedValue) {
            guard message.wrappedValue != nil else { return }
            do { try await Task.sleep(for: .seconds(2.5)); message.wrappedValue = nil } catch {}
        }
    }
}

struct ResourceHubFileRow: View {
    @Environment(\.skinAccent) private var accent
    let file: ResourceDownload.File
    let busy: Bool
    let play: () -> Void
    let download: () -> Void
    var transferState: String?
    var preview: (() -> Void)?
    var selected = false
    var select: (() -> Void)?
    var body: some View {
        let ready = !(file.path ?? "").isEmpty || !(file.url ?? "").isEmpty
        let streaming = file.streamable == true
        let playable = file.mediaType == "music" || file.mediaType == "video"
        HStack(spacing: 6) {
            Image(systemName: resourceSymbol(file.mediaType)).foregroundStyle(accent)
                .frame(width: 32, height: 36).background(accent.opacity(0.12), in: RoundedRectangle(cornerRadius: 9))
            VStack(alignment: .leading, spacing: 5) {
                Text(file.name).font(.subheadline).lineLimit(3)
                Text("\(resourceTypeName(file.mediaType)) · \(ByteCountFormatter.string(fromByteCount: file.size, countStyle: .file)) · \(ready ? "已下载" : transferState.map(resourceStateName) ?? (streaming ? "可边下边播" : "未下载"))").font(.caption2).foregroundStyle(.secondary)
                if playable && !ready && !streaming { Text("下载完成后可播放").font(.caption2).foregroundStyle(.secondary) }
            }.frame(maxWidth: .infinity, alignment: .leading)
            if let select {
                Button(action: select) {
                    Image(systemName: selected ? "checkmark.square.fill" : "square").frame(width: 40, height: 44)
                }.buttonStyle(.plain).foregroundStyle(selected ? accent : .secondary)
                    .accessibilityLabel(selected ? "取消选择 \(file.name)" : "选择 \(file.name)")
                    .accessibilityAddTraits(selected ? .isSelected : []).disabled(busy)
            } else if playable {
                Button(action: play) {
                    Image(systemName: "play.fill").frame(width: 44, height: 44).contentShape(Rectangle())
                }.accessibilityLabel(Text(ready ? "播放" : streaming ? "边下边播" : "下载完成后可播放"))
                    .disabled((!ready && !streaming) || busy)
            } else if let preview {
                Button(ready ? "打开" : "预览", systemImage: "doc.text.magnifyingglass", action: preview)
                    .font(.caption).disabled(busy)
            }
            if select == nil && !ready {
                Button(action: download) { Image(systemName: "arrow.down.to.line").frame(width: 44, height: 44).contentShape(Rectangle()) }
                    .accessibilityLabel("下载").accessibilityIdentifier("resource-download-file-\(file.index)")
                    .disabled(busy || transferState != nil && transferState != "paused" && transferState != "error")
            }
        }.padding(.leading, 10).padding(.trailing, 4).padding(.vertical, 9)
            .modifier(OceanPanel(radius: 16))
            .overlay {
                if selected { RoundedRectangle(cornerRadius: 16).strokeBorder(accent, lineWidth: 2).allowsHitTesting(false) }
            }
    }
}

private struct ResourceFilePreview: Identifiable {
    let title: String
    let url: URL?
    var text: String?
    var truncated = false
    var id: String { title }
}

private struct ResourceFilePreviewSheet: View {
    let preview: ResourceFilePreview
    @Environment(\.dismiss) private var dismiss
    @State private var quickLook: URL?

    var body: some View {
        NavigationStack {
            Group {
                if let text = preview.text {
                    ScrollView {
                        VStack(alignment: .leading, spacing: 12) {
                            Text(text).font(.body.monospaced()).textSelection(.enabled)
                            if preview.truncated { Text("仅预览前 64 KB").font(.caption).foregroundStyle(.secondary) }
                        }.frame(maxWidth: .infinity, alignment: .leading).padding()
                    }
                } else if let url = preview.url {
                    VStack(spacing: 16) {
                        #if os(iOS)
                        if QLPreviewController.canPreview(url as NSURL) {
                            Button("快速查看", systemImage: "doc.text.magnifyingglass") { quickLook = url }
                        }
                        #else
                        Button("快速查看", systemImage: "doc.text.magnifyingglass") { quickLook = url }
                        #endif
                        ShareLink(item: url) { Label("用其他 App 打开或分享", systemImage: "square.and.arrow.up") }
                    }.padding()
                }
            }.navigationTitle(preview.title)
                .toolbar { ToolbarItem(placement: .confirmationAction) { Button("完成") { dismiss() } } }
                .quickLookPreview($quickLook)
                .onAppear {
                    #if os(iOS)
                    if preview.text == nil, let url = preview.url, QLPreviewController.canPreview(url as NSURL) { quickLook = url }
                    #endif
                }
        }
    }
}
