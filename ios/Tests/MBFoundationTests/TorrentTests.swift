import Foundation
import Testing
@testable import MBFoundation

@Test func torrentBackgroundBatchIgnoresHistoricalFailuresAndKeepsCurrentErrors() {
    func task(_ id: String, _ state: String) -> PluginJSON {
        .object(["id": .string(id), "state": .string(state)])
    }
    let history = [task("older-pause", "paused"), task("older-error", "error")]
    var completed = TorrentBackgroundBatch()
    completed.update(active: [task("new", "downloading")])
    completed.update(active: [], snapshots: history + [task("new", "complete")])
    #expect(completed.succeeded && completed.completedAll)

    var interrupted = TorrentBackgroundBatch()
    let first = task("first", "downloading"), second = task("second", "saving")
    interrupted.update(active: [first, second])
    interrupted.update(active: [second], snapshots: history + [task("first", "error"), second])
    interrupted.update(active: [], snapshots: history + [task("first", "error"), task("second", "paused")])
    #expect(!interrupted.succeeded && !interrupted.completedAll)

    var stopped = TorrentBackgroundBatch()
    stopped.update(active: [first, second])
    stopped.update(active: [], snapshots: history + [task("second", "paused")])
    #expect(stopped.succeeded && !stopped.completedAll)
}

@Test func torrentTextPreviewPreservesChineseWhenTheByteLimitSplitsACharacter() {
    let utf8 = Data("中文预览".utf8)
    #expect(decodeResourcePreview(utf8.dropLast(), truncated: true) == "中文预")
    #expect(decodeResourcePreview(Data([0xD6, 0xD0, 0xCE, 0xC4]), truncated: false) == "中文")
    let utf16 = Data([255, 254, 45, 78, 0x3D, 0xD8])
    #expect(decodeResourcePreview(utf16, truncated: true) == "中")
}

@Test func torrentResourceLinksKeepValidHashesAndRejectLocalFiles() {
    #expect(ResourceLink.url("magnet:?xt=urn:btih:" + String(repeating: "a", count: 40)) != nil)
    #expect(ResourceLink.url("magnet:?xt=urn:btih:" + String(repeating: "A", count: 32)) != nil)
    #expect(ResourceLink.url("magnet:?xt=urn:btmh:1220" + String(repeating: "b", count: 64)) != nil)
    #expect(ResourceLink.url("magnet:?xt=urn:btih:invalid") == nil)
    #expect(ResourceLink.url("file:///etc/passwd") == nil)
}

