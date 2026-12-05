# 山海 Web 功能补齐：当前 0.1.5 候选

- 源码提交 `8a725a0889906ee2047bbf455a699dc21372566e` 已由 xTreeRoot 推送 origin/nas，远端核对一致；冻结包逐文件编译摘要与该提交一致，未重写包。
- 工作对象固定 `/Users/xugenyin/file/MB` / `nas`；未建 worktree、未切换分支、未动接手前 android/ios/server/output/tmp。
- 本批补齐：社区搜索/分页与重试；插件来源/能力和权限范围；插件本地改名/排序复用 desktop pluginprefs；来源内建导航补标题/去重/收藏专辑/无首页时选真实页面；安装审阅关闭释放临时包；登录尝试ID取消、旧QR/迟到响应隔离；远程队列映射索引、真实状态暂停/恢复/拖动/音量和设备选择，刷新不下发自动播放。
- 山海不管理 NAS 环境或 OpenList 角色。先前错误加入的角色判断已撤销，没有新增环境/role协议。
- 最终 0.1.5 Intel 包 SHA `77bf07498088bd9d0f9d2b5015fe1628a98b0d73b862b8fd8e0354e388ecdfdb` / 6795406 bytes；arm64 `0ebad0ceb2d2256b1f5b5de35d04718705d0b12e78ba330d7521f7ed0ad105af` / 6254279 bytes。SOURCE.json 与实际源码、清单逐文件 SHA 已重新核对。
- 0.1.4 后端验收通过，但浏览器抓到 timer receiver 的 Illegal invocation，保留 browser-0.1.4.json，不交付；0.1.5 箭头转发修复后增加 browser-like timer 回归并实测不再出现。
- Go 全量、插件、MyGo vet、NAS count5/race、三个网页行为脚本 count5 通过。实装 native app HTTP 的 ZIP/JS/storage/账号夹具/设置/进程重启/Range/跨用户复验通过。
- 真 Intel MacBook：同一个 0.1.5 包真实抓取/安装 Soda 与 Ximalaya；Soda 首页2区块且未登录喜欢409；Ximalaya 首页12专辑、搜索30项、详情5集，插件自身 storage 及设置、名称、顺序重启后保留。没有源账号登录或 process 执行。完整跨仓库证据见 cross-repository-0.1.5.json。
- 独立 Codex IAB：真实24秒CC0音频解码/播放、14.399999秒定位；合同远程来源暂停/恢复/54秒定位/40音量/第二首 start1/设备二选中；QR关闭后后端 canceled；error/warn=[]。remote是合同夹具不是外部真实设备。文件chooser自动化未捕获事件，不写成上传控件已过；HTTP上传和审阅清理行为已测。
- 同四角色补丁/源码副本/验证/可执行回退已延续；`ROLLBACK.sh --previous TARGET_COPY` 恢复已验收0.1.2，绝不默认碰生产。副本同输入 REMOTE_FROM=0→2→0、原字节恢复，再重新应用。
- 本机18794临时host及子进程已停，唯一测试DATA和解包副本32820577字节已删；真实NAS临时服务/目录/转发亦清理。原18791预览不动。
- 生产仍0.1.2，未部署候选、未改账号/目录权限/代理/路由或生产DATA。467个原有tracked文件字节不变。

## 仍未完成

下一步优先复用 `internal/discoveryprefs` 补桌面已有的首页栏目显示/排序；随后继续列表详情/音质字幕交互与真实平台播放。BT/VLC、原生网页登录Cookie、节点同步/备份/MCP仍未接完整Web。当前不是桌面满血完成，也不是正式Release。

旧0.1.2包/FINAL.json及原四角色归档保留；0.1.3公开插件验收与0.1.4失败证据独立保留，防止用新成绩覆盖旧失败。
