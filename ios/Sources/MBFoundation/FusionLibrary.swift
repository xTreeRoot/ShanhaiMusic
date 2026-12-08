import Foundation
import Observation

public struct FusionReference: Codable, Hashable, Sendable {
    public let source: String
    public let id: String
    public let device: String?
    public init(source: String, id: String, device: String? = nil) {
        self.source = source; self.id = id; self.device = device
    }
}

public struct FusionMedia: Codable, Equatable, Sendable {
    public let index: String
    public let platform: String
    public let created: Int64
    public let bytes: Int64
    public let sha256: String
    public let `extension`: String
    var backupReference: NodeDeviceBackupReference {
        .init(index: index, platform: platform, created: created, bytes: bytes, sha256: sha256, plugins: 0)
    }
}

public struct FusionTrack: Codable, Equatable, Identifiable, Sendable {
    public let source: String
    public let id: String
    public let device: String?
    public let title: String
    public let artist: String?
    public let kind: String?
    public let artwork: String?
    public let duration: Int64?
    public let media: FusionMedia?
    public var reference: FusionReference { .init(source: source, id: id, device: device) }
    public var playable: Track {
        var track = Track(sourceID: source, sourceTrackID: id, title: title, artist: artist ?? "",
                          artworkURL: artwork.flatMap(URL.init(string:)), durationMilliseconds: duration ?? 0)
        track.resourceType = kind == "video" ? "video" : nil
        return track
    }
    init(_ track: Track, device: String? = nil) {
        source = device == nil ? track.sourceID : "local"
        id = device == nil ? track.sourceTrackID : track.id
        self.device = device
        title = track.title
        artist = track.artist
        kind = track.resourceType == "video" || (track.videoWidth ?? 0) > 0 ? "video" : "audio"
        artwork = track.artworkHeaders.isEmpty ? publicArtwork(track.artworkURL) : nil
        duration = track.durationMilliseconds
        media = nil
    }
}

public struct FusionLink: Codable, Hashable, Identifiable, Sendable {
    public let source: String
    public let id: String
    public let title: String
    public let artwork: String?
    public let count: Int?
    public var reference: FusionReference { .init(source: source, id: id) }
}

public struct FusionPlaylist: Codable, Equatable, Identifiable, Sendable {
    public let id: String
    public var title: String
    public let artwork: String?
    public var tracks: [FusionTrack]
}

public struct FusionLibrary: Codable, Equatable, Sendable {
    public var version = 1
    public var playlists: [FusionPlaylist] = []
    public var links: [FusionLink] = []
    public init() {}
    mutating func create(_ id: String, title: String, tracks: [FusionTrack], artwork: String?) throws {
        let name = try checkedName(title, except: id)
        if playlists.contains(where: { $0.id == id }) { return }
        playlists.append(FusionPlaylist(id: id, title: name, artwork: artwork, tracks: uniqueTracks(tracks)))
    }
    mutating func edit(_ id: String, _ change: (inout FusionPlaylist) throws -> Void) throws {
        guard let index = playlists.firstIndex(where: { $0.id == id }) else { throw FusionFailure.message("歌单不存在") }
        try change(&playlists[index])
    }
    func checkedName(_ name: String, except id: String) throws -> String {
        let title = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard (1...240).contains(title.utf8.count), !title.unicodeScalars.contains(where: CharacterSet.controlCharacters.contains) else {
            throw FusionFailure.message("请输入有效的歌单名称")
        }
        guard !playlists.contains(where: { $0.id != id && $0.title == title }) else { throw FusionFailure.message("已经有同名歌单") }
        return title
    }
}

private enum FusionFailure: LocalizedError {
    case message(String)
    var errorDescription: String? { if case .message(let text) = self { text } else { nil } }
}

private func publicArtwork(_ url: URL?) -> String? {
    guard let url, let parts = URLComponents(url: url, resolvingAgainstBaseURL: false), parts.scheme == "https",
          parts.host != nil, parts.query == nil, parts.fragment == nil, parts.user == nil, parts.password == nil,
          url.absoluteString.utf8.count <= 2048 else { return nil }
    return url.absoluteString
}

private func uniqueTracks(_ tracks: [FusionTrack]) -> [FusionTrack] {
    var seen = Set<FusionReference>()
    return tracks.filter { seen.insert($0.reference).inserted }
}
private struct FusionPayload: Codable { var value: FusionLibrary }

