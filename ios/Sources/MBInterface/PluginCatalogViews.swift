import MBFoundation
import SwiftUI

struct PluginPersonalLinks: View {
    let source: PluginSource
    let account: SourceAccount?
    let select: ([Track], Int) -> Void
    let menu: (Track) -> AnyView
    @State private var available: Set<String> = []
    private let entries = [("playlists", "平台歌单"), ("liked", "喜欢的歌曲"), ("recent", "最近播放"), ("savedAlbums", "收藏专辑"), ("shows", "订阅播客"), ("stations", "电台")]
    var body: some View {
        let personal = source.personalNavigation
        ForEach(personal, id: \.previewKey) { item in
            if let page = item.page {
                NavigationLink(item.title ?? page) { PluginBrowseView(source: source, page: page, select: select, menu: menu) }
            } else if let method = item.builtin, available.contains(method) {
                let title = item.title ?? entries.first(where: { $0.0 == method })?.1 ?? method
                NavigationLink(LocalizedStringKey(title)) { PluginCatalogPage(source: source, request: .collection(method, title), select: select, menu: menu) }
            }
        }
        if let page = account?.page, !personal.contains(where: { $0.page == page }) {
            NavigationLink("我的主页") { PluginBrowseView(source: source, page: page, select: select, menu: menu) }
        }
        ForEach(entries, id: \.0) { method, title in
            if available.contains(method), !personal.contains(where: { $0.builtin == method && $0.page == nil }) {
                NavigationLink(LocalizedStringKey(title)) { PluginCatalogPage(source: source, request: .collection(method, title), select: select, menu: menu) }
            }
        }
        Color.clear.frame(height: 0).task {
            var found: Set<String> = []
            for (method, _) in entries where (try? await source.supports(method)) == true { found.insert(method) }
            available = found
        }.listRowInsets(EdgeInsets()).accessibilityHidden(true)
    }
}

enum PluginPageRequest {
    case home, browse(String), collection(String, String), entity(PluginEntity), search(String, String)
    var isHome: Bool { if case .home = self { true } else { false } }
}

struct PluginCatalogPage: View {
    @Environment(\.resourceSelection) private var resourceSelection
    @Environment(\.discoveryPreferencesModel) private var discoveryModel
    @Environment(\.skinAccent) private var skinAccent
    let source: PluginSource
    let request: PluginPageRequest
    let select: ([Track], Int) -> Void
    let menu: (Track) -> AnyView
    @State private var content: PluginBrowse?
    @State private var filterPage: String?
    @State private var homeTab: String?
    @State private var filterTabs: [PluginBrowse.Link] = []
    @State private var navigationPreviews: [String: PluginNavigationPreview] = [:]
    @State private var error: String?
    @State private var loading = true
    @State private var loadRevision = 0
    @State private var initialLoad: Task<Void, Never>?
    @State private var artworkPrefetch: Task<Void, Never>?
    @State private var offset = 0
    @State private var nextBrowse: PluginBrowse.Cursor?
    @State private var visitedBrowse: Set<PluginBrowse.Cursor> = []
    @State private var more = false
    @State private var appendFailed = false
    @State private var capabilities: Set<String> = []
    @State private var changing = false
    @State private var enabled = false
    @State private var rename = false
    @State private var delete = false
    @State private var create = false
    @State private var name = ""
    @State private var adding = false
    @Environment(\.dismiss) private var dismiss
    @Environment(\.stationPlayback) private var playback
    @Environment(\.sourceNames) private var sourceNames
    var body: some View {
        VStack(spacing: 0) {
            if request.isHome && capabilities.contains("resourceLibrary") {
                ResourceHubView(source: source, select: select)
            } else {
            if !filterTabs.isEmpty {
                SourceTabs(sources: filterTabs.map { SourceTab(id: $0.page, name: $0.title) },
                           selected: filterPage ?? content?.selectedTab ?? filterTabs[0].page,
                           select: chooseFilter, namespace: "plugin-filter")
            }
            if request.isHome {
                PluginDiscoveryHome(source: source, capabilities: capabilities, content: content, loading: loading, error: error,
                                    retry: { startLoading(refresh: true) }, select: select, menu: menu, previews: navigationPreviews, refresh: { await load(refresh: true) },
                                    showNavigation: false, nextOffset: more ? offset : nil, loadMore: { await load(append: true) })
            } else {
                catalogList
            }
            }
        }
        .modifier(SkinSurface(defaultColor: MBTheme.background, inheritsCanvas: request.isHome))
        .navigationTitle(request.isHome ? "" : title)
        .toolbar {
            if !request.isHome, let content, content.sections.contains(where: { !$0.tracks.isEmpty }),
               !content.sections.contains(where: { $0.trackLayout == "videos" }) {
                ToolbarItem(placement: .principal) {
                    Text(sourceNames[source.manifest.id] ?? source.displayName).font(.subheadline.weight(.medium)).lineLimit(1)
                }
            }
        }
        .onChange(of: discoveryModel?.discoveryPreferences) { _, _ in
            guard request.isHome else { return }; initialLoad?.cancel(); artworkPrefetch?.cancel(); content = nil
            initialLoad = Task { await load(refresh: true) }
        }
        .onAppear { startLoading() }
        .onDisappear { initialLoad?.cancel(); initialLoad = nil; artworkPrefetch?.cancel() }
    }

