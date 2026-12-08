import MBFoundation
import SwiftUI

private struct FusionTrackAction: EnvironmentKey {
    static let defaultValue: (@MainActor (Track) -> Void)? = nil
}

extension EnvironmentValues {
    var addToFusion: (@MainActor (Track) -> Void)? {
        get { self[FusionTrackAction.self] }
        set { self[FusionTrackAction.self] = newValue }
    }
}

private func libraryBackground(_ scheme: ColorScheme) -> Color {
    scheme == .dark ? MBTheme.background : Color(red: 1, green: 0.992, blue: 0.980)
}

struct LibrarySurface: ViewModifier {
    var list = false
    @Environment(\.colorScheme) private var scheme

    func body(content: Content) -> some View {
        content.modifier(SkinSurface(defaultColor: libraryBackground(scheme), list: list))
            .scrollContentBackground(list ? .hidden : .automatic)
    }
}

struct LibraryPlaylistCard: View {
    let title: String
    let subtitle: String
    var artwork: Track?
    @Environment(\.skinAccent) private var accent
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            GeometryReader { proxy in
                if let artwork, artwork.artworkURL != nil {
                    RemoteArtwork(track: artwork)
                        .frame(width: proxy.size.width, height: proxy.size.height)
                        .clipped()
                } else {
                    Rectangle().fill(accent.opacity(0.12))
                        .overlay { Image(systemName: "music.note.list").font(.title2).foregroundStyle(accent) }
                }
            }.aspectRatio(2.06, contentMode: .fit)
            VStack(alignment: .leading, spacing: 4) {
                Text(title).font(.subheadline.weight(.semibold)).lineLimit(1).foregroundStyle(.primary)
                Text(subtitle).font(.caption).lineLimit(1).foregroundStyle(.secondary)
            }.frame(maxWidth: .infinity, alignment: .leading).padding(8)
        }
        .background(scheme == .dark ? MBTheme.surface : Color(red: 1, green: 0.993, blue: 0.982),
                    in: RoundedRectangle(cornerRadius: 10))
        .clipShape(RoundedRectangle(cornerRadius: 10))
        .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(Color.primary.opacity(0.10)) }
        .contentShape(Rectangle())
    }
}

let libraryPlaylistColumns = [GridItem(.adaptive(minimum: 145), spacing: 8, alignment: .top)]

struct LibraryShelfHeader: View {
    let title: String
    var actionTitle: String?
    var actionIcon = "plus"
    var action: (() -> Void)?

    var body: some View {
        HStack(spacing: 8) {
            Text(LocalizedStringKey(title)).font(.headline).accessibilityAddTraits(.isHeader)
            Spacer(minLength: 4)
            if let actionTitle, let action {
                Button(action: action) {
                    LibraryActionGlyph(icon: actionIcon)
                }.buttonStyle(.plain).accessibilityLabel(Text(LocalizedStringKey(actionTitle)))
            }
        }.frame(minHeight: 32)
    }
}

struct LibraryFilter: View {
    let title: String
    let selected: Bool
    let action: () -> Void
    @Environment(\.skinAccent) private var accent

    var body: some View {
        Button(action: action) {
            Text(title).font(.caption.weight(.semibold)).lineLimit(1)
                .padding(.horizontal, 8).padding(.vertical, 6)
                .foregroundStyle(selected ? accent : Color.secondary)
                .background(selected ? accent.opacity(0.12) : Color.clear, in: Capsule())
        }.buttonStyle(.plain)
            .accessibilityAddTraits(selected ? .isSelected : [])
    }
}

enum FusionLibraryRoute: Hashable {
    case fusion(String), platform(FusionLink)
}

