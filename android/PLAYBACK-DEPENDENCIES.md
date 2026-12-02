# 原生播放依赖

资源文件通过 libVLC 3.6.5 解码，以 Media3 SimpleBasePlayer 接入山海已有队列、媒体会话和通知控制。音源、资源搜索、收藏和目录业务继续由独立插件提供。资源音频与视频依据每个文件的类型进入对应界面。

官方构件：`org.videolan.android:libvlc-all:3.6.5`。`fetch-vlc.py` 从 Maven Central 获取并核对 SHA-256，Gradle 复用本分支 `.build/` 内的构件。上游源代码和许可证见 <https://code.videolan.org/videolan/libvlcjni>；AAR 中保留 VideoLAN 自带许可证与构建内容。

已接入速度、内嵌音轨、内嵌/导入字幕、画面比例、硬件/软件解码切换与全屏横竖屏。BT 任务必须先完成目标文件，才能交给播放器。投屏和 BT 边下边播未实现。

GitHub CI 运行单元回归与 Debug 打包。本轮按用户要求不在其电脑上运行测试或模拟器；编译通过不等于实体设备播放验收。
