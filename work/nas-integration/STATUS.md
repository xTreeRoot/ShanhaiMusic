# 当前：NAS 0.1.22 已公开发布，按用户最终范围收尾完成

- 发布：https://github.com/xTreeRoot/ShanhaiMusic/releases/tag/mb-nas-v0.1.22；两架构沿用原冻结包，未重构、重打或再次部署生产。
- GitHub服务端完整资产SHA一致，两大包首末各64KiB真实Range206逐字相同；3个清单附件完整下载一致，公网公开清单200原字节一致。整包回下载中断及公网GitHub页面/HEAD超时保留，不写成全下载成功。
- 7个维护插件正式发布仍在，YouTube按用户要求暂不发布。真实网页登录与门户完整本人认证保持未验边界，用户明确接受，不再当阻碍继续空转。
- 四端Latest仍mb-release-2026.12.05，中英文官网下载各4端链接同合集；没有替换其他端更新源。
- 同四角色重开；原副本BASELINE信息头0/拖拽0 → MODIFIED2/1 → ROLLBACK0/0及原hash恢复的证据不变，未进行live DATA回退。
- 详情：publication-0.1.22/publication-result.json、DELIVERY-0.1.22.json。原失败历史与认证限制保留，不宣称所有功能/媒体/架构重新全验。

---

# 当前：正式 NAS 已升级 0.1.22，选定界面与排序已交付

- 专辑/歌单统一信息头、真实元数据、播放/收藏操作区；插件、首页栏目、侧栏歌单拖拽已补齐。无宣传副标题或教程。
- 同完整Intel包235静态/数据保持与Codex实际鼠标整卡排序刷新通过；专辑/歌单/音频和侧栏/栏目实测独立保留。
- 正式NAS已安装022及最小附件模块接线，旧012回退包保留，原生产账号存储/代码保留；HLS、Sync、宿主Go和既有配置未替换。首次启动只新增sourceContexts与派生初始化文件，原state字段语义相同。
- 公网235静态/认证/匿名401通过；独立Codex公网直接scope页面022/插件管理/console[]通过。门户新登录→应用中心→真实iframe本轮未重跑：没有当前NAS密码，不注入token或要求用户操作。
- 8个通用插件代码/包已验证，7个正式推送发布并下载核SHA；YouTube原许可证未确认，候选未发。
- 真人网页认证闭环未证明，QR和合成Cookie不是替代；用户不在且无平台认证资料，不虚报。原真实视频error4仍独立保留，不扩展未选工作。
- 同四角色副本 baseline502/信息头0/拖拽0 → modified200/2/1 → rollback502/0/0 → reapply200/2/1；原hash恢复、patch重建通过。错字节copy回退拒绝exit4且不改任何字节。

详情：DELIVERY-0.1.22.json，生产回退路径在closeout-0.1.22-production.json；不是“所有功能/所有平台都已通过”。

---
# 0.1.20 桌面式歌曲列表与完整原生包（未部署生产）

- 对照真实main97dfab5的trackRow/artistLinks/canLike：54px歌曲行、当前曲目高亮、宽屏专辑列、作者/专辑直接导航、不可用曲目只禁用播放；移除常驻“+”，加入队列和本地收藏仍在歌曲菜单。没有新增教程横幅、副标题或操作说明。
- 行内心形现在是来源自己的喜欢/取消喜欢，不冒充本地收藏。按实际来源批量读isLiked，显式点击前复验，携带既有context；单集走likeEpisode，未声明能力不调用，未知状态不盲写。菜单/播放栏同步、迟到读写与换账号/换页隔离；本地收藏返回只合并favorites，不拿旧响应倒退队列。无来源喜欢能力时保留明确的资料库星标。
- Codex实际opaque自有ZIP/JS/WAV：喜欢不启动播放且本地收藏0；歌曲7.14645s ready4、当前行高亮；作者/专辑跳转不移动暂停位置，专辑页隐藏重复专辑列；菜单加入队列12→13，整页刷新恢复13/7.201753s暂停ready4；宽屏行54px，390px内层374/scroll374，console=[]。初次ARIA继承禁用问题已真修再验，旧失败保留。
- 两架构020完整包已按原预算线构建，330SOURCE对af9fd5d、578/572payload及573/567native全SHA；runtime逐项同已验证旧包、流式0镜像，不删引擎。ARM完整包真运行喜欢/WAV11.14364s ready4，刷新11.188163s暂停/喜欢true/当前true/console空；原生引擎本轮未重复执行。
- Intel原18796同包018→020：四阶段全部账号storage/state精确相同，232静态SHA/MIME/CORS通过、health200/匿名401，previous018保留；只后端/static/持久数据保持，不冒充Intel新列表UI验收。生产没动，真实DATA不清理。
- 最终30组前端×5=150、完整CGO0 Go、插件、MyGo vet、8个真实四合一ZIP安装/JS/隔离/重启各5轮通过。8份插件包和源码HEAD又逐SHA/状态回读，本轮未推送或重发布插件仓库，不宣称所有公开社区插件/四端真机都通过。
- 同四角色实际同输入：来源喜欢/作者链接/专辑链接false3、不可用误播放1 → 修改true3/0 → 副本回退false3/1 → 重应用true3/0，exit0、原源码SHA恢复、累计patch逐字重建，未live回退。015/013及018ARM/019旧失败不改绿。
- 空间曾仅351MB，外部状态恢复到11GiB后才封包，未把这归因自己的清理。新增完整包345230152B；自有展开395224262B及自有Go DATA已精确清理，必要包/回退/证据/真人DATA保留。

清单DELIVERY-0.1.20.json。全目标仍active：继续实际Intel界面及详情页/资料库整体对齐；真实HTML登录、会员DRM及未覆盖设备/社区插件不冒充已完成。018ARM未补发、019未虚构已安装，当前由完整020包承接，不覆盖旧冻结文件。

---

# 0.1.19 视频能力与迟到请求修复（源码候选，未封原生包/未部署生产）

- 对照桌面 canMV：只有当前有效来源声明video才显示MV入口，排除远程播放、不可用曲目与资源文件；无曲目和纯音频不再露空按钮或请求未声明能力。来源停用/代际变化会关闭旧画面，销毁后迟到的视频请求不能重新挂载；准备中重复点击只发一次请求。
- 全屏/画中画按真实浏览器API与policy开关显示，等视频metadata就绪才可点；失败仍有原生错误反馈。不放宽宿主sandbox/allow/CSP，不把Node API调用替身当真实原生呈现已验。
- 实际Codex opaque Go+独立ZIP/JS/24秒自有WAV：播放6.187995s ready4、视频入口隐藏/禁用，刷新后6.252861s暂停ready4仍隐藏，console=[]；未访问18796或真人账号。这是源码联编页面，不是冻结安装包。
- 29组前端各5轮=145次通过，最终串行全Go/插件/MyGo vet通过，独立ARM程序真构建且--version0.1.19。中途一次全Go因磁盘低于备份512MiB保留线失败，原exit1/字面错误完整保留；结束本任务并发probe、仅白名单旧索引清理后原命令串行通过，没有降低安全线。
- 同四角色同输入：音频MV入口true/误请求1/销毁后挂载true → 修改false/0/false → 副本回退true/1/true → 重应用false/0/false；均exit0、原SHA恢复、累计patch逐字重建，无live回退。
- 019尚无完整原生包，018 ARM完整包也仍待磁盘预算；018 Intel同包232静态/持久化通过保持独立范围。成功独立probe22591074B及自有UI DATA已清；旧索引逻辑67343932B、实测物理仅2457600B。当前仍不足1GiB，保留必要冻结包/失败/真人DATA，不再盲目开大型构建。

清单 DELIVERY-0.1.19-source.json；原018两端不同验收范围及015/013历史失败均保留。真实HTML平台登录、会员DRM与四端真机不冒充完成。

---

# 0.1.18 播放栏已补齐本轮差距，ARM 完整包仍待磁盘预算（未部署生产）