extension PlatformDataModel {
    fileprivate func exchangeFusion(_ change: ((inout FusionLibrary) throws -> Void)?) async throws -> FusionLibrary {
        guard let node, node.active else { throw FusionFailure.message("请先接入山海服务") }
        let key = "fusion-library"
        let revision = self.revision
        for _ in 0..<5 {
            try Task.checkCancellation()
            guard self.revision == revision else { throw CancellationError() }
            var current = FusionLibrary()
            var tag = "*"
            do {
                let (envelope, remoteTag) = try await client.get(node, platform: "app", key: key)
                guard envelope.format == 1 else { throw PlatformDataFailure.invalid }
                let value = try PlatformDataCodec.open(envelope, recovery: node.grant.recovery, space: node.grant.space, platform: "app", key: key)
                current = try JSONDecoder().decode(FusionPayload.self, from: value).value
                guard current.version == 1 else { throw PlatformDataFailure.invalid }
                tag = remoteTag
            } catch PlatformDataFailure.http(404, "not_found") {}
            try Task.checkCancellation()
            guard self.revision == revision else { throw CancellationError() }
            guard let change else { return current }
            var update = current
            try change(&update)
            if update == current { return current }
            let data = try JSONEncoder().encode(FusionPayload(value: update))
            guard data.count <= 95 * 1024 else { throw FusionFailure.message("歌单资料超过节点容量") }
            let envelope = try PlatformDataCodec.seal(data, recovery: node.grant.recovery, space: node.grant.space, platform: "app", key: key)
            do {
                try await client.change(node, platform: "app", key: key, revision: tag, envelope: envelope)
                try Task.checkCancellation()
                guard self.revision == revision else { throw CancellationError() }
                return update
            } catch PlatformDataFailure.http(412, _) { continue }
        }
        throw PlatformDataFailure.http(412, nil)
    }
}

@MainActor @Observable public final class FusionLibraryModel {
    public private(set) var document = FusionLibrary()
    public private(set) var isBusy = false
    public private(set) var message: String?
    public private(set) var artwork: [FusionReference: Track] = [:]
    private var bindingRevision: Int?
    public init() {}

    public func loadArtwork(plugins: [String: PluginSource]) async {
        let links = document.links
        var found: [FusionReference: Track] = [:]
        for id in Set(links.map(\.source)) {
            guard let source = plugins[id] else { continue }
            let page = try? await source.collection("playlists").0
            let entities = page?.sections.flatMap(\.entities) ?? []
            for link in links where link.source == id {
                var cover = entities.first(where: { $0.kind == .playlist && $0.sourceID == link.id })?.artworkTrack(sourceID: id)
                if cover?.artworkURL == nil && link.artwork == nil {
                    cover = try? await source.fusionEntries(link, firstPageOnly: true).first(where: { $0.artworkURL != nil })
                }
                guard !Task.isCancelled, document.links == links else { return }
                if let cover, cover.artworkURL != nil { found[link.reference] = cover }
            }
        }
        guard !Task.isCancelled, document.links == links else { return }
        artwork = found
    }

    public func addPlaylists(_ links: [FusionLink], to id: String, plugins: [String: PluginSource], node: PlatformDataModel) async -> Bool {
        guard !links.isEmpty, !isBusy else { return false }
        isBusy = true
        var tracks: [FusionTrack] = []
        do {
            for link in links {
                guard let source = plugins[link.source] else { throw FusionFailure.message("此插件尚未安装或已停用") }
                tracks += try await source.fusionEntries(link).map { FusionTrack($0) }
            }
        } catch {
            isBusy = false
            if !(error is CancellationError) { message = error.localizedDescription }
            return false
        }
        isBusy = false
        return await add(tracks, to: id, node: node)
    }

    public func refresh(_ node: PlatformDataModel) async {
        if bindingRevision != node.revision {
            document = FusionLibrary()
            artwork = [:]
            bindingRevision = node.revision
        }
        guard node.authorized else { return }
        _ = await update(node)
    }

    private func update(_ node: PlatformDataModel, change: ((inout FusionLibrary) throws -> Void)? = nil) async -> Bool {
        guard !isBusy else { return false }
        isBusy = true
        message = nil
        defer { isBusy = false }
        do {
            document = try await node.exchangeFusion(change)
            return true
        } catch is CancellationError { return false }
        catch { message = error.localizedDescription; return false }
    }

    public func create(_ name: String, node: PlatformDataModel, track: Track? = nil, isLocal: Bool = false) async -> String? {
        let id = UUID().uuidString.lowercased()
        let entries = track.map { [FusionTrack($0, device: isLocal ? node.node?.grant.device : nil)] } ?? []
        return await update(node) { try $0.create(id, title: name, tracks: entries, artwork: nil) } ? id : nil
    }

    public func add(_ entries: [FusionTrack], to id: String, node: PlatformDataModel) async -> Bool {
        var added = 0
        let saved = await update(node) { doc in
            try doc.edit(id) {
                let merged = uniqueTracks($0.tracks + entries)
                added = merged.count - $0.tracks.count
                $0.tracks = merged
            }
        }
        if saved { message = added > 0 ? "已加入 \(added) 项" : "已经在歌单中" }
        return saved
    }

    public func reference(_ track: Track, node: PlatformDataModel, local: Bool) -> FusionTrack {
        FusionTrack(track, device: local ? node.node?.grant.device : nil)
    }

    public func add(_ track: Track, to id: String, node: PlatformDataModel, isLocal: Bool) async -> Bool {
        await add([reference(track, node: node, local: isLocal)], to: id, node: node)
    }

    public func remove(_ entry: FusionTrack, from id: String, node: PlatformDataModel) async {
        _ = await update(node) { doc in try doc.edit(id) { $0.tracks.removeAll { $0.reference == entry.reference } } }
    }