    private func chooseFilter(_ page: String) {
        let next = request.isHome && page == homeTab ? nil : page
        guard filterPage != next else { return }
        initialLoad?.cancel(); filterPage = next
        content = nil; more = false
        initialLoad = Task { await load(refresh: true) }
    }

    private var catalogList: some View {
        PlaylistTrackScroll(tracks: content?.sections.flatMap(\.tracks) ?? [], current: playback?.queue.current,
                            enabled: revealCurrentPlaylist, loading: loading, more: more && error == nil,
                            loadMore: {
                                let previousOffset = offset, previousCursor = nextBrowse
                                await load(append: true)
                                return error == nil && (offset != previousOffset || nextBrowse != previousCursor)
                            }) {
        List {
            Group {
                if let content {
                    let tracks = content.sections.flatMap(\.tracks)
                    if !tracks.isEmpty && !content.sections.contains(where: { $0.trackLayout == "videos" }) {
                        TrackCollectionSummary(tracks: tracks, title: title, artwork: entityArtwork,
                                               subtitle: content.subtitle.isEmpty ? entitySubtitle : content.subtitle, more: more)
                    }
                    if let action = saveAction, capabilities.contains(action.method) {
                        Button(LocalizedStringKey(enabled ? action.off : action.on), systemImage: enabled ? "checkmark.circle.fill" : "plus.circle") {
                            guard case .entity(let item) = request else { return }
                            Task { await change { try await source.change(action.method, entity: item, on: !enabled); enabled.toggle() } }
                        }.buttonStyle(.bordered).disabled(changing)
                    }
                    if case .entity(let item) = request, item.kind == .playlist && item.value["mine"] == .bool(true) && item.value["fixed"] != .bool(true) {
                        if capabilities.contains("addToPlaylist") { Button(source.manifest.playlistKind == "folder" ? "添加内容" : "添加平台歌曲") { adding = true } }
                    }
                    if !tracks.isEmpty { SongListActions(tracks: tracks, pages: playbackPages(), collectionID: source.manifest.id + ":" + String(describing: request)) { play(tracks, index: 0) } }
                    if let playlistKey, let playback, content.sections.contains(where: { !$0.tracks.isEmpty }) {
                        PlaylistResumeRow(resume: playback.playlistResume(playlistKey), action: resumePlaylist).id(playlistKey)
                    }
                    ForEach(content.sections) { section in
                        if section.title.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || section.title == title && content.sections.count == 1 {
                            sectionContents(section)
                        } else {
                            Section { sectionContents(section) } header: { Text(section.title) }
                        }
                    }
                }
                if case .collection("playlists", _) = request, capabilities.contains("createPlaylist") { Button("新建平台歌单") { name = ""; create = true } }
                if case .entity(let item) = request, item.kind == .playlist && item.value["mine"] == .bool(true) && item.value["fixed"] != .bool(true) {
                    if capabilities.contains("renamePlaylist") { Button("重命名歌单") { name = content?.title ?? item.title; rename = true } }
                    if capabilities.contains("deletePlaylist") { Button("删除平台歌单", role: .destructive) { delete = true } }
                }
                if more { PaginationFooter(page: "\(loadRevision):\(offset)", loading: loading, blocked: error != nil || changing) { await load(append: true) } }
                if loading { ProgressView("正在加载内容").frame(maxWidth: .infinity).accessibilityIdentifier("catalog-loading") }
                if let error { Text(error).foregroundStyle(.red); Button("重试") { Task { await load(append: appendFailed) } } }
                if !loading && error == nil && content?.sections.allSatisfy({ $0.tracks.isEmpty && $0.entities.isEmpty && $0.links.isEmpty && $0.empty.isEmpty }) != false {
                    ContentUnavailableView {
                        Label("暂无内容", systemImage: "music.note")
                    } actions: {
                        Button("重新加载") { Task { await load(refresh: true) } }.buttonStyle(.bordered)
                    }.accessibilityIdentifier("catalog-empty")
                }

            }.modifier(OceanDetailRows())
        }
        .listStyle(.plain)
        .refreshable { await load(refresh: true) }
        .modifier(PaginationViewport())
        .modifier(SkinSurface(list: true))
        .navigationTitle(title)
        .alert("歌单名称", isPresented: $rename) { TextField("名称", text: $name); Button("取消", role: .cancel) {}; Button("保存") { Task { await playlistName(create: false) } }.disabled(name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || changing) }
        .alert("新建平台歌单", isPresented: $create) { TextField("名称", text: $name); Button("取消", role: .cancel) {}; Button("创建") { Task { await playlistName(create: true) } }.disabled(name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || changing) }
        .sheet(isPresented: $adding) {
            if case .entity(let item) = request {
                PluginPlaylistAddView(source: source, playlist: item, existing: Set(content?.sections.flatMap(\.tracks).map(\.sourceTrackID) ?? [])) { await load() }
            }
        }
        .alert("删除平台歌单？", isPresented: $delete) {
            Button("取消", role: .cancel) {}
            Button("删除", role: .destructive) {
                guard case .entity(let item) = request else { return }
                Task { await change { try await source.mutate("deletePlaylist", arguments: .object(["id": .string(item.sourceID)])); dismiss() } }
            }
        }
    }
    }
    private var entityArtwork: Track? {
        guard case .entity(let item) = request else { return nil }
        let track = item.artworkTrack(sourceID: source.manifest.id)
        return track.artworkURL == nil ? nil : track
    }
    private var entitySubtitle: String {
        guard case .entity(let item) = request else { return "" }
        return item.subtitle
    }
    private var revealCurrentPlaylist: Bool {
        guard case .entity(let item) = request, item.kind == .playlist else { return false }
        return playback?.queue.current?.sourceID == source.manifest.id
    }

