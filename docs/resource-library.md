# 通用资源库与播放

声明 `resourceLibrary` 能力的外部插件在原生首页获得发现、目录、收藏、下载和观看历史界面。宿主不保存搜索站点或目录业务；插件负责搜索、整理和持久化，宿主负责下载权限、原生 UI 和解码。

资源包含名称、媒体类型、大小、做种数、来源与传输方式；文件包含稳定的父资源 ID、文件索引和实际媒体类型。只有已完成的音视频文件能加入正常播放队列。混合磁力按每个文件分别进入音乐或视频播放器。

`resourceLibrary` 接收 `{action, ...parameters}`，返回资源库快照。操作包括 snapshot/search/downloads、目录 createFolder/renameFolder/removeFolder/addToFolder/removeFromFolder、搜索历史 removeSearchHistory/clearSearchHistory、观看历史 recordPlayback/removePlaybackHistory/clearPlaybackHistory、undo、playFile。搜索参数为 query/offset/mediaType/sort/source/hideNoSeeders，播放参数为 resourceId/fileIndex。位置、时长和时间戳统一使用毫秒。

资源库快照包含 searchHistory/folders/favorites/playbackHistory/undoAvailable；搜索返回 searchResult；播放返回 playable/queue；下载返回 downloads。收藏沿用标准 like/isLiked。普通媒体文件轨目不设置 resourceUrl，使用 resourceParentId 和 resourceFileIndex 连接回父资源。

macOS 使用 libVLC 3.0.24，iOS 使用 MobileVLCKit 3.7.5，Android 使用 libVLC 3.6.5 与 Media3 会话。它们保留山海自己的界面、队列和控制入口，支持 HLS 与本地媒体、倍速、音轨、字幕、比例和硬解控制。资源插件的 stream/video 返回 `decoder: "universal"`；file URL 仅能指向声明 torrent 权限的插件自己的下载目录，符号链接越界会被拒绝。

本轮未实现 BT 边下边播或投屏。iOS 后台任务仍受系统限制。编译/打包与静态检查可以在本机执行，按用户要求测试只在 GitHub CI 执行，实体设备验收另行进行。
