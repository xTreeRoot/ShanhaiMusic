import Foundation
@testable import MBFoundation
import Testing

@Test func torrentPayloadMovesToDocumentsWithoutMovingPrivateState() throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let state = root.appendingPathComponent("private/torrent"), downloads = root.appendingPathComponent("Documents/Downloads/source")
    let legacy = state.appendingPathComponent("downloads/task/collection")
    try fm.createDirectory(at: legacy, withIntermediateDirectories: true)
    let bytes = Data([0, 1, 2, 3, 255]); try bytes.write(to: legacy.appendingPathComponent("clip.mp4"))
    try Data("private resume".utf8).write(to: state.appendingPathComponent("task.resume"))
    try TorrentStorage.prepare(state: state, downloads: downloads)
    #expect(try Data(contentsOf: downloads.appendingPathComponent("task/collection/clip.mp4")) == bytes)
    #expect(fm.fileExists(atPath: state.appendingPathComponent("task.resume").path))
    #expect(!fm.fileExists(atPath: state.appendingPathComponent("downloads").path))
    try TorrentStorage.prepare(state: state, downloads: downloads)
    try TorrentStorage.prepareRestore(state: state, downloads: downloads)
    #expect(try Data(contentsOf: legacy.appendingPathComponent("clip.mp4")) == bytes)
    try TorrentStorage.prepare(state: state, downloads: downloads)
    #expect(try Data(contentsOf: downloads.appendingPathComponent("task/collection/clip.mp4")) == bytes)
}

@Test func torrentMigrationRefusesToOverwriteExistingFiles() throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let state = root.appendingPathComponent("state"), downloads = root.appendingPathComponent("documents")
    try fm.createDirectory(at: state.appendingPathComponent("downloads"), withIntermediateDirectories: true)
    try fm.createDirectory(at: downloads, withIntermediateDirectories: true)
    try Data([1]).write(to: state.appendingPathComponent("downloads/old")); try Data([2]).write(to: downloads.appendingPathComponent("new"))
    #expect(throws: (any Error).self) { try TorrentStorage.prepare(state: state, downloads: downloads) }
    #expect(try Data(contentsOf: state.appendingPathComponent("downloads/old")) == Data([1]))
    #expect(try Data(contentsOf: downloads.appendingPathComponent("new")) == Data([2]))
}

@Test func torrentRecoveryMovesLocalFilesAndKeepsConflicts() throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent("recover-trash-" + UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let state = root.appendingPathComponent("state"), documents = root.appendingPathComponent("Documents")
    let downloads = documents.appendingPathComponent("Downloads/source"), hash = String(repeating: "a", count: 40)
    let relative = ".Trash/source 2/.transfers/" + hash
    let old = documents.appendingPathComponent(relative), target = downloads.appendingPathComponent("下载中/" + hash)
    try fm.createDirectory(at: old, withIntermediateDirectories: true)
    try fm.createDirectory(at: target, withIntermediateDirectories: true)
    try fm.createDirectory(at: state, withIntermediateDirectories: true)
    try Data([1]).write(to: old.appendingPathComponent("conflict.bin"))
    try Data([2]).write(to: target.appendingPathComponent("conflict.bin"))
    try Data([3]).write(to: old.appendingPathComponent("restored.bin"))
    let file = state.appendingPathComponent("recover-downloads.json")
    try JSONEncoder().encode([relative]).write(to: file)
    #expect(try TorrentStorage.recoverRequested(state: state, downloads: downloads) == [hash])
    #expect(try Data(contentsOf: target.appendingPathComponent("restored.bin")) == Data([3]))
    #expect(try Data(contentsOf: target.appendingPathComponent("conflict.bin")) == Data([2]))
    #expect(!fm.fileExists(atPath: old.path))
    let conflicts = try fm.contentsOfDirectory(at: target.appendingPathComponent("恢复冲突文件"), includingPropertiesForKeys: nil)
    #expect(conflicts.count == 1)
    #expect(try Data(contentsOf: conflicts[0].appendingPathComponent("conflict.bin")) == Data([1]))
    #expect(try TorrentStorage.recoverRequested(state: state, downloads: downloads) == [hash])
    try JSONEncoder().encode([".Trash/../.transfers/" + hash]).write(to: file)
    #expect(throws: (any Error).self) { try TorrentStorage.recoverRequested(state: state, downloads: downloads) }
}

