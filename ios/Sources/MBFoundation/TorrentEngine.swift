import Foundation
import MBBTNative

/// 每个插件拥有独立的原生会话和目录；网络等待由 libtorrent 自身处理。
actor TorrentEngine {
    private var session: NativeTorrentSession?
    private var streams: TorrentStreamServer?
    private var exportMonitor: Task<Void, Never>?
    private let directory: URL
    private let downloadDirectory: URL
    let locations: ResourceDownloadLocation
    init(directory: URL, downloadDirectory: URL? = nil) {
        let downloads = downloadDirectory ?? directory.appendingPathComponent("downloads", isDirectory: true)
        locations = ResourceDownloadLocation(directory: directory, downloads: downloads)
        self.directory = directory; self.downloadDirectory = downloads
    }

    func close() async {
        exportMonitor?.cancel(); exportMonitor = nil
        if let streams { await streams.close(); self.streams = nil }
        session = nil
    }

    func ownsStream(_ url: URL) async -> Bool { await streams?.owns(url) == true }

    func request(_ input: PluginJSON) async throws -> PluginJSON {
        let action = input["action"].string ?? ""
        guard ["inspect", "status", "start", "pause", "resume", "remove", "list", "stream"].contains(action)
        else { throw PluginFailure.invalid("不支持的下载操作") }
        if session == nil {
            try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
            try TorrentStorage.prepare(state: directory, downloads: downloadDirectory)
            session = try NativeTorrentSession(directory: directory, downloads: downloadDirectory)
            try await locations.preserveExisting(try nativeRequest(.object(["action": .string("list")])).array)
        }
        if action == "stream" {
            let stream = try await openStream(input)
            await monitorExportsIfNeeded()
            return stream
        }
        if action == "resume", let id = input["id"].string, try await locations.retry(id) {
            return try await locations.decorate(nativeRequest(.object(["action": .string("status"), "id": .string(id)])))
        }
        let value = try nativeRequest(input)
        if action == "remove", let id = input["id"].string { await streams?.remove(id) }
        if ["start", "resume"].contains(action), let id = value["id"].string { try await locations.bind(id) }
        await monitorExportsIfNeeded()
        if case .array(let tasks) = value { var decorated: [PluginJSON] = []; for task in tasks { decorated.append(try await locations.decorate(task)) }; return .array(decorated) }
        return try await locations.decorate(value)
    }

    // 保存由引擎继续跟进，离开下载页也能在系统允许运行时完成复制。
    private func monitorExportsIfNeeded() async {
        guard exportMonitor == nil, !(await locations.pendingExports()).isEmpty,
              exportMonitor == nil, session != nil else { return }
        exportMonitor = Task { [weak self] in
            while !Task.isCancelled {
                do { try await Task.sleep(for: .seconds(2)) } catch { return }
                if await self?.pollExports() != true { return }
            }
        }
    }

    private func pollExports() async -> Bool {
        let pending = await locations.pendingExports()
        guard !Task.isCancelled else { return false }
        var waiting = false
        for id in pending {
            guard let status = try? nativeRequest(.object(["action": .string("status"), "id": .string(id)])) else { continue }
            if status["state"] == .string("complete") { _ = try? await locations.decorate(status) }
            else if ["metadata", "restoring", "checking", "downloading"].contains(status["state"].string ?? "") { waiting = true }
            if Task.isCancelled { return false }
        }
        if !waiting { exportMonitor = nil }
        return waiting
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
            _ = try nativeRequest(.object(["action": .string("start"), "id": .string(id)]))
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
        let root = downloadDirectory.resolvingSymlinksInPath()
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

private final class NativeTorrentSession: @unchecked Sendable {
    let pointer: UnsafeMutableRawPointer
    init(directory: URL, downloads: URL) throws {
        let pointer = directory.path.withCString { state in downloads.path.withCString { mb_torrent_open_with_downloads(state, $0) } }
        guard let value = pointer else { throw PluginFailure.execution("无法初始化 BT 下载组件") }
        self.pointer = value
    }
    deinit { mb_torrent_close(pointer) }
}
