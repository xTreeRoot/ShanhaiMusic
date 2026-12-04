import Foundation
import Testing
@testable import MBFoundation

@Test func resourceDownloadLocationExportsVerifiedFilesAndKeepsOldBindings() async throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent("save-location-" + UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let state = root.appendingPathComponent("state"), chosen = root.appendingPathComponent("chosen"), downloads = root.appendingPathComponent("downloads")
    let source = downloads.appendingPathComponent("new/payload.bin")
    try fm.createDirectory(at: chosen, withIntermediateDirectories: true)
    try fm.createDirectory(at: source.deletingLastPathComponent(), withIntermediateDirectories: true)
    let payload = Data((0..<1_100_000).map { UInt8($0 % 251) }); try payload.write(to: source)
    try Data("keep".utf8).write(to: chosen.appendingPathComponent("existing.txt"))
    let locations = ResourceDownloadLocation(directory: state, downloads: downloads)
    try await locations.bind("old")
    try await locations.select(chosen)
    try await locations.bind("new")
    try fm.createDirectory(at: chosen.appendingPathComponent("bundle"), withIntermediateDirectories: true)
    let snapshot: PluginJSON = .object(["id": .string("new"), "state": .string("complete"), "name": .string("bundle"), "files": .array([.object(["name": .string("bundle/payload.bin"), "path": .string(source.path), "size": .number(Double(payload.count))])])])
    var result = try await locations.decorate(snapshot)
    #expect(result["state"] == .string("saving"))
    for _ in 0..<200 {
        try await Task.sleep(for: .milliseconds(10)); result = try await locations.decorate(snapshot)
        if result["savedFolderURL"].string != nil { break }
    }
    let folder = try #require(await locations.exportedFolder("new"))
    #expect(folder.lastPathComponent == "bundle (2)")
    #expect(try Data(contentsOf: folder.appendingPathComponent("payload.bin")) == payload)
    #expect(try Data(contentsOf: chosen.appendingPathComponent("existing.txt")) == Data("keep".utf8))
    #expect(await locations.exportedFolder("old") == nil)
    try await locations.select(nil)
    let restored = ResourceDownloadLocation(directory: state, downloads: downloads)
    #expect(await restored.name() == "山海 / Downloads")
    #expect(await restored.exportedFolder("new") == folder)
    #expect(try Data(contentsOf: source) == payload)
    try fm.removeItem(at: folder)
    let unavailable = try await restored.decorate(snapshot)
    #expect(unavailable["state"] == .string("complete"))
    #expect(unavailable["savedFolderURL"] == .null)
}

@Test func resourceDownloadLocationReportsFailureWithoutLosingTheDownloadAndCanRetry() async throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent("save-retry-" + UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let chosen = root.appendingPathComponent("chosen"), downloads = root.appendingPathComponent("downloads")
    let source = downloads.appendingPathComponent("task/payload.bin")
    try fm.createDirectory(at: source.deletingLastPathComponent(), withIntermediateDirectories: true)
    try fm.createDirectory(at: chosen, withIntermediateDirectories: true); try Data([1, 2, 3]).write(to: source)
    let locations = ResourceDownloadLocation(directory: root.appendingPathComponent("state"), downloads: downloads)
    try await locations.select(chosen); try await locations.bind("task"); try fm.removeItem(at: chosen)
    let snapshot: PluginJSON = .object(["id": .string("task"), "state": .string("complete"), "files": .array([.object(["name": .string("payload.bin"), "path": .string(source.path), "size": .number(3)])])])
    var result = try await locations.decorate(snapshot)
    for _ in 0..<100 {
        try await Task.sleep(for: .milliseconds(10)); result = try await locations.decorate(snapshot)
        if result["state"] == .string("saveError") { break }
    }
    #expect(result["state"] == .string("saveError"))
    #expect(try Data(contentsOf: source) == Data([1, 2, 3]))
    try fm.createDirectory(at: chosen, withIntermediateDirectories: true)
    #expect(try await locations.retry("task"))
    for _ in 0..<100 {
        result = try await locations.decorate(snapshot)
        if result["savedFolderURL"].string != nil { break }; try await Task.sleep(for: .milliseconds(10))
    }
    #expect(result["savedFolderURL"].string != nil)
}

@Test func resourceDownloadLocationCompletesWithoutPollingTheDownloadsPage() async throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent("bk-export-" + UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let hash = "3aa1809532a83cdf644795b16a4c760b5320011b"
    let state = root.appendingPathComponent("state")
    let storage = state.appendingPathComponent("downloads/" + hash)
    let payload = Data("recovery fixture payload\n".utf8)
    try fm.createDirectory(at: storage, withIntermediateDirectories: true)
    try payload.write(to: storage.appendingPathComponent("fixture.bin"))
    try #require(Data(base64Encoded: "ZDQ6aW5mb2Q2Omxlbmd0aGkyNWU0Om5hbWUxMTpmaXh0dXJlLmJpbjEyOnBpZWNlIGxlbmd0aGkxNjM4NGU2OnBpZWNlczIwOme4P8p78e5zSkegHWQO5857URNLZWU=")).write(to: state.appendingPathComponent(hash + ".torrent"))
    try Data("[{\"magnet\":\"magnet:?xt=urn:btih:\(hash)\",\"downloading\":true,\"paused\":false}]".utf8)
        .write(to: state.appendingPathComponent("tasks.json"))
    let engine = TorrentEngine(directory: state, downloadDirectory: state.appendingPathComponent("downloads"), titledDownloads: true)
    try await engine.locations.bind(hash)
    _ = try await engine.request(.object(["action": .string("list")]))
    for _ in 0..<120 {
        if await engine.locations.exportedFolder(hash) != nil { break }
        try await Task.sleep(for: .milliseconds(50))
    }
    let folder = try #require(await engine.locations.exportedFolder(hash))
    #expect(folder.lastPathComponent == "fixture.bin")
    #expect(try Data(contentsOf: folder.appendingPathComponent("fixture.bin")) == payload)
    #expect(!fm.fileExists(atPath: storage.path))
    let hidden = state.appendingPathComponent("downloads/.transfers/\(hash)/fixture.bin")
    #expect(try Data(contentsOf: hidden) == payload)
    await engine.close()
}