struct FusionLibrarySections: View {
    let model: FusionLibraryModel
    let plugins: PluginModel
    let create: () -> Void
    let addPlatform: () -> Void
    let open: (FusionLibraryRoute) -> Void
    @State private var filter: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            VStack(alignment: .leading, spacing: 6) {
                LibraryShelfHeader(title: "融合歌单", actionTitle: "新建融合歌单", action: create)
                LazyVGrid(columns: libraryPlaylistColumns, alignment: .leading, spacing: 8) {
                    ForEach(model.document.playlists) { list in
                        Button { open(.fusion(list.id)) } label: {
                            LibraryPlaylistCard(title: list.title,
                                                subtitle: libraryCount(list.tracks.count, videos: list.tracks.filter { $0.kind == "video" }.count),
                                                artwork: cardArtwork(list.artwork, id: list.id, title: list.title))
                        }.buttonStyle(.plain).accessibilityLabel(list.title)
                    }
                }
            }
            VStack(alignment: .leading, spacing: 6) {
                LibraryShelfHeader(title: "平台歌单", actionTitle: "添加平台歌单", actionIcon: "puzzlepiece", action: addPlatform)
                let platforms = model.document.links.map(\.source).reduce(into: [String]()) { result, item in
                    if !result.contains(item) { result.append(item) }
                }
                let active = filter.flatMap { platforms.contains($0) ? $0 : nil }
                if !platforms.isEmpty {
                    ScrollView(.horizontal) {
                        HStack(spacing: 4) {
                            LibraryFilter(title: "全部", selected: active == nil) { filter = nil }
                            ForEach(platforms, id: \.self) { id in
                                LibraryFilter(title: plugins.sources[id]?.displayName ?? id, selected: active == id) { filter = id }
                            }
                        }
                    }.scrollIndicators(.hidden)
                }
                if model.document.links.isEmpty {
                    Text("暂无平台歌单").font(.caption).foregroundStyle(.secondary)
                } else {
                    LazyVGrid(columns: libraryPlaylistColumns, alignment: .leading, spacing: 8) {
                        ForEach(model.document.links.filter { active == nil || $0.source == active }, id: \.reference) { link in
                            Button { open(.platform(link)) } label: {
                                let source = plugins.sources[link.source]?.displayName ?? link.source
                                let detail = (link.count ?? 0) > 0 ? "\(source) · \(link.count ?? 0) 项" : source
                                LibraryPlaylistCard(title: link.title, subtitle: detail,
                                                    artwork: model.artwork[link.reference] ?? cardArtwork(link.artwork, id: link.id, title: link.title))
                            }.buttonStyle(.plain).accessibilityLabel(link.title)
                        }
                    }
                }
                Color.clear.frame(height: 0).task(id: model.document.links) { await model.loadArtwork(plugins: plugins.sources) }
                if model.isBusy { ProgressView() }
                if let message = model.message { Text(message).font(.caption).foregroundStyle(.secondary) }
            }
        }
    }
}

func libraryCount(_ total: Int, videos: Int = 0) -> String {
    if videos == 0 { return "\(total) 首歌曲" }
    if total == videos { return "\(videos) 个视频" }
    return "\(total - videos) 首歌曲 · \(videos) 个视频"
}

enum LibraryItemKind: String, CaseIterable {
    case all = "全部", audio = "歌曲", video = "视频"
    func includes(video: Bool) -> Bool { self == .all || (self == .video) == video }
}

struct LibraryItemsHeader: View {
    @Binding var kind: LibraryItemKind

    var body: some View {
        HStack(spacing: 5) {
            Text("歌单条目").font(.headline).accessibilityAddTraits(.isHeader)
            Spacer(minLength: 6)
            ForEach(LibraryItemKind.allCases, id: \.self) { item in
                LibraryFilter(title: item.rawValue, selected: kind == item) { kind = item }
            }
        }.padding(.top, 9)
    }
}

struct LibraryPlaylistBanner<Actions: View>: View {
    let title: String
    let subtitle: String
    let artwork: Track?
    @ViewBuilder var actions: () -> Actions

