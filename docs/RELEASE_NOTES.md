## CPA Client Usage v0.1.27

- 修复切换筛选或离开用量统计页面时，总 Token 卡片精确值闪动的问题。
- 每日汇总、质量诊断和客户端模型明细会保留已加载的结果，等新数据返回再更新。查询失败时保留上次结果并提供重试。
- 稳定窄屏上的统计卡片、趋势图和标签栏布局。下拉菜单取消后重开时，会高亮当前选项。

## English

- Keep the exact total on the Token card visible while filters update and while the outgoing dashboard fades.
- Keep the daily summary, quality diagnostics, and client model breakdown visible while fetching new data. Failed requests retain the previous results and offer a retry.
- Stabilize metric cards, trend charts, and tabs in narrow layouts. Reopening a dismissed dropdown highlights its current selection.
