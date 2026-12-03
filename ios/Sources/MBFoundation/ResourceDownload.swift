import Foundation

/// 独立信息源返回的通用下载快照，供原生界面展示。
public struct ResourceDownload: Decodable, Sendable {
    public struct File: Decodable, Identifiable, Sendable {
        public let index: Int
        public let name: String
        public let size: Int64
        public let downloaded: Int64
        public let path: String?
        public let url: String?
        public let mediaType: String?
        public let streamable: Bool?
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
    public let savePath: String?
    public let error: String?
    public let files: [File]
}

extension ResourceDownload {
    public var isActive: Bool { ["metadata", "restoring", "checking", "saving", "downloading"].contains(state) }
    public var isPreparing: Bool { ["metadata", "restoring", "checking", "saving"].contains(state) }
    public var canPauseTransfer: Bool { ["metadata", "restoring", "checking", "downloading"].contains(state) }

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

    public func resourceAction(id: String, action: String) async throws -> ResourceDownload {
        let result = try await runtime.invoke("resourceAction", arguments: .object(["id": .string(id), "action": .string(action)]))
        let snapshot = try JSONDecoder().decode(ResourceDownload.self, from: Data(result.encoded().utf8))
        for file in snapshot.files {
            if let path = file.path, await runtime.localTorrentFile(path) == nil { throw PluginFailure.invalid("Resource file outside plugin download directory") }
        }
        return snapshot
    }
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
