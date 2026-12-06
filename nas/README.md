# 山海 NAS 应用

这是可安装的原生后台 + Web UI，不是 NAS 文件源或静态启动链接。后台复用本仓库 `internal/music.Source`、`internal/plugin`、`internal/local`、`internal/fusion` 和 `internal/lyrics`。不嵌入远程信息源，不读取桌面账号或其他设备数据。

## 构建

在 nas 分支的同一仓库运行：

```sh
bash scripts/build-nas.sh darwin arm64
bash scripts/build-nas.sh darwin amd64
CGO_ENABLED=0 go test ./internal/nas ./cmd/shanhai-nas
```

包在 `work/nas-integration/packages/`，根目录 `app.json` 采用与 OpenList-Desktop 宿主共同确认的 v1。`files` 是除清单本身以外每个文件的 SHA-256。只有受信任 NAS 管理员可以安装原生包；这是原生程序，不是操作系统级沙箱。

## 启动与网关

```sh
bin/shanhai-nas --listen 127.0.0.1:18790 --base-path /apps/shanhai/ \
  --data-dir DATA --token-file TOKEN_FILE
```

`DATA` 和 `TOKEN_FILE` 必须由宿主分配，token 至少 32 字节，不进入清单、前端、URL 或日志。健康检查为 `/apps/shanhai/healthz`；后台监听必须是字面回环地址。应用 HTTP 请求只有宿主覆盖注入 `X-NAS-App-Token` 与稳定 `X-NAS-User` 后接受；匿名为 401。JSON/上传写操作要求 `X-Shanhai-Request: 1`。

宿主采用不含 `allow-same-origin` 的 opaque sandbox，将浏览器 `/apps/shanhai/_session/GRANT/` 映射回后台完整 `/apps/shanhai/`。应用全部资源、API 和媒体链接相对当前入口。宿主对每个短时、单应用/用户 grant 验证 OpenList 权限；允许有效 grant 的 Origin:null 预检和响应，不允许应用拿到 OpenList Authorization、Cookie、转发头或管理员 token。网关先校验 Origin，再剔除 Origin/Sec-Fetch-Site，覆盖身份头。Range、HEAD、MIME 与媒体字节必须透传；不缓存 grant，不记录完整入口 URL。

仅本机隔离验收可加 `--dev-login`，通过应用内表单建立单 owner HttpOnly Cookie。共享 NAS 正式启动禁止此开关，不允许把它代替宿主认证。开发令牌不应截图或写进验收报告。

## 持久化和权限

用户数据位于 `DATA/users/SHA256(subject)/`。插件代码、设置、host.storage、上传媒体、本地索引/收藏/歌单/历史以及 Web 设置/队列/融合歌单均隔离。原子写失败会报告错误，不重置损坏状态。卸载插件只删除该用户插件代码，保留私有存储。升级应用包不写 DATA；停用/卸载应用和回退均由宿主保留 DATA，不自动迁移桌面数据。

默认无 NAS 文件权限，只能访问自己的上传。`--media-root` 是管理员显式授予所有应用用户的只读根，不自动等同于 OpenList 用户文件 ACL，因此 v1 插槽不传此选项。浏览器上传单文件最多 128 MiB。媒体不接受任意文件路径；请求获得随机且按用户隔离的短时媒体句柄。插件流与重定向逐跳核对声明网络权限，媒体代理拒绝私网/回环/链路本地地址，DNS 解析后固定目标 IP，浏览器 Cookie 不转发，上游 Cookie 不回传。

插件安装必须先审阅清单、确认完整权限摘要，复用已有 ZIP/GitHub 安装检查。程序执行权限在安装后默认关闭，只有另行审阅精确程序列表并明确授权才能启用；撤销会终止插件启动的程序。升级更改程序列表、移除后重装均不会沿用旧执行授权。原生候选包通过 runtime/RUNTIME.json 校验并携带 BT、libVLC 与隔离浏览器；只有实际运行资源可用才声明对应能力。未带引擎的构建继续拒绝 torrent 插件，不能把安装成功冒充引擎成功。社区插件复用桌面维护目录，支持搜索、分页、失败重试与 GitHub 仓库安装。一般插件网络权限作用在 NAS，不是浏览器沙箱；只安装可信插件，`*` 权限需特别审阅。