- source ed97d135：当前曲目来源喜欢/取消喜欢、歌曲菜单、歌词/队列、静音恢复；单集走既有 likeEpisode，来源喜欢与本地收藏分开。来源/账号代际变化和迟到请求不能污染当前歌曲；音量保存只合并音量字段，不再拿旧响应倒退队列。
- 最终 ARM 独立编译程序在 Codex opaque IAB：自有24秒WAV ready4，Space喜欢不误暂停，菜单取消立即同步心形，本地收藏仍0；70→0→70与整页刷新静音恢复；队列、设置Cmd+F和390px窄屏实际通过，console=[]。这是独立程序，不是ARM完整安装包，也未读回扬声器听感或浏览器数字音量。
- Intel完整包 b1f3965e…/179739383B，330 SOURCE/578 payload/573 native逐SHA；原18796同包四阶段真人storage/state不变，232静态SHA/MIME/CORS全过、health200/匿名401，previous017保留。此范围不含Intel喜欢/静音UI写操作，不动生产。
- ARM完整封包被原预算线拒绝：可用809758720B，小于847249408B要求，exit1；没有stage/archive，不改安全线、不删引擎、不拿独立程序冒充完整包。具体日志保留在DELIVERY-0.1.18.json。
- 前端28组×5=140次、完整Go、插件、MyGo vet、context race5轮、8个四合一ZIP实际安装/JS/隔离/重启5轮全过。初次断言、DOM夹具错误、源UI红底红字与ARM打包失败均保留，不抹掉015 MIME失败和013 state偏差。
- 同四角色本轮再次真跑：BASELINE三按钮false、旧音量响应倒退true、context400 → MODIFIED三按钮true/倒退false/context200 → 副本ROLLBACK恢复false/true/400 → REAPPLY true/false/200。均exit0，原源码SHA恢复、累计patch逐字重建，未live回退。
- 新增Intel包约171.4MiB；自有独立exe清理40348084B，旧测试访问索引逻辑266172737B，物理回收不能按两者相加。保留冻结包、必要历史、同四角色与真人DATA，当前可用不足1GiB。下一轮只做有预算的源码/小测试，不问用户扫码、不改NAS环境。

当前清单：DELIVERY-0.1.18.json。下一明确审计：video-toggle 对无video能力音频来源仍露入口，以及实际全屏/PiP支持边界；018冻结不覆盖，后续修改另开未冻结候选。真实HTML登录、会员DRM、四端真机与系统剪贴板最终读回仍未证明。

---

# 0.1.17 两架构冻结与设置 UI 验收完成（未部署生产）

- source931fdb9，329编译/嵌入输入逐SHA匹配；两个完整原生包每项载荷核验，native567/573项逐SHA同016，流式复用未删减引擎、没有额外runtime镜像。
- ARM冻结exe/嵌入UI在Codex opaque实际分类、搜索、深色保存和整页刷新；390/374内层scroll374，设置342/scroll342，console=[]。本轮只提取主exe做UI，不冒充重新执行浏览器/BT/VLC原生功能。
- Intel原18796同完整包运行：四阶段所有账号storage/state精确同，231静态SHA/MIME/CORS全过，health200/匿名401，previous016完整保留；生产指纹相同，不是Intel UI验收。原真人DATA未复制/清除。
- 8个真实四合一ZIP安装/JS执行/空账号/设置与storage隔离/Server重启各5轮又过；16种移动bootstrap旧证据独立保留，不夸大四端设备/会员全部可用。
- 原同四角色复开：false/false/false→true/true/true→副本rollback false/false/false→reapply true/true/true，exit0、原hash恢复、patch精确重建。旧015 MIME失败/013 state偏差及本轮初次测试错误原样保留。
- 本轮新增017安装包345235502B，自有016/017解包叶子清理417782544B；原始包与必要失败留存，当前可用不足1GiB，不无预算下载/复制大型runtime。清单 DELIVERY-0.1.17.json。
- 下一明确差距已对照真实桌面源码记录在 playback-bar-next-gap.json：播放栏的来源喜欢、当前歌曲菜单和可恢复静音。真实平台HTML登录/VIP/四端真机等未验边界不抹掉，不问睡觉用户或替他做未授权平台操作。

---

# 0.1.17 设置页桌面化（源码已验，冻结包验收进行中）

- 对照桌面 main97dfab5 的 settingsSections/settingsNavItem/settingsSearch；该仓库没有 master 分支，使用真实 main，不猜一个不存在的分支。NAS 保持原 nas 工作区，不切换或创建 worktree。
- 改 settingsView/settingsShell 为分类侧栏、即时搜索及独立深浅外观。通用/播放/插件/服务/备份/网络/本地文件全部保留；仅加载当前页，打开通用不请求节点、代理、目录或插件账号。不添加副标题、教程横幅或无意义说明。
- 设置 API 沿用现有 operation=settings，新增 settings.appearance；不新增环境/role/代理协议。保存外观不以返回快照覆盖正在变化的播放队列。失败回退控件、迟到分类响应、搜索清除/无结果、明确重试有实际模块测试。
- 27组前端行为各5轮（135次）全部通过；全量CGO0 Go、插件、MyGo vet、appearance race通过。初次全Go把本轮松散baseline/server.go误当新包失败已保留；改成逐SHA归档并精确清掉自己的松散备份后原入口通过。新Node脚本曾用了Node18没有的import.meta.dirname，已按fileURLToPath修，原失败保留。
- Codex IAB opaque实际切深色→浅色→整页重载仍light；搜索备份/无结果/清除回网络，390px外层、374px内层scrollWidth相同，342px设置区无溢出，console=[]。只用自有合成DATA，没有访问18796真人账号或生产；本轮不宣称真实平台HTML登录/VIP/四端真机已通过。
- 同四角色真实DOM同输入：分类false/搜索false/外观false→true/true/true→副本回退false/false/false→重应用true/true/true，原字节SHA恢复、累计patch精确重建，未live回退。
- 冻结016现已完成：两架构完整包与native逐SHA精确；ARM同包实际JPX四色PDF显示，确实GET openjpeg_nowasm_fallback.js JS MIME200；Intel全230资产SHA/MIME/CORS与HEIF两方向真worker通过。015原两项MIME失败及013旧state偏差不覆盖。016无生产部署。

---

# 0.1.16 源码修复：通用 .js MIME，016 完整冻结与真实 JPX 解码仍待完成

Server.static 现在对 .mjs 和 .js 一致返回 text/javascript;charset=utf-8，不靠嗅探。两份真实 PDF fallback 原字节 GET/HEAD/JS MIME/nosniff/匿名401各5轮通过，官方196文件校验补齐.js检查，未改vendor/CSP/sandbox。015失败源于旧测试只覆盖.mjs，原失败与冻结包不覆盖、不改绿。

同一真实HTTP输入两资产 MIME：text/plain→text/javascript→副本回退text/plain→reapplytext/javascript，全部exit0、原hash恢复、累计patch重建精确。全Go、三包race、插件和vet通过；两NAS架构编译，arm64实际--version0.1.16。自有1654B JPEG2000/JPXDecode四色PDF已生成并独立PIL解码逐像素同源，受保护附件HTTP5轮通过；尚未证明其浏览器备用解码成功，下一步必须实际渲染验证，不拿静态header代替。

015 peer Intel HEIF两个同包worker已通过320×180/180×320并正式交回，private root/账号DATA/forward保留，原整体015验收仍false（两项MIME），不外推成全部PDF通过。当前016尚未封包或生产部署。清单DELIVERY-0.1.16-mime-source.json，冻结015失败仍见DELIVERY-0.1.15-frozen.json。

---

# 0.1.15 完整冻结验收：发现两个脚本 MIME 缺陷，未通过整体验收

两架构真实包已冻结，328项编译/嵌入源码及全部payload SHA核完，567/573 native载荷逐SHA同014。空间不足经仅本项目旧Go测试访问索引定向清理解决，编译依赖/正式日志/原包/真人DATA未删。真实arm64冻结exe+完整runtime在opaque IAB渲染PDF两页、EPUB内链到山路、HEIF180×320；父确认真实保存735B原HEIF而非PNG，独立SHA同原件；PDFfake-worker警告保留。临时展开395MB、probe/DATA/PID均清。