    var body: some View {
        VStack(alignment: .leading, spacing: 7) {
            Text(title).font(.largeTitle.weight(.heavy)).lineLimit(2)
            Text(subtitle).font(.subheadline).foregroundStyle(.white.opacity(0.85))
            actions().padding(.top, 5)
        }
        .foregroundStyle(.white)
        .padding(16)
        .frame(maxWidth: .infinity, minHeight: 218, alignment: .bottomLeading)
        .background {
            if let artwork, artwork.artworkURL != nil {
                RemoteArtwork(track: artwork)
                    .overlay {
                        LinearGradient(stops: [.init(color: Color(red: 0.16, green: 0.12, blue: 0.16), location: 0),
                                               .init(color: .black.opacity(0.55), location: 0.38),
                                               .init(color: .black.opacity(0.06), location: 1)],
                                       startPoint: .bottom, endPoint: .top)
                    }
            } else {
                Color(red: 0.22, green: 0.13, blue: 0.18)
                    .overlay {
                        LinearGradient(colors: [Color(red: 0.67, green: 0.40, blue: 0.39), .clear],
                                       startPoint: .topTrailing, endPoint: .bottomLeading)
                    }
            }
        }
        .clipShape(RoundedRectangle(cornerRadius: 13))
    }
}

struct LibraryActionGlyph: View {
    enum Tone { case standard, cover, primaryCover }

    let icon: String
    var tone = Tone.standard

    var body: some View {
        let ink: Color = switch tone {
        case .standard: Color.primary
        case .cover: Color.white
        case .primaryCover: Color(red: 0.21, green: 0.14, blue: 0.16)
        }
        let fill: Color = switch tone {
        case .standard: Color.primary.opacity(0.055)
        case .cover: Color.white.opacity(0.16)
        case .primaryCover: Color(red: 1, green: 0.97, blue: 0.94)
        }
        Image(systemName: icon)
            .font(.system(size: 16, weight: .semibold))
            .foregroundStyle(ink)
            .frame(width: 36, height: 36)
            .background(fill, in: Circle())
            .frame(width: 44, height: 44)
            .contentShape(Rectangle())
    }
}

struct LibraryTopBar<Actions: View>: View {
    let title: String
    var back: (() -> Void)?
    @ViewBuilder var actions: () -> Actions
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        HStack(spacing: 8) {
            if let back {
                Button(action: back) {
                    LibraryActionGlyph(icon: "chevron.left")
                }.buttonStyle(.plain).accessibilityLabel("返回资料库")
            }
            Text(LocalizedStringKey(title)).font(.subheadline.bold()).accessibilityAddTraits(.isHeader)
            Spacer(minLength: 8)
            actions()
        }
        .padding(.horizontal, 16)
        .frame(height: 48)
        .background(libraryBackground(scheme))
        .overlay(alignment: .bottom) { Divider().opacity(0.50) }
    }
}

struct LibraryBarHidden: ViewModifier {
    func body(content: Content) -> some View {
        #if os(iOS)
        content.toolbar(.hidden, for: .navigationBar)
        #else
        content
        #endif
    }
}

struct LibraryDetailNavigation: ViewModifier {
    let title: String
    var nativeBar = false
    @Environment(\.dismiss) private var dismiss

    func body(content: Content) -> some View {
        if nativeBar {
            content.navigationTitle(LocalizedStringKey(title))
                .modifier(CompactRootNavigation())
                #if os(iOS)
                .toolbar(.visible, for: .navigationBar)
                #endif
                .navigationBarBackButtonHidden()
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("返回资料库", systemImage: "chevron.left") { dismiss() }.labelStyle(.iconOnly)
                    }
                }
        } else {
            content.modifier(LibraryBarHidden())
                .safeAreaInset(edge: .top, spacing: 0) {
                    LibraryTopBar(title: title, back: { dismiss() }) { EmptyView() }
                }
        }
    }
}

private struct LibraryRowButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label.opacity(configuration.isPressed ? 0.72 : 1)
    }
}

