## 0.1.63 - 2026-12-15

- 桌面音频主线路失败时自动尝试插件提供的备用地址。取流遇到 HTTP 403 会重新请求一次，预取遇到临时故障时保留下一首，轮到播放再重试。
- 修复哔哩哔哩等来源的视频在 CDN 重定向后黑屏。跨域重定向保留播放所需的公开请求头，Cookie 和授权头继续限制在原地址的来源。
- 配合独立哔哩哔哩插件 1.1.11 使用，修复收藏与订阅歌单中部分曲目连续播放失败。

## 0.1.62 - 2026-12-10

- 桌面浏览详情页首个栏目与页面同名时只显示一次标题。
- 「探索更多新模式」等浏览详情页的入口采用横向卡片，保留封面和简介，并随窗口宽度自动换行。

## 0.1.61 - 2026-12-10

- 修复普通作者页只显示第一页作品的问题，触底继续读取插件分页，合并去重并保留原始分页位置；失败保留已加载作品，可原位置重试。
- 首次作品加载受限时保留作者资料和重试入口；账号切换或页面替换后忽略迟到响应，作者列表播放队列可继续读取后续页。
- 配合独立哔哩哔哩插件 1.1.9，过滤无效作品后仍使用平台真实页码；配合汽水 0.4.11 恢复首页三个真实推荐并分离听歌模式。

## 0.1.60 - 2026-12-09

- 修复已有扫码登录被迟到的未登录响应打断、弹窗重置或残留的问题；支持插件提供隔离的同源登录页面。
- 插件宿主新增通用 CENC AAC 音频能力，授权会员歌曲可正常播放与拖动进度；临时内容密钥不写入播放记录或持久元数据。
- 配合独立汽水音乐插件 0.4.10，修复发现内容、连续分页、推荐封面与喜欢 / 取消喜欢；配合 QQ 音乐、网易云与波点插件，普通歌曲在视频模式显示关联 MV 并保留歌曲原音。

## 0.1.59 - 2026-12-09

- 修复 macOS 开启 MCP 后反复出现 Dock 进程身份错误、状态栏播放器无法显示的问题；启动时使用独立新进程，避免原地重新执行使系统登记的进程身份失效。
- 保留冷启动时系统传入的插件链接，交接后只处理一次；增加真实子进程启动回归，验证进程身份、MCP 私有连接和启动参数。

## 0.1.58 - 2026-12-08

- 「全部下载」自动读取完整分页，按来源和歌曲 ID 去重，复用已有完整缓存和下载文件。
- iPhone 在已有下载任务进行时仍可加入其他歌单，修复下载按钮被一并禁用；重复点击同一任务不会重复下载。
- 保留独立缓存开关、可选下载目录、已缓存标识和融合歌单封面与合并修复。

## 0.1.57 - 2026-12-08

- 设置提供独立的「边放边下载」开关，默认关闭，保留已有缓存；列表与详情标记「已缓存」并优先本机播放。
- 三端设置支持选择音频下载位置，新文件使用新目录，旧缓存与下载继续可读。
- 三端歌曲列表加入「播放全部 / 下载 / 更多」，支持主动缓存、取消与批量选择。
- 平台歌单在本机补取封面；融合歌单可选多平台歌单，把整单歌曲合并到当前歌单并去重。
- 桌面视频保留插件返回的备用媒体地址，修复部分 CDN 失效导致的 MV 播放失败。

## 0.1.56 - 2026-12-08

- 桌面、iPhone / iPad 和 Android 的播放缓存默认关闭；已保存的缓存选择保持不变。
- 关闭后不自动保留新播放的音频，需要重复播放时复用本地文件，可手动开启缓存或下载歌曲。

## 0.1.55 - 2026-12-07

- 歌单、收藏等操作失败时保留信息源返回的具体原因，便于识别请求受限和网络错误。
- MCP 明确区分输入送达与后台操作完成，收藏写入后读回目标内容核对，避免短暂提示消失时重复提交。
- 搭配独立哔哩哔哩插件 1.1.8，收藏写入增加间隔、并发保护与 HTTP 412 / 429 暂停提示；插件仍单独安装和更新。

## 0.1.54 - 2026-12-04

- 资料库新增融合歌单，可保留插件平台歌单或把不同来源的歌曲和视频放在一起。山海服务负责设备连接与本机内容同步。
- 桌面设置加入 MCP，侧栏提供设置、服务和插件快捷入口。Dock 菜单支持播放控制。
- iPhone、iPad 和 Android 的当前播放条可向左滑动关闭，关闭后停止播放。
- iOS 只在本次后台任务实际失败时报告失败，系统收回后台执行时间时保留续传进度。

## 0.1.53 - 2026-12-04

- 磁力搜索滚动到底自动加载下一页，目录和下载移除额外搜索框，目录详情清楚区分打开文件和移出目录。
- 已下载的常见文档可以交给系统应用打开；配合磁力资源插件 0.2.5 识别图书和文本。
- 状态栏视频先跟随歌曲启动静音解码，再显示首帧，修复部分视频一直黑屏。

## 0.1.52 - 2026-12-03

- 资源详情支持勾选部分文件，收藏所选文件，或把它们加入已有目录及新目录。
- 收藏页保留关键词筛选，资源库各页删除「撤销删除」入口。
- 搭配磁力资源插件 0.2.4，可区分整条磁力与单文件收藏。打开单文件时使用对应文件的详情和播放队列。

