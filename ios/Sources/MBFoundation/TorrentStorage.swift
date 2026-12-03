import Foundation

/// 下载内容可放入系统文件应用可见的 Documents，续传与账号状态仍保留在私有目录。
enum TorrentStorage {
    static func prepare(state: URL, downloads: URL) throws {
        let fm = FileManager.default
        let legacy = state.appendingPathComponent("downloads", isDirectory: true).standardizedFileURL
        let target = downloads.standardizedFileURL
        guard legacy != target else { try fm.createDirectory(at: target, withIntermediateDirectories: true); return }
        try fm.createDirectory(at: target.deletingLastPathComponent(), withIntermediateDirectories: true)
        if fm.fileExists(atPath: legacy.path) {
            if fm.fileExists(atPath: target.path) {
                guard try fm.contentsOfDirectory(atPath: target.path).isEmpty else { throw PluginFailure.invalid("新旧下载目录同时有内容，未覆盖任何文件") }
                try fm.removeItem(at: target)
            }
            try fm.moveItem(at: legacy, to: target)
        } else { try fm.createDirectory(at: target, withIntermediateDirectories: true) }
    }

    /// 恢复设备备份前把外置内容移回同一事务目录，沿用原有原子替换与回滚语义。
    static func prepareRestore(state: URL, downloads: URL) throws {
        let fm = FileManager.default, legacy = state.appendingPathComponent("downloads", isDirectory: true)
        guard downloads.standardizedFileURL != legacy.standardizedFileURL, fm.fileExists(atPath: downloads.path) else { return }
        guard !fm.fileExists(atPath: legacy.path) else { throw PluginFailure.invalid("下载目录冲突，未覆盖现有文件") }
        try fm.createDirectory(at: state, withIntermediateDirectories: true)
        try fm.moveItem(at: downloads, to: legacy)
    }
}
