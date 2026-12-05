import Foundation
import CryptoKit

/// 系统目录授权属于宿主；插件只能看到本身的下载快照。
actor ResourceDownloadLocation {
    private struct Choice: Codable, Sendable { let bookmark: Data; let name: String }
    private struct Export: Codable, Sendable { let choice: Choice?; let name: String; let token: String }
    private struct Binding: Codable, Sendable {
        var choice: Choice?
        var token = UUID().uuidString
        var completed = false
        var issue: String?
        var selection: [Int]?
        var publishedName: String?
        var exports: [Export]?
    }
    private struct Document: Codable { var choice: Choice?; var tasks: [String: Binding] = [:] }
    private let file: URL
    private let downloads: URL
    private let presentation: URL?
    private var document: Document
    private var jobs: [String: Task<Void, Never>] = [:]
    private var removing: Set<String> = []
    init(directory: URL, downloads: URL, presentation: URL? = nil) {
        file = directory.appendingPathComponent("save-locations.json")
        self.downloads = downloads
        self.presentation = presentation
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
    /// 恢复旧下载时重新发布到本机标题目录，不沿用已被移进回收站的保存位置。
    func recover(_ id: String) throws {
        guard jobs[id] == nil else { throw PluginFailure.invalid("正在保存文件，请稍后重试") }
        // 已经发布成功的任务可直接复用；重复恢复不能再生成一套标题目录。
        if exportedFolder(id) != nil { return }
        var binding = Binding()
        if let previous = document.tasks[id] {
            binding.exports = previous.exports
            if let name = previous.publishedName {
                binding.exports = (binding.exports ?? []) + [Export(choice: previous.choice, name: name, token: previous.token)]
            }
        }
        document.tasks[id] = binding
        try save()
    }
    /// 只删除带有本任务所有权标记的导出目录，绝不删除用户选择的父目录。
    func remove(_ id: String) async throws {
        guard removing.insert(id).inserted else { throw PluginFailure.invalid("正在删除此下载") }
        defer { removing.remove(id) }
        if let job = jobs[id] { job.cancel(); await job.value }
        guard let binding = document.tasks[id] else { return }
        var exports = binding.exports ?? []
        exports.append(Export(choice: binding.choice, name: binding.publishedName ?? Self.folderName(binding.token), token: binding.token))
        let fm = FileManager.default
        // 全部预检后再动手；目录权限或所有权不对时保留任务记录。
        var targets: [(URL, URL, Bool)] = []
        var ownedTokens: [URL: Set<String>] = [:]
        defer { for (_, parent, access) in targets where access { parent.stopAccessingSecurityScopedResource() } }
        for item in exports {
            guard let parent = try item.choice.map(Self.resolve) ?? presentation else { continue }
            let access = parent.startAccessingSecurityScopedResource()
            targets.append((parent, parent, access))
            guard try parent.resourceValues(forKeys: [.isDirectoryKey]).isDirectory == true else { throw PluginFailure.invalid("保存目录暂不可用，未移除任务") }
            guard !item.name.isEmpty, !item.name.contains("/"), ![".", ".."].contains(item.name) else { throw PluginFailure.invalid("下载目录记录无效") }
            for name in [item.name, "保存中-" + item.token + ".partial", ".shanhai-" + item.token + ".partial"] {
                let target = parent.appendingPathComponent(name)
                // 恢复或重新选择文件后，同一任务可能复用标题路径；旧 token 不能否定该任务的新 token。
                ownedTokens[target, default: []].insert(item.token)
            }
        }
        for (target, tokens) in ownedTokens {
            guard fm.fileExists(atPath: target.path) else { continue }
            let values = try target.resourceValues(forKeys: [.isSymbolicLinkKey, .isDirectoryKey])
            guard values.isSymbolicLink != true, values.isDirectory == true,
                  tokens.contains(try String(contentsOf: target.appendingPathComponent(".shanhai-export"), encoding: .utf8))
            else { throw PluginFailure.invalid("下载目录已被替换，未删除任何文件") }
            targets.append((target, target.deletingLastPathComponent(), false))
        }
        for (target, parent, _) in targets where target != parent {
            if fm.fileExists(atPath: target.path) { try fm.removeItem(at: target) }
        }
        document.tasks[id] = nil
        do { try save() } catch { document.tasks[id] = binding; throw error }
    }
    func retry(_ id: String) throws -> Bool {
        guard let original = document.tasks[id], original.issue != nil else { return false }
        document.tasks[id]?.issue = nil
        do { try save() } catch { document.tasks[id] = original; throw error }
        return true
    }
    private static func resolve(_ choice: Choice) throws -> URL {
        var stale = false
        return try URL(resolvingBookmarkData: choice.bookmark, options: [.withoutUI], relativeTo: nil, bookmarkDataIsStale: &stale)
    }
    func exportedFolder(_ id: String) -> URL? {
        guard let binding = document.tasks[id], binding.completed else { return nil }
        guard let parent = binding.choice.flatMap({ try? Self.resolve($0) }) ?? (binding.choice == nil ? presentation : nil) else { return nil }
        let access = parent.startAccessingSecurityScopedResource()
        defer { if access { parent.stopAccessingSecurityScopedResource() } }
        let folder = parent.appendingPathComponent(binding.publishedName ?? Self.folderName(binding.token), isDirectory: true)
        return (try? folder.resourceValues(forKeys: [.isDirectoryKey]).isDirectory) == true ? folder : nil
    }
    private static func folderName(_ token: String) -> String { "山海-" + token }
    func decorate(_ snapshot: PluginJSON) throws -> PluginJSON {
        guard case .object(var result) = snapshot, let id = snapshot["id"].string,
              !removing.contains(id), var binding = document.tasks[id], binding.choice != nil || presentation != nil else { return snapshot }
        let selection = snapshot["selection"].array.compactMap(\.integer)
        let scope = selection.isEmpty ? nil : selection
        if binding.selection != scope, jobs[id] == nil {
            let previous = binding
            if let name = binding.publishedName ?? (binding.completed ? Self.folderName(binding.token) : nil) {
                binding.exports = (binding.exports ?? []) + [Export(choice: binding.choice, name: name, token: binding.token)]
            }
            binding.selection = scope; binding.completed = false; binding.issue = nil
            binding.publishedName = nil
            binding.token = UUID().uuidString
            document.tasks[id] = binding
            do { try save() } catch { document.tasks[id] = previous; throw error }
        }
        if binding.completed {
            if let folder = exportedFolder(id) { result["savedFolderURL"] = .string(folder.absoluteString) }
            else { result["message"] = .string("所选文件夹暂不可用，仍可打开山海内的下载文件") }
        } else if snapshot["state"] == .string("complete") {
            if let issue = binding.issue { result["state"] = .string("saveError"); result["message"] = .string(issue) }
            else {
                result["state"] = .string("saving"); result["message"] = .string("下载完成，正在保存到所选文件夹")
                if jobs[id] == nil {
                    let files = snapshot["files"].array.filter { scope == nil || $0["selected"] == .bool(true) }
                    let downloads = self.downloads
                    let title = snapshot["name"].string ?? files.first?["name"].string?.split(separator: "/").first.map(String.init) ?? "下载的资源"
                    let choice = binding.choice, presentation = self.presentation, token = binding.token
                    jobs[id] = Task.detached { [self] in
                        do {
                            let folder = try Self.export(files, from: downloads, id: id, choice: choice, presentation: presentation, title: title, token: token)
                            await finished(id, name: folder, issue: nil)
                        } catch { await finished(id, name: nil, issue: "下载已完成，但保存失败，请检查目录权限和空间后重试") }
                    }
                }
            }
        }
        return .object(result)
    }
    private func finished(_ id: String, name: String?, issue: String?) {
        document.tasks[id]?.completed = issue == nil; document.tasks[id]?.issue = issue
        document.tasks[id]?.publishedName = name
        do { try save() } catch { document.tasks[id]?.completed = false; document.tasks[id]?.issue = "保存记录失败，原下载文件仍保留，可重试" }
        jobs[id] = nil
    }
    private static func digest(_ url: URL) throws -> Data {
        let handle = try FileHandle(forReadingFrom: url); defer { try? handle.close() }
        var hash = SHA256()
        while let bytes = try handle.read(upToCount: 1_048_576), !bytes.isEmpty { try Task.checkCancellation(); hash.update(data: bytes) }
        return Data(hash.finalize())
    }
    private static func export(_ files: [PluginJSON], from downloads: URL, id: String, choice: Choice?, presentation: URL?, title: String, token: String) throws -> String {
        guard !files.isEmpty, let parent = try choice.map(resolve) ?? presentation else { throw PluginFailure.invalid("下载文件尚未就绪") }
        let fm = FileManager.default
        let root = downloads.resolvingSymlinksInPath().appendingPathComponent(id).standardizedFileURL
        let access = parent.startAccessingSecurityScopedResource(); defer { if access { parent.stopAccessingSecurityScopedResource() } }
        let staging = parent.appendingPathComponent("保存中-" + token + ".partial", isDirectory: true)
        let legacyStaging = parent.appendingPathComponent(".shanhai-" + token + ".partial", isDirectory: true)
        let marker = ".shanhai-export"
        let existing = try fm.contentsOfDirectory(at: parent, includingPropertiesForKeys: nil, options: [.skipsHiddenFiles])
        if let own = existing.first(where: { (try? String(contentsOf: $0.appendingPathComponent(marker), encoding: .utf8)) == token }) {
            return own.lastPathComponent
        }
        for temporary in [legacyStaging, staging] where fm.fileExists(atPath: temporary.path) {
            guard (try? String(contentsOf: temporary.appendingPathComponent(marker), encoding: .utf8)) == token else { throw PluginFailure.invalid("临时目录冲突") }
            try fm.removeItem(at: temporary)
        }
        try fm.createDirectory(at: staging, withIntermediateDirectories: false)
        do {
            try token.write(to: staging.appendingPathComponent(marker), atomically: true, encoding: .utf8)
            for file in files {
                try Task.checkCancellation()
                guard let path = file["path"].string, let name = file["name"].string, let size = file["size"].integer else { throw PluginFailure.invalid("下载文件尚未就绪") }
                let components = name.split(separator: "/", omittingEmptySubsequences: false)
                guard !components.contains(where: { $0.isEmpty || $0 == "." || $0 == ".." }) else { throw PluginFailure.invalid("文件路径无效") }
                let pathComponents = components.count > 1 && components.first == title[...] ? components.dropFirst() : components[...]
                let target = staging.appendingPathComponent(pathComponents.joined(separator: "/")).standardizedFileURL
                guard target.path.hasPrefix(staging.path + "/") else { throw PluginFailure.invalid("文件路径无效") }
                let original = URL(fileURLWithPath: path).resolvingSymlinksInPath()
                let values = try original.resourceValues(forKeys: [.isRegularFileKey, .fileSizeKey])
                guard original.path.hasPrefix(root.path + "/"), values.isRegularFile == true, values.fileSize == size
                else { throw PluginFailure.invalid("原下载文件缺失或大小有变化") }
                try fm.createDirectory(at: target.deletingLastPathComponent(), withIntermediateDirectories: true)
                if choice == nil, presentation != nil {
                    // 本机标题目录与传输目录共享同一份字节，避免完成后再占一整份空间。
                    try fm.linkItem(at: original, to: target)
                } else {
                    try fm.copyItem(at: original, to: target)
                    guard try digest(original) == digest(target) else { throw PluginFailure.invalid("保存文件校验失败") }
                }
            }
            let visibleTitle = files.count == 1 && files[0]["name"].string == title ? (title as NSString).deletingPathExtension : title
            let usable = visibleTitle.components(separatedBy: CharacterSet(charactersIn: "/\\:").union(.controlCharacters)).joined(separator: "-")
                .trimmingCharacters(in: .whitespacesAndNewlines.union(CharacterSet(charactersIn: ".")))
            var base = String(usable.prefix(80))
            while base.utf8.count > 200 { base.removeLast() }
            let label = base.isEmpty ? "下载的资源" : base
            for number in 1...999 {
                try Task.checkCancellation()
                let name = number == 1 ? label : "\(label) (\(number))"
                let final = parent.appendingPathComponent(name, isDirectory: true)
                if fm.fileExists(atPath: final.path) { continue }
                do { try fm.moveItem(at: staging, to: final); return name }
                catch CocoaError.fileWriteFileExists { continue }
            }
            throw PluginFailure.invalid("下载文件夹重名过多")
        } catch { try? fm.removeItem(at: staging); throw error }
    }
}
