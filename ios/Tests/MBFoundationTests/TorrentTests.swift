import Foundation
import Testing
@testable import MBFoundation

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
    #expect(try await source.resourceAction(id: hash, action: "pause").state == "paused")
    let payload = try #require(state.savePath).appending("/preserved.bin")
    try Data("keep this download".utf8).write(to: URL(fileURLWithPath: payload))
    #expect(try await source.resourceAction(id: hash, action: "remove").state == "removed")
    #expect(try Data(contentsOf: URL(fileURLWithPath: payload)) == Data("keep this download".utf8))
    #expect(try await source.resourceLibrary("downloads").downloads?.isEmpty == true)
    await runtime.retireForDataRestore()
}

@Test func torrentNativeEngineKeepsTasksWhenPayloadMovesToPublicDownloads() async throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let state = root.appendingPathComponent("private/torrent"), downloads = root.appendingPathComponent("Documents/Downloads/source")
    let hash = String(repeating: "b", count: 40)
    let legacy = TorrentEngine(directory: state)
    _ = try await legacy.request(.object(["action": .string("inspect"), "magnet": .string("magnet:?xt=urn:btih:" + hash)]))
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