## 0.1.51 - 2026-12-03

- BT 音视频支持边下边播，拖动进度时优先下载对应分片。
- 下载任务保存种子元数据和续传记录，重启后可从本地恢复文件列表。
- 元数据等待超过 20 秒给出提示，保留收藏和重新解析入口；配合磁力资源插件 0.2.3 使用。

## 0.1.50 - 2026-12-03

- 资源搜索框增加清空按钮；清空关键词和结果后回到发现首页，保留搜索历史。
- 清空后忽略旧搜索的迟到响应，目录、收藏和下载筛选也支持一键清空。

## 0.1.49 - 2026-12-03

- 粘贴磁力后自动打开详情并请求元数据；未获得节点响应时显示等待状态和重新解析入口，不用哈希占位名冒充资源名称。
- 文件列表就绪后同步真实名称、大小和逐文件媒体类型；整个资源标题区域可以点击。
- 去掉桌面“返回发现”按钮，点击“发现”标签即可回首页；配合磁力资源插件 0.2.2 使用。

## 0.1.48 - 2026-12-03

- 清理资源页搜索、筛选、按钮与图标的多余底色，搜索框只保留一层边框。
- 下载进度改为后台刷新，不再切换整页加载状态；避免重复轮询和迟到响应恢复已删除的任务。
- 下载列表增加删除任务入口，明确保留已下载文件；配合磁力资源插件 0.2.1 使用。

## 0.1.47 - 2026-12-03

- 删除资源库顶部重复标题，收紧搜索、续播、目录与收藏布局，贴合已确认预览。
- 下载任务和资源详情支持打开系统文件管理器中的实际下载目录；不可用时显示明确错误。
- 同期移动端将资源标签移至顶部；iOS 下载内容在“文件”App 可见，保留既有下载和续传状态。

## 0.1.46 - 2026-12-03

- 资源库按已确认预览重做：四个主入口、首页续播、搜索历史快捷项、目录网格和紧凑资源列表，观看历史与新建目录独立入口。
- 目录直接浏览整条资源的全部文件，支持按文件名与类型筛选；未完成文件展示下载状态，音视频按实际类型播放。
- 下载列表支持行内暂停、继续和全部暂停；新建目录失败保留输入，观看接近结束的记录再次播放时从头开始。
- 窄窗口详情改为弹层，打开和关闭详情保留原搜索结果与搜索词。

## 0.1.45 - 2026-12-02

- 资源插件原生首页增加发现、目录、收藏、下载与观看历史，支持搜索历史、文件详情与续播。
- 资源文件按实际类型进入音乐或视频播放器；已完成文件通过 libVLC 播放，补充原生全屏及字幕、音轨、倍速和比例控制。
- BT 引擎从固定源码构建，保持 macOS 13 部署目标。

## 0.1.43 - 2026-11-27

- 视频窗口支持按视频原始比例持续缩小，最低可到 160×90；小尺寸使用紧凑控制层，保留同一视频解码器和播放进度。
- 打开歌单时自动定位其中正在播放或暂停的曲目，分页继续查找，靠近目标后短暂平滑滚动；手动滚动会停止定位。

## 0.1.42 - 2026-11-27

- 桌面切换到视频模式时立即打开当前曲目的视频，保留播放进度和暂停状态，后续切歌继续更新画面。
- 播放栏的视频按钮跟随当前模式打开播放器；修复快速切回视频模式时旧关闭请求误关视频窗。

## 0.1.41 - 2026-11-27

- B 站沿用“我的收藏 / 收藏夹”概念，支持添加到收藏夹及从当前收藏夹移除。
- 桌面曲目行、待播清单、每日推荐、播客、视频卡片、底部播放条和紧凑播放器补齐三个点的操作入口。
- 固定平台列表可明确开放曲目移除，QQ“我喜欢”按原生取消喜欢处理；普通歌单移除保留失败回退与原播放队列。

## 0.1.40 - 2026-11-27

- 修复平台已喜欢歌曲仍显示灰心，支持通过插件喜欢列表完整分页读取；临时错误可重试，账号状态与迟到响应隔离。
- 播放器和歌曲菜单统一“添加到平台歌单”，支持插件明确允许添加的固定系统列表。
- 延续本轮播放失败自动跳过与连续预加载修复。

## 0.1.39 - 2026-11-27

- 当前曲目加载或播放失败时自动跳过，继续播放队列中的可用曲目。
- 下一首预加载失败后继续准备后继曲目，并在切歌时直接交接。
- 保留失败曲目的原因与原始队列；尊重随机顺序和暂停操作，全部失败时停止重试。

## 0.1.36 - 2026-11-25

## 0.1.38 - 2026-11-26

- 三端插件社区统一使用山海维护的 GitHub Stars 列表，支持列表内搜索、分页和单项确认安装。
- 移除一键导入/覆盖入口；桌面编辑插件移到全部更新之后。
- 保留插件图标、安装定位、名称排序、栏目设置、批量更新和节点签名目录。

## 桌面 0.1.37 - 2026-11-26

- 接入 MyGo Music 0.1.26 插件中心：主窗口管理、社区搜索和分页安装。
- 保留名称、排序、栏目设置、批量更新、Stars 导入与节点目录。
- 支持插件图标和作者头像，安装成功后自动定位并高亮。
- 宿主兼容版本更新至 0.1.26，产品版本和更新源继续独立维护。