private struct LibraryMediaLabel: View {
    let track: Track
    let source: String
    let status: String
    let ready: Bool
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        let kind = track.resourceType == "video" || (track.videoWidth ?? 0) > 0 ? "视频" : "歌曲"
        let detail = [track.artist, kind, source].filter { !$0.isEmpty }.joined(separator: " · ")
        HStack(spacing: 9) {
            ArtworkView(track: track, size: 36)
            VStack(alignment: .leading, spacing: 3) {
                Text(track.title).font(.subheadline.weight(.semibold)).lineLimit(1).foregroundStyle(.primary)
                HStack(spacing: 5) {
                    Text(detail).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                    CachedAudioBadge(track: track).fixedSize()
                }
            }.frame(maxWidth: .infinity, alignment: .leading)
            Label(status, systemImage: ready ? "checkmark.circle" : "info.circle")
                .font(.caption2.weight(.semibold)).lineLimit(2)
                .foregroundStyle(scheme == .dark ? (ready ? .mint : .yellow) :
                    (ready ? Color(red: 0.16, green: 0.38, blue: 0.30) : Color(red: 0.52, green: 0.35, blue: 0.12)))
                .frame(maxWidth: 105, alignment: .trailing)
                .fixedSize(horizontal: true, vertical: false)
        }.frame(minHeight: 52).contentShape(Rectangle())
            .accessibilityElement(children: .ignore).accessibilityLabel([track.title, detail, status].joined(separator: ", "))
    }
}

private func cardArtwork(_ url: String?, id: String, title: String) -> Track? {
    guard let url = url.flatMap(URL.init(string:)) else { return nil }
    return Track(sourceID: "fusion", sourceTrackID: id, title: title, artist: "", artworkURL: url)
}

struct FusionPlatformPicker: View {
    let model: FusionLibraryModel
    let node: PlatformDataModel
    let plugins: PluginModel
    let saved: (String?) -> Void
    var targetID: String? = nil
    @State private var sourceID = ""
    @State private var choices: [FusionLink] = []
    @State private var selected: [FusionLink] = []
    @State private var failure: String?
    @State private var naming = false
    @State private var name = ""
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            List {
                Picker("平台", selection: $sourceID) {
                    Text("选择平台").tag("")
                    ForEach(plugins.sources.keys.sorted(), id: \.self) { id in
                        Text(plugins.sources[id]?.displayName ?? id).tag(id)
                    }
                }
                ForEach(choices, id: \.reference) { link in
                    Button {
                        if let index = selected.firstIndex(where: { $0.reference == link.reference }) { selected.remove(at: index) }
                        else { selected.append(link) }
                    } label: {
                        HStack {
                            Text(link.title)
                            Spacer()
                            if selected.contains(where: { $0.reference == link.reference }) { Image(systemName: "checkmark") }
                        }
                    }
                }
                if model.isBusy { ProgressView() }
                if let message = failure ?? model.message { Text(message).font(.caption).foregroundStyle(.secondary) }
                Section {
                    if let targetID {
                        Button("添加到当前融合歌单") {
                            Task { if await model.addPlaylists(selected, to: targetID, plugins: plugins.sources, node: node) { saved(targetID) } }
                        }.disabled(selected.isEmpty || model.isBusy)
                    } else {
                    Button("分别加入资料库") { Task { if await model.link(selected, node: node) { saved(nil) } } }
                        .disabled(selected.isEmpty || model.isBusy)
                    Button("合并为一个歌单") { name = ""; naming = true }.disabled(selected.count < 2 || model.isBusy)
                    }
                } header: { Text("已选 \(selected.count) 份歌单") }
            }
            .navigationTitle(targetID == nil ? "添加平台歌单" : "添加到融合歌单")
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("取消") { dismiss() } } }
            .task(id: sourceID) {
                choices = []
                failure = nil
                guard let plugin = plugins.sources[sourceID] else { return }
                do {
                    let lists = try await plugin.fusionPlaylists()
                    try Task.checkCancellation()
                    choices = lists
                } catch is CancellationError {} catch { failure = error.localizedDescription }
            }
            .alert("合并平台歌单", isPresented: $naming) {
                TextField("歌单名称", text: $name)
                Button("取消", role: .cancel) {}
                Button("合并") {
                    Task { if let id = await model.merge(selected, title: name, plugins: plugins.sources, node: node) { saved(id) } }
                }.disabled(name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }
    }
}

