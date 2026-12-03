import MBFoundation
import SwiftUI

/// 资源页只解释通用插件合同，搜索与持久化由独立插件完成。
struct ResourceHubView: View {
    let source: PluginSource
    let select: ([Track], Int) -> Void
    @Environment(\.stationPlayback) private var playback
    @State private var library = ResourceLibrarySnapshot()
    @State private var tab = 0
    @State private var query = ""
    @State private var filter = ""
    @State private var mediaType = ""
    @State private var sort = "seeders"
    @State private var searchSource = "all"
    @State private var seededOnly = false
    @State private var searchRevision = 0
    @State private var searchTask: Task<Void, Never>?
    @State private var searchTracks: [Track]?
    @State private var searchMore = false
    @State private var searchTotal = 0
    @State private var sources: [String] = []
    @State private var warnings: [String] = []
    @State private var downloads: [ResourceDownloadEntry] = []
    @State private var states: [String: ResourceDownload] = [:]
    @State private var working: Set<String> = []
    @State private var folder: String?
    @State private var renameID: String?
    @State private var folderName = ""
    @State private var folderURL = ""
    @State private var folderResource: String?
    @State private var folderEditor = false
    @State private var historyEditor = false
    @State private var selected: Track?
    @State private var refreshing = false
    @State private var downloadRevision = 0
    @State private var pendingRemoval: Track?
    @State private var busy = false
    @State private var error: String?
    private let tabs = ["发现", "目录", "收藏", "下载", "观看历史"]
    var body: some View {
        VStack(spacing: 0) {
            navigation
            Divider()
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 18) {
                    searchBar
                    if busy { ProgressView().frame(maxWidth: .infinity).accessibilityIdentifier("resource-page-loading") }
                    if let error { Text(error).font(.footnote).foregroundStyle(.red) }
                    if library.undoAvailable { Button("撤销删除") { change("undo") }.disabled(busy) }
                    switch tab {
                    case 0: discover
                    case 1: folders
                    case 2:
                        typeFilters
                        resourceRows(library.favorites)
                        if !filter.isEmpty && library.favorites.filter({ matches($0.title) }).isEmpty {
                            Button("全网搜这个词") { query = filter; filter = ""; mediaType = ""; tab = 0; search() }
                        }
                    case 3: downloadRows
                    default: history
                    }
                }.padding(20).id("resource-page-\(tab)-\(folder ?? "")")
            }.accessibilityIdentifier("resource-hub-list")
                .refreshable { await refresh() }
        }.background(Color.clear).buttonStyle(.plain)
        .task { await perform() }
        .task(id: tab) {
            while tab == 3, !Task.isCancelled {
                await perform("downloads", background: true)
                do { try await Task.sleep(for: .seconds(2)) } catch { return }
            }
        }
        .task(id: "folder-\(tab)-\(folder ?? "")") {
            guard tab == 1 else { return }
            await loadFolder()
            while tab == 1, folder != nil, !Task.isCancelled {
                do { try await Task.sleep(for: .seconds(2)) } catch { return }
                if states.values.contains(where: { ["metadata", "downloading"].contains($0.state) }) { await loadFolder() }
            }
        }
        .sheet(item: $selected, onDismiss: { Task { await refresh() } }) { track in
            NavigationStack {
                ResourceHubDetail(source: source, track: track, folders: library.folders,
                    saved: library.favorites.contains { $0.id == track.id }, play: play,
                    saveFolder: { value in selected = nil; prepareFolder(track: value) },
                    changed: { Task { await perform() } },
                    resolved: { value in
                        states[track.id] = value
                        searchTracks = searchTracks?.map { $0.id == track.id ? value.resolvedTrack($0) : $0 }
                    })
                    .toolbar { ToolbarItem(placement: .confirmationAction) { Button("完成") { selected = nil } } }
            }.presentationDetents([.medium, .large])
        }
        .sheet(isPresented: $folderEditor) { folderForm }
        .sheet(isPresented: $historyEditor) { searchHistorySheet }
        .alert("删除下载任务？", isPresented: Binding(get: { pendingRemoval != nil }, set: { if !$0 { pendingRemoval = nil } }), presenting: pendingRemoval) { track in
            Button("删除任务", role: .destructive) { download(track, "remove"); pendingRemoval = nil }
            Button("取消", role: .cancel) { pendingRemoval = nil }
        } message: { _ in Text("已下载文件会保留") }
    }
    private var navigation: some View {
        HStack(spacing: 4) {
            ForEach(0..<4) { index in
                Button { switchTab(index) } label: {
                    Text(tabs[index]).font(.system(size: 14, weight: tab == index ? .semibold : .regular))
                        .frame(maxWidth: .infinity).frame(height: 44)
                        .overlay(alignment: .bottom) { if tab == index { Rectangle().fill(Color.red).frame(height: 2) } }
                }.buttonStyle(.plain).foregroundStyle(tab == index ? Color.red : .secondary)
                    .accessibilityIdentifier("resource-tab-\(index)")
                    .accessibilityAddTraits(tab == index ? .isSelected : [])
            }
            Button { switchTab(4) } label: { Image(systemName: "clock.arrow.circlepath").frame(width: 38, height: 44) }
                .accessibilityLabel("观看历史").accessibilityIdentifier("resource-tab-4")
            Button { prepareFolder() } label: { Image(systemName: "folder.badge.plus").frame(width: 38, height: 44) }.accessibilityLabel("新建目录")
        }.padding(.horizontal, 16).tint(.primary)
    }
    private var searchBar: some View {
        HStack(spacing: 10) {
            Image(systemName: "magnifyingglass").foregroundStyle(.secondary)
            Text(tab == 0 ? "全网" : tab == 1 ? "目录内" : tab == 2 ? "收藏内" : tab == 4 ? "历史内" : "下载内")
                .font(.caption).foregroundStyle(.secondary)
            if tab == 0 {
                TextField("关键词、磁力或媒体地址", text: $query).autocorrectionDisabled().submitLabel(.search).onSubmit { search() }
                    #if os(iOS)
                    .textInputAutocapitalization(.never)
                    #endif
                if !query.isEmpty { clearButton }
                Button("搜索") { search() }.buttonStyle(.borderedProminent).tint(.red).disabled(busy).accessibilityLabel("搜索资源")
            } else {
                TextField(tab == 1 ? "搜索目录里的文件" : "在\(tabs[tab])中搜索", text: $filter).autocorrectionDisabled()
                if !filter.isEmpty { clearButton }
            }
        }.textFieldStyle(.plain).padding(10)
            .overlay(RoundedRectangle(cornerRadius: 12).stroke(.primary.opacity(0.1)))
    }
    private var clearButton: some View {
        Button {
            if tab == 0 {
                searchRevision += 1; searchTask?.cancel(); searchTask = nil
                query = ""; searchTracks = nil; selected = nil; searchMore = false; searchTotal = 0; sources = []; warnings = []; error = nil; busy = false
            } else { filter = "" }
        } label: { Image(systemName: "xmark.circle.fill").foregroundStyle(.secondary).frame(width: 30, height: 36) }
            .buttonStyle(.plain).accessibilityLabel("清空搜索").accessibilityIdentifier("resource-clear-search")
    }
    @ViewBuilder private var discover: some View {
        if let searchTracks {
            HStack { Button("返回发现") { self.searchTracks = nil }; Spacer(); Text("\(searchTracks.count) / \(searchTotal)").font(.caption).foregroundStyle(.secondary) }
            typeFilters
            HStack {
                Menu("排序") { Button("做种数") { sort = "seeders"; search() }; Button("大小") { sort = "size"; search() }; Button("名称") { sort = "name"; search() } }
                Menu("来源") { Button("全部") { searchSource = "all"; search() }; ForEach(sources, id: \.self) { value in Button(value) { searchSource = value; search() } } }
                Toggle("有做种", isOn: $seededOnly).font(.caption).onChange(of: seededOnly) { _, _ in search() }
            }.font(.subheadline)
            ForEach(warnings, id: \.self) { Text($0).font(.footnote).foregroundStyle(.secondary) }
            resourceRows(searchTracks)
            if searchMore { Button("加载更多") { search(more: true) }.disabled(busy) }
        } else {
            ScrollView(.horizontal) {
                HStack(spacing: 8) {
                    Text("最近").font(.caption).foregroundStyle(.secondary)
                    ForEach(library.searchHistory.prefix(3)) { entry in
                        Button(entry.label) { query = entry.query; search() }.font(.caption).lineLimit(1).buttonStyle(.plain).padding(.horizontal, 10).padding(.vertical, 8).overlay(Capsule().stroke(Color.primary.opacity(0.12)))
                    }
                    Button { historyEditor = true } label: { Image(systemName: "ellipsis").frame(width: 40, height: 40) }.accessibilityLabel("管理搜索历史")
                }
            }.scrollIndicators(.hidden)
            if let entry = library.playbackHistory.first {
                sectionHeading("继续观看", action: "观看历史") { switchTab(4) }
                historyRow(entry, removable: false)
            }
            sectionHeading("我的目录", action: "全部目录") { folder = nil; switchTab(1) }
            folderTiles(Array(library.folders.prefix(4)))
            sectionHeading("最近收藏", action: "全部收藏") { switchTab(2) }
            resourceRows(Array(library.favorites.prefix(2)))
        }
    }
    private func sectionHeading(_ title: String, action: String, click: @escaping () -> Void) -> some View {
        HStack { Text(title).font(.system(size: 15,weight: .semibold)); Spacer(); Button(action, action: click).font(.caption).foregroundStyle(.red) }.padding(.top, 4)
    }
    private var typeFilters: some View {
        ScrollView(.horizontal) {
            HStack(spacing: 8) {
                ForEach(tab == 4 ? ["", "music", "video"] : tab == 1 ? ["", "music", "video", "image", "other"] : ["", "music", "video", "mixed", "other"], id: \.self) { value in
                    Button(value.isEmpty ? "全部" : resourceTypeName(value)) { mediaType = value; if tab == 0 { search() } }
                        .font(.caption.weight(.semibold)).padding(.horizontal, 14).padding(.vertical, 9)
                        .overlay(Capsule().stroke(mediaType == value ? Color.red : Color.primary.opacity(0.12)))
                        .foregroundStyle(mediaType == value ? Color.red : .secondary)
                }
            }
        }.scrollIndicators(.hidden)
    }
    private func folderTiles(_ values: [ResourceFolder]) -> some View {
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 145), spacing: 12)], spacing: 12) {
            ForEach(values.filter { matches($0.name) }) { value in
                Button { folder = value.id; filter = ""; tab = 1 } label: {
                    VStack(alignment: .leading, spacing: 12) {
                        Image(systemName: "folder").font(.title2).foregroundStyle(.red)
                        Text(value.name).font(.system(size: 13,weight: .semibold)).lineLimit(1)
                        Text(folderCount(value)).font(.caption).foregroundStyle(.secondary)
                    }.frame(maxWidth: .infinity, alignment: .leading).padding(13)

                        .overlay(RoundedRectangle(cornerRadius: 12).stroke(.primary.opacity(0.08)))
                }.buttonStyle(.plain).accessibilityLabel("\(value.name) · \(value.resources.count)")
            }
        }
    }
    @ViewBuilder private var folders: some View {
        if let value = library.folders.first(where: { $0.id == folder }) {
            HStack {
                Button("全部目录") { folder = nil; filter = "" }; Spacer()
                Menu { Button("重命名") { prepareFolder(rename: value) }; Button("删除目录", role: .destructive) { change("removeFolder", ["id": .string(value.id)]) } } label: { Image(systemName: "ellipsis").frame(width: 44, height: 44) }
            }
            Text(value.name).font(.title3.bold())
            typeFilters
            ForEach(value.resources) { track in
                HStack { Button(track.title) { selected = track }.font(.subheadline.weight(.semibold)); Spacer()
                    Button { change("removeFromFolder", ["id": .string(value.id), "resourceId": .string(track.sourceTrackID)]) } label: { Image(systemName: "minus.circle") }.accessibilityLabel("从目录移除")
                }
                if let state = states[track.id] {
                    ForEach(state.files.filter { matches($0.name) && (mediaType.isEmpty || $0.mediaType == mediaType) }) { file in
                        ResourceHubFileRow(file: file, busy: busy || working.contains(track.id), play: { play(track.sourceTrackID, file.index, 0) }, download: { download(track, "start") })
                    }
                    if state.files.isEmpty { Text("正在获取文件列表").font(.caption).foregroundStyle(.secondary) }
                } else { Button("读取文件列表") { Task { await loadFolder() } }.disabled(working.contains(track.id)) }
            }
            if value.resources.isEmpty { Text("目录还是空的，可在资源详情中整理到此目录").font(.subheadline).foregroundStyle(.secondary) }
        } else {
            folderTiles(library.folders)
            if library.folders.isEmpty { Text("还没有目录").foregroundStyle(.secondary) }
        }
    }
    @ViewBuilder private var downloadRows: some View {
        HStack { Text("\(downloads.count) 个任务").font(.caption).foregroundStyle(.secondary); Spacer()
            Button("全部暂停") { Task { for entry in downloads where ["downloading", "metadata"].contains(entry.state.state) { await updateDownload(entry.resource, "pause") } } }
                .disabled(!downloads.contains { ["downloading", "metadata"].contains($0.state.state) })
        }
        ForEach(downloads.filter { matches($0.resource.title) }) { entry in
            HStack(spacing: 12) {
                VStack(alignment: .leading, spacing: 8) {
                    Button(entry.resource.title) { selected = entry.resource }.buttonStyle(.plain).font(.subheadline.weight(.semibold)).lineLimit(2)
                    ProgressView(value: min(1, max(0, entry.state.progress ?? 0))).tint(.red)
                    Text("\(resourceStateName(entry.state.state)) · \(Int((entry.state.progress ?? 0) * 100))% · \(size(entry.state.downloadRate ?? 0))/s").font(.caption).foregroundStyle(.secondary)
                    if entry.state.savePath != nil { ResourceStorageButton(source: source, state: entry.state).font(.caption) }
                }
                Button(entry.state.state == "complete" ? "文件" : entry.state.state == "paused" ? "继续" : ["downloading", "metadata"].contains(entry.state.state) ? "暂停" : "重试") {
                    if entry.state.state == "complete" { selected = entry.resource } else { download(entry.resource, entry.state.state == "paused" ? "resume" : ["downloading", "metadata"].contains(entry.state.state) ? "pause" : "start") }
                }.font(.caption).buttonStyle(.plain).disabled(working.contains(entry.id))
                Button { pendingRemoval = entry.resource } label: { Image(systemName: "trash").frame(width: 40, height: 44) }
                    .buttonStyle(.plain).foregroundStyle(.secondary).disabled(working.contains(entry.id)).accessibilityLabel("删除下载任务").accessibilityIdentifier("resource-remove-task")
            }.padding(.vertical, 10)
            Divider()
        }
        if downloads.isEmpty { Text("暂无下载任务").foregroundStyle(.secondary) }
    }
    @ViewBuilder private var history: some View {
        HStack { Button("返回发现") { switchTab(0) }; Spacer(); Button("清空观看历史", role: .destructive) { change("clearPlaybackHistory") }.disabled(busy || library.playbackHistory.isEmpty) }
        typeFilters
        let entries = library.playbackHistory.filter { matches($0.track.title) && (mediaType.isEmpty || $0.track.resourceType == mediaType) }
        ForEach(Dictionary(grouping: entries, by: { Calendar.current.startOfDay(for: $0.updatedAt) }).keys.sorted(by: >), id: \.self) { day in
            Text(day, style: .date).font(.caption.weight(.semibold)).foregroundStyle(.secondary)
            ForEach(entries.filter { Calendar.current.isDate($0.updatedAt, inSameDayAs: day) }) { historyRow($0, removable: true) }
        }
        if entries.isEmpty { Text("暂无观看记录").foregroundStyle(.secondary) }
    }
    private func historyRow(_ entry: ResourcePlaybackEntry, removable: Bool) -> some View {
        HStack(spacing: 12) {
            Image(systemName: resourceSymbol(entry.track.resourceType)).foregroundStyle(.secondary).frame(width: 34, height: 38)
            VStack(alignment: .leading, spacing: 7) {
                Text(entry.track.title).font(.system(size: 14,weight: .semibold)).lineLimit(2)
                Text("\(clock(entry.position)) / \(clock(entry.duration))").font(.caption).foregroundStyle(.secondary)
                if entry.duration > 0 { ProgressView(value: min(1, Double(entry.position) / Double(entry.duration))).tint(.red) }
            }
            Spacer(minLength: 0)
            Button { play(entry.resourceID, entry.fileIndex, entry.resumePosition) } label: { Label(entry.resumePosition > 0 ? "继续观看" : "再次播放", systemImage: "play").font(.caption) }.buttonStyle(.plain).tint(.secondary).accessibilityLabel(entry.resumePosition > 0 ? "继续播放" : "再次播放").disabled(busy)
            if removable { Button { change("removePlaybackHistory", ["id": .string(entry.id)]) } label: { Image(systemName: "xmark").frame(width: 36, height: 44) }.accessibilityLabel("删除观看记录").foregroundStyle(.secondary) }
        }.padding(.vertical, 12).overlay(alignment: .bottom) { Divider() }.overlay(alignment: .top) { Divider() }
    }
    @ViewBuilder private func resourceRows(_ tracks: [Track]) -> some View {
        let values = tracks.map { states[$0.id]?.resolvedTrack($0) ?? $0 }.filter { matches($0.title) && (mediaType.isEmpty || $0.resourceType == mediaType) }
        if values.isEmpty { Text("没有匹配的资源").font(.subheadline).foregroundStyle(.secondary) }
        let rows = values.map { track in
            ResourceHubTrackRow(track: track,
                detail: [resourceTypeName(track.resourceType), track.resourceSize.map(size), track.resourceSeeders.map { "\($0) 做种" }, track.resourceSources?.joined(separator: " · ")].compactMap { $0 }.joined(separator: " · "),
                saved: library.favorites.contains { $0.id == track.id }, busy: busy, downloading: working.contains(track.id),
                open: { selected = track },
                favorite: { favorite(track, !library.favorites.contains { $0.id == track.id }) },
                primary: { if track.resourceTransport == "stream" { play(track.sourceTrackID, 0, 0) } else { download(track, "start") } })
        }
        ForEach(rows) { row in row }
    }
    private var folderForm: some View {
        NavigationStack {
            Form {
                TextField("目录名称", text: $folderName)
                if renameID == nil && folderResource == nil { TextField("可选：磁力或媒体链接", text: $folderURL).autocorrectionDisabled() }
                if let error { Text(error).foregroundStyle(.red) }
                Button(renameID == nil ? "新建目录" : "保存名称") {
                    var values: [String: PluginJSON] = ["name": .string(folderName)]
                    if let renameID { values["id"] = .string(renameID) }
                    if let folderResource { values["resourceId"] = .string(folderResource) }
                    if !folderURL.isEmpty { values["url"] = .string(folderURL) }
                    change(renameID == nil ? "createFolder" : "renameFolder", values)
                }.disabled(folderName.trimmingCharacters(in: .whitespaces).isEmpty || busy)
            }.navigationTitle(renameID == nil ? "新建目录" : "重命名目录").toolbar { Button("取消") { folderEditor = false } }
        }.presentationDetents([.medium])
    }
    private var searchHistorySheet: some View {
        NavigationStack {
            List {
                ForEach(library.searchHistory) { entry in
                    HStack { Button(entry.label) { query = entry.query; tab = 0; historyEditor = false; search() }; Spacer()
                        Button { change("removeSearchHistory", ["id": .string(entry.id)]) } label: { Image(systemName: "xmark") }.accessibilityLabel("删除历史")
                    }.buttonStyle(.borderless)
                }
                Button("清空搜索历史", role: .destructive) { change("clearSearchHistory") }.disabled(busy || library.searchHistory.isEmpty)
            }.navigationTitle("搜索历史").toolbar { Button("完成") { historyEditor = false } }
        }.presentationDetents([.medium, .large])
    }
    private func folderCount(_ value: ResourceFolder) -> String {
        let known = value.resources.allSatisfy { states[$0.id] != nil }
        return known ? "\(value.resources.reduce(0) { $0 + (states[$1.id]?.files.count ?? 0) }) 个文件 · \(value.resources.count) 条资源" : "\(value.resources.count) 条资源"
    }
    private func matches(_ text: String) -> Bool { filter.isEmpty || text.localizedCaseInsensitiveContains(filter) }
    private func size(_ value: Int64) -> String { ByteCountFormatter.string(fromByteCount: value, countStyle: .file) }
    private func clock(_ ms: Int64) -> String { String(format: "%02d:%02d", ms / 60_000, ms / 1_000 % 60) }
    private func switchTab(_ value: Int) { tab = value; filter = ""; mediaType = ""; change(value == 3 ? "downloads" : "snapshot") }
    private func prepareFolder(track: Track? = nil, rename: ResourceFolder? = nil) {
        renameID = rename?.id; folderName = rename?.name ?? track?.title ?? ""; folderURL = ""; folderResource = track?.sourceTrackID; error = nil; folderEditor = true
    }
    @MainActor private func loadFolder() async {
        guard let value = library.folders.first(where: { $0.id == folder }) else { return }
        for track in value.resources { await updateDownload(track, "inspect") }
    }
    @MainActor private func refresh() async { await perform(tab == 3 ? "downloads" : "snapshot"); if tab == 1 { await loadFolder() } }
    private func download(_ track: Track, _ action: String) { Task { await updateDownload(track, action) } }
    @MainActor private func updateDownload(_ track: Track, _ action: String) async {
        guard !working.contains(track.id) else { return }; working.insert(track.id); defer { working.remove(track.id) }
        if ["start", "pause", "resume", "remove"].contains(action) { downloadRevision += 1 }
        do {
            let value = try await source.resourceAction(id: track.sourceTrackID, action: action)
            guard !Task.isCancelled else { return }
            if action == "remove" {
                downloads.removeAll { $0.id == track.id }; states.removeValue(forKey: track.id)
                if selected?.id == track.id { selected = nil }
                return
            }
            states[track.id] = value
            downloads = downloads.map { $0.id == track.id ? ResourceDownloadEntry(resource: track, state: value) : $0 }
            error = nil
        } catch is CancellationError {} catch { self.error = error.localizedDescription }
    }
    private func favorite(_ track: Track, _ on: Bool) {
        Task { guard !busy else { return }; busy = true
            do { try await source.resourceFavorite(id: track.sourceTrackID, on: on); busy = false; await perform() }
            catch { busy = false; self.error = error.localizedDescription }
        }
    }
    private func search(more: Bool = false) {
        guard !query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return }
        guard !busy else { return }
        searchRevision += 1
        let values: [String: PluginJSON] = ["query": .string(query), "offset": .number(Double(more ? searchTracks?.count ?? 0 : 0)), "mediaType": .string(mediaType), "sort": .string(sort), "source": .string(searchSource), "hideNoSeeders": .bool(seededOnly)]
        searchTask = Task { await perform("search", values, append: more) }
    }
    private func play(_ resource: String, _ index: Int, _ position: Int64) { change("playFile", ["resourceId": .string(resource), "fileIndex": .number(Double(index))], resume: position) }
    private func change(_ action: String, _ values: [String: PluginJSON] = [:], append: Bool = false, resume: Int64 = 0) { Task { await perform(action, values, append: append, resume: resume) } }
    @MainActor private func perform(_ action: String = "snapshot", _ values: [String: PluginJSON] = [:], append: Bool = false, resume: Int64 = 0, background: Bool = false) async {
        guard !busy, !background || !refreshing && working.isEmpty else { return }
        let revision = downloadRevision
        let queryRevision = searchRevision
        if background { refreshing = true } else { busy = true; error = nil }
        defer { if background { refreshing = false } else if action != "search" || queryRevision == searchRevision { busy = false } }
        do {
            let result = try await source.resourceLibrary(action, values: values)
            guard !Task.isCancelled, action != "search" || queryRevision == searchRevision else { return }
            if background {
                if revision == downloadRevision, let values = result.downloads { downloads = values }
                return
            }
            library = result
            if action == "createFolder" { folder = nil }
            if action == "createFolder" || action == "renameFolder" { folderEditor = false; folderResource = nil; renameID = nil; tab = 1; filter = "" }
            if action == "removeFolder" { folder = nil }
            if let tracks = result.searchTracks {
                searchTracks = append ? (searchTracks ?? []) + tracks : tracks; searchMore = result.searchMore; searchTotal = result.searchTotal; sources = result.searchSources; warnings = result.warnings
                if action == "search", !append, values["query"]?.string?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased().hasPrefix("magnet:") == true, tracks.count == 1 { selected = tracks[0] }
            }
            if let downloads = result.downloads { self.downloads = downloads }
            if let track = result.playable {
                let queue = result.queue.isEmpty ? [track] : result.queue
                select(queue, queue.firstIndex(where: { $0.id == track.id }) ?? 0)
                if resume > 0 { playback?.rememberPlaylist(source.manifest.id + "/resource/" + (track.resourceParentID ?? track.id), startingAt: resume) }
                selected = nil
            }
        } catch is CancellationError {} catch {
            if !Task.isCancelled, action != "search" || queryRevision == searchRevision { self.error = error.localizedDescription }
        }
    }
}
