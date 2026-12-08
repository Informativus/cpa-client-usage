## CPA Client Usage v0.1.21

- 成功率和 Token 占比可以区分极小比例与真正的 0% 或 100%。对已有记录但缺少有效总量的分组，面板显示「—」或「未上报总量」。按天查询的趋势数据也包含缓存创建 Token。
- 记录类型筛选改为「生成记录」和「非生成记录」。默认查看生成记录。非生成记录可能包含计数或凭证失败，显示范围取决于 CPA 发出的用量回调。
- 设置历史保留期限后，超过期限的迟到记录会被忽略。健康接口提供对应计数，格式错误的回调也会计入接收错误。
- 本版沿用原有每日汇总格式、数据库路径和 CPA 管理面板。更新插件后可继续查看已有历史。

## English

- Distinguish small percentages from exact 0% or 100%. Mark recorded usage with missing totals as unknown. Daily trend data now includes cache creation tokens.
- Clarify the generation filter. Non-generation records can include token counts and credential failures when CPA emits usage callbacks.
- Apply the same calendar-day retention cutoff to late arrivals and cleanup. Report expired arrivals and include malformed callbacks in the health diagnostics.
- Keep the existing database path to retain daily history when upgrading.