Intel原实例015 peer测完230嵌入资源，jbig2_nowasm_fallback.js与openjpeg_nowasm_fallback.js实际200但text/plain，来源是通用静态服务仅认.mjs。这是真缺陷，旧Go vendor测试只检查.mjs故未覆盖。015保留冻结包与失败，overallAcceptancePassed=false；下一步修通用.js MIME并出016，绝不覆盖015或把普通PDF成功当所有codec通过。IntelHEIF等细分后端结果待正式交接，不部署生产。清单DELIVERY-0.1.15-frozen.json。

---

# 0.1.15 附件原件保存已真实落盘（源码候选，未封包）

- 没把预览冒充保存：同来源顶层可保存，普通iframe可保存，opaque iframe直接链接和blob失败；保留所有旧失败。修法是原文件能力的 `/download` 专用叶子及受限父层委托，绝不拆sandbox/CSP，也不父层fetch或搬文件字节。
- 山海 `createAttachmentSave` 绑定真实父窗口/来源与单次请求ID，握手后才呈现操作；取消、超时、离页、旧页面和迟到结果均有实际模块行为测试。旧宿主或独立运行保留原生链接；requested不是saved。父层冻结0489791/4ce4f350…，默认真实DOM确认+原生anchor，仍opaque sandbox/autoplay/no-referrer；不声称能清浏览器内部历史。
- 实际Go/外部ZIP/JS授权原文件→Codex IAB opaque `_session`→点保存→父“下载文件”确认→点下载→原生下载事件→Downloads(1).txt，62B SHA c62567c413bc7fc19cd920fa1dd5bf475e7f6eba474cce57bf1b98eaf391e60a逐字一致。scoped顶层(2)、无_session顶层(3)也各真实保存同原件。取消/离开pending分别仅按1800/1600ms窗口无事件记账，不当永久保证。当前这些运行console错误/警告为空，旧对照MutationObserver错误保留。
- 三态同命令真实ZIP/JS/GET：ATTACHMENT_DOWNLOAD_HTTP=404→200→rollback404→reapply200；原hash恢复、累计native补丁逐字重建。后台还验HEAD/Range、user404/anon401、普通stream404/乱后缀404/停用403。
- 所需33组行为最终通过（27前端各5轮、Go资源5轮、全Go/插件/vet/8维护ZIP5轮、完整race二进制三包）。不把原始矩阵涂绿：旧资源测试期望未加/download真实失败，按新契约修正后5轮通过；常规race驱动因磁盘512MiB保护失败，安全线未改，分离编译与执行同一完整race测试已过；首次执行目录错误保留并按包目录修正。
- 两架构NAS主程序实际编译，arm64 --help运行；不是015冻结包/Intel真机新功能验收。唯一自有2个Go probe均停、DATA与端口清理；3个旧中间binary和2个旧pristine副本共103,983,592B清理（被归档逐字替代或已成功淘汰），原包/日志/失败/真实账号DATA/旧native实例全保留。没有18796/NAS环境/生产操作。
- 交付清单 DELIVERY-0.1.15-attachment-save.json；真实落盘与peer互验在 private/save015/broker-iab-actual-save.json 和宿主download-interop/implementation-v1/PEER-IAB-ACCEPTANCE.json。015待冻结同包验收；Intel HEIF实际执行、真实平台HTML登录/VIP/系统剪贴板最终读回/四端全量等边界不抹掉。以下是此前历史阶段，不把旧未完成项当最新结果。

---

# 0.1.15 HEIC/HEIF 阅读替代已实测（源码候选，未封包）

- 对照桌面ResourcePreviewPath→Shell.OpenPath，复用同一授权文件，macOS ImageIO+已有purego转主图PNG。stdin只收字节，不收路径/URL/账号；当前用户子进程不是OS sandbox，不打开其他桌面应用、不装解码库、不做NAS环境工程。原件下载不被PNG替换。
- 32MiB输入/64M源像素/最长边16384，应用方向并缩至最长2560/输出32MiB，单服务1项/10秒，取消或服务关闭杀worker。原图与转换结果不另写DATA；Linux无对应系统解码器时保留原件附件，不冒充支持。
- 自有色块HEIC621B→PNG320×180、orientation6 HEIC735B→180×320，实际2600×1300→2560×1280；四角颜色容差20证明方向非只看尺寸。真实ZIP/JS/授权HTTP原件逐字、PNG/Range206、anon401/subject404/坏包与伪类型422/大图413/停用403；5轮实际观察live子PID→cancel→PID消失/slot释放。
- 当前源码Codex opaque _session实际解码，desktop图片/对话框中心均632、504/scroll504；390外层/374内层无溢出、496/scroll496且关闭可见，console=[]。先版图片靠左的大块空白保留截图，已修居中，没加副标题或操作说明。
- 首次MyGo vet抓两处native uintptr→unsafe.Pointer，exit1原日志保留；改为注册C memcpy复制进Go拥有的内存后完整32组通过、26前端各5轮、Go资源5轮、全量Go/插件/vet/race/8实际ZIP5轮。两架构原生主程序编译成功，当前arm64实际CLI worker PNG被独立PIL解码；Intel只有Mach-O编译，不冒充真机执行。
- 原四角色HEIF_PREVIEW=false→true→rollbackfalse→reapplytrue、源hash和累计patch重建过；3自有probe和两CLI探测二进制已清。015未封包、014/真实账号DATA/18796/生产完全未动。LivePhoto/序列/深度/HDR编辑/原尺寸编辑不宣称等价；附件最终保存仍未证。清单DELIVERY-0.1.15-heif.json。

---

# 0.1.15 EPUB 阅读已实测（源码候选，未封包）

- 沿用授权资源文件能力，补 EPUB2 NCX / EPUB3 nav、spine 阅读顺序、非线性章节、书内跳转、位图、UTF8/16、字号与最近16本书的阅读位置；不内置信息源、不新增插件接口、不写浏览器存储。
- ZIP/XML/章节/图片大小、深度、项数有界，CRC按读取成员核对；不解压到磁盘、不加载远端、不执行书内脚本/CSS/表单。字体混淆仅忽略不用的字体，DRM明确拒绝；不是完整固定版式/SVG/MathML/多媒体阅读器。
- 实际Codex opaque _session路径：EPUB2/3图320×120、默认跳过附注但可选、内链、字号22px；关闭前后同chapter2/top273，整页重载保留chapter0/font22/top24；脚本书无主动节点/外链/弹窗，DRM和坏ZIP明确错误。窄屏章节框挤成箭头已实际修复，最终158px可读；390外层/374内层无横向溢出、dialog652/scroll652且关闭可见，桌面555/555。旧停止父页poll错误独立保留，非全历史console空白。
- 32组全过，26前端各5轮，完整Go/插件/vet/race/8实际ZIP5轮；EPUB权限、重启偏好、越权/代际撤销、遍历/重复/链接/实体/膨胀/深度/多root等都覆盖。首测试替身className遗漏和首事务报告路由错误保留并修正，没有改安全边界掩盖失败。
- 原四角色同输入EPUB_READER=false→true→rollbackfalse→reapplytrue；源字节hash恢复、累计二进制补丁精确重建，原资源文件旧报告已恢复原字节。两次自有probe的DATA/端口已清；015未封包、014冻结/真实18796/账号/生产/NAS环境未动。交付索引DELIVERY-0.1.15-epub.json。
- 仍缺HEIC替代、附件最终保存落盘；真实HTML平台登录/VIP/系统剪贴板最终读回/四端真机全验等老边界保持，不宣称满血全部完成。

---

# 0.1.15 PDF 阅读替代已实测（源码候选，未封包）

