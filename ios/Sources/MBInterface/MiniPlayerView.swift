import MBFoundation
import SwiftUI

struct MiniPlayerView: View {
    @Environment(\.dynamicTypeSize) private var typeSize
    @Environment(\.skinAccent) private var skinAccent
    @GestureState(resetTransaction: Transaction(animation: .spring(response: 0.28, dampingFraction: 0.82)))
    private var dragOffset: CGFloat = 0
    let playback: PlaybackModel
    var systemContainer = false
    var transitionEnabled = false
    let transitionNamespace: Namespace.ID
    let openQueue: () -> Void
    let dismissPlayback: () -> Void
    let open: () -> Void

    var body: some View {
        card
            .contentShape(Rectangle())
            .highPriorityGesture(DragGesture(minimumDistance: 14, coordinateSpace: .global)
                .updating($dragOffset) { value, offset, _ in
                    if value.translation.width < -abs(value.translation.height) { offset = value.translation.width }
                    else { offset = 0 }
                }
                .onEnded { value in
                    if value.translation.width <= -72, value.translation.width < -abs(value.translation.height) {
                        dismissPlayback()
                    }
                })
            .offset(x: dragOffset)
            .opacity(max(0.35, 1 + dragOffset / 240))
            .accessibilityAction(named: Text("停止播放")) { dismissPlayback() }
    }

    @ViewBuilder private var card: some View {
        if systemContainer {
            controls.padding(.horizontal, 12).padding(.vertical, 8)
        } else {
            controls
                .padding(8)
                .modifier(OceanPanel(radius: 22))
                .overlay(alignment: .bottomLeading) {
                    GeometryReader { area in
                        Capsule().fill(skinAccent.opacity(0.95)).frame(width: area.size.width * min(1, max(0, Double(playback.positionMilliseconds) / Double(max(1, playback.durationMilliseconds)))), height: 2).offset(y: area.size.height - 2)
                    }.clipped().allowsHitTesting(false).accessibilityHidden(true)
                }
                .clipShape(RoundedRectangle(cornerRadius: 22))
                .frame(maxWidth: 680).padding(.horizontal, 12).padding(.vertical, 5).frame(maxWidth: .infinity)
        }
    }

    private var controls: some View {
        HStack(spacing: 4) {
            if let track = playback.queue.current {
                Button(action: open) {
                    HStack(spacing: 8) {
                        ArtworkView(track: track, size: 44).modifier(CoverTransitionSource(enabled: transitionEnabled, namespace: transitionNamespace))
                        VStack(alignment: .leading, spacing: 4) {
                            Text(track.title).font(.subheadline.weight(.semibold)).lineLimit(1)
                            Text(playback.errorMessage ?? track.artist).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                        }
                        Spacer(minLength: 0)
                    }.frame(minHeight: 44).contentShape(Rectangle())
                }
                .accessibilityLabel("打开播放页，\(track.title)")
                Button { playback.toggle() } label: {
                    if playback.state == .loading { ProgressView().frame(width: 44, height: 44) }
                    else {
                        Image(systemName: playback.state == .playing ? "pause.fill" : "play.fill").frame(width: 36, height: 36)
                            .modifier(OceanPlayButton()).frame(width: 44, height: 44)
                    }
                }
                .accessibilityLabel(Text(playback.state == .playing ? "暂停" : "播放"))
                if playback.queue.tracks.count > 1 && !typeSize.isAccessibilitySize {
                    Button { playback.next() } label: {
                        Image(systemName: "forward.end.fill").frame(width: 44, height: 44).contentShape(Rectangle())
                    }.accessibilityLabel("下一首")
                }
                Button(action: openQueue) {
                    Image(systemName: "list.bullet").frame(width: 44, height: 44).contentShape(Rectangle())
                }.accessibilityLabel("播放队列")
                    .accessibilityValue("\(playback.queue.tracks.count)")
            }
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("mini-player")
    }
}
