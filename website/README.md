# 山海网站

官网以 iPhone、iPad 和 Android 为主，桌面为补充。使用 TanStack Start 与 Solid，在构建时预渲染为静态文件，由 [shanhai.treeroot.top](https://shanhai.treeroot.top/) 提供服务。

```sh
# 在仓库根目录安装依赖
bun install --frozen-lockfile
# 在 website 目录执行
bun run dev
bun run build
```

首页使用晨雾和星夜两幅山海背景，跟随网站外观切换。选择设备和页面可查看对应的原生截图。点击手机放大后可横滑、点箭头或使用键盘左右键翻页，按 Esc 返回。

下载页在构建时读取 GitHub Latest 下的 `release-manifest.json`，核对清单及四个安装包的附件元数据后展示三端客户端和自托管 Server。同一页面上的四个包来自同一条 Release。可通过环境变量 `GH_TOKEN` 或 `GITHUB_TOKEN` 提高 API 限额。官网插件页只收录自家仓库并链接 xTreeRoot 的维护列表。[GitHub Latest](https://github.com/xTreeRoot/ShanhaiMusic/releases/latest)

`public/screenshots` 中的图片来自真实客户端渲染：iPhone 和 Android 分别使用 SwiftUI、Compose 的发现、曲目详情和播放器验收截图，桌面为 `TestDiscoveryHomeFrame` 的测试截图。只使用演示数据；发布前裁掉移动端状态栏并清除图片元数据，勿上传带私人账号或设备信息的截图。

`.github/workflows/website.yml` 在官网代码推送到 `main` 或 GitHub Release 发布后自动构建，也支持手动运行。仅上传 `website/dist/client`。发布后从公网逐字节核对版本号、中英文首页、下载页、插件页和双端截图。运行 `python3 -B -m unittest discover -s website/deploy` 验证接收脚本。

迁移服务器时，保留 `/var/www/shanhai/publish/versions` 和指向当前版本的 `current` 符号链接。恢复专用账号 `shanhai-web` 对发布目录的写权限。将 `website/deploy/receive.py` 安装为该账号只读、可执行的 `/usr/local/bin/shanhai-website-receive`，用 `restrict,command="/usr/local/bin/shanhai-website-receive"` 限制发布公钥用途。脚本只接受 `publish`，校验归档后原子切换站点目录，并保留上一版本。

GitHub Secret `SHANHAI_WEBSITE_PUBLISH_KEY` 保存官网专用私钥。通过可信渠道核对新机指纹后，将域名对应的完整 known_hosts 公钥行写入 GitHub Variable `SHANHAI_WEBSITE_SSH_HOST_KEY`。官网发布不使用 root 或应用签名密钥。
