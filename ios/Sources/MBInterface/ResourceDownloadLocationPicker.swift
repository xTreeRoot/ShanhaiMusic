import MBFoundation
import SwiftUI
import UniformTypeIdentifiers

struct ResourceDownloadLocationPicker: View {
    let source: PluginSource
    @State private var name = "山海 / Downloads"
    @State private var importing = false
    @State private var menu = false
    @State private var issue: String?
    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            Button { menu = true } label: { Label("默认保存位置：" + name, systemImage: "folder.badge.gearshape") }.font(.subheadline)
                .accessibilityIdentifier("resource-download-location")
            Text("新任务下载完成后会复制到所选文件夹。山海保留原文件供播放，旧任务位置不变。").font(.caption2).foregroundStyle(.secondary)
            if let issue { Text(issue).font(.caption).foregroundStyle(.red) }
        }
        .task { name = await source.runtime.resourceDownloadLocationName() }
        .confirmationDialog("默认保存位置", isPresented: $menu) {
            Button("选择文件夹") { importing = true }
            Button("使用山海默认目录") { set(nil) }
            Button("取消", role: .cancel) {}
        }
        .fileImporter(isPresented: $importing, allowedContentTypes: [.folder]) { result in
            switch result { case .success(let url): set(url); case .failure(let error): issue = error.localizedDescription }
        }
    }
    private func set(_ url: URL?) {
        Task {
            do { try await source.runtime.selectResourceDownloadLocation(url); name = await source.runtime.resourceDownloadLocationName(); issue = nil }
            catch { issue = error.localizedDescription }
        }
    }
}
