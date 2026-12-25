import MBFoundation
import SwiftUI

enum MBPage: Hashable {
    case discovery(DiscoveryCategory), video, library(LibraryRoute)
    case pluginPage(String, String), pluginCollection(String, String)
}
private enum MBTab: String, Hashable { case discover, search, library, account, settings }


/// 手机使用系统标签栏；平板使用居中的横向导航。所有页面共用同一播放会话。
public struct MBRootView: View {
    @State private var selectedTab = MBTab.discover
    @Namespace private var playerTransition
    @State private var trackSearch: SearchModel
    @State private var showingSearchPlatforms = false
    @State private var modeNotice: String?
    @State private var modeNoticeID = UUID()
    @State private var searchTarget: String?
    @State private var resourceSearchSource: PluginSource?
    @State private var playback: PlaybackModel
    @State private var video: VideoModel
    @State private var networkSettings = NetworkSettingsModel()
    @State private var suggestions: [String] = []
    @State private var recordedSelection = -1
    @State private var input = ""
    @State private var request: SearchRequest?
    @State private var path: [MBPage] = []
    @State private var searchPath: [MBPage] = []
    @State private var showingAppSettings = false
    @State private var showingPlayer = false
    @State private var pendingVideoFromPlayer = false
    @State private var showingQueue = false
    @State private var showingSettings = false
    @State private var showingService = false
    @State private var showingPlugins = false
    @State private var account: AccountModel
    @State private var accountPlatformID: String
    @State private var platformPlaylistTrack: Track?
    @State private var commentTrack: Track?
    @State private var resourceDetail: Track?
    @State private var systemPlayback = SystemPlaybackCoordinator()
    @State private var downloads: DownloadModel
    @State private var preferences = PreferencesModel()
    @State private var cachedAudioIDs: Set<String> = []
    private let cacheLibrary: MediaLibrary
    @State private var cacheDownloads: CacheDownloadModel
    #if os(iOS)
    @State private var pictureInPicture = VideoPictureInPicture()
    #endif
    @State private var skin: BackgroundSkin
    @State private var localLibrary: LocalLibraryModel
    @State private var previewLibrary: DemoLibrary?
    @State private var columns: NavigationSplitViewVisibility = .all
    @FocusState private var inputFocused: Bool
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.horizontalSizeClass) private var sizeClass
    @State private var source: any MusicSource
    @State private var selectedSourceID: String
    @State private var plugins: PluginModel
    @State private var platformData = PlatformDataModel()
    @State private var fusion = FusionLibraryModel()
    @State private var fusionTrack: Track?
    @State private var currentInteractions: (any InteractionSource)?
    @State private var interactionTrackID: String?
    @State private var currentLibrarySource: (any LibrarySource)?
    @State private var currentPluginSource: PluginSource?
    private let router: SourceRouter
    private let initialSource: any MusicSource
    private let initialSourceID: String
    private let demo: Bool
    private let demoTrackProblems: Bool
    private var playbackIsDemo: Bool {
        #if DEBUG
        demo && !ProcessInfo.processInfo.arguments.contains("--demo-playback-failures")
            && ProcessInfo.processInfo.environment["MB_RESOURCE_VIDEO_FIXTURE"] == nil
        #else
        demo
        #endif
    }
    private var search: SearchModel { trackSearch }
    private var skinAccent: Color { skin.preview == nil && skin.image == nil ? MBTheme.accent : (skin.preview != nil ? skin.previewStyle : preferences.values.backgroundStyle).accent.color }

    public init(source: any MusicSource, sourceID: String = "demo", demo: Bool = false) {
        let preview = demo ? DemoLibrary() : nil
        cacheLibrary = preview?.media ?? .shared
        let router = SourceRouter()
        #if DEBUG
        if demo && ProcessInfo.processInfo.arguments.contains("--demo-cache-queue-fixture") {
            _cacheDownloads = State(initialValue: CacheDownloadModel(library: preview?.media ?? .shared, source: DemoCacheDownloadSource()))
        } else {
        _cacheDownloads = State(initialValue: CacheDownloadModel(library: preview?.media ?? .shared, source: router))
        }
        #else
        _cacheDownloads = State(initialValue: CacheDownloadModel(library: preview?.media ?? .shared, source: router))
        #endif
        #if DEBUG
        if let preview, ProcessInfo.processInfo.arguments.contains("--demo-device-settings") {
            let store = AppPersistence(directory: preview.pluginDirectory.deletingLastPathComponent())
            _platformData = State(initialValue: PlatformDataModel(previewPersistence: store))
            _preferences = State(initialValue: PreferencesModel(store: store, media: preview.media))
        }
        let demoTrackProblems = demo && ProcessInfo.processInfo.arguments.contains("--plugin-track-problems")
        #else
        let demoTrackProblems = false
        #endif
        self.demoTrackProblems = demoTrackProblems
        self.router = router
        self.initialSource = source; self.initialSourceID = sourceID
        _selectedSourceID = State(initialValue: sourceID)
        _trackSearch = State(initialValue: SearchModel(source: source))
        var playbackSource: (any PlaybackSource)? = demo && !demoTrackProblems ? source as? any PlaybackSource : router
        var videoSource: (any VideoSource)? = demo ? source as? any VideoSource : router
        #if DEBUG
        if demo, let fixture = DemoVideoSource.fixture() { playbackSource = fixture; videoSource = fixture }
        if demo, ProcessInfo.processInfo.environment["MB_RESOURCE_VIDEO_FIXTURE"] != nil { playbackSource = router; videoSource = router }
        if demo, ProcessInfo.processInfo.arguments.contains("--demo-playback-failures") {
            playbackSource = DemoPlaybackFailures(); videoSource = nil
        }
        #endif
        let playback = PlaybackModel(source: playbackSource, engine: NativeAudioEngine(), store: demo ? nil : AppPersistence.shared, mediaLibrary: demo ? nil : MediaLibrary.shared)
        let video = VideoModel(source: videoSource, store: demo ? nil : AppPersistence.shared)
        video.onPlaybackHoldChanged = { [weak playback] hold in playback?.holdForVideo(hold) }
        _playback = State(initialValue: playback)
        _video = State(initialValue: video)
        _source = State(initialValue: source)
        self.demo = demo
        _account = State(initialValue: AccountModel(source: source as? any AccountSource))
        _accountPlatformID = State(initialValue: sourceID)
        _downloads = State(initialValue: DownloadModel(source: demo ? source as? any PlaybackSource : router, library: preview?.media ?? .shared))
        _localLibrary = State(initialValue: LocalLibraryModel(store: preview?.store ?? .shared))
        _previewLibrary = State(initialValue: preview)
        _skin = State(initialValue: BackgroundSkin(directory: preview?.skinDirectory))
        let installer = preview.map { PluginInstaller(directory: $0.pluginDirectory) } ?? PluginInstaller()
        #if DEBUG
        if let preview, ProcessInfo.processInfo.arguments.contains("--plugin-check-demo") {
            _plugins = State(initialValue: PluginModel(installer: installer) { installer, repo in
                try await Task.sleep(for: .seconds(5))
                let fixture = try preview.pluginFixture()
                var pending = try await installer.prepare(repo == "fixture/failure" ? fixture.appendingPathComponent("missing.zip") : fixture)
                pending.releaseNotes = "优化推荐分类切换，保留完整首页内容。"
                return pending
            })
            return
        }
        #endif
        _plugins = State(initialValue: PluginModel(installer: installer))
    }

    private var tabContent: some View {
        TabView(selection: $selectedTab) {
            adaptiveNavigation
                .safeAreaInset(edge: .bottom, spacing: 0) { legacyMiniPlayer(for: .discover) }
                .tabItem { Label("发现", systemImage: "safari") }.tag(MBTab.discover)
            searchNavigation.safeAreaInset(edge: .bottom, spacing: 0) { legacyMiniPlayer(for: .search) }
                .tabItem { Label("搜索", systemImage: "magnifyingglass") }.tag(MBTab.search)
            DownloadsView(model: downloads, library: localLibrary, playback: playback, fusion: fusion,
                          node: platformData, plugins: plugins, playFusion: playFromFusion, connect: { showingService = true })
                .safeAreaInset(edge: .bottom, spacing: 0) { legacyMiniPlayer(for: .library) }
                .tabItem { Label("资料库", systemImage: "music.note.list") }.tag(MBTab.library)
            AccountLibraryView(account: account, plugin: source as? PluginSource, source: source as? any LibrarySource, playback: playback, downloads: downloads, select: select, openSettings: { if isTablet { selectedTab = .settings } else { showingAppSettings = true } }, openPlugins: { showingPlugins = true }, openService: { showingService = true }, showsSettingsButton: !isTablet)
                .safeAreaInset(edge: .bottom, spacing: 0) { legacyMiniPlayer(for: .account) }
                .tabItem { Label("我的", systemImage: "person.crop.circle") }.tag(MBTab.account)
            if isTablet {
                SettingsView(preferences: preferences, network: networkSettings, plugins: plugins, skin: skin, embedded: true)
                    .safeAreaInset(edge: .bottom, spacing: 0) { legacyMiniPlayer(for: .settings) }
                    .tabItem { Label("设置", systemImage: "gearshape") }.tag(MBTab.settings)
            }
        }
    }

    private var isTablet: Bool {
        #if os(iOS)
        UIDevice.current.userInterfaceIdiom == .pad
        #else
        false
        #endif
    }

    private var tabletNavigation: some View {
        HStack(spacing: 4) {
            tabletTab("发现", tab: .discover)
            tabletTab("搜索", tab: .search)
            tabletTab("资料库", tab: .library)
            tabletTab("我的", tab: .account)
            tabletTab("设置", tab: .settings)
            Button(action: togglePlaybackMode) {
                Image(systemName: video.mode == .music ? "music.note" : "play.rectangle")
                    .frame(width: 40, height: 40).background(.primary.opacity(0.075), in: Circle())
                    .font(.subheadline.weight(.medium)).padding(.horizontal, 12).frame(minHeight: 44)
                    .contentShape(Rectangle())
            }.buttonStyle(.plain).accessibilityIdentifier("tablet-playback-mode")
                .accessibilityLabel("切换播放模式").accessibilityValue(LocalizedStringKey(video.mode == .music ? "听歌模式" : "视频模式"))
        }.padding(.horizontal, 12).padding(.vertical, 4)
            .frame(maxWidth: .infinity)
            .modifier(SkinSurface(defaultColor: MBTheme.background))
    }

    private func tabletTab(_ title: LocalizedStringKey, tab: MBTab) -> some View {
        Button { selectedTab = tab } label: {
            Text(title).font(.subheadline.weight(.semibold)).padding(.horizontal, 14).frame(minHeight: 44)
                .background(selectedTab == tab ? skinAccent.opacity(0.12) : .clear, in: Capsule())
                .foregroundStyle(selectedTab == tab ? skinAccent : .primary)
                .contentShape(Rectangle())
        }.buttonStyle(.plain).accessibilityIdentifier("tablet-tab-" + tab.rawValue)
            .accessibilityAddTraits(selectedTab == tab ? [.isSelected] : [])
    }

    @ViewBuilder private var tabsWithPlayer: some View {
        #if os(iOS)
        if #available(iOS 26.1, *) {
            tabContent.tabViewBottomAccessory(isEnabled: playback.queue.current != nil && !video.isVisible) {
                miniPlayer(systemContainer: true)
            }
        } else { tabContent }
        #else
        tabContent
        #endif
    }

    @ViewBuilder private func legacyMiniPlayer(for tab: MBTab) -> some View {
        // 旧系统仅在当前标签的内容安全区挂载，保留唯一的封面转场来源。
        if selectedTab == tab {
            #if os(iOS)
            if #unavailable(iOS 26.1) { miniPlayer() }
            #else
            miniPlayer()
            #endif
        }
    }

    @ViewBuilder private func miniPlayer(systemContainer: Bool = false) -> some View {
        if playback.queue.current != nil && !video.isVisible {
            MiniPlayerView(playback: playback, systemContainer: systemContainer, transitionEnabled: preferences.values.growFromCover,
                           transitionNamespace: playerTransition, openQueue: { showingQueue = true }, dismissPlayback: dismissMiniPlayer) {
                if video.presentationMode == .video { video.open(); showVideo() }
                else { showingPlayer = true }
            }
        }
    }

    private func dismissMiniPlayer() {
        pendingVideoFromPlayer = false
        showingPlayer = false
        showingQueue = false
        #if os(iOS)
        pictureInPicture.stop()
        #endif
        playback.clear()
        video.handleSelection(nil, intent: .transport, positionMilliseconds: 0, playing: false)
        video.invalidatePreload()
    }

    @ViewBuilder private var tabsContainer: some View {
        if isTablet {
            VStack(spacing: 0) {
                if !video.isVisible { tabletNavigation }
                tabsWithPlayer
            }
        } else { tabsWithPlayer }
    }

    private var tabs: some View {
        tabsContainer
            #if os(iOS)
            .toolbar(isTablet ? .hidden : .automatic, for: .tabBar)
            .statusBarHidden(video.isVisible && video.aspectRatio < 1)
            #endif
            .safeAreaInset(edge: .bottom, spacing: 0) {
                if skin.preview != nil { BackgroundPreviewControls(skin: skin) {
                    let style = skin.previewStyle
                    if let opacity = await skin.confirmPreview() { preferences.values.backgroundOpacity = opacity; preferences.values.backgroundStyle = style }
                } }
            }
            .preferredColorScheme(preferences.values.appearance == .system ? nil : preferences.values.appearance == .dark ? .dark : .light)
            .playerPresentation(isPresented: $showingPlayer, onDismiss: {
                if pendingVideoFromPlayer {
                    pendingVideoFromPlayer = false
                    // 等全屏听歌页完成关闭，再改变视频可见性和导航，保留系统安全区与命中区域。
                    video.watchCurrent()
                } else if !video.isVisible {
                    path.removeAll { $0 == .video }; searchPath.removeAll { $0 == .video }
                }
            }) { NowPlayingView(playback: playback, demo: playbackIsDemo, interactionSource: currentInteractions, librarySource: currentLibrarySource, pluginSource: currentPluginSource, accountRevision: account.revision, downloads: downloads, preferences: preferences, watchVideo: video.isAudioOnly ? nil : {
                pendingVideoFromPlayer = true
                showingPlayer = false
            }).modifier(CoverTransitionDestination(enabled: preferences.values.growFromCover, namespace: playerTransition)) }
            .sheet(isPresented: $showingQueue) { QueueView(playback: playback) }
            .sheet(isPresented: $showingService) { ShanhaiServiceView(model: platformData, preferences: preferences, plugins: plugins, downloads: downloads, library: localLibrary, playback: playback, accounts: verifiedProfileAccount.map { [selectedSourceID: $0.name] } ?? [:], names: sourceDisplayNames, providers: discoveryProviders) { id in
                showingService = false; switchSource(id); selectedTab = .account
            } }
            .sheet(isPresented: $showingAppSettings) { SettingsView(preferences: preferences, network: networkSettings, plugins: plugins, skin: skin) }
            .sheet(item: $resourceDetail) { track in
                NavigationStack { ResourceDetailView(track: track, library: localLibrary)
                    .toolbar { ToolbarItem(placement: .cancellationAction) { Button("完成") { resourceDetail = nil } } }
                }
            }
            .sheet(item: $fusionTrack) { track in FusionTrackPicker(track: track, model: fusion, node: platformData) }
            .sheet(item: $platformPlaylistTrack) { track in
                PlatformPlaylistPicker(track: track, source: plugins.sources[track.sourceID])
            }
            .sheet(item: $commentTrack) { track in
                if let interactions = currentInteractions { CommentsView(source: interactions, track: track).id(account.revision) }
            }
            .sheet(isPresented: $showingPlugins) {
                NavigationStack {
                    PluginsView(model: plugins).toolbar { ToolbarItem(placement: .cancellationAction) { Button("完成") { showingPlugins = false }.accessibilityIdentifier("dismiss-plugins") } }
                }.modifier(PluginPreparationPresentation(model: plugins))
            }
            .onOpenURL { url in
                if plugins.ui.handleOAuthCallback(url) { return }
                if let repo = PluginInstaller.repository(fromInstallURL: url) { showingPlugins = true; Task { await plugins.prepareGitHub(repo) } }
            }
            .sheet(isPresented: $showingSettings) { NetworkSettingsView(model: networkSettings) }
    }

    private var initializedTabs: some View {
        tabs
            .task { await skin.restore() }
            .task {
                if !demo { await platformData.restore() }
                #if DEBUG
                if demo, ProcessInfo.processInfo.arguments.contains("--demo-device-settings") { await preferences.restore() }
                #endif
            }
            .environment(\.discoveryPreferencesModel, plugins)
            .task(id: "discovery:\(plugins.discoveryRevision):\(platformData.revision):\(scenePhase)") {
                if !demo, scenePhase == .active {
                    await platformData.syncDiscoveryPreferences(load: { try await plugins.loadDiscoveryPreferences() },
                        merge: { try await plugins.mergeDiscoveryPreferences($0) })
                }
            }
            .task(id: "plugins:\(plugins.revision):\(platformData.revision):\(scenePhase)") {
                if !demo, scenePhase == .active {
                    await platformData.syncPluginPreferences(load: { try await plugins.pluginPreferences() },
                        merge: { try await plugins.mergePluginPreferences($0) })
                }
            }
            .task(id: "\(selectedSourceID):\(accountPlatformID):\(account.revision):\(account.isSigningIn):\(account.isSigningOut):\(platformData.revision)") {
                if !demo { platformData.sync(verifiedProfileAccount, platform: selectedSourceID) }
            }
            .task(id: "cloud-sign-in:\(selectedSourceID):\(accountPlatformID):\(account.revision):\(account.isSigningIn):\(account.isSigningOut):\(platformData.revision):\(scenePhase)") {
                guard !demo, scenePhase == .active, platformData.authorized, selectedSourceID == accountPlatformID,
                      account.checkedLocalAccount, !account.isSigningIn, !account.isSigningOut else { return }
                if account.account == nil { await platformData.syncSignIn(account, platform: selectedSourceID, publish: false) }
                else if account.pendingCloudUpload { await platformData.syncSignIn(account, platform: selectedSourceID, publish: true) }
            }
            .task {
                if demo { await router.register(initialSource, id: initialSourceID) }
                if !demo {
                    #if os(iOS)
                    systemPlayback.connect(playback, resolveInteractions: { [router] track in
                        await router.source(for: track) as? any InteractionSource
                    }) { [video, pictureInPicture] audioOnly in
                        video.setAudioOnly(audioOnly)
                        if audioOnly { pictureInPicture.stop() }
                    }
                    #else
                    systemPlayback.connect(playback)
                    #endif
                    await plugins.restore()
                    await registerPlugins()
                }
                if !demo { await networkSettings.restore() }
                if !demo { await preferences.restore(); if let saved = preferences.values.selectedSourceID { selectedSourceID = saved }; playback.setVolume(preferences.values.volume); playback.setNormalization(preferences.values.normalization) }
                if !demo { systemPlayback.setLyricsEnabled(preferences.values.nowPlayingLyrics) }
                AppLocalization.use(preferences.values.language)
                await router.setQuality(preferences.values.quality)
                video.setQuality(preferences.values.videoQuality)
                await account.restore()
                if let previewLibrary {
                    await previewLibrary.prepare()
                    #if DEBUG
                    if ProcessInfo.processInfo.arguments.contains("--plugin-demo") {
                        do { await plugins.prepare(try previewLibrary.pluginFixture(includeTrackProblems: demoTrackProblems, refreshFixture: ProcessInfo.processInfo.arguments.contains("--refresh-fixture"), filterFixture: ProcessInfo.processInfo.arguments.contains("--filter-fixture"))) }
                        catch { plugins.reportError(error) }
                    }
                    #endif
                }
                await downloads.refresh()
                localLibrary.updateTracks(downloads.items)
                await localLibrary.restore()
                await video.restore()
                await playback.restore()
                for item in downloads.items { playback.updateLocalTrack(item.track) }
                #if DEBUG
                if demo, ProcessInfo.processInfo.arguments.contains("--playlist-focus-fixture"),
                   let track = localLibrary.catalog.tracks.first(where: { $0.sourceTrackID == "focus-36" }) {
                    playback.queue.replace(with: [track], selecting: 0)
                }
                if demo, ProcessInfo.processInfo.arguments.contains("--playlist-focus-plugin") {
                    playback.queue.replace(with: [Track(sourceID: "fixture", sourceTrackID: "sample", title: "插件示例歌曲", artist: "示例作者")], selecting: 0)
                }
                #endif
                video.updateTrack(playback.queue.current)
            }
            .task(id: selectedSourceID + ":" + String(plugins.revision) + ":" + String(preferences.isRestored)) {
                if demo || preferences.isRestored { await activateSource() }
            }
            .task(id: (playback.queue.current?.id ?? "") + ":" + String(plugins.revision)) {
                currentInteractions = nil
                interactionTrackID = nil
                currentLibrarySource = nil
                currentPluginSource = nil
                let track = playback.queue.current
                await registerPlugins()
                guard !Task.isCancelled, playback.queue.current?.id == track?.id else { return }
                systemPlayback.refreshLike()
                guard let track, let provider = await router.source(for: track), !Task.isCancelled,
                      playback.queue.current?.id == track.id else { return }
                currentLibrarySource = provider as? any LibrarySource
                currentPluginSource = provider as? PluginSource
                if let interactions = provider as? any InteractionSource {
                    let available = await interactions.capabilities().available
                    guard !Task.isCancelled, playback.queue.current?.id == track.id else { return }
                    currentInteractions = available ? interactions : nil
                    interactionTrackID = available ? track.id : nil
                }
            }
    }

    private var observedTabs: some View {
        AnyView(initializedTabs)
            .modifier(AutomaticAppUpdate(preferences: preferences,
                enabled: !demo || ProcessInfo.processInfo.arguments.contains("--demo-startup-update"),
                canPresent: skin.preview == nil && !showingPlayer && !showingQueue && !showingAppSettings && !showingService && !showingPlugins && !showingSettings && resourceDetail == nil && commentTrack == nil && !account.isSigningIn && !account.choosingSignInMethod && !video.isVisible,
                model: demo && ProcessInfo.processInfo.arguments.contains("--demo-startup-update") ? DemoCatalog.startupUpdateModel() : nil))
            .onChange(of: selectedSourceID) { _, id in if demo || preferences.isRestored { preferences.values.selectedSourceID = id } }
            .onChange(of: skin.preview != nil) { _, previewing in
                if previewing {
                    showingAppSettings = false; showingService = false; showingPlugins = false; showingSettings = false
                    showingPlayer = false; showingQueue = false
                    selectedTab = .discover; path = []
                }
            }
            .onChange(of: selectedTab) { _, _ in inputFocused = false }
            .onChange(of: plugins.revision) { _, _ in video.invalidatePreload(); Task { await registerPlugins() } }
            .onChange(of: account.revision) { _, _ in video.invalidatePreload(); systemPlayback.refreshLike() }
            .background {
                if !video.isAudioOnly { PlaybackClockObserver(playback: playback, sync: syncVideoClock) }
            }
            .onChange(of: video.isLoading) { _, _ in syncVideoClock() }
            .onChange(of: video.isBuffering) { _, _ in syncVideoClock() }
            #if os(iOS)
            .onChange(of: video.errorMessage != nil) { _, failed in
                if !demo && failed { AppPersistence.shared.logPlayback(.videoFailed) }
            }
            #endif
            .onChange(of: scenePhase, initial: true) { previous, phase in
                #if os(iOS)
                if !demo {
                    switch phase {
                    case .active: AppPersistence.shared.logPlayback(.sceneActive)
                    case .inactive: AppPersistence.shared.logPlayback(.sceneInactive)
                    case .background: AppPersistence.shared.logPlayback(.sceneBackground)
                    @unknown default: break
                    }
                }
                #endif
                playback.setProgressObservationEnabled(phase == .active)
                if phase == .active { syncVideoClock() }
                else {
                    video.suspendPreloading()
                    if previous != phase {
                        Task {
                            if playback.queue.current != nil { await playback.saveNow() }
                            if !demo { await preferences.flush() }
                        }
                    }
                }
            }
            .onChange(of: preferences.values) { _, _ in
                AppLocalization.use(preferences.values.language)
                if !demo { preferences.save(); playback.setVolume(preferences.values.volume); playback.setNormalization(preferences.values.normalization); systemPlayback.setLyricsEnabled(preferences.values.nowPlayingLyrics) }
            }
            .onChange(of: preferences.values.videoQuality) { _, quality in video.setQuality(quality) }
            .onChange(of: preferences.values.quality) { _, quality in
                playback.invalidatePreparedAudio()
                Task { await router.setQuality(quality); playback.invalidatePreparedAudio() }
            }
            .onChange(of: downloads.items) { _, items in
                localLibrary.updateTracks(items)
                for item in items { playback.updateLocalTrack(item.track) }
            }
    }

    private var playbackObservedTabs: some View {
        AnyView(observedTabs)
            .onChange(of: playback.state) { _, state in
                syncVideoClock()
                if state == .playing, let track = playback.queue.current {
                    Task { await localLibrary.recordPlay(track) }
                    if recordedSelection != playback.selectionRevision {
                        recordedSelection = playback.selectionRevision
                        Task { if let source = await router.source(for: track) as? any PlaybackRecorder { await source.played(track) } }
                    }
                }
            }
            .onDisappear { systemPlayback.disconnect() }
            .onChange(of: playback.selectionRevision) { _, _ in
                video.handleSelection(playback.queue.current, intent: playback.selectionIntent,
                                      positionMilliseconds: playback.positionMilliseconds, playing: playback.state == .playing)
                if playback.selectionIntent == .content, playback.queue.current != nil {
                    if video.isVisible { showingPlayer = false; showVideo() }
                    else { showingPlayer = true }
                }
            }
            .onChange(of: video.isVisible) { _, visible in
                syncVideoClock()
                if visible { showingPlayer = false; showVideo() }
                // 视频切听歌时先保留下面的页面，避免导航返回与全屏弹层打开同时改变布局。
                else if !showingPlayer { path.removeAll { $0 == .video }; searchPath.removeAll { $0 == .video } }
            }
            .onChange(of: path) { _, pages in
                if selectedTab == .discover, !pages.contains(.video), video.isVisible { minimizeVideo() }
            }
            .onChange(of: searchPath) { _, pages in
                if selectedTab == .search, !pages.contains(.video), video.isVisible { minimizeVideo() }
            }
    }

    private func syncVideoClock() {
        guard !video.isAudioOnly else { return }
        video.sync(positionMilliseconds: playback.positionMilliseconds, playing: playback.state == .playing && !playback.audioBuffering)
        guard scenePhase == .active else { return }
        if !video.isVisible && !video.isFloating { video.preloadCurrent() }
        let next = playback.queue.nextIndex(automatic: true).map { playback.queue.tracks[$0] }
        let eligible = playback.state == .playing && !playback.audioBuffering && playback.durationMilliseconds > 0 &&
            Double(playback.positionMilliseconds) / Double(playback.durationMilliseconds) >= 0.7
        video.preloadNext(next?.id == playback.queue.current?.id ? nil : next, enabled: eligible)
    }

    private var playbackSurface: some View {
        AnyView(playbackObservedTabs)
            .overlay {
                if video.isFloating && preferences.values.inAppVideoWindow {
                    FloatingVideoWindow(video: video, playback: playback) { video.open(); showVideo() }
                }
            }
            #if os(iOS)
            .environment(\.videoPictureInPicture, pictureInPicture)
            .onChange(of: preferences.values.systemVideoWindow, initial: true) { _, enabled in
                pictureInPicture.configure(enabled: enabled, video: video, playback: playback) { video.open(); showVideo() }
            }
            .onChange(of: scenePhase) { _, phase in
                if phase == .inactive && preferences.values.systemVideoWindow && (video.isVisible || video.isFloating) && playback.state == .playing {
                    pictureInPicture.start()
                }
            }
            #endif
            .onChange(of: preferences.values.inAppVideoWindow) { _, enabled in if !enabled && video.isFloating { video.browse() } }
            .overlay {
                if let modeNotice {
                    Text(LocalizedStringKey(modeNotice)).font(.subheadline.weight(.medium)).padding(.horizontal, 22).padding(.vertical, 14)
                        .foregroundStyle(Color.primary).background(.regularMaterial, in: RoundedRectangle(cornerRadius: 12))
                        .shadow(color: .black.opacity(0.1), radius: 6).allowsHitTesting(false)
                        .accessibilityIdentifier("playback-mode-toast").accessibilityAddTraits(.updatesFrequently)
                }
            }
            .task(id: modeNoticeID) { if modeNotice != nil { try? await Task.sleep(for: .milliseconds(1400)); if !Task.isCancelled { modeNotice = nil } } }
            .task(id: input + ":" + (searchTarget ?? selectedSourceID)) { await updateSuggestions() }
            .task(id: request?.id) { [request] in
                guard let request, !Task.isCancelled else { return }
                if request.more { await request.model.loadMore() }
                else { await request.model.search(request.query) }
            }
    }

    public var body: some View {
        AnyView(playbackSurface)
            .environment(\.cacheDownloads, cacheDownloads)
            .environment(\.cachedAudioIDs, cachedAudioIDs)
            .task {
                do {
                    for await ids in try await cacheLibrary.cacheUpdates() {
                        guard !Task.isCancelled else { break }
                        cachedAudioIDs = ids
                    }
                } catch { cachedAudioIDs = [] }
            }
            .environment(\.sourceNames, sourceDisplayNames)
            .environment(\.resourcePluginSources, plugins.sources)
            .environment(\.resourceSelection, { resourceDetail = $0 })
            .environment(\.pluginUI, plugins.ui)
            .modifier(PluginLinkPresentation(service: plugins.ui))
            .environment(\.offlineLibrary, localLibrary)
            .environment(\.addToFusion, { track in
                if platformData.authorized { fusionTrack = track } else { showingService = true }
            })
            .environment(\.stationPlayback, playback)
            .environment(\.videoQualityPreference, $preferences.values.videoQuality)
            .environment(\.lyricSparks, preferences.values.stageSparks)
            .environment(\.lyricVisualStyle, preferences.values.lyricStyle)
            .environment(\.locale, Locale(identifier: preferences.values.language.languageCode))
            .tint(skinAccent)
            .modifier(SkinCanvas())
            .environment(\.backgroundSkinImage, skin.preview ?? skin.image)
            .environment(\.backgroundSkinOpacity, skin.preview != nil ? skin.previewOpacity : preferences.values.backgroundOpacity)
            .environment(\.backgroundSkinStyle, skin.preview != nil ? skin.previewStyle : preferences.values.backgroundStyle)
            .environment(\.skinAccent, skinAccent)
    }

    private func updateSuggestions() async {
        suggestions = []
        guard inputFocused,
              !input.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              let source = source as? any SuggestionSource else { return }
        do {
            try await Task.sleep(for: .milliseconds(250))
            let result = try await source.suggestions(input)
            guard !Task.isCancelled else { return }
            suggestions = Array(Set(result)).sorted()
        } catch { /* 联想失败保留正常搜索。 */ }
    }

    @ViewBuilder private var adaptiveNavigation: some View {
        if usesSidebar {
            NavigationSplitView(columnVisibility: $columns) {
                DiscoverySidebar(source: source, path: $path, columns: $columns, mode: video.mode, browse: {
                    video.browse(); input = ""
                }, chooseMode: chooseMode, openSettings: { showingSettings = true })
            } detail: { navigation }
        } else { navigation }
    }

    private var usesSidebar: Bool {
        #if os(iOS)
        false
        #else
        sizeClass == .regular
        #endif
    }

    private var navigation: some View {
        NavigationStack(path: $path) {
            VStack(spacing: 0) {
                HStack(spacing: 8) {
                    Text("发现").font(.title.bold()).accessibilityAddTraits(.isHeader)
                    Spacer()
                    Button { selectedTab = .search } label: {
                        Image(systemName: "magnifyingglass").frame(width: 40, height: 40)
                            .background(.primary.opacity(0.075), in: Circle()).frame(width: 44, height: 44)
                    }.buttonStyle(.plain).accessibilityLabel("打开搜索")
                    if !isTablet { modeButton }
                }.padding(.horizontal, 20).padding(.top, 4)
                if !sourceTabs.isEmpty {
                    SourceTabs(sources: sourceTabs, selected: selectedSourceID, select: switchSource)
                }
                DiscoveryPager(sources: sourceTabs, providers: discoveryProviders, selected: selectedSourceID,
                               switchSource: switchSource, videoMode: video.mode == .video, select: select, menu: trackMenu,
                               openPlugins: { showingPlugins = true })
            }
            .modifier(SkinSurface(defaultColor: MBTheme.background))
            #if os(iOS)
            .toolbar(.hidden, for: .navigationBar)
            #endif
            .navigationTitle("")
            .modifier(CompactRootNavigation())
            .navigationDestination(for: MBPage.self) { destination($0) }
        }.modifier(SkinSurface(defaultColor: MBTheme.background))
    }

    private var searchNavigation: some View {
        NavigationStack(path: $searchPath) {
            VStack(spacing: 0) {
                let resource = resourceSearchSource.flatMap { $0.manifest.id == (searchTarget ?? selectedSourceID) ? $0 : nil }
                if resource == nil { searchBar }
                else { HStack { searchPlatformPicker; Spacer() }.padding(.horizontal, 20) }
                ZStack(alignment: .topLeading) {
                    if let resource {
                        ResourceHubView(source: resource, initialQuery: input, select: select).id(resource.manifest.id)
                    } else {
                        VStack(spacing: 0) {
                            if inputFocused && !suggestions.isEmpty {
                                ScrollView(.horizontal, showsIndicators: false) {
                                    HStack { ForEach(suggestions, id: \.self) { text in Button(text) { input = text; submit() }.buttonStyle(.bordered).frame(minHeight: 44) } }.padding(.horizontal, 20)
                                }
                            }
                            Group {
                                if search.query.isEmpty || search.query != input.trimmingCharacters(in: .whitespacesAndNewlines) { searchLanding }
                                else { searchResults }
                            }
                            .frame(maxWidth: .infinity, maxHeight: .infinity)
                            .contentShape(Rectangle())
                            .scrollDismissesKeyboard(.immediately)
                            .simultaneousGesture(TapGesture().onEnded { inputFocused = false })
                            .simultaneousGesture(DragGesture(minimumDistance: 10).onChanged { _ in inputFocused = false })
                        }
                    }
                    if showingSearchPlatforms {
                        Color.clear.contentShape(Rectangle()).onTapGesture { showingSearchPlatforms = false }
                        SearchPlatformOptions(sources: sourceTabs, selected: searchTarget ?? selectedSourceID, choose: chooseSearchTarget)
                            .padding(.leading, 16).padding(.top, 4)
                    }
                }
            }
            .defaultFocus($inputFocused, false)
            .onChange(of: inputFocused) { _, focused in if focused { showingSearchPlatforms = false } }
            .onAppear { inputFocused = false }
            .onDisappear { inputFocused = false; showingSearchPlatforms = false }
            .navigationTitle("")
            .modifier(CompactRootNavigation())
            .navigationDestination(for: MBPage.self) { destination($0) }
            .modifier(SkinSurface(defaultColor: MBTheme.background))
        }
        .modifier(SkinSurface(defaultColor: MBTheme.background))
        .onChange(of: input) { _, value in
            if value.trimmingCharacters(in: .whitespacesAndNewlines) != search.query {
                search.cancel()
                if value.isEmpty { request = SearchRequest(model: search, query: "") }
                else if request?.query != value { request = nil }
            }
        }
    }

    private var searchLanding: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                if !preferences.values.searchHistory.isEmpty {
                    HStack { Text("最近搜索").font(.headline); Spacer(); Button("全部清除") { preferences.values.searchHistory = [] }.font(.subheadline) }
                    LazyVGrid(columns: [GridItem(.adaptive(minimum: 120))], alignment: .leading, spacing: 10) {
                        ForEach(preferences.values.searchHistory, id: \.self) { term in
                            HStack(spacing: 0) {
                                Button { input = term; submit() } label: { Text(term).lineLimit(1).frame(maxWidth: .infinity, alignment: .leading).padding(.leading, 12) }
                                Button { preferences.values.searchHistory.removeAll { $0 == term } } label: { Image(systemName: "xmark").font(.caption).frame(width: 44, height: 44) }.accessibilityLabel("删除搜索记录 \(term)")
                            }.buttonStyle(.plain).modifier(OceanPanel(radius: 24))
                        }
                    }
                }
                if preferences.values.searchHistory.isEmpty && !(source is any DiscoverySource) && !inputFocused && input.isEmpty && !showingSearchPlatforms {
                    OceanOrb().frame(height: 132).frame(maxWidth: .infinity).padding(.top, 48)
                    if sourceTabs.isEmpty {
                        Button("管理插件") { showingPlugins = true }
                            .modifier(AccentButton()).buttonBorderShape(.capsule)
                            .frame(maxWidth: .infinity)
                    }
                }
                if source is any DiscoverySource {
                    MusicSectionHeading(title: "浏览音乐")
                    LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible())], spacing: 14) {
                        ForEach(DiscoveryCategory.allCases) { category in
                            NavigationLink(value: MBPage.discovery(category)) {
                                VStack(alignment: .leading, spacing: 24) {
                                    Image(systemName: category == .chart ? "chart.bar.fill" : category == .fresh ? "sparkles" : category == .trending ? "flame.fill" : "headphones").font(.title2)
                                    Text(LocalizedStringKey(category.title)).font(.headline)
                                }.frame(maxWidth: .infinity, minHeight: 110, alignment: .leading).padding(16)
                                    .modifier(OceanPanel())
                            }.buttonStyle(.plain)
                        }
                    }
                }

            }.padding(20)
        }
            .scrollDismissesKeyboard(.immediately)
            .accessibilityIdentifier("search-landing")
    }

    @ViewBuilder private func destination(_ page: MBPage) -> some View {
        switch page {
        case .video:
            VideoPageView(video: video, playback: playback, interactionSource: interactionTrackID == playback.queue.current?.id ? currentInteractions : nil, accountRevision: account.revision, librarySource: source as? any LibrarySource, openMusic: {
                showingPlayer = true
                Task { await video.choose(.music) }
            }, browse: minimizeVideo, saveResource: { track in Task { await localLibrary.saveResource(track) } }, menu: trackMenu)
            #if os(iOS)
            .toolbar(.hidden, for: .navigationBar, .tabBar)
            .toolbarBackground(.hidden, for: .navigationBar)
            #else
            .navigationTitle("视频播放")
            #endif
        case .discovery(let category):
            if let discovery = source as? any DiscoverySource { DiscoveryPageView(source: discovery, category: category, videoMode: video.mode == .video, select: select, menu: trackMenu).id(category).toolbar { toolbar } }
            else { ContentUnavailableView("暂无内容", systemImage: "music.note") }
        case .pluginPage(let route, _):
            if let plugin = source as? PluginSource {
                PluginCatalogPage(source: plugin, request: .browse(route), select: select, menu: trackMenu).id(page).toolbar { toolbar }
            } else { ContentUnavailableView("暂无内容", systemImage: "music.note") }
        case .pluginCollection(let method, let title):
            if let plugin = source as? PluginSource {
                PluginCatalogPage(source: plugin, request: .collection(method, title), select: select, menu: trackMenu).id(page).toolbar { toolbar }
            } else { ContentUnavailableView("暂无内容", systemImage: "music.note") }
        case .library(let route):
            if let provider = source as? any LibrarySource { LibraryPageView(source: provider, route: route, select: select, menu: trackMenu) }
        }
    }

    private var modeButton: some View {
        Button(action: togglePlaybackMode) {
            Image(systemName: video.mode == .music ? "music.note" : "play.rectangle")
                .frame(width: 40, height: 40).background(.primary.opacity(0.075), in: Circle())
                .frame(width: 44, height: 44)
        }.buttonStyle(.plain).accessibilityLabel("切换播放模式")
            .accessibilityValue(LocalizedStringKey(video.mode == .music ? "听歌模式" : "视频模式"))
    }

    @ToolbarContentBuilder private var toolbar: some ToolbarContent {
        if selectedTab != .search && !isTablet {
            ToolbarItem(placement: .primaryAction) { modeButton }.discoveryBackground
        }
    }

    private func togglePlaybackMode() {
        let next: PlaybackMode = video.mode == .music ? .video : .music
        chooseMode(next)
        modeNotice = next == .music ? "听歌模式" : "视频模式"; modeNoticeID = UUID()
    }

    @ViewBuilder private var searchResults: some View {
        if search.tracks.isEmpty && search.isLoading {
            ProgressView("正在搜索").frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let message = search.errorMessage, search.tracks.isEmpty {
            ContentUnavailableView {
                Label("搜索失败", systemImage: "wifi.exclamationmark")
            } description: { Text(LocalizedStringKey(message)) } actions: { Button("重试") { submit() }.modifier(AccentButton()) }
        } else if search.tracks.isEmpty && !search.hasMore { ContentUnavailableView.search(text: search.query) }
        else {
            List {
                Group {
                    SongListActions(tracks: search.tracks, pages: search.playbackPages(), collectionID: searchResumeKey) { selectSearch(search.tracks, 0, pages: search.playbackPages()) }
                    if let resume = playback.playlistResume(searchResumeKey), search.tracks.contains(where: { $0.resourceURL == nil }) {
                        PlaylistResumeRow(resume: resume, action: resumeSearch).id(searchResumeKey)
                    }
                    ForEach(search.warnings, id: \.self) { Text($0).font(.caption).foregroundStyle(.secondary) }
                    ForEach(Array(search.tracks.enumerated()), id: \.element.id) { index, track in
                        HStack(spacing: 4) {
                            Button { selectSearch(search.tracks, index, pages: search.playbackPages()) } label: {
                                let selected = playback.queue.current?.id == track.id
                                VStack(alignment: .leading, spacing: 4) {
                                    TrackRow(track: track, selected: selected)
                                    Text("\(sourceTabs.first(where: { $0.id == track.sourceID })?.name ?? track.artist) · \(resourceTypeName(track.resourceType))")
                                        .font(.caption).foregroundStyle(.secondary)
                                }
                            }
                                .buttonStyle(.plain).accessibilityLabel("选择 \(track.title)")
                                .modifier(TrackProblemAccessibility(track: track, enabled: video.mode == .music))
                            Menu { Button("保存到资料库", systemImage: "plus") { Task { await localLibrary.saveResource(track) } }; if track.resourceURL == nil { trackMenu(track) } else if let url = track.resourceURL { ShareLink(item: url) } } label: { Image(systemName: "ellipsis").frame(width: 44, height: 44) }.accessibilityLabel("曲目操作 \(track.title)")
                        }.contextMenu {
                            Button("保存到资料库", systemImage: "plus") { Task { await localLibrary.saveResource(track) } }
                            if track.resourceURL == nil { trackMenu(track) }
                            else if let url = track.resourceURL { ShareLink(item: url) }
                        }
                    }
                    if search.hasMore {
                        VStack(spacing: 8) {
                            if let message = search.errorMessage { Text(LocalizedStringKey(message)).font(.caption).foregroundStyle(.secondary) }
                            if search.errorMessage != nil {
                                Button("重试") { request = SearchRequest(model: search, query: search.query, more: true) }
                            }
                            PaginationFooter(page: "\(search.paginationGeneration):\(search.cursor)", loading: search.isLoading, blocked: search.errorMessage != nil) {
                                await search.loadMore()
                            }.id(ObjectIdentifier(search))
                        }.frame(maxWidth: .infinity).listRowSeparator(.hidden)
                    }

                }.modifier(SkinRow())
            }.listStyle(.plain).modifier(PaginationViewport()).modifier(SkinSurface(list: true))
        }
    }

    private var searchPlatformPicker: some View {
        Button { inputFocused = false; showingSearchPlatforms.toggle() } label: {
            HStack(spacing: 3) {
                Text(searchTargetName).lineLimit(1).truncationMode(.tail)
                Image(systemName: showingSearchPlatforms ? "chevron.up" : "chevron.down").font(.caption2)
            }
            .font(.subheadline.weight(.medium)).frame(width: inputFocused ? 68 : 96, height: 44)
            .contentShape(Rectangle())
        }.accessibilityIdentifier("search-platform-picker")
    }

    private var searchBar: some View {
        HStack(spacing: 2) {
            searchPlatformPicker
            Divider().frame(height: 18).padding(.horizontal, 4)
            TextField("搜索视频、音乐、UP 主", text: Binding(get: { input }, set: { input = $0 }))
                .accessibilityLabel("搜索视频、音乐、UP 主")
                .autocorrectionDisabled().focused($inputFocused)
                .submitLabel(.search)
                .onSubmit { submit() }
                .frame(minWidth: 48, minHeight: 44)
            if !input.isEmpty {
                Button { input = ""; inputFocused = true } label: {
                    Image(systemName: "xmark.circle.fill").frame(width: 44, height: 44)
                }.foregroundStyle(.secondary).accessibilityLabel("清空搜索")
            }
            Button(action: submit) {
                Image(systemName: "magnifyingglass").font(.headline).frame(width: 44, height: 44)
            }.accessibilityLabel("搜索")
                .disabled(input.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                .accessibilityIdentifier("submit-search")
            if inputFocused {
                Button { inputFocused = false } label: {
                    Image(systemName: "keyboard.chevron.compact.down").frame(width: 44, height: 44)
                }.accessibilityLabel("完成")
                    .accessibilityIdentifier("dismiss-search-keyboard")
            }
        }
        .padding(.horizontal, 6).padding(.vertical, 2).modifier(OceanPanel(radius: 24))
        .padding(.horizontal, 16).padding(.vertical, 8)
    }

    private func registerPlugins() async {
        if demo { await router.register(initialSource, id: initialSourceID) }
        await router.keep(Set(plugins.sources.keys).union(demo ? [initialSourceID] : []))
        for (id, plugin) in plugins.sources { await router.register(plugin, id: id) }
    }
    private var discoveryProviders: [String: any MusicSource] {
        var result: [String: any MusicSource] = plugins.sources
        if demo, result[initialSourceID] == nil { result[initialSourceID] = initialSource }
        return result
    }
    private var sourceDisplayNames: [String: String] {
        var names = Dictionary(plugins.installed.map { ($0.id, plugins.displayName($0)) }, uniquingKeysWith: { a, _ in a })
        if demo, names[initialSourceID] == nil { names[initialSourceID] = initialSource.displayName }
        return names
    }
    private var sourceTabs: [SourceTab] {
        var tabs = plugins.installed.compactMap { plugin in
            plugins.sources[plugin.id] == nil ? nil : SourceTab(id: plugin.id, name: plugins.displayName(plugin))
        }
        if demo, plugins.sources[initialSourceID] == nil {
            tabs.insert(SourceTab(id: initialSourceID, name: initialSource.displayName), at: 0)
        }
        return tabs
    }
    private func switchSource(_ id: String) {
        guard id != selectedSourceID else { return }
        platformData.cancelProfileSync()
        playback.didSwitchSource(to: id, pauseOtherSources: preferences.values.pauseOtherSourcesOnSwitch)
        showingPlayer = false; showingQueue = false; commentTrack = nil
        inputFocused = false
        search.cancel(); request = nil
        selectedSourceID = id
    }
    private func activateSource() async {
        let id = selectedSourceID
        let chosen: any MusicSource
        if let plugin = plugins.sources[id] { chosen = plugin }
        else if id == initialSourceID, demo { chosen = initialSource }
        else if let fallback = plugins.sources.keys.sorted().first { switchSource(fallback); return }
        else if demo { switchSource(initialSourceID); return }
        else if !id.isEmpty { switchSource(""); return }
        else { chosen = DisabledMusicSource() }
        account.cancelSignIn()
        let accountSource: (any AccountSource)?
        if let plugin = chosen as? PluginSource {
            accountSource = (try? await plugin.supports("signIn")) == true ? plugin : nil
        } else {
            accountSource = chosen as? any AccountSource
        }
        guard id == selectedSourceID, !Task.isCancelled else { return }
        trackSearch.cancel()
        source = chosen; path = []; searchPath = []; request = nil
        await rebuildSearch()
        account = AccountModel(source: accountSource, platformID: id)
        accountPlatformID = id
        await account.restore()
    }

    private var verifiedProfileAccount: SourceAccount? {
        guard selectedSourceID == accountPlatformID, !account.isSigningIn, !account.isSigningOut else { return nil }
        return account.account
    }

    private func chooseMode(_ mode: PlaybackMode) {
        Task { await video.choose(mode) }
    }
    private func minimizeVideo() {
        if preferences.values.inAppVideoWindow { video.minimize() } else { video.browse() }
    }
    private func showVideo() {
        guard video.isVisible else { return }
        if selectedTab == .search { if searchPath.last != .video { searchPath.append(.video) } }
        else { selectedTab = .discover; if path.last != .video { path.append(.video) } }
    }
    private func select(_ tracks: [Track], _ index: Int) { playback.select(tracks, index: index, autoplay: !playbackIsDemo) }
    private func playFromFusion(_ tracks: [Track], _ index: Int) {
        Task {
            await video.choose(tracks[index].resourceType == "video" ? .video : .music)
            select(tracks, index)
        }
    }
    private func trackMenu(_ track: Track) -> AnyView {
        AnyView(TrackContextMenu(track: track, playback: playback, downloads: downloads,
            openCreator: source is any LibrarySource && track.sourceID == selectedSourceID ? { id in
                if selectedTab == .search { searchPath.append(.library(.creator(id))) }
                else { path.append(.library(.creator(id))) }
            } : nil, addToPlatformPlaylist: track.localFileID == nil ? { platformPlaylistTrack = track } : nil,
            platformPlaylistLabel: plugins.sources[track.sourceID]?.manifest.playlistAddTitle ?? AppLocalization.text("添加到平台歌单")))
    }
    private var searchTargetName: String {
        if searchTarget == "all" { return AppLocalization.text("全平台搜索") }
        return sourceTabs.first { $0.id == (searchTarget ?? selectedSourceID) }?.name ?? source.displayName
    }
    private func chooseSearchTarget(_ id: String) {
        showingSearchPlatforms = false
        guard id != (searchTarget ?? selectedSourceID) else { return }
        search.cancel(); request = nil; searchTarget = id
        Task { await rebuildSearch(); if searchTarget == id, resourceSearchSource == nil, !input.isEmpty { submit() } }
    }
    private func rebuildSearch() async {
        let target = searchTarget ?? selectedSourceID
        var resource: PluginSource?
        var providers: [SearchProvider] = []
        for tab in sourceTabs where target == "all" || target == tab.id {
            if let plugin = plugins.sources[tab.id] {
                if target == tab.id, (try? await plugin.supports("resourceLibrary")) == true {
                    resource = plugin
                    break
                }
                if (try? await plugin.supports("search")) == true {
                    providers.append(SearchProvider(id: tab.id, name: tab.name, source: plugin))
                }
                if (try? await plugin.supports("searchVideos")) == true {
                    providers.append(SearchProvider(videoSource: plugin, name: tab.name))
                }
            } else if demo, tab.id == initialSourceID {
                providers.append(SearchProvider(id: tab.id, name: tab.name, source: initialSource))
            }
        }
        guard !Task.isCancelled, target == (searchTarget ?? selectedSourceID) else { return }
        resourceSearchSource = resource
        trackSearch.cancel()
        trackSearch = SearchModel(source: UnifiedSearchSource(providers: providers))
    }
    private var searchResumeKey: String { "//search/" + (searchTarget ?? selectedSourceID) + "/" + search.query }

    private func resumeSearch() async -> Bool {
        let key = searchResumeKey
        guard let saved = playback.playlistResume(key) else { return false }
        while !Task.isCancelled && searchResumeKey == key {
            if let index = search.tracks.firstIndex(where: { $0.id == saved.trackID && $0.resourceURL == nil }) {
                selectSearch(search.tracks, index, pages: search.playbackPages(), from: saved.position)
                return true
            }
            guard search.hasMore, !search.isLoading else { return false }
            let cursor = search.cursor
            await search.loadMore()
            if search.cursor == cursor || search.errorMessage != nil { return false }
        }
        return false
    }

    private func selectSearch(_ tracks: [Track], _ index: Int, pages: PlaybackPageLoader?, from position: Int64 = 0) {
        if tracks[index].resourceURL != nil { resourceDetail = tracks[index]; return }
        let key = searchResumeKey
        Task {
            await video.choose(tracks[index].resourceType == "video" ? .video : .music)
            select(tracks, index)
            playback.rememberPlaylist(key, startingAt: position)
            if let pages { playback.attachPages(pages) }
        }
    }
    private func submit() {
        showingSearchPlatforms = false
        inputFocused = false; video.browse(); searchPath = []
        if demo {
            let term = input.trimmingCharacters(in: .whitespacesAndNewlines)
            if !term.isEmpty { preferences.values.searchHistory = Array(([term] + preferences.values.searchHistory.filter { $0 != term }).prefix(20)) }
        } else { preferences.recordSearch(input) }
        request = SearchRequest(model: search, query: input)
    }
}

private struct PlaybackClockObserver: View {
    @Environment(\.scenePhase) private var scenePhase
    let playback: PlaybackModel
    let sync: () -> Void

    var body: some View {
        if scenePhase == .active {
            Color.clear
                .onChange(of: playback.positionMilliseconds) { _, _ in sync() }
                .onChange(of: playback.audioBuffering) { _, _ in sync() }
                .allowsHitTesting(false)
                .accessibilityHidden(true)
        }
    }
}

private struct SearchRequest {
    let id = UUID()
    let model: SearchModel
    let query: String
    var more = false
}
