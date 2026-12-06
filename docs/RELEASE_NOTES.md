CPA Client Usage provides per-client key analytics inside the CLIProxyAPI management center.

- Filter usage by client key, provider, model, account, time, and outcome.
- View authoritative total tokens, input/output, reasoning, cache counters, trends, and provider share.
- Expand client rankings to inspect model usage and individual execution records.
- Inspect P95 latency, streaming TTFT, and HTTP failure groups.
- Export CSV with HTTP status, timing, missing usage, and streaming indicators.
- Store history locally in SQLite with concurrent read snapshots and optional retention.

Packages are available for Linux amd64, Linux arm64, and macOS arm64. Each archive contains the native library at its root. Check archive hashes against checksums.txt.

The dashboard currently uses Chinese labels. On the original CPAMC panel, enter the management key in the plugin page. The optional panel integration patch supports sharing the existing management session and header controls.

Calls count upstream executions, including retries. Subscription balances, remaining quotas, cost calculation, and quota enforcement are outside this version's feature set.

See README_CN.md for configuration and compatibility details.
