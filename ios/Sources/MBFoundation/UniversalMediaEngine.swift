import AVFoundation
import Foundation
#if canImport(MobileVLCKit)
@preconcurrency import MobileVLCKit
import UIKit
#endif

public struct MediaTrackOption: Identifiable, Sendable {
    public let id: Int32
    public let name: String
}

/// VLC 解码仍由山海的队列和时间线控制，音频与静音画面分别服从现有同步合同。
@MainActor public final class UniversalMediaEngine: AudioEngine, AudioEngineStreaming {
    public var onUpdate: (() -> Void)?
    public var hardware: Bool {
        get { UserDefaults.standard.object(forKey: "universalHardware") as? Bool ?? true }
        set { UserDefaults.standard.set(newValue, forKey: "universalHardware") }
    }
    public var speed: Float = 1
    private var requestedVolume: Double = 1
    private var polling: Task<Void, Never>?
    private var loaded = false
    private var subtitleFiles: [URL] = []
    private let muted: Bool
    #if canImport(MobileVLCKit)
    public let player = VLCMediaPlayer(options: ["--no-video-title-show"])
    private lazy var videoDrawable = UIView()

    public func attachVideoDrawable(to container: UIView) {
        guard muted, container.window != nil, container.bounds.width > 0, container.bounds.height > 0 else { return }
        if videoDrawable.superview !== container {
            videoDrawable.removeFromSuperview()
            videoDrawable.frame = container.bounds
            videoDrawable.autoresizingMask = [.flexibleWidth, .flexibleHeight]
            container.addSubview(videoDrawable)
        }
        if (player.drawable as? UIView) !== videoDrawable { player.drawable = videoDrawable }
    }

    public func layoutVideoDrawable(in container: UIView) {
        if videoDrawable.superview === container { videoDrawable.frame = container.bounds }
    }

    public func detachVideoDrawable(from container: UIView) {
        if videoDrawable.superview === container { videoDrawable.removeFromSuperview() }
    }

