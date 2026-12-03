import MBFoundation
import SwiftUI
import UniformTypeIdentifiers

#if os(iOS)
struct UniversalVideoSurface: UIViewRepresentable {
    let engine: UniversalMediaEngine
    func makeUIView(context: Context) -> VLCVideoContainer {
        let view = VLCVideoContainer()
        view.backgroundColor = .black
        return view
    }
    func updateUIView(_ view: VLCVideoContainer, context: Context) { view.setEngine(engine) }
    static func dismantleUIView(_ view: VLCVideoContainer, coordinator: ()) { view.setEngine(nil) }
}

final class VLCVideoContainer: UIView {
    private weak var engine: UniversalMediaEngine?
    private var attachedForWindow = false

    func setEngine(_ next: UniversalMediaEngine?) {
        if engine !== next {
            if next != nil { engine?.detachVideoDrawable(from: self) }
            attachedForWindow = false
            engine = next
        }
        layoutDrawable()
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        if window == nil {
            attachedForWindow = false
        } else { layoutDrawable() }
    }

    override func layoutSubviews() { super.layoutSubviews(); layoutDrawable() }

    private func layoutDrawable() {
        guard let engine, window != nil, !bounds.isEmpty else { return }
        if attachedForWindow { engine.layoutVideoDrawable(in: self) }
        else {
            attachedForWindow = true
            engine.attachVideoDrawable(to: self)
        }
    }
}
#endif

struct UniversalVideoMenu: View {
    let video: VideoModel
    let playback: PlaybackModel
    @State private var importing = false
    @State private var failure: String?
    var body: some View {
        Menu {
            Menu("播放速度") {
                ForEach([0.5, 0.75, 1, 1.25, 1.5, 2], id: \.self) { value in
                    Button("\(value.formatted())×") { playback.universal?.setSpeed(Float(value)); video.universal?.setSpeed(Float(value)) }
                }
            }
            Menu("音轨") { ForEach(playback.universal?.tracks(subtitles: false) ?? []) { item in Button(item.name) { playback.universal?.selectTrack(item.id, subtitles: false) } } }
            Menu("字幕") {
                Button("关闭字幕") { video.universal?.selectTrack(-1, subtitles: true) }
                ForEach(video.universal?.tracks(subtitles: true) ?? []) { item in Button(item.name) { video.universal?.selectTrack(item.id, subtitles: true) } }
                Button("导入字幕文件") { importing = true }
            }
            Menu("画面比例") {
                Button("自动") { video.universal?.setAspect(nil) }
                ForEach(["16:9", "4:3", "1:1", "21:9"], id: \.self) { value in Button(value) { video.universal?.setAspect(value) } }
            }
            Button(video.universal?.hardware == true ? "切换软件解码" : "切换硬件解码") {
                if let engine = video.universal { engine.hardware.toggle(); video.retry() }
            }
        } label: { Image(systemName: "slider.horizontal.3").frame(width: 44, height: 44).contentShape(Rectangle()) }
            .accessibilityLabel("播放设置")
            .fileImporter(isPresented: $importing, allowedContentTypes: [.data, .text]) { result in
                do {
                    let url = try result.get()
                    let accessed = url.startAccessingSecurityScopedResource()
                    defer { if accessed { url.stopAccessingSecurityScopedResource() } }
                    let directory = FileManager.default.temporaryDirectory.appendingPathComponent("shanhai-subtitles", isDirectory: true)
                    try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
                    let destination = directory.appendingPathComponent(UUID().uuidString).appendingPathExtension(url.pathExtension)
                    let attributes = try FileManager.default.attributesOfItem(atPath: url.path)
                    guard (attributes[.size] as? NSNumber)?.intValue ?? 0 <= 8 * 1024 * 1024 else { throw CocoaError(.fileReadTooLarge) }
                    try FileManager.default.copyItem(at: url, to: destination)
                    try video.universal?.addSubtitle(destination)
                } catch { failure = error.localizedDescription }
            }
            .alert("字幕加载失败", isPresented: Binding(get: { failure != nil }, set: { if !$0 { failure = nil } })) { Button("好") { failure = nil } } message: { Text(failure ?? "") }
    }
}
