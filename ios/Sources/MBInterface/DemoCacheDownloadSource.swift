#if DEBUG
import MBFoundation
import Foundation

/// UI 回归专用的可取消等待；不连接平台，也不请求网络。
struct DemoCacheDownloadSource: PlaybackSource {
    let displayName = "Download Queue Fixture"
    func search(query: String, page: Int) async throws -> TrackPage { .init(tracks: [], hasMore: false) }
    func audio(trackID: String) async throws -> MediaResource {
        try await Task.sleep(for: .seconds(30))
        throw CancellationError()
    }
    func captions(trackID: String) async throws -> CaptionTimeline { .init(lines: []) }
}
#endif
