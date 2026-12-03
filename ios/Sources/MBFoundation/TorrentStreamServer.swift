import Foundation
import Network
import UniformTypeIdentifiers

/// 本机播放器用 HTTP Range 读取已校验分片，随机地址不包含资源名。
actor TorrentStreamServer {
    struct File: Equatable, Sendable {
        let id: String
        let index: Int
        let relative: String
        let size: Int64
    }

    private let listener: NWListener
    private let queue = DispatchQueue(label: "com.xtreeroot.mb.torrent-stream")
    private let read: @Sendable (File, Int64, Int) async throws -> Data
    private var files: [String: File] = [:]
    private var connections: [UUID: NWConnection] = [:]
    private var failure: NWError?
    private var closed = false

    init(read: @escaping @Sendable (File, Int64, Int) async throws -> Data) throws {
        self.read = read
        let parameters = NWParameters.tcp
        parameters.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: .any)
        listener = try NWListener(using: parameters)
    }

    func start() {
        listener.stateUpdateHandler = { [weak self] state in
            if case .failed(let error) = state { Task { await self?.failed(error) } }
        }
        listener.newConnectionHandler = { [weak self] connection in
            guard let self else { connection.cancel(); return }
            Task { await self.accept(connection) }
        }
        listener.start(queue: queue)
    }

    private func failed(_ error: NWError) { failure = error }

    func url(for file: File) async throws -> URL {
        for _ in 0..<100 {
            if let failure { throw failure }
            if closed { throw CancellationError() }
            if let port = listener.port, port.rawValue > 0 {
                if let path = files.first(where: { $0.value == file })?.key {
                    return address(path, port: port)
                }
                if files.count >= 128, let oldest = files.keys.first { files.removeValue(forKey: oldest) }
                let ext = URL(fileURLWithPath: file.relative).pathExtension.lowercased()
                let suffix = ext.range(of: "^[a-z0-9]{1,8}$", options: .regularExpression) == nil ? "" : "." + ext
                let path = "/_mbbt/" + UUID().uuidString + "/media" + suffix
                files[path] = file
                return address(path, port: port)
            }
            try await Task.sleep(for: .milliseconds(20))
        }
        throw PluginFailure.execution("无法启动 BT 播放服务")
    }

    private func address(_ path: String, port: NWEndpoint.Port) -> URL {
        URL(string: "http://127.0.0.1:\(port.rawValue)\(path)")!
    }

    func owns(_ url: URL) -> Bool {
        url.scheme == "http" && url.host == "127.0.0.1" && url.port == listener.port.map { Int($0.rawValue) }
            && url.user == nil && url.query == nil && url.fragment == nil && files[url.path] != nil
    }

    func remove(_ id: String) { files = files.filter { $0.value.id != id } }

    func close() {
        closed = true
        listener.cancel()
        connections.values.forEach { $0.cancel() }
        connections.removeAll()
        files.removeAll()
    }

    private func accept(_ connection: NWConnection) {
        guard !closed, connections.count < 8 else { connection.cancel(); return }
        let id = UUID()
        connections[id] = connection
        connection.start(queue: queue)
        Task {
            defer { connection.cancel(); connections.removeValue(forKey: id) }
            try? await serve(connection)
        }
    }

    private func serve(_ connection: NWConnection) async throws {
        let watchdog = Task {
            try await Task.sleep(for: .seconds(5))
            connection.cancel()
        }
        let head: String
        do { head = try await Self.requestHeader(connection) }
        catch { watchdog.cancel(); throw error }
        watchdog.cancel()
        let lines = head.components(separatedBy: "\r\n")
        let request = lines.first?.split(separator: " ") ?? []
        guard request.count == 3, let file = files[String(request[1])] else {
            try await Self.headers(connection, "404 Not Found"); return
        }
        guard request[0] == "GET" || request[0] == "HEAD" else {
            try await Self.headers(connection, "405 Method Not Allowed", ["Allow: GET, HEAD"]); return
        }
        let ranges = lines.dropFirst().filter { $0.lowercased().hasPrefix("range:") }
        let value = ranges.first.map { $0.dropFirst("range:".count).trimmingCharacters(in: .whitespaces) }
        guard ranges.count <= 1, let bounds = Self.bounds(value, size: file.size) else {
            try await Self.headers(connection, "416 Range Not Satisfiable", ["Content-Range: bytes */\(file.size)"]); return
        }
        // 在发送成功响应前等首个分片，缺少可用节点时播放器能收到明确的失败。
        var offset = bounds.lowerBound
        let first: Data
        if request[0] == "GET" {
            do { first = try await next(file, at: offset, end: bounds.upperBound) }
            catch { try await Self.headers(connection, "503 Service Unavailable"); return }
        } else { first = Data() }
        let ext = URL(fileURLWithPath: file.relative).pathExtension
        let mime = UTType(filenameExtension: ext)?.preferredMIMEType ?? "application/octet-stream"
        var headers = ["Accept-Ranges: bytes", "Content-Type: \(mime)", "Content-Length: \(bounds.upperBound - bounds.lowerBound)"]
        if value != nil { headers.append("Content-Range: bytes \(bounds.lowerBound)-\(bounds.upperBound - 1)/\(file.size)") }
        try await Self.headers(connection, value == nil ? "200 OK" : "206 Partial Content", headers)
        guard request[0] == "GET" else { return }
        try await Self.send(connection, first)
        offset += Int64(first.count)
        while offset < bounds.upperBound, files[String(request[1])] == file {
            let chunk = try await next(file, at: offset, end: bounds.upperBound)
            try await Self.send(connection, chunk)
            offset += Int64(chunk.count)
        }
    }

    private func next(_ file: File, at offset: Int64, end: Int64) async throws -> Data {
        let deadline = ContinuousClock.now + .seconds(25)
        while !closed && ContinuousClock.now < deadline {
            let data = try await read(file, offset, Int(min(256 * 1024, end - offset)))
            if !data.isEmpty { return data }
            try await Task.sleep(for: .milliseconds(120))
        }
        throw PluginFailure.execution("暂时没有可用的 BT 分片")
    }

    static func bounds(_ value: String?, size: Int64) -> Range<Int64>? {
        guard size > 0 else { return nil }
        guard let value else { return 0..<size }
        guard value.hasPrefix("bytes=") else { return nil }
        let pair = value.dropFirst(6).split(separator: "-", omittingEmptySubsequences: false)
        guard pair.count == 2 else { return nil }
        if pair[0].isEmpty {
            guard let suffix = Int64(pair[1]), suffix > 0 else { return nil }
            return max(0, size - suffix)..<size
        }
        guard let start = Int64(pair[0]), start >= 0, start < size else { return nil }
        if pair[1].isEmpty { return start..<size }
        guard let end = Int64(pair[1]), end >= start else { return nil }
        return start..<(min(size - 1, end) + 1)
    }

    private static func requestHeader(_ connection: NWConnection) async throws -> String {
        let separator = Data("\r\n\r\n".utf8)
        var data = Data()
        while data.count < 8192 {
            let chunk: Data = try await withCheckedThrowingContinuation { continuation in
                connection.receive(minimumIncompleteLength: 1, maximumLength: 2048) { data, _, _, error in
                    if let error { continuation.resume(throwing: error) }
                    else { continuation.resume(returning: data ?? Data()) }
                }
            }
            guard !chunk.isEmpty else { break }
            data.append(chunk)
            if let end = data.range(of: separator), end.upperBound <= 8192 {
                return String(decoding: data[..<end.lowerBound], as: UTF8.self)
            }
        }
        throw PluginFailure.invalid("Invalid HTTP request")
    }

    private static func headers(_ connection: NWConnection, _ status: String, _ lines: [String] = ["Content-Length: 0"]) async throws {
        try await send(connection, Data((["HTTP/1.1 " + status, "Connection: close", "Cache-Control: no-store"] + lines + ["", ""]).joined(separator: "\r\n").utf8))
    }

    private static func send(_ connection: NWConnection, _ data: Data) async throws {
        let watchdog = Task {
            try await Task.sleep(for: .seconds(25))
            connection.cancel()
        }
        defer { watchdog.cancel() }
        try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<Void, any Error>) in
            connection.send(content: data, completion: .contentProcessed { error in
                if let error { continuation.resume(throwing: error) } else { continuation.resume() }
            })
        }
    }
}