- 原source/id/index和用户/插件/代际/目录权限不变，PDF32MiB以内可在应用读：分页、指定页码、适合宽度/缩放、键盘翻页、只读文本和密码解密。官方PDFjs6.5.438原字节196文件/4,331,195字节，npmSHA512与所有嵌入文件SHA/MIME/auth核验。没有平台内置信息源。
- 实际Codex opaque Go/ZIP/JS：双页Coastline/Mountain真实画布，150%为630×891；自有AES256错误密码拒绝/正确密码读取，脚本URI文档无弹窗/HTML链接，坏文档明确错误。完整_session/自有fixture/子路径下核心/worker和字体仍成功，未放宽CSP/sandbox。
- 首版双重滚动/关闭按钮被挤出已实际复现并修正；最终桌面dialog555/scroll555、关闭可见；390外层/374内层无横向溢出，dialog652/scroll652、画布285×404。键盘回第1页、关闭后画布0。官方main-thread fallback警告保留，不伪造console全空；错误日志为空。
- 31组全过，25前端组各5轮，PDF/资源/会话等Go5轮，全量Go/插件/vet/race/8真实ZIP5轮。关闭事件迟到真实bug有失败复现和修复。PDF非UTF8二进制标记触发的两次原补丁生成失败保留，隔离attributes修正后原字节/累计nativepatch/副本回退真实通过。
- 同四角色PDF_READER=false→true→rollbackfalse→reapplytrue。3自有probe临时DATA与端口均清，冗余官方tar/非压缩查看副本已清；无新NASruntime/015安装包、无真实18796/生产/账号/环境操作。源码与vendor、截图和边界见DELIVERY-0.1.15-pdf.json。
- 仍不是原生PDF全工具等价：32MiB/2000页/16M像素限制，main-thread性能与全部编码未证；附件最终落盘仍未证，不能被PDF阅读成功替代。下一步补EPUB，再处理HEIC和其余完整客户端差距。

---

# 0.1.15来源启动恢复与历史起点（源码候选）

- 对照main97dfab5实际settings.Source/app.activate：现有state.settings.source记住所选可用来源，重新打开进入该来源默认页，不再总回本地空库；停用/移除安全回退。没有保存完整详情URL、grant或账号。
- 来源偏好请求串行且小请求keepalive，旧失败不盖新选择；不覆写播放队列/位置/其他设置。历史从真实恢复页起算，避免第一次返回跳到没访问过的本地页。即时强杀/多窗口最终写入不承诺无损。
- 实际Codex opaque Go/ZIP/JS：选自有来源→资源库→整页重载仍选自有来源并回其默认首页；切本地→返回准确回恢复起点，前进可用。实际媒体请求0/队列0，console=[]。现有认证settingsAPI持久化、Server.Close/New及跨用户隔离5轮通过。29组全过，23前端组各5轮，完整Go/插件/vet/race和8真实ZIP5轮保持。
- 附件新证据分开：真实DOM点击确实GET200送达62字节；缓存已有有界预览为opaque-origin blob后仍等不到保存事件。最终落盘仍未证，不把服务成功当浏览器成功；原超时和旧已停父页poll错误保留。没有放宽sandbox/新API/系统设置。
- 同四角色RESTORED_SOURCE=local→owned→rollbacklocal→reapplyowned；原hash恢复、累计补丁精确重建。3自有probe均停/端口关闭/临时DATA已清，真人18796/生产/环境未访问；015仍未封包。下一步补桌面可打开而Web尚无的PDF/EPUB安全阅读替代，不添加教程/说明横幅。清单DELIVERY-0.1.15-source-selection.json。

---

# 0.1.15非音视频资源文件（源码候选，附件落盘未验完）

- 后台复用ResourceAction inspect/ResourcePreviewPath；仅收source/id/index，不收浏览器路径/URL。完整普通文件限当前用户插件下载根，OpenRoot防符号链接交换越界。每次读取核来源启用和账号/代码代际，HEAD/Range保留，停用/重启撤销。
- 文本1MiB/位图16MiB有界预览；文本仅textContent，位图blob关闭释放；HTML/SVG/PDF/EPUB等只给附件，禁止应用内执行。未完成文件继续显示下载，不冒充已就绪。
- 28组验证全过，22组前端各5轮；Resource/Session/Radio/Browse/Catalog5轮、全量Go/插件/MyGo vet/race和8实际ZIP5轮通过。真实Go ZIP/JS/HTTP文件200、HEAD200、Range206逐字、隔离/越界/代际/大小变化/重启grant过期均过。服务对象重启不冒充新015实际OS进程。
- Codex opaque IAB文本含script仍按原文显示，1×1PNG实际complete/naturalWidth1/naturalHeight1；HTML没有预览操作，console=[]。但两次原生附件保存事件超时，Downloads未找到本轮文件：最终浏览器保存不算通过、不冻结015、不部署生产。原错误与修正均保留。
- 同四角色RESOURCE_FILE_OPEN=false→true→rollbackfalse→reapplytrue，原hash恢复、累计patch重建。自有临时DATA1053076字节移除/51747端口关闭，真人18796/生产/NAS环境完全未访问。当前约1.7GiB，015无新原生包或runtime下载；014两架构、013/012及真人DATA继续保留。清单DELIVERY-0.1.15-source.json。

---

# 0.1.14双架构冻结与资源库同包验收完成（未生产部署）

- 源码f5bb5afa，122输入逐SHA核对提交和工作区；两架构冻结包不覆盖，29项嵌入静态核验。27组回归通过。
- arm64同包自有24秒WAV历史7.224→7.339185秒ready4，暂停7.37326秒整页刷新精确原位paused/ready4。真实维护bittorrent0.2.6独立ZIP的目录创建/改名与进程90424→91127重启保留已过，不拿夹具当真实插件。
- Intel原18796同包实际维护BT插件目录创建→改名→整页刷新→删除本轮空目录已过；原两个平台storage哈希经单次只读SSH核验逐字不变。BT插件留在独立验收DATA；本轮没有外网BT搜索/传输/状态测试。原20项队列暂停，主负责人UI产生的来源上下文和会话状态变动单列归因。
- 原014后端FINAL不改写，013历史state偏差/首次断言失败原样保留。自有18802服务已SIGTERM停止且端口关闭，合成DATA留作复用；真人18796根/DATA/转发不清理，不触生产或NAS环境。
- 同四角色RESOURCE_FOLDER_EDITOR=false→true→rollbackfalse→reapplytrue，原hash恢复、累计patch重建证据保留；新证据只追加VERIFICATION。完整清单DELIVERY-0.1.14.json。
- 两包新增340530328字节、构建stage逻辑806892119字节已清；当前可用约2GiB。下一未冻结015补非音视频文件安全下载/预览；剪贴板最终读回、真实HTML登录/VIP及四端全真机证明仍未完成。

---

# 0.1.14资源库对齐桌面（源码已验证，下一步冻结安装包）

- 复用main97dfab5的资源库和现有ResourceLibraryRequest/resourceAction：发现/文件夹/收藏/下载/历史分栏；目录增删改、资源/所选文件归档和收藏、搜索筛选+非连续游标续页、逐任务暂停/继续/移除/全部暂停、历史移除/清空/撤销和按文件实际队列索引续播。只操作插件独立DATA，不新增平台接口或原生信息源。
- ResourceState和嵌套Downloads返回available，不再把绝对path/savePath/原始fileURL返回网页；插件原值不变，已有资源路径边界不放宽。播放器保存/换曲/离页按现有recordPlayback协议串行记录资源位置；失败相同快照可重试。普通歌曲无额外资源RPC。
- 真实Go ZIP安装器/JS/storage/重启/隔离及路径脱敏count5；真实player初始7.25秒/记录11.5秒/失败12.5秒重试/离开资源捕获count5。27验证组全过，21前端行为各5轮，完整Go/插件/MyGo vet/race、8真实独立ZIP再次离线安装/执行/重启5轮通过。
- 实际Codex opaque IAB自有契约插件：新建/改名/删除/撤销；所选文件收藏；真实自有WAV1秒解码ready4并出现在资源播放历史；最终源码新建后转文件夹、777游标续成2项去重、任务paused→downloading→paused→remove后文件仍在。23次实际downloads读取期间筛选自有/光标2仍聚焦；任务按钮切状态保持焦点，移除后回下载tab；390px外层/374px内层无溢出，console=[]。
- 第一轮标题居中/刷新丢焦点、测试编辑器旧ask假设、受路径沙箱正确拒绝的夹具错误均保留；改夹具和真实UI，不放松安全/测试。任务状态为契约自有模拟，不冒充实际BT网络下载；源文件/JSON证明范围分开。
- 原四角色同输入RESOURCE_FOLDER_EDITOR=false→true→rollbackfalse→reapplytrue，原hash恢复、累计binarypatch重建。固定013/012包、8插件源码/ZIP、真人18796均不动；3自有临时根/端口已清理。非音视频文件浏览器预览/下载等原生替代及少数全局验收缺口仍保留。

---

# 0.1.13双架构冻结交付（未生产部署，非全部功能完成）

