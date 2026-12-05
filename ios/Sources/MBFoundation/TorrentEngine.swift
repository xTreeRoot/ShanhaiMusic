import Foundation
import MBBTNative
import Network

/// 每个插件拥有独立的原生会话和目录；网络等待由 libtorrent 自身处理。
actor TorrentEngine {
    private var session: NativeTorrentSession?
    private var streams: TorrentStreamServer?
    private var transferMonitor: Task<Void, Never>?
    private var networkMonitor: NWPathMonitor?
    private var wifiOnly: Bool
    private var networkBlocked: Bool?
    private let activityID = UUID()
    private var transferRevision: UInt64 = 0
    private var recoveringDownloads = false
    #if os(iOS)
    private var executionRevision: UInt64 = 0
    #endif
    private let directory: URL
    private let downloadDirectory: URL
    private let payloadDirectory: URL
    let locations: ResourceDownloadLocation
    init(directory: URL, downloadDirectory: URL? = nil, wifiOnly: Bool = false, titledDownloads: Bool = false) {
        let downloads = downloadDirectory ?? directory.appendingPathComponent("downloads", isDirectory: true)
        let payload = titledDownloads ? downloads.appendingPathComponent(TorrentStorage.transferFolderName, isDirectory: true) : downloads
        locations = ResourceDownloadLocation(directory: directory, downloads: payload, presentation: titledDownloads ? downloads : nil)
        self.directory = directory; self.downloadDirectory = downloads
        self.payloadDirectory = payload
        self.wifiOnly = wifiOnly
    }

    func close() async {
        transferMonitor?.cancel(); transferMonitor = nil
        networkMonitor?.cancel(); networkMonitor = nil; networkBlocked = nil
        if let streams { await streams.close(); self.streams = nil }
        session = nil
        #if os(iOS)
        await TorrentBackground.shared.finish(activityID, success: false)
        #endif
    }

    func ownsStream(_ url: URL) async -> Bool { await streams?.owns(url) == true }

    func request(_ input: PluginJSON) async throws -> PluginJSON {
        let action = input["action"].string ?? ""
        if action == "pauseAll" { try await pauseAll(); return .null }
        guard ["inspect", "status", "start", "pause", "resume", "remove", "list", "stream"].contains(action)
        else { throw PluginFailure.invalid("不支持的下载操作") }
        if let index = input["index"].integer, index < 0 || index > Int32.max { throw PluginFailure.invalid("无效的 BT 文件") }
        if ["start", "pause", "resume", "remove", "stream"].contains(action) { transferRevision += 1 }
        try await open()
        try syncNetwork()
        if action == "stream" {
            let stream = try await openStream(input)
            monitorTransfers()
            return stream
        }
        if action == "resume", let id = input["id"].string, try await locations.retry(id) {
            return try await locations.decorate(nativeRequest(.object(["action": .string("status"), "id": .string(id)])))
        }
        if action == "remove", let id = input["id"].string {
            _ = try nativeRequest(.object(["action": .string("status"), "id": .string(id)]))
            try await locations.remove(id)
            await streams?.remove(id)
        }
        let value = try nativeRequest(input)
        if action == "remove", let id = input["id"].string { await streams?.remove(id) }
        if ["start", "resume"].contains(action) { await allowBackgroundTransfer(value) }
        if ["start", "resume"].contains(action), let id = value["id"].string { try await locations.bind(id) }
        if ["start", "resume", "list"].contains(action) { monitorTransfers() }
        if case .array(let tasks) = value { var decorated: [PluginJSON] = []; for task in tasks { decorated.append(try await locations.decorate(task)) }; return .array(decorated) }
        return try await locations.decorate(value)
    }

    func restoreTransfers() async throws {
        guard FileManager.default.fileExists(atPath: directory.appendingPathComponent("tasks.json").path) else { return }
        try await open()
        monitorTransfers()
    }

    func setWiFiOnly(_ enabled: Bool) {
        wifiOnly = enabled
        try? syncNetwork()
    }

    func pauseAll() async throws {
        try await open()
        _ = try nativeRequest(.object(["action": .string("pauseAll")]))
        transferRevision += 1
    }

    private func open() async throws {
        guard session == nil else { return }
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        try TorrentStorage.prepare(state: directory, downloads: downloadDirectory)
        if payloadDirectory != downloadDirectory { try TorrentStorage.prepareVisibleTransfers(state: directory, downloads: downloadDirectory) }
        let recovered = try TorrentStorage.recoverRequested(state: directory, downloads: downloadDirectory)
        #if os(iOS)
        if networkMonitor == nil {
            let monitor = NWPathMonitor()
            monitor.pathUpdateHandler = { [weak self] _ in Task { try? await self?.syncNetwork() } }
            networkMonitor = monitor
            monitor.start(queue: DispatchQueue(label: "mb.torrent-network"))
        }
        #endif
        let blocked = wifiOnly && !hasWiFi
        session = try NativeTorrentSession(directory: directory, downloads: payloadDirectory, blocked: blocked)
        networkBlocked = blocked
        if !recovered.isEmpty {
            recoveringDownloads = true
            var results: [PluginJSON] = []
            for id in recovered {
                do {
                    let snapshot = try nativeRequest(.object(["action": .string("recover"), "id": .string(id)]))
                    try await locations.recover(id)
                    results.append(snapshot)
                } catch {
                    results.append(.object(["id": .string(id), "state": .string("error"), "error": .string(error.localizedDescription)]))
                }
            }
            try Data(PluginJSON.array(results).encoded().utf8).write(to: directory.appendingPathComponent("recovery-tasks.json"), options: .atomic)
            try FileManager.default.removeItem(at: directory.appendingPathComponent("recover-downloads.json"))
        }
        try await locations.preserveExisting(try nativeRequest(.object(["action": .string("list")])).array)
    }

    private var hasWiFi: Bool {
        guard let path = networkMonitor?.currentPath else { return false }
        return path.status == .satisfied && path.usesInterfaceType(.wifi)
    }

    private func syncNetwork() throws {
        let blocked = wifiOnly && !hasWiFi
        guard session != nil, blocked != networkBlocked else { return }
        _ = try nativeRequest(.object(["action": .string("network"), "blocked": .bool(blocked)]))
        networkBlocked = blocked
    }

    #if os(iOS)
    func backgroundStatus() async -> ResourceBackgroundDownloadStatus? {
        await TorrentBackground.shared.status(activityID)
    }

    func continueInBackground() async throws -> ResourceBackgroundDownloadStatus? {
        try await open()
        let snapshots = try nativeRequest(.object(["action": .string("list")])).array
        let active = snapshots.filter { Self.isActive($0["state"].string) }
        guard !active.isEmpty else { return nil }
        await TorrentBackground.shared.update(activityID, engine: self, tasks: active, userInitiated: true)
        monitorTransfers()
        return await backgroundStatus()
    }

    func setBackgroundSuspended(_ blocked: Bool, revision: UInt64) -> Bool {
        guard revision > executionRevision, session != nil else { return true }
        executionRevision = revision
        return (try? nativeRequest(.object(["action": .string("execution"), "blocked": .bool(blocked)]))) != nil
    }
    #endif

    private static func isActive(_ state: String?) -> Bool {
        ["metadata", "restoring", "checking", "saving", "downloading", "stalled", "waitingForWiFi", "waitingForApp"].contains(state ?? "")
    }

    // 独立于下载页轮询，继续保存续传数据、复制完成文件，并上报系统任务进度。
    private func monitorTransfers() {
        guard transferMonitor == nil, session != nil else { return }
        transferMonitor = Task { [weak self] in
            while !Task.isCancelled {
                if await self?.pollTransfers() != true { return }
                do { try await Task.sleep(for: .seconds(2)) } catch { return }
            }
        }
    }

    private func pollTransfers() async -> Bool {
        guard let session, !Task.isCancelled else { return false }
        let revision = transferRevision
        // A temporary write or file-provider failure must not end the system's background task.
        guard let snapshots = try? nativeRequest(.object(["action": .string("list")])).array else { return true }
        var active: [PluginJSON] = []
        #if os(iOS)
        var decoratedSnapshots: [PluginJSON] = []
        #endif
        for status in snapshots {
            let decorated = (try? await locations.decorate(status)) ?? status
            if Task.isCancelled || self.session !== session { return false }
            if transferRevision != revision { return true }
            if Self.isActive(decorated["state"].string) { active.append(decorated) }
            #if os(iOS)
            decoratedSnapshots.append(decorated)
            #endif
        }
        if recoveringDownloads {
            if let data = try? Data(PluginJSON.array(snapshots).encoded().utf8) {
                try? data.write(to: directory.appendingPathComponent("recovery-observed.json"), options: .atomic)
            }
            if active.isEmpty { recoveringDownloads = false }
        }
        if active.isEmpty { transferMonitor = nil }
        #if os(iOS)
        await TorrentBackground.shared.update(activityID, engine: self, tasks: active, snapshots: decoratedSnapshots)
        #endif
        return !active.isEmpty
    }

    private func allowBackgroundTransfer(_ snapshot: PluginJSON) async {
        #if os(iOS)
        if Self.isActive(snapshot["state"].string) {
            await TorrentBackground.shared.update(activityID, engine: self, tasks: [snapshot], userInitiated: true)
        }
        #endif
    }

    private func openStream(_ input: PluginJSON) async throws -> PluginJSON {
        guard let id = input["id"].string, let index = input["index"].integer, index >= 0
        else { throw PluginFailure.invalid("无效的 BT 文件") }
        let args: [String: PluginJSON] = ["id": .string(id), "index": .number(Double(index))]
        let info = try nativeRequest(.object(args.merging(["action": .string("streamInfo")]) { _, new in new }))
        guard let relative = info["file"].string, relative.hasPrefix(id + "/"),
              let size = info["size"].integer, size > 0 else { throw PluginFailure.invalid("无效的 BT 文件") }
        if info["start"] == .bool(true) {
            try await locations.bind(id)
            let snapshot = try nativeRequest(.object(args.merging(["action": .string("start")]) { _, new in new }))
            await allowBackgroundTransfer(snapshot)
        }
        if streams == nil {
            let server = try TorrentStreamServer { [weak self] file, offset, limit in
                guard let self else { throw CancellationError() }
                return try await self.readStream(file, offset: offset, limit: limit)
            }
            streams = server
            await server.start()
        }
        guard let streams else { throw CancellationError() }
        let url = try await streams.url(for: .init(id: id, index: index, relative: relative, size: Int64(size)))
        return .object(["url": .string(url.absoluteString)])
    }

    private func readStream(_ file: TorrentStreamServer.File, offset: Int64, limit: Int) throws -> Data {
        let response = try nativeRequest(.object(["action": .string("streamRange"), "id": .string(file.id),
            "index": .number(Double(file.index)), "offset": .number(Double(offset))]))
        guard let length = response["length"].integer, length > 0 else { return Data() }
        let root = payloadDirectory.resolvingSymlinksInPath()
        let path = root.appendingPathComponent(file.relative).resolvingSymlinksInPath()
        guard path.path.hasPrefix(root.path + "/" + file.id + "/"),
              try path.resourceValues(forKeys: [.isRegularFileKey]).isRegularFile == true
        else { throw PluginFailure.invalid("无效的 BT 文件位置") }
        let handle = try FileHandle(forReadingFrom: path)
        defer { try? handle.close() }
        try handle.seek(toOffset: UInt64(offset))
        let count = min(length, limit)
        guard let data = try handle.read(upToCount: count), data.count == count
        else { throw PluginFailure.execution("无法读取已下载分片") }
        return data
    }
    private func nativeRequest(_ input: PluginJSON) throws -> PluginJSON {
        guard let pointer = session?.pointer else { throw PluginFailure.execution("无法初始化 BT 下载组件") }
        let encoded = try input.encoded()
        guard encoded.utf8.count <= 128 * 1_024 else { throw PluginFailure.invalid("BT request exceeds budget") }
        guard let result = encoded.withCString({ mb_torrent_request(pointer, $0) }) else { throw PluginFailure.execution("BT 下载组件无响应") }
        defer { mb_torrent_free(result) }
        let response = try JSONDecoder().decode(PluginJSON.self, from: Data(String(cString: result).utf8))
        if let error = response["error"].string { throw PluginFailure.execution(error) }
        return response["value"]
    }

}

