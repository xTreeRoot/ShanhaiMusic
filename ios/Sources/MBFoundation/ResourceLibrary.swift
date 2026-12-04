import Foundation

public struct ResourceSearchEntry: Identifiable, Sendable {
    public let id: String
    public let query: String
    public let label: String
}
public struct ResourceFolder: Identifiable, Sendable {
    public let id: String
    public let name: String
    public let resources: [Track]
}
public struct ResourcePlaybackEntry: Identifiable, Sendable {
    public let id: String
    public let resourceID: String
    public let fileIndex: Int
    public let track: Track
    public let position: Int64
    public let duration: Int64
    public let updatedAt: Date
    public var resumePosition: Int64 { duration > 0 && Double(position) / Double(duration) >= 0.97 ? 0 : position }
}
public struct ResourceDownloadEntry: Equatable, Identifiable, Sendable {
    public let resource: Track
    public let state: ResourceDownload
    public var id: String { resource.id }
    public init(resource: Track, state: ResourceDownload) { self.resource = resource; self.state = state }
}
public struct ResourceLibrarySnapshot: Sendable {
    public var searchHistory: [ResourceSearchEntry] = []
    public var folders: [ResourceFolder] = []
    public var favorites: [Track] = []
    public var playbackHistory: [ResourcePlaybackEntry] = []
    public var undoAvailable = false
    public var supportsFileSelection = false
    public var searchTracks: [Track]?
    public var searchTotal = 0
    public var searchMore = false
    public var searchSources: [String] = []
    public var completedSearchSources = 0
    public var warnings: [String] = []
    public var playable: Track?
    public var queue: [Track] = []
    public var downloads: [ResourceDownloadEntry]?
    public init() {}
}

extension PluginSource {
    /// 搜索站点、目录、收藏和历史均由插件管理；宿主只解释通用展示合同。
    public func resourceLibrary(_ action: String = "snapshot", values: [String: PluginJSON] = [:]) async throws -> ResourceLibrarySnapshot {
        var arguments = values; arguments["action"] = .string(action)
        let value = try await runtime.invoke("resourceLibrary", arguments: .object(arguments))
        var result = ResourceLibrarySnapshot()
        result.favorites = try await tracks(value["favorites"])
        result.searchHistory = value["searchHistory"].array.compactMap { entry in
            guard let id = entry["id"].string, let query = entry["query"].string else { return nil }
            return ResourceSearchEntry(id: id, query: query, label: entry["label"].string ?? query)
        }
        for entry in value["folders"].array {
            guard let id = entry["id"].string, let name = entry["name"].string else { continue }
            result.folders.append(ResourceFolder(id: id, name: name, resources: try await tracks(entry["resources"])))
        }
        for entry in value["playbackHistory"].array {
            guard let id = entry["id"].string, let parent = entry["resourceId"].string,
                  let index = entry["fileIndex"].integer, let track = try await tracks(.array([entry["track"]])).first else { continue }
            result.playbackHistory.append(ResourcePlaybackEntry(id: id, resourceID: parent, fileIndex: index, track: track,
                position: Int64(entry["position"].integer ?? 0), duration: Int64(entry["duration"].integer ?? 0),
                updatedAt: Date(timeIntervalSince1970: Double(entry["updatedAt"].integer ?? 0) / 1000)))
        }
        result.undoAvailable = value["undoAvailable"] == .bool(true)
        result.supportsFileSelection = value["supportsFileSelection"] == .bool(true)
        if value["searchResult"] != .null {
            let search = value["searchResult"]
            result.searchTracks = try await tracks(search["tracks"])
            result.searchMore = search["more"] == .bool(true)
            result.searchTotal = search["total"].integer ?? result.searchTracks?.count ?? 0
            result.warnings = search["warnings"].array.compactMap(\.string)
            let sources = search["resourceSources"].array
            result.searchSources = sources.compactMap { $0["name"].string }
            result.completedSearchSources = sources.count(where: { $0["state"].string == "complete" })
        }
        result.playable = try await tracks(.array([value["playable"]])).first
        result.queue = try await tracks(value["queue"])
        if value["downloads"] != .null {
            result.downloads = []
            for entry in value["downloads"].array {
                guard let track = try await tracks(.array([entry["resource"]])).first else { continue }
                let state = try JSONDecoder().decode(ResourceDownload.self, from: Data(entry["state"].encoded().utf8))
                try await validateResourceFiles(state)
                result.downloads?.append(ResourceDownloadEntry(resource: track, state: state))
            }
        }
        return result
    }
    func validateResourceFiles(_ state: ResourceDownload) async throws {
        for file in state.files {
            if let path = file.path, await runtime.localTorrentFile(path) == nil { throw PluginFailure.invalid("Resource file outside plugin download directory") }
        }
    }
    public func recordResourcePlayback(track: Track, position: Int64, duration: Int64) async throws {
        guard track.resourceParentID != nil else { return }
        let value: PluginJSON = .object([
            "id": .string(track.sourceTrackID), "name": .string(track.title),
            "resourceParentId": .string(track.resourceParentID ?? ""), "resourceType": .string(track.resourceType ?? "other"),
            "resourceFileIndex": .number(Double(track.resourceFileIndex ?? 0)),
        ])
        _ = try await runtime.invoke("resourceLibrary", arguments: .object(["action": .string("recordPlayback"),
            "id": .string(track.sourceTrackID), "track": value, "position": .number(Double(position)), "duration": .number(Double(duration))]))
    }
}
