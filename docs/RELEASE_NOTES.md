CPA Client Usage v0.1.18

- Store daily usage totals instead of per-execution details. Group by client key, provider, model, account, and outcome. Keep daily trends, measured averages, failure categories, and CSV export of daily totals.
- Migrate previously stored counts and token sums to database schema 3, preserving key identities and remarks. The migration checks totals before replacing the old tables and attempts to reclaim free SQLite pages. Back up the database if you need to retain individual execution detail or to roll back.
- Clear all plugin usage history with the authenticated, confirmed **清空统计** action. Key and account remarks remain available, and subsequent usage starts a new history.
- Reuse the official CPA usage feed and management authentication. No management panel upgrade is required.

Daily aggregation does not retain individual request details, hourly charts or exact P95. The statistics timezone is fixed for an existing daily database. Use the same configured database path when upgrading.
