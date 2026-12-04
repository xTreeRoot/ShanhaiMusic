#if os(iOS)
@preconcurrency import BackgroundTasks
import OSLog
import UIKit

public enum ResourceBackgroundDownloadStatus: Equatable, Sendable {
    case available, waitingForSystem, running, systemUnavailable
}

/// 向系统登记用户启动的 BT 传输。续传进度仍由原生引擎持久化。
@MainActor public final class TorrentBackground: NSObject {
    public static let shared = TorrentBackground()
    private let log = Logger(subsystem: "com.xtreeroot.mb.ios", category: "torrent-background")

    private final class Activity {
        weak var engine: TorrentEngine?
        var request: String?
        var task: BGTask?
        var legacy: UIBackgroundTaskIdentifier = .invalid
        var legacyToken: UUID?
        var status = ResourceBackgroundDownloadStatus.available
        var taskCount = 0
        var totalBytes: Int64 = 0
        var downloadedBytes: Int64 = 0
        var waitingForWiFi = false
        var batch = TorrentBackgroundBatch()
        init(engine: TorrentEngine) { self.engine = engine }
    }

    private var activities: [UUID: Activity] = [:]
    private var prefix: String?
    private var executionRevision: UInt64 = 0
    private var registered = false

    public func register() {
        guard !registered else { return }
        registered = true
        NotificationCenter.default.addObserver(self, selector: #selector(enteredBackground), name: UIApplication.didEnterBackgroundNotification, object: nil)
        NotificationCenter.default.addObserver(self, selector: #selector(becameActive), name: UIApplication.didBecomeActiveNotification, object: nil)
        guard #available(iOS 26.0, *), let bundle = Bundle.main.bundleIdentifier else { return }
        prefix = bundle + ".torrent."
    }

    func status(_ id: UUID) -> ResourceBackgroundDownloadStatus? {
        guard #available(iOS 26.0, *) else { return nil }
        return activities[id]?.status
    }

    func update(_ id: UUID, engine: TorrentEngine, tasks: [PluginJSON], snapshots: [PluginJSON]? = nil, userInitiated: Bool = false) {
        for stale in activities.keys.filter({ activities[$0]?.engine == nil }) { finish(stale, success: false) }
        guard !tasks.isEmpty || activities[id] != nil else { return }
        let activity = activities[id] ?? Activity(engine: engine)
        let isNew = activities[id] == nil
        activity.batch.update(active: tasks, snapshots: snapshots)
        if tasks.isEmpty {
            finish(id, success: activity.batch.succeeded, completedAll: activity.batch.completedAll)
            return
        }
        activities[id] = activity
        activity.taskCount = tasks.count
        activity.totalBytes = tasks.reduce(0) { $0 + Int64($1["size"].integer ?? 0) }
        activity.downloadedBytes = tasks.reduce(0) { $0 + Int64($1["downloaded"].integer ?? 0) }
        activity.waitingForWiFi = tasks.allSatisfy { $0["state"].string == "waitingForWiFi" }
        // 先取得短时执行窗口，用户点完下载立即锁屏时也能等系统接手。
        if isNew { beginLegacy(id, activity) }
        if userInitiated, activity.request == nil { submit(activity) }
        reportProgress(activity)
    }

    private func submit(_ activity: Activity) {
        guard #available(iOS 26.0, *), let prefix else { return }
        guard UIApplication.shared.applicationState != .background else {
            activity.status = .systemUnavailable
            return
        }
        let identifier = prefix + UUID().uuidString
        guard BGTaskScheduler.shared.register(forTaskWithIdentifier: identifier, using: .main, launchHandler: { task in
            MainActor.assumeIsolated { self.accept(task) }
        }) else {
            activity.status = .systemUnavailable
            log.error("iOS refused to register the continued download")
            return
        }
        let request = BGContinuedProcessingTaskRequest(identifier: identifier, title: "磁力下载", subtitle: "正在处理下载任务")
        request.strategy = .queue
        activity.request = identifier
        activity.status = .waitingForSystem
        do { try BGTaskScheduler.shared.submit(request) }
        catch {
            activity.request = nil
            activity.status = .systemUnavailable
            let issue = error as NSError
            log.error("iOS refused the continued download request: \(issue.domain, privacy: .public) \(issue.code)")
        }
    }

    private func accept(_ task: BGTask) {
        guard let (id, activity) = activities.first(where: { $0.value.request == task.identifier }) else {
            task.setTaskCompleted(success: false); return
        }
        activity.task = task
        activity.status = .running
        log.info("iOS started the continued download")
        let request = task.identifier
        task.expirationHandler = { Task { @MainActor in await self.expireContinued(id, request: request) } }
        endLegacy(activity)
        reportProgress(activity)
        updateExecution(activity, suspended: false)
    }

    private func reportProgress(_ activity: Activity) {
        if #available(iOS 26.0, *), let task = activity.task as? BGContinuedProcessingTask {
            task.progress.totalUnitCount = max(1, activity.totalBytes)
            task.progress.completedUnitCount = min(activity.downloadedBytes, task.progress.totalUnitCount - 1)
            task.updateTitle("磁力下载", subtitle: activity.waitingForWiFi ? "等待 Wi-Fi" : "\(activity.taskCount) 个下载任务")
        }
    }

    private func expireContinued(_ id: UUID, request: String) async {
        guard let activity = activities[id], activity.request == request, let task = activity.task else { return }
        activity.task = nil
        activity.request = nil
        activity.status = .systemUnavailable
        log.info("iOS ended the continued download")
        var checkpointSucceeded = true
        if UIApplication.shared.applicationState == .background {
            checkpointSucceeded = await updateExecution(activity, suspended: true).value
        }
        let success = checkpointSucceeded && activity.batch.succeeded
        if #available(iOS 26.0, *), success, let continued = task as? BGContinuedProcessingTask {
            continued.updateTitle("后台下载已暂停", subtitle: "回到山海继续下载")
        }
        task.setTaskCompleted(success: success)
    }