- 「上次播放」由播放器按列表记在本机，扩展到插件详情、自定义曲目列表和发现曲目栏目，包括「每日推荐」。搜索、专辑、喜欢和播客也可在列表内续播。

## 0.1.35 - 2026-11-25

- 「备份本机」包含插件私有登录文件，并尝试上传节点签名目录认可的独立登录会话，分别显示同步结果。
- 从其他设备可选择全部覆盖、只恢复设置、覆盖某个插件的设置及登录数据；全部覆盖需要二次确认。
- 歌单顶部新增「上次播放」，点击从上次的歌曲和进度续播，记录只保存在本机。

## 0.1.34 - 2026-11-25

- 山海服务支持修改本机名称，其他设备可直接按名称区分备份来源。节点需更新至 0.1.4。
- 完整备份支持选择单个插件恢复设置、登录信息和私有数据；保留已安装插件版本，缺失时补装，其他插件和资料库保持原状。
- 覆盖前停用所选插件的旧运行时，恢复后仅重载该插件，避免迟到请求覆盖新数据。

## 0.1.33 - 2026-11-24

- 山海服务的设备设置支持完整加密备份，包含插件包、插件设置、名称、开关、排序及私有数据。
- 新增“从其他机器恢复”，支持向空白客户端补装插件并恢复资料库、媒体、偏好和暂停的播放队列；继续兼容仅设置的旧备份。
- 下载完整归档并验证认证分块、长度、摘要和 ZIP 后再导入；保留上一份完整备份。节点需更新至 0.1.3。

# 山海更新记录

## 0.1.32 - 2026-11-24（桌面）

- 节点支持按设备备份和恢复跨端 App 偏好与插件开关、选项。恢复前可查看来源设备、账号昵称及每项设置的值。

## 0.1.31 - 2026-11-24（桌面）

- 山海服务列出所有音源及其云端记录。展开音源即可同步账号资料，播放器继续使用原来的音源。
- 已接入时隐藏地址和密码输入框，解除绑定后返回接入表单。

## 0.1.30 - 2026-11-24（桌面）

- 「山海服务」分开显示插件偏好、账号资料和登录会话，支持刷新、手动同步与恢复。
- 对与节点签名目录一致的兼容插件，登录成功后自动同步会话；其他设备先验证本机登录，再尝试云端恢复。
- 同步登录需要更新节点及其签名目录。仅同步昵称和账号 ID 不会让其他设备登录。

## 0.1.29 - 2026-11-24（桌面）

- 视频播放窗口支持调整大小；右侧面板可手动收起，也会随窗口缩小或放大自动收展。
- 右侧新增「播放列表」，可切换队列曲目；在「简介」可分页浏览并播放同作者的作品（依来源插件能力）。
- 视频底栏新增随机、上一首、播放／暂停、下一首与循环，和主窗口共用播放状态。
- 播放队列滚到底部时加载下一页，续页保留当前曲目。

## 0.1.28 - 2026-11-24（桌面）

- macOS 菜单栏移除胶囊边框和独立的播放器按钮，修复上一首、播放/暂停、下一首与红心的点击分发；右键仍可打开菜单。设置可开关歌词左侧的静音视频预览。
- 状态栏红心显示来源插件的点赞状态，点击只对该插件点赞或取消点赞，不修改本地收藏。
- 修复插件内容页从单曲开始播放时的队列续页。
- `main` 移除移动端与独立服务端工程副本，各自分支保留。

## 0.1.27 - 2026-11-24（桌面）

- macOS 菜单栏合并为一个圆角播放条：歌词或歌名在左，上一首、播放/暂停、下一首、收藏和山海入口依次在右；按钮支持独立点击。
- 左键点山海图标打开主窗口，右键打开设置等菜单。关闭「状态栏歌词」后恢复普通图标。

## 0.1.26 - 2026-11-23（桌面）

- macOS 安装包统一使用 `山海.app`。若旧版安装为 `MB.app`，请退出旧版后用 `山海.app` 替换，并更新 Dock 中固定的旧入口。应用标识和本地数据目录不变。

## 桌面 0.1.25 - 2026-11-23

- macOS 状态栏的上一首、播放/暂停、下一首改为独立原生按钮；左键直接控制播放，不再因点击位置识别失败而弹出山海菜单。
- 桌面插件管理对齐 iOS：列表保留版本、启用状态和显示设置；登录、启用开关与权限放入详情，编辑模式支持拖动排序和本地重命名。

## 桌面 0.1.24 / Android 0.1.47 / iOS Build 53 - 2026-11-23

- 修复 macOS 状态栏上一首、播放/暂停、下一首误弹菜单，按状态栏按钮内的真实点击位置执行对应操作。
- 修复桌面收藏夹与歌单触底不加载下一页；三端播放队列在接近页尾时预取，播完自动续到下一页。
- 三端搜索标题不再显示 HTML 高亮标签；哔哩哔哩收藏夹分页需要同时升级独立插件至 1.1.5。

## 桌面 0.1.23 / Android 0.1.46 / iOS Build 52 - 2026-11-23

