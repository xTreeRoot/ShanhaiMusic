import MBFoundation
import SwiftUI

/// 原生资源中心只负责交互；目录、搜索历史与观看记录由插件持久化。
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
    @State private var searchTracks: [Track]?
    @State private var searchMore = false
    @State private var searchTotal = 0
    @State private var sources: [String] = []
    @State private var warnings: [String] = []
    @State private var downloads: [ResourceDownloadEntry] = []
    @State private var folder: String?
    @State private var folderName = ""
    @State private var folderURL = ""
    @State private var folderResource: String?
    @State private var folderEditor = false
    @State private var selected: Track?
    @State private var busy = false
    @State private var error: String?
    private let tabs = ["发现", "目录", "收藏", "下载", "观看历史"]
    var body: some View {
        VStack(spacing: 0) {
            ScrollView(.horizontal) {
                HStack(spacing: 8) { ForEach(tabs.indices, id: \.self) { index in
                    Button(tabs[index]) { tab = index; filter = ""; mediaType = ""; change(index == 3 ? "downloads" : "snapshot") }
                        .buttonStyle(.bordered).tint(tab == index ? .red : .secondary)
                        .accessibilityIdentifier("resource-tab-\(index)")
                        .accessibilityAddTraits(tab == index ? .isSelected : [])
                } }.padding(.horizontal, 16).padding(.vertical, 8)
            }.scrollIndicators(.hidden).accessibilityIdentifier("resource-hub-tabs")
            List {
                Section {
                    HStack {
                        if tab == 0 {
                            TextField("关键词、磁力或 HTTPS 媒体地址", text: $query).autocorrectionDisabled().submitLabel(.search).onSubmit { search() }
                                #if os(iOS)
                                .textInputAutocapitalization(.never)
                                #endif
                            Button { search() } label: { Image(systemName: "magnifyingglass") }.disabled(busy).accessibilityLabel("搜索资源")
                        } else { TextField("在\(tabs[tab])中搜索", text: $filter).autocorrectionDisabled() }
                    }
                    if busy { ProgressView() }
                    if let error { Text(error).font(.footnote).foregroundStyle(.red) }
                    if library.undoAvailable { Button("撤销删除") { change("undo") }.disabled(busy) }
                }
                switch tab {
                case 0: discover
                case 1: folders
                case 2: Section("我的收藏") { resourceRows(library.favorites) }
                case 3: downloadRows
                default: history
                }
            }
                #if os(iOS)
                .listStyle(.insetGrouped)
                #else
                .listStyle(.inset)
                #endif
                .refreshable { await perform(tab == 3 ? "downloads" : "snapshot") }
                .accessibilityIdentifier("resource-hub-list")
        }
        .task { await perform() }
        .task(id: tab) {
            while tab == 3, !Task.isCancelled {
                await perform("downloads")
                do { try await Task.sleep(for: .seconds(2)) } catch { return }
            }
        }
        .sheet(item: $selected) { track in
            NavigationStack {
                ResourceHubDetail(source: source, track: track, folders: library.folders, play: play, saveFolder: { value in
                    selected = nil; tab = 1; folder = nil; folderResource = value.sourceTrackID; folderName = value.title; folderURL = ""; folderEditor = true
                })
                .toolbar { ToolbarItem(placement: .confirmationAction) { Button("完成") { selected = nil } } }
            }.presentationDetents([.medium, .large])
        }
        .sheet(isPresented: $folderEditor) {
            NavigationStack {
                Form {
                    TextField("目录名称", text: $folderName)
                    if folder == nil && folderResource == nil {
                        TextField("可选：磁力或媒体链接", text: $folderURL).autocorrectionDisabled()
                            #if os(iOS)
                            .textInputAutocapitalization(.never)
                            #endif
                    }
                    Button(folder == nil ? "新建目录" : "保存名称") {
                        var values: [String: PluginJSON] = ["name": .string(folderName)]
                        if let folder { values["id"] = .string(folder) }
                        if let folderResource { values["resourceId"] = .string(folderResource) }
                        if !folderURL.isEmpty { values["url"] = .string(folderURL) }
                        change(folder == nil ? "createFolder" : "renameFolder", values)
                        folderEditor = false
                    }.disabled(folderName.trimmingCharacters(in: .whitespaces).isEmpty || busy)
                }.navigationTitle(folder == nil ? "新建目录" : "重命名目录")
                    .toolbar { Button("取消") { folderEditor = false } }
            }.presentationDetents([.medium])
        }
    }
    @ViewBuilder private var discover: some View {
        Section {
            Picker("类型", selection: $mediaType) { Text("全部").tag(""); Text("音乐").tag("music"); Text("视频").tag("video"); Text("混合").tag("mixed"); Text("其他").tag("other") }
            Picker("排序", selection: $sort) { Text("做种数").tag("seeders"); Text("大小").tag("size"); Text("名称").tag("name") }
            Picker("来源", selection: $searchSource) { Text("全部").tag("all"); ForEach(sources, id: \.self) { Text($0).tag($0) } }
            Toggle("隐藏无做种资源", isOn: $seededOnly)
        }.onChange(of: mediaType) { _, _ in search() }.onChange(of: sort) { _, _ in search() }
            .onChange(of: searchSource) { _, _ in search() }.onChange(of: seededOnly) { _, _ in search() }
        if let searchTracks {
            Section("搜索结果 \(searchTracks.count) / \(searchTotal)") {
                Button("返回发现") { self.searchTracks = nil }
                ForEach(warnings, id: \.self) { Text($0).foregroundStyle(.secondary).font(.footnote) }
                resourceRows(searchTracks)
                if searchMore { Button("加载更多") { search(more: true) }.disabled(busy) }
            }
        } else {
            Section {
                ForEach(library.searchHistory) { entry in
                    Button(entry.label) { query = entry.query; search() }.lineLimit(2)
                        .swipeActions { Button("删除", role: .destructive) { change("removeSearchHistory", ["id": .string(entry.id)]) } }
                }
                if !library.searchHistory.isEmpty { Button("清空搜索历史", role: .destructive) { change("clearSearchHistory") } }
            } header: { Text("搜索历史") }
            Section("常用目录") { ForEach(library.folders.prefix(5)) { value in Button(value.name) { folder = value.id; tab = 1; if value.resources.count == 1 { selected = value.resources.first } } } }
            Section("最近收藏") { resourceRows(Array(library.favorites.prefix(5))) }
        }
    }
    @ViewBuilder private var folders: some View {
        Section {
            Button("新建目录", systemImage: "folder.badge.plus") { folder = nil; folderResource = nil; folderName = ""; folderURL = ""; folderEditor = true }
            if let value = library.folders.first(where: { $0.id == folder }) {
                Button("返回全部目录") { folder = nil }
                HStack { Text(value.name).font(.headline); Spacer(); Menu {
                    Button("重命名") { folderName = value.name; folderEditor = true }
                    Button("删除目录", role: .destructive) { change("removeFolder", ["id": .string(value.id)]); folder = nil }
                } label: { Image(systemName: "ellipsis") } }
                resourceRows(value.resources)
            } else {
                ForEach(library.folders.filter { matches($0.name) }) { value in
                    Button { folder = value.id; if value.resources.count == 1 { selected = value.resources.first } } label: { Label("\(value.name) · \(value.resources.count)", systemImage: "folder") }
                }
            }
        }
    }
    @ViewBuilder private var downloadRows: some View {
        Section("下载任务") {
            if downloads.isEmpty { Text("暂无下载任务").foregroundStyle(.secondary) }
            ForEach(downloads.filter { matches($0.resource.title) }) { entry in
                Button { selected = entry.resource } label: {
                    VStack(alignment: .leading, spacing: 8) {
                        Text(entry.resource.title).lineLimit(2)
                        ProgressView(value: min(1, max(0, entry.state.progress ?? 0)))
                        Text("\(entry.state.state) · \(size(entry.state.downloaded ?? 0)) / \(size(entry.state.size ?? 0)) · \(size(entry.state.downloadRate ?? 0))/s").font(.caption).foregroundStyle(.secondary)
                    }
                }.buttonStyle(.plain)
            }
        }
    }
    @ViewBuilder private var history: some View {
        let entries = library.playbackHistory.filter { matches($0.track.title) && (mediaType.isEmpty || $0.track.resourceType == mediaType) }
        Section {
            Picker("类型", selection: $mediaType) { Text("全部").tag(""); Text("音乐").tag("music"); Text("视频").tag("video") }
            Button("清空观看历史", role: .destructive) { change("clearPlaybackHistory") }.disabled(busy || library.playbackHistory.isEmpty)
        }
        ForEach(Array(Set(entries.map { Calendar.current.startOfDay(for: $0.updatedAt) })).sorted(by: >), id: \.self) { date in
            Section(date.formatted(date: .abbreviated, time: .omitted)) {
                ForEach(entries.filter { Calendar.current.isDate($0.updatedAt, inSameDayAs: date) }) { entry in
                    Button { play(entry.resourceID, entry.fileIndex, entry.position) } label: {
                        HStack { VStack(alignment: .leading, spacing: 5) {
                            Text(entry.track.title).lineLimit(2)
                            Text("\(resourceTypeName(entry.track.resourceType)) · \(clock(entry.position)) / \(clock(entry.duration))").font(.caption).foregroundStyle(.secondary)
                        }; Spacer(); Image(systemName: "play.circle.fill") }
                    }.buttonStyle(.plain).disabled(busy)
                        .swipeActions { Button("删除", role: .destructive) { change("removePlaybackHistory", ["id": .string(entry.id)]) } }
                }
            }
        }
        if entries.isEmpty { Text("暂无观看记录").foregroundStyle(.secondary) }
    }
    @ViewBuilder private func resourceRows(_ tracks: [Track]) -> some View {
        let values = tracks.filter { matches($0.title) }
        if values.isEmpty { Text("没有匹配的资源").foregroundStyle(.secondary) }
        ForEach(values) { track in
            VStack(alignment: .leading, spacing: 8) {
                Button { selected = track } label: { Text(track.title).font(.headline).lineLimit(3).frame(maxWidth: .infinity, alignment: .leading) }.buttonStyle(.plain)
                Text([resourceTypeName(track.resourceType), track.resourceSize.map(size), track.resourceSeeders.map { "做种 \($0)" }, track.resourceSources?.joined(separator: " / ")].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(.secondary)
                HStack {
                    let saved = library.favorites.contains { $0.id == track.id }
                    Button(saved ? "已收藏" : "收藏", systemImage: saved ? "heart.fill" : "heart") {
                        Task { guard !busy else { return }; busy = true
                            do { try await source.resourceFavorite(id: track.sourceTrackID, on: !saved); busy = false; await perform() }
                            catch { busy = false; self.error = error.localizedDescription }
                        }
                    }
                    if track.resourceTransport != "stream" { Button("下载", systemImage: "arrow.down.circle") { selected = track } }
                    Menu { ForEach(library.folders) { value in
                        Button(value.name) { change("addToFolder", ["id": .string(value.id), "resourceId": .string(track.sourceTrackID)]) }
                    }; Button("保存为新目录") { folder = nil; folderName = track.title; folderURL = ""; folderResource = track.sourceTrackID; folderEditor = true }
                        if let folder, tab == 1 { Button("从目录移除", role: .destructive) { change("removeFromFolder", ["id": .string(folder), "resourceId": .string(track.sourceTrackID)]) } }
                    } label: { Image(systemName: "folder.badge.plus") }
                }.font(.subheadline).buttonStyle(.borderless).disabled(busy)
            }.padding(.vertical, 5)
        }
    }
    private func matches(_ text: String) -> Bool { filter.isEmpty || text.localizedCaseInsensitiveContains(filter) }
    private func size(_ value: Int64) -> String { ByteCountFormatter.string(fromByteCount: value, countStyle: .file) }
    private func clock(_ ms: Int64) -> String { String(format: "%02d:%02d", ms / 60_000, ms / 1_000 % 60) }
    private func search(more: Bool = false) {
        guard !query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return }
        change("search", ["query": .string(query), "offset": .number(Double(more ? searchTracks?.count ?? 0 : 0)),
            "mediaType": .string(mediaType), "sort": .string(sort), "source": .string(searchSource), "hideNoSeeders": .bool(seededOnly)], append: more)
    }
    private func play(_ resource: String, _ index: Int, _ position: Int64) {
        change("playFile", ["resourceId": .string(resource), "fileIndex": .number(Double(index))], resume: position)
    }
    private func change(_ action: String, _ values: [String: PluginJSON] = [:], append: Bool = false, resume: Int64 = 0) {
        Task { await perform(action, values, append: append, resume: resume) }
    }
    @MainActor private func perform(_ action: String = "snapshot", _ values: [String: PluginJSON] = [:], append: Bool = false, resume: Int64 = 0) async {
        guard !busy else { return }; busy = true; error = nil
        defer { busy = false }
        do {
            let result = try await source.resourceLibrary(action, values: values)
            guard !Task.isCancelled else { return }
            library = result
            if let tracks = result.searchTracks {
                searchTracks = append ? (searchTracks ?? []) + tracks : tracks
                searchMore = result.searchMore; searchTotal = result.searchTotal; sources = result.searchSources; warnings = result.warnings
            }
            if let downloads = result.downloads { self.downloads = downloads }
            if let track = result.playable {
                let queue = result.queue.isEmpty ? [track] : result.queue
                select(queue, queue.firstIndex(where: { $0.id == track.id }) ?? 0)
                if resume > 0 { playback?.rememberPlaylist(source.manifest.id + "/resource/" + (track.resourceParentID ?? track.id), startingAt: resume) }
                selected = nil
            }
        } catch is CancellationError {} catch { self.error = error.localizedDescription }
    }
}
