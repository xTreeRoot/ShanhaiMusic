import MBFoundation
import SwiftUI

/// 资源页只解释通用插件合同，搜索与持久化由独立插件完成。
struct ResourceHubView: View {
    let source: PluginSource
    var initialQuery = ""
    let select: ([Track], Int) -> Void
    @Environment(\.stationPlayback) private var playback
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.scenePhase) private var scenePhase
    @State private var library = ResourceLibrarySnapshot()
    @State private var tab = 0
    @State private var query = ""
    @State private var appliedInitialQuery = false
    @State private var submittedQuery = ""
    @State private var searchMediaType = ""
    @FocusState private var searchFocused: Bool
    @State private var filter = ""
    @State private var mediaType = ""
    @State private var sort = "seeders"
    @State private var searchSource = "all"
    @State private var seededOnly = false
    @State private var searchRevision = 0
    @State private var searchTask: Task<Void, Never>?
    @State private var searchTracks: [Track]?
    @State private var searchMore = false
    @State private var loadingNextPage = false
    @State private var searchTotal = 0
    @State private var sources: [String] = []
    @State private var completedSources = 0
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
    @State private var detailPreviewIndex: Int?
    @State private var pendingPlayback: (queue: [Track], index: Int, resume: Int64)?
    @State private var refreshing = false
    @State private var downloadRevision = 0
    @State private var pausingAll = false
    #if os(iOS)
    @State private var backgroundDownload: ResourceBackgroundDownloadStatus?
    @State private var requestingBackgroundDownload = false
    #endif
    @State private var downloadToast: String?
    @State private var pendingRemoval: Track?
    @State private var busy = false
    @State private var error: String?
    private let tabs = ["发现", "目录", "收藏", "下载", "观看历史"]
    private var searchAccent: Color {
        colorScheme == .dark ? Color(red: 1, green: 0.49, blue: 0.54) : Color(red: 0.85, green: 0.18, blue: 0.26)
    }
    var body: some View {
        VStack(spacing: 0) {
            navigation
            Divider()
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 18) {
                    if tab != 1 && tab != 3 { searchBar }
                    if busy && !loadingNextPage { ProgressView().frame(maxWidth: .infinity).accessibilityIdentifier("resource-page-loading") }
                    if let error { Text(error).font(.footnote).foregroundStyle(.red) }
                    switch tab {
                    case 0: discover
                    case 1: folders
                    case 2:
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
        }.background(Color.clear).buttonStyle(.plain).resourceDownloadToast($downloadToast)
        .task {
            await perform()
            if !Task.isCancelled, !appliedInitialQuery {
                appliedInitialQuery = true
                guard query.isEmpty, !initialQuery.isEmpty else { return }
                query = initialQuery
                search()
            }
        }
        .task(id: tab == 3 && scenePhase == .active) {
            while tab == 3, scenePhase == .active, !Task.isCancelled {
                await perform("downloads", background: true)
                #if os(iOS)
                if !Task.isCancelled { backgroundDownload = await source.resourceBackgroundDownloadStatus() }
                #endif
                do { try await Task.sleep(for: .seconds(2)) } catch { return }
            }
        }
        .task(id: "folder-\(tab)-\(folder ?? "")") {
            guard tab == 1 else { return }
            await loadFolder()
            while tab == 1, folder != nil, !Task.isCancelled {
                do { try await Task.sleep(for: .seconds(2)) } catch { return }
                if states.values.contains(where: { $0.isActive }) { await loadFolder(polling: true) }
            }
        }
        .sheet(item: $selected, onDismiss: detailDismissed) { track in
            NavigationStack {
                ResourceHubDetail(source: source, track: track, folders: library.folders,
                    saved: library.favorites.contains { $0.id == track.id }, supportsFileSelection: library.supportsFileSelection, play: play,
                    saveFolder: { value in selected = nil; prepareFolder(track: value) },
                    changed: { Task { await perform() } },
                    resolved: { value in
                        states[track.id] = value
                        if let index = searchTracks?.firstIndex(where: { $0.id == track.id }), let previous = searchTracks?[index] {
                            let updated = value.resolvedTrack(previous)
                            if updated != previous { searchTracks?[index] = updated }
                        }
                        if value.transferRequested == true, track.resourceParentID == nil { cacheDownload(track, value) }
                    }, initialPreviewIndex: detailPreviewIndex)
                    .toolbar { ToolbarItem(placement: .confirmationAction) { Button("完成") { selected = nil } } }
            }.presentationDetents([.medium, .large])
        }
        .sheet(isPresented: $folderEditor) { folderForm }
        .sheet(isPresented: $historyEditor) { searchHistorySheet }
        .alert("删除下载和文件？", isPresented: Binding(get: { pendingRemoval != nil }, set: { if !$0 { pendingRemoval = nil } }), presenting: pendingRemoval) { track in
            Button("删除下载和文件", role: .destructive) { download(track, "remove"); pendingRemoval = nil }
            Button("取消", role: .cancel) { pendingRemoval = nil }
        } message: { _ in Text("会永久删除此任务的已下载文件、标题目录和下载记录，无法撤销。") }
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
                .foregroundStyle(tab == 4 ? Color.red : .primary)
                .accessibilityLabel("观看历史").accessibilityIdentifier("resource-tab-4")
            Button { prepareFolder() } label: { Image(systemName: "folder.badge.plus").frame(width: 38, height: 44) }.accessibilityLabel("新建目录")
        }.padding(.horizontal, 16).tint(.primary)
    }
    private var searchBar: some View {
        HStack(spacing: 10) {
            Image(systemName: "magnifyingglass").foregroundStyle(.secondary)
            if tab == 0 {
                TextField("搜索资源，或粘贴磁力链接", text: $query).autocorrectionDisabled().focused($searchFocused)
                    .accessibilityIdentifier("resource-search-field").submitLabel(.search).onSubmit { search() }
                    #if os(iOS)
                    .textInputAutocapitalization(.never)
                    #endif
                if !query.isEmpty { clearButton }
                Button("搜索") { search() }.buttonStyle(.borderedProminent)
                    .buttonBorderShape(.roundedRectangle(radius: 8)).tint(searchAccent)
                    .disabled(busy || query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    .accessibilityLabel("搜索资源")
            } else {
                TextField(tab == 1 ? "搜索目录里的文件" : "在\(tabs[tab])中搜索", text: $filter).autocorrectionDisabled()
                if !filter.isEmpty { clearButton }
            }
        }.textFieldStyle(.plain).padding(8).padding(.leading, 4)
            .background(.primary.opacity(0.035), in: RoundedRectangle(cornerRadius: 12))
            .overlay(RoundedRectangle(cornerRadius: 12).stroke(.primary.opacity(0.1)))
    }
    private var clearButton: some View {
        Button {
            if tab == 0 { clearSearch() }
            else { filter = "" }
        } label: { Image(systemName: "xmark.circle.fill").foregroundStyle(.secondary).frame(width: 30, height: 36) }
            .buttonStyle(.plain).accessibilityLabel("清空搜索").accessibilityIdentifier("resource-clear-search")
    }
    @ViewBuilder private var discover: some View {
        if let searchTracks {
            HStack {
                Text("搜索结果 · \(searchTotal) 条")
                    .accessibilityIdentifier("resource-search-summary")
                Spacer()
                if completedSources > 0 {
                    Text("\(completedSources) 个来源已完成")
                        .foregroundStyle(colorScheme == .dark ? Color(red: 0.48, green: 0.86, blue: 0.66) : Color(red: 0.11, green: 0.45, blue: 0.32))
                }
            }.font(.caption).foregroundStyle(.secondary)
            HStack(spacing: 4) {
                ForEach(["", "music", "video", "software"], id: \.self) { kind in
                    Button(kind.isEmpty ? "全部" : resourceTypeName(kind)) {
                        searchMediaType = kind
                        search(refine: true)
                    }
                    .font(.subheadline).padding(.horizontal, 8).frame(minHeight: 36)
                    .foregroundStyle(searchMediaType == kind ? searchAccent : .secondary)
                    .background(searchMediaType == kind ? searchAccent.opacity(0.09) : .clear, in: RoundedRectangle(cornerRadius: 8))
                    .accessibilityAddTraits(searchMediaType == kind ? .isSelected : [])
                }
                Spacer(minLength: 0)
                searchOptions
            }.disabled(busy)
            Divider()
            ForEach(warnings, id: \.self) { Text($0).font(.footnote).foregroundStyle(.secondary) }
            if searchTracks.isEmpty {
                ContentUnavailableView {
                    Label("没有找到相关资源", systemImage: "magnifyingglass")
                } description: {
                    Text("试试英文名称，或减少关键词。")
                } actions: {
                    Button("清除筛选", action: clearSearch)
                        .padding(.horizontal, 12).frame(minHeight: 40)
                        .foregroundStyle(.secondary)
                        .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(.primary.opacity(0.12)))
                }
            } else {
                resourceRows(searchTracks, filtered: false)
            }
            if searchMore, !searchTracks.isEmpty {
                ProgressView().opacity(loadingNextPage ? 1 : 0).frame(maxWidth: .infinity)
                    .accessibilityHidden(!loadingNextPage)
                    .onAppear { search(more: true) }
                    .id("next-resource-page-\(searchTracks.count)")
            }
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
    private var searchOptions: some View {
        Menu {
            Button("做种最多") { sort = "seeders"; search(refine: true) }
            Button("体积最小") { sort = "size"; search(refine: true) }
            Button("按名称") { sort = "name"; search(refine: true) }
            if !sources.isEmpty {
                Menu("来源") {
                    Button("全部来源") { searchSource = "all"; search(refine: true) }
                    ForEach(sources, id: \.self) { value in
                        Button(value) { searchSource = value; search(refine: true) }
                    }
                }
            }
            Button(seededOnly ? "显示无做种资源" : "只看有做种") { seededOnly.toggle(); search(refine: true) }
        } label: {
            HStack(spacing: 5) {
                Text(sort == "size" ? "体积最小" : sort == "name" ? "按名称" : "做种最多")
                Image(systemName: "chevron.down").accessibilityHidden(true)
            }
            .font(.caption.weight(.medium)).padding(.horizontal, 9).frame(minHeight: 36)
            .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(.primary.opacity(0.12)))
        }.accessibilityIdentifier("resource-search-sort")
    }
    private func sectionHeading(_ title: String, action: String, click: @escaping () -> Void) -> some View {
        HStack { Text(title).font(.system(size: 15,weight: .semibold)); Spacer(); Button(action, action: click).font(.caption).foregroundStyle(.red) }.padding(.top, 4)
    }
    private var typeFilters: some View {
        ScrollView(.horizontal) {
            HStack(spacing: 8) {
                ForEach(tab == 4 ? ["", "music", "video"] : tab == 1 ? ["", "music", "video", "image", "other"] : ["", "music", "video", "mixed", "other"], id: \.self) { value in
                    Button(value.isEmpty ? "全部" : resourceTypeName(value)) { mediaType = value }
                        .font(.caption.weight(.semibold)).padding(.horizontal, 14).padding(.vertical, 9)
                        .overlay(Capsule().stroke(mediaType == value ? Color.red : Color.primary.opacity(0.12)))
                        .foregroundStyle(mediaType == value ? Color.red : .secondary)
                }
            }
        }.scrollIndicators(.hidden)
    }
    private func folderTiles(_ values: [ResourceFolder]) -> some View {
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 145), spacing: 12)], spacing: 12) {
            ForEach(values) { value in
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
            ForEach(value.resources) { track in
                HStack {
                    Button { selected = track } label: {
                        Label(track.title, systemImage: track.resourceParentID == nil ? "folder" : resourceSymbol(track.resourceType))
                            .font(.subheadline.weight(.semibold)).lineLimit(2)
                    }.accessibilityLabel(track.title)
                    Spacer()
                    Menu {
                        Button("查看文件", systemImage: "doc.text.magnifyingglass") { selected = track }
                        Button("从目录移除", systemImage: "minus.circle", role: .destructive) {
                            change("removeFromFolder", ["id": .string(value.id), "resourceId": .string(track.sourceTrackID)])
                        }
                    } label: { Image(systemName: "ellipsis").frame(width: 44, height: 44) }.accessibilityLabel("资源操作")
                }
                if track.resourceParentID == nil {
                    if let state = states[track.id] {
                        ForEach(state.files) { file in
                            ResourceHubFileRow(file: file, busy: busy || working.contains(track.id), play: { play(track.sourceTrackID, file.index, 0) },
                                download: { download(track, "start", file: file) }, transferState: state.transferState(for: file),
                                preview: { detailPreviewIndex = file.index; selected = track })
                        }
                        if state.files.isEmpty { Text("正在获取文件列表").font(.caption).foregroundStyle(.secondary) }
                    } else { Button("读取文件列表") { Task { await loadFolder() } }.disabled(working.contains(track.id)) }
                }
            }
            if value.resources.isEmpty { Text("目录还是空的，可在资源详情中整理到此目录").font(.subheadline).foregroundStyle(.secondary) }
        } else {
            folderTiles(library.folders)
            if library.folders.isEmpty { Text("还没有目录").foregroundStyle(.secondary) }
        }
    }
    @ViewBuilder private var downloadRows: some View {
        if source.manifest.permissions?.torrent == true { ResourceDownloadLocationPicker(source: source) }
        HStack { Text("\(downloads.count) 个任务").font(.caption).foregroundStyle(.secondary); Spacer()
            Button("全部暂停") { Task { await pauseAllDownloads() } }
                .disabled(pausingAll || !working.isEmpty || !downloads.contains { $0.state.canPauseTransfer })
        }
        #if os(iOS)
        if let backgroundDownload, downloads.contains(where: { $0.state.canPauseTransfer || $0.state.state == "saving" }) {
            backgroundDownloadControl(backgroundDownload)
        }
        #endif
        ForEach(downloads) { entry in
            HStack(spacing: 12) {
                VStack(alignment: .leading, spacing: 8) {
                    Button(entry.resource.title) { selected = entry.resource }.buttonStyle(.plain).font(.subheadline.weight(.semibold)).lineLimit(2)
                    if entry.state.state == "checking" { ProgressView(value: min(1, max(0, entry.state.checkProgress ?? 0))).tint(.red) }
                    else if !entry.state.isPreparing { ProgressView(value: min(1, max(0, entry.state.progress ?? 0))).tint(.red) }
                    Text(downloadStatus(entry.state)).font(.caption).foregroundStyle(.secondary)
                    if let message = entry.state.message, !message.isEmpty { Text(message).font(.caption).foregroundStyle(.secondary) }
                    if entry.state.savePath != nil { ResourceStorageButton(source: source, state: entry.state).font(.caption) }
                }
                Button(["complete", "saving"].contains(entry.state.state) ? "文件" : entry.state.state == "saveError" ? "重试保存" : entry.state.state == "paused" ? "继续" : entry.state.canPauseTransfer ? "暂停" : "重试") {
                    if ["complete", "saving"].contains(entry.state.state) { selected = entry.resource }
                    else { download(entry.resource, ["paused", "saveError"].contains(entry.state.state) ? "resume" : entry.state.canPauseTransfer ? "pause" : "start") }
                }.font(.caption).buttonStyle(.plain).disabled(pausingAll || working.contains(entry.id))
                Button { pendingRemoval = entry.resource } label: { Image(systemName: "trash").frame(width: 40, height: 44) }
                    .buttonStyle(.plain).foregroundStyle(.secondary).disabled(working.contains(entry.id)).accessibilityLabel("删除下载任务").accessibilityIdentifier("resource-remove-task")
            }.padding(.vertical, 10)
            Divider()
        }
        if downloads.isEmpty { Text("暂无下载任务").foregroundStyle(.secondary) }
    }
    #if os(iOS)
    @ViewBuilder private func backgroundDownloadControl(_ state: ResourceBackgroundDownloadStatus) -> some View {
        switch state {
        case .running:
            Label("后台下载已启动，可锁屏", systemImage: "checkmark.circle")
                .font(.caption).foregroundStyle(.secondary)
        case .waitingForSystem:
            Label("等待 iOS 启动后台下载", systemImage: "clock")
                .font(.caption).foregroundStyle(.secondary)
        case .available, .systemUnavailable:
            Button(state == .available ? "锁屏后继续下载" : "重试后台下载", systemImage: "arrow.down.circle") {
                Task { await requestBackgroundDownload() }
            }
            .buttonStyle(.bordered).font(.caption)
            .disabled(requestingBackgroundDownload || pausingAll || !working.isEmpty)
            .accessibilityIdentifier("resource-request-background-download")
        }
    }

    @MainActor private func requestBackgroundDownload() async {
        guard !requestingBackgroundDownload else { return }
        requestingBackgroundDownload = true
        defer { requestingBackgroundDownload = false }
        do {
            backgroundDownload = try await source.continueResourceDownloadsInBackground()
        } catch is CancellationError {} catch { self.error = error.localizedDescription }
    }
    #endif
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
    @ViewBuilder private func resourceRows(_ tracks: [Track], filtered: Bool = true) -> some View {
        let values = tracks.map { states[$0.id]?.resolvedTrack($0) ?? $0 }.filter { !filtered || (matches($0.title) && (mediaType.isEmpty || $0.resourceType == mediaType)) }
        if values.isEmpty { Text("没有匹配的资源").font(.subheadline).foregroundStyle(.secondary) }
        let rows = values.map { track in
            ResourceHubTrackRow(track: track,
                detail: [resourceTypeName(track.resourceType), track.resourceSize.map(size), track.resourceSeeders.map { "\($0) 做种" }, track.resourceSources?.joined(separator: " · ")].compactMap { $0 }.joined(separator: " · "),
                saved: library.favorites.contains { $0.id == track.id }, busy: busy, downloading: working.contains(track.id),
                open: { selected = track },
                favorite: { favorite(track, !library.favorites.contains { $0.id == track.id }) },
                primary: {
                    if track.resourceParentID != nil { selected = track }
                    else if track.resourceTransport == "stream" { play(track.sourceTrackID, 0, 0) }
                    else { download(track, "start") }
                })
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
        let known = value.resources.allSatisfy { $0.resourceParentID != nil || states[$0.id] != nil }
        return known ? "\(value.resources.reduce(0) { $0 + ($1.resourceParentID == nil ? states[$1.id]?.files.count ?? 0 : 1) }) 个文件 · \(value.resources.count) 条资源" : "\(value.resources.count) 条资源"
    }
    private func matches(_ text: String) -> Bool { filter.isEmpty || text.localizedCaseInsensitiveContains(filter) }
    private func size(_ value: Int64) -> String { ByteCountFormatter.string(fromByteCount: value, countStyle: .file) }
    private func clock(_ ms: Int64) -> String { String(format: "%02d:%02d", ms / 60_000, ms / 1_000 % 60) }
    private func switchTab(_ value: Int) { if tab != value { mediaType = "" }; tab = value; filter = ""; if value != 3 { change("snapshot") } }
    private func prepareFolder(track: Track? = nil, rename: ResourceFolder? = nil) {
        renameID = rename?.id; folderName = rename?.name ?? track?.title ?? ""; folderURL = ""; folderResource = track?.sourceTrackID; error = nil; folderEditor = true
    }
    @MainActor private func loadFolder(polling: Bool = false) async {
        guard let value = library.folders.first(where: { $0.id == folder }) else { return }
        for track in value.resources where track.resourceParentID == nil { await updateDownload(track, "inspect", polling: polling) }
    }
    @MainActor private func refresh() async { await perform(tab == 3 ? "downloads" : "snapshot"); if tab == 1 { await loadFolder() } }
    private func download(_ track: Track, _ action: String, file: ResourceDownload.File? = nil) {
        Task { await updateDownload(track, action, file: file) }
    }
    private func downloadStatus(_ state: ResourceDownload) -> String {
        let label = resourceStateName(state.state)
        if state.isPreparing { return label }
        let progress = Int(min(1, max(0, state.progress ?? 0)) * 100)
        let bytes = state.downloadRate ?? 0
        return bytes > 0 ? "\(label) · \(progress)% · \(size(bytes))/s" : "\(label) · \(progress)%"
    }
    private func cacheDownload(_ track: Track, _ state: ResourceDownload) {
        let entry = ResourceDownloadEntry(resource: state.resolvedTrack(track), state: state)
        if let index = downloads.firstIndex(where: { $0.id == track.id }) {
            if downloads[index] != entry { downloads[index] = entry }
        }
        else if state.transferRequested == true, track.resourceParentID == nil { downloads.append(entry) }
    }
    @MainActor private func pauseAllDownloads() async {
        guard !pausingAll, working.isEmpty else { return }
        pausingAll = true; downloadRevision += 1
        defer { pausingAll = false }
        do {
            if source.manifest.permissions?.torrent == true { try await source.pauseResourceDownloads() }
            else { for entry in downloads where entry.state.canPauseTransfer { _ = try await source.resourceAction(id: entry.resource.sourceTrackID, action: "pause") } }
            if let entries = try await source.resourceLibrary("downloads").downloads {
                downloads = entries
                for entry in entries { states[entry.id] = entry.state }
            }
        } catch { self.error = error.localizedDescription }
    }
    @MainActor private func updateDownload(_ track: Track, _ action: String, file: ResourceDownload.File? = nil, polling: Bool = false) async {
        guard !pausingAll, !working.contains(track.id) else { return }
        if !polling { working.insert(track.id) }
        defer { if !polling { working.remove(track.id) } }
        if action != "inspect" { downloadRevision += 1 }
        let revision = downloadRevision
        do {
            let index = action == "start" ? file?.index ?? track.resourceFileIndex : nil
            let value = try await source.resourceAction(id: track.sourceTrackID, action: action, fileIndex: index)
            guard !Task.isCancelled, !polling || revision == downloadRevision else { return }
            if action == "remove" {
                downloads.removeAll { $0.id == track.id }; states.removeValue(forKey: track.id)
                if selected?.id == track.id { selected = nil }
                return
            }
            if states[track.id] != value { states[track.id] = value; cacheDownload(track, value) }
            if let file { downloadToast = resourceDownloadFeedback(file: file, state: value.state) }
            if !polling { error = nil }
        } catch is CancellationError {} catch { if !polling { self.error = error.localizedDescription } }
    }
    private func favorite(_ track: Track, _ on: Bool) {
        Task { guard !busy else { return }; busy = true
            do { try await source.resourceFavorite(id: track.sourceTrackID, on: on); busy = false; await perform() }
            catch { busy = false; self.error = error.localizedDescription }
        }
    }
    private func clearSearch() {
        searchRevision += 1
        if let searchTask { searchTask.cancel(); self.searchTask = nil; busy = false }
        query = ""; submittedQuery = ""; searchTracks = nil; searchMore = false; loadingNextPage = false; searchTotal = 0
        sources = []; completedSources = 0; warnings = []; error = nil
        searchMediaType = ""; sort = "seeders"; searchSource = "all"; seededOnly = false
    }
    private func search(more: Bool = false, refine: Bool = false) {
        let term = (more || refine ? submittedQuery : query).trimmingCharacters(in: .whitespacesAndNewlines)
        guard !term.isEmpty, !busy, !loadingNextPage else { return }
        loadingNextPage = more
        searchFocused = false
        if !more && !refine && term != submittedQuery {
            searchMediaType = ""; searchSource = "all"; seededOnly = false
        }
        submittedQuery = term
        searchRevision += 1
        let revision = searchRevision
        let values: [String: PluginJSON] = ["query": .string(term), "offset": .number(Double(more ? searchTracks?.count ?? 0 : 0)), "mediaType": .string(searchMediaType), "sort": .string(sort), "source": .string(searchSource), "hideNoSeeders": .bool(seededOnly)]
        searchTask = Task {
            await perform("search", values, append: more, openDirectLink: !more && !refine)
            if revision == searchRevision { searchTask = nil; loadingNextPage = false }
        }
    }
    private func play(_ resource: String, _ index: Int, _ position: Int64) { change("playFile", ["resourceId": .string(resource), "fileIndex": .number(Double(index))], resume: position) }
    private func detailDismissed() {
        detailPreviewIndex = nil
        if let request = pendingPlayback {
            pendingPlayback = nil
            startPlayback(request.queue, at: request.index, resume: request.resume)
        }
        Task { await refresh() }
    }
    private func startPlayback(_ queue: [Track], at index: Int, resume: Int64) {
        select(queue, index)
        if resume > 0 {
            let track = queue[index]
            playback?.rememberPlaylist(source.manifest.id + "/resource/" + (track.resourceParentID ?? track.id), startingAt: resume)
        }
    }
    private func change(_ action: String, _ values: [String: PluginJSON] = [:], append: Bool = false, resume: Int64 = 0) { Task { await perform(action, values, append: append, resume: resume) } }
    @MainActor private func perform(_ action: String = "snapshot", _ values: [String: PluginJSON] = [:], append: Bool = false, resume: Int64 = 0, background: Bool = false, openDirectLink: Bool = false) async {
        guard !busy, !background || !refreshing && working.isEmpty && !pausingAll else { return }
        let revision = downloadRevision
        let queryRevision = searchRevision
        if background { refreshing = true } else { busy = true; error = nil }
        defer { if background { refreshing = false } else if action != "search" || queryRevision == searchRevision { busy = false } }
        do {
            let result = try await source.resourceLibrary(action, values: values)
            guard !Task.isCancelled, action != "search" || queryRevision == searchRevision else { return }
            if background {
                if revision == downloadRevision, let values = result.downloads, downloads != values { downloads = values }
                return
            }
            library = result
            if action == "createFolder" { folder = nil }
            if action == "createFolder" || action == "renameFolder" { folderEditor = false; folderResource = nil; renameID = nil; tab = 1; filter = "" }
            if action == "removeFolder" { folder = nil }
            if let tracks = result.searchTracks {
                searchTracks = append ? (searchTracks ?? []) + tracks : tracks; searchMore = result.searchMore && !tracks.isEmpty; searchTotal = result.searchTotal; sources = result.searchSources; completedSources = result.completedSearchSources; warnings = result.warnings
                if tab == 0, openDirectLink, let term = values["query"]?.string?.lowercased(), tracks.count == 1,
                   term.hasPrefix("magnet:") || (term.hasPrefix("https://") && tracks[0].resourceTransport == "stream") {
                    selected = tracks[0]
                }
            }
            if revision == downloadRevision, let downloads = result.downloads { self.downloads = downloads }
            if let track = result.playable {
                let queue = result.queue.isEmpty ? [track] : result.queue
                let index = queue.firstIndex(where: { $0.id == track.id }) ?? 0
                if selected != nil {
                    // 详情退出后才打开播放器，避免导航与 sheet 退场争用画面。
                    pendingPlayback = (queue, index, resume)
                    selected = nil
                } else {
                    startPlayback(queue, at: index, resume: resume)
                }
            }
        } catch is CancellationError {} catch {
            if !Task.isCancelled, action != "search" || queryRevision == searchRevision { self.error = error.localizedDescription }
        }
    }
}