## 已实现与限制

Web 层实现：真实来源能力导航、首页/目录/搜索与分页、作者/专辑/歌单详情与编辑、源内喜欢、资料库收藏与历史、融合歌单编辑、本地音频扫描/上传、队列/顺序/循环/随机、音质/音量/播放位置、浏览器音频与可选同步视频、共享歌词解析、评论、播客/电台、插件安装/停用/升级/移除及账号二维码/取消。本地插件名称和顺序复用桌面 pluginprefs 存储，升级、重启、移除后重装保留；内建来源导航自动补标题并去重。关闭安装审阅会丢弃临时包，关闭登录会按具体尝试ID取消，迟到结果不覆盖后续任务。远程播放器按同来源队列映射起播索引，暂停/继续/拖动/音量调用现有 Source 接口；刷新恢复只读取远程状态，不自动下发播放。没有插件时显示通用空状态与插件管理。

浏览器替代：Dock/托盘/刘海 → 页面播放栏与 Media Session；原生视频窗 → 全屏/画中画。浏览器编解码器、HLS/DASH/分离音视频、后台自动播放和授权原生网页登录 Cookie 不与桌面等价；遇错显示真实失败，不静默降级成成功。BT/VLC、隔离网页登录桥、节点绑定/加密同步、设备备份恢复和应用自身显式代理已接入，实际验证范围见 FEATURES.md；合成登录不等于真实平台网页登录，普通完整音频不等于 VIP/DRM 权益已证明。语音模型、桌面 MCP 和四端实际设备全功能验收仍有缺口，不能宣称全部满血。具体实测与缺口以仓库 `work/nas-integration/FEATURES.md` 和 `VERIFICATION.txt` 为准。

## 复验入口

先运行 `python3 scripts/make-nas-fixtures.py`，生成不随 App 分发的外部契约夹具与原创 CC0 音频。宿主就绪后设置 `NAS_HOST` 与 `NAS_FIXTURE_CREDENTIALS`，运行 `python3 scripts/test-nas-host.py`，验证同一个已安装原生包的插件、媒体与真实进程重启。认证夹具测试不等于真实 OpenList 通过。

浏览器回归入口为 `scripts/test-nas-browser.mjs`，通过 `NODE_PATH` 指向已有 Playwright 包、`NAS_CHROMIUM` 指向已经安装的 Chromium（不自动下载另一套），并设置相同的 NAS_HOST/NAS_FIXTURE_CREDENTIALS。真实隔离 OpenList 验收改用 `NAS_AUTH_TOKEN_FILE` 读取私有测试登录令牌；不打印令牌或 launch URL。报告包含音频实际时长/位置/Range，不用静态列表断言代替播放。

`python3 scripts/verify-nas.py --transaction` 将新增源码制成四角色并在小型验证副本上应用补丁、探测基线/修改/回退、核对原始哈希和重新应用修改；不会切换分支、创建 worktree、修改桌面旧文件或碰用户数据。`ROLLBACK.sh` 只接受明确的目标副本，逐文件预检拥有权和哈希；有用户修改则拒绝删除。

### 首页栏目

插件中心和来源首页的“首页栏目”复用桌面 `internal/discoveryprefs` 文档/存储与差异编辑机制。独立栏目只读取清单声明，不先执行来源首页；关闭的独立入口不调用、不向浏览器返回封面地址。栏目顺序、显隐保存在用户独立 discovery-preferences，不属于插件代码，升级/重启/移除重装保留。保存明确配置后，插件新加的栏目默认关闭，用户恢复默认或明确开启后才调用。旧插件未声明独立栏目时，来源首页作为一个整体加载，不能承诺拆开其内部请求。

