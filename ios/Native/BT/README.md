# 通用 BitTorrent 引擎

`engine.cpp` 是山海的薄封装，不包含资源网站、搜索或收藏业务。底层复用 arvidn/libtorrent 2.1.3（BSD-3-Clause），JSON 使用 nlohmann/json 3.12.0（MIT）。保留依赖许可证。桌面用标准输入输出调用，iOS 通过同一 C 接口调用。

请求的 `action` 为 `inspect`、`start`、`pause`、`resume`、`status`、`list` 或 `remove`。`inspect` 只获取元数据；`start` 明确开始下载。`remove` 等待底层删除原文件，再清理本任务目录和续传元数据；失败保留暂停任务供重试。宿主同时清理带有本任务所有权标记的标题导出目录，不删除用户选择的父目录。宿主专用 `recover` 只校验本地缓存种子对应的文件，完成后自动暂停，不启动网络下载。状态与内容存放在调用者提供的独立数据目录，API 不接受插件提供的任意保存路径。真实搜索网站只在外部插件实现。
