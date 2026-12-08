import Foundation
@testable import MBFoundation
import Testing

private actor CacheQueueSource: PlaybackSource {
    nonisolated let displayName = "Fixture"
    var calls: [String] = []
    var offsets: [Int] = []
    var blocked = false
    func blockAudio() { blocked = true }
    func search(query: String, page: Int) async throws -> TrackPage { .init(tracks: [], hasMore: false) }
    func audio(trackID: String) async throws -> MediaResource { throw URLError(.unsupportedURL) }
    func audio(track: Track) async throws -> MediaResource {
        calls.append(track.id)
        if blocked { try await Task.sleep(for: .seconds(60)) }
        return MediaResource(url: URL(string: "https://media.example/" + track.sourceTrackID)!, headers: [:], fileExtension: "m4a")
    }
    func captions(trackID: String) async throws -> CaptionTimeline { .init(lines: []) }
    func page(_ offset: Int, cached: Track, fresh: Track, other: Track, saved: Track) -> ([Track], Int?) {
        offsets.append(offset)
        return offset == 2 ? ([cached, fresh], 3) : ([fresh, other, saved], nil)
    }
}

private func cacheFixtureFile() throws -> URL {
    let file = FileManager.default.temporaryDirectory.appendingPathComponent("cache-fixture-\(UUID()).m4a")
    try Data([1,2,3,4]).write(to: file)
    return file
}

@Test @MainActor func allDownloadReadsEveryPageAndSkipsCompleteCachedAndDownloadedAudio() async throws {
    let directory = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: directory) }
    let store = MediaLibrary(directory: directory)
    let cached = Track(sourceID:"netease-fixture",sourceTrackID:"same",title:"Cached",artist:"Fixture")
    let fresh = Track(sourceID:"netease-fixture",sourceTrackID:"new",title:"New",artist:"Fixture")
    let other = Track(sourceID:"other-fixture",sourceTrackID:"same",title:"Other Source",artist:"Fixture")
    let saved = Track(sourceID:"netease-fixture",sourceTrackID:"saved",title:"Downloaded",artist:"Fixture")
    let extra = Track(sourceID:"netease-fixture",sourceTrackID:"extra",title:"Queued While Busy",artist:"Fixture")
    let input = try cacheFixtureFile(); defer { try? FileManager.default.removeItem(at:input) }
    try await store.cache(file:input,track:cached,manual:true)
    try await store.saveDownload(file:input,track:saved)
    let source = CacheQueueSource()
    let pages = PlaybackPageLoader.following(2) { await source.page($0,cached:cached,fresh:fresh,other:other,saved:saved) }
    let model = CacheDownloadModel(library:store,source:source,download:{ _ in try cacheFixtureFile() })
    model.download([cached],pages:pages,collectionID:"playlist")
    model.download([cached],pages:pages,collectionID:"playlist")
    #expect(model.active)
    model.download([fresh,extra],collectionID:"second-playlist")
    await model.waitUntilIdle()
    #expect(await source.offsets == [2,3])
    #expect(await source.calls == [fresh.id,other.id,extra.id])
    #expect(model.failures == 0 && !model.active)
    #expect(!(await store.cacheEnabled()))
    model.download([cached],pages:pages,collectionID:"playlist")
    await model.waitUntilIdle()
    #expect(await source.calls == [fresh.id,other.id,extra.id])
}

@Test @MainActor func cancellingCompleteListReadStartsNoMediaDownload() async throws {
    let store = MediaLibrary(directory:FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString))
    let source = CacheQueueSource()
    let track = Track(sourceID:"fixture",sourceTrackID:"one",title:"One",artist:"Fixture")
    let model = CacheDownloadModel(library:store,source:source,download:{ _ in Issue.record("Cancelled job downloaded audio"); return try cacheFixtureFile() })
    model.download([track],pages:PlaybackPageLoader { try await Task.sleep(for:.seconds(60)); return ([],nil) })
    await Task.yield()
    model.cancel()
    await model.waitUntilIdle()
    #expect(await source.calls.isEmpty)
    #expect(!model.active)
}

@Test @MainActor func cancellingAnActiveAudioRequestRestoresTheQueueAndReportsCancellation() async {
    let source = CacheQueueSource()
    await source.blockAudio()
    let store = MediaLibrary(directory:FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString))
    let track = Track(sourceID:"fixture",sourceTrackID:"one",title:"One",artist:"Fixture")
    let model = CacheDownloadModel(library:store,source:source,download:{ _ in Issue.record("Cancelled audio reached transfer");return try cacheFixtureFile() })
    model.download([track])
    while await source.calls.isEmpty { await Task.yield() }
    model.cancel()
    await model.waitUntilIdle()
    #expect(!model.active)
    #expect(model.message == "已取消下载")
}