@Test func torrentRecoveryRebuildsDownloadTasksWithoutDownloading() async throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent("recover-task-" + UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let hash = "3aa1809532a83cdf644795b16a4c760b5320011b", payload = Data("recovery fixture payload\n".utf8)
    let documents = root.appendingPathComponent("Documents"), state = root.appendingPathComponent("state")
    let relative = ".Trash/source/.transfers/" + hash, old = documents.appendingPathComponent(relative)
    try fm.createDirectory(at: old, withIntermediateDirectories: true)
    try fm.createDirectory(at: state, withIntermediateDirectories: true)
    try payload.write(to: old.appendingPathComponent("fixture.bin"))
    try #require(Data(base64Encoded: "ZDQ6aW5mb2Q2Omxlbmd0aGkyNWU0Om5hbWUxMTpmaXh0dXJlLmJpbjEyOnBpZWNlIGxlbmd0aGkxNjM4NGU2OnBpZWNlczIwOme4P8p78e5zSkegHWQO5857URNLZWU=")).write(to: state.appendingPathComponent(hash + ".torrent"))
    try Data("[]".utf8).write(to: state.appendingPathComponent("tasks.json"))
    try JSONEncoder().encode([relative]).write(to: state.appendingPathComponent("recover-downloads.json"))
    let engine = TorrentEngine(directory: state, downloadDirectory: documents.appendingPathComponent("Downloads/source"), titledDownloads: true)
    var tasks: [PluginJSON] = []
    for _ in 0..<200 {
        tasks = try await engine.request(.object(["action": .string("list")])).array
        if tasks.first?["savedFolderURL"].string != nil { break }
        try await Task.sleep(for: .milliseconds(20))
    }
    #expect(tasks.count == 1)
    #expect(tasks.first?["state"] == .string("complete"))
    #expect(tasks.first?["downloadRate"] == .number(0))
    let folder = try #require(await engine.locations.exportedFolder(hash))
    #expect(try Data(contentsOf: folder.appendingPathComponent("fixture.bin")) == payload)
    #expect(!fm.fileExists(atPath: old.path))
    await engine.close()
}

@Test func torrentTransferMigrationMakesExistingFilesVisibleWithoutCopyingBytes() throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent("visible-transfer-" + UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let state = root.appendingPathComponent("state"), downloads = root.appendingPathComponent("downloads")
    let hash = String(repeating: "a", count: 40), old = downloads.appendingPathComponent(".transfers/" + hash)
    try fm.createDirectory(at: old.appendingPathComponent(".recovered-conflicts/old"), withIntermediateDirectories: true)
    try fm.createDirectory(at: state, withIntermediateDirectories: true)
    try Data([1, 2, 3]).write(to: old.appendingPathComponent("movie.mp4"))
    try Data([9]).write(to: old.appendingPathComponent(".recovered-conflicts/old/movie.mp4"))
    let inode = try fm.attributesOfItem(atPath: old.appendingPathComponent("movie.mp4").path)[.systemFileNumber] as? NSNumber
    let legacyID = String(repeating: "b", count: 40), legacy = downloads.appendingPathComponent(legacyID)
    try fm.createDirectory(at: legacy, withIntermediateDirectories: true)
    try Data([4]).write(to: legacy.appendingPathComponent("clip.mp4"))
    try Data("resume fixture".utf8).write(to: state.appendingPathComponent(legacyID + ".resume"))
    try TorrentStorage.prepareVisibleTransfers(state: state, downloads: downloads)
    let target = downloads.appendingPathComponent("下载中/" + hash)
    #expect(try Data(contentsOf: target.appendingPathComponent("movie.mp4")) == Data([1, 2, 3]))
    #expect(try fm.attributesOfItem(atPath: target.appendingPathComponent("movie.mp4").path)[.systemFileNumber] as? NSNumber == inode)
    #expect(try Data(contentsOf: target.appendingPathComponent("恢复冲突文件/old/movie.mp4")) == Data([9]))
    #expect(try Data(contentsOf: downloads.appendingPathComponent("下载中/" + legacyID + "/clip.mp4")) == Data([4]))
    #expect(!fm.fileExists(atPath: downloads.appendingPathComponent(".transfers").path))
    #expect(!fm.fileExists(atPath: legacy.path))
    try TorrentStorage.prepareVisibleTransfers(state: state, downloads: downloads)
    #expect(try Data(contentsOf: target.appendingPathComponent("movie.mp4")) == Data([1, 2, 3]))
}

@Test func torrentTransferMigrationPreservesConflictsInsideTheSameTask() throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent("visible-conflicts-" + UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let state = root.appendingPathComponent("state"), downloads = root.appendingPathComponent("downloads")
    try fm.createDirectory(at: state, withIntermediateDirectories: true)
    try TorrentStorage.prepareVisibleTransfers(state: state, downloads: downloads)
    let hash = String(repeating: "c", count: 40), old = downloads.appendingPathComponent(".transfers/" + hash)
    let target = downloads.appendingPathComponent("下载中/" + hash)
    try fm.createDirectory(at: old, withIntermediateDirectories: true)
    try fm.createDirectory(at: target, withIntermediateDirectories: true)
    try Data([1]).write(to: old.appendingPathComponent("movie.mp4"))
    try Data([2]).write(to: target.appendingPathComponent("movie.mp4"))
    try TorrentStorage.prepareVisibleTransfers(state: state, downloads: downloads)
    let conflicts = try fm.contentsOfDirectory(at: target.appendingPathComponent("恢复冲突文件"), includingPropertiesForKeys: nil)
    #expect(conflicts.count == 1)
    #expect(try Data(contentsOf: conflicts[0].appendingPathComponent("movie.mp4")) == Data([1]))
    #expect(try Data(contentsOf: target.appendingPathComponent("movie.mp4")) == Data([2]))
    #expect(!fm.fileExists(atPath: old.path))
}