    /// 无标题目录直接铺开曲目；有标题目录保留原生分区标题。
    @ViewBuilder private func sectionContents(_ section: PluginBrowse.Section) -> some View {
        if section.trackLayout == "videos" {
            VideoTrackGrid(tracks: section.tracks, select: { play($0, index: $1) }, menu: menu, includeArtistInLabel: false)
        } else {
            ForEach(Array(section.tracks.enumerated()), id: \.offset) { index, track in
                HStack {
                    Button { play(section.tracks, index: index) } label: { TrackRow(track: track, selected: playback?.queue.current?.id == track.id, position: index + 1) }
                        .buttonStyle(.plain).accessibilityLabel("播放 \(track.title)")
                        .accessibilityIdentifier("catalog-track-\(section.id)-\(index + 1)")
                        .modifier(TrackProblemAccessibility(track: track))
                    Menu { menu(track); playlistTrackActions(track, index: index) } label: { Image(systemName: "ellipsis").frame(minWidth: 44, minHeight: 44) }.accessibilityLabel("曲目操作 \(track.title)")
                }.id(track.id).contextMenu { menu(track); playlistTrackActions(track, index: index) }
            }
        }
        ForEach(section.entities) { entity in
            NavigationLink { PluginCatalogPage(source: source, request: .entity(entity), select: select, menu: menu) } label: {
                PluginCatalogRow(track: entity.artworkTrack(sourceID: source.manifest.id), subtitle: entity.subtitle,
                                 avatar: entity.kind == .artist, symbol: entity.kind == .artist ? "person.crop.circle.fill" : entity.kind == .playlist ? "music.note.list" : "square.stack.fill")
            }
        }
        ForEach(section.links) { link in
            NavigationLink { PluginBrowseView(source: source, page: link.page, select: select, menu: menu) } label: {
                PluginCatalogRow(track: artwork(link), subtitle: link.subtitle, avatar: true, symbol: "person.crop.circle.fill")
            }.accessibilityLabel(link.title).accessibilityIdentifier("catalog-link-" + link.page)
        }
        if let page = section.morePage { NavigationLink("查看更多") { PluginBrowseView(source: source, page: page, select: select, menu: menu) } }
        if section.tracks.isEmpty && section.entities.isEmpty && section.links.isEmpty && !section.empty.isEmpty { Text(section.empty).foregroundStyle(.secondary) }
    }

