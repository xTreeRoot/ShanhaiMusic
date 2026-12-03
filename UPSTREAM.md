# 跟随 MyGo Music 上游

山海的 GitHub 仓库 https://github.com/xTreeRoot/ShanhaiMusic 基于 https://github.com/egoist/mygo-music 开发。当前已采用的上游基线为 `0.1.26`，上游原提交 `a717245f18e773f27ffe9ee08b330dd101218515`。

2026-12-03 经维护者授权，默认分支历史中的外部作者和共同作者邮箱已替换为不关联 GitHub 账号的 `contributors.invalid` 地址；原作者姓名、源码树、提交顺序、许可证和来源说明保留。旧 Release 标签仍指向原始提交，不重打标签。山海的新历史不再与上游原历史共享已采用基线，后续更新必须逐项审阅和移植补丁，不直接合并上游或其他分支的旧历史。

## 更新流程

始终在 `main` 操作，不创建分支或 worktree。确认没有其他聊天正在修改、提交或打包同一仓库，且工作区和暂存区干净后再移植。

```bash
git fetch --no-tags upstream main
git log --reverse --oneline a717245f18e773f27ffe9ee08b330dd101218515..upstream/main
git diff a717245f18e773f27ffe9ee08b330dd101218515 upstream/main
```

`upstream` 应指向 `https://github.com/egoist/mygo-music.git`。新克隆的仓库需先执行 `git remote add upstream https://github.com/egoist/mygo-music.git`。

逐个阅读待采用提交的补丁，按依赖顺序移植到当前实现；可用 `git cherry-pick --no-commit <上游提交>` 暂存普通提交的改动，再审阅、解决冲突并重新提交。不要直接 merge 或使用会保留原作者账号邮箱的普通 cherry-pick。提交正文记录上游仓库、原提交 SHA 和原作者姓名；原样移植时保留原作者姓名，其邮箱按原邮箱小写后的 UTF-8 字节计算 SHA-256，取前 24 位十六进制并加上 `@contributors.invalid`，通过 `git commit --author` 显式指定。共同作者也保留姓名并采用同一邮箱映射，不能重新引入原始账号邮箱。对山海实现另行适配的提交使用维护者自己的身份，并在正文标明补丁来源和原作者。

山海的现有功能与行为优先保留，包括独立插件、登录会话、视频和状态栏增强，以及山海自己的应用标识、数据目录、发布配置和协议。冲突逐项审阅，将上游修复接入保留的山海实现；无冲突的补丁也要核对行为。不要用 `reset --hard upstream/main`、强制覆盖、整次 `ours` 合并或全局 `-X ours` 丢弃上游修复。只采用部分提交时在本文记录已移植的上游 SHA；连续完成后再前移上游基线，不能仅凭历史 SHA 不同重复导入已采用的改动。

完整接入较新的宿主契约后，再更新 `internal/app/plugin_install.go` 中的 `pluginCompatibilityVersion` 和本文基线；只选择部分提交时，不自动抬高兼容版本。山海的产品版本独立维护，不直接参与社区插件的 `minAppVersion` 检查。

提交前运行 `npm run test:plugins`、`CGO_ENABLED=0 go test ./...`、`go tool mygo vet .`，构建桌面包并核对源代码快照。新 UI 回归按项目规则连续运行五次。提交使用中文信息，推送与发布依用户授权执行。

## 社区插件

山海沿用 MyGo Music 的插件清单、宿主 API、安装和更新流程。正式包同时处理：

```text
mb://install-plugin?repo=owner/repo
mygo-music://install-plugin?repo=owner/repo
```

开发包对应 `mb-dev://` 和 `mygo-music-dev://`，与正式包隔离。上游社区网页的现有安装按钮可唤起已注册协议的山海；安装仍需在山海中确认。

可在主窗口侧边栏的插件页通过 GitHub 仓库、ZIP 或目录安装。桌面兼容 MyGo Music `0.1.26` 的宿主契约：插件要求高于该版本时拒绝加载，要求优先读 `minAppVersionByPlatform.desktop`，省略时读 `minAppVersion`。三端共用发行 ZIP 的规则见 `plugins/README.md`，第三方插件自己的服务和登录流程需分别验证。