    private var hasVideoOutput: Bool {
        muted && videoDrawable.window != nil && player.hasVideoOut && player.videoSize.width > 0 && player.videoSize.height > 0
    }
    #endif
    public init(muted: Bool = false) { self.muted = muted }
    public func load(url: URL, at milliseconds: Int64) async throws {
        try await load(resource: MediaResource(url: url, headers: [:], fileExtension: url.pathExtension, universal: true), at: milliseconds)
    }
    public func load(resource: MediaResource, at milliseconds: Int64) async throws {
        stop()
        #if canImport(MobileVLCKit)
        let media = VLCMedia(url: resource.url)
        var options: [String: Any] = ["network-caching": 1200, "avcodec-hw": hardware ? "any" : "none", "start-time": Double(milliseconds) / 1000]
        for (name, value) in resource.headers {
            guard !value.contains("\r"), !value.contains("\n") else { throw PluginFailure.invalid("Invalid media header") }
            switch name.lowercased() {
            case "user-agent": options["http-user-agent"] = value
            case "referer": options["http-referrer"] = value
            case "cookie": options["http-cookie"] = value
            default: throw PluginFailure.invalid("libVLC does not support this media header")
            }
        }
        options[muted ? "no-audio" : "no-video"] = true
        media.addOptions(options)
        do {
            if muted {
                // 导航转场期间 SwiftUI 可能先建零尺寸视图，等它真实挂到窗口再启动视频解码。
                for _ in 0..<150 {
                    try Task.checkCancellation()
                    if videoDrawable.window != nil, !videoDrawable.bounds.isEmpty { break }
                    try await Task.sleep(for: .milliseconds(100))
                }
                guard videoDrawable.window != nil, !videoDrawable.bounds.isEmpty else { throw MediaStreamingFailure.unplayable }
            }
            player.media = media
            player.audio?.isMuted = true
            player.play()
            for _ in 0..<300 {
                try Task.checkCancellation()
                if player.state == .error { throw MediaStreamingFailure.unplayable }
                let audioReady = player.isPlaying || player.state == .playing || player.state == .paused
                if muted ? hasVideoOutput : audioReady {
                    loaded = true
                    if milliseconds > 0 { seek(to: milliseconds) }
                    if !muted { player.pause() }
                    polling = Task { [weak self] in
                        while !Task.isCancelled {
                            do { try await Task.sleep(for: .milliseconds(200)) } catch { return }
                            self?.onUpdate?()
                        }
                    }
                    return
                }
                try await Task.sleep(for: .milliseconds(100))
            }
            throw MediaStreamingFailure.unplayable
        } catch { stop(); throw error }
        #else
        throw MediaStreamingFailure.unplayable
        #endif
    }
    public func play() throws {
        #if os(iOS)
        try AVAudioSession.sharedInstance().setCategory(.playback, mode: .default)
        try AVAudioSession.sharedInstance().setActive(true)
        #endif
        #if canImport(MobileVLCKit)
        player.audio?.isMuted = muted
        player.audio?.volume = Int32(requestedVolume * 100)
        player.play(); player.rate = speed
        #endif
    }
    public func pause() {
        #if canImport(MobileVLCKit)
        player.pause()
        #endif
    }
    public func stop() {
        polling?.cancel(); polling = nil; loaded = false
        for url in subtitleFiles { try? FileManager.default.removeItem(at: url) }; subtitleFiles = []
        #if canImport(MobileVLCKit)
        player.stop(); player.media = nil
        #endif
    }
    public func seek(to milliseconds: Int64) {
        #if canImport(MobileVLCKit)
        player.time = VLCTime(int: Int32(clamping: max(0, milliseconds)))
        #endif
    }
    public func setVolume(_ volume: Double) {
        requestedVolume = min(1, max(0, volume))
        #if canImport(MobileVLCKit)
        player.audio?.volume = Int32(requestedVolume * 100)
        #endif
    }
    public func snapshot() -> AudioEngineSnapshot {
        #if canImport(MobileVLCKit)
        return AudioEngineSnapshot(positionMilliseconds: Int64(player.time.intValue ?? 0), durationMilliseconds: Int64(player.media?.length.intValue ?? 0),
            finished: player.state == .ended, errorMessage: player.state == .error ? "libVLC 无法播放此资源" : nil,
            buffering: player.state == .opening || (player.state == .buffering && !player.isPlaying && !(muted && player.hasVideoOut)))
        #else
        return AudioEngineSnapshot(positionMilliseconds: 0, durationMilliseconds: 0, errorMessage: "当前系统不支持此解码器")
        #endif
    }
    public var aspectRatio: Double? {
        #if canImport(MobileVLCKit)
        let size = player.videoSize
        if size.width > 0, size.height > 0 { return Double(size.width / size.height) }
        #endif
        return nil
    }
    public func sync(position: Int64, playing: Bool) {
        let current = snapshot().positionMilliseconds
        if abs(current - position) > (playing ? 1000 : 150) { seek(to: position) }
        #if canImport(MobileVLCKit)
        if playing { if player.isPlaying != true { try? play() }; player.rate = speed } else if player.isPlaying == true { pause() }
        #endif
    }
    public func tracks(subtitles: Bool) -> [MediaTrackOption] {
        #if canImport(MobileVLCKit)
        let ids = (subtitles ? player.videoSubTitlesIndexes : player.audioTrackIndexes) as? [NSNumber] ?? []
        let names = (subtitles ? player.videoSubTitlesNames : player.audioTrackNames) as? [String] ?? []
        return zip(ids, names).map { MediaTrackOption(id: $0.int32Value, name: $1) }
        #else
        return []
        #endif
    }
    public func selectTrack(_ id: Int32, subtitles: Bool) {
        #if canImport(MobileVLCKit)
        if subtitles { player.currentVideoSubTitleIndex = id } else { player.currentAudioTrackIndex = id }
        #endif
    }
    public func setSpeed(_ value: Float) { speed = value
        #if canImport(MobileVLCKit)
        player.rate = value
        #endif
    }
    public func addSubtitle(_ url: URL) throws {
        #if canImport(MobileVLCKit)
        guard player.addPlaybackSlave(url, type: .subtitle, enforce: true) == 0 else { throw PluginFailure.invalid("字幕加载失败") }
        if url.isFileURL, url.deletingLastPathComponent().lastPathComponent == "shanhai-subtitles" { subtitleFiles.append(url) }
        #endif
    }
    public func setAspect(_ ratio: String?) {
        #if canImport(MobileVLCKit)
        if let ratio { ratio.withCString { player.videoAspectRatio = UnsafeMutablePointer(mutating: $0) } }
        else { player.videoAspectRatio = nil }
        #endif
    }
}
