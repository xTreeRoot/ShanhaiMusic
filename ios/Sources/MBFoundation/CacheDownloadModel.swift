import Foundation
import Observation

/// 手动缓存队列独立于自动缓存开关，串行下载、去重并支持取消。
@MainActor @Observable public final class CacheDownloadModel {
    public private(set) var total = 0
    public private(set) var completed = 0
    public private(set) var failures = 0
    public private(set) var active = false
    public private(set) var message: String?
    private let library: MediaLibrary
    private let source: any PlaybackSource
    private var task: Task<Void, Never>?

    public init(library: MediaLibrary, source: any PlaybackSource) { self.library = library; self.source = source }
    public func download(_ tracks: [Track]) {
        guard !active else { return }
        var seen = Set<String>()
        let queue = tracks.filter { $0.localFileID == nil && $0.resourceURL == nil && seen.insert($0.id).inserted }
        guard !queue.isEmpty else { return }
        total = queue.count; completed = 0; failures = 0; active = true; message = nil
        task = Task {
            defer { active = false; task = nil }
            for track in queue {
                if Task.isCancelled { break }
                do {
                    if let file = try await library.playbackFile(for: track) {
                        try? FileManager.default.removeItem(at: file)
                    } else {
                        let generation = await library.cacheGeneration()
                        let resource = try await source.audio(track: track)
                        let file = try await NetworkClient.shared.download(resource)
                        defer { try? FileManager.default.removeItem(at: file) }
                        try Task.checkCancellation()
                        try await library.cache(file: file, track: track, manual: true, generation: generation)
                    }
                    completed += 1
                } catch is CancellationError { break }
                catch { if Task.isCancelled { break }; failures += 1; completed += 1 }
            }
            message = Task.isCancelled ? "已取消下载" : "已处理 \(completed) / \(total)，失败 \(failures)"
        }
    }
    public func cancel() { task?.cancel() }
}
