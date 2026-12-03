import Foundation
import MBBTNative

/// 每个插件拥有独立的原生会话和目录；网络等待由 libtorrent 自身处理。
actor TorrentEngine {
    private var session: NativeTorrentSession?
    private let directory: URL
    private let downloadDirectory: URL
    init(directory: URL, downloadDirectory: URL? = nil) {
        self.directory = directory; self.downloadDirectory = downloadDirectory ?? directory.appendingPathComponent("downloads", isDirectory: true)
    }

    func close() { session = nil }

    func request(_ input: PluginJSON) throws -> PluginJSON {
        if session == nil {
            try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
            try TorrentStorage.prepare(state: directory, downloads: downloadDirectory)
            session = try NativeTorrentSession(directory: directory, downloads: downloadDirectory)
        }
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