    public func rename(_ id: String, to name: String, node: PlatformDataModel) async -> Bool {
        await update(node) { doc in
            let title = try doc.checkedName(name, except: id)
            try doc.edit(id) { $0.title = title }
        }
    }

    public func link(_ links: [FusionLink], node: PlatformDataModel) async -> Bool {
        await update(node) { doc in
            var known = Set(doc.links.map(\.reference))
            doc.links += links.filter { known.insert($0.reference).inserted }
        }
    }

    public func unlink(_ link: FusionLink, node: PlatformDataModel) async -> Bool {
        await update(node) { $0.links.removeAll { $0.reference == link.reference } }
    }

    public func merge(_ links: [FusionLink], title: String, plugins: [String: PluginSource], node: PlatformDataModel) async -> String? {
        guard links.count >= 2, !isBusy else { return nil }
        isBusy = true
        message = nil
        var tracks: [FusionTrack] = []
        do {
            for link in links {
                guard let source = plugins[link.source] else { throw FusionFailure.message("此插件尚未安装或已停用") }
                tracks += try await source.fusionEntries(link).map { FusionTrack($0) }
            }
        } catch {
            if !(error is CancellationError) { message = error.localizedDescription }
            isBusy = false
            return nil
        }
        isBusy = false
        let id = UUID().uuidString.lowercased()
        return await update(node) { try $0.create(id, title: title, tracks: tracks, artwork: links.first?.artwork) } ? id : nil
    }

    public func fetchMedia(_ entry: FusionTrack, node: PlatformDataModel, library: MediaLibrary) async -> Track? {
        guard let media = entry.media, let owner = entry.device, let binding = node.node, binding.active,
              media.backupReference.valid, PlatformDataCodec.decode(owner, size: 16) != nil,
              media.extension.range(of: #"\A[a-z0-9]{1,8}\z"#, options: .regularExpression) != nil,
              !isBusy else { return nil }
        isBusy = true
        message = nil
        defer { isBusy = false }
        let revision = node.revision
        let temp = FileManager.default.temporaryDirectory.appendingPathComponent("mb-fusion-\(UUID())")
            .appendingPathExtension(media.extension)
        defer { try? FileManager.default.removeItem(at: temp) }
        var track = Track(sourceID: "local", sourceTrackID: media.sha256, title: entry.title, artist: entry.artist ?? "",
                          durationMilliseconds: entry.duration ?? 0)
        track.localFileID = media.sha256
        do {
            if let saved = try await library.playbackFile(for: track) {
                try? FileManager.default.removeItem(at: saved)
                return track
            }
            let transfer = NodeDeviceBackupTransfer(node: binding, client: node.client)
            let spaceOwner = owner.utf8.map { String(format: "%02x", $0) }.joined()
            try await transfer.download(owner: spaceOwner, reference: media.backupReference, to: temp)
            try Task.checkCancellation()
            guard revision == node.revision else { throw CancellationError() }
            try await library.saveDownload(file: temp, track: track)
            return track
        } catch is CancellationError { return nil }
        catch { message = error.localizedDescription; return nil }
    }

    public func localTrack(_ entry: FusionTrack, node: PlatformDataModel, library: LocalLibraryModel) -> Track? {
        guard entry.device == node.node?.grant.device else { return nil }
        return library.catalog.tracks.first { $0.id == entry.id }
    }
}

extension PluginSource {
    public func fusionPlaylists() async throws -> [FusionLink] {
        guard try await supports("playlists") else { throw FusionFailure.message("此插件未提供平台歌单列表") }
        let (page, _, _) = try await collection("playlists")
        return page.sections.flatMap(\.entities).filter { $0.kind == .playlist }.map {
            FusionLink(source: manifest.id, id: $0.sourceID, title: $0.title,
                       artwork: $0.artworkHeaders.isEmpty ? publicArtwork($0.value["imageUrl"].string.flatMap(URL.init(string:))) : nil,
                       count: $0.value["trackCount"].integer)
        }
    }

    public func fusionEntries(_ link: FusionLink, firstPageOnly: Bool = false) async throws -> [Track] {
        let generation = accountGeneration
        var entries: [Track] = []
        var offset = 0
        for _ in 0..<200 {
            try Task.checkCancellation()
            let data = try await catalogInvoke("playlist", arguments: .object(["id": .string(link.id), "offset": .number(Double(offset))]))
            guard generation == accountGeneration, case .array = data["tracks"] else { throw PlatformDataFailure.invalid }
            let batch = try await tracks(data["tracks"])
            entries += batch.map { track in
                guard data["trackLayout"].string == "videos" else { return track }
                var video = track
                video.resourceType = "video"
                return video
            }
            guard entries.count <= 2500 else { throw FusionFailure.message("平台歌单超过当前容量") }
            guard !firstPageOnly, data["more"] == .bool(true) else { return entries }
            guard let next = catalogNextOffset(data, offset: offset, count: batch.count) else { throw PlatformDataFailure.invalid }
            offset = next
        }
        throw FusionFailure.message("平台歌单分页过多")
    }
}