- 三端插件「一键导入/覆盖」可从普通网页提取插件链接，支持 GitHub 仓库、发行页和山海安装链接，不再要求 GitHub 星标列表；仍须确认后才安装或覆盖。
- 桌面插件设置新增编辑模式，可重命名和调整排序，变动同步到来源标签。
- macOS 状态栏新增上一首、播放/暂停、下一首三个按钮。

## 桌面 0.1.22 - 2026-11-23

- 修复发现页卡片滚到播放栏下方时底栏完全透明、卡片与播放控件重叠的问题，恢复磨砂背景。

## 桌面 0.1.21 - 2026-11-23

- 桌面新增自定义皮肤编辑器：预览图片，拖动定位，调整缩放、主题色、透明度和模糊度，并可应用到音乐播放器。
- 确认保存后才应用新皮肤；取消或导入失败保留原设置，已有背景可直接重新编辑。

## 桌面 0.1.20 / Android 0.1.45 / iOS Build 51 - 2026-11-23

- 三端插件宿主优先使用同一份通用发行 ZIP，保留原有插件 ID、账号数据与设置。
- 插件可在同一份清单中声明各端最低宿主版本；桌面宿主兼容基线仍为 `0.1.25`。

## 0.1.19 - 2026-11-23

- 桌面发现页栏目标题与卡片左对齐。每栏固定五列、最多两行十张卡片，取消横向滚动，保留「查看全部」。
- 桌面插件宿主支持包内 JavaScript 和 TypeScript 模块的相对路径静态导入及再导出，不改变插件最低宿主版本检查。

## 0.1.18 - 2026-11-23

- 桌面版接入独立的签名更新源。可在设置中手动检查，也可开启每日检查和后台下载，更新在下次启动时生效。

## 移动端 Android 0.1.36 / iOS Build 38 - 2026-11-22

- 移除磁力搜索下拉入口、直接链接识别器、专用插件查询调用和 BT 标签；保留平台搜索、全平台搜索及搜索记录清理。
- 资源详情使用通用来源和链接文案，不再固定显示索引站名称；已有资料库记录与插件偏好不做删除迁移。
- iOS 包含 Build 37 的透明平台与分类标签修复，去掉独立玻璃底色和形状，保留跟手下划线与切换交互。
- 桌面完成源码排查，无对应的磁力搜索专用入口或处理链路。

## 移动端 Android 0.1.32 / iOS Build 33 - 2026-11-22

- 竖屏视频采用叠层布局：作者与标题位于左下，点赞、评论实际计数与分享位于右侧；点击画面暂停，上下滑切换队列。
- 竖屏更多、字幕、画质与评论集中到底部面板；评论打开时缩小上方视频，作者可通过来源能力进入主页。
- iOS 原生 OAuth 改为跳转外部系统浏览器，授权后通过已注册 URL 回到山海；保留 PKCE、state、取消与重复回调保护。
- 修复安卓 MBTextButton 实际使用填充按钮的问题；常用文字操作统一透明文字按钮，保留足够触控范围。
- 插件可返回目录分类 Tab，两端使用单行横向滚动并原地切换；刷新和分页保持当前分类，忽略已替换请求。
- YouTube 独立插件 0.2.3 修复首页未携带登录账号、空推荐误用热门或搜索替代、现代卡片遗漏及 Shorts 续页；移除本机观看记录和平台播放列表入口，保留已有收藏引用。

## 移动端 Android 0.1.31 / iOS Build 32 - 2026-11-22

- 下拉刷新重新请求首页与独立导航栏目，等待结果并更新页面；失败保留已有内容，按栏目提示错误。
- 修复安卓忙碌期间刷新被丢弃、旧请求覆盖新页面，以及工具栏刷新仍读取旧缓存的问题。
- 视频播放器提供插件真实画质选项，视频画质独立于音乐音质，切换保留播放进度和播放意图。
- 画质偏好保存到本地，后续视频及重启继续沿用；单条资源缺少请求画质时显示实际回退值，不覆盖偏好。YouTube 0.2.2 去掉 720p 上限，默认选择最高可用 H.264 流。

## 移动端 Android 0.1.30 / iOS Build 31 - 2026-11-21

- 重构移动端背景皮肤：图片缩放、拖动位置、八种主题色、透明度与模糊度在真实发现页实时预览，确认后统一保存；取消保留原设置。
- 新增“应用于音乐播放器背景”开关，可在预览和设置中调整；关闭后播放器使用原默认背景。
- 导航栏、搜索、资料库、我的、插件和设置共享窗口背景，去掉遮挡图片的整块黑白底色；分组行保留轻微透明层级，适配深色和浅色。
- 主题色同步平台下划线、选中曲目、歌词、播放器进度与操作；修复搜索内容背景越界覆盖搜索框，以及安卓快速调整多个皮肤参数时相互覆盖。
- 保留上一版 iOS 视频返回和展开浮窗的卡死修复，用户已确认恢复正常。

## 移动端 Android 0.1.29 / iOS Build 30 - 2026-11-21

