import CoreTransferable
import MBFoundation
import SwiftUI
import UniformTypeIdentifiers

enum LocalPage: Hashable { case songs, favorites, recent, albums, artists, album(String), artist(String), playlist(String) }

private enum LocalContentRoute: Hashable { case overview }

struct DownloadsView: View {
    @Environment(\.skinAccent) private var skinAccent
    let model: DownloadModel
    let library: LocalLibraryModel
    let playback: PlaybackModel
    let fusion: FusionLibraryModel
    let node: PlatformDataModel
    let plugins: PluginModel
    let playFusion: ([Track], Int) -> Void
    let connect: () -> Void
    @State private var path = NavigationPath()
    @State private var namingFusion = false
    @State private var addingPlatform = false
    @State private var mergedID: String?
    @State private var fusionName = ""
    @State private var importing = false
    @State private var importingFolder = false
    @State private var creating = false
    @State private var name = ""
    @State private var query = ""
    @State private var showingSearch = false
    @FocusState private var focusingSearch: Bool
    var body: some View {
        NavigationStack(path: $path) {
            List {
                if showingSearch {
                    HStack(spacing: 8) {
                        Image(systemName: "magnifyingglass").foregroundStyle(.secondary)
                        TextField("搜索本地歌曲、专辑、作者、歌单", text: $query)
                            .autocorrectionDisabled().focused($focusingSearch)
                            .submitLabel(.search).onSubmit { focusingSearch = false }
                        if !query.isEmpty {
                            Button { query = ""; focusingSearch = true } label: {
                                Image(systemName: "xmark.circle.fill").foregroundStyle(.secondary)
                                    .frame(width: 44, height: 44)
                            }.buttonStyle(.plain).accessibilityLabel("清空搜索")
                        }
                        Button {
                            query = ""; showingSearch = false
                        } label: {
                            LibraryActionGlyph(icon: "xmark")
                        }.buttonStyle(.plain).accessibilityLabel("关闭资料库搜索")
                    }.padding(.leading, 14).padding(.trailing, 4).padding(.vertical, 2)
                        .modifier(OceanPanel(radius: 24))
                        .listRowInsets(EdgeInsets()).listRowSeparator(.hidden).listRowBackground(Color.clear)
                }
                if query.isEmpty {
                    VStack(alignment: .leading, spacing: 18) {
                        Button { path.append(LocalContentRoute.overview) } label: {
                            HStack(spacing: 12) {
                                Image(systemName: "music.note.house.fill").font(.title3)
                                    .frame(width: 40, height: 40).background(skinAccent.opacity(0.12), in: Circle())
                                    .foregroundStyle(skinAccent)
                                Text("浏览本机").font(.headline)
                                Spacer()
                                Image(systemName: "chevron.right").font(.subheadline).foregroundStyle(.secondary)
                            }.padding(.horizontal, 14).padding(.vertical, 10)
                                .modifier(OceanPanel()).contentShape(Rectangle())
                        }.buttonStyle(.plain).accessibilityIdentifier("open-local-content")
                        playlists
                        FusionLibrarySections(model: fusion, plugins: plugins, create: {
                            if node.authorized { fusionName = ""; namingFusion = true } else { connect() }
                        }, addPlatform: {
                            if node.authorized { addingPlatform = true } else { connect() }
                        }, open: { path.append($0) })
                    }
                    .listRowInsets(EdgeInsets(top: 0, leading: 0, bottom: 0, trailing: 0))
                    .listRowBackground(Color.clear)
                    .listRowSeparator(.hidden)
                }
                if !query.isEmpty { results.modifier(SkinRow()) }
                if let progress = model.importProgress {
                    HStack { ProgressView(); Text("正在导入 \(progress)").lineLimit(1) }.listRowBackground(Color.clear)
                }
                if let error = model.errorMessage ?? library.errorMessage {
                    Text(LocalizedStringKey(error)).font(.caption).foregroundStyle(.red).listRowBackground(Color.clear)
                }
            }
            .listStyle(.plain)
            .scrollDismissesKeyboard(.interactively)
            .contentMargins(.horizontal, 16, for: .scrollContent)
            .contentMargins(.top, 12, for: .scrollContent)
            .modifier(LibrarySurface(list: true))
            .modifier(LibraryBarHidden())
            .safeAreaInset(edge: .top, spacing: 0) { header }
            .navigationDestination(for: LocalContentRoute.self) { _ in
                LocalContentView(model: model, library: library, playback: playback)
            }
            .navigationDestination(for: LocalPage.self) { page in LocalLibraryPage(page: page, library: library, downloads: model, playback: playback) }
            .navigationDestination(for: FusionLibraryRoute.self) { route in
                switch route {
                case .fusion(let id):
                    FusionPlaylistDetail(id: id, model: fusion, node: node, plugins: plugins, library: library, media: model.library, select: playFusion)
                case .platform(let link):
                    FusionPlatformDetail(link: link, model: fusion, node: node, plugins: plugins, select: playFusion)
                }
            }
            .alert("新建融合歌单", isPresented: $namingFusion) {
                TextField("歌单名称", text: $fusionName)
                Button("取消", role: .cancel) {}
                Button("新建") { Task { if let id = await fusion.create(fusionName, node: node) { path.append(FusionLibraryRoute.fusion(id)) } } }
                    .disabled(fusionName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || fusion.isBusy)
            }
            .sheet(isPresented: $addingPlatform, onDismiss: {
                if let id = mergedID { mergedID = nil; path.append(FusionLibraryRoute.fusion(id)) }
            }) {
                FusionPlatformPicker(model: fusion, node: node, plugins: plugins) { id in
                    mergedID = id
                    addingPlatform = false
                }
            }
            .task { await model.refresh() }
            .task(id: node.revision) { await fusion.refresh(node) }
            .refreshable { await model.refresh(); await fusion.refresh(node) }
            .fileImporter(isPresented: $importing, allowedContentTypes: importingFolder ? [.folder] : [.audio], allowsMultipleSelection: !importingFolder) { result in
                switch result {
                case .success(let urls): Task { if importingFolder, let folder = urls.first { await model.importFolder(folder) } else { await model.importFiles(urls) } }
                case .failure(let error): model.reportImportError(error)
                }
            }
            .alert("新建歌单", isPresented: $creating) {
                TextField("歌单名称", text: $name)
                Button("取消", role: .cancel) {}
                Button("创建") { Task { await library.createPlaylist(name) } }.disabled(name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }
    }

    private var header: some View {
        LibraryTopBar(title: "资料库") {
            Button {
                showingSearch = true
                focusingSearch = true
            } label: {
                LibraryActionGlyph(icon: "magnifyingglass")
            }.buttonStyle(.plain).accessibilityLabel("搜索资料库")
            Menu {
                Button("导入音频", systemImage: "square.and.arrow.down") { importingFolder = false; importing = true }
                Button("导入文件夹", systemImage: "folder") { importingFolder = true; importing = true }
                Button("新建歌单", systemImage: "text.badge.plus") { name = ""; creating = true }
                    .accessibilityIdentifier("new-local-playlist")
                Divider()
                Button("本机内容", systemImage: "music.note.list") { path.append(LocalContentRoute.overview) }
            } label: {
                LibraryActionGlyph(icon: "plus")
            }.buttonStyle(.plain).accessibilityLabel("添加到资料库")
        }
    }

    private var playlists: some View {
        VStack(alignment: .leading, spacing: 6) {
            LibraryShelfHeader(title: "本机歌单", actionTitle: "新建歌单") { name = ""; creating = true }
            LazyVGrid(columns: libraryPlaylistColumns, alignment: .leading, spacing: 8) {
                ForEach(library.snapshot.playlists) { item in
                    let tracks = library.resolve(item.trackIDs)
                    Button { path.append(LocalPage.playlist(item.id)) } label: {
                        LibraryPlaylistCard(title: item.name, subtitle: libraryCount(tracks.count),
                                            artwork: tracks.first { $0.artworkURL != nil })
                    }.buttonStyle(.plain).accessibilityLabel(item.name)
                }
            }
        }
    }
    private var results: some View {
        Group {
            Section("歌曲") {
                let tracks = library.catalog.search(query)
                LocalTrackRows(tracks: tracks, playback: playback, downloads: model)
                if tracks.isEmpty { Text("没有匹配的本地歌曲").foregroundStyle(.secondary) }
            }
            Section("专辑与作者") {
                ForEach(library.catalog.albums.filter { LocalCatalog.matches($0.title, query: query) }) { album in
                    NavigationLink(value: LocalPage.album(album.id)) { LocalCollectionRow(collection: album) }
                }
                ForEach(library.catalog.artists.filter { LocalCatalog.matches($0.title, query: query) }) { artist in
                    NavigationLink(value: LocalPage.artist(artist.id)) { LocalCollectionRow(collection: artist) }
                }
            }
            Section("歌单") {
                ForEach(library.snapshot.playlists.filter { LocalCatalog.matches($0.name, query: query) }) { item in
                    NavigationLink(value: LocalPage.playlist(item.id)) {
                        HStack(spacing: 12) {
                            if let track = library.resolve(item.trackIDs).first { ArtworkView(track: track) }
                            else { Image(systemName: "music.note.list").font(.title2).frame(width: 52, height: 52).background(skinAccent.opacity(0.08), in: RoundedRectangle(cornerRadius: 8)) }
                            VStack(alignment: .leading, spacing: 5) {
                                Text(item.name).font(.headline)
                                Text("\(library.resolve(item.trackIDs).count) 首").font(.caption).foregroundStyle(.secondary)
                            }
                        }.padding(.vertical, 4)
                    }
                }
            }
        }
    }

}

private struct LocalContentView: View {
    let model: DownloadModel
    let library: LocalLibraryModel
    let playback: PlaybackModel
    @State private var clearingCache = false

    var body: some View {
        List {
            Group {
                navigation
                if !model.downloading.isEmpty {
                    Section("正在下载") {
                        ForEach(model.downloading.keys.sorted(), id: \.self) { id in
                            HStack {
                                ProgressView()
                                Text(model.downloading[id] ?? "")
                                Spacer()
                                Button("取消") { model.cancel(id) }
                            }
                        }
                    }
                }
                ResourceLibrarySection(library: library, playback: playback)
                recentAdditions
                Section {
                    HStack {
                        Text("播放缓存")
                        Spacer()
                        Text(ByteCountFormatter.string(fromByteCount: model.cacheBytes, countStyle: .file)).foregroundStyle(.secondary)
                    }
                    Button("清空播放缓存", role: .destructive) { clearingCache = true }.disabled(model.cacheBytes == 0)
                }
            }.modifier(SkinRow())
        }
        .modifier(MusicGroupedList())
        .modifier(LibraryDetailNavigation(title: "本机内容"))
        .refreshable { await model.refresh() }
        .confirmationDialog("清空播放缓存？", isPresented: $clearingCache, titleVisibility: .visible) {
            Button("清空播放缓存", role: .destructive) { Task { await model.clearCache() } }
        } message: { Text("已下载和导入的音频会保留。") }
    }

    private var navigation: some View {
        Section {
            link("歌曲", systemImage: "music.note", page: .songs, count: library.catalog.tracks.count)
            link("专辑", systemImage: "square.stack", page: .albums, count: library.catalog.albums.count)
            link("作者", systemImage: "person.2", page: .artists, count: library.catalog.artists.count)
            link("喜欢", systemImage: "heart", page: .favorites, count: library.favorites.count)
            link("最近播放", systemImage: "clock", page: .recent, count: library.recent.count)
        }
    }
    @ViewBuilder private var recentAdditions: some View {
        if !model.items.isEmpty {
            Section("最近添加") {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(alignment: .top, spacing: 14) {
                        ForEach(Array(model.items.prefix(8).enumerated()), id: \.element.id) { index, item in
                            Button { playback.select(Array(model.items.prefix(8)).map(\.track), index: index) } label: {
                                VStack(alignment: .leading, spacing: 7) {
                                    ArtworkView(track: item.track, size: 116)
                                    Text(item.track.title).font(.subheadline.weight(.medium)).lineLimit(1)
                                    Text(item.track.artist).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                                }.frame(width: 116, alignment: .leading)
                            }.buttonStyle(.plain).accessibilityLabel("播放 \(item.track.title)")
                        }
                    }.padding(.vertical, 8)
                }
            }
        }
    }
    private func link(_ title: String, systemImage: String, page: LocalPage, count: Int) -> some View {
        NavigationLink(value: page) { HStack { Label(LocalizedStringKey(title), systemImage: systemImage); Spacer(); Text("\(count)").foregroundStyle(.secondary) } }
    }
}

struct AudioExport: Transferable, Sendable {
    let item: SavedMedia
    let library: MediaLibrary
    static var transferRepresentation: some TransferRepresentation {
        FileRepresentation(exportedContentType: .audio) { value in SentTransferredFile(try await value.library.export(value.item)) }
    }
}

private struct OfflineLibraryKey: EnvironmentKey { static let defaultValue: LocalLibraryModel? = nil }
extension EnvironmentValues {
    var offlineLibrary: LocalLibraryModel? {
        get { self[OfflineLibraryKey.self] }
        set { self[OfflineLibraryKey.self] = newValue }
    }
}

struct TrackContextMenu: View {
    let track: Track
    let playback: PlaybackModel
    let downloads: DownloadModel
    var openCreator: ((String) -> Void)?
    var addToPlatformPlaylist: (() -> Void)? = nil
    var platformPlaylistLabel = "添加到平台歌单"
    @Environment(\.offlineLibrary) private var library
    @Environment(\.addToFusion) private var addToFusion
    var body: some View {
        Button("加入播放队列", systemImage: "text.badge.plus") { playback.enqueue(track) }
        Button("下一首播放", systemImage: "text.line.first.and.arrowtriangle.forward") { playback.enqueue(track, next: true) }
        if let addToFusion { Button("加入融合歌单", systemImage: "plus") { addToFusion(track) } }
        if let addToPlatformPlaylist {
            Button(platformPlaylistLabel, systemImage: "text.badge.plus", action: addToPlatformPlaylist)
        }
        if let library, library.contains(track) {
            Button(LocalizedStringKey(library.snapshot.favorites.contains(track.id) ? "取消喜欢" : "喜欢"), systemImage: "heart") { Task { await library.toggleFavorite(track) } }
            if !library.snapshot.playlists.isEmpty {
                Menu("添加到歌单", systemImage: "text.badge.plus") {
                    ForEach(library.snapshot.playlists) { playlist in Button(playlist.name) { Task { await library.add([track], to: playlist.id) } } }
                }
            }
        }
        if track.localFileID == nil {
            Button("下载音频", systemImage: "arrow.down.circle") { downloads.download(track) }.disabled(downloads.downloading[track.id] != nil)
        }
        if let id = track.artistID, let openCreator { Button("查看 UP 主投稿", systemImage: "person.crop.rectangle") { openCreator(id) } }
        if let item = downloads.items.first(where: { $0.track.id == track.id }) {
            ShareLink(item: AudioExport(item: item, library: downloads.library), preview: SharePreview(track.title)) { Label("导出音频", systemImage: "square.and.arrow.up") }
        }
        if let url = track.pageURL { ShareLink(item: url) { Label("分享链接", systemImage: "square.and.arrow.up") } }
        Button("复制标题", systemImage: "doc.on.doc") { copy(track.title) }
        Button("复制标题和作者", systemImage: "doc.on.doc") { copy(track.title + " - " + track.artist) }
    }
    private func copy(_ text: String) {
        #if os(iOS)
        UIPasteboard.general.string = text
        #else
        NSPasteboard.general.clearContents(); NSPasteboard.general.setString(text, forType: .string)
        #endif
    }
}
