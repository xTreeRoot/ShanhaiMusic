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
    #expect(folder.lastPathComponent == "fixture")
    #expect(try Data(contentsOf: folder.appendingPathComponent("fixture.bin")) == payload)
    #expect(!fm.fileExists(atPath: storage.path))
    let hidden = state.appendingPathComponent("downloads/下载中/\(hash)/fixture.bin")
    #expect(try Data(contentsOf: hidden) == payload)
    let hiddenAttributes = try fm.attributesOfItem(atPath: hidden.path)
    let visibleAttributes = try fm.attributesOfItem(atPath: folder.appendingPathComponent("fixture.bin").path)
    #expect(hiddenAttributes[.systemFileNumber] as? NSNumber == visibleAttributes[.systemFileNumber] as? NSNumber)
    let previousExport = root.appendingPathComponent("previous-export")
    try fm.moveItem(at: folder, to: previousExport)
    try await engine.locations.recover(hash)
    for _ in 0..<120 {
        _ = try await engine.request(.object(["action": .string("list")]))
        if await engine.locations.exportedFolder(hash) != nil { break }
        try await Task.sleep(for: .milliseconds(20))
    }
    #expect(await engine.locations.exportedFolder(hash) == folder)
    _ = try await engine.request(.object(["action": .string("remove"), "id": .string(hash)]))
    #expect(!fm.fileExists(atPath: folder.path))
    #expect(!fm.fileExists(atPath: hidden.deletingLastPathComponent().path))
    #expect(try await engine.request(.object(["action": .string("list")])) == .array([]))
    #expect(try Data(contentsOf: previousExport.appendingPathComponent("fixture.bin")) == payload)
    await engine.close()
}

@Test func resourceDownloadRemovalPreservesUnrelatedFilesAndRejectsReplacedFolders() async throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent("delete-export-" + UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let downloads = root.appendingPathComponent("downloads"), chosen = root.appendingPathComponent("chosen")
    let source = downloads.appendingPathComponent("task/payload.bin")
    try fm.createDirectory(at: source.deletingLastPathComponent(), withIntermediateDirectories: true)
    try fm.createDirectory(at: chosen, withIntermediateDirectories: true)
    try Data([1, 2, 3]).write(to: source)
    try Data([9]).write(to: chosen.appendingPathComponent("unrelated.txt"))
    let locations = ResourceDownloadLocation(directory: root.appendingPathComponent("state"), downloads: downloads)
    try await locations.select(chosen); try await locations.bind("task")
    let snapshot: PluginJSON = .object(["id": .string("task"), "state": .string("complete"), "name": .string("collection"), "files": .array([.object(["name": .string("payload.bin"), "path": .string(source.path), "size": .number(3)])])])
    for _ in 0..<200 {
        let result = try await locations.decorate(snapshot)
        if result["savedFolderURL"].string != nil { break }
        try await Task.sleep(for: .milliseconds(10))
    }
    let folder = try #require(await locations.exportedFolder("task"))
    let marker = folder.appendingPathComponent(".shanhai-export")
    let token = try Data(contentsOf: marker)
    try Data("not this task".utf8).write(to: marker)
    await #expect(throws: (any Error).self) { try await locations.remove("task") }
    #expect(fm.fileExists(atPath: folder.path))
    try token.write(to: marker)
    try await locations.remove("task")
    #expect(!fm.fileExists(atPath: folder.path))
    #expect(try Data(contentsOf: chosen.appendingPathComponent("unrelated.txt")) == Data([9]))
    #expect(try Data(contentsOf: source) == Data([1, 2, 3]))
    #expect(await locations.exportedFolder("task") == nil)
}

