import CoreFoundation
import Foundation

/// 独立信息源返回的通用下载快照，供原生界面展示。
public struct ResourceDownload: Decodable, Equatable, Sendable {
    public struct File: Decodable, Equatable, Identifiable, Sendable {
        public let index: Int
        public let name: String
        public let size: Int64
        public let downloaded: Int64
        public let path: String?
        public let url: String?
        public let mediaType: String?
        public let streamable: Bool?
        public let selected: Bool?
        public var id: Int { index }
    }
    public let id: String
    public let name: String?
    public let transport: String?
    public let savedFolderURL: URL?
    public let message: String?
    public let localBytes: Int64?
    public let checkProgress: Double?
    public let state: String
    public let size: Int64?
    public let downloaded: Int64?
    public let progress: Double?
    public let downloadRate: Int64?
    public let transferRequested: Bool?
    public let savePath: String?
    public let error: String?
    public let files: [File]
}

extension ResourceDownload {
    public var isActive: Bool { ["metadata", "restoring", "checking", "saving", "downloading", "stalled", "waitingForWiFi", "waitingForApp"].contains(state) }
    public var isPreparing: Bool { ["metadata", "restoring", "checking", "saving"].contains(state) }
    public var canPauseTransfer: Bool { transferRequested != false && isActive && state != "saving" }
    public func transferState(for file: File) -> String? { file.selected == true ? state : nil }

    /// 文件列表就绪才采纳原生名称，元数据阶段的 name 可能只是哈希。
    public func resolvedTrack(_ original: Track) -> Track {
        guard !files.isEmpty else { return original }
        var track = original
        if let name, !name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty { track.title = name }
        track.resourceSize = size ?? track.resourceSize
        let kinds = Set(files.compactMap(\.mediaType).filter { ["music", "video"].contains($0) })
        if kinds.count > 1 { track.resourceType = "mixed" } else if let kind = kinds.first { track.resourceType = kind }
        return track
    }
}

extension PluginSource {
    #if os(iOS)
    public func resourceBackgroundDownloadStatus() async -> ResourceBackgroundDownloadStatus? {
        await runtime.torrentBackgroundStatus()
    }
    public func continueResourceDownloadsInBackground() async throws -> ResourceBackgroundDownloadStatus? {
        try await runtime.continueTorrentInBackground()
    }
    #endif
    public func resourcePreviewFile(_ file: ResourceDownload.File) async -> URL? {
        guard let path = file.path else { return nil }
        return await runtime.localTorrentFile(path)
    }

    public func resourceTextPreview(_ file: ResourceDownload.File, transferID: String) async throws -> (text: String, truncated: Bool) {
        let count = min(file.size, 64 * 1024)
        guard count > 0 else { return ("", false) }
        let data: Data
        if let url = await resourcePreviewFile(file) {
            let handle = try FileHandle(forReadingFrom: url)
            defer { try? handle.close() }
            data = try handle.read(upToCount: Int(count)) ?? Data()
        } else {
            let url = try await runtime.openTorrentPreview(id: transferID, index: file.index)
            var request = URLRequest(url: url, timeoutInterval: 25)
            request.setValue("bytes=0-\(count - 1)", forHTTPHeaderField: "Range")
            let (bytes, response) = try await URLSession.shared.data(for: request)
            guard (response as? HTTPURLResponse)?.statusCode == 206, bytes.count == Int(count) else {
                throw PluginFailure.execution("暂未取得文本分片，请稍后重试")
            }
            data = bytes
        }
        let truncated = file.size > count
        return (decodeResourcePreview(data, truncated: truncated), truncated)
    }
    public func pauseResourceDownloads() async throws {
        if try await supports("pauseResourceDownloads") { _ = try await runtime.invoke("pauseResourceDownloads") }
        else { try await runtime.pauseTorrentDownloads() }
    }
    public func resourceStorageFolder(_ state: ResourceDownload) async throws -> URL {
        if state.savedFolderURL != nil, let folder = await runtime.exportedResourceFolder(state.id) { return folder }
        guard let path = state.savePath, let folder = await runtime.localTorrentDirectory(path) else { throw PluginFailure.invalid("下载目录暂不可用，请刷新后重试") }
        return folder
    }
    public func resourceFavorite(id: String, on: Bool) async throws {
        _ = try await runtime.invoke("like", arguments: .object(["id": .string(id), "on": .bool(on)]))
    }
    public func resourceIsFavorite(id: String) async throws -> Bool {
        let value = try await runtime.invoke("isLiked", arguments: .object(["ids": .array([.string(id)])]))
        return value[id] == .bool(true)
    }

    public func resourceAction(id: String, action: String, fileIndex: Int? = nil) async throws -> ResourceDownload {
        var arguments: [String: PluginJSON] = ["id": .string(id), "action": .string(action)]
        if let fileIndex {
            arguments["action"] = .string("startFile")
            arguments["fileIndex"] = .number(Double(fileIndex))
        }
        let result = try await runtime.invoke("resourceAction", arguments: .object(arguments))
        let snapshot = try JSONDecoder().decode(ResourceDownload.self, from: Data(result.encoded().utf8))
        for file in snapshot.files {
            if let path = file.path, await runtime.localTorrentFile(path) == nil { throw PluginFailure.invalid("Resource file outside plugin download directory") }
        }
        return snapshot
    }
}

/// Allow a prefix preview to end inside a character without changing its encoding.
func decodeResourcePreview(_ data: Data, truncated: Bool) -> String {
    if data.starts(with: [255, 254]) || data.starts(with: [254, 255]) {
        if let decoded = String(data: data, encoding: .utf16) { return decoded }
        if truncated, let decoded = String(data: data.dropLast(data.count.isMultiple(of: 2) ? 2 : 1), encoding: .utf16) { return decoded }
    }
    let gb18030 = String.Encoding(rawValue: CFStringConvertEncodingToNSStringEncoding(CFStringEncoding(CFStringEncodings.GB_18030_2000.rawValue)))
    for encoding in [String.Encoding.utf8, gb18030] {
        for tail in 0...(truncated ? min(3, data.count) : 0) {
            if let decoded = String(data: data.dropLast(tail), encoding: encoding) { return decoded }
        }
    }
    return String(decoding: data, as: UTF8.self)
}

/// 允许资源搜索插件交付标准磁力链接；文件读写仍由通用引擎负责。
enum ResourceLink {
    static func url(_ text: String) -> URL? {
        guard let url = URL(string: text), url.user == nil else { return nil }
        if url.scheme == "https", url.host != nil { return url }
        guard url.scheme?.lowercased() == "magnet", let parts = URLComponents(url: url, resolvingAgainstBaseURL: false) else { return nil }
        let valid = parts.queryItems?.contains { item in
            guard item.name == "xt", let value = item.value else { return false }
            return value.range(of: #"\Aurn:btih:([0-9a-fA-F]{40}|[A-Za-z2-7]{32})\z"#, options: .regularExpression) != nil ||
                value.range(of: #"\Aurn:btmh:1220[0-9a-fA-F]{64}\z"#, options: .regularExpression) != nil
        } == true
        return valid ? url : nil
    }
}
