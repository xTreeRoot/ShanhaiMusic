# 山海 Web 功能补齐：当前 0.1.6 候选

- 工作对象固定 `/Users/xugenyin/file/MB` / `nas`；没有新建worktree/切分支，没有改接手前android/ios/server/output/tmp和browser-18789.json。
- 本轮补桌面已有首页栏目：复用`internal/discoveryprefs`的Store/Resolve/Edit与恢复副本，真实显隐、上下移、恢复默认、保存/取消；来源首页和插件中心都有入口。
- 独立栏目关闭后不调用该路由、不产生其新封面句柄；插件未声明discovery时复用桌面navigation回退，旧home作为整体，不伪装能拆掉它内部的栏目。
- 保存只应用草稿实际差异，不覆盖另一个编辑器没改的字段；新增栏目在用户已有配置后默认关闭。用户隔离、损坏恢复和无法恢复时不重置已测试。
- Go真实外部ZIP/JS VM、count5、race、全量Go、插件测试、MyGo vet、网页行为count5均已通过。
- 独立Codex IAB运行真实arm64包：默认One/Two→关闭One只Two，真进程停启后仍Two；恢复默认再取消不写；全部关闭无栏目/img；恢复默认One/Two；从插件中心排序后Two/One。完整调用记录`one,two,two,two,one,two,two,one`，没有hidden/home；console error/warn=[]。
- IAB这轮是隔离dev-login与合同插件，不冒充真实源账号/外部设备验收；新的严格宿主同包回归交给既有宿主会话，不部署生产。
- Intel包 `/Users/xugenyin/file/MB/work/nas-integration/packages/shanhai-nas-0.1.6-darwin-amd64.tar.gz`，SHA`8a76ad50a1d418d8f78482f4c861f4cd57a0bd5196bd711299750eae47ec8d02`，6814270 bytes。
- arm64包 `/Users/xugenyin/file/MB/work/nas-integration/packages/shanhai-nas-0.1.6-darwin-arm64.tar.gz`，SHA`a3cdf72d1b890f431691001f9f587419ff48e3d4ed3a9a0c3fc9963544e0fe10`，6271880 bytes。两包清单及100项编译输入SHA已逐项重读核对；冻结包不覆写。
- 继续用同四角色；`ROLLBACK.sh --candidate-previous TARGET_COPY`恢复0.1.5，原`--previous`恢复0.1.2语义保留，默认累计回退语义保留。同一Go API/ZIP/JS输入：400/[Unfiltered]→200/[Two]→400/[Unfiltered]，原字节哈希恢复，再应用回200/[Two]。只在小文件副本/原工作树overlay验证，不建新checkout或构建树。
- 467个原有tracked文件字节未变。0.1.5四角色已归档，0.1.4浏览器失败证据未覆盖。
- 自己的18795临时进程、解包二进制/ZIP/测试DATA已清理15335128字节；未动用户预览/其他进程。保留包与证据等待验收。
- 山海不管理NAS环境/OpenList角色/系统设置。本轮不加代理代码；仅注入HTTP_PROXY对冻结应用无效这一边界已告知宿主。
- 生产仍0.1.2，冻结0.1.5不动；没有生产部署、账号登录、process执行、目录ACL/公网/DNS变更。

## 仍未完成

当前不是桌面满血完成或正式Release。下一步继续列表详情、音质/字幕交互与真实平台播放；BT/VLC、原生Cookie桥接、节点同步/备份/MCP仍未完整接Web。通用显式应用代理入口尚待单独评估，不能以NAS环境配置冒充已实现。
