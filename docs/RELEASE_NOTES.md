## CPA Client Usage v0.1.19

- 从原版 CPA 管理面板打开统计页时，自动补齐当前浏览器中可读取的 Key 备注。已有插件备注会保留，未命名条目直接显示脱敏 Key。点击「同步 Key」可更新整个配置列表和已有名称。
- 加强日期快捷选项、趋势指标和统计标签页的选中对比度。
- 操作成功提示沿用官方通知卡片的样式、图标和计时逻辑。
- 点击筛选标题时保持当前焦点，点击下拉按钮或使用键盘即可展开选项。
- 修复部分时区在午夜切换夏令时造成的日期范围和旧库迁移偏差。后台按批清理已过期的每日汇总。

升级时沿用原有 `database_path` 即可继续使用历史数据。若旧版已在午夜切换夏令时的时区把历史汇总到错误日期，需要升级前保留的逐请求数据库才能重新归档。

## English

- Fill missing client names from the stock panel’s saved browser remarks when opening the dashboard. Manual sync can refresh the full client list and apply changed remarks.
- Improve selected-state contrast and match the stock panel’s success notifications. Filter headings are static text, while dropdown buttons remain keyboard accessible.
- Correct daily reporting and legacy migration around midnight daylight-saving changes. Prune expired daily totals in batches.

Keep the existing `database_path` when upgrading to retain usage history.
