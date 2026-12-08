import Foundation

/// 音频目录保留每个文件的系统书签，切换位置不会搬动或丢失旧缓存。
public struct AudioDownloadFolder: Codable, Equatable, Sendable {
    let bookmark: Data
    public let name: String
    init(_ url: URL) throws {
        let access = url.startAccessingSecurityScopedResource()
        defer { if access { url.stopAccessingSecurityScopedResource() } }
        guard try url.resourceValues(forKeys: [.isDirectoryKey]).isDirectory == true else { throw CocoaError(.fileWriteInvalidFileName) }
        bookmark = try url.bookmarkData(options: [], includingResourceValuesForKeys: nil, relativeTo: nil)
        name = url.lastPathComponent
    }
    func resolve() throws -> URL {
        var stale = false
        return try URL(resolvingBookmarkData: bookmark, options: [.withoutUI], relativeTo: nil, bookmarkDataIsStale: &stale)
    }
    func withAccess<T>(_ action: (URL) throws -> T) throws -> T {
        let url = try resolve()
        let access = url.startAccessingSecurityScopedResource()
        defer { if access { url.stopAccessingSecurityScopedResource() } }
        return try action(url)
    }
}
