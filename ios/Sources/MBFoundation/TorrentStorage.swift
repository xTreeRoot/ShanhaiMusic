import Foundation

/// 下载内容可放入系统文件应用可见的 Documents，续传与账号状态仍保留在私有目录。
enum TorrentStorage {
    static let transferFolderName = "下载中"
    static let conflictFolderName = "恢复冲突文件"

    /// 用户可见的传输目录；旧目录同卷搬移，不能覆盖已有文件或跟随符号链接。
    static func prepareVisibleTransfers(state: URL, downloads: URL) throws {
        let fm = FileManager.default, target = downloads.appendingPathComponent(transferFolderName, isDirectory: true)
        let marker = target.appendingPathComponent(".shanhai-transfers")
        if fm.fileExists(atPath: target.path) {
            let values = try target.resourceValues(forKeys: [.isDirectoryKey, .isSymbolicLinkKey])
            guard values.isDirectory == true, values.isSymbolicLink != true else { throw PluginFailure.invalid("下载中目录被替换，未覆盖文件") }
            if (try? String(contentsOf: marker, encoding: .utf8)) != "shanhai-transfers-v1" {
                guard try fm.contentsOfDirectory(atPath: target.path).isEmpty else { throw PluginFailure.invalid("下载中目录与已有文件夹冲突，未覆盖文件") }
            }
        } else { try fm.createDirectory(at: target, withIntermediateDirectories: true) }
        try "shanhai-transfers-v1".write(to: marker, atomically: true, encoding: .utf8)
        let hidden = downloads.appendingPathComponent(".transfers", isDirectory: true)
        if fm.fileExists(atPath: hidden.path) {
            let values = try hidden.resourceValues(forKeys: [.isDirectoryKey, .isSymbolicLinkKey])
            guard values.isDirectory == true, values.isSymbolicLink != true else { throw PluginFailure.invalid("旧下载目录被替换，未覆盖文件") }
            for old in try fm.contentsOfDirectory(at: hidden, includingPropertiesForKeys: nil) {
                let task = target.appendingPathComponent(old.lastPathComponent)
                _ = try merge(old, into: task, conflicts: task.appendingPathComponent(conflictFolderName + "/" + UUID().uuidString))
            }
            if try fm.contentsOfDirectory(atPath: hidden.path).isEmpty { try fm.removeItem(at: hidden) }
        }
        // 更早版本把原生任务直接放在下载根目录；只迁移有本地续传/种子记录的任务。
        let records = try fm.contentsOfDirectory(at: state, includingPropertiesForKeys: nil)
        let ids = Set(records.filter { ["resume", "torrent"].contains($0.pathExtension) }.map { $0.deletingPathExtension().lastPathComponent })
        for id in ids where id.range(of: #"\A(?:[0-9a-f]{40}|[0-9a-f]{64})\z"#, options: .regularExpression) != nil {
            let old = downloads.appendingPathComponent(id), task = target.appendingPathComponent(id)
            if fm.fileExists(atPath: old.path) {
                guard !fm.fileExists(atPath: old.appendingPathComponent(".shanhai-export").path) else { throw PluginFailure.invalid("旧下载目录与标题目录冲突，未覆盖文件") }
                _ = try merge(old, into: task, conflicts: task.appendingPathComponent(conflictFolderName + "/" + UUID().uuidString))
            }
        }
        for task in try fm.contentsOfDirectory(at: target, includingPropertiesForKeys: [.isDirectoryKey, .isSymbolicLinkKey]) {
            let values = try task.resourceValues(forKeys: [.isDirectoryKey, .isSymbolicLinkKey])
            guard values.isDirectory == true, values.isSymbolicLink != true else { continue }
            let old = task.appendingPathComponent(".recovered-conflicts")
            if fm.fileExists(atPath: old.path) {
                let visible = task.appendingPathComponent(conflictFolderName)
                _ = try merge(old, into: visible, conflicts: visible.appendingPathComponent(UUID().uuidString))
            }
        }
    }

    private static func merge(_ source: URL, into target: URL, conflicts: URL, relative: String = "") throws -> Int {
        let fm = FileManager.default, values = try source.resourceValues(forKeys: [.isSymbolicLinkKey, .isDirectoryKey])
        guard values.isSymbolicLink != true else { throw PluginFailure.invalid("恢复目录包含符号链接，未覆盖文件") }
        if !fm.fileExists(atPath: target.path) {
            try fm.createDirectory(at: target.deletingLastPathComponent(), withIntermediateDirectories: true)
            try fm.moveItem(at: source, to: target)
            return 0
        }
        let destination = try target.resourceValues(forKeys: [.isDirectoryKey, .isSymbolicLinkKey])
        guard destination.isSymbolicLink != true else { throw PluginFailure.invalid("下载目录包含符号链接，未覆盖文件") }
        if values.isDirectory == true, destination.isDirectory == true {
            var count = 0
            for child in try fm.contentsOfDirectory(at: source, includingPropertiesForKeys: nil) {
                count += try merge(child, into: target.appendingPathComponent(child.lastPathComponent), conflicts: conflicts,
                                   relative: relative.isEmpty ? child.lastPathComponent : relative + "/" + child.lastPathComponent)
            }
            if try fm.contentsOfDirectory(atPath: source.path).isEmpty { try fm.removeItem(at: source) }
            return count
        }
        let preserved = conflicts.appendingPathComponent(relative)
        try fm.createDirectory(at: preserved.deletingLastPathComponent(), withIntermediateDirectories: true)
        try fm.moveItem(at: source, to: preserved)
        return 1
    }

    /// 仅执行用户明确投递的一次性恢复清单；同名文件保留原样，不覆盖、不联网。
    static func recoverRequested(state: URL, downloads: URL) throws -> [String] {
        let fm = FileManager.default, plan = state.appendingPathComponent("recover-downloads.json")
        guard fm.fileExists(atPath: plan.path) else { return [] }
        let sources = try JSONDecoder().decode([String].self, from: Data(contentsOf: plan))
        let documents = downloads.deletingLastPathComponent().deletingLastPathComponent().resolvingSymlinksInPath()
        var ids = Set<String>(), conflicts = 0
        for relative in sources {
            let parts = relative.split(separator: "/", omittingEmptySubsequences: false)
            guard parts.count == 4, parts[0] == ".Trash", !["", ".", ".."].contains(String(parts[1])), parts[2] == ".transfers",
                  parts[3].range(of: #"\A(?:[0-9a-f]{40}|[0-9a-f]{64})\z"#, options: .regularExpression) != nil
            else { throw PluginFailure.invalid("恢复清单路径无效") }
            let source = documents.appendingPathComponent(relative)
            guard source.resolvingSymlinksInPath().path.hasPrefix(documents.appendingPathComponent(".Trash").path + "/")
            else { throw PluginFailure.invalid("恢复路径越界") }
            let id = String(parts[3]), target = downloads.appendingPathComponent(transferFolderName + "/" + id)
            if fm.fileExists(atPath: source.path) {
                let preserved = target.appendingPathComponent(conflictFolderName + "/" + UUID().uuidString)
                conflicts += try merge(source, into: target, conflicts: preserved)
            }
            if fm.fileExists(atPath: target.path) { ids.insert(id) }
        }
        try JSONEncoder().encode(PluginJSON.object(["ids": .array(ids.sorted().map(PluginJSON.string)), "conflictsPreserved": .number(Double(conflicts))]))
            .write(to: state.appendingPathComponent("recovery-result.json"), options: .atomic)
        return ids.sorted()
    }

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