- 启动与返回前台时静默检查新版，仅有更新时弹出当前版本、最新版本、更新内容和更新入口；“不再打扰”永久关闭主动检查，设置里仍可手动检查和重新开启。
- 背景图片支持文件、系统照片和网络地址，统一先裁剪，再在真实发现页预览并调整透明度，确认后才应用；取消或失败保留原背景和透明度。
- 安卓平台 Tab 下划线跟随文字宽度，底部导航去掉点击灰色反馈；iOS 横屏播放器待播清单和评论行透出播放器背景。
- 音乐播放器左右滑动切歌；点选歌词后需再点右侧播放确认，避免误跳。
- 插件登录入口支持 QQ / 微信等插件声明的方式，修复安卓生成二维码的同步脚本预算；网络权限默认折叠。
- QQ 音乐 0.3.9 修复长 QRC 歌词解码时的脚本中断、封面和重复精选入口；波点 0.3.5 统一显示为“波点音乐”，保留账号与本地名称。
- 音乐播放器作者可进入来源主页，元信息右侧显示平台提供的点赞与评论总数；更多面板集中收藏、下载和全局音质选择。
- 视频详情支持横滑切页，App 内与系统画中画分别设置；修复安卓点选分页后回跳。
- 三端插件名称、排序和启用偏好使用双份本地缓存；节点开启时主动拉取并按字段合并，避免空本地状态覆盖远端。
- 山海服务入口和节点表单统一分组布局，补充地址校验、清空和密码显隐。
- 修复 iOS 视频顶部安全区黑边；画中画私有控制器不参与界面观察，避免返回和浮窗交接期间反复创建、销毁控制器而触发系统无响应终止。
- 应用与网站同步采用用户选定的白发龙角角色图标，保留原应用标识和数据目录。

## 0.1.14 - 2026-11-21

- GitHub 仓库为 `xTreeRoot/ShanhaiMusic`；更新检查使用新地址，并核对官方发布链接。

- 桌面、iOS / iPadOS 与 Android 显示名称为「山海」，标语为「万端归一」。
- 同步界面文案、项目介绍、网站元数据与打包说明。
- 保留应用标识、登录回调、历史发布链接及已有插件和资料库。

- App 不再内置远程信息源，哔哩哔哩改用独立插件，并保留旧会话迁移能力。
- 三端源码统一在 main 维护；移动端 0.1.28 / Build 29 增加通用竖屏操作、后台视频预载、磁力链直接识别及搜索记录清理。
- 移动端点击资源主动打开对应播放器，iOS 启动读取完成前不会覆盖原设置。
- 同步用户选定的草帽熊猫图标，使用统一母版生成桌面、iOS、Android 与网站资源。

## 0.1.13 - 2026-11-19

- 桌面插件按音源分标签，支持独立背景皮肤；列表标注需要会员、没有可用音源等已知不可播原因。
- 插件支持检查 GitHub 更新、一键更新、删除，以及从 GitHub Stars 列表批量导入或覆盖。批量导入会排除山海和插件模板，GitHub 下载支持系统代理。
- 支持的音频容器可分段跳读；保留顺序回退，遇到可恢复的媒体失败时尝试从原位置继续。
- 自托管节点可加密同步已验证账号的公开资料，不通过平台资料接口上传 Cookie。需要节点支持 `/v1/data`；线上真实账号同步尚未验收。

## 0.1.12 - 2026-11-18

- 听歌 / 视频模式只改变后续选中内容的播放方式，切到视频模式不再立即打开或播放当前内容。
- 首页卡片、列表、歌单和队列的主动选中统一按模式播放；切回听歌关闭视频画面，保留当前音频、状态和进度。
- 关闭视频窗口保留模式选择，会话恢复、暂停继续、音源重试和自动切歌不会额外弹出视频窗口。
- 补充真实点击、反复切换、迟到请求和恢复播放的离屏回归。

## 0.1.11 - 2026-11-18

- macOS 视频模式打开独立大播放窗口，主窗口继续浏览，右侧提供简介和评论；支持置顶、全屏和回到主窗口。
- 修复远程视频轨道元数据在首帧绘制时同步加载造成的界面卡死，后台获取帧率，不人为延迟播放。
- 初次加载和播放缓冲显示明确状态，网络等待期间保持界面可操作，关闭窗口会取消视频下载且保留音频播放。
- 补充慢网绘制、输入、关闭及窗口生命周期回归；普通测试默认离屏，原生窗口测试仅显式开启。

## 0.1.10 - 2026-11-18

- 主窗口右上角增加听歌模式 / 视频模式切换，记住选择，切换时保留当前歌曲和播放进度。
- 视频模式在主内容区播放平台提供的视频，复用底部播放、暂停、音量和进度控制，画面与音频同步。
- 视频模式下可返回首页或收藏夹继续浏览，新选曲目自动打开视频；不支持视频的音源显示明确状态。
- 主视频与展开播放器共享原生解码器，切换到听歌模式后释放视频请求，忽略已过期的加载结果。

## 0.1.9 - 2026-11-18

- 哔哩哔哩首页增加为你推荐、B站音乐榜、音乐区热门和新鲜投稿，支持查看更多与分区加载容错。
- 播放器增加通用横版视频卡片，直接点击播放所在分区的队列，显示时长与 UP 主。
- 首页支持主动刷新，刷新失败保留当前内容，避免空白页面。
- 设置新增系统代理域名白名单，默认仅包含 YouTube Music 相关服务；宿主中其他域名保持直连，修复网页登录后账号校验请求失败。

## 0.1.8 - 2026-11-18

- 重启后恢复队列、进度和歌词，等待用户播放时再获取音源，避免暂停期间网络流失效。
- 解码或下载中途失败时保留当前歌曲与进度并反馈错误，再次播放可重新加载音源和歌词。
- 状态栏视频支持同一歌曲重新加载后的刷新，修复启动加载失败后必须换歌才能重试的问题。
- 补齐恢复后播放、歌词重新加载、断流重试和迟到请求隔离的回归测试。

