# 山海 NAS 0.1.2：首个可安装可运行竖切

- 当前分支 `nas`，基础 `97dfab5ef150ded11881d21f7532e9ed92415ca8`，GitHub身份xTreeRoot已用真实/user核对；正在提交并推送。
- 原有467个tracked文件未改变；接手前android/ios/server/output/tmp目录保留。没有新worktree，没有操作设备或生产数据。
- 源码：cmd/shanhai-nas、internal/nas、nas、5个scripts/ NAS入口；复用music/plugin/local/fusion/lyrics，不嵌入信息源。
- 最终候选0.1.2两架构与SHA详见FINAL.json。bin内Web资源与SOURCE.json源码摘要已回读核对，README与当前源一致。
- 全量Go、插件回归、mygo vet、7组NAS行为-count5与race通过。浏览器5轮共55项 + 真实隔离OpenList9项通过，console无错误。Intel NAS真实27步/字节Range/插件JS/进程重启通过并清理了本任务/tmp及SSH转发。
- NAS宿主49a86d9已推origin/main；本机18791保留隔离验收。未部署正式NAS、未改公网或/sync、未改账号或覆盖DATA。
- 四角色固定：MODIFIED_FILE.tar.gz、DIFF_FILE.patch、VERIFICATION.txt、ROLLBACK.sh（同本目录）。源事务：基线入口不存在exit1 → 修改后可识别exit0 → 回退验证副本后不存在exit1且哈希恢复；之后重新应用修改。最后一轮生成将按冻结源码更新并回读。
- 这是可用竖切，不是桌面全部功能完成；详细完成/实测/缺口见FEATURES.md。尤其BT/VLC/节点与备份/MCP/原生网页Cookie流程尚未接Web，不宣称已通过。
- 下一阶段建议从PlaybackRemote混合来源队列的起播/暂停恢复行为回归开始，再逐项补齐已列差距。当前验收及包不改名、不覆盖。
