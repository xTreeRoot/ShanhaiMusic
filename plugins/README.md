# 山海插件宿主

桌面、iOS 和 Android 仅保留通用插件宿主，不编译、嵌入或自动注册任何远程信息源。信息源必须在独立仓库维护，以标准 `plugin.json` 和 JavaScript 入口发布，通过设置中的插件管理安装、更新、停用和移除。没有插件时保留本地资料库和插件管理入口。

[哔哩哔哩插件](https://github.com/xTreeRoot/mygo-music-bilibili) 与社区插件使用同一套安装、能力发现、权限和隔离存储机制。其平台 ID 保持 `bilibili`，已有队列、下载、收藏和插件数据不改名、不清除；源码不再随 App 分发。平台请求与行为测试在独立插件仓库运行。

## 职责边界

- 插件负责平台 API、域名、签名、登录会话、分页、字段解析、媒体地址和字幕转换。不得把这些实现复制到 Go、Swift、Kotlin 或 App 资源中。
- App 负责窗口、队列、解码、播放时间轴、音视频同步、字幕展示、本地文件、资料库、网络权限、插件安装更新和通用错误反馈。
- 平台需要新增交互时，先扩展 `internal/music` 和 `internal/plugin` 及移动端对应协议，再让所有插件按能力使用；不能按平台 ID、类名或域名分支。
- App 数据迁移只处理当前用户的本地旧数据，保留原文件，不覆盖目标已有键，不复制其他程序或设备的账号。平台字段格式由插件转换。
- 插件数据与代码独立保存。更新和移除代码不得删除账号、资料库、下载或设置；已有同 ID 数据在安装外部插件后继续使用。

## 通用扩展

基础宿主兼容版本与山海产品版本独立维护。山海扩展不代表所有上游 MyGo 宿主都已实现。

跨端插件使用一个 `id`、一个清单 `version`、一个 GitHub 发行版本和一份 `plugin-universal.zip`。在该发行版本上传这份同名附件，三端安装和更新优先下载它，不再生成平台专包；没有该附件的旧仓库沿用原安装流程。发行标签与清单版本对应，例如 `v1.2.3` 和 `1.2.3`；已发布的附件不覆盖，修订时发布新版本。

`minAppVersion` 仍是字符串，作为默认宿主门槛。可选 `minAppVersionByPlatform` 可为 `desktop`、`ios`、`android` 分别覆盖门槛；省略的端使用默认值。覆盖值是三段以点分隔的非负十进制整数，每段不超过 `2147483647`。旧宿主忽略覆盖字段，仍按默认门槛检查；新增覆盖不会提高宿主自己的兼容版本，也不会跳过权限检查。

桌面插件入口可以通过相对路径静态导入包内的 `.js`、`.mjs` 和 `.ts` 文件，也可以重新导出包内模块的能力。只解析插件包内的文件，不解析远程地址、裸包名或动态导入。模块与入口共享同一套权限；安装检查会链接模块，但不执行插件代码。模块图最多 256 个源文件、合计 16 MiB。

| 插件导出 / 宿主接口 | 契约 | 宿主行为 |
| --- | --- | --- |
| `video({id, quality, network?})` / `music.VideoSource` | 返回 `{url, headers?, type?, videoQuality?, videoQualities?:[{id,label}]}`，`id` 与音频一致；移动端 `quality` 为 `auto` 或插件返回的画质标识 | 只有支持视频的插件才显示播放入口，音频和视频共用时间轴；画质偏好独立于音乐音质并持久保存，后续视频沿用；资源回退须报告实际画质，不覆盖用户偏好。旧宿主可忽略新增字段；`network` 可提供 `bandwidthBps`（近期有效吞吐）、`constrained`（流量受限）和 `recentStall`（近期缓冲），仅供自动画质选择使用，不得覆盖手动画质 |
| `cancelSignIn()` / `music.SignInCanceler` | 停止当前登录请求、轮询、计时器，挂起调用须结束 | 关闭登录弹窗后取消，忽略迟到响应 |
| `lyrics({id})` | `{lrc, translation}` 或 `{lines:[{start,end,text,words?}]}`，时间为毫秒 | 字幕和歌词按共用播放时间轴显示 |
| `Section.trackLayout: "videos"` | 可选视频卡片网格，保留标准 `tracks` | 统一卡片、封面、时长、作者和队列行为 |
| `host.signInPrompt({qr,text})` | `qr` 可省略，仅更新文字状态 | 共用登录弹窗、二维码与取消操作 |
| `requestHeaders`、媒体 `headers`、`host.storage` | 清单声明域名和请求头，隔离持久化 | 页面不接触平台凭据；媒体按实际响应处理 |

新增能力需有不依赖具体平台的宿主回归。平台真实接口、扫码和权益测试归独立插件仓库，播放器通用行为测试留在 App。

### 授权 CENC 音频（可选）

`host.capabilities.cencAudio === true` 时，`stream()` 可在标准资源上附加 `encryption: { scheme: "cenc", key: "32位十六进制内容密钥" }`，`type` 必须为 `m4a`。密钥必须来自当前账号对该资源的合法授权；平台私有密钥封装、权益校验与取流请求留在插件。旧宿主不得接收需要此能力的资源，插件需保留公开资源兼容路径或明确报告不支持。

NAS 0.1.12 起提供上述通用能力：仅接收插件现有 `network` 权限内的 HTTPS 非分片 AAC CENC，完整响应最大 16 MiB，AES-128 CTR 的 8/16 字节 IV，可带 clear subsample。逐跳仍执行媒体权限/DNS/跨域头规则；缺省桌面宿主没有实际处理器时继续返回 `false`，不得只改标志位。内容密钥和原始授权头只在后台请求中使用，不回传 UI、不写日志/DATA/备份；浏览器收到的是用户/来源/插件实例绑定的普通媒体句柄，支持 GET/HEAD/Range。最多 2 个并行准备、8 份进程内结果（6 小时或 LRU 淘汰，旧句柄失效后须重新解析）；退出/重新登录、停用、移除、升级和恢复备份会撤销相关结果，旧请求不能在撤销后重新入缓存。此能力不获取或推导密钥，也不代表 EME、Widevine、分片 CENC、任意 DRM 或会员权益已验证。


`host.capabilities.webSignInHTML === true` 才允许 `host.webSignIn()` 附加 `html`：有效 UTF-8、最大 256 KiB，`url` 与 `cookiesOf` 必须同 HTTPS origin（含端口），且属于插件现有网络权限，URL 不得包含账号密码。NAS 的隔离浏览器只对首次精确文档 GET 注入该 HTML，其他资源与导航继续走公网地址过滤；不在 Web UI iframe 中执行，不复用个人浏览器。无已配置浏览器时不声明此能力，普通桌面窗口也不静默忽略 HTML。此通用能力不代表具体平台登录已通过。

首个实现为 iOS Build 47，Android 自 0.1.44 支持：宿主检查插件网络权限与每次重定向，读取最多 16 MiB 的非分片 AAC MP4，在后台处理标准 CENC AES-CTR；支持 8/16 字节 IV、清晰子样本及交错文本轨。未知加密方案、分片容器、错误表格均拒绝。结果保存到独立可回收的播放缓存，播放器及下载使用本地资源；不记录内容密钥，不变更账号、原始下载、时间轴或授权时长。其他宿主未声明此能力时继续旧协议。

## 验证

```sh
npm run test:plugins
CGO_ENABLED=0 go test ./...
go tool mygo vet .
```

发布前核对应用包中没有平台原生适配器或嵌入的信息源脚本。独立插件的发行包必须只包含公开运行文件和许可证，不包含任何账号和本地数据。

### 登录方式选择

可选清单字段 `signInMethods` 为 `{ "id": "方式标识", "label": "按钮名称" }` 数组，最多 16 项，标识唯一。移动宿主在点击登录后展示原生选择界面，选中后调用 `signIn({method: id})`；取消选择不启动插件登录。无此字段继续使用既有 `signIn()` 流程。插件应在新账号完成验证后才替换旧会话，并保留 `cancelSignIn()` 行为。旧宿主可以继续通过既有设置提供兼容入口，忽略此可选字段。

### 退出并清理登录缓存（移动宿主）

“退出并清理缓存”是移动宿主能力，不依赖插件导出。iOS 与 Android 对所有外部插件提供该入口，放在普通退出按钮右侧；用户明确点击后，宿主终止该插件两条执行通道和待完成任务，原子重置本插件 `host.storage`，清理目录响应缓存并使旧账号响应失效。下一次登录重新授权。普通 `signOut()` 仍保留插件现有的退出行为。

清理仅涉及当前插件的宿主存储、执行状态和响应缓存，不删除插件设置、名称、排序、资料库、下载、公开代码或其他插件数据，也不会自动触发。iOS 登录网页继续使用临时网站数据存储。旧宿主使用的可选 `signOutAndClearCache()` 插件导出可继续保留用于兼容；新版移动宿主不调用或依赖它。

### 播放器互动总数（可选）

插件可导出 `interactionSummary({ trackId }) -> { likes?: number, comments?: number }`，返回平台公开的总点赞数、总评论数。计数为非负安全整数，字段缺失或 `null` 表示未知；不能把收藏人数、评论赞数或当前页条数当成总点赞数。移动端播放器独立加载这些计数，失败不阻塞播放；未导出时兼容读取 `comments({trackId, offset:0}).total`，不伪造未知数量。`like({id,on})` 成功后只更新已知点赞数，切歌会取消旧曲目请求。作者入口继续使用曲目 `artists[].id` 和 `artist({id})` 的现有契约。

桌面视频简介使用 `artist({id, offset})` 分页展示作者作品，`offset` 从 `0` 开始。返回 `tracks` 和 `more`，可选 `nextOffset`；未返回 `more` 的插件按单页处理。分页包含过滤项时应明确返回严格递增的 `nextOffset`；请求失败应抛出错误，不应误报为没有作品。

### 目录内分类 Tab（移动端可选）

`home()` / `browse({page, offset})` 可返回顶层 `tabs: [{title, page}]` 与 `selectedTab`。宿主沿用平台 Tab 的单行横滚样式，点击分类在当前目录调用 `browse` 替换内容；点击首页 `selectedTab` 对应的分类则重新调用 `home`，恢复完整首页而不降级为普通目录。切换时保留分类栏，不压入新的导航页面。`page` 是插件自己的不透明路由，宿主不解释平台参数。刷新当前分类先失效目录缓存，再请求该分类；切换期间丢弃旧请求的迟到响应。未返回该字段的旧插件行为保持兼容，桌面宿主目前忽略这个可选展示字段。

`playlist({id, offset})` 和 `search({query, kind, offset})` 从 `offset: 0` 开始，返回当前页以及 `more`；旧插件不返回 `more` 时按单页处理。`more: true` 时可返回严格递增的 `nextOffset`，省略时宿主按响应条目数推进。定长平台分页且有过滤项时，应返回明确的 `nextOffset`，不要用过滤后的条目数推算平台页码。`trackCount` 仅用于显示，不代替终页信号。列表触底和播放临近队尾均可请求同一页，插件不应消费一次性顺序状态。搜索结果的名称应是纯文本，不应携带平台 HTML 高亮标签。

### 导航位置（移动端可选）

清单 `navigation` 项可声明 `placement: "personal"`，移动端将其展示到该插件的“我的内容”，并从发现栏目及其预加载中排除。省略或 `"discovery"` 保持原发现导航行为。`page` 仍通过 `browse` 打开，`builtin` 沿用现有资料库集合方法。个人项与自动生成的同路由账号主页、同集合入口去重，保留清单顺序；未实现的集合不显示。桌面暂忽略这一可选展示位置。

移动端 GitHub 插件确认页展示通用 ZIP 所属的发行说明；沿用源码归档的旧仓库展示下载的固定 SHA 对应的 `commit.message`。缺失时明确提示未提供。网络权限初始折叠，需要时展开审阅。全部更新仍自动安装未新增权限的更新，在结果中展示本轮说明。

### 显式刷新与发现栏目

移动端用户主动下拉刷新时，目录请求会携带可选 `refresh: true`（如 `home({refresh})`、`browse({page, offset: 0, refresh})`）。宿主跳过新鲜缓存并把成功结果写回同一缓存键。插件应同时重新取数据、替换自身首屏快照与续页状态；失败时保留旧数据和游标，成功空响应则清空旧内容并结束分页。旧插件可忽略该字段。

### 通用发现页栏目定制

可选清单字段 `discovery` 是最多 128 个独立栏目声明，格式为 `{ "id": "stable-id", "title": "栏目标题", "page": "opaque-route", "defaultEnabled": true }`；`page` 和 `builtin` 必须且只能提供一个。`builtin` 复用 `playlists`、`liked`、`recent`、`savedAlbums`、`shows` 或 `stations`，`page` 沿用 `browse({page, offset, refresh})`。稳定 ID 不随标题或排列改变。同一清单中的 ID 唯一，格式与插件 ID 相同且不超过 128 字节。标题最多 240 字节，路由最多 4096 字节。

宿主依据本地选择，仅调用开启栏目的独立入口，按用户顺序展示，标题左、更多右。桌面预览固定五列、最多两行十张，不横滑；移动端按可见宽度排列，最多两行横滑。不先执行聚合 `home()` 再过滤结果；关闭栏目不发起其请求或封面预取。刷新保留现有 `refresh: true` 语义，发现页“更多”进入栏目的首屏完整列表；单列表的 `morePage` 由列表触底继续加载；集合栏目进入宿主原有集合页。若服务端一个接口捆绑多种数据，插件可复用该真实响应，但不得为关闭栏目继续请求额外数据。没有声明的旧插件仍兼容聚合首页及其导航，编辑器以这些独立入口为单位控制。

首次使用按 `defaultEnabled`（省略为 true）加载；用户明确保存过栏目选择后，插件后来新增的栏目保持关闭，用户可开启或恢复默认。移除插件不删除其选择；名称、顺序均不作为标识。编辑草稿取消不落盘，保存只更新实际修改的字段，避免覆盖编辑期间到达的节点更新。

栏目偏好使用独立的 `app/discovery` 加密记录，格式为 `{ "version": 1, "plugins": { "plugin-id": <栏目寄存器文档> } }`；每个栏目文档复用插件偏好的 `enabled` 和 `order` 字段及其逻辑时钟，`names` 必须为空。三端各保存两份原子本地快照，单份丢失或损坏时修复；两份均损坏时报告错误，不用默认配置覆盖。启用节点后，在启动、回到前台、绑定变化及本地编辑时主动拉取、合并落盘，然后以 ETag 条件写回。该独立记录避免旧客户端更新 `app/plugins` 时清掉栏目选择。卸载导致本地数据被系统删除时，需要原节点绑定与恢复密钥才能恢复远端副本。

## 插件图标与社区目录

可选清单字段 `icon` 指向插件包内的相对图片路径，推荐至少 120 × 120 的 PNG、JPEG 或 WebP。三端插件管理显示该图标；未声明时使用 GitHub 仓库作者头像或默认图标。绝对路径和包外相对路径不作为图标读取。图标仅用于宿主界面，不新增插件网络或文件权限。

插件中心提供已安装列表、社区搜索和分页安装；社区只展示[山海维护的 GitHub Stars 列表](https://github.com/stars/xTreeRoot/lists/fork-mygo-%E5%B1%B1%E6%B5%B7-%E8%87%AA%E8%A1%8C%E7%BB%B4%E6%8A%A4%E4%BB%93%E5%BA%93-%E5%A4%9A%E5%B9%B3%E5%8F%B0)中的插件，搜索和分页均在该列表内进行。目录项不代表运行兼容性或审核结果，安装继续经过当前端的清单、最低版本、能力和权限检查。安装成功返回已安装并定位高亮，原名称、排序、栏目选择、私有存储与账号数据沿用原机制。一键导入/覆盖入口已移除；节点签名目录继续独立使用，无新增服务端接口。

平台歌单使用现有 `playlists()` 与 `addToPlaylist({id, trackIds})`。宿主只列出 `mine: true` 的普通歌单；固定系统列表只有明确声明 `addable: true` 才能作为添加目标，此字段不开放改名、删除或排序。写入必须由插件核对本人权限、调用真实平台接口并传播错误，不能替换成本地收藏。喜欢状态优先使用 `isLiked({ids})`；缺失、错误或缺少请求键时，宿主可按 `liked({offset})` 标准分页读取完整列表。分页不完整时保持未知，不能返回假阴性。

清单可声明 `playlistKind: "folder"`，三端将歌单相关入口称为“我的收藏 / 收藏夹”；未声明保持“歌单”。固定系统列表可单独声明 `removable: true`，只开放 `removeFromPlaylist` 的曲目移除，不开放改名、删除列表或排序。添加、移除后必须重新核对可能受影响的喜欢状态。

### 本地 BT 资源（可选，宿主兼容版本 0.1.29）

清单 `permissions.torrent: true` 申请本机 BT 网络和下载能力，独立于 `network`；安装与新增权限升级须展示这项权限。宿主声明 `host.capabilities.torrent === true` 时，插件可调用异步 `host.torrent({action, magnet?, id?})`。信息源搜索、网站域名、结果转换与收藏仍在独立插件，不编译进 App。

- `inspect` + `magnet`：添加元数据任务，不下载文件内容；立刻返回状态，插件用 `status` + `id` 轮询。
- `start` + `magnet`（或已有 `id`）、`pause` / `resume` + `id`：控制本机下载。
- `list`：仅列出本插件任务。`remove` + `id` 仅移除任务，保留文件。API 不接受任意保存路径。
- 快照：`{id,name,state,size?,downloaded,progress?,downloadRate,uploadRate,peers,savePath,files:[{index,name,size,downloaded,path?}],error?}`。状态为 `metadata`、`ready`、`downloading`、`paused`、`complete` 或 `error`。只有完整文件提供 `path`，导出前宿主再次核对它位于本插件下载目录。
- 宿主声明 `host.capabilities.torrentStreaming === true` 时，元数据已就绪的文件可附带 `streamable: true`。插件识别出音视频后在资源文件行开放播放，实际解析 `stream/video` 时以 `host.torrent({action:"stream", id, index})` 获取本机播放 URL。查询文件列表、打开资源详情和组装队列不启动下载。播放器按需读取已校验的分片，未缓存的位置优先下载。
- 资源插件搜索仍返回标准 `tracks`，每条附带 `resourceUrl: magnet` 与 `resourceType`，资源不伪装为可播放音频。可导出 `resourceAction({id,action})`，把来源自己的稳定资源 ID 映射为引擎任务 ID，返回快照；宿主资源详情根据该可选能力提供下载操作。收藏沿用 `like` / `isLiked` / `liked` 与隔离 `host.storage`，资料库保存资源链接仍是独立的书签操作。

桌面使用随 App 打包的 libtorrent helper；iOS 使用同一 C++ 引擎库，Android 使用 libtorrent4j。三端按插件隔离数据，移除代码不删除下载文件。iOS 前台可以传输，后台执行时间由系统决定，不使用静音音频或定位保活。Android 使用 `dataSync` 前台服务，在系统超时时暂停任务。此能力不代表原始 BT 协议跨端后台行为完全相同。

## 0.1.30 资源库合同

实现 `resourceLibrary(input)` 后，原生首页提供发现、目录、收藏、下载和独立观看历史。站点搜索、收藏、目录及历史记录仍由插件负责，App 只解释通用数据与操作。

- 请求：`action` 以及对应的 `query/offset/mediaType/sort/source/hideNoSeeders`、`id/resourceId/fileIndex/name/url`、`track/position/duration`。
- 操作：`snapshot/search/downloads/createFolder/renameFolder/removeFolder/addToFolder/removeFromFolder/removeSearchHistory/clearSearchHistory/recordPlayback/removePlaybackHistory/clearPlaybackHistory/undo/playFile`。
- 快照：`searchHistory/folders/favorites/playbackHistory/undoAvailable`，按操作可带 `searchResult/playable/queue/downloads`。位置、时长、更新时间统一为毫秒。
- 资源 Track 的附加字段：`resourceSize/resourceSeeders/resourceSources/resourceTransport`。可播放文件 Track 使用 `resourceParentId/resourceFileIndex/resourceType`，不设置 `resourceUrl`，因此进入标准播放队列。
- 支持逐文件保存时，快照返回 `supportsFileSelection: true`。宿主以原资源 `resourceId` 和非空整数数组 `fileIndices` 调用 `favoriteFiles`、`addToFolder` 或 `createFolder`。收藏和目录可同时保存整条资源与单文件条目。单文件收藏条目保留 `resourceUrl`、`resourceParentId` 和 `resourceFileIndex` 供详情使用，`playFile` 返回的播放条目仍遵循标准播放契约。
- `resourceAction` 的文件可附带 `mediaType/url`，状态可附带 `transport`。未完成文件不能伪造可播放路径。
- `stream/video` 可通过 `decoder: "universal"` 请求资源通用解码；三端资源库播放接入 libVLC/VLCKit。`file://` 只允许声明 torrent 权限的插件自己的下载目录，必须是常规文件，不能通过符号链接越界。

播放器采用逐文件类型分流，不依赖用户手动切换全局音乐/视频模式。

### HTTP 媒体备用地址

`stream` 与 `video` 可返回 `backupUrls: string[]`，按顺序列出同一编码、画质和时间轴的官方备用 HTTP(S) 地址。NAS 宿主在主地址连接失败、非媒体响应或错误状态时，最多尝试四个备用地址；每跳仍检查插件网络权限、DNS 与用户出站策略。不同 origin 不继承主地址的 Cookie/Authorization/私有请求头，仅重新展开该目标已声明的 requestHeaders。Range、HEAD 与条件请求不变；响应开始后不跨来源拼接字节。地址只在进程内的用户媒体授权里保存，不向网页、备份或日志暴露。不支持该字段的旧客户端可忽略它。