    private func startLoading(refresh: Bool = false) {
        initialLoad?.cancel()
        initialLoad = Task {
            loading = true; error = nil
            do {
                var found: Set<String> = []
                for method in ["resourceLibrary", "liked", "savedAlbums", "stations", "shows", "search", "createPlaylist", "renamePlaylist", "deletePlaylist", "addToPlaylist", "removeFromPlaylist", "movePlaylistTrack", "savePlaylist", "saveAlbum", "followArtist", "subscribeShow"] {
                    if try await source.supports(method) { found.insert(method) }
                }
                guard !Task.isCancelled else { return }
                capabilities = found
                if case .entity(let item) = request { enabled = item.value["saved"] == .bool(true) || item.value["following"] == .bool(true) || item.value["subscribed"] == .bool(true) }
                await load(refresh: refresh)
            } catch is CancellationError {
            } catch {
                guard !Task.isCancelled else { return }
                self.error = error.localizedDescription; loading = false
            }
        }
    }
    private func artwork(_ link: PluginBrowse.Link) -> Track {
        var track = Track(sourceID: source.manifest.id, sourceTrackID: link.page, title: link.title, artist: "", artworkURL: link.imageURL)
        track.artworkHeaders = link.artworkHeaders
        return track
    }
    private var title: String {
        if request.isHome { return sourceNames[source.manifest.id] ?? source.displayName }
        if case .collection(_, let title) = request { return AppLocalization.text(title) }
        if let content, !content.title.isEmpty { return content.title }
        switch request { case .home: return source.displayName; case .browse(let page): return page; case .collection(_, let title): return title; case .entity(let item): return item.title; case .search(let query, _): return query }
    }
    private var playlistKey: String? {
        let base = source.manifest.id + "/"
        if let filterPage { return base + "/browse/" + filterPage }
        switch request {
        case .home: return nil
        case .entity(let item) where item.kind == .playlist: return base + item.sourceID
        case .entity(let item) where item.kind == .station: return nil
        case .entity(let item): return base + "/entity/" + String(describing: item.kind) + "/" + item.sourceID
        case .browse(let page): return base + "/browse/" + page
        case .collection(let method, _): return base + "/collection/" + method
        case .search(let query, let kind): return base + "/search/" + kind + "/" + query
        }
    }

    private func resumePlaylist() async -> Bool {
        guard let playlistKey, let resume = playback?.playlistResume(playlistKey) else { return false }
        while !Task.isCancelled {
            let tracks = content?.sections.flatMap(\.tracks) ?? []
            if let index = tracks.firstIndex(where: { $0.id == resume.trackID }) {
                play(tracks, index: index, startingAt: resume.position)
                return true
            }
            guard more, !loading else { return false }
            let oldOffset = offset, oldCursor = nextBrowse
            await load(append: true)
            if error != nil || (offset == oldOffset && nextBrowse == oldCursor) { return false }
        }
        return false
    }