- 源码fbfaef5已普通推nas并核远端；两包均121项传递编译/嵌入输入逐SHA与提交/工作区一致，所有payload和manifest复验。复用012原生payload，arm64为567项、Intel573项，未下载新runtime。
- arm64同包自有24sWAV实际播放/暂停，整页重载精确0.054402 paused/ready4；发现/队列/菜单视觉核验。Intel同包原18796真实B站audio90.519795 ready4playing；audio107.074111/video107.0439双ready4、1920x1080；暂停107.143162→整页重载精确恢复→继续124.905796 ready4playing，最后暂停关tab，console=[]。
- Intel升级前至enable后首次app请求前state/storage均原SHA；首次bootstrap后state变化，storage始终原SHA。原失败/FINAL overallAcceptancePassed=false保留。冻结源码与同包自有旧schemafixture证实lazy migration仅新增sourceContexts，但未读取历史真人字段差异，不直接归因该实例；后续IAB写state时序单列。
- 8独立插件四合一ZIP与本地源码提交逐SHA/clean重核，单独归档plugin-four-in-one-delivery.tar.gz，不内置进App、不复制账号。各平台bootstrap/行为与真实四端真机验收严格区分；未push/release，YouTube无上游license不擅自公开。
- 安装包、截图JPEG编码索引、同包UI/迁移/交叉证据、原四角色见DELIVERY-0.1.13.json。截图初始png后缀与实际JPEG不符已显式纠正jpg副本，原引用保留。两本机临时服务已停/测试DATA清理，固定自有DATA与真人18796不清。
- 本轮24组验证过、19前端各5轮；三态7→13→rollback7→reapply13，原字节hash/补丁精确。新包约325MiB，构建staging约769MiB逻辑字节已移除，当前可用空间约2.7GiB；具体见交付disk字段。
- 仍有资源库文件夹/下载控制/历史交互缺口；下一未冻结014按main真实资源库和现有ResourceLibraryRequest补齐。系统剪贴板最终读回、真实HTML网页登录/VIP/四端真机全功能等价仍未证。不问用户、不动生产/NAS环境。

---

# 0.1.13离页检查点与跨页面写入排序（源码验收完成，下一步封包）

- createSessionWriter监听visibilitychange(hidden)/pagehide，使用有界keepalive；普通保存串行，所有写入单调sequence，后端sessionWrite revision拒绝旧页面重夺会话。备份恢复轮换revision。
- 已确认结构的2000曲大队列只发约205B sessionProgress；校验当前index/source/id/device，不可修改队列或偏好。新大队列未确认时仍普通保存，不保证极速强关前落盘；离线/OS强杀也不承诺无损。
- 同输入真实createPlayer：BASELINE HIDDEN_SAVED_POSITION=7 → MODIFIED=13 → 副本ROLLBACK=7 → REAPPLIED=13，原字节hash恢复，累计补丁重建通过。真实HTTP乱序full/progress、新页面接管、30并发、重启与跨用户隔离count5通过。
- Codex opaque iframe自有WAV播放后不pause直接点父页离开：0.127496→保存0.165845；第二次1.34662→1.381822，返回paused/ready4/精确1.381822，console=[]。stateWrites已保留，两次离页写入均200。
- 19组前端各5轮、Session/Radio/Browse/Catalog Go count5、完整Go/插件/MyGo vet/race，24组均exit0。初次测试await gate错误exit13和旧已停端口connection refused原样记账，不冒充首次通过。
- 自有临时DATA388438B已移除、62191监听关闭。真人DATA/18796/生产完全未访问。原四角色路径不变。下一步冻结两架构013，仍保留012回退；系统剪贴板最终读回、真实HTML平台登录/VIP/四端真机完整等价仍未证。

---

# 0.1.13电台恢复与不中断退出（源码候选，未封包）

- 复用Source.StationNext和main实际PlayRadio/AttachRadio/EndRadio语义：保存来源/站点/显示名/opaque账号代际；电台顺序不乱抽，但保留用户随机偏好供下一普通队列使用。恢复原曲和暂停位置，不重新起播首批。
- 临近队尾预取并去重，最多3批过滤不可播/空内容，失败与暂时无内容显式重试。重复点击同电台共享启动、已在播则不重取流；Next等待共享请求，等待时暂停可取消迟到自动播放。换列表/换源/退出/账号失效后旧响应作废。
- 退出电台保留当前音频与进度，只截去未来预取队列；队列与正在播放页均有实际站名/退出控件，不添副标题或教程。portable备份仅移交已加载曲目，不迁移另一用户的电台account context。
- 实际Codex opaque IAB + Go安装器/JS/24秒自有WAV：3首→4首→刷新同站同曲0.198965秒paused/ready4→续到5首。播放中退出时src完全相同，时间0.449509→0.795681/pausedfalse/ready4，队列5→3；再刷新仍3首且无电台续流。实际StationNext共3次；console=[]。
- 17组前端各5轮，真实JS电台/服务重启/隔离/400拒绝原字节/迟到409/备份count5，完整Go/插件/MyGo vet/race全部过。原四角色同输入restoredRadioQueue3→4→rollback3→reapply4，原hash/binarypatch精确恢复。
- 仍未封013两架构包；极速页面卸载未完成保存、系统剪贴板最终读回、真人HTML登录/VIP和四端真机全验仍未证。不触真实账号DATA/18796、生产或NAS环境；自有临时DATA388214字节已清理且端口关闭。
- 入口radio-0.1.13-{browser,final-validation,transaction,cleanup}.json；最新已冻结同包仍012，不用源码测试冒充新安装包交付。

---

# 0.1.13目录令牌续页与滚动交互（源码候选，未封包）

- 按main97dfab5真实browseContinuation：仅单栏目且有内容的详情使用未访问MorePage续页；首页/多栏目更多仍导航，MoreBuiltin绝不冒充下一页。7种栏目内容按桌面身份规则合并去重，空/重复页和令牌循环结束，不添“内容”等假标题。
- 浏览目录滚到底自动读下一页，失败显式重试；队列独立持有Page/Visited并恢复。令牌只交回同一Source，不当浏览器URL打开；按私有用户DATA保存，继承账号/代码revision隔离。4096UTF8字节/令牌、2000已访问、128KiB总量与原2000曲队列限制明确保留。
- 真实Codex opaque IAB + Go安装器/JS/24秒自有WAV：目录队列20→21→整页刷新22，仍暂停在0.21184秒ready4；新第22项实际播放到0.212988秒/ready4再手动暂停。6次直接Browse RPC，8次实际JS调用（多2次首页导航回退root），没有跟回root循环。
- 真实End键触发目录自动追加20→22、末页无更多按钮；首次追加丢焦点到BODY已保留。修正后仍焦于“更多目录20”，再Tab准确到“播放目录21”，不跳回页面头；console=[]。最初坐标scroll未移动inner main的超时也保留，不报通过。
- 新旧16组前端各5轮、真实Browse/Catalog JS/重启/隔离count5、完整Go/插件/MyGo vet/race通过。原四角色同输入restoredBrowseQueue3→4→rollback3→reapply4，原字节hash恢复、累计binarypatch重建通过。
- 仍缺电台future feed跨刷新/重启、极速卸载未完成保存的可靠性；剪贴板最终读回/真实HTML平台登录/VIP/四端真机全验仍按原边界。013只是源码，012冻结包不覆盖；本轮没访问真实账号DATA/18796或生产/NAS环境。两轮自有测试DATA与端口均已清理。
- 入口browse-pages-0.1.13-{browser,final-validation,transaction,focus-fix,cleanup}.json，滚动/焦点前后截图与原四角色均保留。

---

# 0.1.13刷新后的目录续队列与来源代际（源码候选，未封包）

