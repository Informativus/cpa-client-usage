## CPA Client Usage v0.1.22

- 账号排行、筛选、每日汇总和 CSV 统一使用 CPA 上报的账号 ID 和索引对应关系。同步账号名可在首次调用前完成，也可以让已有历史按账号合并显示。多个账号共用同一索引时，仅有索引的用量单独显示。
- 切换日期或记录类型后，当前筛选项在空结果中仍显示名称。每日汇总的最后一页在刷新时被清空后，自动返回有效页。
- 首次连接遇到临时网络或服务错误时，插件会有限次自动重试，也可以点「重新连接」。登录凭证被拒绝时保持 CPA 的登录提示。
- 从页面下载的中文 CSV 保留 UTF-8 编码标记。

升级时沿用原数据库路径。新增的账号对应关系和查询索引保存在 SQLite 中，已有每日汇总保持原样。

## English

- Reconcile account ID and index pairs across rankings, filters, daily totals and CSV. Account sync can label unused credentials and group existing history. Conflicting index-only usage stays separate.
- Keep selected filters visible in empty ranges and return to an available page after the daily result set shrinks.
- Retry transient startup failures with bounded backoff or reconnect from the dashboard.
- Preserve the UTF-8 BOM in CSV downloads.