## 0.1.7 - 2026-11-18

- 将内置哔哩哔哩插件的源码、清单、翻译和平台测试移到 `plugins/builtin/bilibili`，与播放器页面分离。
- 内置插件通过通用插件宿主发现和加载，保持既有账号数据目录，并允许用户安装的同 ID 插件优先。
- 明确视频、登录取消和时间轴字幕等通用能力契约，其他内置和社区插件可复用。
- 启动时检查并补注册山海和社区安装协议，安装链接主动显示播放器和插件确认窗口。

## 0.1.6 - 2026-11-18

- 正式包接收山海和 MyGo Music 社区的插件安装链接，开发包使用独立的两种开发协议。
- 社区插件最低版本按已采用的 MyGo Music 0.1.25 宿主契约检查，与山海产品版本分开；更高要求仍会拦截。
- 接回上游 Git 历史并迁移到正式 GitHub fork，后续合并更新时优先保留山海功能。
- 保留 0.1.5 的固定宽度状态栏歌词、宽度设置和左侧静音视频预览。

## 0.1.5 - 2026-11-18

- macOS 状态栏歌词按固定实际宽度绘制，切换短句、长句和中英混排时不再改变占位。
- 设置中可调整歌词宽度，默认 240pt，范围 80–600pt；长句按像素平滑滚动，暂停和跳转跟随音频时间。
- 歌词最左侧增加静音视频预览，随歌曲切换、暂停、继续和进度跳转；可在设置中单独关闭。
- 状态栏与主界面视频使用独立解码器，关闭预览即释放播放和下载资源。

## 0.1.4 - 2026-11-18

- 补齐 macOS 菜单栏歌词，长句在限定长度内循环滚动，悬停显示整句。
- 滚动跟随音频时间，支持暂停、进度跳转和切句；关闭主窗口后继续更新。
- 发包包含已合入的登录会话复用、退出停用和游客首页。

## 0.1.3 - 2026-11-18

- 使用 WBI 签名播放接口获取音视频，修复视频网页缺少播放数据时无法播放。
- 恢复歌曲和收藏夹封面，补齐收藏夹元数据与图片请求上下文。
- 侧栏歌单支持拖动排序，按平台、账号和分组记住顺序。
- 大封面支持封面 / 视频切换，切歌和重启沿用选择；视频跟随音频暂停、继续和跳转。

## 0.1.2 - 2026-11-18

- 对齐 Zhuoqi 的扫码会话读取方式，完整 Set-Cookie 会话直接用于账号校验，不再被回调跳转地址阻断。
- 增加桌面内嵌运行时回归，覆盖会话完整时的 HTTP 跳转、不同 passport 域名和缺省回调地址。

## 0.1.1 - 2026-11-18

- 初始化 Go + MyGo 原生桌面播放器与独立平台策略，目前内置哔哩哔哩。
- 增加扫码登录、扫码状态和过期刷新，修正官方 biligame 成功回调的域名判断。
- 优先从登录响应 Set-Cookie 读取原始会话，兼容回调参数；取消时停止后台轮询。
- 接入视频音频、带起止时间字幕、评论、点赞、个人中心和分页收藏夹、观看历史、关注与投稿。
- 对齐内置插件最低应用版本、山海链接协议与打包身份，增加平台与 MyGo 回归测试。

以下为复制自 MyGo Music 的上游变更记录，版本号不代表山海版本。

# Changelog

