# 山海 Web 0.1.6：桌面对照与实测边界

这是持续补齐的开发候选，不把“有接口/有按钮”写成“接近全部桌面能力已验收”。没有信息源编译或默认打包进应用。生产仍0.1.2；候选不自动部署。0.1.5及更早证据原样保留，新增验证在对应版本报告中。

| 桌面功能 | NAS 实现与复用 | 已观测验证 / 缺口 |
|---|---|---|
| 安装为 NAS 应用 | v1 manifest、原生 Go 后台、嵌入式 Web UI | Go 宿主已安装、启停、升级；两架构构建；Intel NAS 真执行 |
| 应用认证与用户隔离 | 宿主每次真实 /api/me 复验、opaque sandbox、短时 app/user grant | 匿名/伪身份拒绝；父 NAS DOM/storage 隔离；Bob 资料库与媒体句柄隔离 |
| 子路径静态资源 | 所有 JS/CSS/API/media 相对当前 grant 入口 | HTML/CSS/JS MIME、Origin:null CORS、严格 grant CSP 实测 |
| 信息源首页/目录/搜索/分页 | internal/music.Source + internal/plugin，真实 JS VM | 外部契约插件搜索/非连续游标与本地搜索已测；未以真实远程站账号验收 |
| 插件 ZIP 安装/权限确认 | 复用 plugin.Open/Pending/Load/Discover | 实装、错误权限摘要拒绝、源码升级和移除重装；不删除独立 host.storage |
| 插件社区/GitHub 更新 | 复用 plugin.Community/FetchContext，社区搜索/分页/重试、GitHub与ZIP入口 | 0.1.3–0.1.5真Intel MacBook直接抓取安装Soda/Ximalaya；公开首页/搜索/详情实测；同origin官方ZIP升级保DATA。社区502保留，未伪报每次网络可达 |
| 插件本地名称与顺序 | 复用 desktop pluginprefs，稳定插件id | 0.1.5真Intel重启后保留；空名恢复原名，不复制桌面账号 |
| 首页栏目显隐/排序 | 0.1.6复用 desktop discoveryprefs；首页及插件中心均可编辑 | 真实ZIP/JS VM、IAB：关闭One仅Two、重启保留、恢复默认、取消不写、Two/One重排；全关无栏目和img。真Intel同包实际Ximalaya六栏目显隐/排序、全关无imageURL/句柄、重启同SHA已验。关闭独立路由无调用/新封面grant；旧home整体加载不可拆其内部子栏目 |
| 插件账号/设置/QR/取消 | 复用隔离 host.storage、SignInPrompt/CancelSignIn，尝试ID取消与迟到响应抑制 | 契约账户/设置持久化、0.1.5 IAB取消后后端canceled；真实Soda liked409需登录，不是远程平台登录成功 |
| 本地音频 | internal/local.Source 扫描/索引/播放 | 原创 CC0 WAV 上传→索引→浏览器解码播放已测 |
| NAS 文件夹 | 仅管理员显式 --media-root，只读根、os.Root 打开 | 默认不授权 NAS 磁盘；不是自动继承 OpenList 文件 ACL |
| 本地收藏/歌单/历史 | 复用 internal/local 持久化 | 原生行为测试/真实进程重启；网页资料库收藏与历史实测 |
| 融合歌单 | 复用 internal/fusion.Edit/Validate | 网页新建、保存、重新打开与用户隔离已测；跨设备加密同步未接 |
| 队列/模式/音量/音质/位置 | 用户原子 state.json + HTMLMediaElement | 队列与偏好落盘、刷新后暂停恢复、真实时间轴与拖动已测 |
| 音频媒体与 Range | 用户不透明媒体句柄、同源宿主透传 | 24秒音频真实解码；拖到14.4秒；Range4096-8191/1058444逐字节一致；HEAD/206/跨用户404 |
| 受保护封面/视频头 | 复用 plugin.HeadersFor，不向网页回传上游头 | 原生专项测试；真实远程受保护图片/视频未请求 |
| HLS 清单与媒体权限 | 清单 URI 重写为句柄，逐跳权限/DNS固定IP，跨CDN不带原站头 | 清单/请求头逻辑回归通过；未做真实浏览器 HLS/DASH 端到端验收 |
| 歌词/字幕 | 复用 internal/lyrics.FromSource | LRC→毫秒时间轴测试通过；页面同步滚动/点击定位已接，真实平台字幕未验收 |
| 作者/专辑/源内歌单编辑 | music.Source 与可选 Pager | 接口/网页已接；本地歌单行为已测，真实平台写操作未执行 |
| 评论/关注/专辑收藏/播客/电台 | 按真实 Can 能力显示并调用现有 Source | 已接通用接口与 UI；没有用假内容冒充远程业务验收 |
| 音视频共时钟 | 音频主时钟、静音视频同步、全屏/画中画 | UI已接；分离流、编码器兼容、真实视频与多画质未验收 |
| PlaybackRemote 设备 | 通用远程 RPC、队列索引映射与设备选择 | 0.1.5独立IAB合同来源暂停/恢复/54秒定位/40音量/第二首from1/设备二选中；不是外部真实设备成功 |
| Dock/托盘/刘海/独立窗口 | 页面播放栏、Media Session、全屏/画中画替代 | 非原生等价；系统级媒体交互未独立验收 |
| 原生网页登录抓 Cookie | 不把宿主 OpenList token 注入应用、不伪造跨源 Cookie | 不支持等价网页登录；需要后续用户授权流程设计 |
| BT/VLC/语音模型 | v1 不带原生引擎，拒绝 process/torrent 插件 | 明确未实现，不假装安装后可用；不静默塞入平台/引擎业务 |
| 节点绑定/加密同步/设备备份/桌面 MCP | 现有协议保留在原仓库代码 | 尚未接入 Web；不宣称桌面全功能完成 |

当前限制还包括：64 个活动用户/实例、单音频上传128 MiB、插件ZIP上传64 MiB、同用户媒体句柄最多2048个/6小时；宿主grant1小时或服务重启后需重新从NAS打开。原生二进制由管理员信任安装，并非操作系统级沙箱。

## 下一步仍缺

继续逐项补列表详情、音质和字幕交互并验真实平台播放；原生Cookie桥接、BT/VLC、节点同步/备份/MCP仍有缺口。山海不管理NAS环境、OpenList角色、系统代理或部署；通用显式应用出站代理尚未实现，不能声称注入环境变量已生效。
