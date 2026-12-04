# 资料库与融合歌单

资料库展示本机歌单、融合歌单和保留原平台身份的歌单引用。平台引用在打开时由本机插件读取。合并会读取已选歌单的全部页面，按来源和曲目 ID 去重，保留第一次出现的顺序。源平台歌单的内容由原平台管理。

山海服务连接、设备备份和偏好使用原有入口。同一节点空间的客户端通过 `/v1/data/app/fusion-library` 同步歌单资料，复用格式 1 的资料加密和 ETag 条件写入。明文为 `{"value":{"version":1,"playlists":[],"links":[]}}`，当前明文上限 95 KiB。融合歌单条目的身份是 `source`、`id` 和可选的源设备 `device`。本机媒体由用户选择同步，复用现有认证分块传输。手机下载完成并校验长度及 SHA-256 后才开始播放，平台媒体继续通过原插件获取。

## 桌面 MCP

启用设置中的 MCP 并按界面提示重启。以下工具和界面操作同一个运行中的山海进程。

| 工具 | 用途 |
| --- | --- |
| `shanhai_library` | 读融合歌单、平台引用和待同步状态 |
| `shanhai_local_playlists`、`shanhai_platform_playlists`、`shanhai_playlist_items` | 读取歌单和曲目的稳定 ID |
| `shanhai_link_playlists`、`shanhai_unlink_playlists` | 分别加入或移除平台歌单引用 |
| `shanhai_merge_playlists`、`shanhai_create_playlist` | 合并整份平台歌单或新建融合歌单 |
| `shanhai_rename_playlist`、`shanhai_add_playlist_tracks`、`shanhai_remove_playlist_tracks` | 修改名称和条目 |
| `shanhai_share_local_track` | 上传融合歌单里已索引的本机媒体，须按用户意图调用 |

操作结果中的 `pending` 表示桌面改动已落盘，等节点连接恢复后再同步。对已入库的平台资源，播放请求仍使用本机对应插件及登录权限。