struct FusionPlaylistDetail: View {
    let id: String
    let model: FusionLibraryModel
    let node: PlatformDataModel
    let plugins: PluginModel
    let library: LocalLibraryModel
    let media: MediaLibrary
    let select: ([Track], Int) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var renaming = false
    @State private var adding = false
    @State private var name = ""

    @State private var kind = LibraryItemKind.all

    var body: some View {
        if let list = model.document.playlists.first(where: { $0.id == id }) {
            let visible = list.tracks.filter { kind.includes(video: $0.kind == "video") }
            let playable = visible.map { entry -> Track? in
                if entry.device != nil { return model.localTrack(entry, node: node, library: library) }
                return plugins.sources[entry.source] == nil ? nil : entry.playable
            }
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 5) {
                    LibraryPlaylistBanner(title: list.title,
                                          subtitle: libraryCount(list.tracks.count, videos: list.tracks.filter { $0.kind == "video" }.count) + " · 融合歌单",
                                          artwork: cardArtwork(list.artwork, id: list.id, title: list.title)) {
                        HStack(spacing: 8) {
                            Button { adding = true } label: { LibraryActionGlyph(icon: "plus", tone: .primaryCover) }
                                .buttonStyle(.plain).accessibilityLabel("添加条目")
                            Menu {
                                Button("重命名", systemImage: "pencil") { name = list.title; renaming = true }
                            } label: {
                                LibraryActionGlyph(icon: "ellipsis", tone: .cover)
                            }.buttonStyle(.plain).accessibilityLabel("歌单操作")
                        }.disabled(model.isBusy)
                    }
                    LibraryItemsHeader(kind: $kind)
                    SongListActions(tracks: playable.compactMap { $0 }) { let tracks = playable.compactMap { $0 }; if !tracks.isEmpty { select(tracks, 0) } }
                    if visible.isEmpty { Text("暂无条目").font(.subheadline).foregroundStyle(.secondary).padding(.vertical, 8) }
                    ForEach(Array(visible.enumerated()), id: \.element.reference) { offset, item in
                        trackRow(item, offset: offset, playable: playable)
                        Divider()
                    }
                    if model.isBusy { ProgressView() }
                    if let message = model.message { Text(message).font(.caption).foregroundStyle(.secondary) }
                }.padding(.horizontal, 16).padding(.top, 4).padding(.bottom, 20)
            }
            .modifier(LibrarySurface())
            .modifier(LibraryDetailNavigation(title: "融合歌单"))
            .sheet(isPresented: $adding) { FusionPlatformPicker(model: model, node: node, plugins: plugins, saved: { _ in adding = false }, targetID: id) }
            .alert("重命名歌单", isPresented: $renaming) {
                TextField("歌单名称", text: $name)
                Button("取消", role: .cancel) {}
                Button("保存") { Task { _ = await model.rename(id, to: name, node: node) } }
            }
        }
    }

    private func trackRow(_ item: FusionTrack, offset: Int, playable: [Track?]) -> some View {
        let ready = playable[offset] != nil
        let source = item.device == nil ? (plugins.sources[item.source]?.displayName ?? item.source) : (ready ? "本机" : "")
        let label = LibraryMediaLabel(track: item.playable, source: source, status: status(item, playable: ready), ready: ready)
        return HStack(spacing: 6) {
            Button {
                if ready {
                    let index = playable.prefix(offset).compactMap { $0 }.count
                    select(playable.compactMap { $0 }, index)
                    dismiss()
                } else if item.media != nil {
                    Task {
                        if let track = await model.fetchMedia(item, node: node, library: media) {
                            select([track], 0)
                            dismiss()
                        }
                    }
                }
            } label: { label }
                .buttonStyle(LibraryRowButtonStyle())
                .accessibilityIdentifier("fusion-track-" + item.source + "-" + item.id)
                .disabled(model.isBusy || (!ready && item.media == nil))
            Menu {
                Button("从歌单移除", systemImage: "minus.circle", role: .destructive) {
                    Task { await model.remove(item, from: id, node: node) }
                }.disabled(model.isBusy)
            } label: { Image(systemName: "ellipsis").frame(width: 44, height: 44) }
                .buttonStyle(.plain).accessibilityLabel("曲目操作 " + item.title)
        }
    }

    private func status(_ item: FusionTrack, playable: Bool) -> String {
        if item.device != nil {
            if playable { return "本机文件" }
            return item.media == nil ? "源设备文件" : "服务文件 · 下载并播放"
        }
        return playable ? "可从插件播放" : "需要插件"
    }
}