### 歌曲操作

歌曲更多菜单、右键和 Shift+F10 / ContextMenu 共用入口。复制歌名、歌名和歌手、公开页面链接使用桌面同义操作；opaque sandbox 中 Clipboard API 不可用时，仅在用户点击内回退原生文本复制，不放宽宿主 sandbox 或权限。作者、专辑、播客和评论跳转同时核对曲目元数据与实际来源 Can 能力；不显示必然不可执行的操作。复制失败保留菜单并报告错误，不静默冒充成功。

当前0.1.13源码候选的复制路径已通过单测与真实iframe事件/选择诊断，但Codex剪贴板读回仍保留旧校准值，最终系统剪贴板提交未证明；不得把它写成端到端通过。右键、Shift+F10、作者/专辑/播客路由和未声明能力隐藏已在Codex内实际验证。

### 资源文件（0.1.15 源码候选）

网页用 `POST api/resource-file` 提交 `source`、资源 `id`、必填整数 `index`；不接收路径或 URL。后台重新执行现有 `ResourceAction(id, "inspect")` 和 `ResourcePreviewPath`，仅给当前用户、当前插件独立下载根内的完整普通文件签发相对 `./media/<opaque>` 附件入口。每次读取重查来源启用状态、账号/代码代际、目录能力和文件大小；重启不保留授权。

附件保留 GET、HEAD、Range，不将原始附件整份读入网页内存。文本可预览最多 1 MiB，PNG/JPEG/GIF/WebP 最多 16 MiB；文本只写入文本节点、位图用可撤销 blob。PDF 最多 32 MiB 使用随包 PDF.js 只读分页画布；EPUB 最多 32 MiB，后台按需生成安全章节结构及校验后的位图，不返回可执行文档。macOS HEIC/HEIF 使用系统 ImageIO 转出只读 PNG，原文件下载不替换。HTML、独立 SVG 等仍只提供附件，不作为应用文档执行。关闭/替换预览时取消读取并释放资源，迟到结果不打开旧页面。

文本、位图与安全文档阅读均已验证。附件另用严格 `./media/<opaque>/download` 专用叶子，保持原字节，强制 `application/octet-stream` 与 attachment；普通音视频句柄不接受该后缀。独立运行沿用原生链接；opaque iframe 可与宿主冻结下载模块协商，由父层绑定当前窗口/用户/版本/会话、确认后原生导航。消息只含不透明附件路径、文件名和大小，不含凭据、原路径或字节；不父层 fetch，不放宽 sandbox/CSP。`requested` 只表示请求已派发，绝非已保存。旧宿主没有能力时保留原生链接，不能承诺其 opaque 嵌入可保存。

### 信息源启动恢复（0.1.15 源码候选）

按桌面 `settings.Source` / `app.activate` 的语义，把用户选择保存在现有私有 `state.settings.source`。重新打开进入该可用来源的默认页；不恢复上次详情、不额外启动播放，也不把账号或 grant 存在浏览器存储中。停用/移除来源回退本地。来源偏好请求串行、有界小请求使用 keepalive；失败保留当前界面并提示，旧失败不盖住较新的选择。即时强杀和多窗口最终写入仍不承诺完全无损。

整页重载的导航历史从实际恢复页起算，避免第一次“返回”跳到并未访问过的本地页。实际 Codex opaque iframe、Go/ZIP/JS 测试已验证；015 仍未封包。最初 opaque 直接链接及 blob 保存失败保留为历史；后续同源码 Go/真实 ZIP/JS 加冻结真实父模块，在 Codex IAB 默认父 DOM 确认及原生导航下实际落盘 62 字节，SHA 与原件一致。取消和离开确认按观察窗口未触发下载；顶层独立入口也已实际保存。结果见 `work/nas-integration/private/save015/broker-iab-actual-save.json`，不是 015 冻结包验收，不宣称抹除浏览器内部历史。


