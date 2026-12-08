import Foundation
import Observation

/// 主动缓存队列遍历完整分页；重复歌单任务和歌曲身份只进入队列一次。
@MainActor @Observable public final class CacheDownloadModel {
    public private(set) var total = 0
    public private(set) var completed = 0
    public private(set) var failures = 0
    public private(set) var active = false
    public private(set) var readingPages = false
    public private(set) var message: String?
    private struct Request { let id: String; let tracks: [Track]; let pages: PlaybackPageLoader? }
    private let library: MediaLibrary
    private let source: any PlaybackSource
    private let transfer: @Sendable (MediaResource) async throws -> URL
    private var requests: [Request] = []
    private var requestIDs = Set<String>()
    private var seen = Set<String>()
    private var task: Task<Void, Never>?

    public init(library: MediaLibrary, source: any PlaybackSource,
                download: @escaping @Sendable (MediaResource) async throws -> URL = { try await NetworkClient.shared.download($0) }) {
        self.library = library; self.source = source; self.transfer = download
    }
    public func download(_ tracks: [Track], pages: PlaybackPageLoader? = nil, collectionID: String? = nil) {
        guard !tracks.isEmpty || pages != nil else { return }
        let key = collectionID ?? tracks.map(\.id).joined(separator: "\n")
        guard requestIDs.insert(key).inserted else { message = "已在下载队列中"; return }
        if !active { total = 0; completed = 0; failures = 0; seen = []; active = true; message = nil }
        requests.append(Request(id: key, tracks: tracks, pages: pages))
        guard task == nil else { return }
        task = Task {
            defer { active = false; readingPages = false; task = nil; requests = []; requestIDs = []; seen = [] }
            while !requests.isEmpty && !Task.isCancelled {
                let request = requests.removeFirst()
                do {
                    readingPages = true
                    let tracks = try await PlaybackPageLoader.collect(request.tracks, pages: request.pages)
                    readingPages = false
                    let queue = tracks.filter { $0.localFileID == nil && $0.resourceURL == nil && seen.insert($0.id).inserted }
                    total += queue.count
                    for track in queue {
                        try Task.checkCancellation()
                        do {
                            if try await library.hasCompleteAudio(for: track) == false {
                                let generation = await library.cacheGeneration()
                                let resource = try await source.audio(track: track)
                                let file = try await transfer(resource)
                                defer { try? FileManager.default.removeItem(at: file) }
                                try Task.checkCancellation()
                                try await library.cache(file: file, track: track, manual: true, generation: generation)
                            }
                            completed += 1
                        } catch is CancellationError { throw CancellationError() }
                        catch { try Task.checkCancellation(); failures += 1; completed += 1 }
                    }
                    requestIDs.remove(request.id)
                } catch is CancellationError { break }
                catch {
                    readingPages = false
                    requestIDs.remove(request.id)
                    message = "读取完整歌单失败：" + error.localizedDescription
                }
            }
            if Task.isCancelled { message = "已取消下载" }
            else if message == nil || message == "已在下载队列中" { message = "已处理 \(completed) / \(total)，失败 \(failures)" }
        }
    }
    public func cancel() { requests = []; task?.cancel() }
    public func waitUntilIdle() async { await task?.value }
}