struct FusionPlatformDetail: View {
    let link: FusionLink
    let model: FusionLibraryModel
    let node: PlatformDataModel
    let plugins: PluginModel
    let select: ([Track], Int) -> Void
    @State private var tracks: [Track] = []
    @State private var loading = true
    @State private var message: String?
    @State private var adding: Track?
    @State private var kind = LibraryItemKind.all
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        let source = plugins.sources[link.source]?.displayName ?? link.source
        let count = loading || message != nil ? "\(link.count ?? 0) 项" :
            libraryCount(tracks.count, videos: tracks.filter { $0.resourceType == "video" || ($0.videoWidth ?? 0) > 0 }.count)
        let visible = tracks.filter { kind.includes(video: $0.resourceType == "video" || ($0.videoWidth ?? 0) > 0) }
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 5) {
                LibraryPlaylistBanner(title: link.title, subtitle: count + " · " + source,
                                      artwork: model.artwork[link.reference] ?? cardArtwork(link.artwork, id: link.id, title: link.title)) {
                    Menu {
                        Button("从资料库移除", role: .destructive) {
                            Task { if await model.unlink(link, node: node) { dismiss() } }
                        }.disabled(model.isBusy)
                    } label: {
                        LibraryActionGlyph(icon: "ellipsis", tone: .cover)
                    }.buttonStyle(.plain).accessibilityLabel("歌单操作")
                }
                LibraryItemsHeader(kind: $kind)
                SongListActions(tracks: visible) { if !visible.isEmpty { select(visible, 0) } }
                if loading { ProgressView() }
                if let message { Text(message).font(.subheadline).foregroundStyle(.secondary) }
                if !loading && message == nil && visible.isEmpty { Text("暂无条目").font(.subheadline).foregroundStyle(.secondary) }
                ForEach(Array(visible.enumerated()), id: \.offset) { offset, track in
                    HStack(spacing: 6) {
                        Button { select(visible, offset); dismiss() } label: {
                            LibraryMediaLabel(track: track, source: source,
                                              status: track.unavailable == true || track.unavailableReason != nil ? "暂不可播" : "可从插件播放",
                                              ready: track.unavailable != true && track.unavailableReason == nil)
                        }.buttonStyle(LibraryRowButtonStyle()).disabled(track.unavailable == true || track.unavailableReason != nil)
                        Menu {
                            Button("加入融合歌单", systemImage: "plus") { adding = track }
                        } label: { Image(systemName: "ellipsis").frame(width: 44, height: 44) }
                            .buttonStyle(.plain).accessibilityLabel("曲目操作 " + track.title)
                    }
                    Divider()
                }
            }.padding(.horizontal, 16).padding(.top, 4).padding(.bottom, 20)
        }
        .modifier(LibrarySurface())
        .modifier(LibraryDetailNavigation(title: "平台歌单"))
        .task(id: link.reference) {
            defer { loading = false }
            guard let plugin = plugins.sources[link.source] else { message = "此插件尚未安装或已停用"; return }
            do { tracks = try await plugin.fusionEntries(link) }
            catch is CancellationError {} catch { message = error.localizedDescription }
        }
        .sheet(item: $adding) { track in FusionTrackPicker(track: track, model: model, node: node) }
    }
}