### PDF 阅读（0.1.15 源码候选）

复用原文件授权，不新增插件接口。官方 `pdfjs-dist@6.5.438` 的 legacy 核心、受支持 main-thread worker 通道、CMap、字体及许可证逐字随 Web 资源提供（196 文件、4,331,195 字节，官方 npm SHA-512 已核）。opaque iframe 不放宽 CSP，不运行 PDF JavaScript、XFA、注释 HTML 或外链；关闭/替换回收解析任务与画布。密码仅交本页解析器，提交后清空，不发后台、不持久化。

当前提供分页、指定页码、宽度适配/缩放、键盘翻页、可访问文本和错误反馈。上限 32 MiB、2,000 页、单页画布/单图 16M 像素；这是受限浏览器阅读替代，不宣称原生 PDF 工具、注释编辑、全部编码或性能等价。官方主线程回退会产生已记录的 `Setting up fake worker` 警告；没有为消掉它降低隔离。

自有双页、AES-256 密码、脚本/URI 和坏文件已通过实际 Codex opaque iframe；正常与完整 `_session/…/` 子路径均渲染成功。窄屏纸张单独滚动、关闭按钮常驻，修前的双重滚动证据保留。31 组回归、196 资产逐 SHA/MIME/auth 检查和原四角色回退通过。015 仍未封包；附件保存的独立源码/IAB验收见上节，不等于冻结包交付。

### EPUB 阅读（0.1.15 源码候选）

沿用 `resource-file` 的同用户、同来源、同文件能力，不新增插件接口。支持 EPUB 2 NCX / EPUB 3 nav 目录、OPF spine 阅读顺序、非线性章节选择、书内跳转、PNG/JPEG/GIF/WebP、UTF-8/UTF-16 正文、14–32px 字号及按文件 SHA-256 保存最近 16 本书的章节/比例位置。阅读偏好存入既有私有设置；不把书文、原路径、Cookie 或 grant 保存到偏好。

ZIP 最多 4,096 项、128 MiB 声明展开总量、16 MiB 单项，章节/XML 最多 2 MiB，节点/深度另有上限；逐成员校验大小和 CRC，不解压落盘、不读取远程资源、不执行书内 JavaScript/CSS/表单/嵌入文档。图片只返回已验证格式、最多 16M 像素的位图。已知字体混淆仅忽略未使用字体；不解密 DRM。固定版式、SVG 矢量、MathML、多媒体叠加、自定义字体与完整出版物 CSS 暂不等同原生阅读器，不把文字可读冒充版式满血。

### HEIC / HEIF（0.1.15 源码候选）

macOS 使用现有系统 ImageIO，经锁定的 purego 调用公开 C ABI，不下载解码库、不打开其他桌面应用。仅当前授权文件的 `/image` 子资源可触发转换；原路径、URL、账号和请求头不进入 worker，标准输入只收图片字节，标准输出只收渲染后的 PNG。独立子进程仍是当前应用用户权限，不是 OS 沙箱。

输入最多 32 MiB、原图最长边 16,384 / 总计 64M 像素；主图应用方向变换并缩至最长边 2,560，PNG 最多 32 MiB。每个服务仅一项转换、10 秒上限，关闭预览或服务时取消子进程，原图与转换结果均不另存 DATA。原件 GET/HEAD/Range 与文件名不变，转换不替换“保存文件”的附件。

这是主图浏览替代，不宣称 Live Photo、序列、深度图、HDR 编辑或原尺寸无损编辑等价；Linux 构建没有系统 HEIF 解码器时只保留原件附件。arm64 实际 ImageIO 解码、方向/色块/缩放、取消与 HTTP 权限由自有夹具验证；Intel 编译不等于 Intel 真机执行完成。通用附件保存已有独立源码/IAB落盘证据，HEIF本身的Intel真实解码与015冻结包验收仍待完成。
