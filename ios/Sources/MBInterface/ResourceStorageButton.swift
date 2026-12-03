import MBFoundation
import SwiftUI

/// 下载位置由宿主校验，随后交给系统文件应用。
struct ResourceStorageButton: View {
    let source: PluginSource
    let state: ResourceDownload
    @Environment(\.openURL) private var openURL
    @State private var error: String?
    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Button("在文件中显示", systemImage: "folder") {
                Task {
                    do {
                        let folder = try await source.resourceStorageFolder(state)
                        #if os(iOS)
                        var address = URLComponents(url: folder, resolvingAgainstBaseURL: false)
                        address?.scheme = "shareddocuments"
                        guard let url = address?.url else { throw PluginFailure.invalid("无法打开下载目录") }
                        openURL(url) { accepted in
                            error = accepted ? nil : "无法打开文件 App；可在 文件 → 我的 iPhone → 山海 → Downloads 中访问下载内容"
                        }
                        #else
                        openURL(folder)
                        #endif
                    } catch { self.error = error.localizedDescription }
                }
            }.accessibilityIdentifier("resource-storage-folder")
            if let error { Text(error).font(.caption).foregroundStyle(.red) }
        }
    }
}