struct FusionTrackPicker: View {
    let track: Track
    let model: FusionLibraryModel
    let node: PlatformDataModel
    @Environment(\.dismiss) private var dismiss
    @State private var naming = false
    @State private var name = ""
    @State private var notice: String?

    var body: some View {
        NavigationStack {
            List {
                ForEach(model.document.playlists) { list in
                    Button(list.title) {
                        Task {
                            if await model.add(track, to: list.id, node: node, isLocal: track.localFileID != nil) { notice = model.message }
                        }
                    }.disabled(model.isBusy)
                }
                Button("新建歌单", systemImage: "plus") { name = ""; naming = true }.disabled(model.isBusy)
                if let text = notice ?? model.message {
                    Label(text, systemImage: notice == nil ? "info.circle" : "checkmark.circle").foregroundStyle(.secondary)
                }
            }
            .navigationTitle("加入融合歌单")
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("完成") { dismiss() } } }
            .task { await model.refresh(node) }
            .alert("新建融合歌单", isPresented: $naming) {
                TextField("歌单名称", text: $name)
                Button("取消", role: .cancel) {}
                Button("创建并添加") {
                    Task { if await model.create(name, node: node, track: track, isLocal: track.localFileID != nil) != nil { notice = "已加入融合歌单" } }
                }.disabled(name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }
    }
}

private struct FusionBrowsePicker: View {
    let id: String
    let model: FusionLibraryModel
    let node: PlatformDataModel
    let plugins: PluginModel
    let library: LocalLibraryModel
    @State private var source: FusionReference?
    @State private var tracks: [Track] = []
    @State private var selection: [FusionTrack] = []
    @State private var loading = false
    @State private var failure: String?
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            List {
                Picker("来源", selection: $source) {
                    Text("本机文件").tag(Optional<FusionReference>.none)
                    ForEach(model.document.links, id: \.reference) { link in Text(link.title).tag(Optional(link.reference)) }
                }
                if loading { ProgressView() }
                if let message = failure ?? model.message { Text(message).font(.caption).foregroundStyle(.secondary) }
                let rows = source == nil ? library.catalog.tracks : tracks
                ForEach(Array(rows.enumerated()), id: \.offset) { _, track in
                    let item = model.reference(track, node: node, local: source == nil)
                    let checked = selection.contains(where: { $0.reference == item.reference })
                    Button {
                        if checked { selection.removeAll { $0.reference == item.reference } }
                        else { selection.append(item) }
                    } label: {
                        HStack {
                            Text(item.title)
                            Spacer()
                            if checked { Image(systemName: "checkmark") }
                        }
                    }
                }
            }
            .navigationTitle("添加条目")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("取消") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button("添加 \(selection.count) 项") {
                        Task { if await model.add(selection, to: id, node: node) { dismiss() } }
                    }.disabled(selection.isEmpty || model.isBusy)
                }
            }
            .task(id: source) {
                tracks = []
                failure = nil
                loading = false
                guard let source, let link = model.document.links.first(where: { $0.reference == source }) else { return }
                guard let plugin = plugins.sources[source.source] else { failure = "此插件尚未安装或已停用"; return }
                loading = true
                defer { if !Task.isCancelled { loading = false } }
                do {
                    let entries = try await plugin.fusionEntries(link)
                    try Task.checkCancellation()
                    tracks = entries
                } catch is CancellationError {} catch { failure = error.localizedDescription }
            }
        }
    }
}