- search/liked/playlist/artist/show保存只读游标source/method/id/query/kind/offset与不透明revision；已加载曲目/固定播放顺序/位置一起保存。恢复时按全部已加载曲目去重，遵守非连续游标；失败保游标并显式重试，不保存Cookie、账号ID、请求头或媒体原地址。
- 每用户/来源revision持久化，真实服务重启不重置；插件升级、启停、移除、设置、登录开始/完成、退出和账号恢复轮换。后端请求执行前/返回后与保存时检查；登录中不接目录续页，迟到旧页409；加载队列保留。备份恢复不带入旧cursor/context。
- 实际Codex opaque IAB + Go安装器 + JS + 自有24秒WAV：首3项→整页刷新精确0.208413秒paused→990游标补第4项→再刷新精确0.1956秒paused→1400游标补第5项；新“雨后”ready4/24秒/歌词-d。真实记录offsets[0,990,1400,0]（末个0为重新建队列后的启停复验）；末页无重复和续页按钮；console=[]。
- 浏览器另发现“停用当前源把插件中心踢回本地首页”；修availableRoute，仅来源目录回退，管理/设置等应用页面保持。复验同停用/启用仍在管理页，3项队列不丢，旧续页不复活。
- 原Go中文检测报错与两处测试同步/注入范围错误保留原日志；没改测试门禁。13组前端各5轮、真实JS生命周期/重启/隔离count5、完整Go/插件/MyGo vet/race通过。原四角色同输入restoredqueue3→4→rollback3→reapply4，原字节hash恢复、累计binarypatch重建通过。
- 仍缺Browse page-token与电台未来feed跨重载；极快卸载页面前未完成HTTP保存不保证无损；剪贴板最终读回/真人HTML登录/独立VIP与四端真机全验仍未证。013只是源码；012冻结包、真实账号DATA/18796、生产与NAS环境完全不动。
- 入口resume-pages-0.1.13-{browser,final-validation,transaction,cleanup}.json。两轮自有临时DATA已验证不存在，回环监听均关闭，失败证据与同四角色保留。

---

# 0.1.13固定随机顺序与独立循环（源码已实测，未封包）

- 对照main97dfab5的Player.PlayOrder/ToggleShuffle/SetRepeat及transport：随机、上一首、播放、下一首、循环独立排列。移除模式下拉框；复用桌面SVG，不新增副标题/横幅/操作提示。
- 固定随机排列覆盖每个队列条目，Previous沿原顺序返回；关随机保留当前媒体/位置；顺序与随机均可独立RepeatOff/All/One，手动切歌不受单曲循环拦截。队列按真实播放顺序显示，重复条目仍按索引区分。
- 分页/加入只追加播放顺序，不重洗历史；移动/移除正确映射。已复现“等下一页时切随机，迟到Next乱跳”的失败，orderEpoch修复后5轮过；电台保持顺序并保留用户随机偏好，换普通列表清旧电台。
- State.order与session.settings.shuffle/repeat同一次原子保存；无效排列/设置400且文件字节不变。真实后端重启、用户隔离、旧mode迁移；真实ZIP按可见顺序导出，跨测试用户恢复当前条目/位置/循环，空队列恢复也可正常保存。
- Codex opaque IAB实际24秒WAV：清晨→夜航→海岸线与可见随机队列一致，Previous回夜航；自动列表循环回清晨/单曲循环不重新取流/关闭循环停24秒；刷新夜航精确0.142868秒paused/ready4，顺序与模式不变；390px六按钮不溢出，console=[]。
- 12组前端各5轮、3项新Go行为count5、完整Go/插件/MyGo vet/race全部exit0。原四角色同输入unique3→4→rollback3→reapply4，原hash/binarypatch精确恢复。报告play-order-0.1.13-{browser,final-validation,transaction}.json。
- 仍缺未来分页游标和电台续流跨整页重载；系统剪贴板最终读回未证；真实网页登录/VIP与四端真机全验仍按原边界。013不是安装包，012仍最新冻结已验；不动真实账号DATA/18796/生产。磁盘不足不下载新runtime、不清他人文件。

---

# 0.1.13队列源码增量（未冻结、未部署）

- 复用桌面main真实分页规则：search/liked/playlist/artist/show捕获来源与参数、非连续nextOffset、去重和最多8次空页跳过；每次点播放创建独立feed。当前页及后续页，不谎称包含未加载前页。
- 队尾预取/等待/显式重试；旧feed与迟到取流撤销，移除当前项后不会复活。串行状态保存；重复对象队列索引不再串位。Now切歌标题/歌词同步，队列封面/作者/时长/更多菜单复用，不添说明文字。
- 真Go安装器+JS+24秒自有WAV的Codex opaque IAB：游标707续3首、Next更新标题歌词、延迟请求真正返回后依旧停止；暂停7.240444秒整页重载原位恢复、不自动播放。390px下无横向溢出；console=[]。
- 全量Go/插件/MyGo vet/race过；6组前端行为各5轮，补充comments能力回归5轮。原四角色同输入true→false→rollback true→reapply false，原hash和binary patch精确还原。
- 仍缺：整页重载后的未来分页游标、固定shuffle顺序/Previous历史及独立repeat-all；系统剪贴板最终读回未证。012仍是最新冻结已验native，013只是源码，真实DATA/18796/生产不动。
- 证据queue-0.1.13-{browser,responsive,final-validation,transaction}.json；初始等待计数超时与CSS过渡帧保留，不删失败历史。

---

# 当前0.1.13源码候选：歌曲菜单补齐，复制读回尚未验收

- 对照main实际`internal/app/ui_songmenu.go`补齐复制歌名/歌名和歌手/公开链接、按真实来源Can+元数据显示评论/歌手/专辑/播客；右键与Shift+F10复用更多菜单，不增加副标题、说明横幅或教程。实际opaque IAB导航/无能力隐藏/不启动播放通过。
- 修复button微任务延后用户激活、modal外临时复制框inert、异步复制返回误关后来弹窗；clipboard modern/fallback/拒绝/选择恢复及过期结果count5通过。
- 剪贴板最终读回仍未证明：无委托nativecopyevent+选择执行；只加标准clipboard-write时真实API Promise resolved，但工具和原生paste仍旧校准值。失败证据完整保留，不报全过，不冻结013包、不部署生产。宿主已有allow=autoplay，未来若最小对齐必须保留它；不加clipboard-read/same-origin、不造新桥接协议。
- 全量Go/插件/MyGo vet/race及前端行为5轮过；同四角色0/true→3/false→rollback0/true→reapply3/false，原字节hash恢复，累计binary patch精确重建。这里计数是菜单控件，不是系统剪贴板成功次数。
- 入口`DELIVERY-0.1.13-source.json`；最新已冻结并同包验收仍0.1.12。真实账号DATA、原18796和生产不动，临时自有测试服务/DATA已清。

---
# 当前：0.1.12 同冻结包 CENC 双架构验收完成，生产不变

- 新增通用授权CENC非分片AAC：纯Go AES-CTR、8/16 IV/clear subsample、16MiB、2准备并发/8内存结果；权限/HTTPS逐跳/跨域头隔离/退出迟到请求撤销。没有平台适配器或密钥推导。
- 完整Go/插件/MyGo vet/race通过；count5、新parser fuzz35,277次与FFmpeg真解码通过。原四角色 `CENC_POLICY=false → true → rollback false → reapply true`，二进制fixture原生Git patch精确重建，副本原SHA恢复。
- 冻结arm64同包实际UI点击→真实公共HTTPS自有加密AAC→生产Transport/decoder→浏览器0.15秒完整ended/ready4/console[]；真实Intel同包独立合成subject prepare/HEAD/GET/Range/隔离/停用撤销及独立PCM逐字比对通过。没有实际平台会员权益/EME/Widevine证明。
- 同冻结arm64的HTML原生runtime另复验真实HTML执行/合成Cookie/promise/900×700JPEG/临时profile删除；没有真人网页登录/凭据迁移。
- 两包114输入与 bfa419976a43e9405f73fa4eb0c19401593cadb5 commit逐SHA相同；xTreeRoot已普通推送nas。真实Intel原18796已012，previous011保留，真实账号storage/state哈希没变，cleanupAllowed=false。
- 入口：DELIVERY-0.1.12.json；cenc-0.1.12-frozen-browser.json；cenc-0.1.12-intel-peer.json；html-0.1.12-frozen-runtime.json。生产/系统/代理/角色均未改，8外部插件此前本地提交与四端兼容包保持。

---
# 当前：0.1.11 已冻结并通过同包Intel复验，生产不变