@MainActor @Test func torrentPermissionIsIndependentOfNetworkWildcard() throws {
    let before = try JSONDecoder().decode(PluginManifest.self, from: Data(#"{"id":"test","permissions":{"network":["*"]}}"#.utf8))
    let after = try JSONDecoder().decode(PluginManifest.self, from: Data(#"{"id":"test","permissions":{"network":["*"],"torrent":true}}"#.utf8))
    #expect(PluginModel.needsReview(from: before, to: after))
}

@Test func torrentHostRequiresPermissionAndRunsTheNativeEngine() async throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent("mb-bt-" + UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let code = root.appendingPathComponent("code")
    try FileManager.default.createDirectory(at: code, withIntermediateDirectories: true)
    try "export async function suggest() { return await host.torrent({action:'list'}); }".write(to: code.appendingPathComponent("index.js"), atomically: true, encoding: .utf8)
    for allowed in [false, true] {
        let manifest = try JSONDecoder().decode(PluginManifest.self, from: Data("{\"id\":\"test\",\"permissions\":{\"torrent\":\(allowed)}}".utf8))
        let runtime = try PluginRuntime(directory: code, dataDirectory: root.appendingPathComponent(allowed ? "allowed" : "denied"), manifest: manifest)
        if allowed {
            #expect(try await runtime.invoke("suggest") == .array([]))
            await runtime.retireForDataRestore()
        } else {
            await #expect(throws: PluginFailure.self) { try await runtime.invoke("suggest") }
        }
    }
}

@Test func universalBitTorrentPluginRunsSearchFavoritesAndNativeMetadata() async throws {
    let code = try #require(Bundle.module.url(forResource: "Fixtures/BitTorrentPlugin", withExtension: nil))
    let data = FileManager.default.temporaryDirectory.appendingPathComponent("mb-bt-plugin-" + UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: data) }
    let manifest = try JSONDecoder().decode(PluginManifest.self, from: Data(contentsOf: code.appendingPathComponent("plugin.json")))
    let runtime = try PluginRuntime(directory: code, dataDirectory: data, manifest: manifest)
    let source = PluginSource(manifest: manifest, runtime: runtime)
    let hash = String(repeating: "a", count: 40)
    let result = try await source.search(query: "magnet:?xt=urn:btih:" + hash + "&dn=LocalTest", page: 1)
    #expect(result.tracks.count == 1)
    #expect(result.tracks[0].resourceURL?.scheme == "magnet")
    _ = try await runtime.invoke("like", arguments: .object(["id": .string(hash), "on": .bool(true)]))
    let liked = try await runtime.invoke("liked", arguments: .object(["offset": .number(0)]))
    #expect(liked["tracks"].array.count == 1)
    let state = try await source.resourceAction(id: hash, action: "inspect")
    #expect(state.state == "metadata")
    #expect(state.downloaded == 0)
    #expect(state.transferRequested == false)
    #expect(try await source.resourceLibrary("downloads").downloads?.isEmpty == true)
    #expect(try await source.resourceAction(id: hash, action: "pause").state == "paused")
    let payload = try #require(state.savePath).appending("/preserved.bin")
    try Data("keep this download".utf8).write(to: URL(fileURLWithPath: payload))
    #expect(try await source.resourceAction(id: hash, action: "remove").state == "removed")
    #expect(!FileManager.default.fileExists(atPath: payload))
    #expect(!FileManager.default.fileExists(atPath: try #require(state.savePath)))
    #expect(try await source.resourceLibrary("downloads").downloads?.isEmpty == true)
    await runtime.retireForDataRestore()
}

@Test func torrentNativeEngineKeepsTasksWhenPayloadMovesToPublicDownloads() async throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let state = root.appendingPathComponent("private/torrent"), downloads = root.appendingPathComponent("Documents/Downloads/source")
    let hash = String(repeating: "b", count: 40)
    let legacy = TorrentEngine(directory: state)
    _ = try await legacy.request(.object(["action": .string("start"), "magnet": .string("magnet:?xt=urn:btih:" + hash)]))
    _ = try await legacy.request(.object(["action": .string("pause"), "id": .string(hash)]))
    await legacy.close()
    let payload = state.appendingPathComponent("downloads/" + hash + "/content.bin")
    try Data([7, 8, 9]).write(to: payload)
    let before = try Data(contentsOf: state.appendingPathComponent("tasks.json"))
    let migrated = TorrentEngine(directory: state, downloadDirectory: downloads)
    let list = try await migrated.request(.object(["action": .string("list")]))
    let task = try #require(list.array.first)
    #expect(task["id"].string == hash && task["state"].string == "paused")
    #expect(task["savePath"].string == downloads.appendingPathComponent(hash).path)
    #expect(try Data(contentsOf: downloads.appendingPathComponent(hash + "/content.bin")) == Data([7, 8, 9]))
    #expect(try Data(contentsOf: state.appendingPathComponent("tasks.json")) == before)
    await migrated.close()
}

@Test func torrentRestoresCompletedFilesWithoutPeersAndKeepsInfoInResume() async throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent("bt-recovery-" + UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let hash = "3aa1809532a83cdf644795b16a4c760b5320011b", payload = Data("recovery fixture payload\n".utf8)
    let destination = root.appendingPathComponent("downloads/" + hash)
    try fm.createDirectory(at: destination, withIntermediateDirectories: true)
    try payload.write(to: destination.appendingPathComponent("fixture.bin"))
    try #require(Data(base64Encoded: "ZDQ6aW5mb2Q2Omxlbmd0aGkyNWU0Om5hbWUxMTpmaXh0dXJlLmJpbjEyOnBpZWNlIGxlbmd0aGkxNjM4NGU2OnBpZWNlczIwOme4P8p78e5zSkegHWQO5857URNLZWU=")).write(to: root.appendingPathComponent(hash + ".torrent"))
    try Data("[{\"magnet\":\"magnet:?xt=urn:btih:3aa1809532a83cdf644795b16a4c760b5320011b\",\"downloading\":true,\"paused\":false}]".utf8).write(to: root.appendingPathComponent("tasks.json"))
    for pass in 0..<2 {
        let engine = TorrentEngine(directory: root)
        var task = PluginJSON.null
        for _ in 0..<100 {
            task = try #require(try await engine.request(.object(["action": .string("list")])).array.first)
            if task["state"].string == "complete" { break }
            try await Task.sleep(for: .milliseconds(50))
        }
        #expect(task["state"].string == "complete")
        #expect(task["files"].array.count == 1)
        #expect(task["downloaded"] == .number(Double(payload.count)))
        #expect(try Data(contentsOf: destination.appendingPathComponent("fixture.bin")) == payload)
        let stream = try await engine.request(.object(["action": .string("stream"), "id": .string(hash), "index": .number(0)]))
        let url = try #require(stream["url"].string.flatMap(URL.init(string:)))
        #expect(await engine.ownsStream(url))
        var request = URLRequest(url: url)
        request.setValue("bytes=3-11", forHTTPHeaderField: "Range")
        let (bytes, response) = try await URLSession.shared.data(for: request)
        #expect((response as? HTTPURLResponse)?.statusCode == 206)
        #expect(bytes == payload.subdata(in: 3..<12))
        await engine.close()
        #expect(!(await engine.ownsStream(url)))
        #expect(fm.fileExists(atPath: root.appendingPathComponent(hash + ".resume").path))
        if pass == 0 { try fm.removeItem(at: root.appendingPathComponent(hash + ".torrent")) }
    }
}
