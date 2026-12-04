#if os(iOS)
@preconcurrency import BackgroundTasks
import UIKit

/// 向系统登记用户启动的 BT 传输。续传进度仍由原生引擎持久化。
@MainActor public final class TorrentBackground: NSObject {
    public static let shared = TorrentBackground()

    private final class Activity {
        weak var engine: TorrentEngine?
        var request: String?
        var task: BGTask?
        var legacy: UIBackgroundTaskIdentifier = .invalid
        var userInitiated = false
        var attempted = false
        init(engine: TorrentEngine) { self.engine = engine }
    }

    private var activities: [UUID: Activity] = [:]
    private var prefix: String?

    public func register() {
        NotificationCenter.default.addObserver(self, selector: #selector(enteredBackground), name: UIApplication.didEnterBackgroundNotification, object: nil)
        NotificationCenter.default.addObserver(self, selector: #selector(becameActive), name: UIApplication.didBecomeActiveNotification, object: nil)
        guard #available(iOS 26.0, *), let bundle = Bundle.main.bundleIdentifier else { return }
        prefix = bundle + ".torrent."
    }

    func update(_ id: UUID, engine: TorrentEngine, tasks: [PluginJSON], userInitiated: Bool = false) {
        for stale in activities.keys.filter({ activities[$0]?.engine == nil }) { finish(stale, success: false) }
        let activity = activities[id] ?? Activity(engine: engine)
        activities[id] = activity
        activity.userInitiated = activity.userInitiated || userInitiated
        if userInitiated, activity.request == nil { activity.attempted = false }
        if #available(iOS 26.0, *), let task = activity.task as? BGContinuedProcessingTask {
            let total = tasks.reduce(Int64(0)) { $0 + Int64($1["size"].integer ?? 0) }
            let done = tasks.reduce(Int64(0)) { $0 + Int64($1["downloaded"].integer ?? 0) }
            task.progress.totalUnitCount = max(1, total)
            task.progress.completedUnitCount = min(done, max(0, total - 1))
            let waiting = tasks.allSatisfy { $0["state"].string == "waitingForWiFi" }
            task.updateTitle("磁力下载", subtitle: waiting ? "等待 Wi-Fi" : "\(tasks.count) 个下载任务")
        } else if UIApplication.shared.applicationState == .active { submit(id, activity) }
    }

    private func submit(_ id: UUID, _ activity: Activity) {
        guard #available(iOS 26.0, *), let prefix, activity.userInitiated, !activity.attempted else { return }
        activity.attempted = true
        let identifier = prefix + UUID().uuidString
        guard BGTaskScheduler.shared.register(forTaskWithIdentifier: identifier, using: .main, launchHandler: { task in
            MainActor.assumeIsolated { self.accept(task) }
        }) else { return }
        let request = BGContinuedProcessingTaskRequest(identifier: identifier, title: "磁力下载", subtitle: "正在处理下载任务")
        activity.request = identifier
        do { try BGTaskScheduler.shared.submit(request) }
        catch { if activities[id]?.request == identifier { activity.request = nil } }
    }

    private func accept(_ task: BGTask) {
        guard let (id, activity) = activities.first(where: { $0.value.request == task.identifier }) else {
            task.setTaskCompleted(success: false); return
        }
        activity.task = task
        task.expirationHandler = { Task { @MainActor in await self.expire(id, request: task.identifier) } }
        endLegacy(activity)
        if let engine = activity.engine { Task { await engine.setBackgroundSuspended(false) } }
    }

    private func expire(_ id: UUID, request: String?) async {
        guard let activity = activities[id], request == nil || activity.request == request else { return }
        if UIApplication.shared.applicationState != .active { await activity.engine?.setBackgroundSuspended(true) }
        guard activities[id] === activity else { return }
        if request != nil {
            activity.task?.setTaskCompleted(success: false)
            activity.task = nil; activity.request = nil
        }
        endLegacy(activity)
        if UIApplication.shared.applicationState == .active || request == nil && activity.task != nil {
            await activity.engine?.setBackgroundSuspended(false)
        }
    }

    func finish(_ id: UUID, success: Bool) {
        guard let activity = activities.removeValue(forKey: id) else { return }
        if let request = activity.request, activity.task == nil { BGTaskScheduler.shared.cancel(taskRequestWithIdentifier: request) }
        if #available(iOS 26.0, *), success, let task = activity.task as? BGContinuedProcessingTask {
            task.progress.completedUnitCount = task.progress.totalUnitCount
        }
        activity.task?.setTaskCompleted(success: success)
        endLegacy(activity)
    }

    @objc private func enteredBackground() {
        for (id, activity) in activities where activity.task == nil && activity.legacy == .invalid {
            activity.legacy = UIApplication.shared.beginBackgroundTask(withName: "磁力下载") {
                Task { @MainActor in
                    if self.activities[id]?.task == nil { await self.expire(id, request: nil) }
                }
            }
            if activity.legacy == .invalid { Task { await self.expire(id, request: nil) } }
        }
    }

    @objc private func becameActive() {
        for (id, activity) in activities {
            endLegacy(activity)
            if activity.request == nil { activity.attempted = false; submit(id, activity) }
            if let engine = activity.engine { Task { await engine.setBackgroundSuspended(false) } }
        }
    }

    private func endLegacy(_ activity: Activity) {
        guard activity.legacy != .invalid else { return }
        UIApplication.shared.endBackgroundTask(activity.legacy)
        activity.legacy = .invalid
    }
}
#endif