All notable changes to MyGo Music are written down here. Versions follow [Semantic Versioning](https://semver.org).

## [0.1.26] - 2026-11-25

### Added

- Plugins in the sidebar lists the plugins others published on GitHub, a page at a time, with a search, to install with a click. A plugin just installed shows on the Installed tab, scrolled to and marked.
- Plugins can name an icon in `plugin.json`. One installed from GitHub without one shows its owner's picture.

### Changed

- The plugins installed moved from Settings to the Plugins page in the main window, a card each, with what each asks for under it. A plugin that needs setting up takes you there.

## [0.1.25] - 2026-11-14

### Added

- Settings > Now Playing Style lets you show a vinyl record or a cassette in Now Playing. The record and reels turn as the song plays, the tonearm lifts when paused, and both players can be tilted, dragged and flung like the cover.

## [0.1.24] - 2026-11-11

### Changed

- Updated MyGo to v0.9.0.

### Fixed

- Windows releases now build on a native Windows runner.

## [0.1.23] - 2026-11-11

### Added

- Plugins can ask for password fields, switches and select menus in their settings. Passwords are masked and saved explicitly; switches and selects save when changed. Existing plugins keep their text fields and string values.

### Fixed

- Scrolling over the volume control changes the volume by a consistent step per mouse-wheel event.
- Now Playing's cover stays clear of the tabs while a radio plays.
- Liked and Saved Albums use the titles the source gives them in its sidebar.

## [0.1.22] - 2026-11-07

### Fixed

- The Shuffle button in a list now lets any song come first, instead of always keeping the first one first. A song you pick to start still stays first.
- Seeking in AAC audio in an MP4, including a fragmented file as streaming sites serve it, lands on the same frame as playing straight through, not a second or so off after the first short packet.
- The end of a fragmented MP4 no longer plays the silence padding of its last packet.
- Now Playing's lyrics start at the top in a tall window, instead of leaving the top of the window empty and cutting off the lines before the one sung.
- Japanese lyrics are drawn in a Japanese font, kanji and kana alike, rather than their kanji in the font of the app's language.
- On English Windows, Chinese text is drawn in one Chinese font, not with characters in different fonts.
- A plugin that needs setting up says why, in its settings and in the player, instead of "Fill these in for it to work" whatever it said. The message goes away once the program is allowed or the setting is saved.
- A plugin's `id` and `main` must now stay inside the plugin's folder, so a plugin dropped into the plugins folder can't read another plugin's saved settings or run code from outside its folder.
- The notch's Shuffle and Repeat buttons take the accent colour.

## [0.1.21] - 2026-11-07

### Added

- Audio in MP4s cut into fragments, as streaming sites serve it, plays as it comes in, and so does FLAC in MP4. A plugin for such a site can give the app the stream's address as it is, without converting it first.

### Fixed

- With Grow From the Cover on, Now Playing no longer takes hundreds of megabytes more memory each time it opens out of the cover, as it did on Windows.

## [0.1.20] - 2026-11-07

### Added

- A plugin's picture URLs can say where the size goes with `{size}`, such as `?param={size}y{size}`, and the app fetches each cover the size it shows, so rows of covers take much less memory and come in faster.
- Settings > Experiments has Grow From the Cover, for Now Playing to open out of the player bar's cover as before.

### Changed

- Now Playing slides up from the bottom of the window as it opens, and back down as it closes.

### Fixed

- A plugin's page that changes as you play, such as songs played lately, shows what's new when you open it again a while later, without restarting the app.
- Big covers that come only large are decoded within a memory budget, and the app gives memory back once they're shown and when the window hides.
- A plugin that reads its storage or settings at its top level no longer hangs as it starts.
- The button that saves a playlist's new name reads 保存 in Chinese, not 收藏.

## [0.1.19] - 2026-11-07

### Added

- Plugins can list `requestHeaders` in plugin.json: headers, such as a session's cookie, that the app sends with the plugin's pictures and audio, so covers kept behind a sign-in, as fnOS Music's are, show.

### Fixed

- Headers a plugin gives for a stream no longer go on to another host the stream redirects to.

## [0.1.18] - 2026-11-07

### Added

- ALAC, AAC and WAV files play, from local folders and from plugins. WAV and ALAC show the Lossless badge.

### Fixed

- Big covers take much less memory to show as small thumbnails, and a cover shown at several sizes at once is fetched and decoded only once.
- Long audio, such as a ten-hour audiobook, no longer takes a lot of memory for its spectrum, and streams that don't say how long they are get levels all the way through.

## [0.1.17] - 2026-11-07

### Added

- Plugins can head the page of a feature card's songs, such as a daily mix, with their own title and subtitle, and the page is headed as the card is.
- Plugins can mark a playlist of yours as fixed, such as a service's liked songs. It stays under My Playlists but can't be renamed, deleted or changed.

### Fixed

- Playlists and Liked Songs changed in the service's own apps or website now show those changes, without restarting the app.

## [0.1.16] - 2026-11-07

### Fixed

- On macOS, the app no longer takes more and more memory while something on screen moves, such as the lyrics in Now Playing.

## [0.1.15] - 2026-11-07

### Added

- A podcast's host, on its page, opens the host's own page, for plugins that have one.

## [0.1.14] - 2026-11-07

### Added

- Plugins can give you a page of your own, such as your profile, which opens from My Page in the account menu.
- Plugin pages can be headed with a round picture and a description, as an artist's page is, and their sections can say when they're empty.

## [0.1.13] - 2026-11-07

### Fixed

- On Windows, programs a plugin starts no longer open a console window.

## [0.1.12] - 2026-11-07

### Fixed

- On Linux, signing in to a plugin that shows its service's sign-in page no longer closes the whole app.

## [0.1.11] - 2026-11-07

### Changed

- Checking plugins for updates uses your GitHub token, from `GITHUB_TOKEN`, `GH_TOKEN` or `gh auth token`, so frequent checks no longer run into GitHub's limit. Plugins from private repositories can be installed and updated with it too.
- Updating a plugin installs the version its check found, rather than asking GitHub again.

### Fixed

- On Windows and Linux, the + in Settings > Plugins no longer sits under the window's close button.

## [0.1.10] - 2026-11-06

### Fixed

- Chinese titles, artists, albums and lyrics in older MP3 tags, written as GBK, no longer show as garbled Latin letters, and ID3v1 tags with accents or Chinese are no longer left blank. Your library is read again once to pick this up.

## [0.1.9] - 2026-11-06

### Added

- Check a plugin for updates whenever you like, from its ⋯ menu in Settings > Plugins, instead of waiting for the daily check. Its row says whether it's up to date.
- A plugin's repository in Settings > Plugins is a link to it on GitHub.

### Changed

- The warning about a plugin starting programs is no longer shown in red.

## [0.1.8] - 2026-11-06

### Added

- A plugin can say the oldest version of MyGo Music it works with, as `minAppVersion` in `plugin.json`. An older app won't install it, and says to update first.
- Plugins can be translated: the app shows a plugin's name, settings and sidebar in your language from its `locales/zh-CN.json`, and plugins can translate their pages with `host.t` and `host.language`. Changing the language reloads the plugin's page in it.

## [0.1.7] - 2026-11-06

### Changed

- A plugin's `process` permission can list the programs it may start, such as `["bin/helper-*", "ffmpeg"]`, and it can't start any other, even once you've allowed it. Installing or allowing such a plugin names those programs. `true` still means any program.
- Updating a plugin asks again when the new version wants to start a program the old one didn't.

## [0.1.6] - 2026-11-06

### Fixed

- Signing in from Settings opens the sign-in dialog, and a plugin's sign-in page, over the Settings window instead of behind it, over the main window.
- Settings no longer offers Sign In for a plugin you haven't switched to yet that's already signed in.

## [0.1.5] - 2026-11-06

### Added

- Install plugins from a `mygo-music://install-plugin?repo=owner/repo` link. It opens Settings > Plugins and asks before anything is installed.
- Settings > Plugins has a + menu to install from GitHub, a folder or a zip, or to show the plugins folder. Each plugin's ⋯ menu shows its folder or removes the plugin, which moves it to the Trash after asking.
- Songs with no cover, or whose cover failed to load, show a note cover in Now Playing.

### Changed

- Installing from GitHub takes any GitHub page address or `git@` address, not just the repository's root.
- A plugin's update error shows next to that plugin.
- Primary buttons and settings use the app's accent colour.

## [0.1.4] - 2026-11-06

### Added

- The next song is fetched ahead of time, so it starts right away when its turn comes.
- You can seek in a song that's still downloading. Seeking past what has arrived shows that the song is loading instead of going quiet.
- Plugins can sign in on a web page the app shows (`host.webSignIn`), for services whose website is the only way in.
- Install plugins from a folder or a zip on this computer.

### Fixed

- A sign-in that fails straight away no longer makes the dialog flash and jump.
- The daily card's section keeps a gap above the cards below it.

## [0.1.3] - 2026-11-06

### Fixed

- The daily card's grooves ripple more slowly, so the GPU stays mostly idle on Home while its songs play.

## [0.1.2] - 2026-11-06

### Added

- Now Playing grows out of the player bar's cover, and you can pull it down to close it. With reduced motion turned on, it fades in place.
- The search field has a clear button, and its recent searches popup matches the macOS search menu.

### Fixed

- The window no longer shakes while it's dragged.
- Clicks anywhere on the search field reach it, including the icon and the edges.
- Now Playing's bars fade as it closes instead of showing over the player bar.
- The wall's cover stays in place as it flies out of the player bar.
- The sidebar's dropdowns open and close at once.

### Changed

- The hairline between the sidebar and the page is gone.

## [0.1.1] - 2026-11-06

### Added

- A website with English and Chinese download pages.

## [0.1.0] - 2026-11-06

The first release: a native music player that plays your local files and gets everything else from plugins.

[0.1.26]: https://github.com/egoist/mygo-music/compare/v0.1.25...v0.1.26
[0.1.25]: https://github.com/egoist/mygo-music/compare/v0.1.24...v0.1.25
[0.1.24]: https://github.com/egoist/mygo-music/compare/v0.1.23...v0.1.24
[0.1.23]: https://github.com/egoist/mygo-music/compare/v0.1.22...v0.1.23
[0.1.22]: https://github.com/egoist/mygo-music/compare/v0.1.21...v0.1.22
[0.1.21]: https://github.com/egoist/mygo-music/compare/v0.1.20...v0.1.21
[0.1.20]: https://github.com/egoist/mygo-music/compare/v0.1.19...v0.1.20
[0.1.19]: https://github.com/egoist/mygo-music/compare/v0.1.18...v0.1.19
[0.1.18]: https://github.com/egoist/mygo-music/compare/v0.1.17...v0.1.18
[0.1.17]: https://github.com/egoist/mygo-music/compare/v0.1.16...v0.1.17
[0.1.16]: https://github.com/egoist/mygo-music/compare/v0.1.15...v0.1.16
[0.1.15]: https://github.com/egoist/mygo-music/compare/v0.1.14...v0.1.15
[0.1.14]: https://github.com/egoist/mygo-music/compare/v0.1.13...v0.1.14
[0.1.13]: https://github.com/egoist/mygo-music/compare/v0.1.12...v0.1.13
[0.1.12]: https://github.com/egoist/mygo-music/compare/v0.1.11...v0.1.12
[0.1.11]: https://github.com/egoist/mygo-music/compare/v0.1.10...v0.1.11
[0.1.10]: https://github.com/egoist/mygo-music/compare/v0.1.9...v0.1.10
[0.1.9]: https://github.com/egoist/mygo-music/compare/v0.1.8...v0.1.9
[0.1.8]: https://github.com/egoist/mygo-music/compare/v0.1.7...v0.1.8
[0.1.7]: https://github.com/egoist/mygo-music/compare/v0.1.6...v0.1.7
[0.1.6]: https://github.com/egoist/mygo-music/compare/v0.1.5...v0.1.6
[0.1.5]: https://github.com/egoist/mygo-music/compare/v0.1.4...v0.1.5
[0.1.4]: https://github.com/egoist/mygo-music/compare/v0.1.3...v0.1.4
[0.1.3]: https://github.com/egoist/mygo-music/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/egoist/mygo-music/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/egoist/mygo-music/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/egoist/mygo-music/releases/tag/v0.1.0
