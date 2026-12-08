## CPA Client Usage v0.1.23

- 统计页标题与官方页顶部对齐。移动端跟随面板的实际顶栏高度，调整窗口大小时同步更新。
- 从统计页切走时，如果登录状态检查恰好在退场动画中完成，插件会清除统计数据，并在剩余动画期间保持加载布局，避免短暂显示登录提示。
- 本次更新只涉及插件。页面间的路由动画和外层布局继续由原版 CPA 管理面板控制。

## English

- Align the dashboard heading with the official panel and follow its actual mobile header height.
- Avoid briefly showing the login prompt in an outgoing frame while session checks discard its data.
