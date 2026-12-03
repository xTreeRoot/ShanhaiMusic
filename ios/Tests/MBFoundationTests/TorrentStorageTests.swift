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
