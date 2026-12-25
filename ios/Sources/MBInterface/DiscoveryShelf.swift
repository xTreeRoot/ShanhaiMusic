import MBFoundation
import SwiftUI

/// 单行横滑，保留下一张封面的边缘作为滚动提示。
struct DiscoveryShelf<Content: View>: View {
    let count: Int
    @ViewBuilder let content: (Int) -> Content
    @ScaledMetric(relativeTo: .subheadline) private var width = 134.0

    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            LazyHStack(alignment: .top, spacing: 14) {
                ForEach(0..<count, id: \.self) { index in
                    content(index).frame(width: min(202, width), alignment: .topLeading)
                }
            }.scrollTargetLayout().padding(.horizontal, 20)
        }.scrollTargetBehavior(.viewAligned)
            .scrollBounceBehavior(.basedOnSize, axes: .horizontal)
    }
}

struct DiscoveryFeature: View {
    let section: String
    let track: Track
    let count: Int
    let play: () -> Void

    var body: some View {
        Button(action: play) {
            VStack(alignment: .leading, spacing: 8) {
                Label(LocalizedStringKey(section.isEmpty ? "发现" : section), systemImage: "sparkles")
                    .font(.caption.weight(.medium)).lineLimit(1)
                    .padding(.horizontal, 10).padding(.vertical, 6)
                    .background(.black.opacity(0.22), in: Capsule())
                    .overlay { Capsule().strokeBorder(.white.opacity(0.26)) }
                Spacer(minLength: 36)
                HStack(alignment: .bottom, spacing: 14) {
                    VStack(alignment: .leading, spacing: 6) {
                        Text(track.title).font(.title.bold()).lineLimit(2).multilineTextAlignment(.leading)
                        HStack {
                            if !track.artist.isEmpty { Text(track.artist).lineLimit(1); Text("·") }
                            Text("\(count) 首").fixedSize()
                        }.font(.subheadline).foregroundStyle(.white.opacity(0.86))
                    }
                    Spacer(minLength: 0)
                    Image(systemName: "play.fill").font(.title3)
                        .foregroundStyle(Color(red: 0.04, green: 0.14, blue: 0.21))
                        .frame(width: 46, height: 46).background(.white, in: Circle())
                }
            }.foregroundStyle(.white).padding(19)
                .frame(maxWidth: .infinity, minHeight: 184, alignment: .leading)
                .background {
                    Image("TideSurf").resizable().scaledToFill()
                        .overlay(LinearGradient(colors: [.black.opacity(0.04), .black.opacity(0.54)], startPoint: .top, endPoint: .bottom))
                }
                .clipShape(RoundedRectangle(cornerRadius: 24, style: .continuous))
                .contentShape(Rectangle())
        }.buttonStyle(.plain).accessibilityLabel("播放精选 \(track.title)").padding(.horizontal, 20)
    }
}
