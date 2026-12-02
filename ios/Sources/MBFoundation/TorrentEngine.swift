import Foundation
import MBBTNative

/// 每个插件拥有独立的原生会话和目录；网络等待由 libtorrent 自身处理。
actor TorrentEngine {
    private var session: NativeTorrentSession?
    private let directory: URL
    init(directory: URL) { self.directory = directory }

    func close() { session = nil }

    func request(_ input: PluginJSON) throws -> PluginJSON {
        if session == nil {
            try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
            session = try NativeTorrentSession(directory: directory)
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
    init(directory: URL) throws {
        guard let value = directory.path.withCString({ mb_torrent_open($0) }) else { throw PluginFailure.execution("无法初始化 BT 下载组件") }
        pointer = value
    }
    deinit { mb_torrent_close(pointer) }
}
