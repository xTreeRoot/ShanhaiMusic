import MBFoundation
import SwiftUI

private struct ResourcePluginSourcesKey: EnvironmentKey {
    static let defaultValue: [String: PluginSource] = [:]
}
private struct ResourceSelectionKey: EnvironmentKey {
    static let defaultValue: @MainActor @Sendable (Track) -> Void = { _ in }
}
extension EnvironmentValues {
    var resourceSelection: @MainActor @Sendable (Track) -> Void {
        get { self[ResourceSelectionKey.self] }
        set { self[ResourceSelectionKey.self] = newValue }
    }

    var resourcePluginSources: [String: PluginSource] {
        get { self[ResourcePluginSourcesKey.self] }
        set { self[ResourcePluginSourcesKey.self] = newValue }
    }
}

struct ResourceDownloadView: View {
    let track: Track
    let source: PluginSource
    @State private var snapshot: ResourceDownload?
    @State private var busy = false
    @State private var transferRevision = 0
    @State private var favorite = false
    @State private var canFavorite = false
    @State private var error: String?
    private func size(_ value: Int64?) -> String { ByteCountFormatter.string(fromByteCount: value ?? 0, countStyle: .file) }
    private var status: String {
        switch snapshot?.state {
        case "metadata": "正在获取文件列表"
        case "restoring": "正在恢复本地文件"
        case "checking": "正在核对本地文件"
        case "saving": "正在保存到所选文件夹"
        case "saveError": "文件已下载，保存失败"
        case "ready": "等待下载"
        case "downloading": "正在下载"
        case "stalled": "等待资源节点"
        case "waitingForWiFi": "等待 Wi-Fi"
        case "waitingForApp": "待回到山海后继续"
        case "paused": "已暂停"
        case "complete": "下载完成"
        case "error": "下载出错"
        default: "正在读取资源"
        }
    }
    var body: some View {
        Section("本地下载") {
            Text(status)
            if let snapshot {
                if snapshot.state == "checking" { ProgressView(value: min(1, max(0, snapshot.checkProgress ?? 0))) }
                else if !snapshot.isPreparing {
                    ProgressView(value: min(1, max(0, snapshot.progress ?? 0)))
                    Text("\(size(snapshot.downloaded)) / \(size(snapshot.size)) · \(size(snapshot.downloadRate))/s").font(.caption)
                }
                if let message = snapshot.message, !message.isEmpty { Text(message).font(.footnote).foregroundStyle(.secondary) }
                if let path = snapshot.savePath { Text(path).font(.caption).textSelection(.enabled) }
                if let failure = snapshot.error { Text(failure).foregroundStyle(.red) }
            }
            HStack {
                if !["complete", "saving"].contains(snapshot?.state ?? "") {
                    Button(snapshot?.state == "saveError" ? "重试保存" : snapshot?.state == "paused" ? "继续下载" : "下载到本机") {
                        Task { await update(["paused", "saveError"].contains(snapshot?.state ?? "") ? "resume" : "start") }
                    }.disabled(busy)
                }
                Button("暂停") { Task { await update("pause") } }.disabled(busy || snapshot?.canPauseTransfer != true)
                Button("刷新") { Task { await update("status") } }.disabled(busy)
            }.buttonStyle(.borderless)
            if canFavorite {
                Button(favorite ? "取消本地收藏" : "收藏到本地") {
                    Task {
                        do { try await source.resourceFavorite(id: track.sourceTrackID, on: !favorite); favorite.toggle() }
                        catch { self.error = error.localizedDescription }
                    }
                }.disabled(busy)
            }
            if let error { Text(error).foregroundStyle(.red) }
        }.task(id: track.id) {
            let supportsLike = (try? await source.supports("like")) == true
            let supportsLookup = (try? await source.supports("isLiked")) == true
            canFavorite = supportsLike && supportsLookup
            if canFavorite { favorite = (try? await source.resourceIsFavorite(id: track.sourceTrackID)) == true }
            await update("inspect")
            while !Task.isCancelled && snapshot != nil {
                do { try await Task.sleep(for: .seconds(2)) } catch { return }
                guard !Task.isCancelled else { return }
                await update("status", polling: true)
            }
        }
        if let files = snapshot?.files, !files.isEmpty {
            Section("文件列表") {
                ForEach(files) { file in
                    VStack(alignment: .leading, spacing: 4) {
                        Text(file.name)
                        Text("\(size(file.downloaded)) / \(size(file.size))").font(.caption).foregroundStyle(.secondary)
                        if let path = file.path { ShareLink("导出已下载文件", item: URL(fileURLWithPath: path)) }
                    }
                }
            }
        }
    }
    @MainActor private func update(_ action: String, polling: Bool = false) async {
        guard !busy else { return }
        if !polling { transferRevision += 1; busy = true }
        let revision = transferRevision
        defer { if !polling { busy = false } }
        do {
            let value = try await source.resourceAction(id: track.sourceTrackID, action: action, fileIndex: action == "start" ? track.resourceFileIndex : nil)
            if !Task.isCancelled, revision == transferRevision { if snapshot != value { snapshot = value }; if !polling { error = nil } }
        } catch {
            if !polling, !Task.isCancelled { self.error = error.localizedDescription }
        }
    }
}