@Test func resourceDownloadRemovalCancelsExportAndDoesNotRecreateFiles() async throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent("cancel-export-" + UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let downloads = root.appendingPathComponent("downloads"), source = downloads.appendingPathComponent("task/movie.mp4")
    let visible = root.appendingPathComponent("visible")
    try fm.createDirectory(at: source.deletingLastPathComponent(), withIntermediateDirectories: true)
    try fm.createDirectory(at: visible, withIntermediateDirectories: true)
    try Data([1, 2, 3]).write(to: source)
    let locations = ResourceDownloadLocation(directory: root.appendingPathComponent("state"), downloads: downloads, presentation: visible)
    try await locations.bind("task")
    let snapshot: PluginJSON = .object(["id": .string("task"), "state": .string("complete"), "name": .string("movie.mp4"), "files": .array([.object(["name": .string("movie.mp4"), "path": .string(source.path), "size": .number(3)])])])
    _ = try await locations.decorate(snapshot)
    try await locations.remove("task")
    _ = try await locations.decorate(snapshot)
    #expect(try fm.contentsOfDirectory(atPath: visible.path).isEmpty)
    #expect(try Data(contentsOf: source) == Data([1, 2, 3]))
    #expect(await locations.exportedFolder("task") == nil)
}

@Test func resourceDownloadRemovalIncludesEarlierFileSelections() async throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent("selection-exports-" + UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let downloads = root.appendingPathComponent("downloads"), visible = root.appendingPathComponent("visible")
    try fm.createDirectory(at: downloads.appendingPathComponent("task"), withIntermediateDirectories: true)
    try fm.createDirectory(at: visible, withIntermediateDirectories: true)
    let locations = ResourceDownloadLocation(directory: root.appendingPathComponent("state"), downloads: downloads, presentation: visible)
    try await locations.bind("task")
    var folders: [URL] = []
    for index in 0..<2 {
        let name = "file-\(index).bin", source = downloads.appendingPathComponent("task/" + name)
        try Data([UInt8(index)]).write(to: source)
        let snapshot: PluginJSON = .object(["id": .string("task"), "name": .string("collection"), "state": .string("complete"), "selection": .array([.number(Double(index))]), "files": .array([.object(["index": .number(Double(index)), "name": .string(name), "path": .string(source.path), "size": .number(1), "selected": .bool(true)])])])
        for _ in 0..<200 {
            let value = try await locations.decorate(snapshot)
            if let text = value["savedFolderURL"].string, let folder = URL(string: text) { folders.append(folder); break }
            try await Task.sleep(for: .milliseconds(10))
        }
    }
    #expect(folders.count == 2 && Set(folders).count == 2)
    try await locations.remove("task")
    #expect(folders.allSatisfy { !fm.fileExists(atPath: $0.path) })
    #expect(try fm.contentsOfDirectory(atPath: visible.path).isEmpty)
}

@Test func resourceDownloadRemovalAcceptsCurrentOwnershipWhenRecoveredTitlePathIsReused() async throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent("reused-export-" + UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let state = root.appendingPathComponent("state"), visible = root.appendingPathComponent("downloads")
    let downloads = visible.appendingPathComponent("下载中"), source = downloads.appendingPathComponent("task/movie.mp4")
    try fm.createDirectory(at: source.deletingLastPathComponent(), withIntermediateDirectories: true)
    try Data([1, 2, 3]).write(to: source)
    let snapshot: PluginJSON = .object(["id": .string("task"), "state": .string("complete"), "name": .string("collection"), "files": .array([.object(["name": .string("movie.mp4"), "path": .string(source.path), "size": .number(3)])])])
    let locations = ResourceDownloadLocation(directory: state, downloads: downloads, presentation: visible)
    try await locations.bind("task")
    for _ in 0..<200 {
        let result = try await locations.decorate(snapshot)
        if result["savedFolderURL"].string != nil { break }
        try await Task.sleep(for: .milliseconds(10))
    }
    let previous = try #require(await locations.exportedFolder("task"))
    let retained = root.appendingPathComponent("previous-export")
    try fm.moveItem(at: previous, to: retained)
    let recovered = ResourceDownloadLocation(directory: state, downloads: downloads, presentation: visible)
    try await recovered.recover("task")
    for _ in 0..<200 {
        let result = try await recovered.decorate(snapshot)
        if result["savedFolderURL"].string != nil { break }
        try await Task.sleep(for: .milliseconds(10))
    }
    let current = try #require(await recovered.exportedFolder("task"))
    #expect(current == previous)
    try await recovered.remove("task")
    #expect(!fm.fileExists(atPath: current.path))
    #expect(try Data(contentsOf: retained.appendingPathComponent("movie.mp4")) == Data([1, 2, 3]))
    #expect(try Data(contentsOf: source) == Data([1, 2, 3]))
    #expect(await recovered.exportedFolder("task") == nil)
}
