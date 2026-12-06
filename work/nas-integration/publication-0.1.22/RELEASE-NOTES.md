## 山海 NAS 0.1.22

NAS 独立应用安装包，不是四端合集，不替换现有四端 Latest。仅支持 macOS NAS：Intel 选 darwin-amd64，Apple Silicon 选 darwin-arm64；不是桌面 App 或通用 Linux NAS 安装包。

- 完成专辑/歌单详情信息头与统一操作区，以及插件、首页栏目、侧栏歌单三处持久化拖拽排序。
- Intel 使用正式 NAS 已部署的同一冻结包；保留原账号、插件数据与旧版本回退。235 个静态资源 SHA/MIME/CORS 已通过。
- 信息源仍为独立外部插件，不随应用内置；7 个四合一插件已单独发布，链接见清单。
- 包内含原生运行时及其来源/许可证，SOURCE.json 与 runtime/RUNTIME.json 记录对应源码和载荷。安装需要既有 NAS 应用宿主，不要当桌面安装包直接替换。

### 已接受的限制
- 真实网页登录自动获取 Cookie 及门户完整登录流程仍缺本人认证验收，扫码/复制 Cookie 不算完成。
- YouTube 本仓库与上游许可证未确认，本次不发布该插件。
- arm64 包已完成构建、载荷 SHA 与来源核验，不将 Intel 新界面/正式部署证据冒充 arm64 同包完整运行验收；不宣称所有平台、会员媒体或历史视频失败均已通过。

源码：`a7978758514c54513dfd36fbe6050e5de62569b1`。各包 SHA-256、架构及准确验收边界见 `nas-release-manifest.json` 与 `SHA256SUMS`。