/// Tracks the downloads covered by one system activity across polls of the persistent list.
struct TorrentBackgroundBatch {
    private var states: [String: String] = [:]

    mutating func update(active: [PluginJSON], snapshots: [PluginJSON]? = nil) {
        for task in active {
            if let id = task["id"].string, let state = task["state"].string { states[id] = state }
        }
        guard let snapshots else { return }
        let observed = snapshots.reduce(into: [String: String]()) { states, task in
            if let id = task["id"].string, let state = task["state"].string { states[id] = state }
        }
        for id in states.keys { states[id] = observed[id] ?? "removed" }
    }

    var succeeded: Bool { !states.values.contains { $0 == "error" || $0 == "saveError" } }
    var completedAll: Bool { !states.isEmpty && states.values.allSatisfy { $0 == "complete" } }
}

private final class NativeTorrentSession: @unchecked Sendable {
    let pointer: UnsafeMutableRawPointer
    init(directory: URL, downloads: URL, blocked: Bool) throws {
        let pointer = directory.path.withCString { state in downloads.path.withCString { mb_torrent_open_with_network_gate(state, $0, blocked ? 1 : 0) } }
        guard let value = pointer else { throw PluginFailure.execution("无法初始化 BT 下载组件") }
        self.pointer = value
    }
    deinit { mb_torrent_close(pointer) }
}
