import SwiftUI

/// 原生音乐页面共用的颜色与间距，内容层级不依赖固定背景或字体尺寸。
enum MBTheme {
    #if os(iOS)
    static let accent = Color(uiColor: UIColor { traits in
        traits.userInterfaceStyle == .dark
            ? UIColor(red: 0.38, green: 0.906, blue: 0.95, alpha: 1)
            : UIColor(red: 0, green: 0.463, blue: 0.518, alpha: 1)
    })
    static let background = Color(uiColor: UIColor { traits in
        traits.userInterfaceStyle == .dark
            ? UIColor(red: 0.027, green: 0.075, blue: 0.133, alpha: 1)
            : UIColor(red: 0.929, green: 0.969, blue: 0.984, alpha: 1)
    })
    static let grouped = background
    static let surface = Color(uiColor: UIColor { traits in
        traits.userInterfaceStyle == .dark
            ? UIColor(red: 0.085, green: 0.155, blue: 0.225, alpha: 1) : .white
    })
    #else
    static let accent = Color(nsColor: .systemTeal)
    static let background = Color(nsColor: .windowBackgroundColor)
    static let grouped = Color(nsColor: .underPageBackgroundColor)
    static let surface = Color(nsColor: .controlBackgroundColor)
    #endif
    static let artworkGradient = LinearGradient(
        colors: [Color(red: 0.06, green: 0.56, blue: 0.68), Color(red: 0.06, green: 0.15, blue: 0.32)],
        startPoint: .topLeading, endPoint: .bottomTrailing
    )
}

struct MusicSectionHeading: View {
    let title: String
    var subtitle: String? = nil
    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(LocalizedStringKey(title)).font(.headline.bold()).foregroundStyle(.primary)
            if let subtitle { Text(LocalizedStringKey(subtitle)).font(.subheadline).foregroundStyle(.secondary) }
        }.frame(maxWidth: .infinity, alignment: .leading)
    }
}

struct MusicActionLabel: View {
    let title: String
    let symbol: String
    var body: some View {
        Label(LocalizedStringKey(title), systemImage: symbol)
            .font(.subheadline.weight(.semibold)).frame(maxWidth: .infinity, minHeight: 44)
    }
}

/// 错误和重试在同一位置呈现，保留已加载的内容。
struct MusicErrorRow: View {
    let message: String
    let retry: () -> Void
    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Label(LocalizedStringKey(message), systemImage: "exclamationmark.circle").font(.subheadline).foregroundStyle(.secondary)
            Button("重试", action: retry).buttonStyle(.bordered).frame(minHeight: 44)
        }.padding(.vertical, 8)
    }
}


struct MusicGroupedList: ViewModifier {
    func body(content: Content) -> some View {
        #if os(iOS)
        content.listStyle(.insetGrouped).modifier(SkinSurface(defaultColor: MBTheme.grouped, list: true))
        #else
        content.listStyle(.inset).modifier(SkinSurface(defaultColor: MBTheme.grouped, list: true))
        #endif
    }
}

/// 半透明面板保留背景色差，照片皮肤沿用原有透明度。
struct OceanPanel: ViewModifier {
    var radius: CGFloat = 20
    @Environment(\.backgroundSkinImage) private var image
    @Environment(\.colorScheme) private var scheme
    @Environment(\.accessibilityReduceTransparency) private var opaque

    func body(content: Content) -> some View {
        let shape = RoundedRectangle(cornerRadius: radius, style: .continuous)
        let opacity = opaque ? 1.0 : image == nil ? 0.82 : 0.35
        content.background(MBTheme.surface.opacity(opacity), in: shape)
            .overlay {
                shape.strokeBorder(.white.opacity(scheme == .dark ? 0.13 : 0.8), lineWidth: 1)
                    .allowsHitTesting(false)
            }
    }
}

/// 原生列表保留左滑、拖动排序和分页，在详情页透出同一张背景。
struct OceanDetailRows: ViewModifier {
    func body(content: Content) -> some View {
        content.listRowBackground(Color.clear).listRowSeparator(.hidden)
            .listRowInsets(EdgeInsets(top: 5, leading: 16, bottom: 5, trailing: 16))
    }
}

struct OceanOrb: View {
    var body: some View {
        Image("OceanOrb").resizable().scaledToFit()
            .shadow(color: .cyan.opacity(0.32), radius: 26, y: 8)
            .accessibilityHidden(true).allowsHitTesting(false)
    }
}

struct OceanPlayButton: ViewModifier {
    @Environment(\.skinAccent) private var accent
    @Environment(\.self) private var environment

    func body(content: Content) -> some View {
        let ink = accent.legibleInk(in: environment)
        content.foregroundStyle(ink).tint(ink)
            .background(accent, in: Circle())
            .shadow(color: accent.opacity(0.25), radius: 9, y: 4)
    }
}

extension Color {
    func legibleInk(in environment: EnvironmentValues) -> Color {
        let rgb = resolve(in: environment)
        let luminance = 0.2126 * rgb.linearRed + 0.7152 * rgb.linearGreen + 0.0722 * rgb.linearBlue
        return luminance > 0.18 ? .black : .white
    }
}

/// 亮青色和用户选取的浅色主题都需要深色按钮文字。
struct AccentButton: ViewModifier {
    @Environment(\.self) private var environment

    func body(content: Content) -> some View {
        content.buttonStyle(.borderedProminent)
            .foregroundStyle(environment.skinAccent.legibleInk(in: environment))
    }
}