    private func play(_ tracks: [Track], index: Int, startingAt position: Int64 = 0) {
        if tracks.indices.contains(index), tracks[index].resourceURL != nil { resourceSelection(tracks[index]); return }
        let queue: [Track]
        let selected: Int
        let paged = more || visitedBrowse.count > 1 || (content?.sections.count ?? 0) > 1 && !request.isHome
        let entity: Bool
        if case .entity = request { entity = true } else { entity = false }
        if (paged || entity), tracks.indices.contains(index), let loaded = content?.sections.flatMap(\.tracks),
           let position = loaded.firstIndex(where: { $0.id == tracks[index].id }) {
            queue = loaded; selected = position
        } else { queue = tracks; selected = index }
        if case .entity(let item) = request, item.kind == .station, let playback {
            playback.startStation(PlaybackStation(sourceID: source.manifest.id, id: item.sourceID, title: item.title), tracks: queue, index: selected)
        } else {
            let pages = playbackPages()
            select(queue, selected)
            if let playlistKey { playback?.rememberPlaylist(playlistKey, startingAt: position) }
            if let pages { playback?.attachPages(pages) }
        }
    }
    private func playbackPages() -> PlaybackPageLoader? {
        guard more else { return nil }
        let source = self.source
        if let nextBrowse {
            return .following(nextBrowse, visited: visitedBrowse) { cursor in
                let (page, _, _) = try await source.browsePage(cursor.page, offset: cursor.offset)
                return (page.sections.flatMap(\.tracks), page.nextBrowse)
            }
        }
        let load: @Sendable (Int) async throws -> PluginBrowse
        switch request {
        case .collection(let method, _): load = { try await source.collection(method, offset: $0).0 }
        case .entity(let item) where item.kind != .station: load = { try await source.entity(item, offset: $0).0 }
        case .search(let query, let kind): load = { try await source.searchCatalog(query, kind: kind, offset: $0).0 }
        default: return nil
        }
        return .following(offset) { offset in
            let page = try await load(offset)
            return (page.sections.flatMap(\.tracks), page.nextOffset)
        }
    }
    private var saveAction: (method: String, on: String, off: String)? {
        guard case .entity(let item) = request else { return nil }
        switch item.kind {
        case .album: return ("saveAlbum", "收藏专辑", "取消收藏专辑")
        case .artist: return ("followArtist", "关注作者", "取消关注作者")
        case .playlist: return item.value["mine"] != .bool(true) ? ("savePlaylist", "收藏歌单", "取消收藏歌单") : nil
        case .show: return ("subscribeShow", "订阅播客", "取消订阅")
        case .station: return nil
        }
    }
    @ViewBuilder private func playlistTrackActions(_ track: Track, index: Int) -> some View {
        if case .entity(let item) = request, item.canRemoveTracks {
            if capabilities.contains("removeFromPlaylist") { Button(source.manifest.playlistRemoveTitle, role: .destructive) { Task { await playlistTracks("removeFromPlaylist", ids: [track.sourceTrackID]) } } }
            if item.value["fixed"] != .bool(true), capabilities.contains("movePlaylistTrack"), index > 0 { Button("向上移动") { Task { await change { try await source.mutate("movePlaylistTrack", arguments: .object(["id": .string(item.sourceID), "from": .number(Double(index)), "to": .number(Double(index - 1))])); await load() } } } }
        }
    }
    private func playlistTracks(_ method: String, ids: [String]) async {
        guard !ids.isEmpty, case .entity(let item) = request else { return }
        await change { try await source.mutate(method, arguments: .object(["id": .string(item.sourceID), "trackIds": .array(ids.map(PluginJSON.string))])); await load() }
    }
    private func playlistName(create: Bool) async {
        let name = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !name.isEmpty else { return }
        await change {
            var values: [String: PluginJSON] = ["name": .string(name)]
            if case .entity(let item) = request { values["id"] = .string(item.sourceID) }
            try await source.mutate(create ? "createPlaylist" : "renamePlaylist", arguments: .object(values)); await load()
        }
    }
    private func change(_ operation: () async throws -> Void) async { guard !changing else { return }; changing = true; defer { changing = false }; do { try await operation() } catch { self.error = error.localizedDescription } }
    private func load(append: Bool = false, refresh: Bool = false) async {
        if refresh && changing { return }
        if append { guard more, !loading else { return } }
        appendFailed = append
        loadRevision += 1
        let revision = loadRevision
        loading = true; error = nil
        defer { if revision == loadRevision { loading = false } }
        do {
            let page: PluginBrowse, hasMore: Bool, count: Int
            if refresh && (!request.isHome || filterPage != nil) { await source.invalidateCatalog() }
            let cursor = append ? nextBrowse : nil
            let effectiveRequest = cursor.map { PluginPageRequest.browse($0.page) } ?? filterPage.map(PluginPageRequest.browse) ?? request
            var loadedBrowse: PluginBrowse.Cursor?
            switch effectiveRequest {
            case .home:
                page = try await source.discoveryHome(preferences: discoveryModel?.discoveryPreferences ?? DiscoveryPreferences(), refresh: refresh)
                navigationPreviews = [:]
                hasMore = false; count = 0
            case .browse(let value):
                let at = cursor?.offset ?? (append ? offset : 0)
                loadedBrowse = .init(page: value, offset: at)
                (page, hasMore, count) = try await source.browsePage(value, offset: at, refresh: refresh)
            case .collection(let method, _): (page, hasMore, count) = try await source.collection(method, offset: append ? offset : 0)
            case .entity(let item): (page, hasMore, count) = try await source.entity(item, offset: append ? offset : 0)
            case .search(let query, let kind): (page, hasMore, count) = try await source.searchCatalog(query, kind: kind, offset: append ? offset : 0)
            }
            guard revision == loadRevision, !Task.isCancelled else { return }
            if !append { visitedBrowse = [] }
            if let loadedBrowse { visitedBrowse.insert(loadedBrowse) }
            nextBrowse = page.nextBrowse.flatMap { visitedBrowse.contains($0) ? nil : $0 }
            let previous = append ? content : nil
            if let previous { content = previous.appending(page, offset: offset) }
            else { content = page }
            let (followingOffset, overflow) = offset.addingReportingOverflow(max(1, count))
            offset = page.nextOffset ?? (append && !overflow ? followingOffset : count)
            if !page.tabs.isEmpty { filterTabs = page.tabs }
            if request.isHome && filterPage == nil { homeTab = page.selectedTab }
            let addedItems = previous.map { old in
                let oldCount = old.sections.reduce(0) { $0 + $1.tracks.count + $1.entities.count + $1.links.count }
                return (content?.sections.reduce(0) { $0 + $1.tracks.count + $1.entities.count + $1.links.count } ?? 0) > oldCount
            } ?? true
            more = hasMore && (count == 0 || addedItems) && (loadedBrowse == nil || nextBrowse != nil)
            artworkPrefetch?.cancel()
            let artwork = page.artworkTracks(sourceID: source.manifest.id)
            artworkPrefetch = Task { await ArtworkCache.shared.prefetch(artwork) }
        } catch { if revision == loadRevision, !Task.isCancelled { self.error = error.localizedDescription } }
    }
}

struct PluginCatalogSearch: View {
    let source: PluginSource
    let select: ([Track], Int) -> Void
    let menu: (Track) -> AnyView
    @State private var input = ""
    @State private var query = ""
    @State private var kind = "tracks"
    var body: some View {
        VStack {
            Picker("类型", selection: $kind) {
                ForEach([("tracks", "歌曲"), ("albums", "专辑"), ("artists", "作者"), ("playlists", "歌单"), ("shows", "播客")], id: \.0) { key, title in Text(LocalizedStringKey(title)).tag(key) }
            }.pickerStyle(.segmented).padding(.horizontal)
            if !query.isEmpty { PluginCatalogPage(source: source, request: .search(query, kind), select: select, menu: menu).id(query + kind) }
            else { ContentUnavailableView("搜索音源", systemImage: "magnifyingglass") }
        }.searchable(text: $input).onSubmit(of: .search) { query = input.trimmingCharacters(in: .whitespacesAndNewlines) }.navigationTitle("搜索音源")
    }
}
