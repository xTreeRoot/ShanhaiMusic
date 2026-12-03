import Foundation
import CryptoKit

/// 系统目录授权属于宿主；插件只能看到本身的下载快照。
actor ResourceDownloadLocation {
    private struct Choice: Codable, Sendable { let bookmark: Data; let name: String }
    private struct Binding: Codable, Sendable {
        var choice: Choice?
        var token = UUID().uuidString
        var completed = false
        var issue: String?
    }
    private struct Document: Codable { var choice: Choice?; var tasks: [String: Binding] = [:] }
    private let file: URL
    private let downloads: URL
    private var document: Document
    private var jobs: Set<String> = []
    init(directory: URL, downloads: URL) {
        file = directory.appendingPathComponent("save-locations.json")
        self.downloads = downloads
        document = (try? JSONDecoder().decode(Document.self, from: Data(contentsOf: file))) ?? Document()
    }
    /// 使用原生任务 ID 和原始磁力匹配迁移，避免另写一套哈希解析。
    func preserveExisting(_ tasks: [PluginJSON]) throws {
        let source = file.deletingLastPathComponent().appendingPathComponent("tasks.json")
        let entries = (try? JSONDecoder().decode([PluginJSON].self, from: Data(contentsOf: source))) ?? []
        let magnets = Set(entries.filter { $0["downloading"] == .bool(true) }.compactMap { $0["magnet"].string })
        var changed = false
        for task in tasks {
            if let id = task["id"].string, let magnet = task["magnet"].string, magnets.contains(magnet), document.tasks[id] == nil {
                document.tasks[id] = Binding(); changed = true
            }
        }
        if changed { try save() }
    }
    private func save() throws {
        try FileManager.default.createDirectory(at: file.deletingLastPathComponent(), withIntermediateDirectories: true)
        try JSONEncoder().encode(document).write(to: file, options: .atomic)
    }
    func name() -> String { document.choice?.name ?? "山海 / Downloads" }
    func select(_ url: URL?) throws {
        if let url {
            let access = url.startAccessingSecurityScopedResource(); defer { if access { url.stopAccessingSecurityScopedResource() } }
            guard (try url.resourceValues(forKeys: [.isDirectoryKey])).isDirectory == true else { throw PluginFailure.invalid("请选择文件夹") }
            document.choice = Choice(bookmark: try url.bookmarkData(options: [], includingResourceValuesForKeys: nil, relativeTo: nil), name: url.lastPathComponent)
        } else { document.choice = nil }
        try save()
    }
    func bind(_ id: String) throws {
        guard document.tasks[id] == nil else { return }
        document.tasks[id] = Binding(choice: document.choice); try save()
    }
    func retry(_ id: String) throws -> Bool {
        guard let original = document.tasks[id], original.issue != nil else { return false }
        document.tasks[id]?.issue = nil
        do { try save() } catch { document.tasks[id] = original; throw error }
        return true
    }
    func pendingExports() -> [String] {
        document.tasks.compactMap { id, binding in
            binding.choice != nil && !binding.completed && binding.issue == nil && !jobs.contains(id) ? id : nil
        }
    }
    private static func resolve(_ choice: Choice) throws -> URL {
        var stale = false
        return try URL(resolvingBookmarkData: choice.bookmark, options: [.withoutUI], relativeTo: nil, bookmarkDataIsStale: &stale)
    }
    func exportedFolder(_ id: String) -> URL? {
        guard let binding = document.tasks[id], binding.completed, let choice = binding.choice else { return nil }
        guard let parent = try? Self.resolve(choice) else { return nil }
        let access = parent.startAccessingSecurityScopedResource()
        defer { if access { parent.stopAccessingSecurityScopedResource() } }
        let folder = parent.appendingPathComponent(Self.folderName(binding.token), isDirectory: true)
        return (try? folder.resourceValues(forKeys: [.isDirectoryKey]).isDirectory) == true ? folder : nil
    }
    private static func folderName(_ token: String) -> String { "山海-" + token }
    func decorate(_ snapshot: PluginJSON) throws -> PluginJSON {
        guard case .object(var result) = snapshot, let id = snapshot["id"].string,
              let binding = document.tasks[id], let choice = binding.choice else { return snapshot }
        if binding.completed {
            if let folder = exportedFolder(id) { result["savedFolderURL"] = .string(folder.absoluteString) }
            else { result["message"] = .string("所选文件夹暂不可用，仍可打开山海内的下载文件") }
        } else if snapshot["state"] == .string("complete") {
            if let issue = binding.issue { result["state"] = .string("saveError"); result["message"] = .string(issue) }
            else {
                result["state"] = .string("saving"); result["message"] = .string("下载完成，正在保存到所选文件夹")
                if jobs.insert(id).inserted {
                    let files = snapshot["files"].array
                    let downloads = self.downloads
                    Task.detached { [self] in
                        do { try Self.export(files, from: downloads, id: id, choice: choice, token: binding.token); await finished(id, issue: nil) }
                        catch { await finished(id, issue: "下载已完成，但保存到所选目录失败，请检查目录权限和空间后重试") }
                    }
                }
            }
        }
        return .object(result)
    }
    private func finished(_ id: String, issue: String?) {
        document.tasks[id]?.completed = issue == nil; document.tasks[id]?.issue = issue
        do { try save() } catch { document.tasks[id]?.completed = false; document.tasks[id]?.issue = "保存记录失败，原下载文件仍保留，可重试" }
        jobs.remove(id)
    }
    private static func digest(_ url: URL) throws -> Data {
        let handle = try FileHandle(forReadingFrom: url); defer { try? handle.close() }
        var hash = SHA256()
        while let bytes = try handle.read(upToCount: 1_048_576), !bytes.isEmpty { hash.update(data: bytes) }
        return Data(hash.finalize())
    }
    private static func export(_ files: [PluginJSON], from downloads: URL, id: String, choice: Choice, token: String) throws {
        guard !files.isEmpty else { throw PluginFailure.invalid("下载文件尚未就绪") }
        let fm = FileManager.default, parent = try resolve(choice)
        let root = downloads.resolvingSymlinksInPath().appendingPathComponent(id).standardizedFileURL
        let access = parent.startAccessingSecurityScopedResource(); defer { if access { parent.stopAccessingSecurityScopedResource() } }
        let final = parent.appendingPathComponent(folderName(token), isDirectory: true)
        let staging = parent.appendingPathComponent(".shanhai-" + token + ".partial", isDirectory: true)
        let marker = ".shanhai-export"
        if fm.fileExists(atPath: final.path) {
            guard (try? String(contentsOf: final.appendingPathComponent(marker), encoding: .utf8)) == token else { throw PluginFailure.invalid("目标目录已存在") }
            return // 完整复制核对后才原子移动到最终目录。
        }
        if fm.fileExists(atPath: staging.path) {
            guard (try? String(contentsOf: staging.appendingPathComponent(marker), encoding: .utf8)) == token else { throw PluginFailure.invalid("临时目录冲突") }
            try fm.removeItem(at: staging)
        }
        try fm.createDirectory(at: staging, withIntermediateDirectories: false)
        do {
            try token.write(to: staging.appendingPathComponent(marker), atomically: true, encoding: .utf8)
            for file in files {
                guard let path = file["path"].string, let name = file["name"].string, let size = file["size"].integer else { throw PluginFailure.invalid("下载文件尚未就绪") }
                let target = staging.appendingPathComponent(name).standardizedFileURL
                guard target.path.hasPrefix(staging.path + "/") else { throw PluginFailure.invalid("文件路径无效") }
                let original = URL(fileURLWithPath: path).resolvingSymlinksInPath()
                let values = try original.resourceValues(forKeys: [.isRegularFileKey, .fileSizeKey])
                guard original.path.hasPrefix(root.path + "/"), values.isRegularFile == true, values.fileSize == size
                else { throw PluginFailure.invalid("原下载文件缺失或大小有变化") }
                try fm.createDirectory(at: target.deletingLastPathComponent(), withIntermediateDirectories: true)
                try fm.copyItem(at: original, to: target)
                guard try digest(original) == digest(target) else { throw PluginFailure.invalid("保存文件校验失败") }
            }
            try fm.moveItem(at: staging, to: final)
        } catch { try? fm.removeItem(at: staging); throw error }
    }
}
