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
