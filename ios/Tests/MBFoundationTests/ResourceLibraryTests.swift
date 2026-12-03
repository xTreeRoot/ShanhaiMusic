import Foundation
@testable import MBFoundation
import Testing

@Test func resourceHistoryRestartsCompletedFilesAndResumesUnfinishedFiles() {
    let track = Track(sourceID: "fixture", sourceTrackID: "file", title: "File", artist: "")
    let cases: [(Int64, Int64)] = [(4200, 4200), (9700, 0), (10000, 0)]
    for (position, expected) in cases {
        let entry = ResourcePlaybackEntry(id: "file", resourceID: "parent", fileIndex: 0, track: track, position: position, duration: 10000, updatedAt: .distantPast)
        #expect(entry.resumePosition == expected)
    }
}


@Test func resourceMetadataUpdatesTitlesOnlyWhenFilesArriveAndPreservesIdentity() throws {
    var track = Track(sourceID: "fixture", sourceTrackID: "hash", title: "正在解析磁力信息…", artist: "")
    track.resourceURL = URL(string: "magnet:?xt=urn:btih:" + String(repeating: "a", count: 40))
    let pending = try JSONDecoder().decode(ResourceDownload.self, from: Data(#"{"id":"native","name":"bare-hash","state":"metadata","files":[]}"#.utf8))
    #expect(pending.resolvedTrack(track).title == track.title)
    let resolved = try JSONDecoder().decode(ResourceDownload.self, from: Data(#"{"id":"native","name":"真实名称","state":"ready","size":300,"files":[{"index":0,"name":"电影.mkv","mediaType":"video","size":200,"downloaded":0},{"index":1,"name":"原声.flac","mediaType":"music","size":100,"downloaded":0}]}"#.utf8))
    let updated = resolved.resolvedTrack(track)
    #expect(updated.title == "真实名称")
    #expect(updated.id == track.id && updated.resourceURL == track.resourceURL)
    #expect(updated.resourceType == "mixed" && updated.resourceSize == 300)
}