- 0.1.10已在真实Intel原实例验收：B站同一1212秒视频标准852×480、高1920×1080，音视频ready4连续播放，高画质键盘拖动后恢复；首次队列恢复失败单独保留。
- 发现并复现首次恢复竞态：恢复取流尚未结束时点击播放发出第二次请求，打断第一次。新0.1.11将点击意图绑定现有请求，不再重复取流，保留17秒位置；替换曲目后旧请求不会自动播放新曲，失败后允许显式重试。5轮实际createPlayer行为回归通过，不覆写0.1.10。
- 同输入三态：BASELINE RESTORE_REQUESTS=2 → MODIFIED=1 → ROLLBACK=2 → REAPPLY=1；副本原字节SHA恢复，同四角色重新扩展包含8插件已提交公开源。
- 0.1.11全量Go/插件/MyGo vet/nas+network+plugin race通过；两架构冻结包111输入/manifest逐SHA核对。同Intel原实例升级账号hash四阶段不变、23静态过；Codex IAB新scope立即play，56.97秒原位置恢复到64.48秒ready4真播，1080p音视频78.49/78.36秒ready4，最终暂停、console[]。自有延迟1500ms真实JS fixture总resolveCount=2（初次+恢复，无早点击第3请求）。原首次失败证据保留，不能宣称任何网络失败都解决。
- 8独立插件仓库已本地中文提交且clean，尚未push/release。YouTube原作者许可证仍缺，不发布候选。用户登录数据、原18796活root、production均保留。

---
# 当前：0.1.10 冻结候选，未部署生产

- 沿用 `/Users/xugenyin/file/MB` 的 `nas` 工作区；0.1.9 两份冻结包与真实账号 Intel DATA 保留，不覆盖、不复制 Cookie。
- 新补通用 `webSignInHTML`：只在配置了隔离浏览器的实例声明；UTF-8 ≤256 KiB、相同 HTTPS origin、原插件网络权限；只对首次精确文档 GET 注入。实际同包运行资源执行合成 HTML、Cookie、JPEG 与临时档案清理连续5轮/race通过。汽水实际生成 HTML 215220B，未真人登录，不宣称汽水网页登录已通过。
- 修播放器视频重复 load 和 seek 进行中被音频时钟重设位置。原同输入 `VIDEO_LOADS=2`，修改 `1 METADATA_ARMED=true`；回退恢复2，再应用恢复1。独立 Codex IAB 新冻结 arm64 真 DASH 音视频 ready4、320×180、6.568/6.558秒同时播放，键盘拖动后恢复，画质重载后继续解码；不据此声称真实B站新视频卡顿已解决。
- 维护目录8插件已产出各自单一四端通用ZIP（非内置来源）：QQ、YouTube、汽水、波点、网易云、B站、喜马拉雅、BT。实际NAS Go安装器+JS账号/存储/设置/隔离/重启连续5轮；iOS和Android各8组真实bootstrap+QuickJS合同连续5轮。不是移动端真机/平台登录全验收。
- B站38、网易云63项更新回归通过；其余插件原回归全部通过。YouTube上游与本仓库缺许可证，仓库API license=null、license API404已保留，候选仅用于本机兼容性验收，不擅自补许可证/公开发布。
- CGO0全量Go、插件回归、MyGo vet、HTML/8插件race及Web行为5轮通过；同四角色包含独立插件公开源码，补丁重建、原哈希回退及重新应用完成。
- 两架构0.1.10原生包都真实构建，111编译/嵌入输入、全部manifest文件SHA复核；运行资源复用原已验字节、无新下载。Intel同包原实例升级已过：storage/state四阶段SHA一致、23资产MIME/CORS/SHA、health200/匿名401；Codex IAB同一B站长视频标准852×480/高1920×1080均ready4真播，高档拖动恢复。首次恢复播放无可用源仍保留，不能说启动可靠性全过。
- 还差：真实平台HTML登录闭环、独立VIP/DRM权益、恢复队列首次播放可靠性、真实账号跨设备迁移，以及各移动端实际设备/引擎的同包验收。评论关注未授权，不执行。

当前包：`ui-0.1.10-packages.json`；浏览器：`ui-0.1.10-browser.json`；8插件：`plugin-four-in-one-packages.json` / `plugin-four-in-one-mobile-bootstrap.json`；三态回退：`ui-0.1.8-transaction.json` / `plugin-four-in-one-transaction.json`。

---
以下为0.1.8历史；其中“待Intel”已由0.1.8/0.1.9协作报告补齐，不代表当前状态：

# 山海 Web 0.1.8：桌面界面重构与资料库补齐（未生产部署）

- 工作树 `/Users/xugenyin/file/MB`，`nas`；桌面参考本地 `main`（仓库没有 `master`），只读 `ui_main.go`/`ui_player.go`/`ui_kit.go`。
- 重构中性亮暗配色、232px侧栏、来源tab、搜索建议/键盘选择、前进后退、侧栏平台歌单、底部播放栏、封面歌词播放页、紧凑设置；删除副标题、eyebrow、说明横幅和长操作提示，保留权限审阅/安全确认/真实错误。
- 修复跨来源历史串页、返回后前进栈失效、设置页不显示账号、播放页和设置页默认音质不同；加平台歌单重排/收藏入口。
- 真实补齐fusion关联/取消关联/跨源合并；后台从已安装Source取真实metadata与全部分页，不信任浏览器传回歌单内容；通过既有加密CAS同步。失败/游标不推进/跨用户/重启保留count5与race通过。
- 同输入BASELINE `LINKED=0 MERGED_TRACKS=0` → MODIFIED `LINKED=1 MERGED_TRACKS=2` → ROLLBACK `LINKED=0 MERGED_TRACKS=0` → REAPPLY `1/2`；原哈希恢复，四角色沿用，新增`ROLLBACK.sh --ui-previous COPY`，不碰DATA。
- 0.1.8两架构原生包已构建，111项编译/嵌入输入均与当前源码一致，全部manifest SHA复核；BT/VLC/browser runtime文件与0.1.7逐字一致，不重新下载依赖。
- Codex IAB独立空DATA+原创CC0 fixture实测发现/搜索键盘建议/侧栏歌单/跨来源历史/插件/设置/播放页/队列/关联合并；24秒真实音频ready4，音质切换21.442707秒续播；390px document/player均390，无水平溢出；console error/warn=[]。不是外部真实账号成功证明。
- CGO0全量Go、插件回归、MyGo vet、nas/network/plugin race及5轮Web行为测试通过；实际桌面整包未新构建，磁盘不足6GiB，不降测试要求，不清用户数据。
- Intel0.1.8交叉验收复用原18796独立实例，升级不复制账号、不改生产；结果待协作会话回报。旧0.1.7账号验收DATA仍cleanupAllowed=false。
- 当前不是“满血全部验收”：真实网页登录、会员/DRM权益、真实账号跨设备迁移、未授权评论关注等边界仍保留。没有0.1.8生产部署。

最新清单 `DELIVERY-0.1.8.json`；截图 `ui-0.1.8-screenshots/`；原始命令在同一`VERIFICATION.txt`。

---
以下为0.1.7历史：

# 山海 Web 0.1.7：原生候选与真实两平台验收（未生产部署）

