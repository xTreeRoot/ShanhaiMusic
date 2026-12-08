import MBFoundation
import SwiftUI
import UniformTypeIdentifiers

struct AudioDownloadLocationPicker: View {
    let library: MediaLibrary
    @State private var name = "应用音频目录"
    @State private var choosing = false
    @State private var menu = false
    @State private var issue: String?

    var body: some View {
        Button { menu = true } label: {
            HStack {
                Text("下载位置").foregroundStyle(.primary)
                Spacer()
                Text(LocalizedStringKey(name)).foregroundStyle(.secondary).lineLimit(1)
                Image(systemName: "chevron.right").font(.caption).foregroundStyle(.secondary)
            }
        }.accessibilityIdentifier("audio-download-location")
        .task { name = (try? await library.downloadFolderName()) ?? name }
        .confirmationDialog("下载位置", isPresented: $menu) {
            Button("选择文件夹") { choosing = true }
            Button("使用应用音频目录") { select(nil) }
            Button("取消", role: .cancel) {}
        }
        .fileImporter(isPresented: $choosing, allowedContentTypes: [.folder]) { result in
            switch result { case .success(let url): select(url); case .failure(let error): issue = error.localizedDescription }
        }
        .alert("保存位置不可用", isPresented: Binding(get: { issue != nil }, set: { if !$0 { issue = nil } })) {
            Button("好") { issue = nil }
        } message: { Text(issue ?? "") }
    }
    private func select(_ url: URL?) {
        Task {
            do { try await library.selectDownloadFolder(url); name = try await library.downloadFolderName() }
            catch { issue = error.localizedDescription }
        }
    }
}
