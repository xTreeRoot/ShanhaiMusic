import Foundation

public struct PlaybackPageLoader: Sendable {
    let id = UUID()
    let fetch: @Sendable () async throws -> (tracks: [Track], next: Self?)

    public init(_ fetch: @escaping @Sendable () async throws -> (tracks: [Track], next: Self?)) {
        self.fetch = fetch
    }

    public static func following<Cursor: Hashable & Sendable>(
        _ cursor: Cursor, visited: Set<Cursor> = [],
        load: @escaping @Sendable (Cursor) async throws -> ([Track], Cursor?)
    ) -> Self? {
        guard !visited.contains(cursor) else { return nil }
        let seen = visited.union([cursor])
        return Self {
            let (tracks, next) = try await load(cursor)
            return (tracks, next.flatMap { following($0, visited: seen, load: load) })
        }
    }
}

extension PlaybackPageLoader {
    /// 完整拉取有限列表，逐页检查取消并按来源和歌曲 ID 去重。
    public static func collect(_ initial: [Track], pages: Self?) async throws -> [Track] {
        var seen = Set<String>()
        var tracks = initial.filter { seen.insert($0.id).inserted }
        var next = pages
        var count = 0
        while let page = next {
            try Task.checkCancellation()
            guard count < 10_000 else { throw PluginFailure.invalid("歌单分页异常，未完成下载") }
            count += 1
            let result = try await page.fetch()
            try Task.checkCancellation()
            tracks += result.tracks.filter { seen.insert($0.id).inserted }
            next = result.next
        }
        return tracks
    }
}
