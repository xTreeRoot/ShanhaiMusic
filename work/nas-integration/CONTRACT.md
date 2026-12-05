# 山海 NAS v1 共同契约（已按两仓库真实实现联调）

## 包与入口
- app id `shanhai`，产品包版本 `0.1.2`；basePath `/apps/shanhai/`。
- tar.gz 根为 `app.json`、`bin/shanhai-nas`、`LICENSE`、`README.md`、`SOURCE.json`，不带 ./ 前缀、链接或未声明文件。
- 清单 schemaVersion=1；runtime={platform,arch,executable:"bin/shanhai-nas",healthPath:"/apps/shanhai/healthz"}；permissions=[]；files 是除清单外全部文件 SHA256。
- Web 不带源站实现，不打包默认远程插件。

## 实际启动
`bin/shanhai-nas --listen 127.0.0.1:PORT --base-path /apps/shanhai/ --data-dir DATA --token-file TOKEN_FILE`

端口由宿主分配；只准字面回环 IP。DATA 独立，TOKEN_FILE 为宿主随机私有secret文件，长度≥32字节。healthz 只返回 id/version/status，不暴露数据；匿名应用与API为401。

## 认证与隔离
宿主先验证自身 OpenList 登录和应用权限；只管理角色可装原生包。浏览器 POST /nas-apps/v1/apps/shanhai/session 得到1小时 app/user scoped URL：`/apps/shanhai/_session/GRANT/`。sandbox 只含 allow-scripts allow-forms allow-downloads，不含 allow-same-origin；Referrer-Policy no-referrer。不能把同源 iframe 当隔离，也不向应用传 OpenList 管理令牌。

宿主每请求复验 /api/me，剔除客户端 Authorization/Cookie/X-NAS-*/转发头/Origin/Sec-Fetch-Site，覆盖注入 X-NAS-App-Token 与稳定 X-NAS-User；后台恒时核验。用户名不作为可信替代。DATA/users/SHA256(subject) 隔离插件代码、host.storage、设置、上传、资料库、队列、收藏、历史与融合歌单。

网关仅在有效grant内允许 Origin:null 预检/CORS；错误、HEAD、Range也按相同边界。应用写操作要 X-Shanhai-Request:1；无跨源通配授权。宿主去除grant段，保留后台完整basePath；返回URL全部相对入口。CSP default-src none，资源限制当前grant前缀，不放行任意站脚本；页面不得读父NAS DOM/storage。

媒体 GET/HEAD/Range、Content-Type/Length/Range、Accept-Ranges 透传；浏览器不接触平台cookie、stream头或原始本机路径。后台使用用户句柄，核对插件权限、每次跳转和解析后IP，拒绝媒体私网/回环；HLS跨不同CDN不带原站stream凭据，目标按自身声明头发送。

## 生命周期
安装/升级后默认disabled；显式enable才启动；disable、退出、服务重启使旧grant失效。升级只替换包；停用/卸载保留DATA与回退版本。rollback切回上一个包并默认disabled。不自动迁移/覆盖桌面或生产数据。v1不给NAS目录，不能用管理token绕过文件ACL；未来只读目录授权需另设真实ACL。

## 实际宿主与接口
宿主源码 `/Users/xugenyin/file/OpenList-Desktop/tools/nas-app-host/`；提交 `49a86d9a5f2a9dc547419bcaa988cc633d429ca3`（已推origin/main）。

宿主：`tools/nas-app-host/bin/nas-app-host --listen 127.0.0.1:18791 --data-dir /Users/xugenyin/file/OpenList-Desktop/.private/nas-apps-integration/runtime --openlist http://127.0.0.1:18801 --desktop-root /Users/xugenyin/file/OpenList-Desktop/dist`

18791用显式假认证测试用户隔离；18792使用既有真实隔离OpenList15246验证真实/me与同包。二者均非生产发布。真实Intel NAS另在本任务/tmp、回环端口及临时SSH转发内验证，结束清理，无新增DNS、无覆盖/sync路由。

安装 POST /nas-apps/v1/packages，Authorization为宿主当前登录，X-NAS-Package-SHA256为包digest，body为原始tar.gz；启停等 POST /nas-apps/v1/apps/shanhai/{enable,disable,rollback,uninstall}；POST .../session 取得入口。token/grant只放私有临时文件，不进入公开报告/URL日志。

构建与验收命令见 `/Users/xugenyin/file/MB/nas/README.md`。包绝对路径、SHA与跨仓库结果见本目录最终报告；不得把夹具或CLI启动当成真实平台业务全通过。