    func finish(_ id: UUID, success: Bool, completedAll: Bool = false) {
        guard let activity = activities.removeValue(forKey: id) else { return }
        if let request = activity.request, activity.task == nil { BGTaskScheduler.shared.cancel(taskRequestWithIdentifier: request) }
        if #available(iOS 26.0, *), let task = activity.task as? BGContinuedProcessingTask {
            if completedAll { task.progress.completedUnitCount = task.progress.totalUnitCount }
            else if success { task.updateTitle("后台下载已结束", subtitle: "可在山海查看下载任务") }
        }
        activity.task?.setTaskCompleted(success: success)
        endLegacy(activity)
        updateExecution(activity, suspended: false)
    }

    @objc private func enteredBackground() {
        for (id, activity) in activities where activity.task == nil && activity.legacyToken == nil {
            beginLegacy(id, activity)
        }
    }

    @objc private func becameActive() {
        for (id, activity) in activities {
            updateExecution(activity, suspended: false)
            if activity.task == nil, activity.legacyToken == nil { beginLegacy(id, activity) }
        }
    }

    private func beginLegacy(_ id: UUID, _ activity: Activity) {
        let token = UUID()
        activity.legacyToken = token
        activity.legacy = UIApplication.shared.beginBackgroundTask(withName: "磁力下载") {
            Task { @MainActor in await self.expireLegacy(id, token: token) }
        }
        if activity.legacy == .invalid { Task { await expireLegacy(id, token: token) } }
    }

    private func expireLegacy(_ id: UUID, token: UUID) async {
        guard let activity = activities[id], activity.legacyToken == token else { return }
        if activity.task == nil, UIApplication.shared.applicationState == .background {
            _ = await updateExecution(activity, suspended: true).value
        }
        if activity.legacyToken == token { endLegacy(activity) }
    }

    @discardableResult private func updateExecution(_ activity: Activity, suspended: Bool) -> Task<Bool, Never> {
        executionRevision += 1
        let revision = executionRevision
        let engine = activity.engine
        return Task {
            guard let engine else { return true }
            let saved = await engine.setBackgroundSuspended(suspended, revision: revision)
            if !saved { log.error("Could not update the torrent background execution gate") }
            return saved
        }
    }

    private func endLegacy(_ activity: Activity) {
        activity.legacyToken = nil
        guard activity.legacy != .invalid else { return }
        UIApplication.shared.endBackgroundTask(activity.legacy)
        activity.legacy = .invalid
    }
}
#endif