- 工作对象 `/Users/xugenyin/file/MB` / `nas`，HEAD `262daac8939acca8b550494e28e83eea5fdb65af`，0.1.7改动尚未提交。本次没有切分支、新建工作树、修改其他端或宿主环境。
- 两个0.1.7原生包冻结并同包验证：arm64 `230b11e77746eabdc229a474e6b4602295961ddbafc491afa6511a49863961e3`/163078724B；amd64 `58941ebd94b351632bbe402a21250fe0c8f3367fe2598f448ac5dcbec8a5a3ac`/177332911B。107项传递源码/嵌入输入均与当前工作区一致，未覆盖冻结0.1.6/生产0.1.2。
- Intel实际MacBook同一包完成隔离Chrome/合成HttpOnly Cookie promise+取消清理、libVLC Theora/Vorbis→H264/AAC真实转码、真实libtorrent BEP9/BEP3自有WAV完整+Range一致；不以--version代替功能。
- 用户在实际Intel独立DATA重新完成B站和网易云App扫码。没有复制开发机Cookie。两账号经历应用进程53817→56078真实重启仍有效；重启后平台请求前storage字节一致。网易云在线account会更新metadata，代码安装和在线验证已分开记账。
- 外部网易云候选0.1.21补回既有流校验器对应的music.126.net媒体权限、私有歌单创建/改名/删除、显式隔离网页/Cookie登录设置。外部B站候选1.1.5补本人私有收藏夹增删改/加移视频、实际480/720/1080选择、同类网页登录设置。平台逻辑仅在可独立安装ZIP及公开源码副本，不编译/打包进主应用；原两个插件仓库逐字未改。
- Codex IAB从Intel播放网易云209.538503秒MP3/FLAC，seek104.769秒、高音质续播；《句号》实际FLAC235.632381秒、后段196.8116秒正常解码与真实歌词。未凭曲名或成功状态推断VIP权益。
- Codex IAB从Intel播放B站官方6:14分离AV，720p/seek；实际480p853×480→1080p1920×1080续播。另一个真实CC视频91条字幕、中文cue实际画面显示和关闭均确认；只看到textTracks cues0的DOM诊断不作为失败或成功依据。
- 两平台专用私有测试歌单/收藏夹创建→改名→加入→移除→删除逐项HTTP真实读回，并确认原列表ID保持不变；网易云IAB新建/改名/删除另独立真测清理。没有评论、关注、修改原有收藏或订阅。
- 首次网易云媒体403、创建不完整响应、B站名称限制与最终一致性、复制额外Go测试造成全量失败均保留；没有重复创建、不自动重放写操作、只修自有副本。
- 网页应用代理已实现per-user transport和显式UI；本机/私网/NO_PROXY直连，插件权限照旧。NAS YAML/Mihomo/系统代理不归山海管。
- 节点绑定/同步、TLS双设备偏好+融合歌单+本地音频共享、ZIP备份恢复与故障回退已验。用户授权后，真实music节点已从arm64验收库上传395280B密文备份、下载解密审阅、同profile合并恢复；未因重复确认再上传，没有跨设备复制登录。
- 新插件Node网易云63/B站33全过，新行为连续5轮；主仓库CGO0全量Go、npm插件Go、MyGo vet、nas/network/plugin race通过；前端player/plugins/discovery/remote行为通过。第一次全量因自有副本多带外部桌面Go测试失败，已移除四份无须发布副本后原入口通过，原仓库测试未改。
- 同四角色已扩展公开插件源码和新回退模式`--platform-plugins-previous COPY`，原模式全部保留。实际API同输入：网易云403→200→403→200；B站旧无quality/height字段→480p/32→旧字段→480p/32，原源码hash回退恢复。
- 真实账号独立DATA `/tmp/shanhai-017-native-20261205.YQhMAd`交接保留（cleanupAllowed=false），不得按临时缓存清理；本轮没有生产部署。

## 仍未完成，不能宣称满血全部验收

1. 真实平台隔离网页登录完成：真实网站在Intel独立引擎可打开/取消，合成Cookie完成回归通过；用户当前不在，不拿已有扫码Cookie灌入冒充。
2. VIP专属/DRM内容：真实账号完整FLAC及普通B站视频已过；独立会员权益证明、付费专属/EME未测，不绕过平台权限。
3. 真实账号跨设备迁移未执行，继续要求节点签名目录验证；加密资料/融合库/备份不等于账号自动迁移。
4. 写操作按人类授权只验专用歌单，不发评论、不关注、不订阅；这些未测操作不报通过。
5. 桌面包本轮未新构建：磁盘现不足6GiB，原生Web包已真实构建且107项源码匹配；不再下载或复制一整套桌面runtime，未宣称桌面新安装包已验收。

详表见 `FEATURES.md`；公开结果见 `parity-0.1.7-progress.json`；原始命令、错误、回退见同一路径`VERIFICATION.txt`。

---
以下为冻结0.1.6历史，不能当本轮当前状态：

# 山海 Web 功能补齐：当前 0.1.6 候选

- 工作对象固定 `/Users/xugenyin/file/MB` / `nas`；没有新建worktree/切分支，没有改接手前android/ios/server/output/tmp和browser-18789.json。
- 本轮补桌面已有首页栏目：复用`internal/discoveryprefs`的Store/Resolve/Edit与恢复副本，真实显隐、上下移、恢复默认、保存/取消；来源首页和插件中心都有入口。
- 独立栏目关闭后不调用该路由、不产生其新封面句柄；插件未声明discovery时复用桌面navigation回退，旧home作为整体，不伪装能拆掉它内部的栏目。
- 保存只应用草稿实际差异，不覆盖另一个编辑器没改的字段；新增栏目在用户已有配置后默认关闭。用户隔离、损坏恢复和无法恢复时不重置已测试。
- Go真实外部ZIP/JS VM、count5、race、全量Go、插件测试、MyGo vet、网页行为count5均已通过。
- 独立Codex IAB运行真实arm64包：默认One/Two→关闭One只Two，真进程停启后仍Two；恢复默认再取消不写；全部关闭无栏目/img；恢复默认One/Two；从插件中心排序后Two/One。完整调用记录`one,two,two,two,one,two,two,one`，没有hidden/home；console error/warn=[]。
- IAB这轮是隔离dev-login与合同插件，不冒充真实源账号/外部设备验收；同Intel包在实际MacBook严格宿主HTTP/真实公开插件复验通过；不是NAS侧浏览器复验，不部署生产。
- Intel包 `/Users/xugenyin/file/MB/work/nas-integration/packages/shanhai-nas-0.1.6-darwin-amd64.tar.gz`，SHA`8a76ad50a1d418d8f78482f4c861f4cd57a0bd5196bd711299750eae47ec8d02`，6814270 bytes。
- arm64包 `/Users/xugenyin/file/MB/work/nas-integration/packages/shanhai-nas-0.1.6-darwin-arm64.tar.gz`，SHA`a3cdf72d1b890f431691001f9f587419ff48e3d4ed3a9a0c3fc9963544e0fe10`，6271880 bytes。两包清单及100项编译输入SHA已逐项重读核对；冻结包不覆写。
- 继续用同四角色；`ROLLBACK.sh --candidate-previous TARGET_COPY`恢复0.1.5，原`--previous`恢复0.1.2语义保留，默认累计回退语义保留。同一Go API/ZIP/JS输入：400/[Unfiltered]→200/[Two]→400/[Unfiltered]，原字节哈希恢复，再应用回200/[Two]。只在小文件副本/原工作树overlay验证，不建新checkout或构建树。
- 467个原有tracked文件字节未变。0.1.5四角色已归档，0.1.4浏览器失败证据未覆盖。
- 自己的18795临时进程、解包二进制/ZIP/测试DATA已清理15335128字节；未动用户预览/其他进程。保留包与证据等待验收。
- 山海不管理NAS环境/OpenList角色/系统设置。本轮不加代理代码；仅注入HTTP_PROXY对冻结应用无效这一边界已告知宿主。
- 生产仍0.1.2，冻结0.1.5不动；没有生产部署、账号登录、process执行、目录ACL/公网/DNS变更。

## 仍未完成

当前不是桌面满血完成或正式Release。下一步继续列表详情、音质/字幕交互与真实平台播放；BT/VLC、原生Cookie桥接、节点同步/备份/MCP仍未完整接Web。通用显式应用代理入口尚待单独评估，不能以NAS环境配置冒充已实现。

## 0.1.6 协作验收与源码交付

- xTreeRoot已推送`nas`源码`12fdd2f008500165fce043262450c0be0272a23a`，远端一致；两包100项编译输入与该提交一致。
- Intel MacBook同包运行确认UID501/x86_64，二进制SHA与包内一致。真实Ximalaya六栏目→仅viewed一个真实专辑→真重启配置和文件SHA不变→全关0栏目/无imageURL或句柄→恢复六栏目；旧编辑器排序不覆盖别的编辑器显隐，伪造栏目400。
- 真实Soda公共3区块/22内容、Ximalaya首页12/搜索30/详情5；未登录需要登录的项明确报错。GitHub Soda asset直连超时HTTP400/31.044s保留，使用逐文件SHA对齐既有审阅的官方ZIP上传运行，不声称直连成功。
- 协作临时进程/唯一DATA/转发已清理，生产仍0.1.2且binary/registry/userDATA逐字未变。详情见`cross-repository-0.1.6.json`。