@Test func torrentTransferMigrationRejectsUnownedDirectoriesAndSymlinks() throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent("visible-guard-" + UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let state = root.appendingPathComponent("state"), downloads = root.appendingPathComponent("downloads")
    let unrelated = downloads.appendingPathComponent("下载中")
    try fm.createDirectory(at: unrelated, withIntermediateDirectories: true)
    try fm.createDirectory(at: state, withIntermediateDirectories: true)
    try Data([9]).write(to: unrelated.appendingPathComponent("keep.txt"))
    #expect(throws: (any Error).self) { try TorrentStorage.prepareVisibleTransfers(state: state, downloads: downloads) }
    #expect(try Data(contentsOf: unrelated.appendingPathComponent("keep.txt")) == Data([9]))
    let other = root.appendingPathComponent("other")
    try fm.createDirectory(at: other, withIntermediateDirectories: true)
    try fm.createSymbolicLink(at: other.appendingPathComponent(".transfers"), withDestinationURL: unrelated)
    #expect(throws: (any Error).self) { try TorrentStorage.prepareVisibleTransfers(state: state, downloads: other) }
    #expect(try Data(contentsOf: unrelated.appendingPathComponent("keep.txt")) == Data([9]))
}

@Test func torrentNativeTasksUseVisibleTransferFoldersAndCanDeleteAfterMigration() async throws {
    let fm = FileManager.default, root = fm.temporaryDirectory.appendingPathComponent("visible-engine-" + UUID().uuidString)
    defer { try? fm.removeItem(at: root) }
    let hash = "3aa1809532a83cdf644795b16a4c760b5320011b", payload = Data("recovery fixture payload\n".utf8)
    let state = root.appendingPathComponent("state"), downloads = root.appendingPathComponent("downloads")
    let old = downloads.appendingPathComponent(".transfers/" + hash)
    try fm.createDirectory(at: old, withIntermediateDirectories: true)
    try fm.createDirectory(at: state, withIntermediateDirectories: true)
    try payload.write(to: old.appendingPathComponent("fixture.bin"))
    try #require(Data(base64Encoded: "ZDQ6aW5mb2Q2Omxlbmd0aGkyNWU0Om5hbWUxMTpmaXh0dXJlLmJpbjEyOnBpZWNlIGxlbmd0aGkxNjM4NGU2OnBpZWNlczIwOme4P8p78e5zSkegHWQO5857URNLZWU=")).write(to: state.appendingPathComponent(hash + ".torrent"))
    try Data("[{\"magnet\":\"magnet:?xt=urn:btih:\(hash)\",\"downloading\":true,\"paused\":false}]".utf8).write(to: state.appendingPathComponent("tasks.json"))
    let legacy = TorrentEngine(directory: state, downloadDirectory: downloads.appendingPathComponent(".transfers"))
    var checked = PluginJSON.null
    for _ in 0..<120 {
        checked = try #require(try await legacy.request(.object(["action": .string("list")])).array.first)
        if checked["state"] == .string("complete") { break }
        try await Task.sleep(for: .milliseconds(20))
    }
    #expect(checked["state"] == .string("complete"))
    _ = try await legacy.request(.object(["action": .string("pause"), "id": .string(hash)]))
    await legacy.close()
    #expect(fm.fileExists(atPath: state.appendingPathComponent(hash + ".resume").path))
    let engine = TorrentEngine(directory: state, downloadDirectory: downloads, titledDownloads: true)
    let list = try await engine.request(.object(["action": .string("list")]))
    let task = try #require(list.array.first), visible = downloads.appendingPathComponent("下载中/" + hash)
    #expect(task["savePath"].string == visible.path)
    #expect(try visible.resourceValues(forKeys: [.isHiddenKey]).isHidden != true)
    #expect(try Data(contentsOf: visible.appendingPathComponent("fixture.bin")) == payload)
    #expect(!fm.fileExists(atPath: old.path))
    _ = try await engine.request(.object(["action": .string("remove"), "id": .string(hash)]))
    #expect(!fm.fileExists(atPath: visible.path))
    #expect(try await engine.request(.object(["action": .string("list")])) == .array([]))
    await engine.close()
}
